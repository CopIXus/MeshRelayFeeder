package plan

import "fmt"

// phase8SharedReceiverNotes reports when analog and digital freqs fit one tuner span
// but role separation still requires separate receivers (evaluation hook; no merge).
func phase8SharedReceiverNotes(needs []channelNeed) []string {
	var analogFreqs, digitalFreqs []float64
	hasAnalog, hasDigital := false, false

	for _, need := range needs {
		switch need.role {
		case "analog":
			hasAnalog = true
			analogFreqs = mergeFreqs(analogFreqs, need.freqs)
		case "digital":
			hasDigital = true
			digitalFreqs = mergeFreqs(digitalFreqs, need.freqs)
		}
	}
	if !hasAnalog || !hasDigital {
		return nil
	}
	// Roles always use separate sticks today (rtl_airband vs SDRTrunk).

	combined := mergeFreqs(analogFreqs, digitalFreqs)
	if len(combined) == 0 {
		return nil
	}

	var fit Profile
	for _, name := range []string{"rtlsdr", "airspy_mini", "airspy_r2"} {
		p := DefaultProfile(name)
		if _, ok := findCenter(p, combined); ok {
			fit = p
			break
		}
	}
	if fit.Name == "" {
		return nil
	}

	n := len(combined)
	return []string{fmt.Sprintf(
		"Phase 8: %d freqs could share one receiver if analog-in-SDRTrunk is enabled (~%s, %.1f MHz span)",
		n, fit.Name, fit.UsableSpanMHz,
	)}
}