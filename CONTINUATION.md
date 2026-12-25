# What comes next

[ATC_BACKEND_COMPLETION_REPORT.md](ATC_BACKEND_COMPLETION_REPORT.md) has the state, the measurements and the full list. To check a copy of this project:

    python3 scripts/fetch_upstream_data.py          # VICE's data, once
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc ./cmd/viceserver ./cmd/atcaccept
    CGO_ENABLED=0 go test ./atc/...
    scripts/package.sh && dist/atcaccept

In this order:

1. **Windows.** Unpack the package on the computer it is meant for, run `atc.exe selftest`, `atc.exe bench` and `get-speech.bat`, then speak to it.
2. **The owner's design.** [docs/API.md](docs/API.md) is what a frontend talks to.
3. **Recognizer's license.** VICE downloads `ggml-rasr-parakeet-v1-q8_0.bin` without a stated license. Ask its author before it goes into a package.
4. **Local procedures.** Read the vZDC documents and VATSIM's policy, then replace the unverified entries in `atc/policy`.
5. **Center.** Sectors that can be split and combined during a shift, boundaries that count, point-outs between them.
6. **Ground.** Norfolk's real taxiways, from its diagram; aircraft kept apart on the ramp.
