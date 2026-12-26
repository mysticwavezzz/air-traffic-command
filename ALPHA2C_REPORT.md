# Alpha 2C: report

Private alpha for the owner. **Simulation only. Not for real-world ATC, flight planning or certification.** Not connected with the FAA, VATSIM or any airline.

Nothing here was run on real Windows, with a real microphone, or on the owner's computer. What was measured was measured on a rented Linux computer: 4 processors at 2.3 GHz, 16 GB, no graphics card. **What sounds, feels or looks right awaits human testing.**

## 1. In short

- All eight open bugs are fixed at their cause. Two more that nobody had reported were found on the way and fixed: aircraft that stood nose to nose at a runway exit for good, and a delay program that went on for days after its reason was over.
- A shift now begins in the middle of things. Crews remember what they were told. Tugs, gates, trucks and crews are shared, so one late flight makes the next one late.
- New at the airport: vehicles that ask for the runway, a light aircraft in the pattern, gates that are taken, departure times from traffic management.
- The game needs about a third less memory in ordinary play.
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

@@MEASURED@@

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
- The page is tried with Chromium only.

## 7. Tests

@@TESTS@@

## 8. For the owner

[docs/VALIDATION.md](docs/VALIDATION.md) is the list for the test on Windows; part 11 is what is new. Alpha 3 and more airports have not been begun.
