package tak

import (
	"strings"
	"testing"
	"time"
)

func TestBuildDetectionCoT(t *testing.T) {
	when := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	xml := BuildDetectionCoT(Location{
		RadioID:    "12345",
		Callsign:   "EPD-12345",
		Lat:        36.34,
		Lon:        -82.21,
		AltitudeM:  100,
		ObservedAt: when,
		SystemID:   "elizabethton",
	})
	if !strings.Contains(xml, `type="a-n-G"`) {
		t.Fatalf("missing type: %s", xml)
	}
	if !strings.Contains(xml, "MeshRelayFeeder-elizabethton-12345") {
		t.Fatalf("missing uid: %s", xml)
	}
}

func TestBuildHeartbeatCoT(t *testing.T) {
	xml := BuildHeartbeatCoT("ping-uid")
	if !strings.Contains(xml, `type="a-f-G-U-C"`) {
		t.Fatalf("missing heartbeat type: %s", xml)
	}
	if !strings.Contains(xml, "ping-uid") {
		t.Fatal("missing uid")
	}
}