package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the feeder configuration file.
type Config struct {
	StatusListen    string `json:"status_listen"`
	ConsolePassword string `json:"console_password,omitempty"`
	OpusHz          int    `json:"opus_hz"`
	PreRollMS       int    `json:"preroll_ms"`
	HangMS          int    `json:"hang_ms"`
	Channels        []Channel `json:"channels"`
	Servers         []Server  `json:"servers"`
	SDR             SDRConfig `json:"sdr"`
	InjectWAV       string    `json:"inject_wav,omitempty"`
	InjectChannel   string    `json:"inject_channel,omitempty"`
	// UITitle is the name shown in the console header. Empty uses "MeshRelay Feeder".
	UITitle string `json:"ui_title,omitempty"`
	// PowerMinVolts / PowerMinAmps are supply floors. 0 uses 4.80 V and 2.50 A.
	PowerMinVolts float64 `json:"power_min_volts,omitempty"`
	PowerMinAmps  float64 `json:"power_min_amps,omitempty"`
	// Digital is in-process SDRTrunk talkgroup audio → MeshRelay LMR (no rtl_airband).
	Digital DigitalConfig `json:"digital,omitempty"`
	// TAK publishes allowlisted radio GPS from SDRTrunk geo export.
	TAK TAKConfig `json:"tak,omitempty"`
	// SDRTrunk runs the CopIXus fork under this feeder (DMR/P25 decode).
	SDRTrunk SDRTrunkConfig `json:"sdrtrunk,omitempty"`
	// Systems are DMR/P25 radio systems (v2).
	Systems []RadioSystem `json:"systems,omitempty"`
	// Receivers are physical SDR sticks keyed by USB serial (v2).
	Receivers []Receiver `json:"receivers,omitempty"`

	v2Migrated bool `json:"-"` // set when v1 fields were upgraded on load
}

// RadioSystem is a trunked or conventional digital system definition.
type RadioSystem struct {
	ID             string    `json:"id"`
	Name           string    `json:"name,omitempty"`
	Protocol       string    `json:"protocol"` // dmr | p25
	Kind           string    `json:"kind"`     // conventional | trunked
	FrequenciesMHz []float64 `json:"frequencies_mhz,omitempty"`
	ControlMHz     []float64 `json:"control_mhz,omitempty"`
	VoiceMHz       []float64 `json:"voice_mhz,omitempty"`
}

// Receiver is one USB SDR with tuning parameters (v2 inventory).
type Receiver struct {
	Serial    string  `json:"serial"`
	Label     string  `json:"label,omitempty"`
	Profile   string  `json:"profile"` // rtlsdr | airspy_mini | airspy_r2
	Role      string  `json:"role,omitempty"`
	Gain      float64 `json:"gain,omitempty"`
	PPM       float64 `json:"ppm,omitempty"`
	CenterMHz float64 `json:"center_mhz,omitempty"`
	Locked    bool    `json:"locked,omitempty"`
}

// TAKConfig is Samsung (or other) TAK Server streaming for radio GPS.
type TAKConfig struct {
	Enabled    bool     `json:"enabled"`
	Host       string   `json:"host,omitempty"`
	Port       int      `json:"port,omitempty"`
	CertFile   string   `json:"cert_file,omitempty"`
	KeyFile    string   `json:"key_file,omitempty"`
	CAFile     string   `json:"ca_file,omitempty"`
	Insecure   bool     `json:"insecure_skip_verify,omitempty"`
	Allowlist  []string `json:"allowlist,omitempty"`
	Callsign   string   `json:"callsign,omitempty"`
	SystemID   string   `json:"system_id,omitempty"`
	EnrolledAt string   `json:"enrolled_at,omitempty"`
	CertExpiry string   `json:"cert_expiry,omitempty"`
}

// SDRTrunkConfig controls the embedded decoder.
type SDRTrunkConfig struct {
	Enabled bool   `json:"enabled"`
	DataDir string `json:"data_dir,omitempty"` // default /var/lib/meshrelay-feeder
	AutoStart bool `json:"auto_start"`
}

// DigitalConfig ingests sdr2tak.audio.v1 PCM from SDRTrunk (:29502) and maps talkgroups to channels.
type DigitalConfig struct {
	Enabled   bool           `json:"enabled"`
	AudioHost string         `json:"audio_host,omitempty"` // default 127.0.0.1
	AudioPort int            `json:"audio_port,omitempty"` // default 29502
	Routes    []DigitalRoute `json:"routes,omitempty"`
	// DebugWAVDir, when set, writes one raw decoder PCM WAV per finished digital call.
	DebugWAVDir string `json:"debug_wav_dir,omitempty"`
}

// DigitalRoute maps an SDRTrunk talkgroup id onto a feeder channel (LMR feed).
type DigitalRoute struct {
	Talkgroup string `json:"talkgroup"` // e.g. "1" or "TG1"
	ChannelID string `json:"channel_id"`
	Label     string `json:"label,omitempty"`
	SystemID  string `json:"system_id,omitempty"` // optional RadioSystem.id scope
}

// SDRConfig describes how rtl_airband should be generated.
type SDRConfig struct {
	// Mode: "rtl" (default) or "airspy" — default for new devices without their own mode.
	Mode string `json:"mode,omitempty"`
	// Devices is one row per physical dongle (preferred).
	Devices []SDRDevice `json:"devices,omitempty"`
	// Legacy single-pair fields — migrated into Devices on load.
	PrimaryCenterMHz   float64 `json:"primary_center_mhz,omitempty"`
	SecondaryCenterMHz float64 `json:"secondary_center_mhz,omitempty"`
	Gain               float64 `json:"gain,omitempty"`
}

// SDRDevice is one tuner stick.
type SDRDevice struct {
	ID        string  `json:"id"` // stable key: "0", "1", or USB serial
	Label     string  `json:"label,omitempty"`
	Serial    string  `json:"serial,omitempty"`
	Mode      string  `json:"mode,omitempty"` // rtl | airspy
	CenterMHz float64 `json:"center_mhz"`
	Gain      float64 `json:"gain"`
}

// Channel is one conventional analog receive channel.
type Channel struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Frequency float64 `json:"frequency_mhz"`
	Mode      string  `json:"mode"`      // NFM
	ToneType  string  `json:"tone_type"` // ctcss | dcs | none
	ToneHz    float64 `json:"tone_hz,omitempty"`
	DCSCode   string  `json:"dcs_code,omitempty"`
	PCMListen string  `json:"pcm_listen"` // host:port for rtl_airband UDP PCM
	PCMRate   int     `json:"pcm_rate"`   // typically 16000

	// Enabled controls live capture. False = configured but not demodulated.
	Enabled bool `json:"enabled"`
	// DeviceID selects which SDRDevices entry receives this channel.
	DeviceID string `json:"device_id,omitempty"`
	// DeviceIndex is the legacy numeric index; migrated into DeviceID on load.
	DeviceIndex int `json:"device_index,omitempty"`
	// NeedsSecondDongle marks channels outside the primary RTL span.
	NeedsSecondDongle bool `json:"needs_second_dongle,omitempty"`
	// Digital marks talkgroup audio from RadioTAK (no rtl_airband PCM port).
	Digital bool `json:"digital,omitempty"`

	SystemID     string `json:"system_id,omitempty"`
	Talkgroup    string `json:"talkgroup,omitempty"`
	Priority     int    `json:"priority,omitempty"`
	MeshServer   string `json:"mesh_server,omitempty"`
	MeshUsername string `json:"mesh_username,omitempty"`
	MeshPassword string `json:"mesh_password,omitempty"`

	// TAK pin (shown in console; applied on MeshRelay LMR bridge).
	Lat     *float64 `json:"lat,omitempty"`
	Lon     *float64 `json:"lon,omitempty"`
	Address string   `json:"address,omitempty"`
}

// Server is one MeshRelayServer destination.
type Server struct {
	ID     string `json:"id"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Agency string `json:"agency"`
	SPKHex string `json:"spk,omitempty"`
	Feeds  []Feed `json:"feeds"`
}

// Feed maps a local channel onto LMR gateway and optional Zello inject sessions.
type Feed struct {
	ChannelID string `json:"channel_id"`

	LMRUsername string `json:"lmr_username"`
	LMRPassword string `json:"lmr_password"`

	ZelloUsername string `json:"zello_username,omitempty"`
	ZelloPassword string `json:"zello_password,omitempty"`
	ZelloMeshCh   int    `json:"zello_mesh_channel,omitempty"`
}

// Load reads and validates a JSON config file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Save writes the config atomically with mode 0600.
func Save(path string, c *Config) error {
	c.applyDefaults()
	if c.v2Migrated {
		bak := path + ".bak"
		if _, err := os.Stat(bak); os.IsNotExist(err) {
			if prev, err := os.ReadFile(path); err == nil && len(prev) > 0 {
				_ = os.WriteFile(bak, prev, 0600)
			}
		}
	}
	c.SDR.SyncLegacyFields()
	for i := range c.Channels {
		ch := &c.Channels[i]
		if ch.DeviceID != "" {
			if n, err := strconv.Atoi(ch.DeviceID); err == nil {
				ch.DeviceIndex = n
			}
		}
	}
	if err := c.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (c *Config) applyDefaults() {
	if c.StatusListen == "" {
		c.StatusListen = "0.0.0.0:8820"
	}
	if c.OpusHz == 0 {
		c.OpusHz = 16000
	}
	if c.PreRollMS == 0 {
		c.PreRollMS = 250
	}
	if c.HangMS == 0 {
		c.HangMS = 1000
	}
	if c.SDR.Mode == "" {
		c.SDR.Mode = "rtl"
	}
	if c.SDR.Gain == 0 {
		c.SDR.Gain = 32.8
	}
	if c.SDR.PrimaryCenterMHz == 0 {
		c.SDR.PrimaryCenterMHz = 154.0
	}
	if c.SDR.SecondaryCenterMHz == 0 {
		c.SDR.SecondaryCenterMHz = 151.0
	}
	c.SDR.migrateDevices()
	if c.PowerMinVolts == 0 {
		c.PowerMinVolts = 4.80
	}
	if c.PowerMinAmps == 0 {
		c.PowerMinAmps = 2.50
	}
	for i := range c.Channels {
		ch := &c.Channels[i]
		if ch.PCMRate == 0 {
			ch.PCMRate = 16000
		}
		if ch.Mode == "" {
			ch.Mode = "NFM"
		}
		if ch.DeviceID == "" {
			ch.DeviceID = strconv.Itoa(ch.DeviceIndex)
		}
	}
	for i := range c.Servers {
		if c.Servers[i].Port == 0 {
			c.Servers[i].Port = 5000
		}
	}
	if c.Digital.AudioHost == "" {
		c.Digital.AudioHost = "127.0.0.1"
	}
	if c.Digital.AudioPort == 0 {
		c.Digital.AudioPort = 29502
	}
	if c.TAK.Port == 0 {
		c.TAK.Port = 8089
	}
	if c.SDRTrunk.DataDir == "" {
		c.SDRTrunk.DataDir = "/var/lib/meshrelay-feeder"
	}
	c.migrateV2()
}

func (c *Config) migrateV2() {
	migrated := false
	if len(c.Systems) == 0 {
		var digital []Channel
		freqSet := map[float64]bool{}
		var firstName string
		for _, ch := range c.Channels {
			if !ch.Digital {
				continue
			}
			digital = append(digital, ch)
			if ch.Frequency > 0 {
				freqSet[ch.Frequency] = true
			}
			if firstName == "" {
				firstName = ch.Name
			}
		}
		if len(digital) > 0 {
			sysID := deriveSystemID(digital[0])
			sysName := firstName
			if sysName == "" {
				sysName = "Digital"
			}
			var freqs []float64
			for f := range freqSet {
				freqs = append(freqs, f)
			}
			sortFloat64s(freqs)
			if len(freqs) == 0 {
				freqs = []float64{155.415}
			}
			c.Systems = []RadioSystem{{
				ID:             sysID,
				Name:           sysName,
				Protocol:       "dmr",
				Kind:           "conventional",
				FrequenciesMHz: freqs,
			}}
			migrated = true
			for i := range c.Channels {
				ch := &c.Channels[i]
				if !ch.Digital {
					continue
				}
				if ch.SystemID == "" {
					ch.SystemID = sysID
				}
			}
		}
	}
	if len(c.Receivers) == 0 && len(c.SDR.Devices) > 0 {
		c.Receivers = make([]Receiver, 0, len(c.SDR.Devices))
		for _, d := range c.SDR.Devices {
			serial := d.Serial
			if serial == "" {
				serial = d.ID
			}
			profile := "rtlsdr"
			if d.Mode == "airspy" {
				profile = "airspy_mini"
			}
			c.Receivers = append(c.Receivers, Receiver{
				Serial:    serial,
				Label:     d.Label,
				Profile:   profile,
				Gain:      d.Gain,
				CenterMHz: d.CenterMHz,
			})
		}
		migrated = true
	}
	if len(c.Systems) > 0 {
		primarySys := c.Systems[0].ID
		for _, r := range c.Digital.Routes {
			tg := strings.TrimSpace(r.Talkgroup)
			if tg == "" || r.ChannelID == "" {
				continue
			}
			for i := range c.Channels {
				ch := &c.Channels[i]
				if ch.ID != r.ChannelID {
					continue
				}
				if ch.Talkgroup == "" {
					ch.Talkgroup = tg
					migrated = true
				}
				if ch.SystemID == "" {
					ch.SystemID = primarySys
					migrated = true
				}
			}
		}
	}
	if migrated {
		c.v2Migrated = true
	}
}

func deriveSystemID(ch Channel) string {
	const fallback = "elizabethton"
	if id := strings.TrimSpace(ch.ID); id != "" {
		s := strings.ToLower(id)
		if i := strings.Index(s, "_"); i > 0 {
			return s[:i]
		}
		return s
	}
	name := strings.TrimSpace(ch.Name)
	if name == "" {
		return fallback
	}
	s := strings.ToLower(name)
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		if r == ' ' || r == '-' || r == '_' {
			return '_'
		}
		return -1
	}, s)
	s = strings.Trim(s, "_")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	if s == "" {
		return fallback
	}
	return s
}

func sortFloat64s(a []float64) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// RouteByTalkgroup finds a digital route for a talkgroup id (exact or TG-prefixed).
// When frameSystem is non-empty, prefers a route with a matching system_id, then
// falls back to routes with no system_id.
func (d *DigitalConfig) RouteByTalkgroup(tg string, frameSystem string) *DigitalRoute {
	tg = normalizeTalkgroup(tg)
	if tg == "" {
		return nil
	}
	frameSystem = strings.TrimSpace(strings.ToLower(frameSystem))
	if frameSystem != "" {
		var fallback *DigitalRoute
		for i := range d.Routes {
			r := &d.Routes[i]
			if normalizeTalkgroup(r.Talkgroup) != tg {
				continue
			}
			rid := strings.TrimSpace(strings.ToLower(r.SystemID))
			if rid == frameSystem {
				return r
			}
			if rid == "" && fallback == nil {
				fallback = r
			}
		}
		if fallback != nil {
			return fallback
		}
		return nil
	}
	for i := range d.Routes {
		if normalizeTalkgroup(d.Routes[i].Talkgroup) == tg {
			return &d.Routes[i]
		}
	}
	return nil
}

func normalizeTalkgroup(s string) string {
	s = strings.TrimSpace(strings.ToUpper(s))
	s = strings.TrimPrefix(s, "TG")
	s = strings.TrimPrefix(s, "TALKGROUP")
	return strings.TrimSpace(s)
}

func (c *Config) validate() error {
	if c.OpusHz != 16000 && c.OpusHz != 32000 {
		return fmt.Errorf("opus_hz must be 16000 or 32000")
	}
	if len(c.Channels) == 0 {
		return fmt.Errorf("at least one channel is required")
	}
	ids := map[string]bool{}
	for _, ch := range c.Channels {
		if ch.ID == "" || ch.Name == "" {
			return fmt.Errorf("channel id and name are required")
		}
		if ids[ch.ID] {
			return fmt.Errorf("duplicate channel id %q", ch.ID)
		}
		ids[ch.ID] = true
		switch ch.ToneType {
		case "ctcss", "dcs", "none":
		default:
			return fmt.Errorf("channel %s: tone_type must be ctcss, dcs, or none", ch.ID)
		}
		if ch.ToneType == "ctcss" && ch.ToneHz <= 0 {
			return fmt.Errorf("channel %s: tone_hz required for ctcss", ch.ID)
		}
		if ch.ToneType == "dcs" && ch.DCSCode == "" {
			return fmt.Errorf("channel %s: dcs_code required for dcs", ch.ID)
		}
		if ch.Enabled && !ch.Digital && c.InjectWAV == "" && ch.PCMListen == "" {
			return fmt.Errorf("channel %s: pcm_listen required when enabled", ch.ID)
		}
	}
	for _, s := range c.Servers {
		if s.ID == "" {
			return fmt.Errorf("server id is required")
		}
		// Incomplete servers are allowed (host/agency/feeds typed later in the console).
		// ActiveServers() only connects destinations that are fully filled in.
		for _, f := range s.Feeds {
			if f.ChannelID != "" && !ids[f.ChannelID] {
				return fmt.Errorf("server %s: unknown channel_id %q", s.ID, f.ChannelID)
			}
			if f.ZelloUsername != "" {
				if f.ZelloPassword == "" {
					return fmt.Errorf("server %s feed %s: zello_password required with zello_username", s.ID, f.ChannelID)
				}
				if f.ZelloMeshCh < 150 || f.ZelloMeshCh > 199 {
					return fmt.Errorf("server %s feed %s: zello_mesh_channel must be 150-199", s.ID, f.ChannelID)
				}
			}
			// Partial LMR credentials are OK to save; skipped until both are set.
			if (f.LMRUsername == "") != (f.LMRPassword == "") {
				return fmt.Errorf("server %s feed %s: lmr username and password must both be set", s.ID, f.ChannelID)
			}
		}
	}
	if c.PowerMinVolts < 3 || c.PowerMinVolts > 6 {
		return fmt.Errorf("power_min_volts must be between 3 and 6")
	}
	if c.PowerMinAmps < 0.2 || c.PowerMinAmps > 10 {
		return fmt.Errorf("power_min_amps must be between 0.2 and 10")
	}
	pcmPorts := map[string]string{}
	serverIDs := map[string]bool{}
	for _, s := range c.Servers {
		if serverIDs[s.ID] {
			return fmt.Errorf("duplicate server id %q", s.ID)
		}
		serverIDs[s.ID] = true
	}
	for _, ch := range c.Channels {
		if ch.Enabled && !ch.Digital && ch.PCMListen != "" {
			if other, ok := pcmPorts[ch.PCMListen]; ok {
				return fmt.Errorf("channels %s and %s share pcm_listen %s", other, ch.ID, ch.PCMListen)
			}
			pcmPorts[ch.PCMListen] = ch.ID
		}
	}
	sysIDs := map[string]bool{}
	for _, sys := range c.Systems {
		if sys.ID == "" {
			return fmt.Errorf("radio system id is required")
		}
		if sysIDs[sys.ID] {
			return fmt.Errorf("duplicate radio system id %q", sys.ID)
		}
		sysIDs[sys.ID] = true
		switch sys.Protocol {
		case "dmr", "p25":
		default:
			if sys.Protocol != "" {
				return fmt.Errorf("system %s: protocol must be dmr or p25", sys.ID)
			}
		}
		switch sys.Kind {
		case "conventional", "trunked", "":
		default:
			return fmt.Errorf("system %s: kind must be conventional or trunked", sys.ID)
		}
	}
	tgSeen := map[string]string{}
	for _, r := range c.Digital.Routes {
		tg := normalizeTalkgroup(r.Talkgroup)
		if tg == "" || r.ChannelID == "" {
			continue
		}
		routeKey := tg + "\x00" + strings.ToLower(strings.TrimSpace(r.SystemID))
		if prev, ok := tgSeen[routeKey]; ok {
			return fmt.Errorf("duplicate digital talkgroup %q (routes to %s and %s)", r.Talkgroup, prev, r.ChannelID)
		}
		tgSeen[routeKey] = r.ChannelID
		ch := c.ChannelByID(r.ChannelID)
		if ch == nil {
			return fmt.Errorf("digital route talkgroup %s: unknown channel_id %q", r.Talkgroup, r.ChannelID)
		}
		if !ch.Digital {
			return fmt.Errorf("digital route talkgroup %s: channel %s is not digital", r.Talkgroup, r.ChannelID)
		}
		if r.SystemID != "" && len(c.Systems) > 0 && !sysIDs[r.SystemID] {
			return fmt.Errorf("digital route talkgroup %s: unknown system_id %q", r.Talkgroup, r.SystemID)
		}
	}
	if c.Digital.Enabled && c.Digital.AudioHost != "" && c.Digital.AudioHost != "127.0.0.1" && c.Digital.AudioHost != "localhost" && c.Digital.AudioHost != "::1" {
		return fmt.Errorf("digital.audio_host must be a loopback address")
	}
	if _, err := net.ResolveTCPAddr("tcp", c.StatusListen); err != nil {
		return fmt.Errorf("status_listen: %w", err)
	}
	serialSeen := map[string]bool{}
	for _, r := range c.Receivers {
		if r.Serial == "" {
			continue
		}
		if serialSeen[r.Serial] {
			return fmt.Errorf("duplicate receiver serial %q", r.Serial)
		}
		serialSeen[r.Serial] = true
	}
	for _, ch := range c.Channels {
		if ch.SystemID != "" && len(c.Systems) > 0 && !sysIDs[ch.SystemID] {
			return fmt.Errorf("channel %s: unknown system_id %q", ch.ID, ch.SystemID)
		}
	}
	if c.TAK.Enabled {
		if strings.TrimSpace(c.TAK.Host) == "" {
			return fmt.Errorf("tak.host is required when TAK is enabled")
		}
		// Client certs may be added via enrollment after save; runtime client checks files.
	}
	return nil
}

// ActiveServers returns destinations ready to connect.
func (c *Config) ActiveServers() []Server {
	out := make([]Server, 0, len(c.Servers))
	for _, s := range c.Servers {
		if s.Host == "" || s.Agency == "" {
			continue
		}
		ready := make([]Feed, 0, len(s.Feeds))
		for _, f := range s.Feeds {
			if f.ChannelID != "" && f.LMRUsername != "" && f.LMRPassword != "" {
				ready = append(ready, f)
			}
		}
		if len(ready) == 0 {
			continue
		}
		cp := s
		cp.Feeds = ready
		out = append(out, cp)
	}
	return out
}

// PreRoll returns the configured pre-roll duration.
func (c *Config) PreRoll() time.Duration { return time.Duration(c.PreRollMS) * time.Millisecond }

// Hang returns the configured hang / relaxation duration.
func (c *Config) Hang() time.Duration { return time.Duration(c.HangMS) * time.Millisecond }

// ChannelByID looks up a channel definition.
func (c *Config) ChannelByID(id string) *Channel {
	for i := range c.Channels {
		if c.Channels[i].ID == id {
			return &c.Channels[i]
		}
	}
	return nil
}

func (s *SDRConfig) migrateDevices() {
	if len(s.Devices) > 0 {
		for i := range s.Devices {
			d := &s.Devices[i]
			if d.ID == "" {
				d.ID = strconv.Itoa(i)
			}
			if d.Mode == "" {
				d.Mode = s.Mode
				if d.Mode == "" {
					d.Mode = "rtl"
				}
			}
			if d.CenterMHz == 0 {
				if i == 0 {
					d.CenterMHz = s.PrimaryCenterMHz
				} else {
					d.CenterMHz = s.SecondaryCenterMHz
				}
			}
			if d.Gain == 0 {
				d.Gain = s.Gain
			}
			if d.Label == "" {
				d.Label = "SDR " + d.ID
			}
		}
		return
	}
	s.Devices = []SDRDevice{
		{ID: "0", Label: "Primary", Mode: s.Mode, CenterMHz: s.PrimaryCenterMHz, Gain: s.Gain},
		{ID: "1", Label: "Secondary", Mode: "rtl", CenterMHz: s.SecondaryCenterMHz, Gain: s.Gain},
	}
}

// DeviceByID looks up an SDR device row.
func (s *SDRConfig) DeviceByID(id string) *SDRDevice {
	for i := range s.Devices {
		if s.Devices[i].ID == id {
			return &s.Devices[i]
		}
	}
	return nil
}

// SyncLegacyFields copies Devices[0]/1] back into the old primary/secondary fields for older tools.
func (s *SDRConfig) SyncLegacyFields() {
	if len(s.Devices) == 0 {
		return
	}
	s.PrimaryCenterMHz = s.Devices[0].CenterMHz
	s.Gain = s.Devices[0].Gain
	if s.Devices[0].Mode != "" {
		s.Mode = s.Devices[0].Mode
	}
	if len(s.Devices) > 1 {
		s.SecondaryCenterMHz = s.Devices[1].CenterMHz
	}
}

// PublicView is the console-safe config payload.
type PublicView struct {
	Config
	ConsolePasswordSet bool `json:"console_password_set"`
}

// Public returns a copy safe for the console (passwords blanked).
func (c *Config) Public() PublicView {
	out := PublicView{ConsolePasswordSet: c.ConsolePassword != ""}
	out.Config = *c
	out.ConsolePassword = ""
	out.Channels = make([]Channel, len(c.Channels))
	copy(out.Channels, c.Channels)
	for i := range out.Channels {
		out.Channels[i].MeshPassword = ""
	}
	out.Servers = make([]Server, len(c.Servers))
	for i, s := range c.Servers {
		out.Servers[i] = s
		out.Servers[i].Feeds = make([]Feed, len(s.Feeds))
		for j, f := range s.Feeds {
			f.LMRPassword = ""
			f.ZelloPassword = ""
			out.Servers[i].Feeds[j] = f
		}
	}
	return out
}
