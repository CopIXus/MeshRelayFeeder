package sdrtrunk

import (
	"os"
	"strings"
	"testing"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
)

func TestSystemsFromConfigConventionalPerFreq(t *testing.T) {
	systems := SystemsFromConfig([]config.RadioSystem{{
		ID:             "city",
		Name:           "City DMR",
		Protocol:       "dmr",
		Kind:           "conventional",
		FrequenciesMHz: []float64{155.415, 154.905},
	}})
	if len(systems) != 2 {
		t.Fatalf("want 2 playlist rows, got %d", len(systems))
	}
	if systems[0].FrequenciesHz[0] != 155415000 {
		t.Fatalf("freq hz: %d", systems[0].FrequenciesHz[0])
	}
	if systems[0].Protocol != "DMR" {
		t.Fatalf("protocol: %q", systems[0].Protocol)
	}
}

func TestSystemsFromConfigTrunkedMultiControl(t *testing.T) {
	systems := SystemsFromConfig([]config.RadioSystem{{
		ID:         "county",
		Name:       "County P25",
		Protocol:   "p25",
		Kind:       "trunked",
		ControlMHz: []float64{851.0125, 851.5125},
	}})
	if len(systems) != 1 {
		t.Fatalf("want 1 trunked row, got %d", len(systems))
	}
	if len(systems[0].FrequenciesHz) != 2 {
		t.Fatalf("controls: %v", systems[0].FrequenciesHz)
	}
	if systems[0].Protocol != "P25" {
		t.Fatalf("protocol: %q", systems[0].Protocol)
	}
	dir := t.TempDir()
	path := dir + "/playlist.xml"
	if err := WritePlaylist(path, systems); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(path)
	if !strings.Contains(string(body), "sourceConfigTunerMultipleFrequency") {
		t.Fatal("expected multi-frequency tuner source")
	}
	if !strings.Contains(string(body), "decodeConfigP25Phase1") {
		t.Fatal("expected P25 decode config")
	}
}

func TestResolvePlaylistSystemsFallback(t *testing.T) {
	got := ResolvePlaylistSystems(nil)
	if len(got) != len(ElizabethtonDMR()) {
		t.Fatalf("fallback: %+v", got)
	}
}