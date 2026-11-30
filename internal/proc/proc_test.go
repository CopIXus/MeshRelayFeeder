package proc

import (
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStartStop(t *testing.T) {
	spec := sleepSpec(1)
	h, err := Start(spec, log.New(os.Stderr, "test ", log.LstdFlags))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !h.Running() {
		t.Fatal("expected running")
	}
	time.Sleep(50 * time.Millisecond)
	h.Stop()
	h.Wait()
	if h.Running() {
		t.Fatal("expected stopped")
	}
}

func TestLogTailCapturesOutput(t *testing.T) {
	spec := echoSpec("hello-proc")
	h, err := Start(spec, nil)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer h.Stop()
	deadline := time.After(3 * time.Second)
	for {
		tail := h.LogTail()
		if len(tail) > 0 {
			found := false
			for _, line := range tail {
				if line == "hello-proc" || contains(line, "hello-proc") {
					found = true
					break
				}
			}
			if found {
				return
			}
		}
		select {
		case <-deadline:
			t.Fatalf("no log output; tail=%v", tail)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func sleepSpec(sec int) Spec {
	s := strconv.Itoa(sec)
	if runtime.GOOS == "windows" {
		return Spec{Name: "sleep", Path: "ping", Args: []string{"127.0.0.1", "-n", strconv.Itoa(sec + 1)}}
	}
	return Spec{Name: "sleep", Path: "sleep", Args: []string{s}}
}

func echoSpec(msg string) Spec {
	if runtime.GOOS == "windows" {
		return Spec{Name: "echo", Path: "cmd", Args: []string{"/c", "echo", msg}}
	}
	return Spec{Name: "echo", Path: "sh", Args: []string{"-c", "echo " + msg}}
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}