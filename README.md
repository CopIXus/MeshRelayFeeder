# MeshRelayFeeder

Linux edge service (Raspberry Pi or mini PC) that receives **analog NFM** and **digital LMR** (DMR/P25 via embedded SDRTrunk), gates analog audio on CTCSS/DCS, encodes Opus, and logs into [MeshRelayServer](https://github.com/RyanR3/MeshRelayServer) as **LMR gateway** users. The feeder can also enroll **radio GPS CoT** directly to a TAK Server for allowlisted radio IDs.

MeshRelayServer still carries voice to mesh phones / ATAK plugins and can publish agency-wide markers when configured there. This project does **not** transmit RF.

> **Operational note:** Example configs use placeholders only. Put real channel plans and credentials in `/etc/meshrelay-feeder/config.json` on the device — never commit them.

## How the system fits together

```mermaid
flowchart LR
  subgraph analog [Analog path]
    RFa[Analog NFM RF] --> SDRa[Stick 0 rtl_airband]
    SDRa --> PCM[PCM UDP]
    PCM --> GATE[CTCSS/DCS gate]
    GATE --> OPUS[Opus MRS1]
  end
  subgraph digital [Digital path]
    RFd[DMR/P25 RF] --> SDRd[Stick 1 SDRTrunk]
    SDRd --> AUDIO[PCM export UDP]
    AUDIO --> OPUS
  end
  OPUS --> MRS[MeshRelayServer]
  MRS --> PHONE[MeshRelay / ATAK plugin]
  FEED[MeshRelayFeeder] --> GATE
  FEED --> SDRd
  FEED -->|allowlisted radio GPS| TAK[TAK Server]
  MRS --> TAK
  TAK --> ATAK[ATAK / WinTAK / iTAK]
```

### End-to-end (voice + map)

```mermaid
sequenceDiagram
  participant RF as RF
  participant RTL as rtl_airband / SDRTrunk
  participant F as MeshRelayFeeder
  participant M as MeshRelayServer
  participant T as TAK Server
  participant A as ATAK

  RF->>RTL: carrier / trunked voice
  RTL->>F: PCM UDP
  Note over F: Analog: tone gate · Digital: talkgroup routing
  F->>F: Opus encode
  F->>M: MRS1 per LMR gateway feed
  Note over F: Radio GPS CoT for allowlisted IDs
  F->>T: CoT markers (feeder enrollment)
  M->>T: Optional agency markers from MRS
  T->>A: Shared TAK groups
```

### What each piece owns

| Component | Responsibility |
|-----------|----------------|
| **rtl_airband** | Analog sticks: tune, NFM demod, PCM to localhost UDP |
| **SDRTrunk (CopIXus fork)** | Digital sticks: trunked decode, audio export to feeder |
| **MeshRelayFeeder** | Tone gate, Opus, MRS1 sessions, SDR planner, TAK GPS CoT, console |
| **MeshRelayServer** | LMR bridges, mesh relay, optional agency TAK markers |
| **TAK Server** | CoT distribution; **feeder** and **agency** enrollments are separate users |

## Architecture (feeder internals)

```mermaid
flowchart TB
  PCM[UDP PCM per analog channel] --> GATE[CTCSS / DCS gate]
  DIG[SDRTrunk audio UDP] --> ROUTE[talkgroup → channel]
  GATE --> OPUS[Opus @ 16 kHz]
  ROUTE --> OPUS
  OPUS --> SESS[MRS1 clients]
  SESS --> UDP[MeshRelayServer :5000]
  PLAN[SDR planner / priorities] --> CFG[config.json]
  CFG --> PCM
  CFG --> DIG
  CFG --> TAKc[TAK client certs + allowlist]
```

Per **channel** and **MeshRelay server feed**:

1. **LMR gateway** — username/password from a MeshRelayServer LMR bridge.
2. **TAK GPS** — Console **TAK Server** card: client cert enrollment (dedicated portal user); **allowlist** of radio unit IDs; feeder speaks CoT for radio position when IDs match.

## MeshRelayServer setup (voice pins)

On the MeshRelayServer dashboard for the agency that owns the radios:

1. Create one **LMR bridge** per feeder channel (gateway username/password).
2. Drag the target **agency** onto each bridge.
3. Enable **Show in ATAK** and set **lat / lon** when you want MRS-owned tower pins.
4. Under **Settings → TAK Server**, enroll the **agency** dispatch user (from TAK Portal) and pick TAK groups.

ATAK users see MRS markers only when their TAK account shares groups with that agency enrollment. **Radio GPS CoT from the feeder uses a separate TAK enrollment** configured in the feeder console.

## Hardware: Pi vs mini PC

| | Raspberry Pi 5 (8 GB) | Mini PC (x86_64, 8+ GB) |
|--|----------------------|-------------------------|
| Analog + 1 digital stick | Recommended | Comfortable |
| Pi 3 / 1 GB | Analog only; SDRTrunk may OOM | — |
| USB | Official 5.1 V / 2.5 A supply; powered hub for 2+ sticks | Same discipline |
| Console | `http://<host>:8820/` | Same |

The console **System** card reports temperature, supply telemetry (when available), throttling / undervoltage flags, USB SDR inventory, and **git-based updates** when `/opt/meshrelay-feeder` retains `.git`.

### SDR planner

Use the console to assign sticks (`sdr.devices`), mark channels **digital**, set **priority** channels, and preview whether the plan fits available tuners. Adding sticks updates the plan; missing hardware is skipped when rewriting rtl_airband.

### Stick layout (example)

| Stick | Role | Typical center |
|-------|------|----------------|
| **0** | County analog (rtl_airband) | 154.64 MHz |
| **1** | City DMR (SDRTrunk) | 155.55 MHz |
| **2** | Rescue analog | 151.22 MHz |

Analog: `device_id` + `pcm_listen`. Digital: `"digital": true` (no `pcm_listen`); managed by embedded SDRTrunk.

## Install

### Base feeder (analog)

```bash
# Copy or clone this tree on the device, then:
sudo bash deploy/install.sh
```

`install.sh`:

- Creates system user **`meshrelayfeeder`** (not root), adds `plugdev` / `dialout`
- Installs build deps and [RTLSDR-Airband](https://github.com/rtl-airband/RTLSDR-Airband) when needed
- Rsyncs sources **including `.git`** to `/opt/meshrelay-feeder`
- Builds with `-ldflags "-X main.version=$(git describe …)"`
- Seeds config and writes `rtl_airband.conf` via **`-write-configs`** (skips digital channels without PCM)
- udev rules for RTL-SDR / Airspy (`MODE=0660`, `GROUP=plugdev`)
- Enables `meshrelay-feeder` and `rtl_airband` systemd units

### Digital decode

```bash
sudo bash /opt/meshrelay-feeder/deploy/install-sdrtrunk.sh
sudo bash /opt/meshrelay-feeder/deploy/jmbe-setup.sh   # JMBE 3.0.0 for DMR voice
```

`install-sdrtrunk.sh` downloads **only** the CopIXus fork release (no silent upstream fallback). `jmbe-setup.sh` builds/copies JMBE, updates `jmbe-api` when bundled, and seeds headless Java prefs under `/var/lib/meshrelay-feeder`.

Console: **Digital (SDRTrunk)** — enable decoder and talkgroup → MeshRelay routing. Low-RAM tuning hints live under `local/` (not shipped as product docs).

## Configure

1. Edit `/etc/meshrelay-feeder/config.json` or use console cards: Customization, Channels, MeshRelay servers, SDR, Digital, TAK, System.
2. Set each feed’s `lmr_username` / `lmr_password` to match LMR bridges on MeshRelayServer.
3. Save — the console rewrites rtl_airband and restarts services as needed.

**Channel naming (recommended):** `STATE County Discipline` — display `TN Carter Sheriff`, id `tn_carter_sheriff`.

Examples: [`config.example.json`](config.example.json), [`internal/channels/example_channels.json`](internal/channels/example_channels.json).

## WAV inject (no RF)

```json
{
  "inject_wav": "test.wav",
  "inject_channel": "dispatch"
}
```

```bash
go run -tags libopus ./cmd/meshrelay-feeder -config config.json
```

## Build / test

```bash
go test ./...
go build -buildvcs=false -tags libopus -ldflags "-X main.version=$(git describe --always --dirty)" -o meshrelay-feeder ./cmd/meshrelay-feeder
```

Write rtl_airband only:

```bash
./meshrelay-feeder -config /etc/meshrelay-feeder/config.json -rtl-airband-conf /etc/rtl_airband/rtl_airband.conf -write-configs
```

Without `-tags libopus`, MRS1 login still works but Opus payloads are silence stubs.

## Security

- Never commit real frequencies, credentials, or TAK client material.
- `config.json` stays on the device; examples use `CHANGE_ME`.
- Protect console `:8820` on the LAN; password is set on first install.
- Device-local helpers and Pi one-offs: [`local/README.md`](local/README.md) (gitignored patterns — do not commit secrets from there either).

## License

MIT — see [LICENSE](LICENSE).

MeshRelayServer is AGPL-3.0. This repository reimplements the published MRS1 wire format. rtl_airband and SDRTrunk are separate projects with their own licenses.