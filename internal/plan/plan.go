package plan

import (
	"fmt"
	"sort"
	"strings"
)

type channelNeed struct {
	in       ChannelIn
	role     string
	freqs    []float64
	required []float64 // trunked control + must-have
	wanted   []float64 // trunked voice etc.
}

type rxState struct {
	in       ReceiverIn
	profile  Profile
	role     string
	center   float64
	locked   bool
	channels []string
	freqs    []float64
}

// Plan allocates channels onto receivers without I/O.
func Plan(channels []ChannelIn, systems []SystemIn, receivers []ReceiverIn, prev Previous) Assignment {
	if prev.ChannelToReceiver == nil {
		prev.ChannelToReceiver = map[string]string{}
	}
	if prev.ReceiverCenter == nil {
		prev.ReceiverCenter = map[string]float64{}
	}
	if prev.ReceiverRole == nil {
		prev.ReceiverRole = map[string]string{}
	}

	sysByID := map[string]SystemIn{}
	for _, s := range systems {
		sysByID[s.ID] = s
	}

	needs := make([]channelNeed, 0, len(channels))
	for _, ch := range channels {
		need := expandChannel(ch, sysByID)
		needs = append(needs, need)
	}

	sort.SliceStable(needs, func(i, j int) bool {
		if needs[i].in.Priority != needs[j].in.Priority {
			return needs[i].in.Priority < needs[j].in.Priority
		}
		return needs[i].in.Name < needs[j].in.Name
	})

	states := make([]*rxState, 0, len(receivers))
	for _, r := range receivers {
		prof := DefaultProfile(r.Profile)
		center := prev.ReceiverCenter[r.ID]
		if r.LockedCenterMHz != 0 {
			center = r.LockedCenterMHz
		}
		role := r.LockedRole
		if role == "" {
			role = prev.ReceiverRole[r.ID]
		}
		states = append(states, &rxState{
			in:      r,
			profile: prof,
			role:    role,
			center:  center,
			locked:  r.LockedCenterMHz != 0,
		})
	}

	assign := map[string]string{}
	assignFreqs := map[string][]float64{}

	tryPlace := func(need channelNeed, rx *rxState, allowMove bool) bool {
		if rx.role != "" && rx.role != need.role {
			return false
		}
		all := mergeFreqs(rx.freqs, need.freqs)
		if rx.locked {
			if !freqsFit(rx.profile, rx.center, all) {
				return false
			}
		} else if allowMove {
			c, ok := findCenter(rx.profile, all)
			if !ok {
				return false
			}
			rx.center = c
		} else {
			if rx.center == 0 {
				c, ok := findCenter(rx.profile, all)
				if !ok {
					return false
				}
				rx.center = c
			} else if !freqsFit(rx.profile, rx.center, all) {
				return false
			}
		}
		rx.role = need.role
		rx.channels = append(rx.channels, need.in.ID)
		rx.freqs = all
		assign[need.in.ID] = rx.in.ID
		return true
	}

	for _, need := range needs {
		placed := false

		if prevRx, ok := prev.ChannelToReceiver[need.in.ID]; ok && prevRx != "" {
			for _, rx := range states {
				if rx.in.ID != prevRx {
					continue
				}
				if tryPlace(need, rx, false) {
					placed = true
					break
				}
				// previous center invalid — try one center move if not locked
				if !rx.locked && tryPlace(need, rx, true) {
					placed = true
					break
				}
			}
		}

		if !placed {
			for _, rx := range states {
				if tryPlace(need, rx, false) {
					placed = true
					break
				}
			}
		}

		if !placed {
			for _, rx := range states {
				if rx.locked {
					continue
				}
				if tryPlace(need, rx, true) {
					placed = true
					break
				}
			}
		}

		if placed {
			assignFreqs[need.in.ID] = need.freqs
		}
	}

	var outCh []ChannelOut
	waitingByRole := map[string][]channelNeed{}
	waitingNames := map[string][]string{}

	for _, need := range needs {
		rxID := assign[need.in.ID]
		if rxID == "" {
			reason := "no receiver with spare span"
			if need.role == "digital" {
				reason = "needs digital receiver"
			}
			outCh = append(outCh, ChannelOut{
				ChannelID: need.in.ID,
				Status:    "waiting",
				Reason:    reason,
			})
			waitingByRole[need.role] = append(waitingByRole[need.role], need)
			waitingNames[need.role] = append(waitingNames[need.role], need.in.Name)
			continue
		}
		reason := ""
		if partial := trunkedPartial(need, sysByID, assign, needs); partial != "" {
			reason = partial
		}
		outCh = append(outCh, ChannelOut{
			ChannelID:  need.in.ID,
			ReceiverID: rxID,
			Status:     "active",
			Reason:     reason,
		})
	}

	var outRx []ReceiverOut
	usedRx := map[string]bool{}
	for _, rx := range states {
		if len(rx.channels) == 0 {
			continue
		}
		usedRx[rx.in.ID] = true
		outRx = append(outRx, ReceiverOut{
			ReceiverID: rx.in.ID,
			Role:       rx.role,
			CenterMHz:  rx.center,
			ChannelIDs: append([]string(nil), rx.channels...),
			SpareMHz:   spareMHz(rx.profile, rx.center, rx.freqs),
			Profile:    rx.profile.Name,
		})
	}
	sort.Slice(outRx, func(i, j int) bool { return outRx[i].ReceiverID < outRx[j].ReceiverID })

	moreNeeded := 0
	suggestProfile := "rtlsdr"
	var notes []string

	for role, waiting := range waitingByRole {
		if len(waiting) == 0 {
			continue
		}
		var freqs []float64
		maxSpan := 0.0
		for _, w := range waiting {
			freqs = mergeFreqs(freqs, w.freqs)
			for i := 0; i < len(w.freqs); i++ {
				for j := i + 1; j < len(w.freqs); j++ {
					d := w.freqs[j] - w.freqs[i]
					if d > maxSpan {
						maxSpan = d
					}
				}
			}
		}
		prof := DefaultProfile("rtlsdr")
		if maxSpan > prof.UsableSpanMHz-0.15 {
			prof = DefaultProfile("airspy_mini")
		}
		if maxSpan > prof.UsableSpanMHz-0.15 {
			prof = DefaultProfile("airspy_r2")
		}
		have := 0
		for _, rx := range states {
			if rx.role == role || (rx.role == "" && role != "") {
				if usedRx[rx.in.ID] || rx.role == role {
					have++
				}
			}
		}
		need := minReceiversSweep(prof, freqs)
		extra := need
		if extra < 1 {
			extra = 1
		}
		moreNeeded += extra
		if suggestProfile == "rtlsdr" && prof.Name != "rtlsdr" {
			suggestProfile = prof.Name
		}
		names := strings.Join(waitingNames[role], ", ")
		notes = append(notes, fmt.Sprintf("%s waits: needs %d more %s (~%.1f MHz span)", names, extra, prof.Name, prof.UsableSpanMHz))
	}

	if moreNeeded == 0 && len(notes) == 0 {
		for _, rx := range states {
			if rx.center != 0 && prev.ReceiverCenter[rx.in.ID] != 0 &&
				prev.ReceiverCenter[rx.in.ID] == rx.center && len(rx.channels) > 0 {
				notes = append(notes, fmt.Sprintf("Kept %s at %.3f MHz", rx.in.ID, rx.center))
			}
		}
	}

	notes = append(notes, phase8SharedReceiverNotes(needs)...)

	return Assignment{
		Receivers:           outRx,
		Channels:            outCh,
		MoreReceiversNeeded: moreNeeded,
		MoreReceiverProfile: suggestProfile,
		Notes:               notes,
	}
}

// Preview is an alias for Plan (preview API / console).
func Preview(channels []ChannelIn, systems []SystemIn, receivers []ReceiverIn, prev Previous) Assignment {
	return Plan(channels, systems, receivers, prev)
}

func expandChannel(ch ChannelIn, sysByID map[string]SystemIn) channelNeed {
	role := "analog"
	if ch.Digital {
		role = "digital"
	}
	need := channelNeed{in: ch, role: role}

	if ch.FrequencyMHz > 0 {
		need.freqs = []float64{ch.FrequencyMHz}
	}

	if ch.SystemID != "" {
		if sys, ok := sysByID[ch.SystemID]; ok {
			kind := strings.ToLower(sys.Kind)
			if kind == "trunked" {
				need.required = append(need.required, sys.ControlMHz...)
				need.wanted = append(need.wanted, sys.VoiceMHz...)
				need.freqs = mergeFreqs(need.freqs, sys.ControlMHz)
				need.freqs = mergeFreqs(need.freqs, sys.VoiceMHz)
			} else {
				need.freqs = mergeFreqs(need.freqs, sys.FrequenciesMHz)
			}
		}
	}

	if len(need.freqs) == 0 && ch.FrequencyMHz > 0 {
		need.freqs = []float64{ch.FrequencyMHz}
	}
	need.freqs = uniqueSorted(need.freqs)
	return need
}

func trunkedPartial(need channelNeed, sysByID map[string]SystemIn, assign map[string]string, all []channelNeed) string {
	if need.in.SystemID == "" {
		return ""
	}
	sys, ok := sysByID[need.in.SystemID]
	if !ok || strings.ToLower(sys.Kind) != "trunked" {
		return ""
	}
	if len(sys.ControlMHz) == 0 {
		return ""
	}
	rxID := assign[need.in.ID]
	if rxID == "" {
		return "trunked system partial: control not assigned"
	}
	// Collect freqs on same receiver from channels sharing system
	var onRx []float64
	for _, n := range all {
		if assign[n.in.ID] != rxID {
			continue
		}
		onRx = mergeFreqs(onRx, n.freqs)
	}
	for _, c := range sys.ControlMHz {
		found := false
		for _, f := range onRx {
			if f == c {
				found = true
				break
			}
		}
		if !found {
			return fmt.Sprintf("trunked system %s partial: control %.3f MHz not on receiver", sys.ID, c)
		}
	}
	return ""
}

func mergeFreqs(a, b []float64) []float64 {
	out := append(append([]float64(nil), a...), b...)
	return uniqueSorted(out)
}

func uniqueSorted(freqs []float64) []float64 {
	if len(freqs) == 0 {
		return nil
	}
	m := map[float64]struct{}{}
	for _, f := range freqs {
		m[f] = struct{}{}
	}
	out := make([]float64, 0, len(m))
	for f := range m {
		out = append(out, f)
	}
	sort.Float64s(out)
	return out
}