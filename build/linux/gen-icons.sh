#!/bin/sh
# Regenerates the hicolor icon theme files for the Linux packages from
# build/appicon.png (1024 px) and build/logo.svg. Needs ImageMagick 7.
# Run from the repository root after changing the logo:
#
#	sh build/linux/gen-icons.sh
set -eu
id=io.github.mr0xb.Sheetsmith
out=build/linux/icons/hicolor
for s in 16 24 32 48 64 128 256 512; do
	mkdir -p "$out/${s}x${s}/apps"
	magick build/appicon.png -filter Lanczos -resize "${s}x${s}" -strip \
		-define png:compression-level=9 "PNG32:$out/${s}x${s}/apps/$id.png"
done
mkdir -p "$out/scalable/apps"
cp build/logo.svg "$out/scalable/apps/$id.svg"
