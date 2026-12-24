#!/bin/sh
# Build the atc program and pack it with the data it needs, for Linux and
# Windows. The same sources give the same archives.
#
#   scripts/package.sh [linux] [windows]     both if nothing is named
#
# Only the data of the area that can be played is included: Potomac approach,
# to which Richmond belongs. The speech models and VICE's recorded traffic
# are left out; atc does not use them.
set -e
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOARCH=amd64 TZ=UTC
stamp=$(git log -1 --format=%ct)
rm -rf dist/stage
mkdir -p dist/stage/resources/briefs
stage=$PWD/dist/stage
for f in LICENSE.txt CREDITS.txt THIRD_PARTY_NOTICES.md DATA_MANIFEST.json README.md; do cp "$f" "$stage/"; done
{
	find resources -maxdepth 1 -type f
	find resources/audio resources/configurations resources/openscope* resources/traffic/timetables resources/wx/metar resources/wx/precip -type f
	find resources/wx -maxdepth 1 -type f
	echo resources/wx/atmos/PCT.msgpack.zst
	echo resources/traffic/flights/metadata.json
	ls resources/videomaps/ZDC*
	grep -l '"tracon": *"PCT"' resources/scenarios/*.json
} | sort -u | tar -cf - -T - | tar -xf - -C "$stage"
mkdir -p "$stage/docs"
cp -r docs/pictures docs/ARCHITECTURE.md "$stage/docs/"
cp IMPLEMENTATION_STATUS.md TEST_RESULTS.md "$stage/"
find "$stage" -exec touch -h -d "@$stamp" {} +
pack() {
	os=$1 exe=atc
	[ "$os" = windows ] && exe=atc.exe
	name=air-traffic-command-$os-amd64
	rm -rf "dist/$os"
	mkdir -p "dist/$os"
	cp -a "$stage" "dist/$os/$name"
	GOOS=$os go build -trimpath -ldflags="-s -w -buildid=" -buildvcs=false -o "dist/$os/$name/$exe" ./cmd/atc
	find "dist/$os/$name" -type d -exec chmod 755 {} +
	find "dist/$os/$name" -type f ! -name "$exe" -exec chmod 644 {} +
	find "dist/$os/$name" -exec touch -h -d "@$stamp" {} +
	if [ "$os" = windows ]; then
		out=$name.zip
		rm -f "dist/$out"
		(cd "dist/$os" && find "$name" | LC_ALL=C sort | zip -qX9 "../$out" -@)
	else
		out=$name.tar.gz
		tar --sort=name --owner=0 --group=0 --numeric-owner -C "dist/$os" -cf - "$name" | gzip -n -9 > "dist/$out"
	fi
	(cd dist && sha256sum "$out" | tee "$out.sha256")
}
for os in ${*:-linux windows}; do pack "$os" & pids="$pids $!"; done
for p in $pids; do wait "$p"; done
rm -rf "$stage"
