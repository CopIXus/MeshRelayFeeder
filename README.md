# MeshRelayFeeder

Raspberry Pi (or Linux) service that **receives** conventional analog NFM radio via an SDR, gates on CTCSS/DCS, encodes Opus, and logs into [MeshRelayServer](https://github.com/RyanR3/MeshRelayServer) as **LMR gateway** users. MeshRelayServer then carries the audio to MeshRelay phones / ATAK plugins and can publish **radio-tower CoT markers** to a TAK Server for ATAK / WinTAK / iTAK.

This feeder does **not** transmit RF, does **not** speak Zello or CoT itself, and does **not** enroll with TAK. Pins and TAK membership live on MeshRelayServer.

> **Operational note:** Example configs use **placeholder** frequencies and hosts. Put your real channel plan and credentials only in `/etc/meshrelay-feeder/config.json` (gitignored) on the device.

## How the system fits together

```mermaid
flowchart LR
  RF[Analog NFM RF] --> SDR[RTL-SDR / Airspy]
  SDR --> RTL[rtl_airband<br/>NFM demod → PCM/UDP]
  RTL --> FEED[MeshRelayFeeder<br/>CTCSS/DCS · Opus · MRS1]
  FEED -->|UDP :5000 LMR gateway| MRS[MeshRelayServer]
  MRS --> PHONE[MeshRelay app / ATAK plugin]
  MRS -->|CoT markers + optional audio path| TAK[TAK Server]
  TAK --> ATAK[ATAK / WinTAK / iTAK]
```

### End-to-end path (audio + map)

```mermaid
sequenceDiagram
  participant RF as RF channel
  participant RTL as rtl_airband
  participant F as MeshRelayFeeder
  participant M as MeshRelayServer
  participant T as TAK Server
  participant A as ATAK

  RF->>RTL: NFM carrier
  RTL->>F: PCM UDP (float32 @ 16 kHz)
  Note over F: Tone gate opens on CTCSS/DCS match
  F->>F: Opus encode
  F->>M: MRS1 audio as LMR gateway user
  Note over M: Bridge online on LMR channel 100–149
  M->>T: Show-in-ATAK CoT at configured lat/lon
  T->>A: Marker visible to users in shared TAK groups
  M->>A: Optional listen via MeshRelay ATAK plugin / phones
```

### What each piece owns

| Component | Responsibility |
|-----------|----------------|
| **SDR + rtl_airband** | Tune, demodulate NFM, stream raw PCM to localhost UDP ports |
| **MeshRelayFeeder** | Tone gate, Opus encode, keep MRS1 sessions online as LMR gateways |
| **MeshRelayServer** | Authenticate LMR users, assign bridge channels, relay audio, publish TAK markers when *Show in ATAK* is on |
| **TAK Server** | Distribute CoT to clients; group membership controls who sees markers |
| **ATAK** | Display markers / hear audio if the device user shares TAK groups with the MeshRelay dispatch link |

```mermaid
flowchart TB
  subgraph edge [Edge — Pi]
    SDR[SDR]
    RTL[rtl_airband]
    CFG["/etc/meshrelay-feeder/config.json"]
    FEED[meshrelay-feeder]
    UI[Console :8820]
    SDR --> RTL --> FEED
    CFG --> FEED
    UI --> CFG
  end

  subgraph server [MeshRelayServer]
    LMR[LMR bridges<br/>gateway accounts]
    ATAKPIN[Show in ATAK lat/lon]
    TAKLINK[Agency TAK enrollment]
    LMR --- ATAKPIN
    TAKLINK --- ATAKPIN
  end

  subgraph tak [TAK]
    GROUPS[Groups e.g. agency channel]
    CLIENTS[ATAK clients in those groups]
    GROUPS --> CLIENTS
  end

  FEED -->|LMR username/password| LMR
  ATAKPIN -->|CoT| GROUPS
```

## Architecture (feeder internals)

```mermaid
flowchart TB
  PCM[UDP PCM listeners<br/>one port per channel] --> GATE[CTCSS / DCS gate<br/>pre-roll + hang]
  GATE -->|open| OPUS[Opus @ 16 kHz]
  OPUS --> SESS[MRS1 clients<br/>one per server × feed]
  SESS --> UDP[UDP to MeshRelayServer :5000]
  CFG[config.json] --> PCM
  CFG --> SESS
```

Per configured **channel** and **MeshRelay server feed**:

1. **LMR gateway** — username/password from a MeshRelayServer LMR bridge. The server pins the mesh channel (typically 100–149) and auto-grants floor for gateway audio.
2. **Zello inject** *(optional, later)* — separate account on mesh channels 150–199 so MeshRelayServer can bridge to Zello Work. Not required for TAK pins.

## MeshRelayServer setup (required for TAK)

On the MeshRelayServer dashboard (agency that should own the radios):

1. Create one **LMR bridge** per feeder channel (name, gateway username/password).
2. Drag the target **agency** onto each bridge.
3. Enable **Show in ATAK** and set **lat / lon** (tower or site pin).
4. Under **Settings → TAK Server** for that agency, enroll against your TAK Server (username/password from TAK Portal). Tick the TAK **groups** that should see markers (for example your public-sector / agency share group).
5. Confirm each bridge shows *sent to the TAK server* (not “no TAK connection”).

ATAK devices only see markers if their TAK account shares at least one of those groups with the MeshRelay dispatch enrollment.

## Install (Raspberry Pi OS 64-bit)

```bash
# Copy this tree to the Pi, then:
sudo bash deploy/install.sh
```

The install script:

- Installs build deps and [RTLSDR-Airband](https://github.com/rtl-airband/RTLSDR-Airband) if needed  
- Builds the feeder with `-tags libopus` (CGO + `libopus-dev`)  
- Seeds `/etc/meshrelay-feeder/config.json` from `config.example.json` with a random **console** password  
- Enables `meshrelay-feeder` and `rtl_airband` systemd units  

Console UI: `http://<pi-ip>:8820/`

Without `-tags libopus`, the binary still speaks MRS1 but Opus frames are silence stubs (useful for login tests only).

## Configure

1. Edit `/etc/meshrelay-feeder/config.json` **or** use the console cards: Customization, Channels, MeshRelay servers, SDR, System.  
   The header name and one logo per channel are set under Customization (logos stay on the device, next to the config). CPU temperature is shown in °F with an in-range / warm / high badge. Supply voltage and current, when the board can measure them, are compared with `power_min_volts` (default 4.80) and `power_min_amps` (default 2.50); an undervoltage flag warns even when a current meter is absent.  
2. Set each feed’s `lmr_username` / `lmr_password` to match LMR bridges on MeshRelayServer.  
3. Set `agency` to the MeshRelay agency ID.  
4. Save — the console rewrites rtl_airband config and restarts services.  

Example shape (placeholders only): see [`config.example.json`](config.example.json) and [`internal/channels/example_channels.json`](internal/channels/example_channels.json).

**Channel naming (recommended):** `STATE County Discipline` — display `TN Carter Sheriff`, id `tn_carter_sheriff` (USA implied; omit the word County). Same name on the MeshRelay LMR bridge so ATAK markers match the feeder table.

### One vs two dongles

Configure each stick under `sdr.devices` (center MHz, gain, optional USB serial). Assign channels with `device_id`. Channels far outside the first stick’s span set `needs_second_dongle` and point at the second device. If that stick is missing from USB, rtl_airband is generated without it so the first stick keeps running. A second RTL-SDR needs a solid 5.1 V / 2.5 A supply or a powered USB hub.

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

Useful to prove MRS1 login and “Online” on an LMR bridge without an SDR.

## Build / test

```bash
go test ./...
go build -tags libopus -o meshrelay-feeder ./cmd/meshrelay-feeder
```

Includes MeshRelayServer MRS1 test vectors in `testdata/mrs1_vectors.json`.

## Security

- Never commit real frequencies, site addresses, MeshRelay/TAK usernames, or passwords.  
- `config.json` is gitignored; examples use `CHANGE_ME` / `example.org`.  
- Console password is hashed in the running process path via the web UI login cookie; protect `:8820` on the LAN.  
- LMR gateway passwords are stored on the Pi for outbound MRS1 auth — treat the device as a credential host.

## License

MIT — see [LICENSE](LICENSE).

MeshRelayServer is AGPL-3.0. This repository reimplements the published MRS1 wire format and does not vendor that server’s source. rtl_airband / RTLSDR-Airband are separate projects with their own licenses.
