#!/usr/bin/env python3
"""Write THIRD_PARTY_NOTICES_VOICES.md: what atc-voice, the program with the
voices of Pocket TTS, is built from. scripts/build_pocket.sh has to have run."""
import hashlib, json, pathlib, re, subprocess

ROOT = pathlib.Path(__file__).resolve().parents[1]
SRC = ROOT / "dist/pocket/src"


def packages(target):
    m = json.loads(subprocess.run(["cargo", "metadata", "--locked", "--format-version", "1", "--filter-platform", target], cwd=SRC / "rust", check=True, capture_output=True, text=True).stdout)
    by, nodes = {p["id"]: p for p in m["packages"]}, {n["id"]: n for n in m["resolve"]["nodes"]}
    seen, todo = set(), [m["resolve"]["root"]]
    while todo:
        i = todo.pop()
        if i in seen:
            continue
        seen.add(i)
        todo += [d["pkg"] for d in nodes[i]["deps"] if any(k["kind"] is None for k in d["dep_kinds"])]
    return {(by[i]["name"], by[i]["version"]): by[i] for i in seen if i != m["resolve"]["root"]}


ps = packages("x86_64-unknown-linux-gnu") | packages("x86_64-pc-windows-gnu")
texts, rows, bare = {}, [], []
for (name, version), p in sorted(ps.items()):
    d = pathlib.Path(p["manifest_path"]).parent
    refs = []
    for f in sorted(d.iterdir()):
        if f.is_file() and re.match(r"(?i)(licen[cs]e|copying|notice|unlicense)", f.name):
            t = f.read_text(errors="replace").strip()
            k = hashlib.sha256(" ".join(t.split()).encode()).hexdigest()
            texts.setdefault(k, (len(texts) + 1, t))
            refs.append(str(texts[k][0]))
    if not refs:
        bare.append(name)
    rows.append(f"| {name} | {version} | {p['license'] or 'see its files'} | {p['repository'] or ''} | {', '.join(refs) or '-'} |")
own = (SRC / "LICENSE").read_text().strip()
out = f"""# Third-party notices of the voices

`atc-voice` is the command line program of **Pocket TTS** (https://github.com/kyutai-labs/pocket-tts, commit in
`scripts/build_pocket.sh`), Copyright (c) Kyutai, under the MIT license, with one command added (`scripts/pocket`). It is a program of
its own that Air Traffic Command starts and talks to through pipes. What follows is what it is built from. This file is written by
`scripts/make_pocket_notices.py`.

The model and the voices are not in the packages. They are downloaded on request from
https://huggingface.co/kyutai/pocket-tts-without-voice-cloning and are under CC BY 4.0 (Kyutai). The voices were made by Kyutai from:

| Voices | Recordings | License |
|---|---|---|
| anna, azelma, charles, eponine, eve, fantine, george, jane, mary, michael, paul, vera | VCTK corpus, speakers p228, p303, p254, p262, p361, p244, p315, p339, p333, p360, p259, p229 (University of Edinburgh) | CC BY 4.0 |
| alba | Alba MacKenna | CC BY 4.0 |
| javert, marius | volunteers of Kyutai's Unmute Voice Donation Project | CC0 |
| bill_boerst, caro_davy, peter_yearsley, stuart_bell | LibriVox readers, chosen by Voice-Zero | CC0 |

"cosette" and "jean", which Kyutai offers too, are from recordings that are not for commercial use. They are not used.

## Pocket TTS

```
{own}
```

## Rust packages

The numbers are those of the texts below. {len(bare)} packages come without a text of their own; the license that they name applies: {', '.join(bare)}.

| Package | Version | License | Source | Texts |
|---|---|---|---|---|
""" + "\n".join(rows) + "\n\nThe programs are linked with the GCC and MinGW-w64 runtime libraries (GCC Runtime Library Exception; MinGW-w64's permissive licenses).\n\n## Texts\n"
for n, t in sorted(texts.values()):
    out += f"\n### {n}\n\n```\n{t}\n```\n"
(ROOT / "THIRD_PARTY_NOTICES_VOICES.md").write_text(out)
ls = sorted({p["license"] or "none" for p in ps.values()})
print(len(ps), "packages,", len(texts), "texts;", ls)
