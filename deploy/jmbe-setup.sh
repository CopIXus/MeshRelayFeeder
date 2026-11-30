#!/usr/bin/env bash
# Build/install JMBE 3.0.0 for SDRTrunk digital decode (Pi / mini PC).
# Run after deploy/install-sdrtrunk.sh (as root).
set -euo pipefail

DATA_DIR="${MESHRELAY_DATA_DIR:-/var/lib/meshrelay-feeder}"
SDR_APP="$DATA_DIR/sdrtrunk/app"
JMBE_DIR="$DATA_DIR/SDRTrunk/jmbe"
CREATOR_VER=3.0.0
ARCH=$(uname -m)

case "$ARCH" in
  aarch64|arm64) CREATOR_ASSET="jmbe-creator-linux-aarch64-v${CREATOR_VER}.zip" ;;
  x86_64|amd64)  CREATOR_ASSET="jmbe-creator-linux-x86_64-v${CREATOR_VER}.zip" ;;
  *) echo "jmbe-setup: unsupported arch $ARCH" >&2; exit 1 ;;
esac

if [[ "$(id -u)" -ne 0 ]]; then
  echo "run as root: sudo $0" >&2
  exit 1
fi

if [[ ! -x "$SDR_APP/bin/sdr-trunk" && ! -d "$SDR_APP/lib" ]]; then
  echo "jmbe-setup: SDRTrunk not found at $SDR_APP — run deploy/install-sdrtrunk.sh first" >&2
  exit 1
fi

mkdir -p "$JMBE_DIR"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

URL="https://github.com/DSheirer/jmbe/releases/download/v${CREATOR_VER}/${CREATOR_ASSET}"
echo "Downloading $URL"
curl -fsSL --retry 3 -o "$TMP/jmbe-creator.zip" "$URL"
# Optional: verify sha256 when a known-good hash is pinned for your arch.
unzip -q "$TMP/jmbe-creator.zip" -d "$TMP/creator"
CREATOR_BIN=$(find "$TMP/creator" -type f -name creator | head -1)
if [[ -z "$CREATOR_BIN" ]]; then
  echo "jmbe-setup: creator binary missing in zip" >&2
  exit 1
fi
chmod +x "$CREATOR_BIN"
( cd "$(dirname "$CREATOR_BIN")/.." && ./bin/creator )

JAR=$(find "$TMP" -name 'jmbe-*.jar' ! -name '*api*' | head -1)
if [[ -z "$JAR" ]]; then
  JAR=$(find /root -maxdepth 4 -name 'jmbe-*.jar' ! -name '*api*' 2>/dev/null | head -1)
fi
if [[ -z "$JAR" || ! -f "$JAR" ]]; then
  echo "jmbe-setup: jmbe-*.jar not produced — see jmbe-creator README" >&2
  exit 1
fi

cp -f "$JAR" "$JMBE_DIR/jmbe-${CREATOR_VER}.jar"
echo "Installed $JMBE_DIR/jmbe-${CREATOR_VER}.jar"

# Swap jmbe-api in the SDRTrunk tree when a matching api jar is bundled nearby.
API_SRC=$(find "$TMP/creator" "$JMBE_DIR" -name "jmbe-api-${CREATOR_VER}.jar" 2>/dev/null | head -1)
if [[ -n "$API_SRC" && -d "$SDR_APP/lib" ]]; then
  for old in "$SDR_APP"/lib/jmbe-api-*.jar; do
    [[ -f "$old" ]] || continue
    cp -f "$API_SRC" "$old"
    echo "Updated $(basename "$old") from $API_SRC"
    break
  done
fi

chown -R meshrelayfeeder:meshrelayfeeder "$DATA_DIR/SDRTrunk" 2>/dev/null || true

# Headless Java prefs: point SDRTrunk at the JMBE library (user: meshrelayfeeder).
PREFS_ROOT="$DATA_DIR/.java/.userPrefs/io/github/dsheirer"
mkdir -p "$PREFS_ROOT/jmbe"
cat >"$PREFS_ROOT/jmbe/prefs.xml" <<EOF
<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<!DOCTYPE map SYSTEM "http://java.sun.com/dtds/preferences.dtd">
<map MAPXML_VERSION="1.0">
  <entry key="library.path" value="${JMBE_DIR}/jmbe-${CREATOR_VER}.jar"/>
</map>
EOF
chown -R meshrelayfeeder:meshrelayfeeder "$DATA_DIR/.java" 2>/dev/null || true

echo ""
echo "=== Manual steps (if decode still fails) ==="
echo "1. Console → Digital (SDRTrunk): set JVM prefs / library path to:"
echo "   ${JMBE_DIR}/jmbe-${CREATOR_VER}.jar"
echo "2. On low-RAM boards set SCALAR in SDRTrunk decoder preferences (see local/_pi_scalar_java.sh)."
echo "3. Restart digital decode from the console after changing prefs."