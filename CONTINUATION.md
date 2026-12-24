# What comes next

The systems are done as far as [IMPLEMENTATION_STATUS.md](IMPLEMENTATION_STATUS.md) says. The last commit was checked with

    python3 scripts/fetch_upstream_data.py --check
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc ./cmd/viceserver ./cmd/atcaccept
    scripts/package.sh && dist/atcaccept

In this order:

1. **The owner's design.** The displays work and are plain. Colours, fonts and sizes are variables in `atc/ui/web/app.css`; layout is there and in `work.js`.
   `node scripts/ui_test.js` tells whether everything still works, fits and can be read.
2. **Windows and voice.** Push the repository and see the workflow `atc.yml` pass on real Windows. Then connect `atc/voice/native` to the displays: a push-to-talk key,
   and pilots who are heard.
3. **Recognizer's license.** `ggml-rasr-parakeet-v1-q8_0.bin` is downloaded by VICE without a stated license. Ask its author before it goes into a package.
4. **Local procedures.** The vZDC documents sit on a host that could not be reached. Read them, then replace the two unverified entries in `atc/policy/rules.go` with
   paraphrases and links. The documents themselves may not be included.
5. **Approach.** Holding stacks and earlier speed control for the AI, to reduce its separation errors; a playable centre.
6. **Ramp.** Keep aircraft apart between stands and taxiways; pushback onto a named taxiway.
7. **More traffic.** VFR in the pattern, overflights, and Charlottesville.

Known small things: a transmission that was cut off by another is repeated only by the crew, not by an AI controller; airline names in captions are capitalized by rule, so UPS is "Ups" and JetBlue "Jetblue".
