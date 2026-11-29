package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadExample(t *testing.T) {
	root := filepath.Join("..", "..", "config.example.json")
	cfg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Channels) != 4 {
		t.Fatalf("want 4 channels, got %d", len(cfg.Channels))
	}
	det := cfg.ChannelByID("dispatch")
	if det == nil || det.Name != "Agency Dispatch" {
		t.Fatalf("dispatch channel name: %+v", det)
	}
	if cfg.OpusHz != 16000 || cfg.PreRollMS != 250 || cfg.HangMS != 1000 {
		t.Fatalf("defaults: %+v", cfg)
	}
}

func TestRejectBadZelloChannel(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	body := `{
	  "channels":[{"id":"a","name":"A","tone_type":"none","pcm_listen":"127.0.0.1:9"}],
	  "servers":[{"id":"s","host":"h","agency":"a","feeds":[
	    {"channel_id":"a","lmr_username":"u","lmr_password":"p",
	     "zello_username":"z","zello_password":"p","zello_mesh_channel":10}
	  ]}]
	}`
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for zello mesh channel outside 150-199")
	}
}
