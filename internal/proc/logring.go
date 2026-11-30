package proc

import (
	"bytes"
	"sync"
)

const defaultLogRingLines = 200

// logRing keeps the last N lines of process output for status / debugging.
type logRing struct {
	mu      sync.Mutex
	max     int
	lines   []string
	partial []byte
}

func newLogRing(maxLines int) *logRing {
	if maxLines <= 0 {
		maxLines = defaultLogRingLines
	}
	return &logRing{max: maxLines}
}

func (r *logRing) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.partial = append(r.partial, p...)
	for {
		i := bytes.IndexByte(r.partial, '\n')
		if i < 0 {
			break
		}
		line := string(r.partial[:i])
		if len(r.partial) > i+1 {
			r.partial = r.partial[i+1:]
		} else {
			r.partial = nil
		}
		r.pushLine(line)
	}
	return len(p), nil
}

func (r *logRing) pushLine(line string) {
	if line == "" {
		return
	}
	r.lines = append(r.lines, line)
	if len(r.lines) > r.max {
		r.lines = r.lines[len(r.lines)-r.max:]
	}
}

// Tail returns a copy of the buffered log lines (oldest first).
func (r *logRing) Tail() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.lines))
	copy(out, r.lines)
	return out
}