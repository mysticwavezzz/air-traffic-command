#!/bin/sh
# Build the atc program that hears and speaks.
#
#   scripts/build_speech.sh linux|windows OUTPUT
#
# For Linux it uses the speech libraries build.sh leaves in whisper.cpp and
# sherpa-onnx. For Windows it uses those scripts/build_windows_voice.sh makes,
# and puts the two libraries the program loads beside it.
set -e
cd "$(dirname "$0")/.."
os=$1
case $2 in /*) out=$2 ;; *) out=$PWD/$2 ;; esac
export CGO_ENABLED=1 GOARCH=amd64 GOOS="$os"
build() {
	go build -tags speech -trimpath -buildvcs=false -ldflags="-s -w -buildid= -linkmode=external '-extldflags=$1'" -o "$out" ./cmd/atc
}
if [ "$os" = linux ]; then
	build -Wl,--build-id=none
	exit
fi
w=$PWD/dist/winvoice
[ -f "$w/lib/libsherpa-onnx-c-api.dll" ] || scripts/build_windows_voice.sh
# The Go files name the libraries where VICE's own build leaves them, so the
# Windows ones are put there in a copy of the sources.
rm -rf "$w/src"
mkdir -p "$w/src"
git ls-files -z -co --exclude-standard -- . ':!resources' ':!whisper.cpp' ':!sherpa-onnx' | tar --null -cf - -T - | tar -xf - -C "$w/src"
src=$w/src
mkdir -p "$src/resources"
cp -r resources/atc "$src/resources/"
mkdir -p "$src/whisper.cpp/ggml" "$src/whisper.cpp/build_go/src" "$src/whisper.cpp/build_go/ggml/src" \
	"$src/sherpa-onnx/sherpa-onnx" "$src/sherpa-onnx/build_go/_deps/onnxruntime-src" "$src/windows"
cp -r whisper.cpp/include "$src/whisper.cpp/"
cp -r whisper.cpp/ggml/include "$src/whisper.cpp/ggml/"
cp -r sherpa-onnx/sherpa-onnx/c-api "$src/sherpa-onnx/sherpa-onnx/"
cp -r "$w/ort/include" "$src/sherpa-onnx/build_go/_deps/onnxruntime-src/"
cp "$w/lib/libparakeet.a" "$src/whisper.cpp/build_go/src/"
cp "$w/lib/libggml.a" "$w/lib/libggml-base.a" "$w/lib/libggml-cpu.a" "$src/whisper.cpp/build_go/ggml/src/"
cp "$w/lib/libsherpa-onnx-c-api.dll" "$src/windows/sherpa-onnx-c-api.dll"
cp "$w/lib/onnxruntime.dll" "$src/windows/"
cd "$src"
CC=x86_64-w64-mingw32-gcc-posix CXX=x86_64-w64-mingw32-g++-posix build "-static -Wl,--no-insert-timestamp"
cp "$w/lib/libsherpa-onnx-c-api.dll" "$w/lib/onnxruntime.dll" "$(dirname "$out")/"
