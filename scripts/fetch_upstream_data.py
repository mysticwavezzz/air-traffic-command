#!/usr/bin/env python3
"""Fetch the large VICE resource files pinned in upstream-data.json.

Upstream keeps these in Git LFS. This repository lists them by SHA-256
instead of storing them. Files that already match are left alone; nothing is
installed unless its size and hash match the manifest.

  python3 scripts/fetch_upstream_data.py            fetch what is missing
  python3 scripts/fetch_upstream_data.py --check    verify only, no network
  python3 scripts/fetch_upstream_data.py --only resources/videomaps/ZDC
"""
import argparse, concurrent.futures as cf, hashlib, json, pathlib, sys, time
import urllib.parse, urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[1]


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as fh:
        while buf := fh.read(1 << 20):
            h.update(buf)
    return h.hexdigest()


def current(entry):
    p = ROOT / entry["path"]
    return p.is_file() and p.stat().st_size == entry["size"] and digest(p) == entry["sha256"]


def fetch(base, entry):
    if current(entry):
        return "ok"
    dest = ROOT / entry["path"]
    dest.parent.mkdir(parents=True, exist_ok=True)
    tmp = dest.with_name(dest.name + ".partial")
    err = None
    for attempt in range(4):
        try:
            url = base + urllib.parse.quote(entry["path"])
            with urllib.request.urlopen(url, timeout=120) as r, tmp.open("wb") as fh:
                while buf := r.read(1 << 20):
                    fh.write(buf)
            if tmp.stat().st_size != entry["size"] or digest(tmp) != entry["sha256"]:
                raise ValueError("size or hash mismatch")
            tmp.replace(dest)
            return "fetched"
        except Exception as e:
            err = e
            tmp.unlink(missing_ok=True)
            time.sleep(2 ** attempt)
    raise RuntimeError(f"{entry['path']}: {err}")


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--only", action="append", default=[], help="path prefix; may be repeated")
    args = ap.parse_args()
    man = json.loads((ROOT / "scripts/upstream-data.json").read_text())
    files = [f for f in man["files"] if not args.only or any(f["path"].startswith(p) for p in args.only)]
    if args.check:
        bad = [f["path"] for f in files if not current(f)]
        print(f"{len(files) - len(bad)}/{len(files)} files match")
        for p in bad[:20]:
            print("missing or different:", p)
        sys.exit(bool(bad))
    failed = 0
    with cf.ThreadPoolExecutor(8) as ex:
        futs = [ex.submit(fetch, man["base_url"], f) for f in files]
        for fut in cf.as_completed(futs):
            try:
                fut.result()
            except Exception as e:
                failed += 1
                print("FAILED", e, file=sys.stderr)
    print(f"{len(files) - failed}/{len(files)} files ready")
    sys.exit(bool(failed))


if __name__ == "__main__":
    main()
