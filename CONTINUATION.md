# What comes next

[ALPHA2B_REPORT.md](ALPHA2B_REPORT.md) has the state and the measurements. To check a copy of this project:

    python3 scripts/fetch_upstream_data.py          # VICE's data, once
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc ./cmd/viceserver ./cmd/atcaccept
    CGO_ENABLED=0 go test ./atc/...
    scripts/build_speech.sh linux dist/atc-speech
    scripts/package.sh && dist/atcaccept

In this order:

1. **A person at a real Windows computer** (D02), with [docs/VALIDATION.md](docs/VALIDATION.md). Unpack the package, run `atc.exe selftest`, `atc.exe bench` and `get-speech.bat`, then speak to it. Everything about voice so far was tried with synthetic speech.
2. **Letters of agreement.** The virtual network's between Richmond, Potomac and Washington Center were not read. They would settle which sector comes next and at what altitude.
3. **Center.** A split into three sectors, metering, sector altitudes from a source instead of practice values.
4. **Ground.** ILS hold lines, at Norfolk and Richmond. Three in a thousand made-up busy ramps still bring two aircraft within about 30 feet.
5. **The world.** Cancellations are rarer than in the records.
6. **Voices, next.** The owner prefers the sound of Pocket TTS. Make it the first engine and Kokoro the one behind it ([docs/VOICES.md](docs/VOICES.md)): Windows build, voices with a clear license, a quicker pace, and the tests for names and numbers again.
