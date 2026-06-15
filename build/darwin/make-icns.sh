#!/usr/bin/env bash
# Generates build/darwin/icon.icns from the icon source.
#
# Prefers a pre-rendered build/darwin/icon.png master (1024x1024) when present,
# since a hand-exported PNG renders gradients/shadows more faithfully than the
# built-in qlmanage SVG rasterizer. Falls back to rasterizing icon.svg.
#
# Uses only tools shipped with macOS (sips to resize, iconutil to assemble), so
# no extra dependencies are required.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
png="$here/icon.png"
svg="$here/icon.svg"
icns="$here/icon.icns"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Obtain a 1024px master PNG, preferring the hand-exported one.
master="$work/master.png"
if [ -f "$png" ]; then
	sips -z 1024 1024 "$png" --out "$master" >/dev/null
elif [ -f "$svg" ]; then
	qlmanage -t -s 1024 -o "$work" "$svg" >/dev/null 2>&1
	rendered="$work/$(basename "$svg").png"
	[ -f "$rendered" ] || { echo "error: failed to rasterize $svg"; exit 1; }
	cp "$rendered" "$master"
else
	echo "error: no icon source found ($png or $svg)"; exit 1
fi

# Build the .iconset with every size macOS expects (1x and 2x variants).
iconset="$work/icon.iconset"
mkdir -p "$iconset"
gen() { # gen <pixels> <filename>
	sips -z "$1" "$1" "$master" --out "$iconset/$2" >/dev/null
}
gen 16   icon_16x16.png
gen 32   icon_16x16@2x.png
gen 32   icon_32x32.png
gen 64   icon_32x32@2x.png
gen 128  icon_128x128.png
gen 256  icon_128x128@2x.png
gen 256  icon_256x256.png
gen 512  icon_256x256@2x.png
gen 512  icon_512x512.png
gen 1024 icon_512x512@2x.png

iconutil -c icns "$iconset" -o "$icns"
echo "wrote $icns"

