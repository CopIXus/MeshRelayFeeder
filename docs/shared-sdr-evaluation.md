# Phase 8: Shared SDR evaluation (optional)

Phase 8 is **evaluation only**. The default MeshRelay Feeder layout still runs **two decode paths**: analog via **rtl_airband** and digital via **embedded SDRTrunk**. This document describes why one stick cannot be shared today, what to try on a mini PC, how to judge success, and how to exercise **NBFM** on the CopIXus SDRTrunk fork.

## Current limitation

| Path | Decoder | Input | Typical stick role |
|------|---------|-------|-------------------|
| Analog county / rescue | rtl_airband (NFM → UDP PCM) | RTL-SDR or Airspy | `analog` receiver |
| City DMR / P25 | CopIXus SDRTrunk (EPD) | Usually a **second** RTL or Airspy | `digital` receiver |

A single USB SDR can only be opened by **one** process at a time. rtl_airband and SDRTrunk each claim their own device, so overlapping analog + digital plans (for example **154.64 MHz** county sheriff and **155.55 MHz** city DMR) currently consume **two** sticks even when all channels sit inside one Airspy Mini **~4.8 MHz** usable span.

The planner in `internal/plan` still assigns **separate roles** (`analog` vs `digital`). When analog and digital frequencies would fit one wide tuner, it may add an informational **Phase 8** note in `Assignment.Notes`; placement is unchanged.

## Evaluation goal (mini PC)

On a lab mini PC (same class as Pi 5 / 8 GB recommended for SDRTrunk):

1. Run **one** SDR (prefer Airspy Mini or R2 for span).
2. Decode **NBFM** analog channels inside **SDRTrunk** (CopIXus fork), not rtl_airband.
3. Feed exported PCM through the same feeder path used for digital audio (`sdr2tak.audio.v1` on `127.0.0.1:29502`) and apply the existing **tone gate** (CTCSS/DCS) before Opus/MeshRelay.

This is **not** a full dual-decoder merge in the feeder repo. It validates whether SDRTrunk NBFM quality and CPU cost are acceptable before any future unified-stick product work.

## Success criteria

| Criterion | What to verify |
|-----------|----------------|
| **Sub-audible tones** | CTCSS (e.g. 103.5 Hz) and DCS still reliably **open the tone gate** on exported PCM; no systematic false opens from demod artifacts. |
| **CPU / memory** | Sustained decode of NBFM + at least one DMR (or P25) channel on the target board without OOM; CPU headroom comparable to today’s two-stick layout **or** better. |
| **RF layout win** | Layouts like **county analog + city DMR** on a **~1 MHz** overlap (154.64 + 155.55) need **one** wide stick instead of two when analog moves into SDRTrunk. |
| **Operational parity** | MeshRelay LMR bridges still see gated audio; console channel status and naming unchanged. |

## Testing with CopIXus fork NBFM playlist channel

The feeder already emits `decodeConfigNBFM` playlist rows when a `RadioSystem` uses protocol **NBFM** / **nfm** (see `internal/sdrtrunk/playlist.go`).

### 1. Playlist entry (evaluation)

Add a conventional system to `config.json` (placeholder frequencies only in docs):

```json
{
  "id": "county_nbfm_eval",
  "name": "County NBFM Eval",
  "protocol": "nbfm",
  "kind": "conventional",
  "frequencies_mhz": [154.640]
}
```

Save via the console or restart the feeder so `WritePlaylist` regenerates under `/var/lib/meshrelay-feeder`. In SDRTrunk, enable the channel and confirm demodulated audio in the UI before relying on export.

### 2. Audio export

Ensure the fork’s **AudioFrameExporter** is active (`audio_export_*` in `SDRTrunk.properties`, patch notes in `deploy/patches/AudioFrameExporter-phase4.md`). PCM should arrive as NDJSON + `pcm_b64` on the digital listener (default **29502**).

### 3. Feeder routing and tone gate

Map the NBFM call metadata to a feeder channel that has CTCSS/DCS configured (same as rtl_airband analog channels). Use `digital.routes` or channel/talkgroup mapping patterns already used for DMR; for NBFM eval you may use a dedicated route keyed on `system` / `channel` from the export frame.

### 4. Record and compare

Optional: set `digital.debug_wav_dir` to capture raw decoder PCM per call, then run the same WAV through `inject_wav` with tone configuration to compare rtl_airband vs SDRTrunk NBFM on tone detection (`go test ./internal/audio/...` for gate regressions).

### 5. Planner hint

In the console plan preview, when county analog and city digital freqs fit one **airspy_mini** (or **airspy_r2**) span but roles still require two sticks, look for a note like:

`Phase 8: N freqs could share one receiver if analog-in-SDRTrunk is enabled`

That note does **not** change generated rtl_airband or playlist assignments until Phase 8 is implemented beyond evaluation.

## Out of scope (for now)

- Single-process sharing of rtl_airband and SDRTrunk on one device handle.
- Automatic planner merge of analog + digital onto one receiver.
- Production removal of rtl_airband for analog counties.

When evaluation passes on your site, document CPU numbers, tone gate settings, and playlist rows in your deployment notes and revisit hardware BOM (one Airspy Mini vs two RTL sticks).