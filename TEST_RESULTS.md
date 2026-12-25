# Test results

Run on 2026-12-25 at commit `4212d9e`, in a cloud machine with 4 cores of an Intel Xeon at 2.30 GHz, 15 GB of memory, no graphics card, Ubuntu 24.04, Go 1.27.5
and GCC 13.3.0. Other machines give other times. "Skipped" means that nothing was run, not that it works.

The matrix is written by `dist/atcaccept`, after `CGO_ENABLED=0 go build -o dist/ ./cmd/atc ./cmd/viceserver ./cmd/atcaccept`, `scripts/build_speech.sh linux dist/atc-speech` and
`scripts/package.sh`. What measures time runs by itself. More logs are in `docs/measurements`.

## Acceptance matrix: 83 passed, 0 failed, 6 skipped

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


### Existing VICE: passed in part

- **passed**: VICE's own tests for the simulation, navigation, weather, scenarios, server and speech commands. `./sim ./nav ./wx ./scenario ./server ./speech/stt ./aviation/... ./traffic/...` (1247 tests, 1 skipped, 54.7 s)
- **passed**: VICE's scenario runner flies Richmond, landing south. `./vice -runsim "PCT/JRV - RIC South" -simseed 42` (25.5 s)
- **passed**: the same, north. `./vice -runsim "PCT/JRV - RIC North" -simseed 42` (14.7 s)
- **passed**: a server with a client attached over RPC (VICE's multiplayer), on this computer only. `dist/viceserver -smoketest 10s -port 0` (19.5 s)
- **skipped**: two people playing together through the graphical program: needs a display and people.

### World launch: passed

- **passed**: a new save in each mode, a shift, sign-off and reopening. `./atc/game TestModesAndRoles` (1 tests, 17.3 s)
- **passed**: lessons, a scheduled shift with a relief briefing, save and resume in the middle, sign-off, world and career updated. `./atc/game TestCareer` (1 tests, 14.9 s)
- **passed**: the same journey by typed commands, with the program closed in between. `./atc/console TestShiftByCommands` (1 tests, 8.3 s)
- **passed**: one career without a break: training, checks, shifts, a closed runway, saving and reopening, debriefing, exact replay, a week away. `./atc/game TestJourney` (1 tests, 21.8 s)

### Roles: passed

- **passed**: clearance, ground, tower and approach each have work to do. `./atc/game TestModesAndRoles` (1 tests, 17.2 s)
- **passed**: qualifications gate the positions, by mode. `./atc/policy TestQualificationGates` (1 tests, 0.2 s)
- **passed**: a player works approach on radar: handoffs, vectors, approach clearances. `./atc/viceair TestPlayerWorksRadar` (1 tests, 4.9 s)
- **passed**: a sandbox shift has no consequences. `./atc/game TestObserverAndSandbox` (1 tests, 5.5 s)
- **passed**: a sector of Washington Center is worked by itself, saved and resumed. `./atc/game TestSector` (1 tests, 5.0 s)
- **passed**: a controller-in-charge chooses the runways, combines positions and closes; others may not. `./atc/game TestInCharge` (1 tests, 6.5 s)
- **passed**: a second airport (Norfolk, tower and approach) that exists only as a file. `./atc/game TestSecondAirport` (1 tests, 9.3 s)

### Pilot: passed

- **passed**: crews differ in speed and in how fast they answer. `./atc/pilot TestCrewsDiffer` (1 tests, 0.2 s)
- **passed**: an impossible instruction is refused and a misheard one read back wrong. `./atc/pilot TestUnableAndMisheard` (1 tests, 0.2 s)
- **passed**: an unclear call changes no aircraft (fixture ambiguous_call). `./atc/radio ./atc/engine TestFixtureAmbiguousCall` (2 tests, 0.3 s)
- **passed**: a departure from clearance to takeoff. `./atc/engine TestPlayerWorksADeparture` (1 tests, 0.3 s)
- **passed**: weather ahead: asks, goes when it may, and by itself when nobody answers; minimum fuel and emergencies; answers to questions. `./atc/engine TestStormAhead, TestLowFuel, TestEmergency, TestQuestions` (4 tests, 0.3 s)
- **passed**: wrong altitudes: a bad readback is the controller's to catch, a right one flown wrong is the crew's deviation. `./atc/engine TestSlips` (1 tests, 0.5 s)

### Ground: passed

- **passed**: nobody enters a runway without permission (fixture hold_until_authorized). `./atc/engine TestFixtureHoldUntilAuthorized` (1 tests, 0.2 s)
- **passed**: holding short, occupancy, crossings, exits, closures and unique stands on the KRIC surface. `./atc/ground` (9 tests, 0.3 s)
- **passed**: the KRIC graph is connected and matches published runway data; damage is found. `./atc/facility` (3 tests, 0.3 s)
- **passed**: an arrival keeps its identity from the air to the stand. `./atc/engine TestPlayerLandsAnArrival` (1 tests, 0.3 s)

### Airborne: passed

- **passed**: two hours of KRIC traffic in VICE's flight model, from runway to centre and back. `./atc/viceair TestRichmond` (1 tests, 15.1 s)
- **passed**: transfers between approach and centre by a player. `./atc/viceair TestPlayerWorksRadar` (1 tests, 4.1 s)
- **passed**: turns, climbs, approaches and go-arounds in VICE's own tests. `./nav ./sim` (864 tests, 1 skipped, 4.6 s)
- **passed**: five shifts of two hours with nobody playing, with overflights and VFR traffic. `./atc/viceair TestStress` (1 tests, 19.9 s)

```

```


### Voice: passed in part

- **passed**: phraseology comes back as the same instruction however it is written or spoken. `./atc/radio TestPhraseologyRoundTrip` (1 tests, 0.2 s)
- **passed**: low confidence and unclear calls become questions. `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall` (3 tests, 0.2 s)
- **passed**: push-to-talk: press, release, cancel, timeout, no pile-up, audio wiped. `./atc/voice` (7 tests, 0.2 s)
- **passed**: a malformed answer from a language model changes nothing (fixture invalid_llm). `./atc/game ./atc/llm TestFixtureInvalidLLM, TestReword` (2 tests, 4.4 s)
- **passed**: 30 instructions spoken by VICE's synthesizer, recognized by VICE's recognizer and carried out. `./atc/voice/native TestSpokenShift` (1 tests, 105.8 s)

```
native_test.go:94: say again: "Brickyard 2452, runway 16, taxi via A, U1, hold short of runway 20" was heard as "BRICALA252, runway one six, taxi via Alpha, uniform one, hold short of runway two zero": nobody by that callsign
    native_test.go:94: say again: "Moxy 3928, readback correct, contact ground 121.9" was heard as "Foxtrot Niner Two Eight, readback correct, contact ground one two one point niner": nobody by that callsign
    native_test.go:127: 30 instructions spoken: 28 understood as meant, 2 to be repeated, 0 misunderstood
    native_test.go:128: from release to text: median 747ms, 95% 1.53s; synthesis: median 1.68s, 95% 3.954s
    native_test.go:129: heard from pilots: ["Richmond Ground, UPS 4305, at terminal stand 3, ready to push with information bravo" "UPS 4305, push approved" "Richmond Ground, Allegiant 1570, at terminal stand 1, ready to push with information bravo" "push approved, Allegiant 1570" "unable push, Allegiant 1570" "Richmond Ground, Allegiant 1570, at terminal stand 1, ready to push with information bravo" "Richmond Ground, Brickyard 2452, at terminal stand 2, ready to push with information bravo" "Richmond Ground, UPS 4305, ready to taxi"]
```

- **passed**: every word that is said has a pronunciation on file: airlines, procedures, places. `./atc/viceair TestEveryWordHasAPronunciation` (1 tests, 11.5 s)
- **passed**: from letting go of the key to the first sound of the answer. `./atc/voice/native TestLatency` (1 tests, 38.0 s)

```
latency_test.go:82:  0.55s text,  0.79s first sound,  1.34s release to sound: tower 121.1, American 2210
    latency_test.go:82:  0.66s text,  0.84s first sound,  1.50s release to sound: runway 16, cleared for takeoff, UPS 4305
    latency_test.go:82:  0.48s text,  0.68s first sound,  1.16s release to sound: left heading 270, Jetblue 612
    latency_test.go:82:  0.54s text,  0.83s first sound,  1.36s release to sound: down to 4,000, Southwest 318
    latency_test.go:82:  0.88s text,  0.76s first sound,  1.64s release to sound: runway 16, taxi via A, U1, hold short of runway 20, Skywest 5120
    latency_test.go:82:  1.25s text,  0.74s first sound,  1.98s release to sound: right heading 190, 2,000 until established, cleared ILS runway 16 approach, United 877
    latency_test.go:82:  0.73s text,  0.77s first sound,  1.50s release to sound: runway 16, cleared to land, Fedex 1402
    latency_test.go:86: release to text: median 660ms, longest 1.25s
    latency_test.go:86: text to first sound: median 770ms, longest 840ms
    latency_test.go:86: text to all of it: median 1.57s, longest 3.37s
    latency_test.go:86: release to first sound: median 1.5s, longest 1.98s
```

- **skipped**: a person speaking into a real microphone: there is none here.

### Coordination: passed

- **passed**: two-stage handoff (fixture handoff_two_stage), failures, atomic combining and splitting, telephone, relief. `./atc/coord` (6 tests, 0.2 s)
- **passed**: the tower is asked about crossings by telephone. `./atc/engine TestPlayerTowerIsAskedAboutCrossings` (1 tests, 0.2 s)
- **passed**: a relief briefing in a session. `./atc/engine TestRelief` (1 tests, 0.2 s)
- **passed**: positions that the roster has nobody for are combined when a shift begins. `./atc/game TestShortStaffed` (1 tests, 10.1 s)

### Virtual pilots: passed

- **passed**: arrivals and departures work with nobody playing, with several seeds. `./atc/engine TestAirportRunsItself, TestManySeeds` (2 tests, 8.2 s)
- **passed**: requests follow the situation and are not repeated without end. `./atc/pilot TestRequestsFollowTheSituation` (1 tests, 0.3 s)
- **passed**: one frequency, one voice: queueing and blocked transmissions. `./atc/radio TestChannel` (1 tests, 0.2 s)

### World: passed

- **passed**: a late aircraft delays its next flight and is never in two places (fixture rotation_delay). `./atc/world TestFixtureRotationDelay` (1 tests, 0.3 s)
- **passed**: two weeks with rotations, crews, staffing and weather; no double booking. `./atc/world TestTwoWeeks` (1 tests, 2.3 s)
- **passed**: the bulletin only reports what happened; closures; people. `./atc/world TestBulletinComesFromEvents, TestClosedAirport, TestPeople` (3 tests, 0.5 s)
- **passed**: twenty weeks: rest rules, vacancies filled, promotions, dispatch with alternates, closed events. `./atc/world TestSeason` (1 tests, 5.7 s)

### Clock: passed

- **passed**: time away is capped and costs the player nothing (fixture offline_cap). `./atc/world TestFixtureOfflineCap` (1 tests, 0.2 s)
- **passed**: saving and the size of the steps make no difference to the world. `./atc/world TestStepsAndSavesMakeNoDifference` (1 tests, 0.6 s)
- **passed**: a resumed shift goes on exactly as it would have. `./atc/game TestCareer` (1 tests, 13.3 s)

### Training: passed

- **passed**: every lesson cites known procedures and its quiz can be solved; ladder, training and offers. `./atc/career` (5 tests, 0.2 s)
- **passed**: a practical check gives the qualification. `./atc/game TestCareer` (1 tests, 13.5 s)
- **passed**: suggestions for the next step can be followed for a whole shift. `./atc/engine TestAdviceCanBeFollowed` (1 tests, 4.4 s)
- **passed**: twelve scenarios can be played, are judged and replay; a coach picks what the player is weak at. `./atc/game ./atc/career TestScenarios, TestScenariosAreComplete, TestCoach` (3 tests, 12.7 s)

### Deviations: passed

- **passed**: mistakes are found with their evidence. `./atc/engine TestMistakesAreFoundNotHidden` (1 tests, 0.3 s)
- **passed**: assessment, cause, proportionate remedy, review and second review. `./atc/review` (7 tests, 0.2 s)
- **passed**: a case from the event to the second review in a career. `./atc/game TestCases` (1 tests, 16.8 s)
- **passed**: an inquiry with radar track, recording and statements finds who did what. `./atc/game TestInquiryInGame` (1 tests, 4.2 s)
- **passed**: what an inquiry finds rests on the evidence. `./atc/review TestInquiry` (1 tests, 0.2 s)

### Replay: passed

- **passed**: the same inputs give the same session (fixture replay_determinism). `./atc/engine TestFixtureReplayDeterminism` (1 tests, 0.3 s)
- **passed**: recording, timeline, scrubbing and seeking. `./atc/replay` (1 tests, 0.5 s)
- **passed**: seeking to a moment and checking a finished shift by command. `./atc/console TestShiftByCommands` (1 tests, 6.6 s)

### Procedure library: passed in part

- **passed**: search, source, version and verification mark; findings only cite known rules. `./atc/policy` (6 tests, 0.2 s)
- **passed**: every rule has a dated publication, nothing unread is enforced, and an edition that is newer than the simulated date says so. `./atc/policy TestSources` (1 tests, 0.3 s)
- **skipped**: local vZDC procedures: the document could not be read here, and nothing was made up in its place.

### Observer: passed

- **passed**: an observer cannot change anything (fixture observer_read_only). `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox` (2 tests, 5.0 s)
- **passed**: VICE's server still works. `./server` (13 tests, 12.7 s)
- **passed**: an address for watching only: sees the displays, is refused everything that changes something. `./atc/ui TestObserver` (1 tests, 5.4 s)

### UI: passed in part

- **passed**: the displays' connection: only this computer and only with the token, live state, captions, suggestions, saving on the way out. `./atc/ui` (16 tests, 29.9 s)
- **passed**: each position worked in a real browser with nothing but the page's own buttons, until the pilot has read back and done it. `node scripts/ui_test.js delivery ground tower landing approach center` (402.8 s)

```
ok   delivery   50 s  a clearance given, read back aloud, confirmed, sent to ground; a call to nobody refused. 2 calls spoken, 0 to be repeated; from letting go to understood: median 1.8 s, worst 1.8 s
ok   ground     44 s  a pushback and a taxi clearance spoken and followed. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.9 s, worst 0.9 s
ok   tower     113 s  a takeoff clearance spoken, read back and followed; a call made on the telephone. 6 calls spoken, 0 to be repeated; from letting go to understood: median 0.9 s, worst 1.1 s
ok   landing   119 s  a landing clearance spoken, read back and followed, then sent to ground. 2 calls spoken, 0 to be repeated; from letting go to understood: median 1.0 s, worst 1.0 s
ok   approach   30 s  heading, altitude and speed spoken, read back and flown. 3 calls spoken, 0 to be repeated; from letting go to understood: median 0.8 s, worst 0.8 s
ok   center     47 s  a sector of Washington Center worked by itself; heading and altitude spoken and flown. 3 calls spoken, 1 to be repeated; from letting go to understood: median 0.9 s, worst 1.0 s
```

- **passed**: every page at several window sizes with nothing cut off; back; keyboard alone; focus; names for screen readers; contrast. `node scripts/ui_test.js pages` (31.2 s)

```
ok   pages      31 s  4 positions at 5 sizes, 11 pages at 2; back, keys, focus, names and contrast
```

- **skipped**: a person using a screen reader; browsers other than Chromium.

### Interface for a frontend: passed

- **passed**: versions, codes for refusals, a contract that matches the program, sample data that fits it. `./atc/ui TestContract, TestSamples` (2 tests, 4.5 s)
- **passed**: events arrive once and in order, go on after a break, and give nothing away. `./atc/ui TestEvents` (1 tests, 3.9 s)
- **passed**: explanations in words without a language model. `./atc/ui ./atc/game TestTell, TestJourney` (2 tests, 21.6 s)

### Resilience: passed

- **passed**: a whole shift in a process that has no network at all. `unshare -rn dist/atc selftest` (10.3 s)
- **passed**: no language model, a late one or a malformed one: templates; only this computer may be asked. `./atc/llm` (2 tests, 0.6 s)
- **passed**: no weather on file: marked as made up. `./atc/game TestNoWeatherOnFile` (1 tests, 5.6 s)
- **passed**: no speech models: typing goes on. `./atc/voice TestNothingInstalled` (1 tests, 0.2 s)
- **passed**: newer saves are refused, older ones migrated after a backup, damage is reported. `./atc/store` (5 tests, 0.4 s)

### Performance: passed in part

- **passed**: about 25 and 100 aircraft: tick times, time from text to clearance, memory. `dist/atc bench 1200` (10.9 s)

```
aircraft    tick p50   tick p95   tick p99   tick max  x real time       text p50       text p95      heap
46           0.39 ms    0.81 ms    4.35 ms   13.84 ms         1907        0.06 ms        0.10 ms    118 MB
60           0.71 ms    1.46 ms    5.16 ms   19.44 ms         1139        0.09 ms        0.16 ms    119 MB
136          1.72 ms    3.68 ms    6.00 ms   10.38 ms          501        0.12 ms        0.22 ms    122 MB

A tick is one simulated second; in real time there is one a second. The text time is from the typed line to the issued clearance.

The world of 34 airports for 30 days: 59 ms a day; a quarter of an hour of it: p95 1.15 ms, max 6.69 ms; heap 138 MB, 11 MB more than before
Garbage collection: 31 runs, 7.6 ms of pauses in all, the longest of the last 256 1.01 ms
On 4 processors, linux/amd64
```

- **passed**: drawing and frame times of the displays, everything worked at eight times the speed. `node scripts/ui_test.js frames` (34.5 s)

```
ok   frames     34 s  26 on radar, 5 on the ground; drawing p50 0.2 p95 0.3 ms; from frame to frame p50 16.7 p95 16.7 ms (without a graphics card)
```

- **passed**: less than 400 MB with a shift going on. `./atc/game TestMemory` (1 tests, 3.8 s)
- **skipped**: a computer with a graphics card.

### Licensing: passed

- **passed**: every module in the program is named in THIRD_PARTY_NOTICES.md, and data files match DATA_MANIFEST.json. `python3 scripts/check_notices.py` (0.5 s)

### Distribution: passed in part

- **passed**: the Linux package runs from another directory, without a network. `scripts/check_package.sh` (22.0 s)
- **skipped**: the Windows package on real Windows: there is none here. It was built here and run under Wine by hand (see below); .github/workflows/atc.yml runs it on Windows.

## Traffic without a player

`ATC_STRESS=24 ATC_RATE=14 go test ./atc/viceair -run Stress -v`, two hours a shift, each on another day with its weather, everything worked by the AI controllers:

| Asked for, an hour each way | Shifts | Departed | Landed | Go-arounds | Serious losses of separation | Lesser |
|---|---|---|---|---|---|---|
| 14, the usual | 24 | 594 | 634 | 1 | 0 | 1 |
| 20 | 8 | 273 | 256 | 4 | 0 | 1 |
| 28, about twice what one landing runway takes here | 8 | 305 | 253 | 3 | 1 | 3 |

## Other checks

| Check | Result |
|---|---|
| Data races: `go test -race` on world, store, llm, voice, replay, radio, ui | none found |
| VICE's data against its hashes | 494 of 494 files |
| `strace` of a whole self-test on Linux | no socket opened |
| Windows program under Wine 9: `selftest`, `bench` | passed |
| Windows program under Wine 9: speaking at ground and approach, through the browser | 5 calls, all understood, 1.2 to 1.4 s until they were |

## The displays at work

| | |
|---|---|
| Clearance delivery | ![](docs/pictures/delivery.png) |
| Ground | ![](docs/pictures/ground.png) |
| Tower | ![](docs/pictures/tower.png) |
| Approach | ![](docs/pictures/approach.png) |
| Washington Center, sector 32 | ![](docs/pictures/center.png) |

## Found and fixed on the way

- VICE's voices crash on Linux when built with a recent GCC, because two C++ libraries bring different versions of the same code. `scripts/fix-onnxruntime-symbols.sh`.
- The first package lacked data without which VICE's scenarios refuse to load; `scripts/check_package.sh` now runs the package itself.
- A flight whose airline's name was not recognized had to be called again and again, even if its whole number was understood.
- Using the displays showed what tests of the simulation alone had not: crews called "ready" again right after a takeoff clearance; a button could transmit over a pilot, and
  nobody heard either; "O'Hare" was refused as a destination; a typed clearance lost its departure procedure in the readback; and an aircraft leaving the ramp could come too close
  to one taxiing past. All have tests now.
