# Test results of alpha 2B

This is the whole matrix of 118 checks as it ran on the code of commit 026e61b: **116 passed, 2 failed**. "With changes that are not committed" means documents and the test that makes sound samples.

The two failures were in the lists and scripts around the program, not in the program. They were mended, and only they were run again (section 5 of [ALPHA2B_REPORT.md](ALPHA2B_REPORT.md)):

- `python3 scripts/check_notices.py`: hashes of the lessons and exercises were old. Afterwards: "27 modules named, 1547 data files as listed".
- `scripts/check_upgrade.sh` was given relative paths. Afterwards: "the career was opened, its record is there, the old shift was refused and dropped, a new one was worked, and the earlier version still opens the copy".

The results of earlier versions are in the history of this file (tags `alpha-2a.2`, `alpha-1`).

Commit 026e61b5a9cb870435d71f746d89dd83eed5464b, with changes that are not committed, 2026-12-25 23:45 UTC. Intel(R) Xeon(R) Processor @ 2.30GHz, 4 processors, 16473148 kB of memory, no graphics card. go version go1.27.5 linux/amd64; Linux 6.18.44-fc-v5705.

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
| Surveillance | passed in part |
| Voice | passed in part |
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
| Licensing | FAILED |
| Distribution | FAILED |

| Number | Result | Checked by |
|---|---|---|
| B01 | passed | `scripts/check_source.sh` |
| B02 | passed | `./atc/game TestModesAndRoles` |
| D01 | FAILED | `./atc/models ./atc/ui TestGet, TestGetSpeech`; `python3 scripts/check_notices.py`; `scripts/check_package.sh`; `scripts/check_windows_package.sh` |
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
| V01 | passed | `./atc/radio ./atc/engine TestFixtureAmbiguousCall`; `./atc/radio TestPhraseologyRoundTrip`; `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall`; `./atc/voice/native TestCorpus` |
| V02 | passed | `./atc/voice/native TestSpokenShift`; `./atc/voice/native TestCorpus` |
| V03 | FAILED | `./atc/voice ./atc/ui TestNothingInstalled, TestSlowRecognition, TestVoicesFail, TestRecognizerFails`; `./atc/models ./atc/ui TestGet, TestGetSpeech`; `python3 scripts/check_notices.py` |
| V04 | passed | `./atc/voice TestSpeaker, TestTones` |
| V05 | passed | `./atc/voice/native TestLatencyMany` |
| V06 | passed | `./atc/voice`; `./atc/ui ./atc/engine TestKeyTakesTheFrequency, TestTelephoneKeyHeld, TestKeyHeldKeepsCall, TestWaitForAGap`; `node scripts/ui_test.js delivery ground tower landing approach center` |
| V07 | passed | `./atc/viceair TestEveryWordHasAPronunciation` |

### Existing VICE: passed in part

- **passed**: VICE's own tests for the simulation, navigation, weather, scenarios, server and speech commands. `./sim ./nav ./wx ./scenario ./server ./speech/stt ./aviation/... ./traffic/...` (1247 tests, 1 skipped, 37.4 s)
- **passed**: VICE's scenario runner flies Richmond, landing south. `./vice -runsim "PCT/JRV - RIC South" -simseed 42` (8.5 s)
- **passed**: the same, north. `./vice -runsim "PCT/JRV - RIC North" -simseed 42` (8.7 s)
- **passed**: a server with a client attached over RPC (VICE's multiplayer), on this computer only. `dist/viceserver -smoketest 10s -port 0` (17.6 s)
- **skipped**: two people playing together through the graphical program: needs a display and people.

### World launch: passed

- **passed**: a new save in each mode, a shift, sign-off and reopening. `./atc/game TestModesAndRoles` (1 tests, 17.0 s)
- **passed**: lessons, a scheduled shift with a relief briefing, save and resume in the middle, sign-off, world and career updated. `./atc/game TestCareer` (1 tests, 14.1 s)
- **passed**: the same journey by typed commands, with the program closed in between. `./atc/console TestShiftByCommands` (1 tests, 6.8 s)
- **passed**: one career without a break: training, checks, shifts, a closed runway, saving and reopening, debriefing, exact replay, a week away. `./atc/game TestJourney` (1 tests, 22.9 s)

### Roles: passed

- **passed**: clearance, ground, tower and approach each have work to do. `./atc/game TestModesAndRoles` (1 tests, 16.5 s)
- **passed**: qualifications gate the positions, by mode. `./atc/policy TestQualificationGates` (1 tests, 0.2 s)
- **passed**: a player works approach on radar: handoffs, vectors, approach clearances. `./atc/viceair TestPlayerWorksRadar` (1 tests, 3.5 s)
- **passed**: a sandbox shift has no consequences. `./atc/game TestObserverAndSandbox` (1 tests, 4.5 s)
- **passed**: a sector of Washington Center is worked by itself, saved and resumed. `./atc/game TestSector` (1 tests, 5.0 s)
- **passed**: a controller-in-charge chooses the runways, combines positions and closes; others may not. `./atc/game TestInCharge` (1 tests, 5.6 s)
- **passed**: a second airport (Norfolk, tower and approach) that exists only as a file. `./atc/game TestSecondAirport` (1 tests, 8.5 s)

### Pilot: passed

- **passed**: crews differ in speed and in how fast they answer. `./atc/pilot TestCrewsDiffer` (1 tests, 0.2 s)
- **passed**: an impossible instruction is refused and a misheard one read back wrong. `./atc/pilot TestUnableAndMisheard` (1 tests, 0.2 s)
- **passed**: an unclear call changes no aircraft (fixture ambiguous_call). `./atc/radio ./atc/engine TestFixtureAmbiguousCall` (2 tests, 0.2 s)
- **passed**: a departure from clearance to takeoff. `./atc/engine TestPlayerWorksADeparture` (1 tests, 0.2 s)
- **passed**: weather ahead: asks, goes when it may, and by itself when nobody answers; minimum fuel and emergencies; answers to questions. `./atc/engine TestStormAhead, TestLowFuel, TestEmergency, TestQuestions` (4 tests, 0.2 s)
- **passed**: wrong altitudes: a bad readback is the controller's to catch, a right one flown wrong is the crew's deviation. `./atc/engine TestSlips` (1 tests, 0.7 s)
- **passed**: crews have the information they heard, miss calls and ask again. `./atc/engine TestInformation, TestMissedCallsAndReadbacks` (2 tests, 0.2 s)

### Ground: passed

- **passed**: nobody enters a runway without permission (fixture hold_until_authorized). `./atc/engine TestFixtureHoldUntilAuthorized` (1 tests, 0.3 s)
- **passed**: holding short, occupancy, crossings, exits, closures and unique stands on the KRIC surface. `./atc/ground` (11 tests, 21.2 s)
- **passed**: the KRIC graph is connected and matches published runway data; damage is found. `./atc/facility` (9 tests, 1.6 s)
- **passed**: an arrival keeps its identity from the air to the stand. `./atc/engine TestPlayerLandsAnArrival` (1 tests, 0.3 s)
- **passed**: aircraft on the ramps wait, pass and are led around each other, a hundred times over. `./atc/ground TestRamps` (1 tests, 21.9 s)
- **passed**: pushbacks outside and onto the movement area, gates that are taken, and a return to the gate. `./atc/game TestRampAndGates, TestBackToTheGate` (2 tests, 15.7 s)

### Airborne: passed

- **passed**: two hours of KRIC traffic in VICE's flight model, from runway to centre and back. `./atc/viceair TestRichmond` (1 tests, 16.5 s)
- **passed**: transfers between approach and centre by a player. `./atc/viceair TestPlayerWorksRadar` (1 tests, 3.4 s)
- **passed**: turns, climbs, approaches and go-arounds in VICE's own tests. `./nav ./sim` (864 tests, 1 skipped, 4.1 s)
- **passed**: 24 ordinary shifts of two hours with nobody playing, with overflights and VFR traffic: no serious loss. `./atc/viceair TestStress` (1 tests, 165.3 s)

```

```

- **passed**: the same eight times at twice the traffic. `./atc/viceair TestStress` (1 tests, 65.6 s)

```

```

- **passed**: the exception for successive departures on parting courses, and nothing beyond it. `./atc/engine TestSuccessiveDepartures` (1 tests, 0.2 s)

### Surveillance: passed in part

- **passed**: transponders off, without altitude, with a wrong or a doubled code, IDENT; an echo only; a track that coasts, is lost and comes back. `./atc/surveil` (3 tests, 0.3 s)
- **passed**: what a display is sent about an aircraft is what the sensors know. `./atc/ui TestDisplaysKnowNoMoreThanTheSensors` (1 tests, 4.4 s)
- **skipped**: whether Richmond's real sensors behave this way: no public source was found.

### Voice: passed in part

- **passed**: phraseology comes back as the same instruction however it is written or spoken. `./atc/radio TestPhraseologyRoundTrip` (1 tests, 0.2 s)
- **passed**: low confidence and unclear calls become questions. `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall` (3 tests, 0.2 s)
- **passed**: push-to-talk: press, release, cancel, timeout, no pile-up, audio wiped. `./atc/voice` (9 tests, 0.3 s)
- **passed**: a malformed answer from a language model changes nothing (fixture invalid_llm). `./atc/game ./atc/llm TestFixtureInvalidLLM, TestReword` (2 tests, 3.7 s)
- **passed**: 30 instructions spoken by a synthetic voice, recognized and carried out. `./atc/voice/native TestSpokenShift` (1 tests, 79.6 s)

```
native_test.go:98: wrong: "Allegiant 1570, runway 16, taxi via V, U, U2, U1, hold short of runway 20" was heard as "Legion 1570 Runway 16, Taxi by A Victor, Uniform Uniform 2, Uniform 1, Bold Sort of Runway 20."
    native_test.go:128: 30 instructions spoken: 29 understood as meant, 0 to be repeated, 1 misunderstood
    native_test.go:129: from release to text: median 187ms, 95% 355ms; synthesis: median 1.619s, 95% 4.124s
    native_test.go:130: heard from pilots: ["Richmond Ground, UPS 4305, at air freight stand 1, ready to push" "push approved, UPS 4305" "Richmond Ground, Allegiant 1570, at terminal stand 1, ready to push onto a" "pushback approved, Allegiant 1570"]
```

- **passed**: every word that is said has a pronunciation on file: airlines, procedures, places. `./atc/viceair TestEveryWordHasAPronunciation` (1 tests, 13.6 s)
- **passed**: from letting go of the key to the first and the last sound of the answer: cold, 100 ordinary calls, 15 long ones, 15 with half of the computer busy. `./atc/voice/native TestLatencyMany` (1 tests, 452.1 s)

```
latency_test.go:148: cold: 6.4 s from nothing loaded to the first sound, of which the call took 0.83 s
    latency_test.go:186: ordinary, 100 calls, seconds from letting go: recognized p50 0.16 p95 0.19 p99 0.19; first sound p50 0.81 p95 0.99 p99 1.01; last sound p50 1.42 p95 1.70 p99 1.75; synthesis takes 0.49 of the time it plays
    latency_test.go:186: long clearances, 15 calls, seconds from letting go: recognized p50 0.33 p95 0.40 p99 0.41; first sound p50 0.97 p95 1.00 p99 1.07; last sound p50 4.29 p95 4.85 p99 4.87; synthesis takes 0.46 of the time it plays
    latency_test.go:186: with two cores busy, 15 calls, seconds from letting go: recognized p50 0.27 p95 0.41 p99 0.56; first sound p50 1.57 p95 2.00 p99 2.06; last sound p50 2.90 p95 3.33 p99 3.52; synthesis takes 1.04 of the time it plays
    latency_test.go:212: VmHWM: 2495684 kB
    latency_test.go:212: VmRSS: 2490684 kB
    latency_test.go:216: 4 processors, linux/amd64; no graphics card is used
```

- **passed**: more than 100 ordinary and 40 hard calls (noise, hum, quiet, cut off): right, asked again or wrong. `./atc/voice/native TestCorpus` (1 tests, 237.3 s)

```
corpus_test.go:106: recognizer sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8
    corpus_test.go:183: routine: say again: "November 2828, descend and maintain 7,000" was heard as "November 2 at 28. Descend and maintain 7000." (0.95; before "November 2 at 28. Descend and maintain 7000."): nobody by that callsign
    corpus_test.go:183: routine: say again: "Brickyard 244, runway 16, taxi via U1, U, hold short of runway 2" was heard as "Brickyard 244, Runway 16, Taxi Vaya Uniform 1, Uniform, Hold Short of Runway 2." (0.95; before "Brickyard 244, Runway 16, Taxi Vaya Uniform 1, Uniform, Hold Short of Runway 2."): the route was not heard
    corpus_test.go:183: noise: say again: "Delta 3317, runway 16, line up and wait" was heard as "Delta 2317, runway 16, line up and depth." (0.95; before "Delta C317, Runway 16, line up and go."): not sure who was called
    corpus_test.go:183: cut off: say again: "Spirit Wings 4978, runway 16, cleared for takeoff" was heard as "Spirit Wings 49078 Runway 16" (0.95; before "Spirit Wings 49078 Runway 16"): runway 16, and then what?
    corpus_test.go:183: cut off: say again: "Spirit Wings 4978, cross runway 2" was heard as "Spirit wings 49 or 8 crossroads." (0.95; before "Spirit wings 49 or 78 cross"): not sure who was called
    corpus_test.go:183: noise: say again: "Spirit Wings 4978, pushback approved" was heard as "Here at least 4978, push out a proof." (0.95; before "Here at Wing 4978, Prospective Route."): nobody by that callsign
    corpus_test.go:183: cut off: say again: "Delta 3317, runway 16, taxi via E, E, hold short of runway 20" was heard as "Delta 3317, runway 16, taxi via Echo, Echo, Hold." (0.95; before "Delta 3317, runway 16, taxi via echo, echo, hold."): not understood: hold
    corpus_test.go:183: noise: say again: "Endeavor 1587, runway 16, taxi via V, A, hold short of runway 16" was heard as "Endeavour 1587, runway 16, passed by a victor, a fall short of runway 16." (0.95; before "Devil 1587, runway 16, acted by a victor A holds short of runway 16."): runway 16, and then what?
    corpus_test.go:183: noise: say again: "United 1, turn left heading 050" was heard as "United 1, turn left at a 0 by 0." (0.95; before "And I want turn left heading 050."): nobody by that callsign
    corpus_test.go:183: cut off: say again: "Piedmont 3117, hold position" was heard as "Piedmont 3117." (0.95; before "Piedmont 3117, hold"): no instruction recognized
    corpus_test.go:262: routine  114 right,  2 asked again, 0 wrong; release to text p50 150ms, p95 240ms, p99 420ms
    corpus_test.go:262: noise      6 right,  4 asked again, 0 wrong; release to text p50 190ms, p95 490ms, p99 490ms
    corpus_test.go:262: quiet     10 right,  0 asked again, 0 wrong; release to text p50 150ms, p95 240ms, p99 240ms
    corpus_test.go:262: cut off    6 right,  4 asked again, 0 wrong; release to text p50 150ms, p95 430ms, p99 430ms
    corpus_test.go:262: hum       10 right,  0 asked again, 0 wrong; release to text p50 160ms, p95 220ms, p99 220ms
    corpus_test.go:265: memory: 32 MB before, 689 MB more to listen, 2608 MB in all
```

- **passed**: a recognizer or a synthesizer that is missing, late or crashes: captions, "say again", and the simulation goes on. `./atc/voice ./atc/ui TestNothingInstalled, TestSlowRecognition, TestVoicesFail, TestRecognizerFails` (5 tests, 5.1 s)
- **passed**: voices are the same for the same person, differ between people, and follow the situation. `./atc/voice TestSpeaker, TestTones` (2 tests, 0.2 s)
- **passed**: what a key held down does to the frequency and to the telephone; crews and colleagues try again. `./atc/ui ./atc/engine TestKeyTakesTheFrequency, TestTelephoneKeyHeld, TestKeyHeldKeepsCall, TestWaitForAGap` (3 tests, 5.0 s)
- **passed**: getting the models: a line that breaks, a damaged file, stopped and gone on with, an odd folder; license and hash of each. `./atc/models ./atc/ui TestGet, TestGetSpeech` (2 tests, 1.0 s)
- **passed**: 40 awkward calls: corrections, two items, greetings, similar callsigns; asked about when they should be. `./atc/radio TestDifficultCalls` (1 tests, 0.2 s)
- **passed**: the same spoken and recognized: none wrong. `./atc/voice/native TestDifficultSpoken` (1 tests, 57.6 s)

```
difficult_test.go:79: say again: "endeavor three eighty three hold position" was heard as "Endeavour 383 holds condition.": no instruction recognized
    difficult_test.go:79: say again: "delta twelve forty squawk altitude" was heard as "Delta 124 stock out of it.": not sure who was called
    difficult_test.go:79: say again: "delta twelve forty say souls on board" was heard as "Delta 1240 saves souls on board.": no instruction recognized
    difficult_test.go:79: say again: "delta twelve forty altimeter two niner niner two" was heard as "Delta 1240 Alpha Meta 2, 9 and 9 are 2.": no instruction recognized
    difficult_test.go:87: 40 calls: 19 right, 17 rightly asked about, 4 asked again, 0 wrong; release to text p50 240ms, p95 340ms
```

- **passed**: mixed voices have a place of their own and leave the others as they are. `./speech/tts TestBlend` (1 tests, 1.4 s)
- **skipped**: a person speaking into a real microphone: there is none here.
- **skipped**: how natural the voices sound to a person: nobody has listened to them blind.

### Coordination: passed

- **passed**: two-stage handoff (fixture handoff_two_stage), failures, atomic combining and splitting, telephone, relief. `./atc/coord` (6 tests, 0.2 s)
- **passed**: the tower is asked about crossings by telephone. `./atc/engine TestPlayerTowerIsAskedAboutCrossings` (1 tests, 0.2 s)
- **passed**: a relief briefing in a session. `./atc/engine TestRelief` (1 tests, 0.2 s)
- **passed**: positions that the roster has nobody for are combined when a shift begins. `./atc/game TestShortStaffed` (1 tests, 8.2 s)
- **passed**: two sectors, two controllers: offered, accepted, told to change, called; a transfer that is out of date is refused. `./atc/viceair ./atc/coord TestSplitSectors, TestHandoffsThatFail` (2 tests, 19.7 s)
- **passed**: a point out: the aircraft passes through and stays with who has it. `./atc/viceair TestPointOut` (1 tests, 9.2 s)
- **passed**: sectors combined and split while they are worked, by a person and as a suggestion; a wrong change changes nothing; replayed. `./atc/viceair ./atc/engine ./atc/coord TestCombineAndSplit, TestStaffing, TestReconfigureIsAtomic` (3 tests, 9.7 s)

### Virtual pilots: passed

- **passed**: arrivals and departures work with nobody playing, with several seeds. `./atc/engine TestAirportRunsItself, TestManySeeds` (2 tests, 21.6 s)
- **passed**: requests follow the situation and are not repeated without end. `./atc/pilot TestRequestsFollowTheSituation` (1 tests, 0.2 s)
- **passed**: one frequency, one voice: queueing and blocked transmissions. `./atc/radio TestChannel` (1 tests, 0.2 s)
- **passed**: AI controllers are misheard too, and correct it; a recognizer that fails is not a mistake of the crew. `./atc/viceair TestCrewsMishearAI` (1 tests, 7.2 s)

### World: passed

- **passed**: a late aircraft delays its next flight and is never in two places (fixture rotation_delay). `./atc/world TestFixtureRotationDelay` (1 tests, 0.7 s)
- **passed**: two weeks with rotations, crews, staffing and weather; no double booking. `./atc/world TestTwoWeeks` (1 tests, 2.5 s)
- **passed**: the bulletin only reports what happened; closures; people. `./atc/world TestBulletinComesFromEvents, TestClosedAirport, TestPeople` (3 tests, 0.5 s)
- **passed**: twenty weeks: rest rules, vacancies filled, promotions, dispatch with alternates, closed events. `./atc/world TestSeason` (1 tests, 6.4 s)
- **passed**: thirty days of 34 airports, saved in the middle: late aircraft make later flights late, every delay has a cause. `./atc/game TestMonth` (1 tests, 5.0 s)

```
month_test.go:86: 34 airports, 13320 flights arrived, 255 cancelled, 2964 late, 1014 of them because their aircraft came late and 0 without a cause on record, 16 people on duty; 2.2 s
```

- **passed**: the public on-time records are read and weigh the traffic; made-up records stand in for them here. `./atc/world TestHistory` (1 tests, 0.2 s)
- **passed**: turnarounds follow the kind of aircraft and flight, with a reason for every delay; a flight that comes back; articles that rest on events. `./atc/world TestTurnaround, TestReturnToTheGate, TestKinds, TestPress` (4 tests, 0.9 s)

### Clock: passed

- **passed**: time away is capped and costs the player nothing (fixture offline_cap). `./atc/world TestFixtureOfflineCap` (1 tests, 0.2 s)
- **passed**: saving and the size of the steps make no difference to the world. `./atc/world TestStepsAndSavesMakeNoDifference` (1 tests, 0.7 s)
- **passed**: a resumed shift goes on exactly as it would have. `./atc/game TestCareer` (1 tests, 14.4 s)

### Training: passed

- **passed**: every lesson cites known procedures and its quiz can be solved; ladder, training and offers. `./atc/career` (5 tests, 0.2 s)
- **passed**: a practical check gives the qualification. `./atc/game TestCareer` (1 tests, 14.5 s)
- **passed**: suggestions for the next step can be followed for a whole shift. `./atc/engine TestAdviceCanBeFollowed` (1 tests, 2.5 s)
- **passed**: twelve scenarios can be played, are judged and replay; a coach picks what the player is weak at. `./atc/game ./atc/career TestScenarios, TestScenariosAreComplete, TestCoach` (3 tests, 13.5 s)

### Deviations: passed

- **passed**: mistakes are found with their evidence. `./atc/engine TestMistakesAreFoundNotHidden` (1 tests, 0.2 s)
- **passed**: assessment, cause, proportionate remedy, review and second review. `./atc/review` (7 tests, 0.2 s)
- **passed**: a case from the event to the second review in a career. `./atc/game TestCases` (1 tests, 17.2 s)
- **passed**: an inquiry with radar track, recording and statements finds who did what. `./atc/game TestInquiryInGame` (1 tests, 3.8 s)
- **passed**: what an inquiry finds rests on the evidence. `./atc/review TestInquiry` (1 tests, 0.2 s)
- **passed**: a cause other than the controller is told apart: the crew, recognition, equipment, a computer controller, what nobody could see. `./atc/review TestTheCauseIsNotAlwaysTheController, TestEvidence` (2 tests, 0.2 s)

### Replay: passed

- **passed**: the same inputs give the same session (fixture replay_determinism). `./atc/engine TestFixtureReplayDeterminism` (1 tests, 0.3 s)
- **passed**: recording, timeline, scrubbing and seeking. `./atc/replay` (1 tests, 0.7 s)
- **passed**: seeking to a moment and checking a finished shift by command. `./atc/console TestShiftByCommands` (1 tests, 6.6 s)

### Procedure library: passed

- **passed**: search, source, version and verification mark; findings only cite known rules. `./atc/policy` (8 tests, 0.2 s)
- **passed**: every rule has a dated publication, nothing unread is enforced, and an edition that is newer than the simulated date says so. `./atc/policy TestSources` (1 tests, 0.2 s)
- **passed**: a rule counts only from its date, in its mode, at its facility, and if the simulation can see what it needs. `./atc/policy TestRegistry, TestRegistryIsHonest, TestWakeByDate` (3 tests, 0.2 s)
- **passed**: the virtual network's Richmond procedure for releases: a go-around stops them, a call gives them back, for a person at either end and between AI controllers; not in the other career. `./atc/engine TestReleases` (1 tests, 0.2 s)

### Observer: passed

- **passed**: an observer cannot change anything (fixture observer_read_only). `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox` (2 tests, 4.8 s)
- **passed**: VICE's server still works. `./server` (13 tests, 10.9 s)
- **passed**: an address for watching only: sees the displays, is refused everything that changes something. `./atc/ui TestObserver` (1 tests, 4.8 s)

### UI: passed in part

- **passed**: the displays' connection: only this computer and only with the token, live state, captions, suggestions, saving on the way out. `./atc/ui` (22 tests, 32.3 s)
- **passed**: each position worked in a real browser by voice alone, until the pilot has read back and followed. `node scripts/ui_test.js delivery ground tower landing approach center` (437.1 s)

```
ok   delivery   52 s  a clearance given, read back aloud, confirmed, sent to ground; a call to nobody refused. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.9 s, worst 0.9 s
  repeated: "Speedbird nine, stand by." as Say again: nobody by that callsign. Heard: “Speedbird 9 standby.”
ok   ground     68 s  a pushback and a taxi clearance spoken and followed. 2 calls spoken, 0 to be repeated; from letting go to understood: median 1.1 s, worst 1.1 s
ok   tower     103 s  a takeoff clearance spoken, read back and followed; a call made on the telephone. 4 calls spoken, 0 to be repeated; from letting go to understood: median 0.4 s, worst 0.8 s
ok   landing   116 s  a landing clearance spoken, read back and followed, then sent to ground. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.8 s, worst 0.8 s
ok   approach   40 s  heading, altitude and speed spoken, read back and flown. 3 calls spoken, 0 to be repeated; from letting go to understood: median 0.5 s, worst 0.7 s
ok   center     58 s  a sector of Washington Center worked by itself; heading and altitude spoken and flown. 2 calls spoken, 0 to be repeated; from letting go to understood: median 2.4 s, worst 2.4 s
```

- **passed**: every page at several window sizes with nothing cut off; back; keyboard alone; focus; names for screen readers; contrast. `node scripts/ui_test.js pages` (36.8 s)

```
ok   pages      37 s  4 positions at 5 sizes, 15 pages at 2; back, keys, focus, names and contrast
```

- **passed**: in the virtual career a go-around stops departures; the tower calls approach from its display and gets them released. `node scripts/ui_test.js releases` (60.5 s)

```
ok   releases   60 s  a go-around stops departures, the tower calls approach, approach releases them
```

- **passed**: windows, strips and settings stay where they are put; the transcript folds away; another monitor. `node scripts/ui_test.js windows` (12.3 s)

```
ok   windows    12 s  strips written on and moved, windows moved, closed, kept and on another monitor; the radar has 93% of the window
```

- **passed**: 120 aircraft on radar and 60 on the ground at 1280x720 and 2560x1440: nothing cut off, drawn in time. `node scripts/ui_test.js dense` (54.8 s)

```
ok   dense      55 s  120 on radar, 60 on the ground; ms: 36 data blocks, 0 pairs overlap; RIC_GND 1280: drawing p50 1.7 p95 2.7, frames p95 17; 36 data blocks, 0 pairs overlap; RIC_TWR 1280: drawing p50 1.4 p95 2.3, frames p95 17; PCT_RIC 1280: drawing p50 3.0 p95 4.5, frames p95 17; cab RIC_TWR 1280: drawing p50 0.7 p95 1.2, frames p95 17; 36 data blocks, 0 pairs overlap; RIC_GND 2560: drawing p50 1.2 p95 1.9, frames p95 17; 36 data blocks, 0 pairs overlap; RIC_TWR 2560: drawing p50 1.0 p95 1.4, frames p95 17; PCT_RIC 2560: drawing p50 2.1 p95 3.7, frames p95 17; cab RIC_TWR 2560: drawing p50 0.7 p95 1.3, frames p95 17
```

- **passed**: the Tower Cab: what can be seen, labels, turning and zooming. `node scripts/ui_test.js cab` (45.7 s)

```
ok   cab        46 s  professional: 83 parts of the photograph, 3562 colors; camera, outlines, data blocks, weather, settings, strips, windows
```

- **passed**: the same in the virtual career. `node scripts/ui_test.js cabvirtual` (56.0 s)

```
ok   cabvirtual  56 s  virtual: 83 parts of the photograph, 3560 colors; camera, outlines, data blocks, weather, settings, strips, windows
```

- **passed**: light, dark and larger letters outside of a shift. `node scripts/ui_test.js looks` (12.3 s)

```
ok   looks      12 s  an older layout is replaced and its notes kept, setting back, light and dark on 12 pages, an observer cannot act
```

- **skipped**: a person using a screen reader; browsers other than Chromium.

### Interface for a frontend: passed

- **passed**: versions, codes for refusals, a contract that matches the program, sample data that fits it. `./atc/ui TestContract, TestSamples` (2 tests, 3.5 s)
- **passed**: events arrive once and in order, go on after a break, and give nothing away. `./atc/ui TestEvents` (1 tests, 4.0 s)
- **passed**: explanations in words without a language model. `./atc/ui ./atc/game TestTell, TestJourney` (2 tests, 23.7 s)

### Resilience: passed

- **passed**: a whole shift in a process that has no network at all. `unshare -rn dist/atc selftest` (11.2 s)
- **passed**: no language model, a late one or a malformed one: templates; only this computer may be asked. `./atc/llm` (2 tests, 0.6 s)
- **passed**: no weather on file: marked as made up. `./atc/game TestNoWeatherOnFile` (1 tests, 5.0 s)
- **passed**: no speech models: typing goes on. `./atc/voice TestNothingInstalled` (1 tests, 0.2 s)
- **passed**: newer saves are refused, older ones migrated after a backup, damage is reported. `./atc/store` (5 tests, 0.3 s)
- **passed**: answers in words rest on the facts of the event, with or without a language model. `./atc/ui ./atc/llm TestTell, TestReword` (2 tests, 3.8 s)

### Performance: passed in part

- **passed**: about 25 and 100 aircraft: tick times, time from text to clearance, memory. `dist/atc bench 1200` (10.9 s)

```
aircraft    tick p50   tick p95   tick p99   tick max  x real time       text p50       text p95      heap
46           0.68 ms    1.46 ms    4.44 ms   22.48 ms         1151        0.17 ms        0.30 ms    120 MB
56           0.74 ms    1.78 ms    4.29 ms   21.80 ms         1018        0.19 ms        0.26 ms    121 MB
78           1.43 ms    3.16 ms    6.58 ms   17.78 ms          588        0.24 ms        0.41 ms    123 MB

A tick is one simulated second; in real time there is one a second. The text time is from the typed line to the issued clearance.

The world of 34 airports for 30 days: 51 ms a day; a quarter of an hour of it: p95 1.00 ms, max 10.57 ms; heap 138 MB, 11 MB more than before
Garbage collection: 36 runs, 11.0 ms of pauses in all, the longest of the last 256 1.93 ms
On 4 processors, linux/amd64
```

- **passed**: drawing and frame times of the displays, everything worked at eight times the speed. `node scripts/ui_test.js frames` (34.4 s)

```
ok   frames     34 s  23 on radar, 5 on the ground; drawing p50 0.2 p95 0.7 ms; from frame to frame p50 16.7 p95 16.7 ms (without a graphics card)
```

- **passed**: less than 400 MB with a shift going on. `./atc/game TestMemory` (1 tests, 3.9 s)
- **skipped**: a computer with a graphics card.

### Licensing: FAILED

- **failed**: every module in the program is named in THIRD_PARTY_NOTICES.md, and data files match DATA_MANIFEST.json. `python3 scripts/check_notices.py` (1.1 s)

```
atc/game/scenarios.json has changed
atc/career/lessons.json has changed
```


### Distribution: FAILED

- **passed**: the Linux package runs from a folder with spaces and accents, without a network. `scripts/check_package.sh` (16.2 s)
- **passed**: the Windows package under Wine, from a folder with spaces and accents: a shift, a save, checks. `scripts/check_windows_package.sh` (26.5 s)
- **failed**: a career of alpha 2A.2 opens after a copy was made, an unfinished shift of it is refused, and alpha 2A.2 opens the copy. `scripts/check_upgrade.sh dist/old/dist/atc dist/old dist/atc .` (0.0 s)

```

```

- **passed**: this version from its bundle, with the pinned submodules, gives the same program. `scripts/check_source.sh` (15.2 s)
- **skipped**: D02, the Windows package on real Windows with a person, a microphone and headphones: there is none here. It is only run under Wine.
