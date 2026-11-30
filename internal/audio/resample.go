package audio

// LinearResampler keeps fractional position across chunks so successive
// batches (e.g. 8 kHz DMR PCM → 16 kHz Opus) do not click at boundaries.
type LinearResampler struct {
	fromRate int
	toRate   int
	pos      float64 // next input sample index (fractional) relative to leftover[0]
	leftover []float64
}

// NewLinearResampler builds a stateful resampler. fromRate/toRate must be >0.
func NewLinearResampler(fromRate, toRate int) *LinearResampler {
	if fromRate < 1 {
		fromRate = 1
	}
	if toRate < 1 {
		toRate = 1
	}
	return &LinearResampler{fromRate: fromRate, toRate: toRate}
}

// Reset clears leftover state (call when a talkgroup starts a new call).
func (r *LinearResampler) Reset() {
	r.pos = 0
	r.leftover = r.leftover[:0]
}

// Process resamples in and returns newly produced samples at toRate.
func (r *LinearResampler) Process(in []float64) []float64 {
	if r.fromRate == r.toRate {
		return append([]float64(nil), in...)
	}
	if len(in) == 0 {
		return nil
	}
	buf := append(r.leftover, in...)
	if len(buf) < 2 {
		r.leftover = append(r.leftover[:0], buf...)
		return nil
	}
	step := float64(r.fromRate) / float64(r.toRate)
	var out []float64
	for {
		j := int(r.pos)
		if j+1 >= len(buf) {
			break
		}
		frac := r.pos - float64(j)
		out = append(out, buf[j]*(1-frac)+buf[j+1]*frac)
		r.pos += step
	}
	// Keep the last sample that might still be needed, plus fractional pos.
	keepFrom := int(r.pos)
	if keepFrom < 0 {
		keepFrom = 0
	}
	if keepFrom > len(buf)-1 {
		keepFrom = len(buf) - 1
	}
	r.leftover = append(r.leftover[:0], buf[keepFrom:]...)
	r.pos -= float64(keepFrom)
	if r.pos < 0 {
		r.pos = 0
	}
	return out
}

// ResampleLinear resamples mono float PCM from fromRate to toRate in one shot.
// Prefer LinearResampler for streaming digital audio.
func ResampleLinear(in []float64, fromRate, toRate int) []float64 {
	if fromRate == toRate || len(in) == 0 {
		return append([]float64(nil), in...)
	}
	r := NewLinearResampler(fromRate, toRate)
	return r.Process(in)
}
