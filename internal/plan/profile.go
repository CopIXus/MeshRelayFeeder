package plan

import "strings"

var defaultProfiles = map[string]Profile{
	"rtlsdr": {
		Name:          "rtlsdr",
		SampleRateMHz: 2.4,
		UsableSpanMHz: 2.0,
		DCNotchKHz:    25,
		EdgeGuardKHz:  50,
	},
	"airspy_mini": {
		Name:                   "airspy_mini",
		SampleRateMHz:          6.0,
		UsableSpanMHz:          4.8,
		DCNotchKHz:             25,
		EdgeGuardKHz:           50,
		Phase8AnalogInSDRTrunk: true,
	},
	"airspy_r2": {
		Name:                   "airspy_r2",
		SampleRateMHz:          10.0,
		UsableSpanMHz:          8.0,
		DCNotchKHz:             25,
		EdgeGuardKHz:           50,
		Phase8AnalogInSDRTrunk: true,
	},
}

// DefaultProfile returns the built-in tuning profile for name (rtlsdr, airspy_mini, airspy_r2).
func DefaultProfile(name string) Profile {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "rtl" {
		key = "rtlsdr"
	}
	if key == "airspy" {
		key = "airspy_mini"
	}
	if p, ok := defaultProfiles[key]; ok {
		return p
	}
	return defaultProfiles["rtlsdr"]
}