package audio

import (
	"math"
	"testing"
)

func TestLinearResamplerStatefulNoGap(t *testing.T) {
	r := NewLinearResampler(8000, 16000)
	// Two 100 ms chunks at 8 kHz → 800 samples each → 1600 at 16 kHz each.
	chunk := make([]float64, 800)
	for i := range chunk {
		chunk[i] = math.Sin(2 * math.Pi * 440 * float64(i) / 8000)
	}
	a := r.Process(chunk)
	b := r.Process(chunk)
	if len(a) < 790 || len(b) < 790 {
		t.Fatalf("unexpected lengths a=%d b=%d", len(a), len(b))
	}
	// Continuity: last of a and first of b should be close to the continuous sine.
	diff := math.Abs(a[len(a)-1] - b[0])
	if diff > 0.15 {
		t.Fatalf("boundary discontinuity %.3f", diff)
	}
}

func TestResampleLinearIdentity(t *testing.T) {
	in := []float64{0, 0.5, 1, -1}
	out := ResampleLinear(in, 16000, 16000)
	if len(out) != len(in) {
		t.Fatalf("len %d", len(out))
	}
}
