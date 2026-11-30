package sdrtrunk

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
)

// tunerConfigurationState matches SDRTrunk 0.6.x Jackson tuner_configuration.json
// (see io.github.dsheirer.source.tuner.configuration.TunerConfigurationState).
type tunerConfigurationState struct {
	DisabledTuners        []string              `json:"disabledTuners"`
	TunerConfigurations   []r820TTunerConfig    `json:"tunerConfigurations"`
}

type r820TTunerConfig struct {
	Type                    string  `json:"type"`
	SampleRate              string  `json:"sampleRate"`
	Gain                    float64 `json:"gain,omitempty"`
	UniqueID                string  `json:"uniqueID,omitempty"`
	Frequency               int64   `json:"frequency,omitempty"`
	FrequencyCorrection     float64 `json:"frequencyCorrection,omitempty"`
	AutoPPMCorrectionEnabled bool   `json:"autoPPMCorrectionEnabled,omitempty"`
}

// WriteTunerConfig writes preferred RTL tuner defaults under SDRTrunk home.
// When no receivers are listed, SDRTrunk still auto-detects USB tuners at runtime;
// this file mainly pins sample rate to 1.2 MHz for multi-channel headless decode.
func WriteTunerConfig(path string, receivers []config.Receiver) error {
	state := tunerConfigurationState{
		DisabledTuners: []string{},
	}
	for _, r := range receivers {
		if r.Profile != "" && r.Profile != "rtlsdr" {
			continue
		}
		uid := r.Serial
		if uid == "" {
			continue
		}
		gain := r.Gain
		if gain <= 0 {
			gain = 20
		}
		centerHz := int64(r.CenterMHz * 1e6)
		state.TunerConfigurations = append(state.TunerConfigurations, r820TTunerConfig{
			Type:                     "r820TTunerConfiguration",
			SampleRate:               "RATE_1_200MHZ",
			Gain:                     gain,
			UniqueID:                 uid,
			Frequency:                centerHz,
			FrequencyCorrection:      r.PPM,
			AutoPPMCorrectionEnabled: true,
		})
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}