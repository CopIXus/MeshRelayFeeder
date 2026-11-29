package audio

import (
	"fmt"
	"sync"
	"time"
)

// ToneGate combines a tone detector with pre-roll and hang timers.
type ToneGate struct {
	mu       sync.Mutex
	detector Detector
	preRoll  time.Duration
	hang     time.Duration
	rate     int

	buf       []float64
	preSamples int
	open      bool
	hangUntil time.Time
	lastOpen  time.Time
}

// Detector is CTCSS or DCS.
type Detector interface {
	Process(samples []float64) bool
	Open() bool
}

// NewToneGate wraps a detector with pre-roll and hang.
func NewToneGate(det Detector, sampleRate int, preRoll, hang time.Duration) *ToneGate {
	pre := int(float64(sampleRate) * preRoll.Seconds())
	if pre < 1 {
		pre = 1
	}
	return &ToneGate{
		detector:   det,
		preRoll:    preRoll,
		hang:       hang,
		rate:       sampleRate,
		buf:        make([]float64, 0, pre*2),
		preSamples: pre,
	}
}

// NewGateForChannel builds CTCSS or DCS from config fields.
func NewGateForChannel(toneType string, toneHz float64, dcsCode string, sampleRate int, preRoll, hang time.Duration) (*ToneGate, error) {
	var det Detector
	switch toneType {
	case "ctcss":
		det = NewCTCSS(toneHz, sampleRate)
	case "dcs":
		d, err := NewDCS(dcsCode, sampleRate)
		if err != nil {
			return nil, err
		}
		det = d
	case "none":
		det = &alwaysOpen{}
	default:
		return nil, fmt.Errorf("unknown tone_type %q", toneType)
	}
	return NewToneGate(det, sampleRate, preRoll, hang), nil
}

type alwaysOpen struct{}

func (a *alwaysOpen) Process([]float64) bool { return true }
func (a *alwaysOpen) Open() bool             { return true }

// Result is one gate decision for a PCM block.
type Result struct {
	Open     bool
	Transmit []float64 // samples to encode (may include pre-roll flush)
	EndTalk  bool      // true on the falling edge after hang expires
}

// Process runs detection and returns audio that should be streamed.
func (g *ToneGate) Process(samples []float64) Result {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now()
	tone := g.detector.Process(samples)

	// Maintain pre-roll ring of float samples.
	g.buf = append(g.buf, samples...)
	if len(g.buf) > g.preSamples {
		g.buf = g.buf[len(g.buf)-g.preSamples:]
	}

	wasOpen := g.open
	if tone {
		g.lastOpen = now
		g.hangUntil = now.Add(g.hang)
		if !g.open {
			g.open = true
			out := append([]float64(nil), g.buf...)
			g.buf = g.buf[:0]
			return Result{Open: true, Transmit: out}
		}
		return Result{Open: true, Transmit: samples}
	}

	if g.open && now.Before(g.hangUntil) {
		// Hang time: keep sending so Zello does not cut at 400ms.
		return Result{Open: true, Transmit: samples}
	}

	end := false
	if wasOpen && g.open {
		end = true
	}
	g.open = false
	return Result{Open: false, EndTalk: end}
}

// Open reports whether the gate is currently transmitting.
func (g *ToneGate) Open() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.open
}
