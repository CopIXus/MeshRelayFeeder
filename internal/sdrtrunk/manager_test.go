package sdrtrunk

import (
	"os/exec"
	"testing"
)

func TestClearStaleLockedNoProcess(t *testing.T) {
	m := &Manager{running: true}
	m.clearStaleLocked()
	if m.running {
		t.Fatal("expected running=false when cmd has no live process")
	}
}

func TestClearStaleLockedNilCmd(t *testing.T) {
	m := &Manager{running: true, cmd: nil}
	m.clearStaleLocked()
	if m.running {
		t.Fatal("expected running=false with nil cmd")
	}
}

func TestLogRingTrim(t *testing.T) {
	r := newLogRing(3)
	for i := 0; i < 5; i++ {
		_, _ = r.Write([]byte("line\n"))
	}
	tail := r.Tail()
	if len(tail) != 3 {
		t.Fatalf("want 3 lines, got %d", len(tail))
	}
}

func TestApplyExitIgnoresStaleCmd(t *testing.T) {
	old := exec.Command("go", "version")
	cur := exec.Command("go", "version")
	m := &Manager{
		cmd:     cur,
		running: true,
		detail:  "current",
	}
	m.applyExitLocked(old, nil)
	if !m.running {
		t.Fatal("stale exit must not clear running")
	}
	if m.detail != "current" {
		t.Fatalf("stale exit must not change detail, got %q", m.detail)
	}
	m.applyExitLocked(cur, nil)
	if m.running {
		t.Fatal("expected running=false after current process exit")
	}
}