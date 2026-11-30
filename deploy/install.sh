#!/bin/bash
# Install MeshRelayServerFeeder on Raspberry Pi OS 64-bit (or other Debian-based boards).
set -euo pipefail

INSTALL_DIR=/opt/meshrelay-feeder
ETC_DIR=/etc/meshrelay-feeder
DATA_DIR=/var/lib/meshrelay-feeder
LOG_DIR=/var/log/meshrelay-feeder
RTL_ETC=/etc/rtl_airband
SRC_DIR="$(cd "$(dirname "$0")/.." && pwd)"
FEEDER_USER=meshrelayfeeder

if [[ "$(id -u)" -ne 0 ]]; then
  echo "run as root: sudo $0" >&2
  exit 1
fi

export DEBIAN_FRONTEND=noninteractive

# Wait for any first-boot apt upgrade / unattended-upgrades to release dpkg.
echo "waiting for apt lock..."
for i in $(seq 1 180); do
  if ! fuser /var/lib/dpkg/lock-frontend >/dev/null 2>&1 \
    && ! fuser /var/lib/dpkg/lock >/dev/null 2>&1 \
    && ! pgrep -x apt >/dev/null 2>&1 \
    && ! pgrep -x apt-get >/dev/null 2>&1 \
    && ! pgrep -x dpkg >/dev/null 2>&1; then
    break
  fi
  sleep 10
done

apt-get update
apt-get install -y git build-essential cmake pkg-config libopus-dev libopusfile-dev \
  libmp3lame-dev librtlsdr-dev rtl-sdr libusb-1.0-0-dev libshout3-dev libconfig++-dev \
  libfftw3-dev curl python3 rsync openssl

# Service user (not root).
if ! id "$FEEDER_USER" &>/dev/null; then
  useradd --system --home "$DATA_DIR" --shell /usr/sbin/nologin "$FEEDER_USER"
fi
getent group plugdev >/dev/null && usermod -aG plugdev "$FEEDER_USER" || true
getent group dialout >/dev/null && usermod -aG dialout "$FEEDER_USER" || true

# Install a current Go toolchain (distro Go is often too old for go.mod).
GO_VER=1.24.2
if ! command -v go >/dev/null 2>&1 || [[ "$(go env GOVERSION 2>/dev/null || true)" < "go1.22" ]]; then
  ARCH=$(uname -m)
  case "$ARCH" in
    aarch64|arm64) GO_ARCH=arm64 ;;
    x86_64|amd64) GO_ARCH=amd64 ;;
    *) echo "unsupported arch $ARCH" >&2; exit 1 ;;
  esac
  curl -fsSL "https://go.dev/dl/go${GO_VER}.linux-${GO_ARCH}.tar.gz" -o /tmp/go.tgz
  rm -rf /usr/local/go
  tar -C /usr/local -xzf /tmp/go.tgz
  ln -sfn /usr/local/go/bin/go /usr/local/bin/go
  ln -sfn /usr/local/go/bin/gofmt /usr/local/bin/gofmt
fi
export PATH=/usr/local/go/bin:$PATH
echo "go: $(go version)"

# Build rtl_airband from source if missing.
if ! command -v rtl_airband >/dev/null 2>&1; then
  echo "building rtl_airband..."
  TMP=$(mktemp -d)
  URL="https://github.com/rtl-airband/RTLSDR-Airband/archive/refs/tags/v7.0.0.tar.gz"
  curl -fsSL --retry 3 --max-time 180 "$URL" -o "$TMP/rtl_airband.tgz"
  tar -xzf "$TMP/rtl_airband.tgz" -C "$TMP"
  SRC=$(echo "$TMP"/RTLSDR-Airband-*)
  CMAKE_ARGS=(-DNFM=ON -DRTLSDR=ON -DSOAPYSDR=OFF -DPULSEAUDIO=OFF)
  if ! cmake -S "$SRC" -B "$TMP/build" "${CMAKE_ARGS[@]}" -DPLATFORM=native; then
    cmake -S "$SRC" -B "$TMP/build" "${CMAKE_ARGS[@]}" -DPLATFORM=generic
  fi
  cmake --build "$TMP/build" -j"$(nproc)"
  cmake --install "$TMP/build"
  hash -r || true
  rm -rf "$TMP"
fi
RTL_BIN=$(command -v rtl_airband)
if [[ -z "$RTL_BIN" ]]; then
  echo "rtl_airband binary not found after build" >&2
  exit 1
fi
echo "rtl_airband: $RTL_BIN"

mkdir -p "$INSTALL_DIR" "$ETC_DIR" "$RTL_ETC" "$DATA_DIR" "$LOG_DIR"
# Keep .git so console git pull / update works on the device.
rsync -a --delete \
  --exclude /meshrelay-feeder \
  --exclude /meshrelay-feeder.exe \
  "$SRC_DIR"/ "$INSTALL_DIR"/

cd "$INSTALL_DIR"
export CGO_ENABLED=1
export GOTOOLCHAIN=auto
FEEDER_VER=$(git -C "$INSTALL_DIR" describe --tags --always --dirty 2>/dev/null || echo dev)
go build -buildvcs=false -tags libopus \
  -ldflags "-X main.version=${FEEDER_VER}" \
  -o "$INSTALL_DIR/meshrelay-feeder" ./cmd/meshrelay-feeder

if [[ ! -f "$ETC_DIR/config.json" ]]; then
  cp "$INSTALL_DIR/config.example.json" "$ETC_DIR/config.json"
  chmod 600 "$ETC_DIR/config.json"
  PW=$(openssl rand -base64 12 | tr -d '/+=' | cut -c1-14)
  python3 - <<PY
import json
p="$ETC_DIR/config.json"
with open(p) as f: c=json.load(f)
c["console_password"]="$PW"
with open(p,"w") as f: json.dump(c,f,indent=2); f.write("\n")
print("console password:", "$PW")
PY
fi

"$INSTALL_DIR/meshrelay-feeder" \
  -config "$ETC_DIR/config.json" \
  -rtl-airband-conf "$RTL_ETC/rtl_airband.conf" \
  -write-configs

# USB: autosuspend off + group ACL for RTL-SDR and Airspy.
cat >/etc/udev/rules.d/20-meshrelay-sdr.rules <<'EOF'
SUBSYSTEM=="usb", ATTRS{idVendor}=="0bda", ATTRS{idProduct}=="2838", MODE="0660", GROUP="plugdev", TEST=="power/control", ATTR{power/control}="on"
SUBSYSTEM=="usb", ATTRS{idVendor}=="0bda", ATTRS{idProduct}=="2832", MODE="0660", GROUP="plugdev", TEST=="power/control", ATTR{power/control}="on"
SUBSYSTEM=="usb", ATTRS{idVendor}=="1d50", ATTRS{idProduct}=="60a1", MODE="0660", GROUP="plugdev"
SUBSYSTEM=="usb", ATTRS{idVendor}=="1d50", ATTRS{idProduct}=="60a2", MODE="0660", GROUP="plugdev"
EOF
udevadm control --reload-rules || true

chown -R "$FEEDER_USER:$FEEDER_USER" "$DATA_DIR" "$LOG_DIR"
chown -R root:"$FEEDER_USER" "$ETC_DIR"
chmod 750 "$ETC_DIR"
chmod 640 "$ETC_DIR/config.json" 2>/dev/null || true
chown -R "$FEEDER_USER:$FEEDER_USER" "$INSTALL_DIR"

sed "s|/usr/local/bin/rtl_airband|$RTL_BIN|" "$INSTALL_DIR/deploy/rtl_airband.service" >/etc/systemd/system/rtl_airband.service
cp "$INSTALL_DIR/deploy/meshrelay-feeder.service" /etc/systemd/system/meshrelay-feeder.service

systemctl daemon-reload
systemctl enable rtl_airband meshrelay-feeder
systemctl restart rtl_airband
systemctl restart meshrelay-feeder

echo "OK — console at http://$(hostname -I | awk '{print $1}'):8820/"
echo "Digital decode (optional): sudo bash $INSTALL_DIR/deploy/install-sdrtrunk.sh"
echo "JMBE (optional):           sudo bash $INSTALL_DIR/deploy/jmbe-setup.sh"
systemctl --no-pager --full status meshrelay-feeder rtl_airband | sed -n '1,40p'