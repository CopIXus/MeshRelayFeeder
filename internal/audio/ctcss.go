package audio

import "math"

// CTCSS detects a continuous tone-coded squelch frequency with a Goertzel filter.
type CTCSS struct {
	freq     float64
	rate     int
	coeff    float64
	thresh   float64
	hyst     float64
	open     bool
	hits     int
	misses   int
	needHits int
	needMiss int
	n        int
	s1, s2   float64
	block    int
	power    float64
	total    float64
}

// NewCTCSS builds a detector for toneHz in PCM at sampleRate.
func NewCTCSS(toneHz float64, sampleRate int) *CTCSS {
	block := sampleRate * 2 / 5 // ~400 ms blocks for neighbor-tone selectivity
	if block < 320 {
		block = 320
	}
	w := 2 * math.Pi * toneHz / float64(sampleRate)
	return &CTCSS{
		freq:     toneHz,
		rate:     sampleRate,
		coeff:    2 * math.Cos(w),
		thresh:   0.17,
		hyst:     0.11,
		needHits: 2,
		needMiss: 2,
		block:    block,
	}
}

// Process feeds mono float samples in [-1,1]. Returns whether the tone is present.
func (c *CTCSS) Process(samples []float64) bool {
	for _, x := range samples {
		s0 := x + c.coeff*c.s1 - c.s2
		c.s2 = c.s1
		c.s1 = s0
		c.total += x * x
		c.n++
		if c.n >= c.block {
			mag2 := c.s1*c.s1 + c.s2*c.s2 - c.coeff*c.s1*c.s2
			rms := math.Sqrt(c.total / float64(c.n))
			rel := 0.0
			if rms > 1e-4 {
				rel = math.Sqrt(math.Max(mag2, 0)) / (float64(c.n) * rms)
			}
			c.power = rel
			limit := c.thresh
			if c.open {
				limit = c.hyst
			}
			if rel >= limit {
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
			c.s1, c.s2 = 0, 0
			c.total = 0
		}
	}
	return c.open
}

// Open reports the last decided state.
func (c *CTCSS) Open() bool { return c.open }

// Level is the last relative tone magnitude.
func (c *CTCSS) Level() float64 { return c.power }
