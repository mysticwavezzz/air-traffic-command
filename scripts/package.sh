#!/bin/sh
# Build the atc program and pack it with the data it needs, for Linux and
# Windows. The same sources give the same archives.
#
#   scripts/package.sh [linux] [windows]     both if nothing is named
#
# Only the data of the area that can be played is included: Potomac approach,
# to which Richmond belongs, Norfolk, Raleigh-Durham and Washington Center. VICE's recorded traffic is left out, and so are
# the speech models: get-speech in the package downloads them.
#
# The program that hears and speaks is built by scripts/build_speech.sh: for
# Linux, VICE's speech libraries must have been built with build.sh. The voices of
# Pocket TTS are a program beside it, from scripts/build_pocket.sh.
set -e
cd "$(dirname "$0")/.."
export TZ=UTC
stamp=$(git log -1 --format=%ct)
rm -rf dist/stage
mkdir -p dist/stage/resources/briefs
stage=$PWD/dist/stage
for f in LICENSE.txt CREDITS.txt THIRD_PARTY_NOTICES.md THIRD_PARTY_NOTICES_VOICES.md DATA_MANIFEST.json README.md; do cp "$f" "$stage/"; done
{
	find resources -maxdepth 1 -type f
	find resources/audio resources/configurations resources/openscope* resources/traffic/timetables resources/wx/metar resources/wx/precip -type f
	find resources/wx -maxdepth 1 -type f
	for a in PCT ORF ZDC RDU; do ls resources/wx/atmos/$a.msgpack.zst 2>/dev/null || true; done
	echo resources/traffic/flights/metadata.json
	ls resources/videomaps/ZDC*
	# every scenario file of the VICE facilities that ours are in
	grep -lE '"(tracon|artcc)": *"(PCT|ORF|ZDC|RDU)"' resources/scenarios/*.json
} | sort -u | tar -cf - -T - | tar -xf - -C "$stage"
mkdir -p "$stage/docs"
cp -r docs/pictures docs/ARCHITECTURE.md docs/API.md docs/api docs/VOICES.md docs/VALIDATION.md docs/SOURCES_AND_ASSUMPTIONS.md docs/ACADEMY_COVERAGE.md docs/LANGUAGE_MODEL.md "$stage/docs/"
cp ALPHA3_REPORT.md ALPHA2C_REPORT.md ALPHA2B_REPORT.md ALPHA2A_UI_REPORT.md TOWER_CAB_REPORT.md IMPLEMENTATION_STATUS.md TEST_RESULTS.md ATC_ALPHA_RELEASE_REPORT.md RELEASE_NOTES.md "$stage/"
find "$stage" -exec touch -h -d "@$stamp" {} +
pack() {
	os=$1 exe=atc
	[ "$os" = windows ] && exe=atc.exe
	name=air-traffic-command-$os-amd64
	rm -rf "dist/$os"
	mkdir -p "dist/$os"
	cp -a "$stage" "dist/$os/$name"
	if [ "$os" = windows ]; then
		cp scripts/package/get-speech.bat "dist/$os/$name/"
	else
		cp scripts/package/get-speech.sh "dist/$os/$name/"
	fi
	scripts/build_speech.sh "$os" "dist/$os/$name/$exe"
	voices=atc-voice
	[ "$os" = windows ] && voices=atc-voice.exe
	cp "dist/$voices" "dist/$os/$name/$voices"
	find "dist/$os/$name" -type d -exec chmod 755 {} +
	find "dist/$os/$name" -type f ! -name "$exe" ! -name "$voices" ! -name get-speech.sh -exec chmod 644 {} +
	[ "$os" = windows ] || chmod 755 "dist/$os/$name/get-speech.sh"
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
# One after the other: both are built from the same sources.
for os in ${*:-linux windows}; do
	x=atc-voice
	[ "$os" = windows ] && x=atc-voice.exe
	scripts/build_pocket.sh "$os" "dist/$x"
done
for os in ${*:-linux windows}; do pack "$os" & pids="$pids $!"; done
for p in $pids; do wait "$p"; done
rm -rf "$stage"
(cd dist && cat air-traffic-command-*.sha256 > SHA256SUMS)
