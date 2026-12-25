# Test results

The results of alpha 2A, the new interface, are in section 5 of [ALPHA2A_UI_REPORT.md](ALPHA2A_UI_REPORT.md). What follows is from alpha 1.

Two parts. First what was run again on the released program (commit `a397c41`), then the full acceptance run on the commit before it (`1024a59`), with its one failure as it was.
Between the two a few lines changed in `atc/radio/parse.go` and `atc/radio/tidy.go`, and their tests. The full run was not repeated.

## Run again on `a397c41`

`TestCorpus`, which had failed:

```
    corpus_test.go:262: routine  113 right,  3 asked again, 0 wrong; release to text p50 160ms, p95 410ms, p99 560ms
    corpus_test.go:262: noise      4 right,  6 asked again, 0 wrong; release to text p50 310ms, p95 550ms, p99 550ms
    corpus_test.go:262: quiet     10 right,  0 asked again, 0 wrong; release to text p50 150ms, p95 370ms, p99 370ms
    corpus_test.go:262: cut off    2 right,  8 asked again, 0 wrong; release to text p50 290ms, p95 340ms, p99 340ms
    corpus_test.go:262: hum       10 right,  0 asked again, 0 wrong; release to text p50 170ms, p95 260ms, p99 260ms
    corpus_test.go:265: memory: 31 MB before, 690 MB more to listen, 2595 MB in all
--- PASS: TestCorpus (260.59s)
```

`CGO_ENABLED=0 go test ./atc/...`:

```
ok  	github.com/mmp/vice/atc/career	(cached)
ok  	github.com/mmp/vice/atc/console	8.521s
ok  	github.com/mmp/vice/atc/coord	(cached)
ok  	github.com/mmp/vice/atc/engine	32.181s
ok  	github.com/mmp/vice/atc/event	(cached)
ok  	github.com/mmp/vice/atc/facility	0.267s
ok  	github.com/mmp/vice/atc/game	107.845s
ok  	github.com/mmp/vice/atc/ground	2.847s
ok  	github.com/mmp/vice/atc/llm	(cached)
ok  	github.com/mmp/vice/atc/models	0.027s
ok  	github.com/mmp/vice/atc/pilot	(cached)
ok  	github.com/mmp/vice/atc/policy	0.015s
ok  	github.com/mmp/vice/atc/radio	(cached)
ok  	github.com/mmp/vice/atc/replay	0.326s
ok  	github.com/mmp/vice/atc/review	(cached)
ok  	github.com/mmp/vice/atc/store	(cached)
ok  	github.com/mmp/vice/atc/ui	39.436s
ok  	github.com/mmp/vice/atc/viceair	104.172s
ok  	github.com/mmp/vice/atc/voice	0.118s
ok  	github.com/mmp/vice/atc/world	11.166s
```

All three passed on the packages: `scripts/check_package.sh`, `scripts/check_windows_package.sh` and `scripts/check_source.sh`.

## The full acceptance run

Commit 1024a59bcbc802ed0f580aed0e11d4e4af9a2bbb, 2026-12-25 16:54 UTC. Intel(R) Xeon(R) Processor @ 2.30GHz, 4 processors, 16473148 kB of memory, no graphics card. go version go1.27.5 linux/amd64; Linux 6.18.44-fc-v5705.

- speech recognition: NVIDIA Parakeet TDT 0.6B v2: installed, archive sha256 624433efdbb37737d72289eb1fe3e192c0adbb7b4a66dab2df99025bd96f887a
- voices: Kokoro 82M v1.0: installed, archive sha256 60703707bc05ccd48d60e1eb723f38b07d6e474795a0b6a588d7220400e0f7a4
- speech recognition to fall back on: OpenAI Whisper base.en: installed, archive sha256 475bc7052ce299c007f6d5d5407ba8601f819a2867f6eecee510ed17df581542

| Area | Result |
|---|---|
| Existing VICE | passed in part |
| World launch | passed |
| Roles | passed |
| Pilot | passed |
| Ground | passed |
| Airborne | passed |
| Voice | FAILED |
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

| Number | Result | Checked by |
|---|---|---|
| B01 | passed | `scripts/check_source.sh` |
| B02 | passed | `./atc/game TestModesAndRoles` |
| D01 | passed | `./atc/models ./atc/ui TestGet, TestGetSpeech`; `python3 scripts/check_notices.py`; `scripts/check_package.sh`; `scripts/check_windows_package.sh` |
| L01 | passed | `./atc/game ./atc/llm TestFixtureInvalidLLM, TestReword`; `unshare -rn dist/atc selftest`; `./atc/llm` |
| L02 | passed | `./atc/world TestBulletinComesFromEvents, TestClosedAirport, TestPeople`; `./atc/ui ./atc/llm TestTell, TestReword` |
| P01 | passed | `./atc/engine TestSuccessiveDepartures`; `./atc/policy TestSources`; `./atc/policy TestRegistry, TestRegistryIsHonest, TestWakeByDate` |
| P02 | passed | `./atc/policy TestQualificationGates`; `./atc/engine TestReleases`; `node scripts/ui_test.js releases` |
| S01 | passed | `./atc/engine TestPlayerLandsAnArrival`; `./atc/viceair TestRichmond` |
| S02 | passed | `./atc/coord`; `./atc/viceair ./atc/coord TestSplitSectors, TestHandoffsThatFail`; `./atc/viceair TestPointOut` |
| S03 | passed | `./atc/game TestInCharge`; `./atc/viceair ./atc/engine ./atc/coord TestCombineAndSplit, TestStaffing, TestReconfigureIsAtomic` |
| S04 | passed | `./atc/viceair TestStress`; `./atc/viceair TestStress` |
| S05 | passed | `./atc/ground`; `./atc/ground TestRamps` |
| S06 | passed | `./atc/engine TestStormAhead, TestLowFuel, TestEmergency, TestQuestions`; `./atc/ground`; `./atc/engine TestPlayerTowerIsAskedAboutCrossings` |
| S07 | passed | `./atc/engine TestSlips`; `./atc/viceair TestCrewsMishearAI` |
| S08 | passed | `./atc/world TestFixtureRotationDelay`; `./atc/game TestMonth`; `./atc/world TestHistory`; `./atc/world TestFixtureOfflineCap` |
| S09 | passed | `./atc/game TestCases`; `./atc/game TestInquiryInGame`; `./atc/engine TestFixtureReplayDeterminism`; `./atc/policy TestRegistry, TestRegistryIsHonest, TestWakeByDate` |
| U01 | passed | `./atc/game TestModesAndRoles`; `node scripts/ui_test.js delivery ground tower landing approach center` |
| U02 | passed | `node scripts/ui_test.js windows`; `node scripts/ui_test.js dense` |
| U03 | passed | `node scripts/ui_test.js pages` |
| U04 | passed | `node scripts/ui_test.js windows` |
| U05 | passed | `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox`; `./atc/ui TestObserver`; `./atc/ui TestContract, TestSamples`; `./atc/ui TestEvents`; `unshare -rn dist/atc selftest` |
| V01 | FAILED | `./atc/radio ./atc/engine TestFixtureAmbiguousCall`; `./atc/radio TestPhraseologyRoundTrip`; `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall`; `./atc/voice/native TestCorpus` |
| V02 | FAILED | `./atc/voice/native TestSpokenShift`; `./atc/voice/native TestCorpus` |
| V03 | passed | `./atc/voice ./atc/ui TestNothingInstalled, TestSlowRecognition, TestVoicesFail, TestRecognizerFails`; `./atc/models ./atc/ui TestGet, TestGetSpeech`; `python3 scripts/check_notices.py` |
| V04 | passed | `./atc/voice TestSpeaker, TestTones` |
| V05 | passed | `./atc/voice/native TestLatencyMany` |
| V06 | passed | `./atc/voice`; `./atc/ui ./atc/engine TestKeyTakesTheFrequency, TestTelephoneKeyHeld, TestKeyHeldKeepsCall, TestWaitForAGap`; `node scripts/ui_test.js delivery ground tower landing approach center` |
| V07 | passed | `./atc/viceair TestEveryWordHasAPronunciation` |

### Existing VICE: passed in part

- **passed**: VICE's own tests for the simulation, navigation, weather, scenarios, server and speech commands. `./sim ./nav ./wx ./scenario ./server ./speech/stt ./aviation/... ./traffic/...` (1247 tests, 1 skipped, 56.0 s)
- **passed**: VICE's scenario runner flies Richmond, landing south. `./vice -runsim "PCT/JRV - RIC South" -simseed 42` (11.2 s)
- **passed**: the same, north. `./vice -runsim "PCT/JRV - RIC North" -simseed 42` (12.1 s)
- **passed**: a server with a client attached over RPC (VICE's multiplayer), on this computer only. `dist/viceserver -smoketest 10s -port 0` (20.2 s)
- **skipped**: two people playing together through the graphical program: needs a display and people.

### World launch: passed

- **passed**: a new save in each mode, a shift, sign-off and reopening. `./atc/game TestModesAndRoles` (1 tests, 17.5 s)
- **passed**: lessons, a scheduled shift with a relief briefing, save and resume in the middle, sign-off, world and career updated. `./atc/game TestCareer` (1 tests, 15.2 s)
- **passed**: the same journey by typed commands, with the program closed in between. `./atc/console TestShiftByCommands` (1 tests, 8.0 s)
- **passed**: one career without a break: training, checks, shifts, a closed runway, saving and reopening, debriefing, exact replay, a week away. `./atc/game TestJourney` (1 tests, 25.1 s)

### Roles: passed

- **passed**: clearance, ground, tower and approach each have work to do. `./atc/game TestModesAndRoles` (1 tests, 19.5 s)
- **passed**: qualifications gate the positions, by mode. `./atc/policy TestQualificationGates` (1 tests, 0.3 s)
- **passed**: a player works approach on radar: handoffs, vectors, approach clearances. `./atc/viceair TestPlayerWorksRadar` (1 tests, 4.6 s)
- **passed**: a sandbox shift has no consequences. `./atc/game TestObserverAndSandbox` (1 tests, 6.3 s)
- **passed**: a sector of Washington Center is worked by itself, saved and resumed. `./atc/game TestSector` (1 tests, 5.8 s)
- **passed**: a controller-in-charge chooses the runways, combines positions and closes; others may not. `./atc/game TestInCharge` (1 tests, 7.2 s)
- **passed**: a second airport (Norfolk, tower and approach) that exists only as a file. `./atc/game TestSecondAirport` (1 tests, 11.0 s)

### Pilot: passed

- **passed**: crews differ in speed and in how fast they answer. `./atc/pilot TestCrewsDiffer` (1 tests, 0.2 s)
- **passed**: an impossible instruction is refused and a misheard one read back wrong. `./atc/pilot TestUnableAndMisheard` (1 tests, 0.3 s)
- **passed**: an unclear call changes no aircraft (fixture ambiguous_call). `./atc/radio ./atc/engine TestFixtureAmbiguousCall` (2 tests, 0.4 s)
- **passed**: a departure from clearance to takeoff. `./atc/engine TestPlayerWorksADeparture` (1 tests, 0.4 s)
- **passed**: weather ahead: asks, goes when it may, and by itself when nobody answers; minimum fuel and emergencies; answers to questions. `./atc/engine TestStormAhead, TestLowFuel, TestEmergency, TestQuestions` (4 tests, 0.5 s)
- **passed**: wrong altitudes: a bad readback is the controller's to catch, a right one flown wrong is the crew's deviation. `./atc/engine TestSlips` (1 tests, 0.5 s)

### Ground: passed

- **passed**: nobody enters a runway without permission (fixture hold_until_authorized). `./atc/engine TestFixtureHoldUntilAuthorized` (1 tests, 0.3 s)
- **passed**: holding short, occupancy, crossings, exits, closures and unique stands on the KRIC surface. `./atc/ground` (10 tests, 2.5 s)
- **passed**: the KRIC graph is connected and matches published runway data; damage is found. `./atc/facility` (5 tests, 0.3 s)
- **passed**: an arrival keeps its identity from the air to the stand. `./atc/engine TestPlayerLandsAnArrival` (1 tests, 0.3 s)
- **passed**: aircraft on the ramps wait, pass and are led around each other, a hundred times over. `./atc/ground TestRamps` (1 tests, 2.4 s)

### Airborne: passed

- **passed**: two hours of KRIC traffic in VICE's flight model, from runway to centre and back. `./atc/viceair TestRichmond` (1 tests, 15.8 s)
- **passed**: transfers between approach and centre by a player. `./atc/viceair TestPlayerWorksRadar` (1 tests, 4.5 s)
- **passed**: turns, climbs, approaches and go-arounds in VICE's own tests. `./nav ./sim` (864 tests, 1 skipped, 5.2 s)
- **passed**: 24 ordinary shifts of two hours with nobody playing, with overflights and VFR traffic: no serious loss. `./atc/viceair TestStress` (1 tests, 166.9 s)

```

```

- **passed**: the same eight times at twice the traffic. `./atc/viceair TestStress` (1 tests, 59.3 s)

```

```

- **passed**: the exception for successive departures on parting courses, and nothing beyond it. `./atc/engine TestSuccessiveDepartures` (1 tests, 0.3 s)

### Voice: FAILED

- **passed**: phraseology comes back as the same instruction however it is written or spoken. `./atc/radio TestPhraseologyRoundTrip` (1 tests, 0.3 s)
- **passed**: low confidence and unclear calls become questions. `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall` (3 tests, 0.3 s)
- **passed**: push-to-talk: press, release, cancel, timeout, no pile-up, audio wiped. `./atc/voice` (9 tests, 0.4 s)
- **passed**: a malformed answer from a language model changes nothing (fixture invalid_llm). `./atc/game ./atc/llm TestFixtureInvalidLLM, TestReword` (2 tests, 5.1 s)
- **passed**: 30 instructions spoken by a synthetic voice, recognized and carried out. `./atc/voice/native TestSpokenShift` (1 tests, 115.5 s)

```
native_test.go:95: say again: "Delta 3692, wind 230 at 3, runway 20, cleared to land" was heard as "Delta 369 at 2, Wind 230 at 3, Runway 20, cleared to land.": not sure who was called
    native_test.go:95: say again: "Moxy 3928, cleared to Harry Reid International airport, KALLI7 departure, then as filed, maintain 5000, departure frequency 126.75, squawk 1526" was heard as "Oxy 39028, cleared to Harry Reed International Airport, Cali 7 Departure, then as filed, maintained 5000, departure frequency 126.75, squawk 1526.": squawk code not heard
    native_test.go:128: 30 instructions spoken: 28 understood as meant, 2 to be repeated, 0 misunderstood
    native_test.go:129: from release to text: median 379ms, 95% 834ms; synthesis: median 2.368s, 95% 5.058s
    native_test.go:130: heard from pilots: ["Richmond Ground, UPS 4305, at terminal stand 3, ready to push with information bravo" "push approved, UPS 4305" "Richmond Ground, Allegiant 1570, at terminal stand 1, ready to push with information bravo" "UPS 4305, uh, runway 16, taxi via A, U1, hold short of runway 20" "pushback approved, Brickyard 2452" "Allegiant 1570, pushback approved" "unable push, Allegiant 1570" "Richmond Ground, Brickyard 2452, at terminal stand 2, ready to push with information bravo" "Richmond Ground, UPS 4305, ready to taxi" "Richmond Ground, Allegiant 1570, just checking on our push"]
```

- **passed**: every word that is said has a pronunciation on file: airlines, procedures, places. `./atc/viceair TestEveryWordHasAPronunciation` (1 tests, 14.0 s)
- **passed**: from letting go of the key to the first and the last sound of the answer: cold, 100 ordinary calls, 15 long ones, 15 with half of the computer busy. `./atc/voice/native TestLatencyMany` (1 tests, 524.8 s)

```
latency_test.go:148: cold: 6.3 s from nothing loaded to the first sound, of which the call took 0.74 s
    latency_test.go:186: ordinary, 100 calls, seconds from letting go: recognized p50 0.17 p95 0.21 p99 0.26; first sound p50 0.95 p95 1.06 p99 1.09; last sound p50 1.61 p95 1.84 p99 1.93; synthesis takes 0.58 of the time it plays
    latency_test.go:186: long clearances, 15 calls, seconds from letting go: recognized p50 0.42 p95 0.45 p99 0.48; first sound p50 1.04 p95 1.09 p99 1.19; last sound p50 4.98 p95 5.31 p99 5.61; synthesis takes 0.57 of the time it plays
    latency_test.go:186: with two cores busy, 15 calls, seconds from letting go: recognized p50 0.35 p95 0.42 p99 0.48; first sound p50 1.77 p95 2.11 p99 2.13; last sound p50 3.21 p95 3.52 p99 3.63; synthesis takes 1.20 of the time it plays
    latency_test.go:212: VmHWM: 2506988 kB
    latency_test.go:212: VmRSS: 2502364 kB
    latency_test.go:216: 4 processors, linux/amd64; no graphics card is used
```

- **failed**: more than 100 ordinary and 40 hard calls (noise, hum, quiet, cut off): right, asked again or wrong. `./atc/voice/native TestCorpus` (0 tests, 1 failed, 273.2 s)

```
corpus_test.go:106: recognizer sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8
    corpus_test.go:183: routine: say again: "Moxy 595, runway 16, taxi via C, C, hold short of runway 34" was heard as "Boxy 59 or 5, runway 16, taxi via Charlie Charlie, old short of runway 34." (0.95; before "Boxy 59 or 5, Runway 16, Taxi via Charlie Charlie, old short of runway 34."): not understood: old short
    corpus_test.go:183: routine: say again: "Brickyard 3865, climb and maintain 14,000" was heard as "Procured 3 at 65. Climb and maintain 14000." (0.95; before "Precared 3 at 65. Climb and maintain 14000."): nobody by that callsign
    corpus_test.go:183: cut off: say again: "Brickyard 2742, runway 20, cleared for takeoff" was heard as "Brickyard 2742, runway 20." (0.95; before "Brickyard 2742, runway 20"): runway 20, and then what?
    corpus_test.go:183: cut off: say again: "Delta 3317, runway 16, cleared for takeoff" was heard as "Delta 3317, runway 16, clear." (0.95; before "Delta 3317, runway 16, clear."): runway 16, and then what?
    corpus_test.go:183: noise: say again: "Endeavor 1587, cross runway 2" was heard as "Devil 1587, cross-windway two." (0.95; before "Devil 1587, Crossroad U2."): runway number not heard
    corpus_test.go:183: cut off: say again: "Delta 3016, runway 20, line up and wait" was heard as "Delta 3016, runway 20." (0.95; before "Delta 3016 runway 2-0."): runway 20, and then what?
    corpus_test.go:183: noise: say again: "Brickyard 2742, continue taxi" was heard as "Brickyard 2742 continue cases." (0.95; before "Rickyard 2742 continued cash."): continue what?
    corpus_test.go:183: cut off: say again: "Endeavor 1587, pushback approved" was heard as "Endeavour 1587 pushback" (0.95; before "Endeavour 1587 pushback"): no instruction recognized
    corpus_test.go:188: noise: WRONG: "Brickyard 3150, runway 16, cleared for takeoff" was heard as "Record 3150, runway 16, cleared for kickoff.": {Status:ok Callsign:RPA3150 Orders:[{Kind:clear_ifr Runway: At: Via:[] HoldShort:[] Cross:[] Dest:for kickoff Altitude:0 Squawk: Frequency: Position: Heading:0 Procedure: Text: Wind: Traffic: Sequence:0 Correction:false}] Confidence:0.6174999999999999 Reason: Candidates:[] Rest:runway 1 6 cleared for kickoff}
    corpus_test.go:183: noise: say again: "Spirit Wings 4978, runway 16, taxi via U, U, hold short of runway 16" was heard as "Spirit Wings 49 or 78, Runway 16, Taxi Believe Uniform Uniform, holds short of Runway 16." (0.50; before "Spirit Wings 4978, Runway 16, Taxi Barry Uniform Uniform, holds short of runway 16."): not sure who was called
    corpus_test.go:183: cut off: say again: "Spirit Wings 4978, runway 16, cleared for takeoff" was heard as "Spirit Wings 49078 Runway 16" (0.95; before "Spirit Wings 49078 Runway 16"): runway 16, and then what?
    corpus_test.go:183: cut off: say again: "Delta 3016, cross runway 16" was heard as "Delta 3016, cross runway." (0.95; before "Delta 3016, cross runway."): runway number not heard
    corpus_test.go:183: cut off: say again: "Endeavor 1587, runway 16, cleared for takeoff" was heard as "Endeavour 1587, runway 16, clear" (0.95; before "Endeavour 1587, runway 16, clear."): runway 16, and then what?
    corpus_test.go:183: cut off: say again: "Brickyard 2742, runway 20, line up and wait" was heard as "Rickyard 2742, runway 20." (0.95; before "Rickyard 2742, runway 2-0."): runway 20, and then what?
    corpus_test.go:262: routine  114 right,  2 asked again, 0 wrong; release to text p50 180ms, p95 290ms, p99 580ms
    corpus_test.go:262: noise      6 right,  3 asked again, 1 wrong; release to text p50 160ms, p95 540ms, p99 540ms
    corpus_test.go:262: quiet     10 right,  0 asked again, 0 wrong; release to text p50 160ms, p95 280ms, p99 280ms
    corpus_test.go:262: cut off    2 right,  8 asked again, 0 wrong; release to text p50 320ms, p95 370ms, p99 370ms
    corpus_test.go:262: hum       10 right,  0 asked again, 0 wrong; release to text p50 180ms, p95 290ms, p99 290ms
    corpus_test.go:265: memory: 30 MB before, 691 MB more to listen, 2565 MB in all
--- FAIL: TestCorpus (270.75s)
FAIL
FAIL	github.com/mmp/vice/atc/voice/native	270.829s
```

- **passed**: a recognizer or a synthesizer that is missing, late or crashes: captions, "say again", and the simulation goes on. `./atc/voice ./atc/ui TestNothingInstalled, TestSlowRecognition, TestVoicesFail, TestRecognizerFails` (4 tests, 4.4 s)
- **passed**: voices are the same for the same person, differ between people, and follow the situation. `./atc/voice TestSpeaker, TestTones` (2 tests, 0.3 s)
- **passed**: what a key held down does to the frequency and to the telephone; crews and colleagues try again. `./atc/ui ./atc/engine TestKeyTakesTheFrequency, TestTelephoneKeyHeld, TestKeyHeldKeepsCall, TestWaitForAGap` (3 tests, 6.4 s)
- **passed**: getting the models: a line that breaks, a damaged file, stopped and gone on with, an odd folder; license and hash of each. `./atc/models ./atc/ui TestGet, TestGetSpeech` (2 tests, 1.4 s)
- **skipped**: a person speaking into a real microphone: there is none here.
- **skipped**: how natural the voices sound to a person: nobody has listened to them blind.

### Coordination: passed

- **passed**: two-stage handoff (fixture handoff_two_stage), failures, atomic combining and splitting, telephone, relief. `./atc/coord` (6 tests, 0.3 s)
- **passed**: the tower is asked about crossings by telephone. `./atc/engine TestPlayerTowerIsAskedAboutCrossings` (1 tests, 0.4 s)
- **passed**: a relief briefing in a session. `./atc/engine TestRelief` (1 tests, 0.3 s)
- **passed**: positions that the roster has nobody for are combined when a shift begins. `./atc/game TestShortStaffed` (1 tests, 9.7 s)
- **passed**: two sectors, two controllers: offered, accepted, told to change, called; a transfer that is out of date is refused. `./atc/viceair ./atc/coord TestSplitSectors, TestHandoffsThatFail` (2 tests, 20.4 s)
- **passed**: a point out: the aircraft passes through and stays with who has it. `./atc/viceair TestPointOut` (1 tests, 9.8 s)
- **passed**: sectors combined and split while they are worked, by a person and as a suggestion; a wrong change changes nothing; replayed. `./atc/viceair ./atc/engine ./atc/coord TestCombineAndSplit, TestStaffing, TestReconfigureIsAtomic` (3 tests, 11.3 s)

### Virtual pilots: passed

- **passed**: arrivals and departures work with nobody playing, with several seeds. `./atc/engine TestAirportRunsItself, TestManySeeds` (2 tests, 14.3 s)
- **passed**: requests follow the situation and are not repeated without end. `./atc/pilot TestRequestsFollowTheSituation` (1 tests, 0.4 s)
- **passed**: one frequency, one voice: queueing and blocked transmissions. `./atc/radio TestChannel` (1 tests, 0.4 s)
- **passed**: AI controllers are misheard too, and correct it; a recognizer that fails is not a mistake of the crew. `./atc/viceair TestCrewsMishearAI` (1 tests, 8.3 s)

### World: passed

- **passed**: a late aircraft delays its next flight and is never in two places (fixture rotation_delay). `./atc/world TestFixtureRotationDelay` (1 tests, 0.3 s)
- **passed**: two weeks with rotations, crews, staffing and weather; no double booking. `./atc/world TestTwoWeeks` (1 tests, 2.4 s)
- **passed**: the bulletin only reports what happened; closures; people. `./atc/world TestBulletinComesFromEvents, TestClosedAirport, TestPeople` (3 tests, 0.5 s)
- **passed**: twenty weeks: rest rules, vacancies filled, promotions, dispatch with alternates, closed events. `./atc/world TestSeason` (1 tests, 6.5 s)
- **passed**: thirty days of 34 airports, saved in the middle: late aircraft make later flights late, every delay has a cause. `./atc/game TestMonth` (1 tests, 5.8 s)

```
month_test.go:86: 34 airports, 14156 flights arrived, 8 cancelled, 2183 late, 915 of them because their aircraft came late and 0 without a cause on record, 16 people on duty; 2.2 s
```

- **passed**: the public on-time records are read and weigh the traffic; made-up records stand in for them here. `./atc/world TestHistory` (1 tests, 0.3 s)

### Clock: passed

- **passed**: time away is capped and costs the player nothing (fixture offline_cap). `./atc/world TestFixtureOfflineCap` (1 tests, 0.3 s)
- **passed**: saving and the size of the steps make no difference to the world. `./atc/world TestStepsAndSavesMakeNoDifference` (1 tests, 0.8 s)
- **passed**: a resumed shift goes on exactly as it would have. `./atc/game TestCareer` (1 tests, 15.1 s)

### Training: passed

- **passed**: every lesson cites known procedures and its quiz can be solved; ladder, training and offers. `./atc/career` (5 tests, 0.3 s)
- **passed**: a practical check gives the qualification. `./atc/game TestCareer` (1 tests, 14.9 s)
- **passed**: suggestions for the next step can be followed for a whole shift. `./atc/engine TestAdviceCanBeFollowed` (1 tests, 5.2 s)
- **passed**: twelve scenarios can be played, are judged and replay; a coach picks what the player is weak at. `./atc/game ./atc/career TestScenarios, TestScenariosAreComplete, TestCoach` (3 tests, 14.3 s)

### Deviations: passed

- **passed**: mistakes are found with their evidence. `./atc/engine TestMistakesAreFoundNotHidden` (1 tests, 0.3 s)
- **passed**: assessment, cause, proportionate remedy, review and second review. `./atc/review` (7 tests, 0.3 s)
- **passed**: a case from the event to the second review in a career. `./atc/game TestCases` (1 tests, 19.1 s)
- **passed**: an inquiry with radar track, recording and statements finds who did what. `./atc/game TestInquiryInGame` (1 tests, 5.1 s)
- **passed**: what an inquiry finds rests on the evidence. `./atc/review TestInquiry` (1 tests, 0.3 s)

### Replay: passed

- **passed**: the same inputs give the same session (fixture replay_determinism). `./atc/engine TestFixtureReplayDeterminism` (1 tests, 0.4 s)
- **passed**: recording, timeline, scrubbing and seeking. `./atc/replay` (1 tests, 0.6 s)
- **passed**: seeking to a moment and checking a finished shift by command. `./atc/console TestShiftByCommands` (1 tests, 7.8 s)

### Procedure library: passed

- **passed**: search, source, version and verification mark; findings only cite known rules. `./atc/policy` (8 tests, 0.3 s)
- **passed**: every rule has a dated publication, nothing unread is enforced, and an edition that is newer than the simulated date says so. `./atc/policy TestSources` (1 tests, 0.3 s)
- **passed**: a rule counts only from its date, in its mode, at its facility, and if the simulation can see what it needs. `./atc/policy TestRegistry, TestRegistryIsHonest, TestWakeByDate` (3 tests, 0.3 s)
- **passed**: the virtual network's Richmond procedure for releases: a go-around stops them, a call gives them back, for a person at either end and between AI controllers; not in the other career. `./atc/engine TestReleases` (1 tests, 0.5 s)

### Observer: passed

- **passed**: an observer cannot change anything (fixture observer_read_only). `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox` (2 tests, 5.8 s)
- **passed**: VICE's server still works. `./server` (13 tests, 15.1 s)
- **passed**: an address for watching only: sees the displays, is refused everything that changes something. `./atc/ui TestObserver` (1 tests, 5.9 s)

### UI: passed in part

- **passed**: the displays' connection: only this computer and only with the token, live state, captions, suggestions, saving on the way out. `./atc/ui` (19 tests, 32.1 s)
- **passed**: each position worked in a real browser by voice alone, until the pilot has read back and followed. `node scripts/ui_test.js delivery ground tower landing approach center` (361.4 s)

```
ok   delivery   51 s  a clearance given, read back aloud, confirmed, sent to ground; a call to nobody refused. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.8 s, worst 0.8 s
  repeated: "Speedbird nine, stand by." as Say again: nobody by that callsign. Heard: “Speedbird 9 standby.”
ok   ground     47 s  a pushback and a taxi clearance spoken and followed. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.8 s, worst 0.8 s
ok   tower      88 s  a takeoff clearance spoken, read back and followed; a call made on the telephone. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.5 s, worst 0.5 s
ok   landing   115 s  a landing clearance spoken, read back and followed, then sent to ground. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.5 s, worst 0.5 s
ok   approach   31 s  heading, altitude and speed spoken, read back and flown. 3 calls spoken, 0 to be repeated; from letting go to understood: median 0.5 s, worst 0.5 s
ok   center     29 s  a sector of Washington Center worked by itself; heading and altitude spoken and flown. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.5 s, worst 0.5 s
```

- **passed**: every page at several window sizes with nothing cut off; back; keyboard alone; focus; names for screen readers; contrast. `node scripts/ui_test.js pages` (36.4 s)

```
ok   pages      36 s  4 positions at 5 sizes, 15 pages at 2; back, keys, focus, names and contrast
```

- **passed**: in the virtual career a go-around stops departures; the tower calls approach from its display and gets them released. `node scripts/ui_test.js releases` (84.5 s)

```
ok   releases   84 s  a go-around stops departures, the tower calls approach, approach releases them
```

- **passed**: windows, strips and settings stay where they are put; the transcript folds away; another monitor. `node scripts/ui_test.js windows` (12.1 s)

```
ok   windows    12 s  strips written on and moved, windows moved, closed, kept and on another monitor; the radar has 93% of the window
```

- **passed**: 120 aircraft on radar and 60 on the ground at 1280x720 and 2560x1440: nothing cut off, drawn in time. `node scripts/ui_test.js dense` (54.5 s)

```
ok   dense      54 s  120 on radar, 60 on the ground; ms: RIC_GND 1280: drawing p95 0.4, frames p95 17; RIC_TWR 1280: drawing p95 1.0, frames p95 17; PCT_RIC 1280: drawing p95 3.1, frames p95 17; RIC_GND 2560: drawing p95 0.4, frames p95 17; RIC_TWR 2560: drawing p95 0.9, frames p95 17; PCT_RIC 2560: drawing p95 2.1, frames p95 17
```

- **skipped**: a person using a screen reader; browsers other than Chromium.

### Interface for a frontend: passed

- **passed**: versions, codes for refusals, a contract that matches the program, sample data that fits it. `./atc/ui TestContract, TestSamples` (2 tests, 4.6 s)
- **passed**: events arrive once and in order, go on after a break, and give nothing away. `./atc/ui TestEvents` (1 tests, 4.5 s)
- **passed**: explanations in words without a language model. `./atc/ui ./atc/game TestTell, TestJourney` (2 tests, 22.8 s)

### Resilience: passed

- **passed**: a whole shift in a process that has no network at all. `unshare -rn dist/atc selftest` (11.4 s)
- **passed**: no language model, a late one or a malformed one: templates; only this computer may be asked. `./atc/llm` (2 tests, 0.8 s)
- **passed**: no weather on file: marked as made up. `./atc/game TestNoWeatherOnFile` (1 tests, 5.6 s)
- **passed**: no speech models: typing goes on. `./atc/voice TestNothingInstalled` (1 tests, 0.3 s)
- **passed**: newer saves are refused, older ones migrated after a backup, damage is reported. `./atc/store` (5 tests, 0.6 s)
- **passed**: answers in words rest on the facts of the event, with or without a language model. `./atc/ui ./atc/llm TestTell, TestReword` (2 tests, 3.8 s)

### Performance: passed in part

- **passed**: about 25 and 100 aircraft: tick times, time from text to clearance, memory. `dist/atc bench 1200` (9.4 s)

```
aircraft    tick p50   tick p95   tick p99   tick max  x real time       text p50       text p95      heap
46           0.49 ms    0.99 ms    4.09 ms   16.18 ms         1575        0.15 ms        0.27 ms    118 MB
56           0.47 ms    1.08 ms    3.70 ms   15.27 ms         1594        0.14 ms        0.22 ms    119 MB
78           0.88 ms    2.28 ms    4.56 ms   21.83 ms          925        0.20 ms        0.30 ms    121 MB

A tick is one simulated second; in real time there is one a second. The text time is from the typed line to the issued clearance.

The world of 34 airports for 30 days: 55 ms a day; a quarter of an hour of it: p95 1.18 ms, max 8.43 ms; heap 138 MB, 13 MB more than before
Garbage collection: 30 runs, 8.0 ms of pauses in all, the longest of the last 256 1.66 ms
On 4 processors, linux/amd64
```

- **passed**: drawing and frame times of the displays, everything worked at eight times the speed. `node scripts/ui_test.js frames` (34.5 s)

```
ok   frames     34 s  27 on radar, 5 on the ground; drawing p50 0.2 p95 0.7 ms; from frame to frame p50 16.7 p95 16.8 ms (without a graphics card)
```

- **passed**: less than 400 MB with a shift going on. `./atc/game TestMemory` (1 tests, 5.0 s)
- **skipped**: a computer with a graphics card.

### Licensing: passed

- **passed**: every module in the program is named in THIRD_PARTY_NOTICES.md, and data files match DATA_MANIFEST.json. `python3 scripts/check_notices.py` (0.6 s)

### Distribution: passed in part

- **passed**: the Linux package runs from a folder with spaces and accents, without a network. `scripts/check_package.sh` (17.5 s)
- **passed**: the Windows package under Wine, from a folder with spaces and accents: a shift, a save, checks. `scripts/check_windows_package.sh` (21.1 s)
- **passed**: this version from its bundle, with the pinned submodules, gives the same program. `scripts/check_source.sh` (12.1 s)
- **skipped**: D02, the Windows package on real Windows with a person, a microphone and headphones: there is none here. It is only run under Wine.
