#!/bin/sh
# Cross-build, with MinGW-w64 on Linux, the two speech libraries that VICE
# uses, for 64-bit Windows. They are what the speaking atc.exe links against.
#
#   scripts/build_windows_voice.sh
#
# Needs: cmake, mingw-w64, the whisper.cpp and sherpa-onnx submodules, curl.
# ONNX Runtime is Microsoft's own build, as published with sherpa-onnx.
# Writes to dist/winvoice.
set -e
cd "$(dirname "$0")/.."
root=$PWD
w=$root/dist/winvoice
ort=sherpa-onnx-v1.12.25-win-x64-shared-MT-Release
mkdir -p "$w/dl" "$w/lib"
cat > "$w/toolchain.cmake" <<E
set(CMAKE_SYSTEM_NAME Windows)
set(CMAKE_SYSTEM_PROCESSOR AMD64)
set(CMAKE_C_COMPILER x86_64-w64-mingw32-gcc-posix)
set(CMAKE_CXX_COMPILER x86_64-w64-mingw32-g++-posix)
set(CMAKE_RC_COMPILER x86_64-w64-mingw32-windres)
set(CMAKE_FIND_ROOT_PATH /usr/x86_64-w64-mingw32)
set(CMAKE_FIND_ROOT_PATH_MODE_PROGRAM NEVER)
E

# ONNX Runtime: the headers come with it, under the same version.
if [ ! -f "$w/ort/lib/onnxruntime.dll" ]; then
	curl -fsSL -o "$w/dl/sherpa.tar.bz2" "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.12.25/$ort.tar.bz2"
	echo "8017959e53a9def414bb9bff80b1366f00aa9ce7707b6dd25c2979571e8fc104  $w/dl/sherpa.tar.bz2" | sha256sum -c -
	curl -fsSL -o "$w/dl/ort.tgz" https://github.com/microsoft/onnxruntime/releases/download/v1.23.2/onnxruntime-linux-x64-1.23.2.tgz
	mkdir -p "$w/ort/lib" "$w/ort/include"
	tar -xjf "$w/dl/sherpa.tar.bz2" -C "$w/dl" "$ort/lib/onnxruntime.dll"
	cp "$w/dl/$ort/lib/onnxruntime.dll" "$w/ort/lib/"
	tar -xzf "$w/dl/ort.tgz" -C "$w/dl" onnxruntime-linux-x64-1.23.2/include onnxruntime-linux-x64-1.23.2/LICENSE \
		onnxruntime-linux-x64-1.23.2/ThirdPartyNotices.txt
	cp -r "$w/dl/onnxruntime-linux-x64-1.23.2/include/." "$w/ort/include/"
	# An import library for MinGW, from the names the DLL exports.
	{ echo "LIBRARY onnxruntime.dll"; echo EXPORTS; x86_64-w64-mingw32-objdump -p "$w/ort/lib/onnxruntime.dll" |
		sed -n '/\[Ordinal\/Name Pointer\] Table/,/^$/s/^\s*\[ *[0-9]*\] *\(+base\[ *[0-9]*\] *[0-9a-f]* \)\{0,1\}\([A-Za-z_][A-Za-z0-9_]*\)$/\2/p'; } > "$w/ort/onnxruntime.def"
	x86_64-w64-mingw32-dlltool -d "$w/ort/onnxruntime.def" -l "$w/ort/lib/onnxruntime.lib"
fi

# The recognizer: whisper.cpp's Parakeet port, on the processor only.
flags="-D_WIN32_WINNT=0x0601 -DWINVER=0x0601" # as in build.bat
cmake -S whisper.cpp -B "$w/whisper" -DCMAKE_TOOLCHAIN_FILE="$w/toolchain.cmake" -DCMAKE_BUILD_TYPE=Release \
	-DBUILD_SHARED_LIBS=OFF -DGGML_CPU=ON -DGGML_OPENMP=OFF -DGGML_NATIVE=OFF -DGGML_SSE42=ON -DGGML_AVX=ON \
	-DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON -DGGML_BMI2=ON -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=OFF \
	-DWHISPER_BUILD_SERVER=OFF -DCMAKE_C_FLAGS="$flags" -DCMAKE_CXX_FLAGS="$flags"
cmake --build "$w/whisper" --parallel "$(nproc)" --target parakeet
for l in parakeet ggml ggml-base ggml-cpu; do
	f=$(find "$w/whisper" -name "lib$l.a" -o -name "$l.a" | head -1)
	cp "$f" "$w/lib/lib$l.a"
done

# The voices: VICE's fork of sherpa-onnx, as a DLL with nothing of MinGW's
# own to be installed beside it.
# What Microsoft's compiler has that MinGW lacks.
cat > "$w/mingw.h" <<'E'
#include <cstdint>
#include <cstdio>
#define setlinebuf(s) setvbuf((s), nullptr, _IONBF, 0)
E
# MinGW's headers have lower case names; Linux tells the difference.
mkdir -p "$w/inc"
echo '#include <windows.h>' > "$w/inc/Windows.h"
configure_sherpa() {
	SHERPA_ONNXRUNTIME_INCLUDE_DIR="$w/ort/include" SHERPA_ONNXRUNTIME_LIB_DIR="$w/ort/lib" \
		cmake -S sherpa-onnx -B "$w/sherpa" -DCMAKE_TOOLCHAIN_FILE="$w/toolchain.cmake" -DCMAKE_BUILD_TYPE=Release \
		-DBUILD_SHARED_LIBS=ON -DSHERPA_ONNX_USE_PRE_INSTALLED_ONNXRUNTIME_IF_AVAILABLE=ON -DSHERPA_ONNX_ENABLE_TTS=ON \
		-DSHERPA_ONNX_ENABLE_CHECK=OFF -DSHERPA_ONNX_ENABLE_BINARY=OFF -DSHERPA_ONNX_ENABLE_WEBSOCKET=OFF \
		-DSHERPA_ONNX_ENABLE_PORTAUDIO=OFF -DSHERPA_ONNX_ENABLE_TESTS=OFF -DSHERPA_ONNX_ENABLE_SPEAKER_DIARIZATION=OFF \
		-DSHERPA_ONNX_ENABLE_PYTHON=OFF -DSHERPA_ONNX_BUILD_C_API_EXAMPLES=OFF \
		-Dlocation_onnxruntime_lib2="$w/ort/lib/onnxruntime.lib" -DSBPE_COMPILER_SUPPORTS_CXX14=1 \
		-DCMAKE_SHARED_LIBRARY_PREFIX= -DCMAKE_C_FLAGS="$flags -D_stdcall=__stdcall" \
		-DCMAKE_CXX_FLAGS="$flags -D_stdcall=__stdcall -include $w/mingw.h -I$w/inc" \
		-DCMAKE_SHARED_LINKER_FLAGS="-static -static-libgcc -static-libstdc++"
}
# Some of what sherpa-onnx fetches takes Windows to mean Microsoft's compiler.
# The first pass fetches it; those conditions are then narrowed.
configure_sherpa > "$w/configure-first.log" 2>&1 || true
python3 -I - "$w/sherpa/_deps" <<'PY'
import pathlib, re, sys
for f in pathlib.Path(sys.argv[1]).glob('*-src/CMakeLists.txt'):
    s = f.read_text(errors='surrogateescape')
    t = re.sub(r'if\(WIN32\)(?=[^\n]*\n(?:(?!endif)[^\n]*\n){0,8}?\s*/wd)', 'if(MSVC)', s)
    if t != s:
        f.write_text(t, errors='surrogateescape')
        print('narrowed', f)
PY
configure_sherpa
cmake --build "$w/sherpa" --parallel "$(nproc)" --target sherpa-onnx-c-api -- -k
cp "$w/sherpa/bin/libsherpa-onnx-c-api.dll" "$w/lib/"
cp "$w/ort/lib/onnxruntime.dll" "$w/lib/"
x86_64-w64-mingw32-strip "$w/lib/libsherpa-onnx-c-api.dll"
ls -l "$w/lib"
