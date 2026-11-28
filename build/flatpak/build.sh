#!/bin/sh
# Builds and installs Sheetsmith inside flatpak-builder (the sheetsmith
# module of io.github.mr0xb.Sheetsmith.yml). Runs from the source root
# with the Go and Node SDK extensions on PATH and network access.
#
# Version info is stamped like `make build`. The source has no .git
# directory here, so CI writes the build number, commit and date to
# build/flatpak/buildinfo.env first; without it the build number is a
# UTC timestamp.
set -eu
id=io.github.mr0xb.Sheetsmith
prefix=${FLATPAK_DEST:-/app}

VERSION=$(cat VERSION)
BUILD=$(date -u +%Y%m%d.%H%M)
COMMIT=
DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ)
if [ -f build/flatpak/buildinfo.env ]; then
	. build/flatpak/buildinfo.env
fi

(cd frontend && npm ci --no-audit --no-fund && npm run build)

# The same tags and flags `wails build -tags webkit2_41` uses.
go build -tags desktop,production,webkit2_41 -trimpath -buildvcs=false \
	-ldflags "-w -s -X main.version=$VERSION -X main.buildNumber=$BUILD -X main.commit=$COMMIT -X main.buildDate=$DATE" \
	-o sheetsmith .

install -Dm755 sheetsmith "$prefix/bin/sheetsmith"
install -Dm644 build/linux/$id.desktop "$prefix/share/applications/$id.desktop"
install -Dm644 build/linux/$id.mime.xml "$prefix/share/mime/packages/$id.xml"
mkdir -p "$prefix/share/metainfo"
sh build/linux/stamp-metainfo.sh build/linux/$id.metainfo.xml "$prefix/share/metainfo/$id.metainfo.xml" "$VERSION" "${DATE%%T*}"
for f in build/linux/icons/hicolor/*/apps/$id.*; do
	install -Dm644 "$f" "$prefix/share/icons/${f#build/linux/icons/}"
done
install -Dm644 LICENSE "$prefix/share/licenses/$id/LICENSE"
