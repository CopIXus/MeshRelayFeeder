#!/usr/bin/env bash
# Install CopIXus SDRTrunk + Xvfb for MeshRelayFeeder digital decode.
set -euo pipefail

DATA_DIR="${MESHRELAY_DATA_DIR:-/var/lib/meshrelay-feeder}"
SDR_DIR="$DATA_DIR/sdrtrunk"
ARCH=$(uname -m)
TAG="v0.6.2-radiotak.6"

die() { echo "ERROR install-sdrtrunk: $*" >&2; exit 1; }

export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq xvfb wget unzip openjdk-17-jre-headless libgtk-3-0 2>/dev/null \
  || apt-get install -y -qq xvfb wget unzip default-jre-headless libgtk-3-0t64 \
  || die "apt install failed"

# Free RTL sticks from kernel DVB driver so SDRTrunk can open them.
cat > /etc/modprobe.d/meshrelay-rtl-blacklist.conf <<'EOF'
blacklist dvb_usb_rtl28xxu
blacklist rtl2832_sdr
blacklist rtl2832
blacklist dvb_usb_v2
EOF
for m in dvb_usb_rtl28xxu rtl2832_sdr rtl2832 dvb_usb_v2; do
  rmmod "$m" 2>/dev/null || true
done

ASSET="sdr-trunk-linux-aarch64-${TAG}.zip"
if [[ "$ARCH" == "x86_64" ]]; then
  ASSET="sdr-trunk-linux-x86_64-${TAG}.zip"
fi

mkdir -p "$SDR_DIR"
DEST="$SDR_DIR/app"
TMP=$(mktemp -d)
cd "$TMP"
URL="https://github.com/CopIXus/sdrtrunk/releases/download/${TAG}/${ASSET}"
echo "Downloading $URL"
if ! wget -q --show-progress -O sdr.zip "$URL"; then
  die "CopIXus fork release missing: ${TAG}/${ASSET} — will not install upstream SDRTrunk"
fi
rm -rf "$DEST"
mkdir -p "$DEST"
unzip -q sdr.zip -d "$DEST"
# zip may contain a single top-level folder
if [[ ! -d "$DEST/bin" ]]; then
  inner=$(find "$DEST" -mindepth 1 -maxdepth 1 -type d | head -1)
  if [[ -n "$inner" ]]; then
    shopt -s dotglob
    mv "$inner"/* "$DEST"/ 2>/dev/null || true
    rmdir "$inner" 2>/dev/null || true
  fi
fi
echo "$TAG" > "$DEST/.sdrtrunk-tag"
chmod +x "$DEST/bin/"* 2>/dev/null || true
chown -R meshrelayfeeder:meshrelayfeeder "$DATA_DIR" 2>/dev/null || true
rm -rf "$TMP"
echo "SDRTrunk installed at $DEST (tag $TAG)"
echo "Pi 3 / 1GB RAM will struggle. Pi 5 8GB or a mini PC is recommended for DMR decode."
echo ""
echo "=== JMBE (DMR voice) ==="
echo "Digital decode needs JMBE 3.0.0. Run:"
echo "  sudo bash /opt/meshrelay-feeder/deploy/jmbe-setup.sh"
echo "That script downloads jmbe-creator, builds jmbe-3.0.0.jar under"
echo "  $DATA_DIR/SDRTrunk/jmbe/"
echo "updates jmbe-api in the SDRTrunk lib folder when present, and seeds headless Java prefs."
echo "See local/_pi_scalar_java.sh and local/README.md for low-RAM SCALAR tuning."