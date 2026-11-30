package feeder

import (
	"testing"
	"time"
)

func TestSnapshotSortsByName(t *testing.T) {
	h := NewStatusHub()
	h.EnsureChannel("z", "Zebra", true, false)
	h.EnsureChannel("a", "Alpha", true, false)
	h.EnsureChannel("m", "Mike", true, false)
	h.EnsureSession("2", "bravo", "s", "a", "lmr")
	h.EnsureSession("1", "alpha", "s", "z", "lmr")
	snap := h.Snapshot()
	if snap.Channels[0].Name != "Alpha" || snap.Channels[2].Name != "Zebra" {
		t.Fatalf("channels %#v", snap.Channels)
	}
	if snap.Sessions[0].Label != "alpha" || snap.Sessions[1].Label != "bravo" {
		t.Fatalf("sessions %#v", snap.Sessions)
	}
}

func TestCallStatsAndUnit(t *testing.T) {
	h := NewStatusHub()
	h.EnsureChannel("a", "Alpha", true, false)
	h.SetTone("a", true)
	h.NoteUnitID("a", "1421")
	time.Sleep(2 * time.Millisecond)
	h.SetTone("a", false)
	snap := h.Snapshot()
	c := snap.Channels[0]
	if c.Calls != 1 || c.LastUnitAt.IsZero() || c.LastCallMS <= 0 {
		t.Fatalf("%+v", c)
	}
}
