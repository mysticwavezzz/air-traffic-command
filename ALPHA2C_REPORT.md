# Alpha 2C: report

Private alpha for the owner. **Simulation only. Not for real-world ATC, flight planning or certification.** Not connected with the FAA, VATSIM or any airline.

Nothing here was run on real Windows, with a real microphone, or on the owner's computer. What was measured was measured on a rented Linux computer: 4 processors at 2.3 GHz, 16 GB, no graphics card. **What sounds, feels or looks right awaits human testing.**

## 1. In short

- All eight open bugs are fixed at their cause. Two more that nobody had reported were found on the way and fixed: aircraft that stood nose to nose at a runway exit for good, and a delay program that went on for days after its reason was over.
- A shift now begins in the middle of things. Crews remember what they were told. Tugs, gates, trucks and crews are shared, so one late flight makes the next one late.
- New at the airport: vehicles that ask for the runway, a light aircraft in the pattern, gates that are taken, departure times from traffic management.
- The game needs about 1 GB less memory in ordinary play, as long as the older voices are not needed.
- Not finished, on purpose or for lack of time: section 5.

## 2. The eight bugs

| Bug | Cause | What was done | Checked by |
|---|---|---|---|
| Everybody calls at the start | a shift began with a cold airport, and everything was ready at once | the airport runs for 14 minutes before you sign on, with the same rules; traffic comes in waves. Practice can start empty | `TestShiftStartsWarm`, screenshot |
| Push approved, then "unable" without a reason | the crew asked before it could go, and the way was checked only after the approval | nobody asks before it is ready; an approved push happens, or the crew says what is behind it and goes when it has passed | `TestApprovedPushHappens` |
| The older voices took 1.2 GB at the start | both engines were loaded | the older one loads when it is first needed | measurement, section 4 |
| Processor use rose in long sessions | sentences that nobody would hear any more were still spoken | old ones are dropped; one speaker at a time; what was said once is kept | long run, section 4 |
| Repeated calls and ATIS letters | calls went by a timer | a crew looks at how busy it is, who is waiting, and what it was told. The letter is said once. After "stand by" or "number two" it asks later, and about that | `TestStandByIsRemembered` |
| Names of airlines differed | each voice and each text had its own spelling | one place decides how a name is written, one how it is spoken | `TestEveryWordHasAPronunciation` and others |
| Ramps locked up in rare cases | aircraft waited for each other in a circle | after four minutes marshallers lead one around, if there is room. Nothing jumps | 240 shifts, none locked |
| Memory grew | sound and events were kept | limits on both | long run, section 4 |

**Found on the way**

- *Nose to nose at an exit.* An aircraft chose its exit when it touched down and never looked again. If somebody then came to the same hold line from the other side, both waited until the end of the shift, and every arrival went around. It now takes the next exit, or turns around on the runway and says so. 192 shifts with different traffic: none stuck. Two of the first 150 were.
- *A delay program without an end.* The one that follows a ground stop never ended if the weather was good afterwards. About twice as many flights as they should were given times. Now about 7 of 110 departures a day.
- *Replay of a shift that began warm* showed events at the wrong moment.
- *The heading on the radar* did not change after "turn left" or "turn right", only after "fly heading". The aircraft did what it was told.
- *A call that was cut off in a number*, "fly heading one four-", could be taken for another number (125). Now the crew asks. 108 clips, cut at different places: none wrong.
- *Voices that nobody hears.* None are made for frequencies that you do not work; those are text. That was so already. Now none are made either while voices are off, the volume is at zero, or no page is open.
- *News* used codes such as "GJS" for airlines and wrote about ordinary poor weather. Now names, and weather only if it did something.

## 3. What is new

**On the radio.** Crews wait for each other's readbacks, call again after a blocked call, react to your workload, and ask in different words. They ask for smoother air, for more time after a late change of runway, and say what they are waiting for.

**Taking over.** With a relief briefing you hear what is going on before you say "I have it": runways, weather, closures, restrictions, who is waiting. On the virtual network, invented people log on and off below and above you and call you about it.

**At the gates.** Tugs, fuel, catering, belt loaders, cleaners and deicing trucks are shared among flights. A gate can still be taken: the arrival tells you and waits, or gets another one.

**Traffic management.** Ground stops, delay programs and metering at the airports you fly to. A strip shows `EDCT 1534`; the flight may go from five minutes before to five after. The controller above calls you once about a new program. Letting a flight go outside its window is noted in the review.

**On the field.** "Operations 1" asks for a runway to inspect it, "Snow 1" clears it. Answer with, for example, *Operations one, proceed on runway two* or *hold short*. In good weather by day a light aircraft may do touch-and-goes with the tower.

**Afterwards.** The review keeps apart what the recognizer got wrong; it costs you nothing. What went wrong in several of your last shifts is named, with something to practise.

**For your test.** *Settings, About, Save a diagnostic file* makes a zip with the program's state each minute, times of speech, what was said and done. No sound and no name is in it, and it stays on your computer until you send it.

## 4. Measured

**Memory** (all processes, highest value in the segment; both rows of a pair with the same script)

| | 2B.2 | 2C |
|---|---|---|
| menu, voices loaded | 2.3 GB | 1.2 GB |
| heavy play: ground, approach, Tower Cab, talking | 2.9 to 3.0 GB | 1.9 to 2.1 GB |
| delivery at eight times the speed, after 8 minutes of the game | 2.9 GB | 1.7 GB |
| the same after 64 minutes | about 3.4 GB | 1.9 GB |
| the same after 72 minutes | 3.4 GB | 3.1 GB |

The jump at the end is the older set of voices: after more than 19 different speakers within half an hour it is loaded, once. The game itself grew by 44 MB in 64 minutes, the browser by 47, the voice program by about 90. Longer than 72 minutes was not measured.

**Processor**, 100 % is one of four: the game 1 to 8 %; the screen about 50 % without a graphics card; the voices 50 to 180 % while somebody talks. For moments up to 360 % when a sentence begins. **60 frames a second** at 1920 by 1080 in all of them, drawing took under 1 ms.

**The simulation**, nine hours of traffic worked by the computer (`ATC_MEASURE=1 go test ./atc/game -run TestMeasure -v`)

| Flights an hour | A second takes (middle / 95 % / most) | Wait for the frequency (middle / 95 % / most) | Longest queue | Tower's frequency in use | From ready to off (middle / 95 %) | Stuck 15 min |
|---|---|---|---|---|---|---|
| 14 | 0.6 / 1.3 / 53 ms | 0.5 / 1 / 18 s | 2 | 12 % | 8 / 10 min | 0 |
| 30 | 0.8 / 1.7 / 52 ms | 0.6 / 10 / 46 s | 3 | 26 % | 13 / 20 min | 0 |
| 40 | 1.0 / 1.9 / 55 ms | 0.6 / 18 / 54 s | 4 | 40 % | 18 / 32 min | 0 |

In three hours each, 21, 44 and 61 flights left and 19, 35 and 46 landed, without a go-around. Above about 30 an hour one runway does not take everything that is asked for, and the lines grow.

**Speech**: 100 ordinary calls: understood 0.14 s after letting go of the key (95 %: 0.19 s), first sound of the answer after 0.34 s (95 %: 0.40 s). Long clearances: 0.28 and 0.49 s. With two of four processors busy: 0.27 and 0.63 s. In the browser, from key to understood: 0.3 to 0.7 s. The very first call, with nothing loaded, takes 2.4 s. These are with synthetic voices, not with a person's.

**The start of a shift** takes about 1.1 to 1.3 s, with the 14 minutes before it.

## 5. What is not there

- **Pilots do not talk to each other** on the frequency.
- A crew does not refuse a speed. It does refuse what its aircraft or the weather does not allow otherwise.
- Colleagues at other positions refuse handoffs, call and make mistakes, but do not ask you for help in words and do not remember you from one shift to the next.
- Two vehicles only. They do not cross runways and are not seen on taxiways.
- The light aircraft does not land and stay.
- Who is logged on to the virtual network is told by telephone and in the briefing, not in a list.
- Turbulence is worked out by the game, because the weather records have none.
- Richmond's ramps, gates, numbers of tugs and trucks are assumptions: [docs/SOURCES_AND_ASSUMPTIONS.md](docs/SOURCES_AND_ASSUMPTIONS.md).

The state of each section of the assignment is at the end of [IMPLEMENTATION_STATUS.md](IMPLEMENTATION_STATUS.md).

## 6. Known bugs and limits

- When more than 19 voices are needed within half an hour, the older set loads and stays: about 1.2 GB more from then on.
- A crew can set another heading or altitude than it read back. That is meant (one or two in a hundred), and the radar shows it.
- At eight times the speed the voices cannot keep up; what is out of date is not spoken.
- An unfinished shift of an earlier version cannot go on. The career opens, and a copy is made first.
- Rarely (2 of 13 runs of one test) the first click on a parked aircraft in the Tower Cab did not show its data block. The cause is not known. Click again if it happens.
- Let go of the key a moment after the last word. If you let go in the middle of a number, the crew asks you to say it again.
- The page is tried with Chromium only.

## 7. Tests

The whole matrix ran once: 121 checks passed, 6 failed. Two of the six were real faults in the program and are mended, three were faults of the tests themselves, and for one the cause was not found (section 6). Only what failed or was changed was run again. All of it: [TEST_RESULTS.md](TEST_RESULTS.md).

| Situation of the assignment | Covered by |
|---|---|
| several ready at a busy ground, crews on standby, an approved push | `TestApprovedPushHappens`, `TestStandByIsRemembered`, page test *ground* |
| joining a shift in progress, relief | `TestShiftStartsWarm`, `TestReliefNeedsTheWholeBriefing` |
| gate conflict, tugs, delays that go on | `TestGateConflict`, the tests of turnarounds in `atc/world` |
| a restriction for several flights | `TestFlowPrograms`, `TestDepartureTime`, `TestMissedSlot` |
| change of runway, weather, diversions | the scenarios in `atc/game`, `TestDivertAsks`, `TestDiversions` |
| light aircraft and airliners | `TestPatternAndAirlines`, `TestPlayerWorksThePattern` |
| coordination under workload | the tests in `atc/coord`, page test *releases* |
| misunderstandings | `TestCorpus`, `TestDifficult`, readback errors in `atc/engine` |
| ramps that lock up | `TestRampsKeepMoving`, 240 seeds; `TestManySeeds`, 192 seeds |
| long session with both sets of voices | 72 minutes at eight times the speed; no longer one |
| heavy radio, faster | the same run |
| save and go on; both careers | `TestCareer`, `TestModesAndRoles`, `TestTape`, the upgrade check |

## 8. For the owner

[docs/VALIDATION.md](docs/VALIDATION.md) is the list for the test on Windows; part 11 is what is new. Alpha 3 and more airports have not been begun.
