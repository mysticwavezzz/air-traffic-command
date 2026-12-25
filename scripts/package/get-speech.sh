#!/bin/sh
# Downloads the speech models, once: about 1 GB from VICE's server. Without
# them the program runs, but you cannot talk to the pilots. It needs curl,
# unzip and sha256sum.
set -e
cd "$(dirname "$0")/resources/models"
# hash NAME: what manifest.json says the file should be.
hash() {
	tr -d ' \n' < manifest.json | sed -n "s|.*\"$1\":{\"hash\":\"\([0-9a-f]*\)\".*|\1|p"
}
get() {
	want=$(hash "$1")
	[ -n "$want" ] || { echo "manifest.json does not name $1" >&2; exit 1; }
	if [ ! -f "$1" ] || ! echo "$want  $1" | sha256sum -c --status; then
		echo "Downloading $1"
		curl -fL --progress-bar -o "$1.part" "https://vice-resources.pharr.org/$want"
		echo "$want  $1.part" | sha256sum -c --status || { echo "$1 arrived damaged; run this again" >&2; rm "$1.part"; exit 1; }
		mv "$1.part" "$1"
	fi
}
get ggml-rasr-parakeet-v1-q8_0.bin
if [ ! -f kokoro-multi-lang-v1_0/.complete ]; then
	get kokoro-multi-lang-v1_0.zip
	unzip -o -q kokoro-multi-lang-v1_0.zip
	touch kokoro-multi-lang-v1_0/.complete
	rm kokoro-multi-lang-v1_0.zip
fi
echo "Done. Start the program with: ./atc"
