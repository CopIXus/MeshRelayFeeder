package proc

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Spec describes a child process to supervise.
type Spec struct {
	Name string
	Path string
	Args []string
	Env  []string
	Dir  string
}

// Handle is a started supervised child process.
type Handle struct {
	spec    Spec
	cmd     *exec.Cmd
	log     *log.Logger
	ring    *logRing
	mu      sync.Mutex
	stopCh  chan struct{}
	doneCh  chan struct{}
	running atomic.Bool

	restartMu   sync.Mutex
	restarts    int
	maxRestarts int
	minBackoff  time.Duration
	maxBackoff  time.Duration
}

// Start launches spec and tees stdout/stderr into an internal log ring.
func Start(spec Spec, lg *log.Logger) (*Handle, error) {
	if spec.Path == "" {
		return nil, fmt.Errorf("proc %q: empty path", spec.Name)
	}
	h := &Handle{
		spec:        spec,
		log:         lg,
		ring:        newLogRing(defaultLogRingLines),
		stopCh:      make(chan struct{}),
		doneCh:      make(chan struct{}),
		maxRestarts: 25,
		minBackoff:  time.Second,
		maxBackoff:  30 * time.Second,
	}
	if err := h.startOnce(); err != nil {
		return nil, err
	}
	go h.waitLoop()
	return h, nil
}

func (h *Handle) startOnce() error {
	cmd := exec.Command(h.spec.Path, h.spec.Args...)
	cmd.Dir = h.spec.Dir
	if len(h.spec.Env) > 0 {
		cmd.Env = append(os.Environ(), h.spec.Env...)
	}
	w := io.MultiWriter(h.ring)
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("proc %q start: %w", h.spec.Name, err)
	}
	h.mu.Lock()
	h.cmd = cmd
	h.mu.Unlock()
	h.running.Store(true)
	if h.log != nil {
		h.log.Printf("proc %s started pid=%d", h.spec.Name, cmd.Process.Pid)
	}
	return nil
}

func (h *Handle) waitLoop() {
	defer close(h.doneCh)
	backoff := h.minBackoff
	for {
		h.mu.Lock()
		cmd := h.cmd
		h.mu.Unlock()
		if cmd == nil {
			return
		}
		err := cmd.Wait()
		h.running.Store(false)
		select {
		case <-h.stopCh:
			return
		default:
		}
		if h.log != nil && err != nil {
			h.log.Printf("proc %s exited: %v", h.spec.Name, err)
		}
		select {
		case <-h.stopCh:
			return
		case <-time.After(backoff):
		}
		h.restartMu.Lock()
		if h.restarts >= h.maxRestarts {
			h.restartMu.Unlock()
			if h.log != nil {
				h.log.Printf("proc %s: max restarts (%d) reached", h.spec.Name, h.maxRestarts)
			}
			return
		}
		h.restarts++
		h.restartMu.Unlock()
		if err := h.startOnce(); err != nil {
			if h.log != nil {
				h.log.Printf("proc %s restart: %v", h.spec.Name, err)
			}
			backoff *= 2
			if backoff > h.maxBackoff {
				backoff = h.maxBackoff
			}
			continue
		}
		backoff = h.minBackoff
	}
}

// Stop terminates the child and disables automatic restart.
func (h *Handle) Stop() {
	select {
	case <-h.stopCh:
		return
	default:
		close(h.stopCh)
	}
	h.mu.Lock()
	cmd := h.cmd
	h.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		deadline := time.After(3 * time.Second)
		select {
		case <-h.doneCh:
		case <-deadline:
			_ = cmd.Process.Kill()
			<-h.doneCh
		}
	}
	h.running.Store(false)
}

// Running reports whether the supervised process is alive.
func (h *Handle) Running() bool {
	if !h.running.Load() {
		return false
	}
	h.mu.Lock()
	cmd := h.cmd
	h.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return false
	}
	if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return cmd.Process.Signal(syscall.Signal(0)) == nil
}

// Wait blocks until the handle is fully stopped (Stop was called and child reaped).
func (h *Handle) Wait() {
	<-h.doneCh
}

// LogTail returns recent stdout/stderr lines from the child.
func (h *Handle) LogTail() []string {
	if h.ring == nil {
		return nil
	}
	return h.ring.Tail()
}

// Name returns the spec name.
func (h *Handle) Name() string { return h.spec.Name }

// Restart kills the current child so the supervise loop starts it again (unless Stop was called).
func (h *Handle) Restart() error {
	select {
	case <-h.stopCh:
		return fmt.Errorf("proc %s: stopped", h.spec.Name)
	default:
	}
	h.mu.Lock()
	cmd := h.cmd
	h.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		return cmd.Process.Kill()
	}
	return h.startOnce()
}