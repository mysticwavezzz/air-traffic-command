# Air Traffic Command: private alpha 1, release report

State of 2026-12-25, branch `atc-backend`, tag `alpha-1.1`. It replaces [ATC_BACKEND_COMPLETION_REPORT.md](ATC_BACKEND_COMPLETION_REPORT.md).

**Simulation only. Not for real-world ATC, flight planning or certification.** Offline; no connection to VATSIM, the FAA or anybody else.

"Tested" means by programs, on the machine in section 4. Nobody has yet spoken to this program with a real voice, and it has never run on a real Windows computer.

## In short

- The full acceptance run passed 104 of 105 checks. The one that failed was fixed and passes now; the full run was not repeated after that small fix (section 3).
- From letting go of the key to the first sound of the answer: 0.95 s in the middle, 1.06 s or less for 95 of 100 calls. The aim was 1.5 and 2.0 s. Before: 1.5 and 2.1 s.
- Of 156 synthetic calls 139 were understood, 17 were asked about again, and none led to a wrong instruction. The recognizer varies from run to run: the run before had one wrong, in noise, whose cause is fixed. Others like it may exist.
- In 40 AI-only shifts of two hours at 14 and 20 flights an hour each way there was no serious loss of separation, and none in 16 shifts at 28 an hour.
- The recognizer whose license was unknown is gone. Nothing in the packages or in what `get-speech` downloads has an open license question.
- **Unknown until you try it:** your voice, your microphone, real Windows, your graphics card. Section 7 says how.

## 1. What was asked for, and what there is

| Part of the plan | Status | |
|---|---|---|
| A. Keep what works | done | tag `alpha-baseline`, the last build kept in `dist/stable`; its saves open in this one (tried with a save made by its Windows program) |
| B. Voice | done | Parakeet TDT 0.6B v2 and Kokoro 82M on the processor; asks when in doubt; built-in fallback when models are missing, slow or crash |
| C. Realism | done within section 5 | ramps without collisions but for the limit there, metering, diversions, crews' mistakes with AI controllers too, center sectors that split and combine, real traffic mix, the virtual network's procedures |
| D. Presentation | done | a display of its own for every position, an office with nine pages, transcript that folds away; no buttons that give instructions |
| E. Integration | done | one save through training, shifts, world, news, debriefing (`TestJourney`) |
| F. Proof | done here | matrix, packages, Wine, restored source. Real Windows is left (D02) |

What each system does and does not do is in [IMPLEMENTATION_STATUS.md](IMPLEMENTATION_STATUS.md).

## 2. What changed at the end

- **Releases after a go-around.** By the virtual network's Richmond procedures a go-around stops automatic releases of departures. In the virtual career this now happens, and tower and approach settle it by telephone, whoever of them is played.
- **Traffic counts.** 38,557 flights to and from Richmond, September 2025 to August 2026, from the US Bureau of Transportation Statistics, summed by hour, airline and place. They set how often who flies. Cargo, private and foreign flights are not in that source and are modeled.
- **Faults found by the last run at every position, and fixed:**
  - "Envoy" recognized as "and by" was taken for the middle of a sentence, and the crew asked for a repeat each time.
  - In long clearances "squawk" came out as "SQAC" or "swap", and the clearance was taken without its code: 2 of 30 calls in `TestSpokenShift`, which failed the acceptance run. Such words are understood now, and a clearance whose code or frequency is in doubt is asked for again. A departure name that was only misheard is no longer held against you.
  - "Cleared for takeoff", heard through noise as "cleared for kickoff", was taken for a route clearance to a place of that name. The crew asks now. The second acceptance run failed on it (104 passed, 1 failed).
  - The list of aircraft opened in a strip a few letters wide at the right edge of the radar. The page test did not see it, and does now.
  - On a busy computer, starting a shift could leave you on the Home page instead of the position. The page test forces that case now.
  - `atc import-traffic` crashed in the program as shipped, though its test passed. The package check runs it now.

No test was removed or switched off.

## 3. Test results

**The full acceptance run, at commit `1024a59`: 104 checks passed, 1 failed, 6 could not be run here.** The failure was the 156 synthetic calls: one with noise was misunderstood (section 2). It was fixed in `a397c41`, the version in the packages, a change of a few lines in how text is read.
On that version `TestCorpus` was run again and passed, as did all Go tests of `atc/`, the package checks and the source restore. **The full run was not repeated on it.** Each check with its command and output is in [TEST_RESULTS.md](TEST_RESULTS.md).

| Area | Result |
|---|---|
| Existing VICE | passed in part |
| World launch | passed |
| Roles | passed |
| Pilot | passed |
| Ground | passed |
| Airborne | passed |
| Voice | one failure, fixed and passed again |
| Coordination | passed |
| Virtual pilots | passed |
| World | passed |
| Clock | passed |
| Training | passed |
| Deviations | passed |
| Replay | passed |
| Procedure library | passed |
| Observer | passed |
| UI | passed in part |
| Interface for a frontend | passed |
| Resilience | passed |
| Performance | passed in part |
| Licensing | passed |
| Distribution | passed in part |

**Traffic without a player**, two hours a shift, each on another day with its recorded weather (`docs/measurements/stress-rate-*.log`):

| Flights an hour each way | Shifts | Departed | Landed | Go-arounds | Serious losses of separation | Minor findings |
|---|---|---|---|---|---|---|
| 14, the usual | 24 | 597 | 631 | 1 | 0 | 2 |
| 20 | 8 | 280 | 242 | 1 | 0 | 1 |
| 20, with releases stopped after go-arounds | 8 | 280 | 240 | 2 | 0 | 1 |
| 28, about twice what one landing runway takes here | 16 | 635 | 478 | 16 | 0 | 2 |

**Synthetic calls** (`docs/measurements/voice-corpus-2026-12-25.log`):

| Kind | Right | Asked again | Wrong |
|---|---|---|---|
| Routine | 113 | 3 | 0 |
| With noise | 4 | 6 | 0 |
| Quiet | 10 | 0 | 0 |
| Cut off | 2 | 8 | 0 |
| With hum | 10 | 0 | 0 |

Not tested: a person's voice, a real microphone, real Windows, an AMD graphics card, a real language model, browsers other than Chromium, screen readers, how natural the voices sound to a person.

## 4. Speed

4 cores of an Intel Xeon at 2.30 GHz, 15 GB of memory, no graphics card. **None of this is a measurement of your Ryzen 7 5800X3D;** `atc.exe bench` on it is.

| Seconds from letting go of the key | p50 | p95 | p99 |
|---|---|---|---|
| Recognized (100 ordinary calls) | 0.17 | 0.21 | 0.26 |
| First sound of the answer | 0.95 | 1.06 | 1.09 |
| First sound, long clearances (15) | 1.04 | 1.09 | 1.19 |
| First sound, two of the four cores busy (15) | 1.77 | 2.11 | 2.13 |

The very first call after starting takes about 6 s if it comes before the models are loaded. With both models the program takes up to 2.5 GB of memory. With two of four cores busy both aims (1.5 and 2.0 s) are missed.
These calls went into the recognizer directly. Through the browser, with browser and simulation on this same machine, it took 0.5 to 0.8 s until a call was understood, and up to 2.4 s with other tests running beside it.

120 aircraft on the radar are drawn in 3.1 ms at 1280x720 and 2.1 ms at 2560x1440 (p95; 12.1 ms in an earlier run), without a graphics card. This says nothing about yours.

## 4a. Alpha 1.1: parking and taxi lines

The owner reported stands in the wrong places and aircraft facing the wrong way. Both were true: the stands had been placed by eye, and a parked aircraft faced along a straight line to a junction that several stands shared. T2 was inside the concourse. Of 139 taxi lines, 57 left the pavement of the FAA's diagram or crossed something on it.

Stands, lines and outlines now come from the drawing in the current FAA diagram (d-TPP 2613). All lines are on pavement, at least 12 ft from its edge; every gate faces the concourse. The stands' exact places and their numbers remain approximate: the FAA does not publish them.

The changed ramps were tried with 400 random runs of twelve aircraft: none closer than 60 ft, none stuck. All `./atc/...` tests pass. The full acceptance matrix in [TEST_RESULTS.md](TEST_RESULTS.md) is of alpha 1 and was not repeated before this package was made.

## 5. Limits

- **Center.** At most two sectors can be split; a group of three is not there. Outlines and which sector comes next are approximate. The letters of agreement between the facilities were not read.
- **Ramps** and stands are made up. In 1000 made-up busy ramps, 3 still brought two aircraft within 28 to 33 feet.
- **Norfolk**, for practice only: taxiways made up by rule.
- **The world.** Single flights are made up. Cancellations are rarer than in the records (8 in about 14,000 arrivals, against 3%), and fewer flights are late.
- **Procedures** are short paraphrases. The program checks only what it can observe, and most of the virtual network's rules are there to read, not graded.
- **Language model:** optional, on your computer only, and it only rewords.
- The program is not signed, so Windows may warn.

## 6. Licenses

| What | License | Where |
|---|---|---|
| The program, on VICE `d78d4af` | GPL-3.0 | source bundle beside the packages |
| Parakeet TDT 0.6B v2, NVIDIA | CC-BY-4.0 | downloaded by `get-speech`, checked by hash |
| Kokoro 82M | Apache-2.0 | the same |
| FAA data, traffic counts of the BTS | public domain | in the package |
| Documents of the virtual Washington Center | theirs, not for redistribution | not in the package or the source; short paraphrases with links |

Each file and hash is in [DATA_MANIFEST.json](DATA_MANIFEST.json), libraries in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## 7. On your Windows computer

1. Unpack `air-traffic-command-windows-amd64.zip`, for example to `C:\Games\ATC`, not under `Program Files`.
2. Open a terminal there. `atc.exe selftest`: every line should begin with `ok`. `atc.exe bench`: keep what it prints.
3. `get-speech.bat` once, about 800 MB.
4. Start `atc.exe`, allow the microphone, start a practice shift at *Ground*, hold Space and answer the first pilot.
5. Please note which words it mishears, whether answers feel slow, and which names sound wrong.

## 8. Restore the source

    git clone atc-alpha-1.1.bundle air-traffic-command -b atc-backend
    cd air-traffic-command
    git submodule update --init                 # sherpa-onnx 423509906d1d, whisper.cpp 5c45adb0
    python3 scripts/fetch_upstream_data.py      # 380 MB from VICE's public releases, checked by hash
    CGO_ENABLED=0 go build -o dist/ ./cmd/atc && dist/atc selftest

Go 1.27.5; modules are pinned in `go.sum`. For speech, `scripts/build_speech.sh linux dist/atc-speech`; on Linux build VICE's libraries first with `build.sh`, for Windows run `scripts/build_windows_voice.sh` first.
`scripts/package.sh` makes both packages. Nothing was pushed anywhere.

The packages are built from the tagged commit. Their hashes are in the `.sha256` files beside them.

What comes next is in [CONTINUATION.md](CONTINUATION.md).
