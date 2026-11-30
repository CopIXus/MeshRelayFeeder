package audio

import (
	"fmt"
	"math"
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
		det = NewCarrierSquelch(sampleRate)
	default:
		return nil, fmt.Errorf("unknown tone_type %q", toneType)
	}
	return NewToneGate(det, sampleRate, preRoll, hang), nil
}

// CarrierSquelch opens when demodulated RMS exceeds a threshold (carrier present).
type CarrierSquelch struct {
	thresh   float64
	hyst     float64
	open     bool
	hits     int
	misses   int
	needHits int
	needMiss int
	block    int
	n        int
	total    float64
	level    float64
}

// NewCarrierSquelch builds a level squelch for tone_type "none".
func NewCarrierSquelch(sampleRate int) *CarrierSquelch {
	block := sampleRate / 20 // 50 ms RMS blocks
	if block < 160 {
		block = 160
	}
	return &CarrierSquelch{
		thresh:   0.018,
		hyst:     0.012,
		needHits: 2,
		needMiss: 3,
		block:    block,
	}
}

func (c *CarrierSquelch) Process(samples []float64) bool {
	for _, x := range samples {
		c.total += x * x
		c.n++
		if c.n >= c.block {
			rms := math.Sqrt(c.total / float64(c.n))
			c.level = rms
			limit := c.thresh
			if c.open {
				limit = c.hyst
			}
			if rms >= limit {
				c.hits++
				c.misses = 0
				if c.hits >= c.needHits {
					c.open = true
				}
			} else {
				c.misses++
				c.hits = 0
				if c.misses >= c.needMiss {
					c.open = false
				}
			}
			c.n = 0
			c.total = 0
		}
	}
	return c.open
}

func (c *CarrierSquelch) Open() bool { return c.open }

// Level is the last block RMS.
func (c *CarrierSquelch) Level() float64 { return c.level }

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
