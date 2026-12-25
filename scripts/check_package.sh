#!/bin/sh
# Unpack the Linux package somewhere else and work a shift with it, in a
# process that has no network.
set -e
cd "$(dirname "$0")/.."
pkg=$PWD/dist/air-traffic-command-linux-amd64.tar.gz
top=$(mktemp -d)
trap 'rm -rf "$top"' EXIT
dir="$top/Mes modèles et jeux"
mkdir "$dir"
tar -xzf "$pkg" -C "$dir"
cd /
unshare -rn "$dir/air-traffic-command-linux-amd64/atc" selftest
printf 'new demo sandbox 1\nboard 3\noffers\n' | unshare -rn "$dir/air-traffic-command-linux-amd64/atc" -saves "$dir/saves.db" play
unshare -rn "$dir/air-traffic-command-linux-amd64/atc" -saves "$dir/saves.db" check-saves
