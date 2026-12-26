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
# Flight records are read by the program as it is shipped, not only by its tests.
cat >"$dir/bts.csv" <<'EOF'
"FlightDate","IATA_CODE_Reporting_Airline","Origin","Dest","CRSDepTime","CRSArrTime","Cancelled","Diverted","ArrDelay","TaxiOut","TaxiIn"
2026-08-01,"DL","RIC","ATL","0600","0745",0.00,0.00,-5.00,14.00,8.00
2026-08-01,"DL","ATL","RIC","0900","1030",0.00,0.00,21.00,18.00,5.00
EOF
unshare -rn "$dir/air-traffic-command-linux-amd64/atc" -saves "$dir/saves.db" import-traffic "$dir/bts.csv" | grep "follows 2 recorded flights"
# The program with the voices is there and starts.
unshare -rn "$dir/air-traffic-command-linux-amd64/atc-voice" --help > /dev/null
echo "atc-voice starts"
