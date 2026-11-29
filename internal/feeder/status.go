package feeder

import (
	"sync"
	"time"
)

// StatusSnapshot is exported as JSON on the console.
type StatusSnapshot struct {
	StartedAt time.Time       `json:"started_at"`
	Channels  []ChannelStatus `json:"channels"`
	Sessions  []SessionStatus `json:"sessions"`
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
	FramesSent        uint64    `json:"frames_sent"`
	PCMBytes          uint64    `json:"pcm_bytes"`
}

// SessionStatus is one MRS1 login.
type SessionStatus struct {
	Label   string `json:"label"`
	Server  string `json:"server"`
	Channel string `json:"channel_id"`
	Kind    string `json:"kind"` // lmr | zello
	Online  bool   `json:"online"`
}

// StatusHub is a thread-safe status store.
type StatusHub struct {
	mu       sync.RWMutex
	started  time.Time
	channels map[string]*ChannelStatus
	sessions map[string]*SessionStatus
}

// NewStatusHub creates an empty hub.
func NewStatusHub() *StatusHub {
	return &StatusHub{
		started:  time.Now().UTC(),
		channels: map[string]*ChannelStatus{},
		sessions: map[string]*SessionStatus{},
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
	h.channels[id] = &ChannelStatus{
		ID: id, Name: name, Enabled: enabled, NeedsSecondDongle: needsSecond,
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

// SetTone updates tone open/closed.
func (h *StatusHub) SetTone(id string, open bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, ok := h.channels[id]; ok {
		c.ToneOpen = open
	}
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

// SetOnline updates a session's online flag.
func (h *StatusHub) SetOnline(key string, online bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s, ok := h.sessions[key]; ok {
		s.Online = online
	}
}

// Snapshot copies current state.
func (h *StatusHub) Snapshot() StatusSnapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := StatusSnapshot{StartedAt: h.started}
	for _, c := range h.channels {
		cp := *c
		out.Channels = append(out.Channels, cp)
	}
	for _, s := range h.sessions {
		sp := *s
		out.Sessions = append(out.Sessions, sp)
	}
	return out
}
