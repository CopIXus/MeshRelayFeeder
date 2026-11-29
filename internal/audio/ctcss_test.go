package audio

import (
	"math"
	"testing"
	"time"
)

func tone(freq float64, rate, n int, amp float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = amp * math.Sin(2*math.Pi*freq*float64(i)/float64(rate))
	}
	return out
}

func feed(d Detector, samples []float64, times int) bool {
	var open bool
	for i := 0; i < times; i++ {
		open = d.Process(samples)
	}
	return open
}

func TestCTCSSDetectsTone(t *testing.T) {
	rate := 16000
	d := NewCTCSS(100.0, rate)
	block := rate / 10
	if !feed(d, tone(100.0, rate, block, 0.25), 6) {
		t.Fatalf("expected CTCSS 100 Hz open, level=%f", d.Level())
	}
	if feed(d, tone(146.2, rate, block, 0.25), 8) {
		t.Fatalf("expected 146.2 Hz not to hold 100 Hz gate open, level=%f", d.Level())
	}
}

func TestToneGatePrerollAndHang(t *testing.T) {
	rate := 16000
	hang := 150 * time.Millisecond
	gate := NewToneGate(NewCTCSS(100.0, rate), rate, 250*time.Millisecond, hang)
	block := rate / 10

	r := gate.Process(make([]float64, block))
	if r.Open {
		t.Fatal("expected closed on silence")
	}

	opened := false
	var first int
	for i := 0; i < 10; i++ {
		r = gate.Process(tone(100.0, rate, block, 0.25))
		if r.Open {
			opened = true
			first = len(r.Transmit)
			break
		}
	}
	if !opened {
		t.Fatal("expected gate open")
	}
	if first < block {
		t.Fatalf("expected preroll flush, got %d samples", first)
	}

	// Clear the CTCSS detector with silence blocks, but hang should keep TX open.
	r = gate.Process(make([]float64, block))
	_ = gate.Process(make([]float64, block))
	if !gate.Open() {
		t.Fatal("expected hang still open right after tone drop")
	}

	time.Sleep(hang + 80*time.Millisecond)
	r = gate.Process(make([]float64, block))
	if r.Open || gate.Open() {
		t.Fatal("expected closed after hang")
	}
	if !r.EndTalk {
		t.Fatal("expected EndTalk on falling edge")
	}
}

func TestDCSCodewordStable(t *testing.T) {
	w := golay23Encode(dcsDataWord(0o025))
	if w == 0 {
		t.Fatal("zero codeword")
	}
	d, err := NewDCS("025", 16000)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.bits) != 23 {
		t.Fatalf("want 23 bits, got %d", len(d.bits))
	}
}
