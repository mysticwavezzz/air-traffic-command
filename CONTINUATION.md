# What comes next

The systems are done as far as [IMPLEMENTATION_STATUS.md](IMPLEMENTATION_STATUS.md) says. The last commit was checked with

    python3 scripts/fetch_upstream_data.py --check
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc ./cmd/viceserver ./cmd/atcaccept
    scripts/package.sh && dist/atcaccept

In this order:

1. **The user interface.** It waits for the owner's design. `atc/game` and `atc/console` show all that it needs; VICE's `platform`, `renderer`, `gui` and `stars`
   have the window, drawing and the radar scope. First: the surface map from `env.Facility`, strips from `s.Flights()`, radio log, push-to-talk with
   `atc/voice/native`. Then the acceptance rows for the interface, frame times, and a person's voice can be tested.
2. **Windows.** Push the repository and see the workflow `atc.yml` pass on real Windows.
3. **Recognizer's license.** `ggml-rasr-parakeet-v1-q8_0.bin` is downloaded by VICE without a stated license. Ask its author before it goes into a package.
4. **Local procedures.** The vZDC documents sit on a host that could not be reached. Read them, then replace the two unverified entries in `atc/policy/rules.go` with
   paraphrases and links. The documents themselves may not be included.
5. **Approach.** Holding stacks and earlier speed control for the AI, to reduce its separation errors; suggestions for vectors; a playable centre.
6. **Ramp.** Keep aircraft apart between stands and taxiways; pushback onto a named taxiway.
7. **More traffic.** VFR in the pattern, overflights, and Charlottesville.

Known small things: a transmission that was cut off by another is repeated only by the crew, not by an AI controller; the airline name on the radio is written "Ups" for UPS.
