#!/bin/sh
# Restore this version from a bundle, as somebody would who has nothing else,
# and see that it is the same: the same submodules, and the same program.
set -e
cd "$(dirname "$0")/.."
root=$PWD
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
git bundle create -q "$dir/atc.bundle" HEAD
git clone -q "$dir/atc.bundle" "$dir/atc"
cd "$dir/atc"
for m in sherpa-onnx whisper.cpp; do
	want=$(git ls-tree HEAD "$m" | cut -d' ' -f3 | cut -f1)
	git clone -q --no-checkout "$root/$m" "$m.tmp"
	git -C "$m.tmp" checkout -q "$want"
	rmdir "$m" 2> /dev/null || true
	mv "$m.tmp" "$m"
	echo "$m $want"
done
for p in scripts/patches/sherpa-onnx-*.patch; do git -C sherpa-onnx apply --check "$PWD/$p" && echo "$p fits"; done
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$dir/there" ./cmd/atc
(cd "$root" && git diff --quiet HEAD -- atc cmd go.mod go.sum && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$dir/here" ./cmd/atc)
cmp "$dir/there" "$dir/here"
CGO_ENABLED=0 go test ./atc/radio ./atc/policy ./atc/coord ./atc/order
echo "restored $(git rev-parse HEAD): the same program, sha256 $(sha256sum < "$dir/there" | cut -c1-64)"
