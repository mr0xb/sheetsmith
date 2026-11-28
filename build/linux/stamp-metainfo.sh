#!/bin/sh
# Writes the AppStream metainfo with a <release> entry for the version being
# packaged, unless the file already lists it. Used by the .rpm/.deb and
# Flatpak builds so every release shows up in software centers without
# hand-editing the XML.
#
#	sh build/linux/stamp-metainfo.sh IN OUT VERSION [YYYY-MM-DD]
set -eu
in=$1 out=$2 version=$3
date=${4:-$(date -u +%Y-%m-%d)}
if grep -q "<release version=\"$version\"" "$in"; then
	cp "$in" "$out"
	exit 0
fi
url="https://github.com/mr0xb/sheetsmith/releases/tag/v$version"
awk -v v="$version" -v d="$date" -v u="$url" '
	{ print }
	/<releases>/ && !done {
		printf "    <release version=\"%s\" date=\"%s\">\n", v, d
		printf "      <url type=\"details\">%s</url>\n", u
		print "    </release>"
		done = 1
	}
' "$in" > "$out"
