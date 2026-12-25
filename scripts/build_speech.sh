#!/bin/sh
# Build the atc program that hears and speaks.
#
#   scripts/build_speech.sh linux|windows OUTPUT
#
# Both the recognizer and the voices are in sherpa-onnx, which is built here if
# it has not been. For Windows scripts/build_windows_voice.sh builds it, and the
# two libraries that the program loads are put beside it.
set -e
cd "$(dirname "$0")/.."
os=$1
case $2 in /*) out=$2 ;; *) out=$PWD/$2 ;; esac
export CGO_ENABLED=1 GOARCH=amd64 GOOS="$os"
build() {
	go build -tags speech -trimpath -buildvcs=false -ldflags="-s -w -buildid= -linkmode=external '-extldflags=$1'" -o "$out" ./cmd/atc
}
scripts/patch_sherpa.sh
if [ "$os" = linux ]; then
	b=sherpa-onnx/build_go
	# The same options as in build.sh.
	[ -f $b/CMakeCache.txt ] || cmake -S sherpa-onnx -B $b -DBUILD_SHARED_LIBS=OFF -DCMAKE_BUILD_TYPE=Release \
		-DSHERPA_ONNX_USE_PRE_INSTALLED_ONNXRUNTIME_IF_AVAILABLE=OFF -DSHERPA_ONNX_ENABLE_TTS=ON \
		-DSHERPA_ONNX_ENABLE_CHECK=OFF -DSHERPA_ONNX_ENABLE_BINARY=OFF -DSHERPA_ONNX_ENABLE_WEBSOCKET=OFF \
		-DSHERPA_ONNX_ENABLE_PORTAUDIO=OFF -DSHERPA_ONNX_ENABLE_TESTS=OFF \
		-DSHERPA_ONNX_ENABLE_SPEAKER_DIARIZATION=OFF -DSHERPA_ONNX_BUILD_C_API_EXAMPLES=OFF
	cmake --build $b --parallel "$(nproc)" --target sherpa-onnx-c-api >/dev/null
	build -Wl,--build-id=none
	exit
fi
w=$PWD/dist/winvoice
# It is built again when a patch is newer than it.
if [ ! -f "$w/lib/libsherpa-onnx-c-api.dll" ] || [ -n "$(find scripts/patches -newer "$w/lib/libsherpa-onnx-c-api.dll" -name '*.patch')" ]; then
	scripts/build_windows_voice.sh
fi
# The Go files name the libraries where VICE's own build leaves them, so the
# Windows ones are put there in a copy of the sources.
rm -rf "$w/src"
mkdir -p "$w/src"
git ls-files -z -co --exclude-standard -- . ':!resources' ':!whisper.cpp' ':!sherpa-onnx' | tar --null -cf - -T - | tar -xf - -C "$w/src"
src=$w/src
mkdir -p "$src/resources"
cp -r resources/atc "$src/resources/"
mkdir -p "$src/sherpa-onnx/sherpa-onnx" "$src/sherpa-onnx/build_go/_deps/onnxruntime-src" "$src/windows"
cp -r sherpa-onnx/sherpa-onnx/c-api "$src/sherpa-onnx/sherpa-onnx/"
cp -r "$w/ort/include" "$src/sherpa-onnx/build_go/_deps/onnxruntime-src/"
cp "$w/lib/libsherpa-onnx-c-api.dll" "$src/windows/sherpa-onnx-c-api.dll"
cp "$w/lib/onnxruntime.dll" "$src/windows/"
cd "$src"
CC=x86_64-w64-mingw32-gcc-posix CXX=x86_64-w64-mingw32-g++-posix build "-static -Wl,--no-insert-timestamp"
cp "$w/lib/libsherpa-onnx-c-api.dll" "$w/lib/onnxruntime.dll" "$(dirname "$out")/"
