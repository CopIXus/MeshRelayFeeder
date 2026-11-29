package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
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
		if ch.Enabled && c.InjectWAV == "" && ch.PCMListen == "" {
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
	out.Channels = append([]Channel(nil), c.Channels...)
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
