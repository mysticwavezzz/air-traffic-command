# Air Traffic Command

An offline simulator of air traffic control for learning and for fun. You work clearance delivery, ground, tower or approach at Richmond,
Virginia (KRIC), or a sector of Washington Center, and learn it at Raleigh-Durham (KRDU), by talking to pilots who answer on the radio, colleagues on the telephone, and a world that goes on when the shift is over.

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
it is recognized, and is never stored or sent. [Everything that you can say](docs/PHRASES.md).

## The academy

*Academy* in the office is a school with instructors, in the order of the virtual network: observer, S1 (delivery and ground), S2 (tower), S3 (radar), C1 (center).
Lessons are at Raleigh-Durham, with the FAA's charts, and at one sector of Washington Center.

- *Classroom*: the instructor talks, opens charts and points at things. Hold **I** and ask; **Esc** or the radio key makes them stop.
- *Demonstration*: they do a task in small steps and say why, and go on when you press *Next* (or Enter). Then it is your turn with the same steps. *Take the controls back* gives them to you at once.
- *Guided practice*: you work, they help when you ask or get stuck; *Teach me* goes through what waits for you now, step by step. *Independent practice*: nobody helps, and this is what counts.
- *Examinations*: written, oral and practical, with an examiner who did not teach you, and without any help.

A session is judged by fixed rules from what happened, each remark with its time, its aircraft and the rule. A language model has no part in that. Your notes, what was drawn
and every attempt are kept in the career, on this computer; *Academy, Notes* saves a copy or deletes it. What is taught, and by what it is judged, is in
[docs/ACADEMY_COVERAGE.md](docs/ACADEMY_COVERAGE.md). **It gives no rating of anybody and is not connected with VATSIM, VATUSA or the FAA.**

## A language model, if you like

Everything works without one: questions to the instructor are then answered from the rules and lessons on file. With one, answers are more like a conversation. It has to
run on your own computer and speak the chat completions interface, as [llama.cpp](https://github.com/ggml-org/llama.cpp)'s `llama-server` or Ollama do:

    llama-server -m Qwen2.5-7B-Instruct-Q4_K_M.gguf -c 8192 -ngl 99 --port 8080
    atc -llm http://127.0.0.1:8080/v1/chat/completions

Take a model with 7 billion parameters or more, on a graphics card. Smaller ones said wrong things in our trial, and a processor alone takes 20 to 45 seconds for an answer
([docs/LANGUAGE_MODEL.md](docs/LANGUAGE_MODEL.md)). Whatever comes back has to name a rule or chart that is on file, or the written answer is used. It cannot give an instruction, change
anything in the simulation, or grade. `-llm-timeout` sets how long to wait (10 s).

A server elsewhere is refused, unless you add `-llm-cloud`; then what you ask and what is on the screen goes there, and it may cost money. Its key is read from the environment variable
`ATC_LLM_KEY` and is never stored or logged.

## Saves

All saves are in one SQLite file, by default in your configuration directory under `AirTrafficCommand` (`-saves FILE` for another). `atc check-saves`
looks for damage, `atc export ID FILE` and `atc import FILE` move a save. A save from a newer version is refused, and an older one is converted after a copy
has been made.

## Adding an airport

    ./airport register KCHO

makes an airport from its identifier alone, checks it, repairs it, plays every
position and writes a report. It stays apart from the airports of the game.
[The short guide](docs/HAIKU_AIRPORT_GUIDE.md) ·
[how it works, sources and limits](docs/AIRPORT_TOOL.md)

## For developers

A frontend talks to the interface in [docs/API.md](docs/API.md); `atc/ui` serves it and the present displays, and `atc/console` is a small example of another one. The look of the displays is in the
variables at the top of `atc/ui/web/app.css`. `node scripts/ui_test.js` uses them in a real browser (it needs Playwright). [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) explains the parts.
`go run ./cmd/atcaccept` runs the acceptance matrix.
