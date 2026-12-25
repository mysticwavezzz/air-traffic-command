# Air Traffic Command: backend completion report (superseded by ATC_ALPHA_RELEASE_REPORT.md)

State of 2026-12-25, branch `atc-backend`. What was found at the start is in [ATC_DEVELOPMENT_HANDOFF.md](ATC_DEVELOPMENT_HANDOFF.md); this report replaces it.

**Simulation only. Not for real-world ATC, flight planning or certification.** Offline; no connection to VATSIM, the FAA or anybody else.

Words used for status: **works** (built, connected, tested here), **partial** (works within the limits named), **missing** (not built, and nothing in the program pretends
otherwise). "Tested" always means by programs, on the machine in section 4. Nobody has yet spoken to this program with their own voice, and it has never run on a real
Windows computer.

## In short

- The seven failed acceptance checks were one fault, and it is fixed at its cause. Section 3 has the results of the matrix, which now covers more of the specification.
- The whole game runs as one: a test creates a career, trains, passes checks, works shifts with a relief briefing, a runway that closes and a restart in the middle,
  debriefs, replays exactly, stays away for a week and goes on (`TestJourney`).
- From letting go of the key to the first sound of the pilot's answer: about 1.5 s in the middle, 2.1 s at worst, on this machine without a graphics card. 28 of 30 synthetic calls were
  understood, 2 had to be repeated, none was misunderstood.
- Memory in use fell from 947 MB to about 125 MB.
- The AI controllers had no serious loss of separation in 24 stress shifts (before: 8 in 40 shifts) at the usual traffic; at twice what the airport can take there was one in 8 shifts.
- **Biggest unknowns:** your voice and microphone, and real Windows. Both take you, and section 8 says how.

## 1. Every feature of the original plan

| Feature | Status | What there is, and what is not there |
|---|---|---|
| VICE as the base | works | commit `d78d4af`, unchanged but for hooks listed in `IMPLEMENTATION_STATUS.md`. Its own private multiplayer server still passes its tests but knows nothing of the new systems |
| Clearance delivery | works | clearances, readbacks, amendments, wrong readbacks to catch |
| Ground | works | pushback, routes, hold short, crossings, conflicts, hot spot, closures. Aircraft are not kept apart from each other inside the ramp |
| Tower | works | runway and wake separation, line up and wait, go-arounds, VFR pattern, room for departures agreed with approach. Reduced daylight arrival distances are not modelled, so the check is stricter than the order |
| Approach and departure | works | through VICE: vectors, sequencing, holding, approaches, handoffs, runway changes |
| Center | partial | five sectors of Washington Center, one at a time, and one that is two sectors combined. Sectors cannot be split or combined during a shift, their edges are drawn but not enforced, and which sector comes next is approximate |
| Adjacent controllers | works | center and tower positions run by the computer, with handoffs, point-outs and releases by telephone |
| Whole airport without the player | works | that is what the stress runs are |
| Combined positions, short staff, controller-in-charge, supervisor, relief briefings | works | positions that the roster has nobody for are combined when the shift begins; relief has an item-by-item briefing |
| Observer | works | a second address for watching only, on the same computer. Not over a network |
| Telephone between controllers | works | ring, answer, hold, spoken conversation in set topics, transcripts |
| Voice | partial | everything in section 4 is with synthetic speech. The recognizer gives no measure of its certainty; the program estimates one and asks again when in doubt |
| Interrupted and blocked transmissions, busy frequency | works | crews wait for a free frequency, step on each other now and then, and say it again. An AI controller who was cut off does not repeat it |
| Distinct voices | works | 19 voices, given to stations for the whole shift, with their own speaking rates |
| Pronunciation | works | own dictionary for airlines, places and procedures; a test fails if any word that can be said is missing from it |
| Pilots with a flight deck | works | assigned and actual values, modes, configuration, workload, intentions, fuel; storms, minimum fuel, medical and engine emergencies, unstable approaches, wind limits; mistakes and recovery; answers to questions such as fuel and souls on board |
| Mistakes in the air | partial | wrong altitudes and headings are only made while a person works the radar. With an AI on radar, crews do as told |
| Weather | partial | recorded METARs. Storm cells are made up where a METAR reports thunderstorms, because VICE's radar pictures are not in its download |
| VFR and overflights | works | in the traffic of practice and work shifts at Richmond |
| Persistent world | works | 34 airports, made-up airlines with rotations, crews with duty limits, dispatch with alternates, delays, diversions, national events, closures, projects, weather. Flights that do not touch Richmond exist as schedule and status, without a track |
| Airline schedules | partial | made up, and marked so. Real schedules are not free to redistribute |
| Coworkers | works | 20 or so people with names, trust, rest rules, illness, vacancies, promotions and transfers |
| News and bulletins | works | each is made from an entry of the event log and links to it |
| Time | works | real time, faster, pause, at most 24 hours of catching up, no penalties while away |
| Two careers | works | a volunteer on a made-up virtual network and an employee of a made-up agency: different steps, lessons, checks, combined positions |
| VATSIM and vZDC procedures | missing | their documents could not be read from here (section 6). The program says so and grades nothing by them |
| Training | works | 12 lessons with quizzes, practical checks, retraining, a coach who picks what you are weak at, 12 scenarios |
| Deviations and investigations | works | detection, "possible pilot deviation" with a number to call, evidence kept, radar track, recording, statements, a finding from the evidence, remedies in proportion, two reviews. Found by a rule, not by a script |
| Replay and debriefing | works | every second of a shift again, checked to be identical |
| Procedure library | partial | short paraphrases of FAA orders 7110.65CC and 7210.3FF with paragraph, link and date. Shifts are dated before those editions took effect; the library says so |
| Language model | partial | optional, only on your computer, only for wording: feedback, debriefings, explanations, bulletins, questions. Each has a built-in text. Tried with a stand-in, not with a real model. It does not take part in radio calls |
| Another airport | partial | Norfolk, tower to approach, as a file made by the importer. Its runway and frequencies are official, its taxiways are made up by rule. For practice, not in the career |
| Interface for a frontend | works | section 7 |
| Packages | partial | Linux: tested. Windows: built here and run under Wine only |

## 2. What changed in this session

The commits after the tag `handoff-2026-12-25`, which marks the state that was reviewed. The larger ones:

- **The regression.** A callsign is now four things: the identity (`UPS4305`), what is shown, what is said, and what may be heard for it. Airlines are called by their radio names, and only
  the ones without a name are spelled. The deleted measuring programs are back as `atc measure-names`, `TestSpokenShift` and `TestLatency`.
- **Speech.** Answers are synthesized in pieces and played while the rest is made; holding the key keeps pilots off the frequency; mangled airline names are matched by likeness, and only if
  one aircraft fits.
- **Traffic.** The AI looks ahead for conflicts, meters and holds arrivals, stops arrivals to a closed runway, and coordinates departures. `space` spreads what comes in from outside.
- **Crews, inquiries, world, training, facilities, interface** as in section 1.
- **Memory.** VICE read the airspace of the whole country at the start. Only the facilities that are used are read now.

**One test was replaced on purpose:** `TestWaitsForAGap` demanded that a controller's call wait until pilots had finished. That is not how a radio works, so
`TestKeyTakesTheFrequency` now demands that pressing the key takes it. No other test was removed or weakened. The alias "lifeguard" for Brickyard was taken out because it is
a real call of its own.

## 3. Test results

**Acceptance matrix, at commit `4212d9e`: 83 checks passed, none failed, 6 could not be run here** (52 of 59 passed when the session began). Every check with its command and output is in
[TEST_RESULTS.md](TEST_RESULTS.md). A run shortly before had one failure, in the browser test: it had been started with the program without speech, and with the right one the recognizer
wrote "Envoy 2900" as "convoy two thousand niner hundred", which was not understood. Both are fixed, and the whole matrix was run again.

| Area | Result |
|---|---|
| Existing VICE | passed in part |
| World launch | passed |
| Roles | passed |
| Pilot | passed |
| Ground | passed |
| Airborne | passed |
| Voice | passed in part |
| Coordination | passed |
| Virtual pilots | passed |
| World | passed |
| Clock | passed |
| Training | passed |
| Deviations | passed |
| Replay | passed |
| Procedure library | passed in part |
| Observer | passed |
| UI | passed in part |
| Interface for a frontend | passed |
| Resilience | passed |
| Performance | passed in part |
| Licensing | passed |
| Distribution | passed in part |


The six that were not run: two people in VICE's graphical program, a person's voice with a microphone, the vZDC procedures, a screen reader and other browsers, a graphics card, real Windows.

**Traffic without a player**, two hours a shift, each on another day with its recorded weather (`docs/measurements/stress-rate-*.log`):

| Asked for, an hour each way | Shifts | Departed | Landed | Go-arounds | Serious losses of separation | Lesser |
|---|---|---|---|---|---|---|
| 14, the usual | 24 | 594 | 634 | 1 | 0 | 1 |
| 20 | 8 | 273 | 256 | 4 | 0 | 1 |
| 28, about twice what one landing runway takes here | 8 | 305 | 253 | 3 | 1 | 3 |

Before this session 40 such shifts at the usual rate had 8 serious and 48 lesser losses and 25 go-arounds. A jam that this found was also fixed: an aircraft that the center let out of its
holding circled a fix for an hour and kept everybody behind it waiting. At the highest rate many crews run low on fuel in the holding: nobody stops the traffic at its origin in this test, and
crews do not divert by themselves while in the air. In a career the world's dispatchers do that before departure.

Other checks:

| Check | Result |
|---|---|
| Data races: `go test -race` on world, store, llm, voice, replay, radio, ui | none found |
| VICE's data against its hashes | 494 of 494 files |
| `strace` of a whole self-test on Linux | no socket opened |
| Windows program under Wine 9: `selftest`, `bench` | passed |
| Windows program under Wine 9: speaking at ground and approach, through the browser | 5 calls, all understood, 1.2 to 1.4 s until they were |


### Not tested

- A person's voice, a real microphone, background noise.
- Real Windows, its sound, its graphics; the AMD graphics card. The workflow in `.github/workflows/atc.yml` has not run, as the repository is on no server.
- A real language model.
- Many hours of play by a person. Balance and fun can only be judged by playing.
- Browsers other than Chromium; screen readers.

## 4. Performance

Measured on a virtual machine with 4 cores of an Intel Xeon at 2.30 GHz, 15 GB of memory and no graphics card. **None of these is a measurement of your Ryzen 7 5800X3D.** Your
processor is faster, so the times should be shorter, but only `atc.exe bench` on it can tell.

```
aircraft    tick p50   tick p95   tick p99   tick max  x real time       text p50       text p95      heap
50           0.41 ms    0.87 ms    3.28 ms   26.85 ms         1823        0.07 ms        0.13 ms    119 MB
66           0.46 ms    1.09 ms    4.02 ms   20.67 ms         1537        0.07 ms        0.09 ms    120 MB
146          2.12 ms    5.39 ms    8.62 ms   25.03 ms          399        0.12 ms        0.20 ms    126 MB

A tick is one simulated second; in real time there is one a second. The text time is from the typed line to the issued clearance.

The world of 34 airports for 30 days: 46 ms a day; a quarter of an hour of it: p95 0.85 ms, max 8.14 ms; heap 138 MB, 8 MB more than before
Garbage collection: 41 runs, 11.6 ms of pauses in all, the longest of the last 256 1.15 ms
On 4 processors, linux/amd64
```

About 0.1% of the time of one processor at Richmond's usual traffic, and no more than 0.5% at the heaviest. Memory was 947 MB before. The speech models come on top of that; their files are about 1 GB, and how much memory they take was not measured. The displays draw a frame in
0.2 ms and keep 60 a second without a graphics card.

Speech, from letting go of the key (`docs/measurements/speech-latency.log`, 7 calls; `spoken-shift.log`, 30 calls):

| | Middle | Worst |
|---|---|---|
| until the call is understood | 0.66 s | 1.4 s |
| from there to the first sound | 0.75 s | 0.85 s |
| **from the key to the first sound** | **1.5 s** | **2.1 s** |

The aim of 2 s is met for all but the longest clearances. The recognizer and the voices use the processor only. In the browser, with everything on this one machine, the part until it is
understood took longer; see `scripts/ui_test.js` above. Crews who are busy take a moment more on purpose.

`docs/measurements/airline-names.log` is older than the pronunciation dictionary; measuring all names again takes hours on this machine.

## 5. Limits of the realism

- Richmond's taxiways are read off the FAA's diagram: right in layout, approximate in position. Stands and ramp paths are made up.
- VICE's sectors, routes and altitudes are its authors' work and were not compared with current FAA documents.
- Winds, storms and visibility follow the airport's METAR; there is no weather between airports.
- Emergencies are rare on purpose: about one arrival in 1500 has a sick passenger or a failed engine, which is still more often than in life, and one that is
  delayed for long runs low on fuel. An engine failure does not change how the aircraft flies. Hijacking and crashes do not exist.
- Colleagues on the telephone understand set topics, not any sentence.
- The FAA orders are paraphrased where the game needs them. The program covers a small part of them and checks only rules that it can observe.

## 6. Open questions of data and licenses

| What | State |
|---|---|
| Speech recognizer (`ggml-rasr-parakeet-v1-q8_0.bin`) | **Its author states no license.** It is not in any package. `get-speech` downloads it from VICE's server to your computer. Ask before giving copies to others |
| Voices (Kokoro) | Apache-2.0. Downloaded by the same script to keep packages small |
| The program | GPL-3.0, as VICE. Whoever gets a package may have the source; the Git bundle is that |
| VICE's scenarios, maps, recorded weather | come with VICE under its terms; each file is listed with its hash in `DATA_MANIFEST.json` |
| FAA data and orders | public domain |
| vZDC and VATSIM documents | could not be read: the first are kept at an address that this machine may not reach, the second at another. Nothing was invented in their place |
| Flight schedules | no source that is both current and free to pass on; schedules are made up |
| Names of airlines | real codes and radio names, as facts. The companies have nothing to do with this |

## 7. The interface for the frontend

[docs/API.md](docs/API.md) is the guide, [docs/api/contract.v1.json](docs/api/contract.v1.json) the contract, and [docs/api/samples](docs/api/samples) has whole states to design with.
In short: `POST /api/v1/{request}` with JSON; refusals as `{"error", "code"}`; the state as a stream of events; the event log as another that can be picked up where it broke off;
sound as raw samples in both directions; one token for the player and another for observers. The simulation does not know that a display exists.

## 8. On your Windows computer

1. Unpack `air-traffic-command-windows-amd64.zip`, for example to `C:\Games\ATC`. Not under `Program Files`.
2. In that directory, open a terminal and run `atc.exe selftest`. All lines should begin with `ok`.
3. Run `atc.exe bench` and keep what it prints: that is the measurement of your computer.
4. Run `get-speech.bat` once. It downloads about 1 GB and checks it.
5. Start `atc.exe`. Windows may warn that the publisher is unknown, because the program is not signed. The displays open in your browser; allow the microphone.
6. Create a sandbox save, practise at *Ground*, hold Space, and answer the first pilot who calls.
7. Please write down: which words it mishears, whether answers feel slow, and whether any name sounds wrong.

If something fails, the text in the terminal and the output of `atc.exe selftest` are what is needed.

To build it from source, see `README.md`. The Windows programs are built on Linux (also in WSL) with `scripts/package.sh`.

## 9. Repository and files

| | |
|---|---|
| Branch | `atc-backend`; the state before is the tag `handoff-2026-12-25` |
| VICE | `d78d4afa62cde136267d63c13e0e3a148ce888d4`, imported in commit `3032c5a` |
| Tested program | commit `4212d9e`; what follows it changes documents, pictures and logs only |
| `dist/air-traffic-command-windows-amd64.zip` | 187 MB, Windows with voice |
| `dist/air-traffic-command-linux-amd64.tar.gz` | 189 MB, Linux with voice |
| `dist/atc-backend.bundle` | the whole source with its history |
| `dist/*.sha256` | their hashes; the same source gives the same packages |

To restore the project anywhere:

    git clone atc-backend.bundle air-traffic-command -b atc-backend
    cd air-traffic-command
    python3 scripts/fetch_upstream_data.py      # 380 MB from VICE's public releases, checked by hash
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc && dist/atc selftest

For speech: `git submodule update --init`, then `scripts/build_speech.sh linux dist/atc-speech`; for Windows `scripts/build_windows_voice.sh` first. Go modules are pinned in `go.sum`.
Nothing was pushed anywhere.

## 10. What is not finished, most important first

1. Try it on your computer, with your voice (section 8).
2. Get the recognizer's license, or replace it with one that has a license, before giving the program to others.
3. Read the vZDC procedures and VATSIM's policy and put them in place of the entries marked unverified.
4. Center: split and combine during a shift, sector edges that count.
5. Mistakes of crews while an AI works the radar; AI controllers who repeat what was cut off.
6. Norfolk from its real diagram; aircraft kept apart inside the ramp.
7. A real language model, tried and measured; free conversation on the telephone.
8. Weather between airports.
9. A signed installer.

## 11. Is it ready for a frontend?

**Yes for a start, with two conditions.** For it: the contract is versioned, generated from the program and tested; sample states exist; the present displays already use nothing else, and a
browser test works every position through them by voice; an observer cannot change anything; the simulation runs without a display.

The conditions: first use it on your computer with your own voice, because that may still change how the talking part has to look, for example how a misheard call is shown. And expect
additions, not changes, to the interface: splitting center sectors during a shift will add to it.
