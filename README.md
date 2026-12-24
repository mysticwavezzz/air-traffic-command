# Air Traffic Command

An offline simulator of air traffic control for learning and for fun. You work clearance delivery, ground, tower or approach at Richmond,
Virginia (KRIC), with pilots who answer on the radio, colleagues on the telephone, and a world that goes on when the shift is over.

**Simulation only. Not for real-world ATC, flight planning or certification.** Nothing in it is connected to any network, agency, airline or
person. All people, incidents and messages in the game are fictional. It is not affiliated with or endorsed by the FAA or VATSIM.

It is built on [VICE](https://github.com/mmp/vice), which flies the aircraft, and is under the same license, GPL version 3
([LICENSE.txt](LICENSE.txt), [CREDITS.txt](CREDITS.txt), [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)).

> **What there is so far.** All systems behind the game work and are tested, but **there is no graphical interface yet**. What you can run is `atc`,
> a program with typed commands. VICE's own graphical radar program still builds and runs beside it. See
> [IMPLEMENTATION_STATUS.md](IMPLEMENTATION_STATUS.md) for what is done and what is not, and [TEST_RESULTS.md](TEST_RESULTS.md) for the evidence.

## Run a package

Unpack `air-traffic-command-linux-amd64.tar.gz` or `air-traffic-command-windows-amd64.zip` anywhere, and in that directory:

    ./atc selftest          Linux
    .\atc.exe selftest      Windows

works a shift, saves, resumes and replays it, in a few seconds. Then `./atc play`. No network is needed, ever.

## Build it

You need [Go](https://go.dev/dl/) 1.27.5 and Python 3. No C compiler is needed for `atc`.

    python3 scripts/fetch_upstream_data.py      once: 380 MB of maps and weather, each file checked by its hash
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc
    ./dist/atc selftest
    scripts/package.sh                          both packages, in dist/ (Linux, needs zip)

The data comes from VICE's public storage on GitHub; it is the only step that uses the network. `fetch_upstream_data.py --check` verifies what you
have without the network. Where all data comes from is in [DATA_MANIFEST.json](DATA_MANIFEST.json).

VICE's graphical program and real voice need its native libraries: see [docs/VICE_README.md](docs/VICE_README.md), then `./build.sh`. On Linux with a
recent compiler, run `scripts/fix-onnxruntime-symbols.sh` after it and build again, or the voices crash.

## A first shift

`./atc play` reads one command per line. `help` lists them all. This is the beginning of a practice session on clearance delivery and ground:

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

If a call could be for two aircraft, or something is missing, the answer is "say again", and nothing happens. With voice, the same text comes from the
push-to-talk microphone (`atc/voice`). Recognition runs on your computer; audio is wiped once it is recognized, and is never stored or sent. There
is no microphone input in `atc play`: that needs the graphical interface.

## A language model, if you like

`atc -llm http://127.0.0.1:8080/v1/chat/completions play` lets a model on your own computer reword colleagues' feedback. Other addresses are refused. It
never gives instructions, and if it is missing, slow or wrong, the built-in text is used.

## Saves

All saves are in one SQLite file, by default in your configuration directory under `AirTrafficCommand` (`-saves FILE` for another). `atc check-saves`
looks for damage, `atc export ID FILE` and `atc import FILE` move a save. A save from a newer version is refused, and an older one is converted after a copy
has been made.

## For developers

`atc/game` is what a user interface talks to; `atc/console` is a small example of one. [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) explains the parts.
`go run ./cmd/atcaccept` runs the acceptance matrix.
