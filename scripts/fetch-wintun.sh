#!/usr/bin/env bash
# Downloads wintun.dll next to the built exe (build/bin). It is NOT committed
# to git.
#
# This is the only runtime file TomorrowClient still needs: Xray
# is linked into the binary, but it loads wintun.dll at runtime to create the
# TUN adapter, and Windows only searches the application directory for it.
#
# Usage: bash scripts/fetch-wintun.sh
set -euo pipefail

WINTUN_VER="0.14.1"
WINTUN_SHA256="07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/build/bin"
TMP="$(mktemp -d)"
mkdir -p "$BIN"
trap 'rm -rf "$TMP"' EXIT

echo ">> wintun v$WINTUN_VER"
curl -fsSL -o "$TMP/wintun.zip" "https://www.wintun.net/builds/wintun-$WINTUN_VER.zip"
(cd "$TMP" && printf '%s  wintun.zip\n' "$WINTUN_SHA256" | sha256sum -c -)
unzip -p "$TMP/wintun.zip" "wintun/bin/amd64/wintun.dll" > "$BIN/wintun.dll"
unzip -p "$TMP/wintun.zip" "wintun/LICENSE.txt" > "$BIN/WINTUN-LICENSE.txt"

echo ">> done"
ls -1 "$BIN"
