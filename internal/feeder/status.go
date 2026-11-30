package feeder

import (
	"sort"
	"strings"
	"sync"
	"time"
)

const trafficHistorySec = 600 // 10 minutes

// StatusSnapshot is exported as JSON on the console.
type StatusSnapshot struct {
	StartedAt time.Time       `json:"started_at"`
	Channels  []ChannelStatus `json:"channels"`
	Sessions  []SessionStatus `json:"sessions"`
	Digital   DigitalStatus   `json:"digital"`
	SDRTrunk  any             `json:"sdrtrunk,omitempty"`
	TAK       any             `json:"tak,omitempty"`
}

// DigitalStatus is SDRTrunk audio → MeshRelay link health.
type DigitalStatus struct {
	Enabled   bool   `json:"enabled"`
	Linked    bool   `json:"linked"`
	Addr      string `json:"addr,omitempty"`
	Detail    string `json:"detail,omitempty"`
	LastTG    string `json:"last_talkgroup,omitempty"`
	LastRadio string `json:"last_radio_id,omitempty"`
	LastChan  string `json:"last_channel_id,omitempty"`
	// Seen is recent talkgroups observed on the digital link (routed or not).
	Seen []SeenTalkgroup `json:"seen,omitempty"`
}

// SeenTalkgroup is one talkgroup heard from the decoder.
type SeenTalkgroup struct {
	System    string    `json:"system,omitempty"`
	Talkgroup string    `json:"talkgroup"`
	RadioID   string    `json:"radio_id,omitempty"`
	Encrypted bool      `json:"encrypted,omitempty"`
	Routed    bool      `json:"routed"`
	Count     uint64    `json:"count"`
	LastAt    time.Time `json:"last_at"`
}

// DigitalQuality is per-call decode/send metrics for stutter diagnosis.
type DigitalQuality struct {
	WallMS   int64   `json:"wall_ms"`
	AudioMS  int64   `json:"audio_ms"`
	FillMS   int64   `json:"fill_ms"`
	GapMaxMS int64   `json:"gap_max_ms"`
	Bursts   int     `json:"bursts"`
	Segments int     `json:"segments"`
	Frames   int     `json:"frames"`
	Quality  float64 `json:"quality_pct"`
	Reason   string  `json:"reason,omitempty"`
}

// ChannelStatus is per-channel tone / audio state.
type ChannelStatus struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Enabled           bool      `json:"enabled"`
	NeedsSecondDongle bool      `json:"needs_second_dongle"`
	ToneOpen          bool      `json:"tone_open"`
	LastAudioAt       time.Time `json:"last_audio_at,omitempty"`
	LastPCMAt         time.Time `json:"last_pcm_at,omitempty"`
	PCMAgeMS          int64     `json:"pcm_age_ms"`
	FramesSent        uint64    `json:"frames_sent"`
	PCMBytes          uint64    `json:"pcm_bytes"`
	Calls             uint64    `json:"calls"`
	AirtimeMS         int64     `json:"airtime_ms"`
	LastCallMS        int64     `json:"last_call_ms"`
	LastUnitID        string    `json:"last_unit_id,omitempty"`
	LastUnitAt        time.Time `json:"last_unit_at,omitempty"`
	CallText          string    `json:"call_text,omitempty"`
	LastHeardAt       time.Time `json:"last_heard_at,omitempty"`
	LastHeardAgeMS    int64     `json:"last_heard_age_ms"`
	LastError         string    `json:"last_error,omitempty"`
	// LastQuality is the most recent finished digital call's decode metrics.
	LastQuality *DigitalQuality `json:"last_quality,omitempty"`
	// Traffic is 1 Hz samples for the last 10 minutes: 0=no PCM, 1=idle, 2=open.
	// Stored as []int so JSON stays a number array (Go encodes []uint8 as base64).
	Traffic []int `json:"traffic,omitempty"`
}

// SessionStatus is one MRS1 login.
type SessionStatus struct {
	Label     string `json:"label"`
	Server    string `json:"server"`
	Channel   string `json:"channel_id"`
	Kind      string `json:"kind"` // lmr | zello
	Online    bool   `json:"online"`
	LastError string `json:"last_error,omitempty"`
	Sent      uint64 `json:"sent"`
	Dropped   uint64 `json:"dropped"`
}

type channelState struct {
	ChannelStatus
	callOpenAt time.Time
	traffic    []int
	trafficAt  time.Time
}

// StatusHub is a thread-safe status store.
type StatusHub struct {
	mu       sync.RWMutex
	started  time.Time
	channels map[string]*channelState
	sessions map[string]*SessionStatus
	digital  DigitalStatus
	seenTG   map[string]*SeenTalkgroup
}

// NewStatusHub creates an empty hub.
func NewStatusHub() *StatusHub {
	return &StatusHub{
		started:  time.Now().UTC(),
		channels: map[string]*channelState{},
		sessions: map[string]*SessionStatus{},
		seenTG:   map[string]*SeenTalkgroup{},
	}
}

// EnsureChannel registers a channel row.
func (h *StatusHub) EnsureChannel(id, name string, enabled, needsSecond bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, ok := h.channels[id]; ok {
		c.Name = name
		c.Enabled = enabled
		c.NeedsSecondDongle = needsSecond
		return
	}
	h.channels[id] = &channelState{
		ChannelStatus: ChannelStatus{
			ID: id, Name: name, Enabled: enabled, NeedsSecondDongle: needsSecond,
		},
		traffic: make([]int, trafficHistorySec),
	}
}

// EnsureSession registers a session row.
func (h *StatusHub) EnsureSession(key, label, server, channelID, kind string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.sessions[key]; !ok {
		h.sessions[key] = &SessionStatus{Label: label, Server: server, Channel: channelID, Kind: kind}
	}
}

// SetTone updates tone open/closed and call counters.
func (h *StatusHub) SetTone(id string, open bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.channels[id]
	if !ok {
		return
	}
	now := time.Now().UTC()
	if open && !c.ToneOpen {
		c.Calls++
		c.callOpenAt = now
		c.CallText = c.Name
		if c.LastUnitID != "" {
			c.CallText = c.Name + " · Unit " + c.LastUnitID
		}
	}
	if !open && c.ToneOpen && !c.callOpenAt.IsZero() {
		dur := now.Sub(c.callOpenAt)
		c.LastCallMS = dur.Milliseconds()
		c.AirtimeMS += dur.Milliseconds()
		c.callOpenAt = time.Time{}
		c.LastUnitID = ""
		c.CallText = ""
	}
	c.ToneOpen = open
	if open {
		c.LastHeardAt = now
	}
}

// NoteChannelError records the latest UDP/listen failure for an analog channel.
func (h *StatusHub) NoteChannelError(id, msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.channels[id]
	if !ok {
		return
	}
	c.LastError = msg
}

// NotePCM records that demodulated PCM arrived.
func (h *StatusHub) NotePCM(id string, bytes int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, ok := h.channels[id]; ok {
		c.LastPCMAt = time.Now().UTC()
		c.PCMBytes += uint64(bytes)
	}
}

// NoteAudio increments the frame counter.
func (h *StatusHub) NoteAudio(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, ok := h.channels[id]; ok {
		c.LastAudioAt = time.Now().UTC()
		c.FramesSent++
	}
}

// NoteUnitID records a decoded radio unit ID for a channel.
func (h *StatusHub) NoteUnitID(id, unit string) {
	if unit == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.channels[id]
	if !ok {
		return
	}
	c.LastUnitID = unit
	c.LastUnitAt = time.Now().UTC()
	c.LastHeardAt = c.LastUnitAt
	if c.ToneOpen {
		c.CallText = c.Name + " · Unit " + unit
	}
}

// ClearUnitID clears stale unit attribution when a call ends.
func (h *StatusHub) ClearUnitID(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.channels[id]
	if !ok {
		return
	}
	c.LastUnitID = ""
	c.CallText = ""
}

// NoteDigitalQuality stores the last finished digital call metrics.
func (h *StatusHub) NoteDigitalQuality(id string, q DigitalQuality) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.channels[id]
	if !ok {
		return
	}
	cp := q
	c.LastQuality = &cp
	c.LastHeardAt = time.Now().UTC()
}

// NoteSeenTalkgroup records a talkgroup observed on the digital link.
func (h *StatusHub) NoteSeenTalkgroup(system, tg, radio string, encrypted, routed bool) {
	if tg == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	key := system + "|" + tg
	s, ok := h.seenTG[key]
	if !ok {
		s = &SeenTalkgroup{System: system, Talkgroup: tg}
		h.seenTG[key] = s
	}
	s.Count++
	s.LastAt = time.Now().UTC()
	s.Encrypted = encrypted
	s.Routed = routed
	if radio != "" {
		s.RadioID = radio
	}
}

// SetOnline updates a session's online flag.
func (h *StatusHub) SetOnline(key string, online bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s, ok := h.sessions[key]; ok {
		s.Online = online
	}
}

// SetSessionState updates online flag, last error, and send counters for a session.
func (h *StatusHub) SetSessionState(key string, online bool, lastErr string, sent, dropped uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s, ok := h.sessions[key]; ok {
		s.Online = online
		s.LastError = lastErr
		s.Sent = sent
		s.Dropped = dropped
	}
}

// SetDigitalEnabled records whether the digital bridge is configured on.
func (h *StatusHub) SetDigitalEnabled(on bool, addr string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.digital.Enabled = on
	h.digital.Addr = addr
	if !on {
		h.digital.Linked = false
		h.digital.Detail = "disabled"
	}
}

// SetDigitalLink updates RadioTAK audio TCP link state.
func (h *StatusHub) SetDigitalLink(linked bool, addr, detail string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.digital.Linked = linked
	if addr != "" {
		h.digital.Addr = addr
	}
	h.digital.Detail = detail
}

// NoteDigitalTalkgroup records the last talkgroup / radio id seen on the digital path.
func (h *StatusHub) NoteDigitalTalkgroup(channelID, tg, radio string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.digital.LastChan = channelID
	h.digital.LastTG = tg
	if radio != "" {
		h.digital.LastRadio = radio
	}
}

// TickTraffic appends one 1 Hz sample per channel for the traffic waterfall.
func (h *StatusHub) TickTraffic() {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now().UTC()
	for _, c := range h.channels {
		var v int
		switch {
		case !c.Enabled:
			v = 0
		case c.LastPCMAt.IsZero() || now.Sub(c.LastPCMAt) > 3*time.Second:
			v = 0
		case c.ToneOpen:
			v = 2
		default:
			v = 1
		}
		if len(c.traffic) != trafficHistorySec {
			c.traffic = make([]int, trafficHistorySec)
		}
		copy(c.traffic, c.traffic[1:])
		c.traffic[trafficHistorySec-1] = v
		c.trafficAt = now
	}
}

// Snapshot copies current state with channels sorted by name and sessions by label.
func (h *StatusHub) Snapshot() StatusSnapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()
	now := time.Now().UTC()
	out := StatusSnapshot{StartedAt: h.started}
	for _, c := range h.channels {
		cp := c.ChannelStatus
		if !c.LastPCMAt.IsZero() {
			cp.PCMAgeMS = now.Sub(c.LastPCMAt).Milliseconds()
		} else {
			cp.PCMAgeMS = -1
		}
		if !c.LastHeardAt.IsZero() {
			cp.LastHeardAgeMS = now.Sub(c.LastHeardAt).Milliseconds()
		} else {
			cp.LastHeardAgeMS = -1
		}
		if c.ToneOpen && !c.callOpenAt.IsZero() {
			cp.LastCallMS = now.Sub(c.callOpenAt).Milliseconds()
			cp.AirtimeMS = c.AirtimeMS + cp.LastCallMS
		}
		if c.LastQuality != nil {
			q := *c.LastQuality
			cp.LastQuality = &q
		}
		if len(c.traffic) > 0 {
			cp.Traffic = append([]int(nil), c.traffic...)
		}
		out.Channels = append(out.Channels, cp)
	}
	for _, s := range h.sessions {
		sp := *s
		out.Sessions = append(out.Sessions, sp)
	}
	sort.Slice(out.Channels, func(i, j int) bool {
		return strings.ToLower(out.Channels[i].Name) < strings.ToLower(out.Channels[j].Name)
	})
	sort.Slice(out.Sessions, func(i, j int) bool {
		return strings.ToLower(out.Sessions[i].Label) < strings.ToLower(out.Sessions[j].Label)
	})
	out.Digital = h.digital
	for _, s := range h.seenTG {
		cp := *s
		out.Digital.Seen = append(out.Digital.Seen, cp)
	}
	sort.Slice(out.Digital.Seen, func(i, j int) bool {
		return out.Digital.Seen[i].LastAt.After(out.Digital.Seen[j].LastAt)
	})
	if len(out.Digital.Seen) > 32 {
		out.Digital.Seen = out.Digital.Seen[:32]
	}
	return out
}
