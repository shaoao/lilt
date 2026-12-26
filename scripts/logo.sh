#!/bin/sh
# Rebuilds the app icon from assets/logo.svg: the 1024 PNG, the 512 PNG
# embedded in the binary for the Dock, and the .icns the bundle carries.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
qlmanage -t -s 1024 -o "$tmp" assets/logo.svg >/dev/null 2>&1
cp "$tmp/logo.svg.png" assets/logo.png
sips -z 512 512 assets/logo.png --out assets/logo-512.png >/dev/null
mkdir -p "$tmp/Lilt.iconset"
for size in 16 32 128 256 512; do
  sips -z "$size" "$size" assets/logo.png --out "$tmp/Lilt.iconset/icon_${size}x${size}.png" >/dev/null
  double=$((size * 2))
  sips -z "$double" "$double" assets/logo.png --out "$tmp/Lilt.iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$tmp/Lilt.iconset" -o assets/Lilt.icns
echo "assets/logo.png assets/logo-512.png assets/Lilt.icns"
