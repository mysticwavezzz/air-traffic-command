#!/usr/bin/env python3
"""Write THIRD_PARTY_NOTICES.md from the modules the programs are built from.

  python3 scripts/make_notices.py
"""
import json, pathlib, re, subprocess

ROOT = pathlib.Path(__file__).resolve().parents[1]


def kind(text):
    t = " ".join(text.split())
    for name, mark in (("Apache-2.0", "Apache License"), ("MPL-2.0", "Mozilla Public License"), ("GPL-3.0", "GNU GENERAL PUBLIC LICENSE"),
                       ("BSD-3-Clause", "Neither the name"), ("BSD-2-Clause", "Redistributions in binary form"), ("ISC", "Permission to use, copy, modify, and/or"),
                       ("MIT", "Permission is hereby granted, free of charge")):
        if mark in t:
            return name
    if "names of its contributors" in t or "may not be used to endorse" in t:
        return "BSD-3-Clause"
    return "see the text"


def modules(pkg):
    out = subprocess.run(["go", "list", "-deps", "-f", "{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}", pkg], cwd=ROOT, check=True, capture_output=True, text=True).stdout
    return sorted({tuple(l.split("\t")) for l in out.splitlines() if l and not l.startswith("github.com/mmp/vice\t")})


def texts(d):
    d = pathlib.Path(d)
    found = []
    for at in (d, d.parent):
        found = sorted(p for p in at.iterdir() if p.is_file() and re.match(r"(?i)(licen[cs]e|copying|notice)", p.name) and not p.name.endswith(".go"))
        if found:
            break
    return [(p.name, p.read_text(errors="replace").strip()) for p in found]


def main():
    own = modules("./cmd/atc")
    gui = [m for m in modules("./cmd/vice") if m not in own]
    out = ["""# Third-party notices

Air Traffic Command is built on **VICE** (https://github.com/mmp/vice), Copyright (c) Matt Pharr and the vice contributors, at commit
d78d4afa62cde136267d63c13e0e3a148ce888d4. VICE is under the GNU General Public License, version 3 only, and so is this whole
work; see LICENSE.txt. VICE's own credits are kept in CREDITS.txt. Every file changed or added since is in this repository's
history after the commit "Import VICE".

This file is written by `scripts/make_notices.py` and checked by `scripts/check_notices.py`.

## Native libraries and models of the voices

The libraries are part of the `atc` program in its packages, which is how it hears and speaks. The Windows package also has
`onnxruntime.dll` and `libsherpa-onnx-c-api.dll` beside the program, and both are linked with the GCC and MinGW-w64 runtime
libraries (GCC Runtime Library Exception; MinGW-w64's permissive licenses). Their sources are the submodule `sherpa-onnx`, with
the patch in scripts/patches, and what its build downloads; `scripts/build_windows_voice.sh` builds them. The texts of their licenses are
at the end of this file. The models are **not** in the packages: `get-speech`, or *Settings* in the program, downloads them from the
releases of the sherpa-onnx project (https://github.com/k2-fsa/sherpa-onnx/releases) and checks them against the hashes in
atc/models/models.go.

| What | License | Where |
|---|---|---|
| sherpa-onnx | Apache-2.0 | submodule |
| whisper.cpp with ggml | MIT | submodule; **not** part of `atc`, only of VICE's own program |
| ONNX Runtime | MIT | published with sherpa-onnx |
| eSpeak NG | GPL-3.0-or-later, with parts under BSD-2-Clause, Apache-2.0 and the Unicode license | built by sherpa-onnx |
| piper-phonemize | MIT | built by sherpa-onnx |
| kaldi-decoder, kaldi-native-fbank, kaldifst, OpenFst, simple-sentencepiece | Apache-2.0 | built by sherpa-onnx |
| kissfft | BSD-3-Clause | built by sherpa-onnx |
| Eigen | MPL-2.0 | built by sherpa-onnx |
| JSON for Modern C++ | MIT | built by sherpa-onnx |
| Pocket TTS, English (model and voices), by Kyutai | CC-BY-4.0, voices also CC0; its program `atc-voice` is in THIRD_PARTY_NOTICES_VOICES.md | downloaded by `get-speech` |
| Kokoro 82M v1.0 (model of the voices), by hexgrad, converted to ONNX by the sherpa-onnx project | Apache-2.0 | downloaded by `get-speech` |
| Parakeet TDT 0.6B v2 (model that recognizes speech), by NVIDIA (https://huggingface.co/nvidia/parakeet-tdt-0.6b-v2), converted to ONNX and to 8 bits by the sherpa-onnx project | CC-BY-4.0 (https://creativecommons.org/licenses/by/4.0/) | downloaded by `get-speech` |
| Whisper base.en (model to fall back on), by OpenAI, converted to ONNX by the sherpa-onnx project | MIT | downloaded by `get-speech all` |
| ggml-rasr-parakeet-v1-q8_0 (VICE's own recognizer) | not stated where VICE downloads it | **not used** by `atc`, its scripts or packages; VICE's own program uses it |

## Fonts of the displays

B612 and B612 Mono, Copyright 2012 The B612 Project Authors (https://github.com/polarsys/b612), are part of the `atc` program under the SIL Open
Font License, version 1.1. Its text is in atc/ui/web/fonts/OFL.txt and at the end of this file.

## Data

See DATA_MANIFEST.json.

## Go modules in the `atc` program

| Module | Version | License |
|---|---|---|
"""]
    body = []
    for path, ver, d in own:
        ts = texts(d)
        if not ts:
            raise SystemExit(f"{path} has no license file")
        ks = [kind(t) for n, t in ts if not n.lower().startswith("notice")]
        out.append(f"| {path} | {ver} | {', '.join(dict.fromkeys(ks))} |\n")
        body.append(f"\n### {path} {ver}\n")
        for n, t in ts:
            body.append(f"\n{n}:\n\n```text\n{t}\n```\n")
    out.append("\nThe Go standard library and runtime: BSD-3-Clause, https://go.dev/LICENSE. SQLite, which modernc.org/sqlite translates: public domain.\n")
    out.append("\n## Further Go modules in VICE's graphical program\n\n| Module | Version | License |\n|---|---|---|\n")
    for path, ver, d in gui:
        ks = [kind(t) for n, t in texts(d) if not n.lower().startswith("notice")]
        out.append(f"| {path} | {ver} | {', '.join(dict.fromkeys(ks)) or 'no license file in the module'} |\n")
    out.append("\n## License texts of the modules in the `atc` program\n")
    goroot = subprocess.run(["go", "env", "GOROOT"], check=True, capture_output=True, text=True).stdout.strip()
    body.append(f"\n### The Go standard library\n\n```text\n{(pathlib.Path(goroot) / 'LICENSE').read_text().strip()}\n```\n")
    body.append(f"\n### B612 and B612 Mono\n\n```text\n{(ROOT / 'atc/ui/web/fonts/OFL.txt').read_text().strip()}\n```\n")
    body.append("\n## License texts of the native libraries\n")
    deps = "sherpa-onnx/build_go/_deps/"
    for name, files in (("sherpa-onnx", ["sherpa-onnx/LICENSE"]), ("whisper.cpp and ggml", ["whisper.cpp/LICENSE"]),
                        ("ONNX Runtime", ["scripts/licenses/onnxruntime.txt"]),
                        ("eSpeak NG", [deps + "espeak_ng-src/" + f for f in ("COPYING", "COPYING.BSD2", "COPYING.APACHE", "COPYING.UCD")]),
                        ("piper-phonemize", [deps + "piper_phonemize-src/LICENSE.md"]),
                        ("kaldi-decoder", [deps + "kaldi_decoder-src/LICENSE"]), ("kaldi-native-fbank", [deps + "kaldi_native_fbank-src/LICENSE"]),
                        ("kaldifst", [deps + "kaldifst-src/LICENSE"]), ("OpenFst", [deps + "openfst-src/COPYING"]),
                        ("simple-sentencepiece", [deps + "simple-sentencepiece-src/LICENSE"]), ("kissfft", [deps + "kissfft-src/COPYING"]),
                        ("Eigen", [deps + "eigen-src/COPYING.MPL2"]), ("JSON for Modern C++", [deps + "json-src/LICENSE.MIT"])):
        body.append(f"\n### {name}\n")
        for f in files:
            if not (ROOT / f).exists():
                raise SystemExit(f"{f} is missing; build VICE's speech libraries with build.sh first")
            body.append(f"\n```text\n{(ROOT / f).read_text(errors='replace').strip()}\n```\n")
    (ROOT / "THIRD_PARTY_NOTICES.md").write_text("".join(out + body))


main()
