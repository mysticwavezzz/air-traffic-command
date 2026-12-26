#!/bin/sh
# Unpack the Windows package into a folder with spaces and accents and work a
# shift with it under Wine. That it runs there does not prove that it runs on
# Windows.
set -e
cd "$(dirname "$0")/.."
repo=$PWD
pkg=$PWD/dist/air-traffic-command-windows-amd64.zip
top=$(mktemp -d)
trap 'rm -rf "$top"' EXIT
dir="$top/Mes modèles et jeux"
mkdir "$dir"
python3 -I -m zipfile -e "$pkg" "$dir"
cd "$dir/air-traffic-command-windows-amd64"
ls atc-voice.exe THIRD_PARTY_NOTICES_VOICES.md onnxruntime.dll libsherpa-onnx-c-api.dll get-speech.bat > /dev/null
atc() { env -i PATH=/usr/bin:/bin LANG=C.UTF-8 HOME="$top" WINEPREFIX="$top/wine" WINEDEBUG=-all unshare -rn /usr/lib/wine/wine64 atc.exe "$@"; }
atc selftest
printf 'new demo sandbox 1\nboard 3\noffers\n' | atc -saves "Mes parties.db" play
atc -saves "Mes parties.db" check-saves

# If the models are here, both sets of voices speak and are understood. They
# have to be real files: under Wine ONNX Runtime does not follow links.
need="sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8 kokoro-multi-lang-v1_0 pocket-tts-english-2026-10"
for m in $need; do
	[ -e "$repo/resources/models/$m" ] || { echo "speech was NOT checked: $m is missing"; exit 0; }
done
mkdir -p resources/models
for m in $need; do cp -rL "$repo/resources/models/$m" resources/models/; done
gcc -shared -fPIC -o "$top/amx.so" "$repo/scripts/wine_amx.c"
for v in pocket kokoro; do
	env -i PATH=/usr/bin:/bin LANG=C.UTF-8 HOME="$top" WINEPREFIX="$top/wine" WINEDEBUG=-all LD_PRELOAD="$top/amx.so" ATC_VOICES=$v \
		unshare -rn /usr/lib/wine/wine64 atc.exe speechtest > "$top/speech" 2>&1 || { cat "$top/speech"; exit 1; }
	grep -i "heard: united 931, runway 2" "$top/speech"
done
