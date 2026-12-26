#!/bin/sh
# Build atc-voice, the program that speaks with the voices of Pocket TTS.
#
#   scripts/build_pocket.sh linux|windows OUTPUT
#
# It is Kyutai's own program (MIT) at a fixed commit, with one more command
# that talks through pipes: scripts/pocket. Needs: curl, a Rust compiler with
# the target x86_64-pc-windows-gnu, cmake, and mingw-w64 for Windows. It is
# built once and kept in dist/pocket until something in scripts/pocket changes or it is deleted.
set -e
cd "$(dirname "$0")/.."
os=$1
case $2 in /*) out=$2 ;; *) out=$PWD/$2 ;; esac
commit=796abfa0037a4172e9334566b3cfbf6df8eec240
hash=dd59d318ac5c42bf40450738cffa202a62006de8b772b381fb923570b3ba1e48
w=$PWD/dist/pocket last=
want=$(cat scripts/pocket/* | sha256sum | cut -c1-16)
mkdir -p "$w"
if [ "$(cat "$w/src/.made" 2>/dev/null)" != "$want" ]; then
	[ -f "$w/$commit.tgz" ] || curl -fsSL -o "$w/$commit.tgz" "https://codeload.github.com/kyutai-labs/pocket-tts/tar.gz/$commit"
	echo "$hash  $w/$commit.tgz" | sha256sum -c - >/dev/null
	rm -rf "$w/src" "$w"/atc-voice*
	mkdir "$w/src"
	tar -xzf "$w/$commit.tgz" -C "$w/src" --strip-components=1
	cp scripts/pocket/pipe.rs "$w/src/rust/src/"
	patch -s -d "$w/src" -p1 < scripts/pocket/pipe.patch
	echo "$want" > "$w/src/.made"
fi
if [ "$os" = windows ]; then
	target=x86_64-pc-windows-gnu made=$w/atc-voice.exe name=pocket-tts.exe
	export CC_x86_64_pc_windows_gnu=x86_64-w64-mingw32-gcc-posix CXX_x86_64_pc_windows_gnu=x86_64-w64-mingw32-g++-posix
	export CARGO_TARGET_X86_64_PC_WINDOWS_GNU_LINKER=x86_64-w64-mingw32-gcc-posix
	# A package of the program asks for the shared C++ library, which Windows does
	# not have; what it finds under that name here is the static one.
	mkdir -p "$w/lib"
	cp "$(x86_64-w64-mingw32-g++-posix -print-file-name=libstdc++.a)" "$w/lib/libstdc++.dll.a"
	last="-C link-arg=-L$w/lib"
	flags="-C target-feature=+crt-static -C link-arg=-static -C link-arg=-Wl,--no-insert-timestamp"
else
	target=x86_64-unknown-linux-gnu made=$w/atc-voice name=pocket-tts flags="-C link-arg=-Wl,--build-id=none"
fi
if [ ! -f "$made" ]; then
	# The paths of this computer stay out of the program.
	# As in Kyutai's own releases the program needs AVX2, which
	# processors have since 2013 (Intel) and 2015 (AMD): it is twice as fast with
	# it. On an older one it does not start, and Kokoro speaks.
	export RUSTFLAGS="$flags -C target-cpu=x86-64-v3 --remap-path-prefix=$w=. --remap-path-prefix=${CARGO_HOME:-$HOME/.cargo}=cargo -C strip=symbols" CARGO_TARGET_DIR="$w/target"
	(cd "$w/src/rust" && cargo rustc --locked --release --target $target -- $last)
	cp "$w/target/$target/release/$name" "$made"
fi
cp "$made" "$out"
