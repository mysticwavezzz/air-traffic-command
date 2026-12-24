#!/bin/sh
# Linux only. The onnxruntime library that sherpa-onnx downloads was built
# with the old C++ string layout, everything else here with the new one. Both
# contain std::regex code under the same names, and the linker keeps only one
# copy, so that loading the voices crashes in onnxruntime::ParseSemVerVersion.
# This gives onnxruntime's copy names of its own. It can be run repeatedly.
set -e
cd "$(dirname "$0")/.."
lib=sherpa-onnx/build_go/_deps/onnxruntime-src/lib/libonnxruntime.a
[ "$(uname)" = Linux ] || exit 0
[ -f "$lib" ] || { echo "$lib is missing; run ./build.sh first" >&2; exit 1; }
map=$(mktemp)
trap 'rm -f "$map"' EXIT
# Only code that the library brings along itself: weak symbols, and the names
# of the groups they are in.
nm "$lib" 2>/dev/null | awk '$2 ~ /^[WVnu]$/ && $3 ~ /^_Z.*(regex|_Compiler|_Executor|_Scanner|_NFA)/ {print $3, "ort_" $3}' | sort -u > "$map"
if [ ! -s "$map" ]; then
	echo "nothing to do"
	exit 0
fi
objcopy --redefine-syms="$map" "$lib" "$lib.new"
mv "$lib.new" "$lib"
echo "renamed $(wc -l < "$map") symbols"
