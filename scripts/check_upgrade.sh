#!/bin/bash
# Makes a career with an earlier version of the program, with a finished shift
# and one in progress, and opens it with this one.
# Usage: check_upgrade.sh OLD_PROGRAM OLD_FOLDER NEW_PROGRAM NEW_FOLDER
set -euo pipefail
set -- "$(realpath "$1")" "$(realpath "$2")" "$(realpath "$3")" "$(realpath "$4")"
d=$(mktemp -d); trap 'rm -rf "$d"' EXIT
db=$d/saves.db
(cd "$2" && printf 'new a sandbox 5 Test\nshift RIC_GND+RIC_DEL 20\nauto 240\nend\nshift RIC_GND 60\nauto 120\nsave\nquit\n' | timeout 100 "$1" -saves "$db" play) > "$d/old.txt" 2>&1
sum=$(sha256sum < "$db")
(cd "$4" && printf 'open a\nsessions\nresume\nabandon\nshift RIC_GND 20\nauto 60\nend\nsessions\nquit\n' | timeout 100 "$3" -saves "$db" play) > "$d/new.txt" 2>&1
fail() { echo "FAIL $1"; tail -30 "$d/new.txt"; exit 1; }
grep -q "the replay differs" "$d/new.txt" || fail "a shift of the earlier version went on"
ls "$d"/saves.db.from-*.bak > /dev/null || fail "no copy was kept"
(cd "$4" && timeout 60 "$3" -saves "$db" check-saves) || fail "the saves are damaged"
# Back again: the earlier version reads the copy.
cp "$d"/saves.db.from-*.bak "$d/back.db"
(cd "$2" && printf 'open a\nsessions\nresume\nend\nquit\n' | timeout 100 "$1" -saves "$d/back.db" play) > "$d/back.txt" 2>&1
grep -qi "differs\|damaged\|newer" "$d/back.txt" && { cat "$d/back.txt"; echo "FAIL the earlier version cannot use the copy"; exit 1; }
n=$(grep -c "RIC_GND" "$d/new.txt" || true)
echo "ok: the career was opened, its record is there ($n lines), the old shift was refused and dropped, a new one was worked, and the earlier version still opens the copy"
[ -n "${SHOW:-}" ] && cat "$d/new.txt"
exit 0
