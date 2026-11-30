package feeder

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/CopIXus/MeshRelayFeeder/internal/plan"
	"github.com/CopIXus/MeshRelayFeeder/internal/usb"
)

const (
	usbPollEvery   = 10 * time.Second
	usbHoldDown    = 30 * time.Second
)

// runUSBReplan watches SDR plug events and, after a hold-down, logs a fresh
// plan assignment so operators know what would change. Full hot re-assignment
// of running decoders still requires ApplyConfig / restart (Phase 2/3).
func (f *Feeder) runUSBReplan() {
	var (
		pendingKey string
		pendingSince time.Time
		lastStable string
	)
	t := time.NewTicker(usbPollEvery)
	defer t.Stop()
	for {
		select {
		case <-f.stopCh:
			return
		case <-t.C:
			devs, err := usb.ListSDR()
			if err != nil {
				continue
			}
			key := usbFingerprint(devs)
			now := time.Now()
			if key == lastStable {
				pendingKey = ""
				continue
			}
			if key != pendingKey {
				pendingKey = key
				pendingSince = now
				f.log.Printf("plan: USB SDR set changed (%s) — holding %s before re-plan", key, usbHoldDown)
				continue
			}
			if now.Sub(pendingSince) < usbHoldDown {
				continue
			}
			lastStable = key
			pendingKey = ""
			f.logPlanPreview(devs)
		}
	}
}

func usbFingerprint(devs []usb.Device) string {
	parts := make([]string, 0, len(devs))
	for _, d := range devs {
		id := d.Serial
		if id == "" {
			id = fmt.Sprintf("%s:%s@%s", d.VendorID, d.ProductID, d.BusPath)
		}
		parts = append(parts, id)
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func (f *Feeder) logPlanPreview(devs []usb.Device) {
	f.mu.RLock()
	cfg := f.cfg
	f.mu.RUnlock()
	if cfg == nil {
		return
	}
	var chans []plan.ChannelIn
	for i, ch := range cfg.Channels {
		if !ch.Enabled {
			continue
		}
		chans = append(chans, plan.ChannelIn{
			ID: ch.ID, Name: ch.Name, FrequencyMHz: ch.Frequency,
			Digital: ch.Digital, SystemID: ch.SystemID, Priority: i,
		})
	}
	var systems []plan.SystemIn
	for _, s := range cfg.Systems {
		systems = append(systems, plan.SystemIn{
			ID: s.ID, Protocol: s.Protocol, Kind: s.Kind,
			FrequenciesMHz: s.FrequenciesMHz, ControlMHz: s.ControlMHz, VoiceMHz: s.VoiceMHz,
		})
	}
	var recs []plan.ReceiverIn
	if len(cfg.Receivers) > 0 {
		for _, r := range cfg.Receivers {
			recs = append(recs, plan.ReceiverIn{ID: r.Serial, Profile: r.Profile, LockedCenterMHz: r.CenterMHz, LockedRole: r.Role})
		}
	} else {
		for i, d := range devs {
			id := d.Serial
			if id == "" {
				id = fmt.Sprintf("%d", i)
			}
			recs = append(recs, plan.ReceiverIn{ID: id, Profile: usb.ProfileFromDevice(d)})
		}
	}
	asg := plan.Plan(chans, systems, recs, plan.Previous{})
	waiting := 0
	for _, c := range asg.Channels {
		if c.Status == "waiting" {
			waiting++
		}
	}
	f.log.Printf("plan: receivers=%d active_channels=%d waiting=%d more_sdrs=%d (%s)",
		len(asg.Receivers), len(asg.Channels)-waiting, waiting, asg.MoreReceiversNeeded, asg.MoreReceiverProfile)
	for _, n := range asg.Notes {
		f.log.Printf("plan: %s", n)
	}
}
