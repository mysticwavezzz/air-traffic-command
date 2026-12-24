# Test results

Run on 2026-12-24 at commit `22c36bc`, in a cloud machine with 4 cores of an Intel Xeon at 2.30 GHz, 15 GB of memory, no graphics card, Ubuntu 24.04.5, Go 1.27.5
and GCC 13.3.0. Other machines give other times. "Skipped" means that nothing was run, not that it works.

The matrix below is written by `go build -o dist/ ./cmd/atc ./cmd/viceserver ./cmd/atcaccept && scripts/package.sh && dist/atcaccept`. What measures time runs by itself.

## Acceptance matrix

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
| Resilience | passed |
| Performance | passed in part |
| Licensing | passed |
| Distribution | passed in part |

### Existing VICE: passed in part

- **passed**: VICE's own tests for the simulation, navigation, weather, scenarios, server and speech commands. `./sim ./nav ./wx ./scenario ./server ./speech/stt ./aviation/... ./traffic/...` (1247 tests, 1 skipped, 34.4 s)
- **passed**: VICE's scenario runner flies Richmond, landing south. `./vice -runsim "PCT/JRV - RIC South" -simseed 42` (13.8 s)
- **passed**: the same, north. `./vice -runsim "PCT/JRV - RIC North" -simseed 42` (9.3 s)
- **passed**: a server with a client attached over RPC (VICE's multiplayer), on this computer only. `dist/viceserver -smoketest 10s -port 0` (17.1 s)
- **skipped**: two people playing together through the graphical program: needs a display and people.

### World launch: passed

- **passed**: a new save in each mode, a shift, sign-off and reopening. `./atc/game TestModesAndRoles` (1 tests, 12.2 s)
- **passed**: lessons, a scheduled shift with a relief briefing, save and resume in the middle, sign-off, world and career updated. `./atc/game TestCareer` (1 tests, 8.3 s)
- **passed**: the same journey by typed commands, with the program closed in between. `./atc/console TestShiftByCommands` (1 tests, 8.2 s)

### Roles: passed

- **passed**: clearance, ground, tower and approach each have work to do. `./atc/game TestModesAndRoles` (1 tests, 12.0 s)
- **passed**: qualifications gate the positions, by mode. `./atc/policy TestQualificationGates` (1 tests, 0.3 s)
- **passed**: a player works approach on radar: handoffs, vectors, approach clearances. `./atc/viceair TestPlayerWorksRadar` (1 tests, 7.3 s)
- **passed**: a sandbox shift has no consequences. `./atc/game TestObserverAndSandbox` (1 tests, 8.8 s)

### Pilot: passed

- **passed**: crews differ in speed and in how fast they answer. `./atc/pilot TestCrewsDiffer` (1 tests, 0.1 s)
- **passed**: an impossible instruction is refused and a misheard one read back wrong. `./atc/pilot TestUnableAndMisheard` (1 tests, 0.1 s)
- **passed**: an unclear call changes no aircraft (fixture ambiguous_call). `./atc/radio ./atc/engine TestFixtureAmbiguousCall` (2 tests, 0.3 s)
- **passed**: a departure from clearance to takeoff. `./atc/engine TestPlayerWorksADeparture` (1 tests, 0.2 s)

### Ground: passed

- **passed**: nobody enters a runway without permission (fixture hold_until_authorized). `./atc/engine TestFixtureHoldUntilAuthorized` (1 tests, 0.2 s)
- **passed**: holding short, occupancy, crossings, exits, closures and unique stands on the KRIC surface. `./atc/ground` (9 tests, 0.2 s)
- **passed**: the KRIC graph is connected and matches published runway data; damage is found. `./atc/facility` (3 tests, 0.3 s)
- **passed**: an arrival keeps its identity from the air to the stand. `./atc/engine TestPlayerLandsAnArrival` (1 tests, 0.3 s)

### Airborne: passed

- **passed**: two hours of KRIC traffic in VICE's flight model, from runway to centre and back. `./atc/viceair TestRichmond` (1 tests, 9.4 s)
- **passed**: transfers between approach and centre by a player. `./atc/viceair TestPlayerWorksRadar` (1 tests, 7.8 s)
- **passed**: turns, climbs, approaches and go-arounds in VICE's own tests. `./nav ./sim` (864 tests, 1 skipped, 3.7 s)

### Voice: passed in part

- **passed**: phraseology comes back as the same instruction however it is written or spoken. `./atc/radio TestPhraseologyRoundTrip` (1 tests, 0.2 s)
- **passed**: low confidence and unclear calls become questions. `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall` (3 tests, 0.1 s)
- **passed**: push-to-talk: press, release, cancel, timeout, no pile-up, audio wiped. `./atc/voice` (7 tests, 0.2 s)
- **passed**: a malformed answer from a language model changes nothing (fixture invalid_llm). `./atc/game ./atc/llm TestFixtureInvalidLLM, TestReword` (2 tests, 6.9 s)
- **passed**: 30 instructions spoken by VICE's synthesizer, recognized by VICE's recognizer and carried out. `./atc/voice/native TestSpokenShift` (1 tests, 59.9 s)

```
native_test.go:92: say again: "Brickyard 2452, cleared to Boston Logan International airport, LUCYL6 departure, then as filed, maintain 5000, departure frequency 126.75, squawk 2712" was heard as "LIFEGUARD245, cleared to Boston Logan International Airport, Los Alsix departure, then as filed, maintain five thousand, departure frequency one two six point seven five, squawk two seven one two": nobody by that callsign
    native_test.go:92: say again: "Allegiant 1570, cleared to Nashville International airport, KALLI7 departure, then as filed, maintain 5000, departure frequency 126.75, squawk 6053" was heard as "LIFEGUARD1570, cleared to Nashville International Airport, Cali Seven departure, then as filed maintain five thousand, departure frequency one two six point seven five, squawk six zero five three": nobody by that callsign
    native_test.go:92: say again: "Allegiant 1570, readback correct, contact ground 121.9" was heard as "LIFEGUARD1570, readback correct, contact ground one two one point niner": nobody by that callsign
    native_test.go:92: say again: "Allegiant 1570, pushback approved" was heard as "ely J One Five Seven Zero, pushback approved": nobody by that callsign
    native_test.go:92: say again: "Allegiant 1570, runway 16, taxi via A, U1, hold short of runway 20" was heard as "LIFEGUARD1570, runway one six, taxi via alpha, uniform one, hold short of runway two zero": nobody by that callsign
    native_test.go:125: 30 instructions spoken: 25 understood as meant, 5 to be repeated, 0 misunderstood
    native_test.go:126: from release to text: median 433ms, 95% 954ms; synthesis: median 979ms, 95% 2.254s
    native_test.go:127: heard from pilots: ["Richmond Ground, Ups 4305, at terminal stand 3, ready to push with information bravo" "pushback approved, Ups 4305" "Richmond Ground, Brickyard 2452, at terminal stand 2, ready to push with information bravo"]
```

- **skipped**: a person speaking into a real microphone: there is none here.

### Coordination: passed

- **passed**: two-stage handoff (fixture handoff_two_stage), failures, atomic combining and splitting, telephone, relief. `./atc/coord` (5 tests, 0.1 s)
- **passed**: the tower is asked about crossings by telephone. `./atc/engine TestPlayerTowerIsAskedAboutCrossings` (1 tests, 0.3 s)
- **passed**: a relief briefing in a session. `./atc/engine TestRelief` (1 tests, 0.3 s)

### Virtual pilots: passed

- **passed**: arrivals and departures work with nobody playing, with several seeds. `./atc/engine TestAirportRunsItself, TestManySeeds` (2 tests, 7.8 s)
- **passed**: requests follow the situation and are not repeated without end. `./atc/pilot TestRequestsFollowTheSituation` (1 tests, 0.2 s)
- **passed**: one frequency, one voice: queueing and blocked transmissions. `./atc/radio TestChannel` (1 tests, 0.2 s)

### World: passed

- **passed**: a late aircraft delays its next flight and is never in two places (fixture rotation_delay). `./atc/world TestFixtureRotationDelay` (1 tests, 0.2 s)
- **passed**: two weeks with rotations, crews, staffing and weather; no double booking. `./atc/world TestTwoWeeks` (1 tests, 1.8 s)
- **passed**: the bulletin only reports what happened; closures; people. `./atc/world TestBulletinComesFromEvents, TestClosedAirport, TestPeople` (3 tests, 0.3 s)

### Clock: passed

- **passed**: time away is capped and costs the player nothing (fixture offline_cap). `./atc/world TestFixtureOfflineCap` (1 tests, 0.2 s)
- **passed**: saving and the size of the steps make no difference to the world. `./atc/world TestStepsAndSavesMakeNoDifference` (1 tests, 0.5 s)
- **passed**: a resumed shift goes on exactly as it would have. `./atc/game TestCareer` (1 tests, 10.5 s)

### Training: passed

- **passed**: every lesson cites known procedures and its quiz can be solved; ladder, training and offers. `./atc/career` (4 tests, 0.1 s)
- **passed**: a practical check gives the qualification. `./atc/game TestCareer` (1 tests, 10.6 s)
- **passed**: suggestions for the next step can be followed for a whole shift. `./atc/engine TestAdviceCanBeFollowed` (1 tests, 4.5 s)

### Deviations: passed

- **passed**: mistakes are found with their evidence. `./atc/engine TestMistakesAreFoundNotHidden` (1 tests, 0.2 s)
- **passed**: assessment, cause, proportionate remedy, review and second review. `./atc/review` (6 tests, 0.3 s)
- **passed**: a case from the event to the second review in a career. `./atc/game TestCases` (1 tests, 9.7 s)

### Replay: passed

- **passed**: the same inputs give the same session (fixture replay_determinism). `./atc/engine TestFixtureReplayDeterminism` (1 tests, 0.4 s)
- **passed**: recording, timeline, scrubbing and seeking. `./atc/replay` (1 tests, 0.6 s)
- **passed**: seeking to a moment and checking a finished shift by command. `./atc/console TestShiftByCommands` (1 tests, 8.5 s)

### Procedure library: passed in part

- **passed**: search, source, version and verification mark; findings only cite known rules. `./atc/policy` (5 tests, 0.3 s)
- **skipped**: local vZDC procedures: the document could not be read here, and nothing was made up in its place.

### Observer: passed

- **passed**: an observer cannot change anything (fixture observer_read_only). `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox` (2 tests, 8.6 s)
- **passed**: VICE's server still works. `./server` (13 tests, 9.1 s)

### UI: passed in part

- **passed**: the displays' connection: only this computer and only with the token, live state, captions, suggestions, saving on the way out. `./atc/ui` (8 tests, 13.5 s)
- **passed**: each position worked in a real browser with nothing but the page's own buttons, until the pilot has read back and done it. `node scripts/ui_test.js delivery ground tower landing approach` (73.9 s)

```
ok   delivery   33 s  a clearance given, read back, confirmed, sent to ground; a typed call sent and an unclear one refused
ok   approach   37 s  heading, altitude and speed in one transmission, read back and flown
ok   ground     44 s  a pushback and a taxi clearance given and followed
ok   landing    51 s  a landing clearance given, read back and followed, then sent to ground
ok   tower      74 s  a takeoff clearance given, read back and followed
```

- **passed**: every page at several window sizes with nothing cut off; back; keyboard alone; focus; names for screen readers; contrast. `node scripts/ui_test.js pages` (33.2 s)

```
ok   pages      33 s  4 positions at 5 sizes, 11 pages at 2; back, keys, focus, names and contrast
```

- **skipped**: a person using a screen reader; browsers other than Chromium.

### Resilience: passed

- **passed**: a whole shift in a process that has no network at all. `unshare -rn dist/atc selftest` (8.3 s)
- **passed**: no language model, a late one or a malformed one: templates; only this computer may be asked. `./atc/llm` (2 tests, 0.6 s)
- **passed**: no weather on file: marked as made up. `./atc/game TestNoWeatherOnFile` (1 tests, 9.1 s)
- **passed**: no speech models: typing goes on. `./atc/voice TestNothingInstalled` (1 tests, 0.1 s)
- **passed**: newer saves are refused, older ones migrated after a backup, damage is reported. `./atc/store` (5 tests, 0.3 s)

### Performance: passed in part

- **passed**: about 25 and 100 aircraft: tick times, time from text to clearance, memory. `dist/atc bench 1200` (7.3 s)

```
aircraft    tick p50   tick p95   tick p99   tick max  x real time       text p50       text p95      heap
25           0.12 ms    0.21 ms    0.27 ms    1.73 ms         6937        0.03 ms        0.04 ms    941 MB
97           0.78 ms    1.72 ms    2.51 ms    3.19 ms         1170        0.05 ms        0.16 ms    944 MB

A tick is one simulated second; in real time there is one a second. The text time is from the typed line to the issued clearance.
```

- **passed**: drawing and frame times of the displays, everything worked at eight times the speed. `node scripts/ui_test.js frames` (37.3 s)

```
ok   frames     37 s  6 on radar, 6 on the ground; drawing p50 0.1 p95 0.2 ms; from frame to frame p50 16.7 p95 16.7 ms (without a graphics card)
```

- **skipped**: a computer with a graphics card.

### Licensing: passed

- **passed**: every module in the program is named in THIRD_PARTY_NOTICES.md, and data files match DATA_MANIFEST.json. `python3 scripts/check_notices.py` (0.4 s)

### Distribution: passed in part

- **passed**: the Linux package runs from another directory, without a network. `scripts/check_package.sh` (12.1 s)
- **skipped**: the Windows package on real Windows: there is none here. It was built here and run under Wine by hand (see below); .github/workflows/atc.yml runs it on Windows.

## Other checks

| Check | Command | Result |
|---|---|---|
| Everything, VICE's packages included | `go test ./...` | 61 packages passed, none failed |
| VICE as it came, before any change | `./build.sh` and `go test ./...` at the import | built in 7 min, all passed |
| Data races | `go test -race` on `atc/world`, `store`, `llm`, `voice`, `replay`, `radio`, and on the parts of `ui` and `engine` where a player acts | none found |
| VICE's data | `scripts/fetch_upstream_data.py --check` | 494 of 494 files match |
| VICE's scenarios repeat | `./vice -runsim "PCT/JRV - RIC South" -simseed 42` twice, and North | the same number of aircraft at the end, 78 and 86 |
| Same package twice | `scripts/package.sh` twice | identical hashes |
| No sockets | `strace -f -e trace=network dist/atc selftest` | no socket is opened |
| The displays' socket | the same with `dist/atc ui` | one listener, on 127.0.0.1; no connection is made. The browser test fails if a page asks for any other address |
| Windows program under Wine 9 | `atc.exe selftest`, then the same scripted shift on both systems | passed; the same digest as on Linux |
| The displays of the Windows program | `atc.exe ui` under Wine 9, a shift begun and worked in Chromium | worked, no errors in the browser |
| The browser test can fail | text made too dark on purpose | reported |

```
ok   start with no save and no network                 1.6 s
ok   work ground and delivery for 20 minutes           0.4 s
ok   save in the middle, close and resume              0.4 s
ok   finish and assess the shift                       0.0 s
ok   replay it and compare every event                 0.4 s
ok   run the world for a day                           0.1 s
the replay of S0001 is identical: 313 events, digest 755f6ce53fecc23b
the replay of S0001 is identical: 313 events, digest 755f6ce53fecc23b
```

(The last two lines are the replay check of the scripted shift, first under Wine and then on Linux.)

## Traffic without a player

40 shifts of two hours, each on another day and with its weather, everything worked by the AI controllers
(`ATC_STRESS=40 ATC_RATE=14 go test ./atc/viceair -run Stress -v`): 1000 departures, 1008 arrivals, 25 go-arounds. No finding on the runways or the surface. On radar
8 serious and 48 lesser losses of separation, all by the AI approach controller. With more traffic it does worse (8 shifts each):

| Arrivals and departures an hour, each | Departed | Arrived | Go-arounds | Serious | Lesser |
|---|---|---|---|---|---|
| 14 (40 shifts) | 1000 | 1008 | 25 | 8 | 48 |
| 20 | 277 | 242 | 14 | 5 | 33 |
| 28 | 379 | 225 | 16 | 10 | 129 |

## The displays at work

From the running program, each position worked through its own page. Controllers are green in the captions, pilots blue.

| | |
|---|---|
| Clearance delivery: a readback on the air | ![](docs/pictures/delivery.png) |
| Ground: a taxi route drawn before it is given | ![](docs/pictures/ground.png) |
| Tower: a departure rolling, an arrival on final | ![](docs/pictures/tower.png) |
| Approach: heading, altitude and speed read back; two handoffs from the centre | ![](docs/pictures/approach.png) |

## What was not tested

- The displays with people: nobody but their author's test programs has used them. Screen readers; browsers other than Chromium.
- A person's voice, a real microphone, background noise. The voice test uses synthetic speech, which the recognizer handles differently from people. Airline names are what it
  gets wrong most.
- Real Windows, and the workflow on GitHub.
- A real language model; a stand-in server gave good and bad answers.
- The time from the push-to-talk button to the pilot's voice as a whole. Its parts, 95% of the time: recognition about 1.0 s, understanding under 1 ms, synthesis about 2.5 s for the longest
  readbacks, on this machine without a graphics card. The brief's aim of 2 s in all is therefore met for recognition only. The game adds the pilot's own delay on purpose.

## Found and fixed on the way

- VICE's voices crash on Linux when built with a recent GCC, because two C++ libraries bring different versions of the same code. `scripts/fix-onnxruntime-symbols.sh`.
- The first package lacked data without which VICE's scenarios refuse to load; `scripts/check_package.sh` now runs the package itself.
- A flight whose airline's name was not recognized had to be called again and again, even if its whole number was understood.
- Using the displays showed what tests of the simulation alone had not: crews called "ready" again right after a takeoff clearance; a button could transmit over a pilot, and
  nobody heard either; "O'Hare" was refused as a destination; a typed clearance lost its departure procedure in the readback; and an aircraft leaving the ramp could come too close
  to one taxiing past. All have tests now.
