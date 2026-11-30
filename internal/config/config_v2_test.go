package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateV2FromExample(t *testing.T) {
	root := filepath.Join("..", "..", "config.example.json")
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Systems) != 1 {
		t.Fatalf("want 1 system, got %d", len(cfg.Systems))
	}
	sys := cfg.Systems[0]
	if sys.Protocol != "dmr" || sys.Kind != "conventional" {
		t.Fatalf("system: %+v", sys)
	}
	if len(sys.FrequenciesMHz) == 0 {
		t.Fatal("expected frequencies from digital channels")
	}
	pd := cfg.ChannelByID("city_police")
	if pd == nil {
		t.Fatal("city_police missing")
	}
	if pd.SystemID == "" {
		t.Fatal("expected system_id on digital channel")
	}
	if pd.Talkgroup != "1" {
		t.Fatalf("talkgroup want 1, got %q", pd.Talkgroup)
	}
	fire := cfg.ChannelByID("city_fire")
	if fire == nil || fire.Talkgroup != "4" {
		t.Fatalf("city_fire talkgroup: %+v", fire)
	}
	if len(cfg.Receivers) != 2 {
		t.Fatalf("want 2 receivers, got %d", len(cfg.Receivers))
	}
	if cfg.Receivers[0].Profile != "rtlsdr" {
		t.Fatalf("receiver profile: %+v", cfg.Receivers[0])
	}
}

func TestPublicBlanksMeshPassword(t *testing.T) {
	c := &Config{
		Channels: []Channel{{
			ID: "x", Name: "X", ToneType: "none", MeshPassword: "secret",
		}},
	}
	c.applyDefaults()
	pub := c.Public()
	if pub.Channels[0].MeshPassword != "" {
		t.Fatal("mesh password should be blanked")
	}
}

func TestValidateDuplicateSystemAndReceiver(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dup.json")
	body := `{
	  "channels":[{"id":"a","name":"A","tone_type":"none","pcm_listen":"127.0.0.1:9"}],
	  "systems":[{"id":"s1","protocol":"dmr","kind":"conventional"},{"id":"s1","protocol":"dmr","kind":"conventional"}],
	  "receivers":[{"serial":"abc","profile":"rtlsdr"},{"serial":"abc","profile":"rtlsdr"}]
	}`
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected duplicate validation error")
	}
}

func TestSaveWritesBackupOnV2Migrate(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("..", "..", "config.example.json")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.v2Migrated {
		t.Fatal("expected v2 migration flag")
	}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	bak := path + ".bak"
	if _, err := os.Stat(bak); err != nil {
		t.Fatalf("expected backup: %v", err)
	}
}