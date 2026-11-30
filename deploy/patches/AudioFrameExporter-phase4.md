# AudioFrameExporter — Phase 4 fork changes

Apply on the CopIXus SDRTrunk fork (baseline **v0.6.2-radiotak.6** or current `main`). These changes are required for config-driven digital routing metadata and lower-latency PCM batches from the feeder.

## NDJSON fields

Each `sdr2tak.audio.v1` line must include optional routing metadata (already consumed by `internal/feeder/digital.go`):

| Field | Type | Description |
|-------|------|-------------|
| `system` | string | Playlist / decode system name |
| `site` | string | Site label from decoder |
| `channel` | string | Logical channel name |
| `frequency_hz` | long | Active RF frequency in Hz |
| `seq` | long | Monotonic frame sequence per call |
| `sample_offset` | long | Source-rate sample index for gap detection |

## Batch / poll tuning

| Constant | Was | Phase 4 |
|----------|-----|---------|
| `SAMPLE_RATE` | 8000 | 8000 (unchanged) |
| `BATCH_SAMPLES` | 800 (100 ms) | **320** (40 ms) |
| Poll interval in export loop | ~50 ms | **10 ms** |

Smaller batches align with the feeder 20 ms Opus pacer and reduce startup jitter buffer delay.

## Verification

1. Start SDRTrunk with audio export enabled (`audio_export_*` in `SDRTrunk.properties`).
2. Connect feeder digital bridge on `127.0.0.1:29502`.
3. Trigger a DMR call; confirm NDJSON includes `system` and `seq`, and PCM arrives in ~40 ms chunks.

See `AudioFrameExporter.java.diff` for a unified diff against the known exporter.