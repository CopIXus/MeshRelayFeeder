package audio

import (
	"math"
	"testing"
)

func TestMDCBitsToUnit(t *testing.T) {
	// sync 0xA6 then filler then address 1421 (0x058D)
	bits := []int{1, 0, 1, 0, 0, 1, 1, 0}
	bits = append(bits, make([]int, 16)...)
	addr := 1421
	for i := 15; i >= 0; i-- {
		bits = append(bits, (addr>>i)&1)
	}
	unit, ok := decodeMDCBits(bits)
	if !ok || unit != "1421" {
		t.Fatalf("got %q ok=%v", unit, ok)
	}
}

func TestMDCDecoderIdle(t *testing.T) {
	d := NewMDCDecoder(16000)
	samples := make([]float64, 1600)
	for i := range samples {
		samples[i] = 0.01 * math.Sin(2*math.Pi*1000*float64(i)/16000)
	}
	if id := d.Process(samples); id != "" {
		t.Fatalf("unexpected unit %s", id)
	}
}
