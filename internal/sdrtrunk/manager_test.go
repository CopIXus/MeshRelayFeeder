package sdrtrunk

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStartDoesNotDeadlockWhenNotInstalled(t *testing.T) {
	m := &Manager{DataDir: t.TempDir()}
	done := make(chan error, 1)
	go func() { done <- m.Start() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected not-installed error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Start deadlocked (nested mutex)")
	}
}

func TestStartDoesNotDeadlockWhenInstalled(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "sdrtrunk", "app", "lib")
	if err := os.MkdirAll(lib, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "sdr-trunk-test.jar"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	m := &Manager{DataDir: dir}
	done := make(chan error, 1)
	go func() { done <- m.Start() }()
	select {
	case <-done:
		// Launch may fail without a real JRE — must not hang.
	case <-time.After(3 * time.Second):
		t.Fatal("Start deadlocked (nested mutex)")
	}
}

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