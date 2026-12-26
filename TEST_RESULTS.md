# After alpha 3.1: what can be said, and readbacks

Run on 2026-12-26 on the working copy after tag `alpha-3.1`. The whole matrix below was not repeated; every Go package that changed was, and what failed was mended and run again.

| Checked | Result |
|---|---|
| 222 things that a controller says, written down (`atc/radio/testdata/phrases.txt`) | each is taken for what it means |
| 216 of them said by a synthetic voice, every other one in noise, and recognized, in eight parts while faults were being mended | 168 right, 12 rightly asked about, 32 answered with "say again"; 4 not as meant. Of those, one lost an intersection and is mended, and three do no harm. In a first run "readback incorrect" was once taken for "readback correct", which is mended too |
| a session at each position, every phrase said to an aircraft there | understood, on the last code: Delivery 31 of 31, Ground 47 of 48, Tower 47 of 49, Approach 78 of 85, Center (sector 52) 70 of 85. Most of the rest cannot be done there: a climb to below the aircraft, a landing at a center, a fix that is not on the route. Five ILS phrases at the center get no answer at all from the crew |
| the telephone, 7 subjects to each neighbour, and calls that come in | from Delivery, Ground, Tower, Approach and center sector 32: all 98 calls answered. Sector 52 has no other position, so nobody can be called there. You can no longer call yourself, and whoever you call waits 15 s for you to begin |
| page tests delivery, ground, tower, landing, approach, center, by voice | passed in the end. Ground failed once (a push blocked by traffic) and tower twice (no departure came; the telephone hung up, which is mended). **Landing failed twice in five runs:** once no arrival had come in time, and once the aircraft was not off the runway in time, for which no reason was found; then it passed three times in a row |

**Not run:** the other page tests, the Windows package, a person's voice.

# Test results of alpha 3

This is the whole matrix as it ran once on commit 24d4ff4: **142 passed, 2 failed, 11 skipped**. Then the failures were dealt with, and only they were run again. The whole matrix was not repeated on the final commit.

| What failed | Why | Afterwards |
|---|---|---|
| the Tower Cab in the virtual career | a real fault, seen since 2C: an aircraft that had arrived and was parked was unselected as soon as it was clicked, because it has no strip any more | mended; the test now looks for such an aircraft; passed 7 times in a row |
| windows, strips and settings | the test waited 90 s for three calls at Delivery at once, and that day there were two | it waits 150 s; passed |

Run by hand on the same program: the upgrade of a career from alpha 2C, `ATC_MEASURE=1 go test ./atc/game -run TestMeasure`, page test *frames*, a real language model ([ALPHA3_REPORT.md](ALPHA3_REPORT.md), section 4). Page test *dense* passed 4 times in 5; once the Tower Cab took 16 to 98 ms for a picture.

**Never run:** real Windows, a real microphone, a graphics card, a person who listens or learns (A3-22 in part, A3-24).

The results of earlier versions are in the history of this file (tags `alpha-2c`, `alpha-2b.2`, `alpha-2a.2`, `alpha-1`).

Commit 24d4ff4a94754b761b83ede304d7b25324bb4ae7, 2026-12-26 09:29 UTC. Intel(R) Xeon(R) Processor @ 2.30GHz, 4 processors, 16473148 kB of memory, no graphics card. go version go1.27.5 linux/amd64; Linux 6.18.44-fc-v5705.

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
| UI | FAILED |
| Interface for a frontend | passed |
| Resilience | passed |
| Performance | passed in part |
| Licensing | passed |
| Distribution | passed in part |
| Alpha 2C | passed in part |
| Alpha 3, the academy | passed in part |

| Number | Result | Checked by |
|---|---|---|
| A3-02 | passed | `./atc/game TestExamsKeepQuiet, TestLadder, TestSolo` |
| A3-03 | passed | `node scripts/ui_test.js teaching` |
| A3-04 | passed | `node scripts/ui_test.js editing`; `./atc/game TestExercises` |
| A3-05 | passed | `./atc/game TestExercises` |
| A3-06 | passed | `./atc/game TestExercises` |
| A3-07 | passed | `./atc/game TestExercises` |
| A3-08 | passed | `./atc/game TestExercises`; `./atc/game TestWrongPlanCleared, TestTwoSolutions, TestWhoseMistake` |
| A3-09 | passed | `./atc/game TestExercises` |
| A3-10 | passed | `./atc/game TestDemonstrationAndPractice` |
| A3-11 | passed | `node scripts/ui_test.js teaching` |
| A3-12 | passed | `node scripts/ui_test.js handover` |
| A3-13 | passed | `./atc/game TestTalk, TestLibrary, TestTalkInExam`; `./atc/llm ./atc/game TestInstruct, TestInjection, TestCloud, TestTalkWithModel` |
| A3-14 | passed | `./atc/game TestLessons`; `./atc/llm ./atc/game TestInstruct, TestInjection, TestCloud, TestTalkWithModel` |
| A3-16 | passed | `./atc/game TestWrongPlanCleared, TestTwoSolutions, TestWhoseMistake`; `./atc/game TestIndependent` |
| A3-17 | passed | `./atc/game TestExamsKeepQuiet, TestLadder, TestSolo`; `node scripts/ui_test.js exams` |
| A3-18 | passed | `./atc/game TestExamsKeepQuiet, TestLadder, TestSolo` |
| A3-19 | passed | `node scripts/ui_test.js exams`; `./atc/game ./atc/ui TestLessonIsKept, TestTransfer, TestClassroomPage` |
| A3-20 | passed | `./atc/game TestIndependent` |
| A3-21 | passed | `./atc/game TestStrangers, TestEvent, TestAcademyMail` |
| A3-23 | passed | `./atc/academy TestCurriculum` |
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
| U02 | FAILED | `node scripts/ui_test.js windows`; `node scripts/ui_test.js dense` |
| U03 | passed | `node scripts/ui_test.js pages` |
| U04 | FAILED | `node scripts/ui_test.js windows` |
| U05 | passed | `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox`; `./atc/ui TestObserver`; `./atc/ui TestContract, TestSamples`; `./atc/ui TestEvents`; `unshare -rn dist/atc selftest` |
| V01 | passed | `./atc/radio ./atc/engine TestFixtureAmbiguousCall`; `./atc/radio TestPhraseologyRoundTrip`; `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall`; `./atc/voice/native TestCorpus` |
| V02 | passed | `./atc/voice/native TestSpokenShift`; `./atc/voice/native TestCorpus` |
| V03 | passed | `./atc/voice ./atc/ui TestNothingInstalled, TestSlowRecognition, TestVoicesFail, TestRecognizerFails`; `./atc/models ./atc/ui TestGet, TestGetSpeech`; `python3 scripts/check_notices.py` |
| V04 | passed | `./atc/voice TestSpeaker, TestTones` |
| V05 | passed | `./atc/voice/native TestLatencyMany` |
| V06 | passed | `./atc/voice`; `./atc/ui ./atc/engine TestKeyTakesTheFrequency, TestTelephoneKeyHeld, TestKeyHeldKeepsCall, TestWaitForAGap`; `node scripts/ui_test.js delivery ground tower landing approach center` |
| V07 | passed | `./atc/viceair TestEveryWordHasAPronunciation` |

### Existing VICE: passed in part

- **passed**: VICE's own tests for the simulation, navigation, weather, scenarios, server and speech commands. `./sim ./nav ./wx ./scenario ./server ./speech/stt ./aviation/... ./traffic/...` (1247 tests, 1 skipped, 33.7 s)
- **passed**: VICE's scenario runner flies Richmond, landing south. `./vice -runsim "PCT/JRV - RIC South" -simseed 42` (7.9 s)
- **passed**: the same, north. `./vice -runsim "PCT/JRV - RIC North" -simseed 42` (7.6 s)
- **passed**: a server with a client attached over RPC (VICE's multiplayer), on this computer only. `dist/viceserver -smoketest 10s -port 0` (16.5 s)
- **skipped**: two people playing together through the graphical program: needs a display and people.

### World launch: passed

- **passed**: a new save in each mode, a shift, sign-off and reopening. `./atc/game TestModesAndRoles` (1 tests, 20.6 s)
- **passed**: lessons, a scheduled shift with a relief briefing, save and resume in the middle, sign-off, world and career updated. `./atc/game TestCareer` (1 tests, 17.0 s)
- **passed**: the same journey by typed commands, with the program closed in between. `./atc/console TestShiftByCommands` (1 tests, 7.9 s)
- **passed**: one career without a break: training, checks, shifts, a closed runway, saving and reopening, debriefing, exact replay, a week away. `./atc/game TestJourney` (1 tests, 27.7 s)

### Roles: passed

- **passed**: clearance, ground, tower and approach each have work to do. `./atc/game TestModesAndRoles` (1 tests, 22.2 s)
- **passed**: qualifications gate the positions, by mode. `./atc/policy TestQualificationGates` (1 tests, 0.2 s)
- **passed**: a player works approach on radar: handoffs, vectors, approach clearances. `./atc/viceair TestPlayerWorksRadar` (1 tests, 3.4 s)
- **passed**: a sandbox shift has no consequences. `./atc/game TestObserverAndSandbox` (1 tests, 5.4 s)
- **passed**: a sector of Washington Center is worked by itself, saved and resumed. `./atc/game TestSector` (1 tests, 5.0 s)
- **passed**: a controller-in-charge chooses the runways, combines positions and closes; others may not. `./atc/game TestInCharge` (1 tests, 7.0 s)
- **passed**: a second airport (Norfolk, tower and approach) that exists only as a file. `./atc/game TestSecondAirport` (1 tests, 9.9 s)

### Pilot: passed

- **passed**: crews differ in speed and in how fast they answer. `./atc/pilot TestCrewsDiffer` (1 tests, 0.2 s)
- **passed**: an impossible instruction is refused and a misheard one read back wrong. `./atc/pilot TestUnableAndMisheard` (1 tests, 0.2 s)
- **passed**: an unclear call changes no aircraft (fixture ambiguous_call). `./atc/radio ./atc/engine TestFixtureAmbiguousCall` (2 tests, 0.4 s)
- **passed**: a departure from clearance to takeoff. `./atc/engine TestPlayerWorksADeparture` (1 tests, 0.3 s)
- **passed**: weather ahead: asks, goes when it may, and by itself when nobody answers; minimum fuel and emergencies; answers to questions. `./atc/engine TestStormAhead, TestLowFuel, TestEmergency, TestQuestions` (4 tests, 0.5 s)
- **passed**: wrong altitudes: a bad readback is the controller's to catch, a right one flown wrong is the crew's deviation. `./atc/engine TestSlips` (1 tests, 1.6 s)
- **passed**: crews have the information they heard, miss calls and ask again. `./atc/engine TestInformation, TestMissedCallsAndReadbacks` (2 tests, 0.5 s)

### Ground: passed

- **passed**: nobody enters a runway without permission (fixture hold_until_authorized). `./atc/engine TestFixtureHoldUntilAuthorized` (1 tests, 0.4 s)
- **passed**: holding short, occupancy, crossings, exits, closures and unique stands on the KRIC surface. `./atc/ground` (12 tests, 31.5 s)
- **passed**: the KRIC graph is connected and matches published runway data; damage is found. `./atc/facility` (9 tests, 4.0 s)
- **passed**: an arrival keeps its identity from the air to the stand. `./atc/engine TestPlayerLandsAnArrival` (1 tests, 0.2 s)
- **passed**: aircraft on the ramps wait, pass and are led around each other, a hundred times over. `./atc/ground TestRamps` (1 tests, 20.4 s)
- **passed**: pushbacks outside and onto the movement area, gates that are taken, and a return to the gate. `./atc/game TestRampAndGates, TestBackToTheGate` (2 tests, 14.2 s)

### Airborne: passed

- **passed**: two hours of KRIC traffic in VICE's flight model, from runway to centre and back. `./atc/viceair TestRichmond` (1 tests, 15.2 s)
- **passed**: transfers between approach and centre by a player. `./atc/viceair TestPlayerWorksRadar` (1 tests, 3.3 s)
- **passed**: turns, climbs, approaches and go-arounds in VICE's own tests. `./nav ./sim` (864 tests, 1 skipped, 3.5 s)
- **passed**: 24 ordinary shifts of two hours with nobody playing, with overflights and VFR traffic: no serious loss. `./atc/viceair TestStress` (1 tests, 153.8 s)

```

```

- **passed**: the same eight times at twice the traffic. `./atc/viceair TestStress` (1 tests, 63.2 s)

```

```

- **passed**: the exception for successive departures on parting courses, and nothing beyond it. `./atc/engine TestSuccessiveDepartures` (1 tests, 0.2 s)

### Surveillance: passed in part

- **passed**: transponders off, without altitude, with a wrong or a doubled code, IDENT; an echo only; a track that coasts, is lost and comes back. `./atc/surveil` (3 tests, 0.2 s)
- **passed**: what a display is sent about an aircraft is what the sensors know. `./atc/ui TestDisplaysKnowNoMoreThanTheSensors` (1 tests, 4.1 s)
- **skipped**: whether Richmond's real sensors behave this way: no public source was found.

### Voice: passed in part

- **passed**: phraseology comes back as the same instruction however it is written or spoken. `./atc/radio TestPhraseologyRoundTrip` (1 tests, 0.2 s)
- **passed**: low confidence and unclear calls become questions. `./atc/radio TestParseAsksWhenUnsure, TestMisheardName, TestFixtureAmbiguousCall` (3 tests, 0.2 s)
- **passed**: push-to-talk: press, release, cancel, timeout, no pile-up, audio wiped. `./atc/voice` (11 tests, 0.3 s)
- **passed**: a malformed answer from a language model changes nothing (fixture invalid_llm). `./atc/game ./atc/llm TestFixtureInvalidLLM, TestReword` (2 tests, 3.9 s)
- **passed**: 30 instructions spoken by a synthetic voice, recognized and carried out. `./atc/voice/native TestSpokenShift` (1 tests, 58.6 s)

```
native_test.go:95: say again: "JetBlue 4093, taxi to parking via U3, U, A3" was heard as "Jet Blue 40903, taxi to parking by a uniform 3, uniform alpha 3.": the route was not heard
    native_test.go:95: say again: "Moxy 4900, contact departure 126.75" was heard as "Moxie 49 or 100, contact departure 126.75.": not sure who was called
    native_test.go:128: 30 instructions spoken: 28 understood as meant, 2 to be repeated, 0 misunderstood
    native_test.go:129: from release to text: median 199ms, 95% 350ms; synthesis: median 1.129s, 95% 2.555s
    native_test.go:130: heard from pilots: ["Richmond Ground, Operations 1, at runway 20, request to proceed onto the runway for a runway inspection" "push approved, Moxy 4900" "runway 16, taxi via V, U, U2, U1, hold short of runway 20, Moxy 4900" "pushback approved, Spirit Wings 2168" "Richmond Ground, Moxy 4900, at terminal stand 3, ready to push onto taxiway A" "Richmond Ground, Operations 1, still waiting for runway 20" "Richmond Ground, Moxy 4900, ready to taxi" "Richmond Ground, Operations 1, still waiting for runway 20" "Richmond Ground, Spirit Wings 2168, at terminal stand 4, ready to push"]
```

- **passed**: every word that is said has a pronunciation on file: airlines, procedures, places. `./atc/viceair TestEveryWordHasAPronunciation` (1 tests, 12.8 s)
- **passed**: from letting go of the key to the first and the last sound of the answer: cold, 100 ordinary calls, 15 long ones, 15 with half of the computer busy. `./atc/voice/native TestLatencyMany` (1 tests, 297.4 s)

```
latency_test.go:148: cold: 2.5 s from nothing loaded to the first sound, of which the call took 0.29 s
    latency_test.go:186: ordinary, 100 calls, seconds from letting go: recognized p50 0.12 p95 0.14 p99 0.15; first sound p50 0.31 p95 0.34 p99 0.36; last sound p50 0.90 p95 1.06 p99 1.15; synthesis takes 0.28 of the time it plays
    latency_test.go:186: long clearances, 15 calls, seconds from letting go: recognized p50 0.28 p95 0.34 p99 0.37; first sound p50 0.49 p95 0.58 p99 0.59; last sound p50 2.75 p95 3.01 p99 3.10; synthesis takes 0.26 of the time it plays
    latency_test.go:186: with two cores busy, 15 calls, seconds from letting go: recognized p50 0.27 p95 0.33 p99 0.33; first sound p50 0.63 p95 0.70 p99 0.70; last sound p50 1.87 p95 1.98 p99 2.00; synthesis takes 0.54 of the time it plays
    latency_test.go:212: VmHWM: 996776 kB
    latency_test.go:212: VmRSS: 994832 kB
    latency_test.go:216: 4 processors, linux/amd64; no graphics card is used
```

- **passed**: more than 100 ordinary and 40 hard calls (noise, hum, quiet, cut off): right, asked again or wrong. `./atc/voice/native TestCorpus` (1 tests, 162.6 s)

```
corpus_test.go:106: recognizer sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8
    corpus_test.go:183: routine: say again: "Moxy 3992, readback correct, contact ground 121.9" was heard as "Mark C39992, readback correct, contact ground 121.9." (0.95; before "Moxie 399902, readback correct, contact ground 121.9er."): not sure who was called
    corpus_test.go:183: routine: say again: "United 790, contact departure 126.4" was heard as "United 7900 Contact Departure 126.4." (0.95; before "United 7900 contact departure 126.4."): not sure who was called
    corpus_test.go:183: cut off: say again: "Sun Country 2592, turn left heading 230" was heard as "Sun Country 25902 turn left heading" (0.95; before "Sun Country 25902 turn left heading"): a heading has three digits
    corpus_test.go:183: cut off: say again: "JetBlue 1839, contact departure 126.4" was heard as "Jet Blue 1839. Contact Departure 12." (0.50; before "Jet Blue 1839er Contact Apart 12."): not heard clearly
    corpus_test.go:183: noise: say again: "Delta 3371, runway 16, cleared for takeoff" was heard as "Delta EP71, runway 16, cleared for takeoff." (0.95; before "Delta D371, runway 1-6, cleared for takeoff."): could be DAL3371 or DAL4730
    corpus_test.go:183: cut off: say again: "Brickyard 129, runway 16, cleared for takeoff" was heard as "Rickyard 129, runway 16, clear." (0.95; before "Rickyard 129, runway 16, clear."): runway 16, and then what?
    corpus_test.go:183: noise: say again: "JetBlue 1839, cross runway 34" was heard as "Jet B one eighty nine, fast one eighty three." (0.95; before "Jet B1839, cross runway."): nobody by that callsign
    corpus_test.go:183: noise: say again: "Brickyard 129, cross runway 2" was heard as "Record 129 or cross 1 way 2." (0.95; before "The Card129er cost 112."): no runway 1
    corpus_test.go:183: cut off: say again: "Sun Country 2592, fly heading 230" was heard as "Sun Country 259 or 2. Fly heading 2" (0.50; before "Sun Country 259 or 2 fly heading to"): not heard clearly
    corpus_test.go:183: noise: say again: "Endeavor 4452, runway 16, taxi via V, C, hold short of runway 16" was heard as "Endeavour 4452, runway 16, taxi via Bickle Charter, hold short of runway 16." (0.95; before "Endeavour 4452, Runway 16, active via Bitcoin Charter, holds short of runway 16."): the route was not heard
    corpus_test.go:183: cut off: say again: "November 2350, climb and maintain 11,000" was heard as "November 2350 climb and maintain 110" (0.50; before "November 2350 climb and maintain 110"): not heard clearly
    corpus_test.go:183: cut off: say again: "Piedmont 1752, fly heading 140" was heard as "Piedmont 1752, fly heading 125." (0.50; before "Piedmont 1752 Fly Heading 1"): not heard clearly
    corpus_test.go:183: cut off: say again: "ExecJet 9631, descend and maintain 3,000" was heard as "Exec Jet 90631, descend, and maintain 30." (0.50; before "Exec Jet 9631, descend, and maintain 3Z."): not heard clearly
    corpus_test.go:183: cut off: say again: "ExecJet 9631, turn right heading 170" was heard as "Exec Jet 90631. Turn right heading one." (0.50; before "Exec Jet Niner 631. Turn right heading one."): not heard clearly
    corpus_test.go:262: routine  114 right,  2 asked again, 0 wrong; release to text p50 120ms, p95 200ms, p99 280ms
    corpus_test.go:262: noise      6 right,  4 asked again, 0 wrong; release to text p50 110ms, p95 360ms, p99 360ms
    corpus_test.go:262: quiet     10 right,  0 asked again, 0 wrong; release to text p50 110ms, p95 150ms, p99 150ms
    corpus_test.go:262: cut off    2 right,  8 asked again, 0 wrong; release to text p50 220ms, p95 350ms, p99 350ms
    corpus_test.go:262: hum       10 right,  0 asked again, 0 wrong; release to text p50 110ms, p95 140ms, p99 140ms
    corpus_test.go:265: memory: 32 MB before, 690 MB more to listen, 2615 MB in all
```

- **passed**: a recognizer or a synthesizer that is missing, late or crashes: captions, "say again", and the simulation goes on. `./atc/voice ./atc/ui TestNothingInstalled, TestSlowRecognition, TestVoicesFail, TestRecognizerFails` (5 tests, 6.0 s)
- **passed**: voices are the same for the same person, differ between people, and follow the situation. `./atc/voice TestSpeaker, TestTones` (2 tests, 0.2 s)
- **passed**: what a key held down does to the frequency and to the telephone; crews and colleagues try again. `./atc/ui ./atc/engine TestKeyTakesTheFrequency, TestTelephoneKeyHeld, TestKeyHeldKeepsCall, TestWaitForAGap` (3 tests, 6.0 s)
- **passed**: getting the models: a line that breaks, a damaged file, stopped and gone on with, an odd folder; license and hash of each. `./atc/models ./atc/ui TestGet, TestGetSpeech` (2 tests, 0.9 s)
- **passed**: 40 awkward calls: corrections, two items, greetings, similar callsigns; asked about when they should be. `./atc/radio TestDifficultCalls` (1 tests, 0.2 s)
- **passed**: the same spoken and recognized: none wrong. `./atc/voice/native TestDifficultSpoken` (1 tests, 37.4 s)

```
difficult_test.go:79: say again: "endeavor three eighty three hold position" was heard as "Endeavour 383 hold conditions.": no instruction recognized
    difficult_test.go:79: say again: "delta twelve forty squawk altitude" was heard as "Delta 1240 clock altitude.": no instruction recognized
    difficult_test.go:79: say again: "delta twelve forty altimeter two niner niner two" was heard as "Delta 1240 Altimeter 2, 9 and 9 are 2.": altimeter setting not heard
    difficult_test.go:87: 40 calls: 20 right, 17 rightly asked about, 3 asked again, 0 wrong; release to text p50 170ms, p95 260ms
```

- **passed**: every voice of Pocket TTS is understood; stations keep theirs and share only when there are too many. `./atc/voice/native TestPocketVoices, TestPocketCast, TestMixed` (3 tests, 274.8 s)

```
…ited 877. | Squawk 4621, Brickyard 9001.
    pocket_test.go:72: vera            17.1 s   6 of 63 words  Richmond Ground, Endeavour 382, ready to taxi with information bravo. | Runway 16, taxi via alpha, uniform 1, hold short of runway 20, skywest 5120. | Right heading 190020000 until established, cleared ILS runway 16 approach United 877. | Scort 4621, Brickyard 9001.
    pocket_test.go:78: 179 of 1197 words are written differently
    pocket_test.go:221: eve              pace 1.02  5.0 s  level 0.115  1 of 19 words wrong  Runway 1-6, taxi via alpha, uniform 1, hold short of runway 2-0, delta 1482.
    pocket_test.go:221: bill_boerst      pace 0.88  6.0 s  level 0.054  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: jane             pace 1.07  4.7 s  level 0.102  1 of 19 words wrong  Runway 1-6, taxi via alpha, uniform 1, hold short of runway 2-0, delta 1482.
    pocket_test.go:221: anna             pace 1.10  4.6 s  level 0.133  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: javert           pace 0.87  6.1 s  level 0.073  1 of 19 words wrong  Runway 1-6, Taxi Via Alpha, Uniform 1, hold short of Runway 2-0, Delta 1482.
    pocket_test.go:221: michael          pace 0.90  5.6 s  level 0.145  1 of 19 words wrong  Runway 1-6, taxi via alpha, uniform 1, hold short of runway 2-0, delta 1482.
    pocket_test.go:221: vera             pace 1.03  4.8 s  level 0.111  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: caro_davy        pace 0.90  5.6 s  level 0.084  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: paul             pace 1.08  4.8 s  level 0.111  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: peter_yearsley   pace 0.96  5.5 s  level 0.043  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: stuart_bell      pace 1.04  4.6 s  level 0.029  1 of 19 words wrong  Runway 16, taxi via alpha, uniform one, hold short of runway 20, delta 1482.
    pocket_test.go:221: eponine          pace 0.96  5.5 s  level 0.136  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: alba             pace 1.05  4.8 s  level 0.132  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: azelma           pace 0.92  5.4 s  level 0.142  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: fantine          pace 1.09  4.4 s  level 0.112  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: charles          pace 1.08  5.0 s  level 0.099  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: george           pace 1.10  4.8 s  level 0.102  5 of 19 words wrong  Runway 1-6, taxi via alpha, uniform 1, hold short of runway 2-0, delta-1482.
    pocket_test.go:221: marius           pace 0.91  5.5 s  level 0.062  2 of 19 words wrong  Runway 1-6, taxi by alpha, uniform 1, hold short of runway 2-0, delta 1482.
    pocket_test.go:221: mary             pace 0.88  5.8 s  level 0.164  1 of 19 words wrong  Runway 16, Taxi Via Alpha, Uniform 1, hold short of runway 20, Delta 1482.
    pocket_test.go:221: am_michael       pace 1.01  4.2 s  level 0.073  2 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, holds short of runway 20, delta 1482.
    pocket_test.go:221: af_kore          pace 1.05  4.0 s  level 0.114  2 of 19 words wrong  Runway 16 taxi via alpha. Uniform 1 holds short of runway 20. Delta 1482.
    pocket_test.go:221: af_jessica       pace 0.98  4.1 s  level 0.085  1 of 19 words wrong  Runway 16 taxi via alpha. Uniform 1 hold short of runway 20. Delta 1482.
    pocket_test.go:221: am_05            pace 1.06  4.3 s  level 0.069  2 of 19 words wrong  Runway 16, taxi via alpha. Uniform 1, holds short of runway 20. Delta 1482.
    pocket_test.go:221: af_heart         pace 1.08  3.9 s  level 0.067  1 of 19 words wrong  Runway 16, taxi via alpha, uniform one, hold short of runway 20, delta 1482.
    pocket_test.go:221: af_nova          pace 1.05  4.3 s  level 0.052  2 of 19 words wrong  Runway 16 taxi buyer alpha, uniform 1 hold short of runway 20, delta 1482.
    pocket_test.go:221: af_03            pace 0.91  4.6 s  level 0.121  2 of 19 words wrong  Runway 16 taxi via alpha. Uniform 1 holds short of runway 20. Delta 1482.
    pocket_test.go:221: eve              pace 0.96  5.5 s  level 0.124  1 of 19 words wrong  Runway 1-6, taxi via alpha, uniform 1, hold short of runway 2-0, delta 1482.
    pocket_test.go:221: bill_boerst      pace 0.89  6.1 s  level 0.073  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: jane             pace 0.92  6.0 s  level 0.137  2 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, holds short of runway 20, delta 1482.
    pocket_test.go:221: af_01            pace 0.99  4.1 s  level 0.092  2 of 19 words wrong  Runway 16, taxi buyer alpha, uniform one, hold short of runway 20, delta 1482.
    pocket_test.go:221: anna             pace 0.97  5.1 s  level 0.140  1 of 19 words wrong  Runway 16, taxi via alpha, uniform 1, hold short of runway 20, delta 1482.
    pocket_test.go:221: javert           pace 1.05  5.4 s  level 0.053  1 of 19 words wrong  Runway 1-6, Taxi Via Alpha, Uniform 1, hold short of Runway 2-0, Delta 1482.
    pocket_test.go:230: Pocket TTS 24 voices, 4.4 to 6.1 s, mean 5.3 s, level 0.103
    pocket_test.go:230: Kokoro     8 voices, 3.9 to 4.6 s, mean 4.2 s, level 0.084
```

- **passed**: if the program with the voices dies it starts again, and otherwise Kokoro speaks. `./atc/voice/native TestPocketFails` (1 tests, 13.7 s)
- **passed**: pauses are cut and the pace is set while a voice still speaks. `./speech/tts TestStretcherInPieces, TestGateShortensPauses, TestLiveIsOneTransmission` (3 tests, 1.5 s)
- **passed**: mixed voices have a place of their own and leave the others as they are. `./speech/tts TestBlend` (1 tests, 1.6 s)
- **skipped**: a person speaking into a real microphone: there is none here.
- **skipped**: how natural the voices sound to a person: the owner chose them from samples, but nobody has listened blind.

### Coordination: passed

- **passed**: two-stage handoff (fixture handoff_two_stage), failures, atomic combining and splitting, telephone, relief. `./atc/coord` (6 tests, 0.2 s)
- **passed**: the tower is asked about crossings by telephone. `./atc/engine TestPlayerTowerIsAskedAboutCrossings` (1 tests, 0.3 s)
- **passed**: a relief briefing in a session. `./atc/engine TestRelief` (1 tests, 0.2 s)
- **passed**: positions that the roster has nobody for are combined when a shift begins. `./atc/game TestShortStaffed` (1 tests, 10.0 s)
- **passed**: two sectors, two controllers: offered, accepted, told to change, called; a transfer that is out of date is refused. `./atc/viceair ./atc/coord TestSplitSectors, TestHandoffsThatFail` (2 tests, 17.8 s)
- **passed**: a point out: the aircraft passes through and stays with who has it. `./atc/viceair TestPointOut` (1 tests, 8.7 s)
- **passed**: sectors combined and split while they are worked, by a person and as a suggestion; a wrong change changes nothing; replayed. `./atc/viceair ./atc/engine ./atc/coord TestCombineAndSplit, TestStaffing, TestReconfigureIsAtomic` (3 tests, 9.6 s)

### Virtual pilots: passed

- **passed**: arrivals and departures work with nobody playing, with several seeds. `./atc/engine TestAirportRunsItself, TestManySeeds` (2 tests, 27.8 s)
- **passed**: requests follow the situation and are not repeated without end. `./atc/pilot TestRequestsFollowTheSituation` (1 tests, 0.2 s)
- **passed**: one frequency, one voice: queueing and blocked transmissions. `./atc/radio TestChannel` (1 tests, 0.2 s)
- **passed**: AI controllers are misheard too, and correct it; a recognizer that fails is not a mistake of the crew. `./atc/viceair TestCrewsMishearAI` (1 tests, 6.9 s)

### World: passed

- **passed**: a late aircraft delays its next flight and is never in two places (fixture rotation_delay). `./atc/world TestFixtureRotationDelay` (1 tests, 0.2 s)
- **passed**: two weeks with rotations, crews, staffing and weather; no double booking. `./atc/world TestTwoWeeks` (1 tests, 3.0 s)
- **passed**: the bulletin only reports what happened; closures; people. `./atc/world TestBulletinComesFromEvents, TestClosedAirport, TestPeople` (3 tests, 0.4 s)
- **passed**: twenty weeks: rest rules, vacancies filled, promotions, dispatch with alternates, closed events. `./atc/world TestSeason` (1 tests, 5.9 s)
- **passed**: thirty days of 34 airports, saved in the middle: late aircraft make later flights late, every delay has a cause. `./atc/game TestMonth` (1 tests, 4.7 s)

```
month_test.go:86: 34 airports, 13048 flights arrived, 248 cancelled, 4023 late, 1447 of them because their aircraft came late and 0 without a cause on record, 16 people on duty; 2.1 s
```

- **passed**: the public on-time records are read and weigh the traffic; made-up records stand in for them here. `./atc/world TestHistory` (1 tests, 0.2 s)
- **passed**: turnarounds follow the kind of aircraft and flight, with a reason for every delay; a flight that comes back; articles that rest on events. `./atc/world TestTurnaround, TestReturnToTheGate, TestKinds, TestPress` (4 tests, 0.9 s)

### Clock: passed

- **passed**: time away is capped and costs the player nothing (fixture offline_cap). `./atc/world TestFixtureOfflineCap` (1 tests, 0.3 s)
- **passed**: saving and the size of the steps make no difference to the world. `./atc/world TestStepsAndSavesMakeNoDifference` (1 tests, 0.7 s)
- **passed**: a resumed shift goes on exactly as it would have. `./atc/game TestCareer` (1 tests, 17.0 s)

### Training: passed

- **passed**: every lesson cites known procedures and its quiz can be solved; ladder, training and offers. `./atc/career` (5 tests, 0.2 s)
- **passed**: a practical check gives the qualification. `./atc/game TestCareer` (1 tests, 17.6 s)
- **passed**: suggestions for the next step can be followed for a whole shift. `./atc/engine TestAdviceCanBeFollowed` (1 tests, 2.7 s)
- **passed**: twelve scenarios can be played, are judged and replay; a coach picks what the player is weak at. `./atc/game ./atc/career TestScenarios, TestScenariosAreComplete, TestCoach` (3 tests, 11.9 s)

### Deviations: passed

- **passed**: mistakes are found with their evidence. `./atc/engine TestMistakesAreFoundNotHidden` (1 tests, 0.2 s)
- **passed**: assessment, cause, proportionate remedy, review and second review. `./atc/review` (7 tests, 0.2 s)
- **passed**: a case from the event to the second review in a career. `./atc/game TestCases` (1 tests, 19.3 s)
- **passed**: an inquiry with radar track, recording and statements finds who did what. `./atc/game TestInquiryInGame` (1 tests, 4.1 s)
- **passed**: what an inquiry finds rests on the evidence. `./atc/review TestInquiry` (1 tests, 0.1 s)
- **passed**: a cause other than the controller is told apart: the crew, recognition, equipment, a computer controller, what nobody could see. `./atc/review TestTheCauseIsNotAlwaysTheController, TestEvidence` (2 tests, 0.2 s)

### Replay: passed

- **passed**: the same inputs give the same session (fixture replay_determinism). `./atc/engine TestFixtureReplayDeterminism` (1 tests, 0.3 s)
- **passed**: recording, timeline, scrubbing and seeking. `./atc/replay` (1 tests, 0.4 s)
- **passed**: seeking to a moment and checking a finished shift by command. `./atc/console TestShiftByCommands` (1 tests, 7.1 s)

### Procedure library: passed

- **passed**: search, source, version and verification mark; findings only cite known rules. `./atc/policy` (8 tests, 0.1 s)
- **passed**: every rule has a dated publication, nothing unread is enforced, and an edition that is newer than the simulated date says so. `./atc/policy TestSources` (1 tests, 0.1 s)
- **passed**: a rule counts only from its date, in its mode, at its facility, and if the simulation can see what it needs. `./atc/policy TestRegistry, TestRegistryIsHonest, TestWakeByDate` (3 tests, 0.2 s)
- **passed**: the virtual network's Richmond procedure for releases: a go-around stops them, a call gives them back, for a person at either end and between AI controllers; not in the other career. `./atc/engine TestReleases` (1 tests, 0.2 s)

### Observer: passed

- **passed**: an observer cannot change anything (fixture observer_read_only). `./atc/engine ./atc/game TestFixtureObserverReadOnly, TestObserverAndSandbox` (2 tests, 5.5 s)
- **passed**: VICE's server still works. `./server` (13 tests, 10.0 s)
- **passed**: an address for watching only: sees the displays, is refused everything that changes something. `./atc/ui TestObserver` (1 tests, 4.8 s)

### UI: FAILED

- **passed**: the displays' connection: only this computer and only with the token, live state, captions, suggestions, saving on the way out. `./atc/ui` (27 tests, 63.3 s)
- **passed**: each position worked in a real browser by voice alone, until the pilot has read back and followed. `node scripts/ui_test.js delivery ground tower landing approach center` (352.6 s)

```
ok   delivery   37 s  a clearance given, read back aloud, confirmed, sent to ground; a call to nobody refused. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.5 s, worst 0.5 s
  repeated: "Speedbird nine, stand by." as Say again: nobody by that callsign. Heard: “Speedbird 9 standby.”
ok   ground     67 s  a pushback and a taxi clearance spoken and followed; a taxi clearance without the way questioned. 3 calls spoken, 0 to be repeated; from letting go to understood: median 0.3 s, worst 0.4 s
ok   tower      70 s  a takeoff clearance spoken, read back and followed; a call made on the telephone. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.4 s, worst 0.4 s
ok   landing   114 s  a landing clearance spoken, read back and followed, then sent to ground. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.4 s, worst 0.4 s
ok   approach   29 s  heading, altitude and speed spoken, read back and flown. 3 calls spoken, 0 to be repeated; from letting go to understood: median 0.4 s, worst 0.4 s
ok   center     35 s  a sector of Washington Center worked by itself; heading and altitude spoken and flown. 2 calls spoken, 0 to be repeated; from letting go to understood: median 0.4 s, worst 0.4 s
```

- **passed**: every page at several window sizes with nothing cut off; back; keyboard alone; focus; names for screen readers; contrast. `node scripts/ui_test.js pages` (35.4 s)

```
ok   pages      35 s  4 positions at 5 sizes, 15 pages at 2; back, keys, focus, names and contrast
```

- **passed**: in the virtual career a go-around stops departures; the tower calls approach from its display and gets them released. `node scripts/ui_test.js releases` (63.6 s)

```
ok   releases   63 s  a go-around stops departures, the tower calls approach, approach releases them
```

- **failed**: windows, strips and settings stay where they are put; the transcript folds away; another monitor. `node scripts/ui_test.js windows` (93.8 s)

```
FAIL windows    94 s  not within 90 s: strips at delivery (line 22)
  on the radio: FDX1130: Potomac Approach, FedEx 1130 heavy, on the go, at 2,000, runway heading
    NKS676: Richmond Tower, Spirit Wings 676, any idea how long it's going to be?
    JBU424: Richmond Clearance, JetBlue 424, radio check
    DAL4135: Richmond Clearance, Delta 4135, at terminal stand 2, IFR clearance with information victor
    NKS676: Richmond Tower, Spirit Wings 676, still holding short of runway 2, any update?
    UAL4451: Richmond Ground, United 4451, any idea when we'll get our taxi?
    DAL4135: Richmond Clearance, Delta 4135, at terminal stand 2, did you get our call for the clearance?
    RPA2858: Richmond Ground, Brickyard 2858, radio check
```

- **passed**: 120 aircraft on radar and 60 on the ground at 1280x720 and 2560x1440: nothing cut off, drawn in time. `node scripts/ui_test.js dense` (44.4 s)

```
ok   dense      44 s  120 on radar, 60 on the ground; ms: 38 data blocks, 0 pairs overlap; RIC_GND 1280: drawing p50 1.0 p95 1.7, frames p95 17; 38 data blocks, 0 pairs overlap; RIC_TWR 1280: drawing p50 0.8 p95 1.3, frames p95 17; PCT_RIC 1280: drawing p50 2.0 p95 2.8, frames p95 17; cab RIC_TWR 1280: drawing p50 0.4 p95 0.8, frames p95 17; 38 data blocks, 0 pairs overlap; RIC_GND 2560: drawing p50 0.6 p95 1.0, frames p95 17; 38 data blocks, 0 pairs overlap; RIC_TWR 2560: drawing p50 0.6 p95 0.9, frames p95 17; PCT_RIC 2560: drawing p50 1.2 p95 1.5, frames p95 17; cab RIC_TWR 2560: drawing p50 0.4 p95 1.1, frames p95 17
```

- **passed**: the Tower Cab: what can be seen, labels, turning and zooming. `node scripts/ui_test.js cab` (16.9 s)

```
ok   cab        17 s  professional: 83 parts of the photograph, 3622 colors; camera, outlines, data blocks, weather, settings, strips, windows
```

- **failed**: the same in the virtual career. `node scripts/ui_test.js cabvirtual` (8.4 s)

```
FAIL cabvirtual   8 s  no data block for the selected aircraft [{"x":522.8197545857631,"y":329.6837799750232,"cs":"AAL2788"},["<canvas tabindex=\"0\" role=\"application\" aria-label=\"The airport seen from above. Arrow keys move it, plus and minus zoom, Shift with the arrow keys turns it, 0 shows all of it. The digits put data blo",["ENY4157","ENY4508","ENY476","ENY855","JBU2218","N2821","N4700","N517","OPS1"],null,true]] (line 22)
  on the radio: ENY855: Richmond Tower, Envoy 855, just checking on our taxi
    RIC_DEL: November 2821, cleared to Wilmington airport, COLIN8 departure, then as filed, maintain 3000, departure frequency 126.75, squawk 6506
    ENY4715: Richmond Tower, Envoy 4715, runway 2, six mile final
    OPS1: Operations 1 is clear of runway 2, we're not done, we'll call you again
    RIC_TWR: Envoy 4715, continue
    ENY4715: continuing, Envoy 4715
    N2821: cleared to Wilmington airport, COLIN8 departure, then as filed, maintain 3000, departure frequency 126.75, squawk 6506, November 2821
    GJS2671: Richmond Tower, Lindbergh 2671, runway 2, ten mile final
```

- **passed**: light, dark and larger letters outside of a shift. `node scripts/ui_test.js looks` (11.7 s)

```
ok   looks      12 s  an older layout is replaced and its notes kept, setting back, light and dark on 12 pages, an observer cannot act
```

- **skipped**: a person using a screen reader; browsers other than Chromium.

### Interface for a frontend: passed

- **passed**: versions, codes for refusals, a contract that matches the program, sample data that fits it. `./atc/ui TestContract, TestSamples` (2 tests, 3.6 s)
- **passed**: events arrive once and in order, go on after a break, and give nothing away. `./atc/ui TestEvents` (1 tests, 3.8 s)
- **passed**: explanations in words without a language model. `./atc/ui ./atc/game TestTell, TestJourney` (2 tests, 26.8 s)

### Resilience: passed

- **passed**: a whole shift in a process that has no network at all. `unshare -rn dist/atc selftest` (11.8 s)
- **passed**: no language model, a late one or a malformed one: templates; only this computer may be asked. `./atc/llm` (5 tests, 0.6 s)
- **passed**: no weather on file: marked as made up. `./atc/game TestNoWeatherOnFile` (1 tests, 5.5 s)
- **passed**: no speech models: typing goes on. `./atc/voice TestNothingInstalled` (1 tests, 0.2 s)
- **passed**: newer saves are refused, older ones migrated after a backup, damage is reported. `./atc/store` (5 tests, 0.4 s)
- **passed**: answers in words rest on the facts of the event, with or without a language model. `./atc/ui ./atc/llm TestTell, TestReword` (2 tests, 2.4 s)

### Performance: passed in part

- **passed**: about 25 and 100 aircraft: tick times, time from text to clearance, memory. `dist/atc bench 1200` (11.9 s)

```
aircraft    tick p50   tick p95   tick p99   tick max  x real time       text p50       text p95      heap
59           0.66 ms    1.33 ms    3.70 ms    9.67 ms         1307        0.10 ms        0.21 ms    122 MB
68           0.64 ms    1.18 ms    5.03 ms   29.36 ms         1216        0.10 ms        0.18 ms    124 MB
95           2.50 ms    3.79 ms    8.11 ms   17.59 ms          383        0.17 ms        0.27 ms    127 MB

A tick is one simulated second; in real time there is one a second. The text time is from the typed line to the issued clearance.

The world of 34 airports for 30 days: 45 ms a day; a quarter of an hour of it: p95 0.82 ms, max 6.86 ms; heap 139 MB, 8 MB more than before
Garbage collection: 46 runs, 11.8 ms of pauses in all, the longest of the last 256 5.70 ms
On 4 processors, linux/amd64
```

- **passed**: drawing and frame times of the displays, everything worked at eight times the speed. `node scripts/ui_test.js frames` (33.9 s)

```
ok   frames     34 s  25 on radar, 12 on the ground; drawing p50 0.2 p95 0.4 ms; from frame to frame p50 16.7 p95 16.7 ms (without a graphics card)
```

- **passed**: less than 400 MB with a shift going on. `./atc/game TestMemory` (1 tests, 4.0 s)
- **skipped**: a computer with a graphics card.

### Licensing: passed

- **passed**: every module in the program is named in THIRD_PARTY_NOTICES.md, and data files match DATA_MANIFEST.json. `python3 scripts/check_notices.py` (0.5 s)

### Distribution: passed in part

- **passed**: the Linux package runs from a folder with spaces and accents, without a network. `scripts/check_package.sh` (16.7 s)
- **passed**: the Windows package under Wine, from a folder with spaces and accents: a shift, a save, checks. `scripts/check_windows_package.sh` (33.9 s)
- **skipped**: a career of alpha 2A.2 opens after a copy was made, an unfinished shift of it is refused, and alpha 2A.2 opens the copy. `scripts/check_upgrade.sh dist/old/dist/atc dist/old dist/atc .` (dist/old/dist/atc is missing, 0.0 s)

```

```

- **passed**: this version from its bundle, with the pinned submodules, gives the same program. `scripts/check_source.sh` (10.1 s)
- **skipped**: D02, the Windows package on real Windows with a person, a microphone and headphones: there is none here. It is only run under Wine.

### Alpha 2C: passed in part

- **passed**: a shift begins at an airport that works already, and on the virtual network people come and go. `./atc/game TestShiftStartsWarm, TestNetworkComesAndGoes` (2 tests, 38.5 s)
- **passed**: crews who were told to wait do; an approved push happens; ramps keep moving. `./atc/engine TestStandByIsRemembered, TestApprovedPushHappens, TestRampsKeepMoving` (3 tests, 4.3 s)
- **passed**: a landing aircraft whose exit is taken goes elsewhere. `./atc/ground TestExitTaken` (1 tests, 0.2 s)
- **passed**: vehicles, gates that are taken, departure times, rides, the traffic pattern. `./atc/engine TestVehiclesShareTheRunway, TestPlayerWorksAVehicle, TestGateConflict, TestDepartureTime, TestRideRequests, TestPatternAndAirlines, TestPlayerWorksThePattern` (7 tests, 4.0 s)
- **passed**: flow programs begin, change and end; the news is chosen. `./atc/world TestFlowPrograms, TestMissedSlot, TestEditor` (3 tests, 2.7 s)
- **passed**: the diagnostic file has what it should and no name. `./atc/ui TestDiagnostics` (1 tests, 3.7 s)
- **passed**: how nine hours by the computer went. `./atc/game TestMeasure` (1 tests, 47.2 s)

```
measure_test.go:94: 14 flights an hour, 3 hours: 21 off, 19 on, 0 go-arounds, 0 stuck for 15 minutes
    measure_test.go:95:   a second takes 572.324µs in the middle, 1.295141ms at 95%, 78.692435ms at most
    measure_test.go:96:   pilots and controllers wait 507.101122ms for the frequency in the middle, 1s at 95%, 17.883267565s at most; longest queue 2; 0 of 929 calls blocked
    measure_test.go:97:   from ready to off 7m55s in the middle, 9m30s at 95%; heap after a shift 124 MB
    measure_test.go:105:   PCT_RIC in use 5% of the time
    measure_test.go:105:   RIC_DEL in use 9% of the time
    measure_test.go:105:   RIC_GND in use 13% of the time
    measure_test.go:105:   RIC_TWR in use 12% of the time
    measure_test.go:105:   ZDC in use 0% of the time
    measure_test.go:94: 30 flights an hour, 3 hours: 44 off, 35 on, 0 go-arounds, 0 stuck for 15 minutes
    measure_test.go:95:   a second takes 844.154µs in the middle, 1.752967ms at 95%, 55.483281ms at most
    measure_test.go:96:   pilots and controllers wait 567.709842ms for the frequency in the middle, 10s at 95%, 46.36201232s at most; longest queue 3; 0 of 1877 calls blocked
    measure_test.go:97:   from ready to off 12m50s in the middle, 19m54s at 95%; heap after a shift 125 MB
    measure_test.go:105:   PCT_RIC in use 9% of the time
    measure_test.go:105:   RIC_DEL in use 15% of the time
    measure_test.go:105:   RIC_GND in use 22% of the time
    measure_test.go:105:   RIC_TWR in use 26% of the time
    measure_test.go:105:   ZDC in use 0% of the time
    measure_test.go:94: 40 flights an hour, 3 hours: 61 off, 46 on, 0 go-arounds, 0 stuck for 15 minutes
    measure_test.go:95:   a second takes 1.006287ms in the middle, 1.852427ms at 95%, 58.011469ms at most
    measure_test.go:96:   pilots and controllers wait 630.643044ms for the frequency in the middle, 18.210911985s at 95%, 54.390996824s at most; longest queue 4; 6 of 2789 calls blocked
    measure_test.go:97:   from ready to off 18m15s in the middle, 31m51s at 95%; heap after a shift 125 MB
    measure_test.go:105:   PCT_RIC in use 10% of the time
    measure_test.go:105:   RIC_DEL in use 23% of the time
    measure_test.go:105:   RIC_GND in use 34% of the time
    measure_test.go:105:   RIC_TWR in use 40% of the time
    measure_test.go:105:   ZDC in use 0% of the time
```

- **skipped**: real Windows, a real microphone, and a person who listens.

### Alpha 3, the academy: passed in part

- **passed**: the written basics open training and give no position; every rung needs its lessons, sessions, examinations and somebody who did not teach. `./atc/game TestExamsKeepQuiet, TestLadder, TestSolo` (3 tests, 13.0 s)
- **passed**: the instructor opens the real chart and the flight plan editor, marks them, amends a plan, hands back, and the student does another one. `node scripts/ui_test.js teaching` (12.3 s)

```
ok   teaching   12 s  steps with marks: gnd-taxi 2, twr-departures 1, dep-basics 1, app-final 3, ctr-sector 1
```

- **passed**: a plan is corrected by hand in the editor, and checked against the charts and the local procedures. `node scripts/ui_test.js editing` (16.1 s)

```
ok   editing    16 s  EDV2131: HURIC3 became HURIC4
```

- **passed**: every exercise of every position, worked by the computer to the end, is passed. `./atc/game TestExercises` (1 tests, 26.9 s)

```
academy_test.go:194: del-first          satisfactory 100 points, 4 aircraft []
    academy_test.go:194: del-charts         satisfactory 100 points, 8 aircraft []
    academy_test.go:194: del-aircraft-ex    satisfactory 100 points, 7 aircraft []
    academy_test.go:194: del-voice-ex       satisfactory 100 points, 5 aircraft []
    academy_test.go:194: del-pdc-ex         satisfactory 100 points, 6 aircraft []
    academy_test.go:194: del-vfr-ex         satisfactory 100 points, 8 aircraft []
    academy_test.go:194: del-changes-ex     satisfactory 100 points, 7 aircraft []
    academy_test.go:194: s1-del-check       satisfactory 100 points, 11 aircraft []
    academy_test.go:194: gnd-first          satisfactory 98 points, 9 aircraft []
    academy_test.go:194: gnd-push-ex        satisfactory 100 points, 8 aircraft []
    academy_test.go:194: gnd-cross-ex       satisfactory 99 points, 16 aircraft []
    academy_test.go:194: s1-gnd-check       satisfactory 100 points, 23 aircraft []
    academy_test.go:194: twr-dep-ex         satisfactory 100 points, 7 aircraft []
    academy_test.go:194: twr-arr-ex         satisfactory 100 points, 5 aircraft []
    academy_test.go:194: twr-mixed-ex       satisfactory 100 points, 18 aircraft []
    academy_test.go:194: s2-check           satisfactory 86 points, 14 aircraft []
    academy_test.go:194: dep-ex             satisfactory 100 points, 4 aircraft []
    academy_test.go:194: dep-hand-ex        satisfactory 100 points, 8 aircraft []
    academy_test.go:194: app-ex             satisfactory 100 points, 5 aircraft []
    academy_test.go:194: app-final-ex       satisfactory 100 points, 7 aircraft []
    academy_test.go:194: s3-both-ex         satisfactory 100 points, 18 aircraft []
    academy_test.go:194: s3-dep-check       satisfactory 100 points, 9 aircraft []
    academy_test.go:194: s3-app-check       satisfactory 100 points, 9 aircraft []
    academy_test.go:194: s3-check           satisfactory 100 points, 26 aircraft []
    academy_test.go:194: ctr-first          satisfactory 93 points, 31 aircraft []
    academy_test.go:194: ctr-hand-ex        satisfactory 93 points, 39 aircraft []
    academy_test.go:194: ctr-arr-ex         satisfactory 100 points, 43 aircraft []
    academy_test.go:194: c1-check           satisfactory 100 points, 47 aircraft []
```

- **passed**: every classroom lesson from beginning to end, with each picture that belongs to it. `./atc/game TestLessons` (1 tests, 11.9 s)
- **passed**: an instructor acts only in a demonstration and hands back at once; what they do earns nothing. `./atc/game TestDemonstrationAndPractice` (1 tests, 3.1 s)
- **passed**: a question to the instructor by voice, an interruption, and the radio key that silences the instructor; nothing said there is heard on the radio. `node scripts/ui_test.js handover` (89.1 s)

```
ok   handover   89 s  controls back in 110 ms; an answer to a spoken question began after 352 ms
```

- **passed**: answers name the rule or chart they come from; what is not on file is said to be unknown; text in a question or a document gives no orders. `./atc/game TestTalk, TestLibrary, TestTalkInExam` (3 tests, 3.3 s)
- **passed**: a model that is wrong, slow, gone or invents a source is not believed, and the written answer comes instead. `./atc/llm ./atc/game TestInstruct, TestInjection, TestCloud, TestTalkWithModel` (4 tests, 2.5 s)
- **passed**: a wrong clearance is found, with its rule and time, and chooses the next lesson; two ways of sequencing pass; words that were not recognized cost nothing. `./atc/game TestWrongPlanCleared, TestTwoSolutions, TestWhoseMistake` (3 tests, 4.1 s)
- **passed**: a session is judged the same twice; a rewind keeps the first attempt and does not count as a first try. `./atc/game TestIndependent` (1 tests, 3.0 s)
- **passed**: a written, an oral and a practical examination without help, and the debrief. `node scripts/ui_test.js exams` (13.7 s)

```
ok   exams      14 s  an oral examination of 4 questions, a practical one, and a session alone
```

- **passed**: a session, its notes and what is drawn are there after a restart; the record can be saved and deleted. `./atc/game ./atc/ui TestLessonIsKept, TestTransfer, TestClassroomPage` (3 tests, 3.2 s)
- **passed**: pilots who write, newcomers, events and mail from the academy; none of it in the other careers. `./atc/game TestStrangers, TestEvent, TestAcademyMail` (3 tests, 10.6 s)
- **passed**: the academy from the office to a lesson and back. `node scripts/ui_test.js academy` (9.3 s)

```
ok   academy     9 s  6 questions, 9 steps with a chart
```

- **passed**: the academy in light and dark at 1280x720 and 2560x1440: nothing cut off, contrast. `node scripts/ui_test.js sizes` (19.7 s)

```
ok   sizes      20 s  7 pages and a lesson, light and dark, at 1280x720 and 2560x1440
```

- **passed**: lessons, exercises and questions agree with each other, the charts and the procedures. `./atc/academy TestCurriculum` (1 tests, 0.2 s)
- **skipped**: A3-15, a real language model: measured by hand, see ALPHA3_REPORT.md; a graphics card was not there.
- **skipped**: A3-22 and A3-24 on real Windows, with a person, a microphone and the owner's graphics card.
