package feeder

import (
	"errors"
	"testing"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
)

func baseCfg() *config.Config {
	return &config.Config{
		StatusListen: "127.0.0.1:8820",
		OpusHz:       16000,
		Channels: []config.Channel{{
			ID: "ch1", Name: "Test", ToneType: "none", PCMListen: "127.0.0.1:5001", Enabled: true,
		}},
		Servers: []config.Server{{ID: "s1", Host: "h", Port: 5000, Agency: "a"}},
	}
}

func TestClassifyApply_hotReloadOnly(t *testing.T) {
	old := baseCfg()
	old.UITitle = "Alpha"
	old.ConsolePassword = "secret"
	old.PowerMinVolts = 4.8
	old.PowerMinAmps = 2.5

	new := cloneConfigPtr(old)
	new.UITitle = "Beta"
	new.ConsolePassword = "other"
	new.PowerMinVolts = 4.9
	new.PowerMinAmps = 3.0

	if err := ClassifyApply(old, new); err != nil {
		t.Fatalf("expected hot reload, got %v", err)
	}
}

func TestClassifyApply_channelChangeNeedsRestart(t *testing.T) {
	old := baseCfg()
	new := cloneConfigPtr(old)
	new.Channels[0].PCMListen = "127.0.0.1:5002"

	err := ClassifyApply(old, new)
	if !errors.Is(err, ErrNeedsRestart) {
		t.Fatalf("expected ErrNeedsRestart, got %v", err)
	}
}

func TestClassifyApply_serverHostNeedsRestart(t *testing.T) {
	old := baseCfg()
	new := cloneConfigPtr(old)
	new.Servers[0].Host = "other.example"

	if !errors.Is(ClassifyApply(old, new), ErrNeedsRestart) {
		t.Fatal("expected restart for server host change")
	}
}

func TestClassifyApply_takChangeNeedsRestart(t *testing.T) {
	old := baseCfg()
	new := cloneConfigPtr(old)
	new.TAK.Enabled = true
	new.TAK.Host = "tak.example"

	if !errors.Is(ClassifyApply(old, new), ErrNeedsRestart) {
		t.Fatal("expected restart for TAK change")
	}
}

func TestClassifyApply_sdrtrunkChangeNeedsRestart(t *testing.T) {
	old := baseCfg()
	new := cloneConfigPtr(old)
	new.SDRTrunk.Enabled = true

	if !errors.Is(ClassifyApply(old, new), ErrNeedsRestart) {
		t.Fatal("expected restart for sdrtrunk change")
	}
}

func TestApplyConfig_updatesCfgWithoutRestart(t *testing.T) {
	old := baseCfg()
	f := &Feeder{cfg: old}
	new := cloneConfigPtr(old)
	new.UITitle = "New Title"

	if err := f.ApplyConfig(new); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	if f.Config().UITitle != "New Title" {
		t.Fatalf("cfg not updated: %q", f.Config().UITitle)
	}
}

func cloneConfigPtr(c *config.Config) *config.Config {
	cp := cloneConfig(c)
	return &cp
}