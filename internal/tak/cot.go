package tak

import (
	"fmt"
	"strings"
	"time"
)

const defaultStale = 20 * time.Minute

// Location is one radio GPS fix to publish as CoT.
type Location struct {
	RadioID    string
	Callsign   string
	Lat, Lon   float64
	AltitudeM  float64
	ObservedAt time.Time
	SystemID   string
}

// BuildDetectionCoT builds a non-contact detection marker (a-n-G).
func BuildDetectionCoT(loc Location) string {
	uid := stableUID(loc.SystemID, loc.RadioID)
	start := loc.ObservedAt.UTC()
	if start.IsZero() {
		start = time.Now().UTC()
	}
	stale := start.Add(defaultStale)
	now := time.Now().UTC()
	callsign := loc.Callsign
	if callsign == "" {
		callsign = "RID-" + loc.RadioID
	}
	remarks := fmt.Sprintf("radio_id=%s", loc.RadioID)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<event version="2.0" uid="%s" type="a-n-G" how="m-g" time="%s" start="%s" stale="%s">
  <point lat="%.6f" lon="%.6f" hae="%.1f" ce="20.0" le="9999999"/>
  <detail>
    <contact callsign="%s"/>
    <remarks>%s</remarks>
  </detail>
</event>
`, xmlEsc(uid), fmtTime(now), fmtTime(start), fmtTime(stale),
		loc.Lat, loc.Lon, loc.AltitudeM, xmlEsc(callsign), xmlEsc(remarks))
}

func stableUID(systemID, radioID string) string {
	sys := systemID
	if sys == "" {
		sys = "lmr"
	}
	return fmt.Sprintf("MeshRelayFeeder-%s-%s", sys, radioID)
}

func fmtTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func xmlEsc(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

const heartbeatStale = 2 * time.Minute

// BuildHeartbeatCoT is a lightweight a-f-G-U-C keep-alive for the CoT TLS stream.
func BuildHeartbeatCoT(uid string) string {
	if uid == "" {
		uid = "MeshRelayFeeder-heartbeat"
	}
	now := time.Now().UTC()
	stale := now.Add(heartbeatStale)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<event version="2.0" uid="%s" type="a-f-G-U-C" how="h-g-i-g-o" time="%s" start="%s" stale="%s">
  <point lat="0.0" lon="0.0" hae="0.0" ce="9999999" le="9999999"/>
  <detail><contact callsign="MeshRelayFeeder"/></detail>
</event>
`, xmlEsc(uid), fmtTime(now), fmtTime(now), fmtTime(stale))
}
