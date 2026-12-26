# What comes next

[ALPHA3_REPORT.md](ALPHA3_REPORT.md) has the state and the measurements. To check a copy of this project:

    python3 scripts/fetch_upstream_data.py          # VICE's data, once
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc ./cmd/viceserver ./cmd/atcaccept
    CGO_ENABLED=0 go test ./atc/...
    scripts/build_speech.sh linux dist/atc-speech
    scripts/package.sh && dist/atcaccept

In this order:

1. **A person at a real Windows computer** (D02), with [docs/VALIDATION.md](docs/VALIDATION.md). Unpack the package, run `atc.exe selftest`, `atc.exe bench` and `get-speech.bat`, then speak to it. Everything about voice so far was tried with synthetic speech.
2. **Letters of agreement.** The virtual network's between Richmond, Potomac and Washington Center were not read. They would settle which sector comes next and at what altitude.
3. **Center.** A split into three sectors, metering, sector altitudes from a source instead of practice values.
4. **Ground.** ILS hold lines, at Norfolk and Richmond.
5. **The world.** Cancellations are rarer than in the records.
6. **Voices.** Pocket TTS speaks since alpha 2B.1. More voices with a clear license could be made from the recordings that Kyutai collected (CC0).
7. **Left from alpha 2C.** Pilots who talk to each other, crews that refuse a speed, colleagues who remember you, vehicles that cross runways, a full stop from the pattern. None is begun.
8. **Left from alpha 3.** A language model on a graphics card, with the ten questions of [docs/VALIDATION.md](docs/VALIDATION.md). Someone who trains controllers has to read the lessons. Then the second seat at the center, exercises for controller-in-charge, charts of other airports, an aircraft that flies the procedure it was amended to, and low visibility at Raleigh.
