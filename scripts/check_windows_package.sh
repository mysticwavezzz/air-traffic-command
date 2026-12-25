#!/bin/sh
# Unpack the Windows package into a folder with spaces and accents and work a
# shift with it under Wine. That it runs there does not prove that it runs on
# Windows.
set -e
cd "$(dirname "$0")/.."
pkg=$PWD/dist/air-traffic-command-windows-amd64.zip
top=$(mktemp -d)
trap 'rm -rf "$top"' EXIT
dir="$top/Mes modèles et jeux"
mkdir "$dir"
python3 -I -m zipfile -e "$pkg" "$dir"
cd "$dir/air-traffic-command-windows-amd64"
ls onnxruntime.dll libsherpa-onnx-c-api.dll get-speech.bat > /dev/null
atc() { env -i PATH=/usr/bin:/bin LANG=C.UTF-8 HOME="$top" WINEPREFIX="$top/wine" WINEDEBUG=-all unshare -rn /usr/lib/wine/wine64 atc.exe "$@"; }
atc selftest
printf 'new demo sandbox 1\nboard 3\noffers\n' | atc -saves "Mes parties.db" play
atc -saves "Mes parties.db" check-saves
