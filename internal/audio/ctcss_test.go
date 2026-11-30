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
	block := d.block
	if !feed(d, tone(100.0, rate, block, 0.25), 4) {
		t.Fatalf("expected CTCSS 100 Hz open, level=%f", d.Level())
	}
	for _, near := range []float64{97.4, 103.5} {
		d2 := NewCTCSS(100.0, rate)
		if feed(d2, tone(near, rate, block, 0.25), 6) {
			t.Fatalf("expected %.1f Hz not to open 100 Hz gate, level=%f", near, d2.Level())
		}
	}
	if feed(d, tone(146.2, rate, block, 0.25), 8) {
		t.Fatalf("expected 146.2 Hz not to hold 100 Hz gate open, level=%f", d.Level())
	}
}

func TestToneGatePrerollAndHang(t *testing.T) {
	rate := 16000
	hang := 150 * time.Millisecond
	ct := NewCTCSS(100.0, rate)
	gate := NewToneGate(ct, rate, 250*time.Millisecond, hang)
	block := ct.block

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
	wantPre := int(float64(rate) * 250 * time.Millisecond.Seconds())
	if first < wantPre {
		t.Fatalf("expected preroll flush >= %d, got %d samples", wantPre, first)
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

func golayWeight(w uint32) int {
	c := 0
	for i := 0; i < 23; i++ {
		if (w>>uint(i))&1 != 0 {
			c++
		}
	}
	return c
}

func TestDCSCodewordStable(t *testing.T) {
	const want023 = uint32(0x763813)
	w023 := golay23Encode(dcsDataWord(0o023))
	if w023 != want023 {
		t.Fatalf("DCS 023 codeword: got 0x%X want 0x%X", w023, want023)
	}
	if got := golayWeight(w023); got != 11 {
		t.Fatalf("DCS 023 weight: got %d want 11", got)
	}

	allowed := map[int]bool{0: true, 7: true, 8: true, 11: true, 12: true, 15: true, 16: true, 23: true}
	for code := 0; code < 512; code++ {
		w := golay23Encode(dcsDataWord(uint16(code)))
		p := golayWeight(w)
		if !allowed[p] {
			t.Fatalf("code %03o codeword 0x%X invalid Golay weight %d", code, w, p)
		}
	}

	d, err := NewDCS("025", 16000)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.bits) != 23 {
		t.Fatalf("want 23 bits, got %d", len(d.bits))
	}
}
