package plan

import "math"

func freqFits(profile Profile, centerMHz, freqMHz float64) bool {
	half := profile.UsableSpanMHz / 2
	dc := profile.DCNotchKHz / 1000
	edge := profile.EdgeGuardKHz / 1000
	low := centerMHz - half
	high := centerMHz + half
	if freqMHz < low+edge || freqMHz > high-edge {
		return false
	}
	if math.Abs(freqMHz-centerMHz) < dc {
		return false
	}
	return true
}

func freqsFit(profile Profile, centerMHz float64, freqs []float64) bool {
	for _, f := range freqs {
		if !freqFits(profile, centerMHz, f) {
			return false
		}
	}
	return true
}

// findCenter picks a center that fits all frequencies, or reports failure.
func findCenter(profile Profile, freqs []float64) (float64, bool) {
	if len(freqs) == 0 {
		return 0, true
	}
	half := profile.UsableSpanMHz / 2
	edge := profile.EdgeGuardKHz / 1000
	dc := profile.DCNotchKHz / 1000

	minF, maxF := freqs[0], freqs[0]
	for _, f := range freqs[1:] {
		if f < minF {
			minF = f
		}
		if f > maxF {
			maxF = f
		}
	}
	lo := minF - half + edge
	hi := maxF + half - edge
	if lo > hi {
		return 0, false
	}
	candidates := []float64{
		(minF + maxF) / 2,
		lo,
		hi,
		(minF + maxF) / 2,
	}
	for _, f := range freqs {
		candidates = append(candidates, f+dc, f-dc)
	}
	for _, c := range candidates {
		if c < lo {
			c = lo
		}
		if c > hi {
			c = hi
		}
		if freqsFit(profile, c, freqs) {
			return c, true
		}
	}
	// Fine scan across feasible interval.
	steps := 200
	if hi-lo < 1e-6 {
		return 0, false
	}
	step := (hi - lo) / float64(steps)
	for i := 0; i <= steps; i++ {
		c := lo + float64(i)*step
		if freqsFit(profile, c, freqs) {
			return c, true
		}
	}
	return 0, false
}

func spareMHz(profile Profile, centerMHz float64, freqs []float64) float64 {
	if len(freqs) == 0 {
		return profile.UsableSpanMHz
	}
	half := profile.UsableSpanMHz / 2
	edge := profile.EdgeGuardKHz / 1000
	low := centerMHz - half + edge
	high := centerMHz + half - edge
	minF, maxF := freqs[0], freqs[0]
	for _, f := range freqs[1:] {
		if f < minF {
			minF = f
		}
		if f > maxF {
			maxF = f
		}
	}
	used := maxF - minF
	if used < 0 {
		used = 0
	}
	span := high - low
	if span < used {
		span = used
	}
	spare := profile.UsableSpanMHz - (maxF - minF)
	if spare < 0 {
		spare = 0
	}
	return spare
}

// minReceiversSweep counts sticks needed to cover sorted frequencies (left-to-right greedy).
func minReceiversSweep(profile Profile, freqs []float64) int {
	if len(freqs) == 0 {
		return 0
	}
	sorted := append([]float64(nil), freqs...)
	sortFloat64s(sorted)
	count := 0
	i := 0
	for i < len(sorted) {
		count++
		batch := []float64{sorted[i]}
		i++
		for i < len(sorted) {
			trial := append(append([]float64(nil), batch...), sorted[i])
			if _, ok := findCenter(profile, trial); ok {
				batch = trial
				i++
				continue
			}
			break
		}
	}
	return count
}

func sortFloat64s(a []float64) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}