package feeder

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
)

// ErrNeedsRestart means the feeder process must restart to apply the change.
var ErrNeedsRestart = errors.New("configuration change requires process restart")

// ClassifyApply reports whether newCfg can be applied in-process.
// Returns nil when only UI / auth / power-threshold fields changed; otherwise ErrNeedsRestart.
func ClassifyApply(oldCfg, newCfg *config.Config) error {
	if oldCfg == nil || newCfg == nil {
		return ErrNeedsRestart
	}
	if reloadOnlyDiff(oldCfg, newCfg) {
		return nil
	}
	return ErrNeedsRestart
}

// ApplyConfig swaps the in-memory config and reports whether a full process restart is needed.
func (f *Feeder) ApplyConfig(newCfg *config.Config) error {
	if newCfg == nil {
		return errors.New("nil config")
	}
	err := ClassifyApply(f.cfg, newCfg)
	f.mu.Lock()
	f.cfg = newCfg
	f.mu.Unlock()
	return err
}

func reloadOnlyDiff(a, b *config.Config) bool {
	oa := stripHotReloadFields(cloneConfig(a))
	ob := stripHotReloadFields(cloneConfig(b))
	ja, err := json.Marshal(oa)
	if err != nil {
		return false
	}
	jb, err := json.Marshal(ob)
	if err != nil {
		return false
	}
	return bytes.Equal(ja, jb)
}

func cloneConfig(c *config.Config) config.Config {
	if c == nil {
		return config.Config{}
	}
	out := *c
	if len(c.Channels) > 0 {
		out.Channels = append([]config.Channel(nil), c.Channels...)
	}
	if len(c.Servers) > 0 {
		out.Servers = make([]config.Server, len(c.Servers))
		for i := range c.Servers {
			out.Servers[i] = c.Servers[i]
			out.Servers[i].Feeds = append([]config.Feed(nil), c.Servers[i].Feeds...)
		}
	}
	if len(c.SDR.Devices) > 0 {
		out.SDR.Devices = append([]config.SDRDevice(nil), c.SDR.Devices...)
	}
	if len(c.Digital.Routes) > 0 {
		out.Digital.Routes = append([]config.DigitalRoute(nil), c.Digital.Routes...)
	}
	if len(c.Systems) > 0 {
		out.Systems = append([]config.RadioSystem(nil), c.Systems...)
	}
	if len(c.Receivers) > 0 {
		out.Receivers = append([]config.Receiver(nil), c.Receivers...)
	}
	if len(c.TAK.Allowlist) > 0 {
		out.TAK.Allowlist = append([]string(nil), c.TAK.Allowlist...)
	}
	return out
}

func stripHotReloadFields(c config.Config) config.Config {
	c.UITitle = ""
	c.ConsolePassword = ""
	c.PowerMinVolts = 0
	c.PowerMinAmps = 0
	return c
}