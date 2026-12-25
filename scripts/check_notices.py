#!/usr/bin/env python3
"""Check that THIRD_PARTY_NOTICES.md names every module in the program and
that the files in DATA_MANIFEST.json are there and unchanged."""
import hashlib, json, pathlib, subprocess, sys

ROOT = pathlib.Path(__file__).resolve().parents[1]
bad = []
notices = (ROOT / "THIRD_PARTY_NOTICES.md").read_text()
out = subprocess.run(["go", "list", "-deps", "-f", "{{with .Module}}{{.Path}} | {{.Version}}{{end}}", "./cmd/atc"], cwd=ROOT, check=True, capture_output=True, text=True).stdout
mods = {l for l in out.splitlines() if l and not l.startswith("github.com/mmp/vice ")}
for m in sorted(mods):
    if f"| {m} |" not in notices:
        bad.append(f"THIRD_PARTY_NOTICES.md lacks {m}")
if any((ROOT / "atc/ui/web/fonts").glob("*.woff2")) and "SIL OPEN FONT LICENSE" not in notices.upper():
    bad.append("THIRD_PARTY_NOTICES.md lacks the license of the fonts")
files, listed = 0, set()
for s in json.loads((ROOT / "DATA_MANIFEST.json").read_text())["sets"]:
    for need in ("source", "license", "status"):
        if not s.get(need):
            bad.append(f"{s['id']}: no {need}")
    for f in s.get("files", []):
        files += 1
        listed.add(f["path"])
        p = ROOT / f["path"]
        if not p.is_file():
            bad.append(f"{f['path']} is missing")
        elif hashlib.sha256(p.read_bytes()).hexdigest() != f["sha256"]:
            bad.append(f"{f['path']} has changed")
for p in (ROOT / "resources/atc").rglob("*"):
    if p.is_file() and p.suffix != ".go" and str(p.relative_to(ROOT)) not in listed:
        bad.append(f"{p.relative_to(ROOT)} is not in DATA_MANIFEST.json")
print("\n".join(bad[:40]) or f"{len(mods)} modules named, {files} data files as listed")
sys.exit(bool(bad))
