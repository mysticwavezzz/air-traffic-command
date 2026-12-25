#!/bin/sh
# Apply this project's changes to the sherpa-onnx submodule, once. They are in
# scripts/patches, so the submodule itself stays at the version it is pinned to.
set -e
cd "$(dirname "$0")/.."
for p in scripts/patches/sherpa-onnx-*.patch; do
	if git -C sherpa-onnx apply --reverse --check "$PWD/$p" 2>/dev/null; then
		continue # it is there already
	fi
	git -C sherpa-onnx apply "$PWD/$p"
	echo "applied $p"
done
