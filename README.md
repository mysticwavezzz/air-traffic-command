# Air Traffic Command

An offline simulator of air traffic control for learning and for fun. You work clearance delivery, ground, tower or approach at Richmond,
Virginia (KRIC), or a sector of Washington Center, by talking to pilots who answer on the radio, colleagues on the telephone, and a world that goes on when the shift is over.

**Simulation only. Not for real-world ATC, flight planning or certification.** Nothing in it is connected to any network, agency, airline or
person. All people, incidents and messages in the game are fictional. It is not affiliated with or endorsed by the FAA or VATSIM.

It is built on [VICE](https://github.com/mmp/vice), which flies the aircraft, and is under the same license, GPL version 3
([LICENSE.txt](LICENSE.txt), [CREDITS.txt](CREDITS.txt), [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)).

![The tower: a departure rolling on runway 2, an arrival eight miles out, and what was said on the radio](docs/pictures/tower.png)

The other positions: [clearance delivery](docs/pictures/delivery.png), [ground](docs/pictures/ground.png), [approach](docs/pictures/approach.png), [center](docs/pictures/center.png).
What is new is in [RELEASE_NOTES.md](RELEASE_NOTES.md), what a person should try in [docs/VALIDATION.md](docs/VALIDATION.md). See [IMPLEMENTATION_STATUS.md](IMPLEMENTATION_STATUS.md) for what is done and what is not, and [TEST_RESULTS.md](TEST_RESULTS.md) for the evidence.

## Run a package

Unpack `air-traffic-command-windows-amd64.zip` or `air-traffic-command-linux-amd64.tar.gz` anywhere and start `atc.exe` (Windows) or `./atc` (Linux). The
displays open in your browser. They come from the program itself and are reachable from this computer only; no network is needed, ever. If no browser
opens, use the address that the program prints. A second address that it prints is for somebody who only watches. Close its window, or press Ctrl+C in it, to stop; the game is saved then.

To talk and to hear pilots, run `get-speech.bat` (Windows) or `./get-speech.sh` (Linux) once. It downloads the speech models, about 1.1 GB, from Kyutai on Hugging Face and the sherpa-onnx project's
releases on GitHub and checks them; after that no network is needed. *Settings* in the program does the same, and goes on where a download stopped. The recognizer is
NVIDIA's Parakeet TDT 0.6B v2 (CC-BY-4.0), the voices are those of Kyutai's Pocket TTS (CC-BY-4.0, some CC0), and Kokoro 82M (Apache-2.0) speaks if they cannot.

`atc selftest` works a shift, saves, resumes and replays it, in a few seconds. `atc bench` measures how fast your computer is.

## Build it

You need [Go](https://go.dev/dl/) 1.27.5 and Python 3. No C compiler is needed for `atc`.

    python3 scripts/fetch_upstream_data.py      once: 380 MB of maps and weather, each file checked by its hash
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc
    ./dist/atc selftest
    scripts/package.sh                          both packages, in dist/ (Linux, needs zip)

New careers rest on how often airlines flew to and from Richmond from September 2025 to August 2026, by public records. `atc import-traffic FILE...` takes other months
from the monthly files at transtats.bts.gov instead.

The data comes from VICE's public storage on GitHub; it is the only step that uses the network. `fetch_upstream_data.py --check` verifies what you
have without the network. Where all data comes from is in [DATA_MANIFEST.json](DATA_MANIFEST.json).

`scripts/build_speech.sh linux dist/atc-speech` builds the program that hears and speaks. It and VICE's graphical program need native libraries: see [docs/VICE_README.md](docs/VICE_README.md), then `./build.sh`. On Linux with a
recent compiler, run `scripts/fix-onnxruntime-symbols.sh` after it and build again, or the voices crash.

## A first shift

Start a new sandbox save, choose *Practice* and one position, and press *Start*. The clock waits until you press *Run*.

- **Hold Space and talk**, as on a real radio, then let go. What was heard appears in the captions, and the pilot answers aloud. If it was not clear, the pilot asks
  you to say it again, and nothing is done.
- **Strips** show each flight, its route, altitude, squawk and what it wants. Selecting one marks the aircraft on the map or radar.
- **Telephone and handoffs** are buttons, as they are at a real position; what you say on the telephone is spoken.
- **Another person** at the same computer can open the address in a second window and work another position of yours. Any position you do not take is worked by the
  computer, and *Facility* changes that during the shift.

*End shift* leads to the assessment and a replay.

Typed commands exist for tests only. `./atc play` reads one command per line. `help` lists them all. This is the beginning of a practice session on clearance delivery and ground:

    new demo sandbox 42 Demo
    practice RIC_DEL+RIC_GND 30 20
    wait 60
    strips

`wait` lets time pass, in seconds. The strips show who wants something. Whatever is not a command is said on the radio:

    Brickyard 2319, cleared to newark liberty international airport, LUCYL6 departure, then as filed, maintain 5000, departure frequency 126.75, squawk 3604
    wait 30
    Brickyard 2319, readback correct

If you do not know what to say, `advise` suggests something, and `auto 300` does what is suggested for five minutes. `end` signs you off and shows the
assessment; `debrief`, `seek` and `verify` look at the session again.

A save has one of three modes:

| Mode | What it is |
|---|---|
| `virtual` | a volunteer on a made-up virtual network: three broad steps (ground, tower, radar), and a position may include the empty ones under it |
| `professional` | an employee of a made-up agency: each position is certified by itself, with more lessons and hours, up to supervisor |
| `sandbox` | everything is open and nothing counts |

In the first two, lessons come first and a practical check gives the qualification. Begin with `lessons`, `lesson orientation` and `quiz`. `offers` suggests shifts, and `shift RIC_GND 60 relief` starts one in the
world, taking over from a colleague. Time away is limited to 24 hours of the world, and it never counts against you.

## How to talk

Instructions are understood in standard phraseology, digits said singly or not. For example:

    Piedmont 4821, pushback approved
    Piedmont 4821, runway 16, taxi via A, U1, hold short of runway 20
    Piedmont 4821, wind 180 at 6, runway 16, cleared for takeoff
    Piedmont 4821, turn left heading 270, descend and maintain 3000
    Piedmont 4821, hold position

If a call could be for two aircraft, or something is missing, the answer is "say again", and nothing happens. Recognition runs on your computer; audio is wiped once
it is recognized, and is never stored or sent.

## A language model, if you like

`atc -llm http://127.0.0.1:8080/v2/chat/completions play` lets a model on your own computer reword feedback, debriefings and explanations. Other addresses are refused. It
never gives instructions, and if it is missing, slow or wrong, the built-in text is used.

## Saves

All saves are in one SQLite file, by default in your configuration directory under `AirTrafficCommand` (`-saves FILE` for another). `atc check-saves`
looks for damage, `atc export ID FILE` and `atc import FILE` move a save. A save from a newer version is refused, and an older one is converted after a copy
has been made.

## For developers

A frontend talks to the interface in [docs/API.md](docs/API.md); `atc/ui` serves it and the present displays, and `atc/console` is a small example of another one. The look of the displays is in the
variables at the top of `atc/ui/web/app.css`. `node scripts/ui_test.js` uses them in a real browser (it needs Playwright). [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) explains the parts.
`go run ./cmd/atcaccept` runs the acceptance matrix.
