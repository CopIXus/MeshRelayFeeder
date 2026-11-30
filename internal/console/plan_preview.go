package console

import (
	"encoding/json"
	"net/http"

	"github.com/CopIXus/MeshRelayFeeder/internal/config"
	"github.com/CopIXus/MeshRelayFeeder/internal/plan"
)

type planPreviewBody struct {
	Channels  []plan.ChannelIn  `json:"channels"`
	Systems   []plan.SystemIn   `json:"systems"`
	Receivers []plan.ReceiverIn `json:"receivers"`
	Previous  plan.Previous     `json:"previous"`
}

func (s *Server) handlePlanPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	var body planPreviewBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg := s.opts.Feeder.Config()
	if len(body.Channels) == 0 {
		body.Channels, body.Systems, body.Receivers, body.Previous = planInputsFromConfig(cfg)
	} else {
		if len(body.Systems) == 0 {
			_, sys, _, _ := planInputsFromConfig(cfg)
			body.Systems = sys
		}
		if len(body.Receivers) == 0 {
			_, _, rx, prev := planInputsFromConfig(cfg)
			body.Receivers = rx
			if body.Previous.ChannelToReceiver == nil && body.Previous.ReceiverCenter == nil {
				body.Previous = prev
			}
		}
	}
	writeJSON(w, plan.Preview(body.Channels, body.Systems, body.Receivers, body.Previous))
}

func planInputsFromConfig(cfg *config.Config) ([]plan.ChannelIn, []plan.SystemIn, []plan.ReceiverIn, plan.Previous) {
	channels := make([]plan.ChannelIn, 0, len(cfg.Channels))
	for _, ch := range cfg.Channels {
		channels = append(channels, plan.ChannelIn{
			ID:           ch.ID,
			Name:         ch.Name,
			FrequencyMHz: ch.Frequency,
			Digital:      ch.Digital,
			SystemID:     ch.SystemID,
			Priority:     ch.Priority,
		})
	}
	systems := make([]plan.SystemIn, 0, len(cfg.Systems))
	for _, sys := range cfg.Systems {
		systems = append(systems, plan.SystemIn{
			ID:             sys.ID,
			Protocol:       sys.Protocol,
			Kind:           sys.Kind,
			FrequenciesMHz: append([]float64(nil), sys.FrequenciesMHz...),
			ControlMHz:     append([]float64(nil), sys.ControlMHz...),
			VoiceMHz:       append([]float64(nil), sys.VoiceMHz...),
		})
	}
	receivers, prev := receiversFromConfig(cfg)
	return channels, systems, receivers, prev
}

func receiversFromConfig(cfg *config.Config) ([]plan.ReceiverIn, plan.Previous) {
	prev := plan.Previous{
		ChannelToReceiver: map[string]string{},
		ReceiverCenter:    map[string]float64{},
		ReceiverRole:      map[string]string{},
	}
	for _, ch := range cfg.Channels {
		if ch.DeviceID != "" {
			prev.ChannelToReceiver[ch.ID] = ch.DeviceID
		}
	}
	if len(cfg.Receivers) > 0 {
		out := make([]plan.ReceiverIn, 0, len(cfg.Receivers))
		for _, r := range cfg.Receivers {
			out = append(out, plan.ReceiverIn{
				ID:              r.Serial,
				Profile:         r.Profile,
				LockedCenterMHz: lockedCenterMHz(r),
				LockedRole:      r.Role,
			})
			if r.CenterMHz != 0 {
				prev.ReceiverCenter[r.Serial] = r.CenterMHz
			}
			if r.Role != "" {
				prev.ReceiverRole[r.Serial] = r.Role
			}
		}
		return out, prev
	}
	out := make([]plan.ReceiverIn, 0, len(cfg.SDR.Devices))
	for _, d := range cfg.SDR.Devices {
		id := d.ID
		if d.Serial != "" {
			id = d.Serial
		}
		prof := "rtlsdr"
		if d.Mode == "airspy" {
			prof = "airspy_mini"
		}
		out = append(out, plan.ReceiverIn{ID: id, Profile: prof})
		if d.CenterMHz != 0 {
			prev.ReceiverCenter[id] = d.CenterMHz
		}
	}
	return out, prev
}

func lockedCenterMHz(r config.Receiver) float64 {
	if r.Locked && r.CenterMHz != 0 {
		return r.CenterMHz
	}
	return 0
}