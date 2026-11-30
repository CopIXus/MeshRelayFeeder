package audio

import (
	"fmt"
	"math"
)

// MDCDecoder looks for Motorola MDC-1200 PTT-ID bursts in demodulated NFM audio.
// Mark ≈ 1200 Hz, space ≈ 1800 Hz, 1200 baud. Unit ID is the 16-bit address field.
type MDCDecoder struct {
	rate      int
	bitSamples int
	phase     float64
	hist      []float64
	bits      []int
	lastUnit  string
	cooldown  int
}

// NewMDCDecoder builds a decoder for the given PCM sample rate (typically 16000).
func NewMDCDecoder(sampleRate int) *MDCDecoder {
	if sampleRate < 8000 {
		sampleRate = 16000
	}
	return &MDCDecoder{
		rate:       sampleRate,
		bitSamples: sampleRate / 1200,
		hist:       make([]float64, 0, sampleRate),
	}
}

// LastUnit returns the most recently decoded unit ID (decimal string), or "".
func (d *MDCDecoder) LastUnit() string { return d.lastUnit }

// Process feeds PCM samples. Returns a newly decoded unit ID when one is found.
func (d *MDCDecoder) Process(samples []float64) string {
	if d.cooldown > 0 {
		d.cooldown -= len(samples)
		if d.cooldown < 0 {
			d.cooldown = 0
		}
	}
	d.hist = append(d.hist, samples...)
	// Keep ~1.5 s of audio for the burst window.
	max := d.rate * 3 / 2
	if len(d.hist) > max {
		d.hist = d.hist[len(d.hist)-max:]
	}
	if d.cooldown > 0 || len(d.hist) < d.rate/4 {
		return ""
	}
	bits := d.demodFSK(d.hist)
	if unit, ok := decodeMDCBits(bits); ok {
		d.lastUnit = unit
		d.cooldown = d.rate // ignore repeats for 1 s
		return unit
	}
	return ""
}

func (d *MDCDecoder) demodFSK(samples []float64) []int {
	n := d.bitSamples
	if n < 4 {
		n = 4
	}
	out := make([]int, 0, len(samples)/n)
	for i := 0; i+n <= len(samples); i += n {
		chunk := samples[i : i+n]
		m := goertzelPower(chunk, d.rate, 1200)
		s := goertzelPower(chunk, d.rate, 1800)
		if m+s < 1e-8 {
			out = append(out, -1)
			continue
		}
		if m >= s {
			out = append(out, 1) // mark
		} else {
			out = append(out, 0) // space
		}
	}
	return out
}

func goertzelPower(samples []float64, rate int, freq float64) float64 {
	k := int(0.5 + float64(len(samples))*freq/float64(rate))
	w := 2 * math.Pi * float64(k) / float64(len(samples))
	coeff := 2 * math.Cos(w)
	var s0, s1, s2 float64
	for _, x := range samples {
		s0 = x + coeff*s1 - s2
		s2 = s1
		s1 = s0
	}
	return s1*s1 + s2*s2 - coeff*s1*s2
}

// decodeMDCBits searches for the MDC sync pattern and extracts the 16-bit unit address.
// Sync is commonly 0xA6 / 0x59 depending on polarity; we try both.
func decodeMDCBits(bits []int) (string, bool) {
	clean := make([]int, 0, len(bits))
	for _, b := range bits {
		if b == 0 || b == 1 {
			clean = append(clean, b)
		}
	}
	if len(clean) < 40 {
		return "", false
	}
	syncs := [][]int{
		{1, 0, 1, 0, 0, 1, 1, 0}, // 0xA6
		{0, 1, 0, 1, 1, 0, 0, 1}, // 0x59 inverted
	}
	for _, sync := range syncs {
		for i := 0; i+len(sync)+32 <= len(clean); i++ {
			if !matchBits(clean[i:], sync) {
				continue
			}
			payload := clean[i+len(sync):]
			if len(payload) < 32 {
				continue
			}
			// After sync, MDC carries opcode + address. Address is often bits 16..31 of the first data word.
			addr := bitsToUint16(payload[16:32])
			if addr == 0 || addr == 0xffff {
				addr = bitsToUint16(payload[0:16])
			}
			if addr == 0 || addr == 0xffff {
				continue
			}
			return fmt.Sprintf("%d", addr), true
		}
	}
	return "", false
}

func matchBits(hay, needle []int) bool {
	if len(hay) < len(needle) {
		return false
	}
	for i, v := range needle {
		if hay[i] != v {
			return false
		}
	}
	return true
}

func bitsToUint16(bits []int) uint16 {
	var v uint16
	n := len(bits)
	if n > 16 {
		n = 16
	}
	for i := 0; i < n; i++ {
		v <<= 1
		if bits[i] == 1 {
			v |= 1
		}
	}
	return v
}
