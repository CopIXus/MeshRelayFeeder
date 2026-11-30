package plan

import (
	"strings"
	"testing"
)

func activeOn(t *testing.T, a Assignment, chID, rxID string) {
	t.Helper()
	for _, c := range a.Channels {
		if c.ChannelID == chID {
			if c.Status != "active" || c.ReceiverID != rxID {
				t.Fatalf("channel %s: got %+v want active on %s", chID, c, rxID)
			}
			return
		}
	}
	t.Fatalf("channel %s not in assignment", chID)
}

func waiting(t *testing.T, a Assignment, chID string) {
	t.Helper()
	for _, c := range a.Channels {
		if c.ChannelID == chID {
			if c.Status != "waiting" {
				t.Fatalf("channel %s: got %+v want waiting", chID, c)
			}
			return
		}
	}
	t.Fatalf("channel %s not in assignment", chID)
}

func TestThreeCountyOneRTLRescueSecond(t *testing.T) {
	channels := []ChannelIn{
		{ID: "c1", Name: "County A", FrequencyMHz: 154.100, Priority: 1},
		{ID: "c2", Name: "County B", FrequencyMHz: 154.300, Priority: 2},
		{ID: "c3", Name: "County C", FrequencyMHz: 154.500, Priority: 3},
		{ID: "rescue", Name: "Rescue", FrequencyMHz: 151.000, Priority: 50},
	}
	receivers := []ReceiverIn{
		{ID: "rtl0", Profile: "rtlsdr"},
	}
	a := Plan(channels, nil, receivers, Previous{})
	activeOn(t, a, "c1", "rtl0")
	activeOn(t, a, "c2", "rtl0")
	activeOn(t, a, "c3", "rtl0")
	waiting(t, a, "rescue")
	if a.MoreReceiversNeeded < 1 {
		t.Fatalf("more receivers: %d", a.MoreReceiversNeeded)
	}
}

func TestDigitalNeedsDigitalRole(t *testing.T) {
	channels := []ChannelIn{
		{ID: "an", Name: "Analog", FrequencyMHz: 154.200, Digital: false, Priority: 1},
		{ID: "dmr", Name: "DMR", FrequencyMHz: 155.415, Digital: true, Priority: 1},
	}
	receivers := []ReceiverIn{
		{ID: "stick0", Profile: "rtlsdr", LockedRole: "analog"},
		{ID: "stick1", Profile: "rtlsdr"},
	}
	a := Plan(channels, nil, receivers, Previous{})
	activeOn(t, a, "an", "stick0")
	activeOn(t, a, "dmr", "stick1")
	for _, r := range a.Receivers {
		if r.ReceiverID == "stick1" && r.Role != "digital" {
			t.Fatalf("stick1 role %q", r.Role)
		}
		if r.ReceiverID == "stick0" && r.Role != "analog" {
			t.Fatalf("stick0 role %q", r.Role)
		}
	}
}

func TestPriorityOneStick(t *testing.T) {
	channels := []ChannelIn{
		{ID: "hi", Name: "Alpha", FrequencyMHz: 154.100, Priority: 1},
		{ID: "lo", Name: "Bravo", FrequencyMHz: 156.500, Priority: 10},
	}
	receivers := []ReceiverIn{{ID: "rtl0", Profile: "rtlsdr"}}
	a := Plan(channels, nil, receivers, Previous{})
	activeOn(t, a, "hi", "rtl0")
	waiting(t, a, "lo")
}

func TestStabilityPreviousCenter(t *testing.T) {
	channels := []ChannelIn{
		{ID: "c1", Name: "A", FrequencyMHz: 154.200, Priority: 1},
		{ID: "c2", Name: "B", FrequencyMHz: 154.400, Priority: 2},
	}
	receivers := []ReceiverIn{{ID: "rtl0", Profile: "rtlsdr"}}
	prev := Previous{
		ChannelToReceiver: map[string]string{"c1": "rtl0", "c2": "rtl0"},
		ReceiverCenter:    map[string]float64{"rtl0": 154.300},
	}
	a := Plan(channels, nil, receivers, prev)
	activeOn(t, a, "c1", "rtl0")
	activeOn(t, a, "c2", "rtl0")
	if len(a.Receivers) != 1 || a.Receivers[0].CenterMHz != 154.300 {
		t.Fatalf("center not preserved: %+v", a.Receivers)
	}
}

func TestTrunkedControlPartial(t *testing.T) {
	sys := []SystemIn{{
		ID: "t1", Protocol: "dmr", Kind: "trunked",
		ControlMHz: []float64{155.100, 155.500},
		VoiceMHz:   []float64{155.200},
	}}
	channels := []ChannelIn{
		{ID: "tg1", Name: "TG1", Digital: true, SystemID: "t1", Priority: 1},
	}
	receivers := []ReceiverIn{{ID: "d0", Profile: "airspy_mini"}}
	a := Plan(channels, sys, receivers, Previous{})
	// Both control freqs span 0.4 MHz + voice — should fit one airspy; if only partial control, reason set
	if len(a.Channels) != 1 {
		t.Fatal(a.Channels)
	}
	ch := a.Channels[0]
	if ch.Status != "active" {
		t.Fatalf("expected active got %v", ch)
	}
	if ch.Reason != "" {
		t.Logf("note: %s", ch.Reason)
	}
}

func TestTrunkedTooWidePartialReason(t *testing.T) {
	sys := []SystemIn{{
		ID: "wide", Protocol: "p25", Kind: "trunked",
		ControlMHz: []float64{151.000, 155.000},
	}}
	channels := []ChannelIn{
		{ID: "tg", Name: "Wide", Digital: true, SystemID: "wide", Priority: 1},
	}
	receivers := []ReceiverIn{{ID: "rtl0", Profile: "rtlsdr"}}
	a := Plan(channels, sys, receivers, Previous{})
	if len(a.Channels) != 1 {
		t.Fatal(a.Channels)
	}
	if a.Channels[0].Status != "waiting" && a.Channels[0].Reason == "" {
		// may be waiting or active with partial — wide trunk on rtlsdr cannot fit 4 MHz
		if a.Channels[0].Status == "active" {
			t.Fatal("unexpected fit on rtlsdr for 4 MHz control span")
		}
	}
}

func TestDefaultProfile(t *testing.T) {
	p := DefaultProfile("rtlsdr")
	if p.UsableSpanMHz != 2.0 {
		t.Fatal(p)
	}
	if p.Phase8AnalogInSDRTrunk {
		t.Fatal("rtlsdr phase8 flag should be false")
	}
	p = DefaultProfile("airspy_r2")
	if p.UsableSpanMHz != 8.0 {
		t.Fatal(p)
	}
	if !p.Phase8AnalogInSDRTrunk {
		t.Fatal("airspy_r2 phase8 flag should be true")
	}
}

func TestPhase8SharedReceiverNote(t *testing.T) {
	channels := []ChannelIn{
		{ID: "county", Name: "County", FrequencyMHz: 154.640, Digital: false, Priority: 1},
		{ID: "city", Name: "City DMR", FrequencyMHz: 155.550, Digital: true, Priority: 1},
	}
	receivers := []ReceiverIn{
		{ID: "stick0", Profile: "airspy_mini", LockedRole: "analog"},
		{ID: "stick1", Profile: "airspy_mini"},
	}
	a := Plan(channels, nil, receivers, Previous{})
	activeOn(t, a, "county", "stick0")
	activeOn(t, a, "city", "stick1")
	found := false
	for _, n := range a.Notes {
		if strings.Contains(n, "Phase 8:") && strings.Contains(n, "2 freqs") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected Phase 8 note, got %v", a.Notes)
	}
}