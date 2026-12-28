#!/usr/bin/env bash
set -euo pipefail
root=$(cd -- "$(dirname -- "$0")/../.." && pwd)
out=${1:-"$root/.cache/linux-desktop"}
mkdir -p -- "$out"
out=$(cd -- "$out" && pwd)
cd -- "$root"
webkit=webkit2gtk-4.1
pkg-config --exists "$webkit" gtk+-3.0
if [[ -n "${KIKI_LINUX_BINARY:-}" ]]; then
  install -m 755 -- "$KIKI_LINUX_BINARY" "$out/kiki-desktop"
else
  CGO_ENABLED=0 go build -trimpath -o "$out/kiki-desktop" .
fi
cc -O2 -Wall -o "$out/kiki-webview" desktop/linux/webview.c $(pkg-config --cflags --libs "$webkit" gtk+-3.0)
cp -- install-desktop-linux.sh "$out/"
(cd -- "$out" && sha256sum kiki-desktop kiki-webview > SHA256SUMS)
