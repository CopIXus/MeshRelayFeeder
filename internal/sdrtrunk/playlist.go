package sdrtrunk

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
)

// System is one conventional or trunked decode channel for the playlist.
type System struct {
	Name          string
	SystemKey     string // playlist system= attribute (defaults to Name); use config RadioSystem.id for routing
	Protocol      string // DMR | P25 | NFM
	Site          string
	FrequenciesHz []int
	AutoStart     bool
}

type playlistRoot struct {
	XMLName  xml.Name         `xml:"playlist"`
	Version  string           `xml:"version,attr"`
	Channels []playlistChannel `xml:"channel"`
}

type playlistChannel struct {
	Name     string `xml:"name,attr"`
	System   string `xml:"system,attr"`
	Site     string `xml:"site,attr"`
	Enabled  string `xml:"enabled,attr"`
	Order    string `xml:"order,attr"`
	Decode   decodeConfig `xml:"decode_configuration"`
	Source   sourceConfig `xml:"source_configuration"`
	EventLog string `xml:"event_log_configuration"`
	Record   string `xml:"record_configuration"`
	Aux      string `xml:"aux_decode_configuration"`
	Alias    string `xml:"alias_list_name"`
}

type decodeConfig struct {
	Type            string `xml:"type,attr"`
	IgnoreDataCalls string `xml:"ignore_data_calls,attr,omitempty"`
}

type sourceConfig struct {
	Type       string   `xml:"type,attr"`
	SourceType string   `xml:"source_type,attr"`
	Freqs      []string `xml:"frequency"`
}

// WritePlaylist writes an SDRTrunk playlist_v2 XML file.
func WritePlaylist(path string, systems []System) error {
	root := playlistRoot{Version: "4"}
	order := 1
	for _, sys := range systems {
		if len(sys.FrequenciesHz) == 0 {
			continue
		}
		proto := sys.Protocol
		if proto == "" {
			proto = "DMR"
		}
		site := sys.Site
		if site == "" {
			site = "1"
		}
		en := "false"
		if sys.AutoStart {
			en = "true"
		}
		decType := "decodeConfigDMR"
		ignore := "false"
		switch proto {
		case "P25":
			decType = "decodeConfigP25Phase1"
		case "NFM":
			decType = "decodeConfigNBFM"
			ignore = ""
		}
		srcType := "sourceConfigTuner"
		srcKind := "TUNER"
		freqs := make([]string, 0, len(sys.FrequenciesHz))
		for _, hz := range sys.FrequenciesHz {
			freqs = append(freqs, fmt.Sprintf("%d", hz))
		}
		if len(freqs) > 1 {
			srcType = "sourceConfigTunerMultipleFrequency"
			srcKind = "TUNER_MULTIPLE_FREQUENCIES"
		}
		sysKey := sys.SystemKey
		if sysKey == "" {
			sysKey = sys.Name
		}
		ch := playlistChannel{
			Name:    sys.Name,
			System:  sysKey,
			Site:    site,
			Enabled: en,
			Order:   fmt.Sprintf("%d", order),
			Decode:  decodeConfig{Type: decType, IgnoreDataCalls: ignore},
			Source:  sourceConfig{Type: srcType, SourceType: srcKind, Freqs: freqs},
			Alias:   sys.Name,
		}
		root.Channels = append(root.Channels, ch)
		order++
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := xml.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	out := append([]byte(xml.Header), data...)
	out = append(out, '\n')
	return os.WriteFile(path, out, 0644)
}

// SystemsFromConfig maps feeder v2 radio systems onto SDRTrunk playlist entries.
func SystemsFromConfig(systems []config.RadioSystem) []System {
	var out []System
	for _, rs := range systems {
		name := strings.TrimSpace(rs.Name)
		if name == "" {
			name = strings.TrimSpace(rs.ID)
		}
		if name == "" {
			continue
		}
		proto := strings.ToUpper(strings.TrimSpace(rs.Protocol))
		if proto == "" {
			proto = "DMR"
		}
		kind := strings.ToLower(strings.TrimSpace(rs.Kind))
		if kind == "" {
			kind = "conventional"
		}

		switch kind {
		case "trunked":
			mhz := rs.ControlMHz
			if len(mhz) == 0 {
				mhz = rs.FrequenciesMHz
			}
			hz := mhzSliceToHz(mhz)
			if len(hz) == 0 {
				continue
			}
			out = append(out, System{
				Name:          name,
				SystemKey:     strings.TrimSpace(rs.ID),
				Protocol:      proto,
				Site:          "1",
				FrequenciesHz: hz,
				AutoStart:     true,
			})
		default:
			for _, f := range rs.FrequenciesMHz {
				if f <= 0 {
					continue
				}
				chName := name
				if len(rs.FrequenciesMHz) > 1 {
					chName = fmt.Sprintf("%s %.3f MHz", name, f)
				}
				out = append(out, System{
					Name:          chName,
					SystemKey:     strings.TrimSpace(rs.ID),
					Protocol:      proto,
					Site:          "1",
					FrequenciesHz: []int{mhzToHz(f)},
					AutoStart:     true,
				})
			}
		}
	}
	return out
}

func mhzToHz(mhz float64) int {
	return int(math.Round(mhz * 1e6))
}

func mhzSliceToHz(mhz []float64) []int {
	out := make([]int, 0, len(mhz))
	for _, f := range mhz {
		if f <= 0 {
			continue
		}
		out = append(out, mhzToHz(f))
	}
	return out
}

// ResolvePlaylistSystems returns config-driven systems or a legacy default.
func ResolvePlaylistSystems(systems []config.RadioSystem) []System {
	s := SystemsFromConfig(systems)
	if len(s) > 0 {
		return s
	}
	return ElizabethtonDMR()
}

// ElizabethtonDMR returns city PD/Fire conventional DMR.
// Deprecated: use SystemsFromConfig(cfg.Systems); kept for empty-config fallback.
// Paty Hill (155.415) first — primary for EPD TG1 / EFD TG4; keep one freq on Pi 3.
func ElizabethtonDMR() []System {
	return []System{
		{
			Name:          "Paty Hill DMR",
			Protocol:      "DMR",
			Site:          "1",
			FrequenciesHz: []int{155415000},
			AutoStart:     true,
		},
	}
}
