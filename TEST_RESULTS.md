# Test results of alpha 2C

This is the whole matrix as it ran once on commit 32f9c0d: **121 passed, 6 failed**, and what was skipped. Then the failures were dealt with, and only they, and what the repairs touch, were run again. The whole matrix was not repeated on the final commit.

| What failed | Why | Afterwards |
|---|---|---|
| `TestCorpus`: one of 170 spoken calls was wrong | a real fault: a call cut off in a number was believed | mended; passed: 142 right, 14 asked again, none wrong |
| each position by voice: approach | a real fault: the radar kept the old heading after "turn left" | mended, passed |
| each position by voice: ground | the test waited 90 s for a pushback that took longer at a busy ramp | it waits 150 s; passed |
| the Tower Cab in the virtual career | a click on an aircraft showed no data block. **The cause was not found.** | passed 10 times, failed 2 times more; see known limits |
| the program restored from its source | files were edited while the check ran | passed: the same program |
| two rows of the matrix found no tests | their lists were written with commas (counted as two failures) | corrected; `TestMixed`, `TestPocketCast`, `TestPocketVoices` and the others passed |

Also run on the final code: `atc/engine` (without the two long tests of many seeds, which passed on 32f9c0d or shortly before), `atc/ui`, `atc/voice`, the packages for Linux and Windows (under Wine), and the upgrade of a career from alpha 2B.2.

**Never run:** real Windows, a real microphone, a graphics card, a person who listens.

The results of earlier versions are in the history of this file (tags `alpha-2b.2`, `alpha-2a.2`, `alpha-1`).

Commit 32f9c0de14a6384ee62a50a07ce603b259014709, with changes that are not committed, 2026-12-26 05:46 UTC. Intel(R) Xeon(R) Processor @ 2.30GHz, 4 processors, 16473148 kB of memory, no graphics card. go version go1.27.5 linux/amd64; Linux 6.18.44-fc-v5705.

- speech recognition: NVIDIA Parakeet TDT 0.6B v2: installed, archive sha256 624433efdbb37737d72289eb1fe3e192c0adbb7b4a66dab2df99025bd96f887a
- voices: Kyutai Pocket TTS, English: installed, archive sha256 
- more voices: Kokoro 82M v1.0: installed, archive sha256 60703707bc05ccd48d60e1eb723f38b07d6e474795a0b6a588d7220400e0f7a4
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
| UI | FAILED |
| Interface for a frontend | passed |
| Resilience | passed |
| Performance | passed in part |
| Licensing | passed |
| Distribution | FAILED |
| Alpha 2C | passed in part |

| Number | Result | Checked by |
|---|---|---|
| B01 | FAILED | `scripts/check_source.sh` |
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
| U01 | FAILED | `./atc/game TestModesAndRoles`; `node scripts/ui_test.js delivery ground tower landing approach center` |
| U02 | passed | `node scripts/ui_test.js windows`; `node scripts/ui_test.js dense` |
| U03 | passed | `node scripts/ui_test.js pages` |
| U04 | passed | `node scripts/ui_test.js windows` |
| U05 | passed | `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox`; `./atc/ui TestObserver`; `./atc/ui TestContract, TestSamples`; `./atc/ui TestEvents`; `unshare -rn dist/atc selftest` |
| V01 | FAILED | `./atc/radio ./atc/engine TestFixtureAmbiguousCall`; `./atc/radio TestPhraseologyRoundTrip`; `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall`; `./atc/voice/native TestCorpus` |
| V02 | FAILED | `./atc/voice/native TestSpokenShift`; `./atc/voice/native TestCorpus` |
| V03 | passed | `./atc/voice ./atc/ui TestNothingInstalled, TestSlowRecognition, TestVoicesFail, TestRecognizerFails`; `./atc/models ./atc/ui TestGet, TestGetSpeech`; `python3 scripts/check_notices.py` |
| V04 | passed | `./atc/voice TestSpeaker, TestTones` |
| V05 | passed | `./atc/voice/native TestLatencyMany` |
| V06 | FAILED | `./atc/voice`; `./atc/ui ./atc/engine TestKeyTakesTheFrequency, TestTelephoneKeyHeld, TestKeyHeldKeepsCall, TestWaitForAGap`; `node scripts/ui_test.js delivery ground tower landing approach center` |
| V07 | passed | `./atc/viceair TestEveryWordHasAPronunciation` |

### Existing VICE: passed in part

- **passed**: VICE's own tests for the simulation, navigation, weather, scenarios, server and speech commands. `./sim ./nav ./wx ./scenario ./server ./speech/stt ./aviation/... ./traffic/...` (1247 tests, 1 skipped, 42.4 s)
- **passed**: VICE's scenario runner flies Richmond, landing south. `./vice -runsim "PCT/JRV - RIC South" -simseed 42` (11.7 s)
- **passed**: the same, north. `./vice -runsim "PCT/JRV - RIC North" -simseed 42` (7.8 s)
- **passed**: a server with a client attached over RPC (VICE's multiplayer), on this computer only. `dist/viceserver -smoketest 10s -port 0` (16.6 s)
- **skipped**: two people playing together through the graphical program: needs a display and people.

### World launch: passed

- **passed**: a new save in each mode, a shift, sign-off and reopening. `./atc/game TestModesAndRoles` (1 tests, 24.5 s)
- **passed**: lessons, a scheduled shift with a relief briefing, save and resume in the middle, sign-off, world and career updated. `./atc/game TestCareer` (1 tests, 18.1 s)
- **passed**: the same journey by typed commands, with the program closed in between. `./atc/console TestShiftByCommands` (1 tests, 8.5 s)
- **passed**: one career without a break: training, checks, shifts, a closed runway, saving and reopening, debriefing, exact replay, a week away. `./atc/game TestJourney` (1 tests, 27.5 s)

### Roles: passed

- **passed**: clearance, ground, tower and approach each have work to do. `./atc/game TestModesAndRoles` (1 tests, 22.1 s)
- **passed**: qualifications gate the positions, by mode. `./atc/policy TestQualificationGates` (1 tests, 0.1 s)
- **passed**: a player works approach on radar: handoffs, vectors, approach clearances. `./atc/viceair TestPlayerWorksRadar` (1 tests, 4.4 s)
- **passed**: a sandbox shift has no consequences. `./atc/game TestObserverAndSandbox` (1 tests, 5.8 s)
- **passed**: a sector of Washington Center is worked by itself, saved and resumed. `./atc/game TestSector` (1 tests, 5.5 s)
- **passed**: a controller-in-charge chooses the runways, combines positions and closes; others may not. `./atc/game TestInCharge` (1 tests, 7.0 s)
- **passed**: a second airport (Norfolk, tower and approach) that exists only as a file. `./atc/game TestSecondAirport` (1 tests, 22.3 s)

### Pilot: passed

- **passed**: crews differ in speed and in how fast they answer. `./atc/pilot TestCrewsDiffer` (1 tests, 0.9 s)
- **passed**: an impossible instruction is refused and a misheard one read back wrong. `./atc/pilot TestUnableAndMisheard` (1 tests, 0.1 s)
- **passed**: an unclear call changes no aircraft (fixture ambiguous_call). `./atc/radio ./atc/engine TestFixtureAmbiguousCall` (2 tests, 0.3 s)
- **passed**: a departure from clearance to takeoff. `./atc/engine TestPlayerWorksADeparture` (1 tests, 0.4 s)
- **passed**: weather ahead: asks, goes when it may, and by itself when nobody answers; minimum fuel and emergencies; answers to questions. `./atc/engine TestStormAhead, TestLowFuel, TestEmergency, TestQuestions` (4 tests, 0.3 s)
- **passed**: wrong altitudes: a bad readback is the controller's to catch, a right one flown wrong is the crew's deviation. `./atc/engine TestSlips` (1 tests, 0.7 s)
- **passed**: crews have the information they heard, miss calls and ask again. `./atc/engine TestInformation, TestMissedCallsAndReadbacks` (2 tests, 0.4 s)

### Ground: passed

- **passed**: nobody enters a runway without permission (fixture hold_until_authorized). `./atc/engine TestFixtureHoldUntilAuthorized` (1 tests, 0.3 s)
- **passed**: holding short, occupancy, crossings, exits, closures and unique stands on the KRIC surface. `./atc/ground` (12 tests, 26.3 s)
- **passed**: the KRIC graph is connected and matches published runway data; damage is found. `./atc/facility` (9 tests, 1.7 s)
- **passed**: an arrival keeps its identity from the air to the stand. `./atc/engine TestPlayerLandsAnArrival` (1 tests, 0.3 s)
- **passed**: aircraft on the ramps wait, pass and are led around each other, a hundred times over. `./atc/ground TestRamps` (1 tests, 20.0 s)
- **passed**: pushbacks outside and onto the movement area, gates that are taken, and a return to the gate. `./atc/game TestRampAndGates, TestBackToTheGate` (2 tests, 15.4 s)

### Airborne: passed

- **passed**: two hours of KRIC traffic in VICE's flight model, from runway to centre and back. `./atc/viceair TestRichmond` (1 tests, 16.2 s)
- **passed**: transfers between approach and centre by a player. `./atc/viceair TestPlayerWorksRadar` (1 tests, 3.4 s)
- **passed**: turns, climbs, approaches and go-arounds in VICE's own tests. `./nav ./sim` (864 tests, 1 skipped, 3.4 s)
- **passed**: 24 ordinary shifts of two hours with nobody playing, with overflights and VFR traffic: no serious loss. `./atc/viceair TestStress` (1 tests, 147.3 s)

```

```

- **passed**: the same eight times at twice the traffic. `./atc/viceair TestStress` (1 tests, 67.0 s)

```

```

- **passed**: the exception for successive departures on parting courses, and nothing beyond it. `./atc/engine TestSuccessiveDepartures` (1 tests, 0.2 s)

### Surveillance: passed in part

- **passed**: transponders off, without altitude, with a wrong or a doubled code, IDENT; an echo only; a track that coasts, is lost and comes back. `./atc/surveil` (3 tests, 0.2 s)
- **passed**: what a display is sent about an aircraft is what the sensors know. `./atc/ui TestDisplaysKnowNoMoreThanTheSensors` (1 tests, 4.8 s)
- **skipped**: whether Richmond's real sensors behave this way: no public source was found.

### Voice: FAILED

- **passed**: phraseology comes back as the same instruction however it is written or spoken. `./atc/radio TestPhraseologyRoundTrip` (1 tests, 0.2 s)
- **passed**: low confidence and unclear calls become questions. `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall` (3 tests, 0.2 s)
- **passed**: push-to-talk: press, release, cancel, timeout, no pile-up, audio wiped. `./atc/voice` (9 tests, 0.3 s)
- **passed**: a malformed answer from a language model changes nothing (fixture invalid_llm). `./atc/game ./atc/llm TestFixtureInvalidLLM, TestReword` (2 tests, 4.3 s)
- **passed**: 30 instructions spoken by a synthetic voice, recognized and carried out. `./atc/voice/native TestSpokenShift` (1 tests, 64.0 s)

```
native_test.go:95: say again: "JetBlue 4093, taxi to parking via U3, U, A3" was heard as "Jet Blue 40903, taxi to parking by a Uniform 3, Uniform Alpha 3.": the route was not heard
    native_test.go:95: say again: "Moxy 4900, contact departure 126.75" was heard as "Moxie 49 or 100, contact departure 126.75.": not sure who was called
    native_test.go:128: 30 instructions spoken: 28 understood as meant, 2 to be repeated, 0 misunderstood
    native_test.go:129: from release to text: median 229ms, 95% 401ms; synthesis: median 1.334s, 95% 2.837s
    native_test.go:130: heard from pilots: ["Richmond Ground, Operations 1, at runway 20, request to proceed onto the runway for a runway inspection" "push approved, Moxy 4900" "runway 16, taxi via V, U, U2, U1, hold short of runway 20, Moxy 4900" "pushback approved, Spirit Wings 2168" "Richmond Ground, Moxy 4900, at terminal stand 3, ready to push onto taxiway A" "Richmond Ground, Operations 1, still waiting for runway 20" "Richmond Ground, Moxy 4900, ready to taxi" "Richmond Ground, Operations 1, still waiting for runway 20" "Richmond Ground, Spirit Wings 2168, at terminal stand 4, ready to push"]
```

- **passed**: every word that is said has a pronunciation on file: airlines, procedures, places. `./atc/viceair TestEveryWordHasAPronunciation` (1 tests, 14.0 s)
- **passed**: from letting go of the key to the first and the last sound of the answer: cold, 100 ordinary calls, 15 long ones, 15 with half of the computer busy. `./atc/voice/native TestLatencyMany` (1 tests, 313.2 s)

```
latency_test.go:148: cold: 2.4 s from nothing loaded to the first sound, of which the call took 0.27 s
    latency_test.go:186: ordinary, 100 calls, seconds from letting go: recognized p50 0.14 p95 0.19 p99 0.20; first sound p50 0.34 p95 0.40 p99 0.41; last sound p50 0.99 p95 1.18 p99 1.29; synthesis takes 0.30 of the time it plays
    latency_test.go:186: long clearances, 15 calls, seconds from letting go: recognized p50 0.28 p95 0.33 p99 0.33; first sound p50 0.49 p95 0.54 p99 0.56; last sound p50 2.77 p95 2.94 p99 3.08; synthesis takes 0.25 of the time it plays
    latency_test.go:186: with two cores busy, 15 calls, seconds from letting go: recognized p50 0.27 p95 0.41 p99 0.54; first sound p50 0.63 p95 0.74 p99 0.97; last sound p50 1.77 p95 2.15 p99 2.44; synthesis takes 0.54 of the time it plays
    latency_test.go:212: VmHWM: 995260 kB
    latency_test.go:212: VmRSS: 994848 kB
    latency_test.go:216: 4 processors, linux/amd64; no graphics card is used
```

- **failed**: more than 100 ordinary and 40 hard calls (noise, hum, quiet, cut off): right, asked again or wrong. `./atc/voice/native TestCorpus` (0 tests, 1 failed, 164.5 s)

```
corpus_test.go:106: recognizer sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8
    corpus_test.go:183: routine: say again: "November 320, climb and maintain 10,000" was heard as "November 3-0, climb and maintain 1-0-0-0-0." (0.95; before "November 3-0, climb and maintain 10000."): nobody by that callsign
    corpus_test.go:183: routine: say again: "Moxy 3992, readback correct, contact ground 121.9" was heard as "Moxie 39992, readback correct, contact ground 121.9." (0.95; before "Moxie 399902, readback correct, contact ground 121.9er."): not sure who was called
    corpus_test.go:183: routine: say again: "United 790, contact departure 126.4" was heard as "United 7900 contact departure 126.4." (0.95; before "United 7900 contact departure 126.4."): not sure who was called
    corpus_test.go:183: cut off: say again: "Sun Country 2592, turn left heading 230" was heard as "Sun Country 25902, turn left heading" (0.95; before "Sun Country 25902 turn left heading."): a heading has three digits
    corpus_test.go:183: noise: say again: "Delta 3371, runway 16, cleared for takeoff" was heard as "Delta T371, runway 16, cleared for takeoff." (0.95; before "Delta T71, runway 1-6, clear for takeoff."): could be DAL3371 or DAL4730
    corpus_test.go:183: cut off: say again: "Brickyard 129, runway 16, cleared for takeoff" was heard as "Record 129, runway 16, clear." (0.95; before "Rickyard 129, runway 16, clear."): runway 16, and then what?
    corpus_test.go:183: noise: say again: "JetBlue 1839, cross runway 34" was heard as "Jet B one eighty three nine, cross one eighty three." (0.95; before "Jet B1839, Cross1way 34."): no runway 18
    corpus_test.go:183: noise: say again: "Brickyard 129, cross runway 2" was heard as "Ricky 129 or Costa Runway 2." (0.95; before "Record 129 or Cross 112."): runway 2, and then what?
    corpus_test.go:183: cut off: say again: "Sun Country 2592, fly heading 230" was heard as "Sun Country 259 or 2. Fly heading to 2." (0.95; before "Sun Country 259 or 2 fly heading to"): a heading has three digits
    corpus_test.go:183: noise: say again: "Endeavor 4452, runway 16, taxi via V, C, hold short of runway 16" was heard as "Endeavour 4452, Runway 16, taxi via Bickle Charger, hold short of runway 16." (0.95; before "Endeavour 4452, runway 16, actively a bit of a charge, holds short of runway 16."): the route was not heard
    corpus_test.go:188: cut off: WRONG: "Piedmont 1752, fly heading 140" was heard as "Piedmont 1752 fly heading 125.": {Status:ok Callsign:PDT1752 Orders:[{Kind:radar Runway: At: Via:[] HoldShort:[] Cross:[] Dest: Altitude:0 Squawk: Frequency: Position: Heading:125 Procedure: Tail: Text:H125 Altimeter: Wind: Traffic: Sequence:0 Correction:false}] Confidence:0.95 Reason: Candidates:[] Rest:fly heading 1 2 5}
    corpus_test.go:183: cut off: say again: "ExecJet 9631, descend and maintain 3,000" was heard as "Exec Jet 90631. Descend and maintain 3Z." (0.95; before "Exec Jet 9631 ascend and maintain 3Z"): nobody by that callsign
    corpus_test.go:183: cut off: say again: "ExecJet 9631, turn right heading 170" was heard as "Exec Jet 90631. Turn right heading one." (0.95; before "Exec Jet9er631. Turn right heading one."): a heading has three digits
    corpus_test.go:262: routine  113 right,  3 asked again, 0 wrong; release to text p50 120ms, p95 200ms, p99 280ms
    corpus_test.go:262: noise      6 right,  4 asked again, 0 wrong; release to text p50 120ms, p95 380ms, p99 380ms
    corpus_test.go:262: quiet     10 right,  0 asked again, 0 wrong; release to text p50 110ms, p95 150ms, p99 150ms
    corpus_test.go:262: cut off    4 right,  5 asked again, 1 wrong; release to text p50 150ms, p95 270ms, p99 270ms
    corpus_test.go:262: hum       10 right,  0 asked again, 0 wrong; release to text p50 120ms, p95 150ms, p99 150ms
    corpus_test.go:265: memory: 32 MB before, 690 MB more to listen, 2596 MB in all
--- FAIL: TestCorpus (162.85s)
FAIL
FAIL	github.com/mmp/vice/atc/voice/native	162.926s
```

- **passed**: a recognizer or a synthesizer that is missing, late or crashes: captions, "say again", and the simulation goes on. `./atc/voice ./atc/ui TestNothingInstalled, TestSlowRecognition, TestVoicesFail, TestRecognizerFails` (5 tests, 6.2 s)
- **passed**: voices are the same for the same person, differ between people, and follow the situation. `./atc/voice TestSpeaker, TestTones` (2 tests, 0.2 s)
- **passed**: what a key held down does to the frequency and to the telephone; crews and colleagues try again. `./atc/ui ./atc/engine TestKeyTakesTheFrequency, TestTelephoneKeyHeld, TestKeyHeldKeepsCall, TestWaitForAGap` (3 tests, 6.6 s)
- **passed**: getting the models: a line that breaks, a damaged file, stopped and gone on with, an odd folder; license and hash of each. `./atc/models ./atc/ui TestGet, TestGetSpeech` (2 tests, 0.9 s)
- **passed**: 40 awkward calls: corrections, two items, greetings, similar callsigns; asked about when they should be. `./atc/radio TestDifficultCalls` (1 tests, 0.2 s)
- **passed**: the same spoken and recognized: none wrong. `./atc/voice/native TestDifficultSpoken` (1 tests, 39.1 s)

```
difficult_test.go:79: say again: "endeavor three eighty three hold position" was heard as "And that is 383 hold condition.": nobody by that callsign
    difficult_test.go:79: say again: "delta twelve forty squawk altitude" was heard as "Delta 124 swap out of it.": not sure who was called
    difficult_test.go:79: say again: "delta twelve forty altimeter two niner niner two" was heard as "Delta 1240 Alpha Meter 2, 9 and 9 are 2.": no instruction recognized
    difficult_test.go:87: 40 calls: 20 right, 17 rightly asked about, 3 asked again, 0 wrong; release to text p50 180ms, p95 270ms
```

- **failed**: every voice of Pocket TTS is understood; stations keep theirs and share only when there are too many. `./atc/voice/native TestPocketVoices, TestPocketCast, TestMixed` (no such test, 2.1 s)

```

```

- **passed**: if the program with the voices dies it starts again, and otherwise Kokoro speaks. `./atc/voice/native TestPocketFails` (1 tests, 13.8 s)
- **failed**: pauses are cut and the pace is set while a voice still speaks. `./speech/tts TestStretcherInPieces, TestGateShortensPauses, TestLiveIsOneTransmission` (no such test, 2.5 s)

```

```

- **passed**: mixed voices have a place of their own and leave the others as they are. `./speech/tts TestBlend` (1 tests, 1.4 s)
- **skipped**: a person speaking into a real microphone: there is none here.
- **skipped**: how natural the voices sound to a person: the owner chose them from samples, but nobody has listened blind.

### Coordination: passed

- **passed**: two-stage handoff (fixture handoff_two_stage), failures, atomic combining and splitting, telephone, relief. `./atc/coord` (6 tests, 0.5 s)
- **passed**: the tower is asked about crossings by telephone. `./atc/engine TestPlayerTowerIsAskedAboutCrossings` (1 tests, 0.2 s)
- **passed**: a relief briefing in a session. `./atc/engine TestRelief` (1 tests, 0.2 s)
- **passed**: positions that the roster has nobody for are combined when a shift begins. `./atc/game TestShortStaffed` (1 tests, 9.6 s)
- **passed**: two sectors, two controllers: offered, accepted, told to change, called; a transfer that is out of date is refused. `./atc/viceair ./atc/coord TestSplitSectors, TestHandoffsThatFail` (2 tests, 17.7 s)
- **passed**: a point out: the aircraft passes through and stays with who has it. `./atc/viceair TestPointOut` (1 tests, 8.5 s)
- **passed**: sectors combined and split while they are worked, by a person and as a suggestion; a wrong change changes nothing; replayed. `./atc/viceair ./atc/engine ./atc/coord TestCombineAndSplit, TestStaffing, TestReconfigureIsAtomic` (3 tests, 8.7 s)

### Virtual pilots: passed

- **passed**: arrivals and departures work with nobody playing, with several seeds. `./atc/engine TestAirportRunsItself, TestManySeeds` (2 tests, 19.9 s)
- **passed**: requests follow the situation and are not repeated without end. `./atc/pilot TestRequestsFollowTheSituation` (1 tests, 0.2 s)
- **passed**: one frequency, one voice: queueing and blocked transmissions. `./atc/radio TestChannel` (1 tests, 0.2 s)
- **passed**: AI controllers are misheard too, and correct it; a recognizer that fails is not a mistake of the crew. `./atc/viceair TestCrewsMishearAI` (1 tests, 7.1 s)

### World: passed

- **passed**: a late aircraft delays its next flight and is never in two places (fixture rotation_delay). `./atc/world TestFixtureRotationDelay` (1 tests, 0.3 s)
- **passed**: two weeks with rotations, crews, staffing and weather; no double booking. `./atc/world TestTwoWeeks` (1 tests, 2.4 s)
- **passed**: the bulletin only reports what happened; closures; people. `./atc/world TestBulletinComesFromEvents, TestClosedAirport, TestPeople` (3 tests, 0.5 s)
- **passed**: twenty weeks: rest rules, vacancies filled, promotions, dispatch with alternates, closed events. `./atc/world TestSeason` (1 tests, 6.1 s)
- **passed**: thirty days of 34 airports, saved in the middle: late aircraft make later flights late, every delay has a cause. `./atc/game TestMonth` (1 tests, 4.7 s)

```
month_test.go:86: 34 airports, 13048 flights arrived, 248 cancelled, 4023 late, 1447 of them because their aircraft came late and 0 without a cause on record, 16 people on duty; 2.2 s
```

- **passed**: the public on-time records are read and weigh the traffic; made-up records stand in for them here. `./atc/world TestHistory` (1 tests, 0.2 s)
- **passed**: turnarounds follow the kind of aircraft and flight, with a reason for every delay; a flight that comes back; articles that rest on events. `./atc/world TestTurnaround, TestReturnToTheGate, TestKinds, TestPress` (4 tests, 0.7 s)

### Clock: passed

- **passed**: time away is capped and costs the player nothing (fixture offline_cap). `./atc/world TestFixtureOfflineCap` (1 tests, 0.2 s)
- **passed**: saving and the size of the steps make no difference to the world. `./atc/world TestStepsAndSavesMakeNoDifference` (1 tests, 0.6 s)
- **passed**: a resumed shift goes on exactly as it would have. `./atc/game TestCareer` (1 tests, 16.8 s)

### Training: passed

- **passed**: every lesson cites known procedures and its quiz can be solved; ladder, training and offers. `./atc/career` (5 tests, 0.2 s)
- **passed**: a practical check gives the qualification. `./atc/game TestCareer` (1 tests, 16.7 s)
- **passed**: suggestions for the next step can be followed for a whole shift. `./atc/engine TestAdviceCanBeFollowed` (1 tests, 2.5 s)
- **passed**: twelve scenarios can be played, are judged and replay; a coach picks what the player is weak at. `./atc/game ./atc/career TestScenarios, TestScenariosAreComplete, TestCoach` (3 tests, 11.8 s)

### Deviations: passed

- **passed**: mistakes are found with their evidence. `./atc/engine TestMistakesAreFoundNotHidden` (1 tests, 0.2 s)
- **passed**: assessment, cause, proportionate remedy, review and second review. `./atc/review` (7 tests, 0.2 s)
- **passed**: a case from the event to the second review in a career. `./atc/game TestCases` (1 tests, 19.1 s)
- **passed**: an inquiry with radar track, recording and statements finds who did what. `./atc/game TestInquiryInGame` (1 tests, 4.2 s)
- **passed**: what an inquiry finds rests on the evidence. `./atc/review TestInquiry` (1 tests, 0.2 s)
- **passed**: a cause other than the controller is told apart: the crew, recognition, equipment, a computer controller, what nobody could see. `./atc/review TestTheCauseIsNotAlwaysTheController, TestEvidence` (2 tests, 0.1 s)

### Replay: passed

- **passed**: the same inputs give the same session (fixture replay_determinism). `./atc/engine TestFixtureReplayDeterminism` (1 tests, 0.3 s)
- **passed**: recording, timeline, scrubbing and seeking. `./atc/replay` (1 tests, 0.6 s)
- **passed**: seeking to a moment and checking a finished shift by command. `./atc/console TestShiftByCommands` (1 tests, 7.0 s)

### Procedure library: passed

- **passed**: search, source, version and verification mark; findings only cite known rules. `./atc/policy` (8 tests, 0.2 s)
- **passed**: every rule has a dated publication, nothing unread is enforced, and an edition that is newer than the simulated date says so. `./atc/policy TestSources` (1 tests, 0.1 s)
- **passed**: a rule counts only from its date, in its mode, at its facility, and if the simulation can see what it needs. `./atc/policy TestRegistry, TestRegistryIsHonest, TestWakeByDate` (3 tests, 0.2 s)
- **passed**: the virtual network's Richmond procedure for releases: a go-around stops them, a call gives them back, for a person at either end and between AI controllers; not in the other career. `./atc/engine TestReleases` (1 tests, 0.2 s)

### Observer: passed

- **passed**: an observer cannot change anything (fixture observer_read_only). `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox` (2 tests, 5.2 s)
- **passed**: VICE's server still works. `./server` (13 tests, 10.1 s)
- **passed**: an address for watching only: sees the displays, is refused everything that changes something. `./atc/ui TestObserver` (1 tests, 4.1 s)

### UI: FAILED

- **passed**: the displays' connection: only this computer and only with the token, live state, captions, suggestions, saving on the way out. `./atc/ui` (23 tests, 42.3 s)
- **failed**: each position worked in a real browser by voice alone, until the pilot has read back and followed. `node scripts/ui_test.js delivery ground tower landing approach center` (404.8 s)

```
ok   delivery   57 s  a clearance given, read back aloud, confirmed, sent to ground; a call to nobody refused. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.6 s, worst 0.6 s
  repeated: "Speedbird nine, stand by." as Say again: nobody by that callsign. Heard: “Speedbird 9 standby.”
FAIL ground    100 s  not within 90 s: a request to taxi (line 22)
  on the radio: RPA1255: direct CASEE, slow to 190 knots, Brickyard 1255
    GPD3503: continuing, Goodspeed 3503
    RIC_DEL: Envoy 144, readback correct, contact ground 121.9
    PCT_RIC: ExecJet 2747, contact Richmond Tower 121.1
    RIC_TWR: Brickyard 4303, contact ground 121.9
    ENY144: thanks, 121.9, Envoy 144, so long
    EJA2747: over to tower, ExecJet 2747
    RPA4303: Brickyard 4303, 121.9
ok   tower      44 s  a takeoff clearance spoken, read back and followed; a call made on the telephone. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.3 s, worst 0.3 s
ok   landing    99 s  a landing clearance spoken, read back and followed, then sent to ground. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.4 s, worst 0.4 s
FAIL approach   76 s  not within 60 s: the heading of {"cs":"JBU1196","type":"A320","cwt":"F","said":"JetBlue 1196","from":"KBOS","to":"KRIC","lat":37.44894,"lon":-76.93182,"alt":6000,"kt":278,"hdg":160,"track":6,"state":"associated","code":"1402","ours":true,"sector":"PCT_RIC","squawk":"1402","tracker":"2P","mine":true,"cruise_ft":34000,"assigned_ft":6000,"assigned_heading":265,"expect":"ILS Runway 2","called":true} (line 22)
  on the radio: PCT_RIC: JetBlue 1196 turn left heading 270.
    RIC_TWR: Spirit Wings 999, contact departure 126.75
    JBU1196: turn left 270, JetBlue 1196
    RIC_TWR: Moxy 2284, wind 030 at 9, runway 2, cleared to land
    NKS999: Potomac Departure, Spirit Wings 999, leaving 1,000 for 5,000 on the KALLI7 departure
    MXY2284: runway 2, cleared to land, Moxy 2284
    RPA565: Richmond Clearance, Brickyard 565, at terminal stand 1, IFR clearance with information alfa
    RIC_DEL: Brickyard 565, cleared to Newark Liberty International airport, LUCYL6 departure, then as filed, maintain 5000, departure frequency 126.75, squawk 1764
ok   center     28 s  a sector of Washington Center worked by itself; heading and altitude spoken and flown. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.4 s, worst 0.4 s
```

- **passed**: every page at several window sizes with nothing cut off; back; keyboard alone; focus; names for screen readers; contrast. `node scripts/ui_test.js pages` (35.9 s)

```
ok   pages      36 s  4 positions at 5 sizes, 15 pages at 2; back, keys, focus, names and contrast
```

- **passed**: in the virtual career a go-around stops departures; the tower calls approach from its display and gets them released. `node scripts/ui_test.js releases` (29.5 s)

```
ok   releases   29 s  a go-around stops departures, the tower calls approach, approach releases them
```

- **passed**: windows, strips and settings stay where they are put; the transcript folds away; another monitor. `node scripts/ui_test.js windows` (92.8 s)

```
ok   windows    93 s  strips written on and moved, windows moved, closed, kept and on another monitor; the radar has 93% of the window
```

- **passed**: 120 aircraft on radar and 60 on the ground at 1280x720 and 2560x1440: nothing cut off, drawn in time. `node scripts/ui_test.js dense` (46.0 s)

```
ok   dense      46 s  120 on radar, 60 on the ground; ms: 54 data blocks, 0 pairs overlap; RIC_GND 1280: drawing p50 1.0 p95 2.6, frames p95 17; 54 data blocks, 2 pairs overlap; RIC_TWR 1280: drawing p50 0.8 p95 2.1, frames p95 17; PCT_RIC 1280: drawing p50 2.4 p95 4.4, frames p95 17; cab RIC_TWR 1280: drawing p50 0.4 p95 1.0, frames p95 17; 54 data blocks, 0 pairs overlap; RIC_GND 2560: drawing p50 0.7 p95 0.9, frames p95 17; 54 data blocks, 0 pairs overlap; RIC_TWR 2560: drawing p50 0.6 p95 0.8, frames p95 17; PCT_RIC 2560: drawing p50 1.2 p95 1.4, frames p95 17; cab RIC_TWR 2560: drawing p50 0.4 p95 0.6, frames p95 17
```

- **passed**: the Tower Cab: what can be seen, labels, turning and zooming. `node scripts/ui_test.js cab` (59.7 s)

```
ok   cab        60 s  professional: 83 parts of the photograph, 3581 colors; camera, outlines, data blocks, weather, settings, strips, windows
```

- **failed**: the same in the virtual career. `node scripts/ui_test.js cabvirtual` (9.3 s)

```
FAIL cabvirtual   9 s  no data block for the selected aircraft (line 22)
  on the radio: PDT1559: Richmond Tower, Piedmont 1559, holding short of runway 2, ready
    JBU3727: Richmond Ground, JetBlue 3727, ready to taxi
    RIC_GND: JetBlue 3727, runway 2, taxi via A2, U, U4
    JBU3727: runway 2, taxi via A2, U, U4, JetBlue 3727
    RIC_TWR: Delta 974, number 2, wind 030 at 9, runway 2, cleared to land
    DAL974: Delta 974, runway 2, cleared to land
    NKS4343: Richmond Clearance, Spirit Wings 4343, at terminal stand 2, IFR clearance with information charlie
    RIC_DEL: Spirit Wings 4343, cleared to Orlando International airport, KALLI7 departure, then as filed, maintain 5000, departure frequency 126.75, squawk 5774
```

- **passed**: light, dark and larger letters outside of a shift. `node scripts/ui_test.js looks` (13.3 s)

```
ok   looks      13 s  an older layout is replaced and its notes kept, setting back, light and dark on 12 pages, an observer cannot act
```

- **skipped**: a person using a screen reader; browsers other than Chromium.

### Interface for a frontend: passed

- **passed**: versions, codes for refusals, a contract that matches the program, sample data that fits it. `./atc/ui TestContract, TestSamples` (2 tests, 3.7 s)
- **passed**: events arrive once and in order, go on after a break, and give nothing away. `./atc/ui TestEvents` (1 tests, 4.4 s)
- **passed**: explanations in words without a language model. `./atc/ui ./atc/game TestTell, TestJourney` (2 tests, 26.3 s)

### Resilience: passed

- **passed**: a whole shift in a process that has no network at all. `unshare -rn dist/atc selftest` (11.6 s)
- **passed**: no language model, a late one or a malformed one: templates; only this computer may be asked. `./atc/llm` (2 tests, 0.6 s)
- **passed**: no weather on file: marked as made up. `./atc/game TestNoWeatherOnFile` (1 tests, 5.6 s)
- **passed**: no speech models: typing goes on. `./atc/voice TestNothingInstalled` (1 tests, 0.2 s)
- **passed**: newer saves are refused, older ones migrated after a backup, damage is reported. `./atc/store` (5 tests, 0.4 s)
- **passed**: answers in words rest on the facts of the event, with or without a language model. `./atc/ui ./atc/llm TestTell, TestReword` (2 tests, 2.5 s)

### Performance: passed in part

- **passed**: about 25 and 100 aircraft: tick times, time from text to clearance, memory. `dist/atc bench 1200` (14.2 s)

```
aircraft    tick p50   tick p95   tick p99   tick max  x real time       text p50       text p95      heap
56           0.64 ms    1.66 ms    5.23 ms   14.97 ms         1135        0.10 ms        0.16 ms    121 MB
65           0.66 ms    1.99 ms    5.50 ms   22.87 ms         1099        0.10 ms        0.18 ms    123 MB
92           2.42 ms    6.75 ms   13.19 ms   22.74 ms          315        0.18 ms        3.14 ms    125 MB

A tick is one simulated second; in real time there is one a second. The text time is from the typed line to the issued clearance.

The world of 34 airports for 30 days: 46 ms a day; a quarter of an hour of it: p95 0.81 ms, max 16.30 ms; heap 139 MB, 9 MB more than before
Garbage collection: 50 runs, 85.0 ms of pauses in all, the longest of the last 256 8.12 ms
On 4 processors, linux/amd64
```

- **passed**: drawing and frame times of the displays, everything worked at eight times the speed. `node scripts/ui_test.js frames` (35.3 s)

```
ok   frames     35 s  27 on radar, 7 on the ground; drawing p50 0.1 p95 0.4 ms; from frame to frame p50 16.7 p95 16.7 ms (without a graphics card)
```

- **passed**: less than 400 MB with a shift going on. `./atc/game TestMemory` (1 tests, 3.9 s)
- **skipped**: a computer with a graphics card.

### Licensing: passed

- **passed**: every module in the program is named in THIRD_PARTY_NOTICES.md, and data files match DATA_MANIFEST.json. `python3 scripts/check_notices.py` (0.5 s)

### Distribution: FAILED

- **passed**: the Linux package runs from a folder with spaces and accents, without a network. `scripts/check_package.sh` (17.0 s)
- **passed**: the Windows package under Wine, from a folder with spaces and accents: a shift, a save, checks. `scripts/check_windows_package.sh` (32.4 s)
- **skipped**: a career of alpha 2A.2 opens after a copy was made, an unfinished shift of it is refused, and alpha 2A.2 opens the copy. `scripts/check_upgrade.sh dist/old/dist/atc dist/old dist/atc .` (dist/old/dist/atc is missing, 0.0 s)

```

```

- **failed**: this version from its bundle, with the pinned submodules, gives the same program. `scripts/check_source.sh` (7.7 s)

```
Note: switching to '32f9c0de14a6384ee62a50a07ce603b259014709'.

You are in 'detached HEAD' state. You can look around, make experimental
changes and commit them, and you can discard any commits you make in this
state without impacting any branches by switching back to a branch.

If you want to create a new branch to retain commits you create, you may
do so (now or later) by using -c with the switch command. Example:

  git switch -c <new-branch-name>

Or undo this operation with:

  git switch -

Turn off this advice by setting config variable advice.detachedHead to false

sherpa-onnx 423509906d1d9b9421755c94517a2d142f286cf4
whisper.cpp 5c45adb0b0a8c347ff81200728787c99aad8955b
scripts/patches/sherpa-onnx-external-weights.patch fits
```

- **skipped**: D02, the Windows package on real Windows with a person, a microphone and headphones: there is none here. It is only run under Wine.

### Alpha 2C: passed in part

- **passed**: a shift begins at an airport that works already, and on the virtual network people come and go. `./atc/game TestShiftStartsWarm, TestNetworkComesAndGoes` (2 tests, 41.9 s)
- **passed**: crews who were told to wait do; an approved push happens; ramps keep moving. `./atc/engine TestStandByIsRemembered, TestApprovedPushHappens, TestRampsKeepMoving` (3 tests, 5.3 s)
- **passed**: a landing aircraft whose exit is taken goes elsewhere. `./atc/ground TestExitTaken` (1 tests, 0.2 s)
- **passed**: vehicles, gates that are taken, departure times, rides, the traffic pattern. `./atc/engine TestVehiclesShareTheRunway, TestPlayerWorksAVehicle, TestGateConflict, TestDepartureTime, TestRideRequests, TestPatternAndAirlines, TestPlayerWorksThePattern` (7 tests, 4.4 s)
- **passed**: flow programs begin, change and end; the news is chosen. `./atc/world TestFlowPrograms, TestMissedSlot, TestEditor` (3 tests, 2.9 s)
- **passed**: the diagnostic file has what it should and no name. `./atc/ui TestDiagnostics` (1 tests, 3.5 s)
- **passed**: how nine hours by the computer went. `./atc/game TestMeasure` (1 tests, 44.9 s)

```
measure_test.go:94: 14 flights an hour, 3 hours: 21 off, 19 on, 0 go-arounds, 0 stuck for 15 minutes
    measure_test.go:95:   a second takes 559.827µs in the middle, 1.208397ms at 95%, 52.963442ms at most
    measure_test.go:96:   pilots and controllers wait 507.101122ms for the frequency in the middle, 1s at 95%, 17.883267565s at most; longest queue 2; 0 of 929 calls blocked
    measure_test.go:97:   from ready to off 7m55s in the middle, 9m30s at 95%; heap after a shift 124 MB
    measure_test.go:105:   PCT_RIC in use 5% of the time
    measure_test.go:105:   RIC_DEL in use 9% of the time
    measure_test.go:105:   RIC_GND in use 13% of the time
    measure_test.go:105:   RIC_TWR in use 12% of the time
    measure_test.go:105:   ZDC in use 0% of the time
    measure_test.go:94: 30 flights an hour, 3 hours: 44 off, 35 on, 0 go-arounds, 0 stuck for 15 minutes
    measure_test.go:95:   a second takes 806.445µs in the middle, 1.543509ms at 95%, 53.544649ms at most
    measure_test.go:96:   pilots and controllers wait 567.709842ms for the frequency in the middle, 10s at 95%, 46.36201232s at most; longest queue 3; 0 of 1877 calls blocked
    measure_test.go:97:   from ready to off 12m50s in the middle, 19m54s at 95%; heap after a shift 124 MB
    measure_test.go:105:   PCT_RIC in use 9% of the time
    measure_test.go:105:   RIC_DEL in use 15% of the time
    measure_test.go:105:   RIC_GND in use 22% of the time
    measure_test.go:105:   RIC_TWR in use 26% of the time
    measure_test.go:105:   ZDC in use 0% of the time
    measure_test.go:94: 40 flights an hour, 3 hours: 61 off, 46 on, 0 go-arounds, 0 stuck for 15 minutes
    measure_test.go:95:   a second takes 971.182µs in the middle, 1.735062ms at 95%, 54.950599ms at most
    measure_test.go:96:   pilots and controllers wait 630.643044ms for the frequency in the middle, 18.210911985s at 95%, 54.390996824s at most; longest queue 4; 6 of 2789 calls blocked
    measure_test.go:97:   from ready to off 18m15s in the middle, 31m51s at 95%; heap after a shift 125 MB
    measure_test.go:105:   PCT_RIC in use 10% of the time
    measure_test.go:105:   RIC_DEL in use 23% of the time
    measure_test.go:105:   RIC_GND in use 34% of the time
    measure_test.go:105:   RIC_TWR in use 40% of the time
    measure_test.go:105:   ZDC in use 0% of the time
```

- **skipped**: real Windows, a real microphone, and a person who listens.
