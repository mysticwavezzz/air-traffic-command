# Alpha 2B: operational realism, intelligence and immersion

**Simulation only. Not for real-world ATC, flight planning or certification.** Not affiliated with the FAA, VATSIM or any airline or maker of equipment.

For the manager. Tag `alpha-2b`, on branch `alpha-2b`; the version before is the tag `alpha-2a.2` (code) and `alpha-2b-base` (the same, where this work began). Nothing was pushed or published.
The two packages are `air-traffic-command-windows-amd64.zip` and `air-traffic-command-linux-amd64.tar.gz`; their hashes are in `SHA256SUMS`.

## 1. In short

- Flights prepare, run late, turn back and rotate by themselves, and say why. Crews push back on the ramp without asking and ask where they have to.
- Displays are drawn from simulated sensors, no longer from the truth.
- The fault of 2A by which words said on the telephone could end up on the radio is fixed and tested.
- 196 spoken calls (synthetic voices; 80 of them hard ones) gave no wrong instruction: 165 were understood, 17 were rightly questioned because they were wrong or incomplete, 14 had to be said again. The first sound of the answer comes about a second after the key is let go.
- 53 voices. **The owner has listened to samples of both synthesizers and finds that Pocket TTS sounds more like real people, and Kokoro more like a robot.** This release still speaks with Kokoro; Pocket TTS is the next piece of work, on the owner's word (section 6).
- **Never tried: a real Windows computer, a real microphone, the RX 9070 XT.** The owner has heard samples, but not played. [docs/VALIDATION.md](docs/VALIDATION.md) is the list for that.

## 2. What was asked for, and what there is

*New*: works and is tested automatically. *Improved*: was there, and is better. *Partial*: works within the limits named. Everything here was tested by programs only.

| § | Subject | State | What there is | Limits |
|---|---|---|---|---|
| 4–5 | Flights from gate to gate | new | cleaning, fuel, bags, boarding, doors, by kind of operator (airline, regional, cargo, business, private); late inbound aircraft, crews, gates taken, snags; reasons for every delay; out, off, on, in; diversions, cancellations, return to the gate | lengths are the game's own estimates, no airline's. Cancellations are rarer than in the public records |
| 6–7 | Ramp and pushback | new | nobody asks on the ramp; approval for a push onto a taxiway, under a traffic program, or while ground controls pushbacks; tugs; tail direction; circles of waiting aircraft are led apart | no public document says who runs Richmond's ramps, so the library says that this is assumed. The line between ramp and movement area is approximated |
| 8 | Transponders | new | off, standby, no altitude, wrong code, swapped digits, doubled code, IDENT, reset | |
| 9 | Surveillance | new | sensors with rate, range and misses; echo only, coasting, lost, found again, identified by the controller; a test compares everything that is sent to a display with what the sensors know | plain models, not Richmond's real sensors. No claim that it has ASDE-X or ASSC |
| 10 | Voices | improved | 53 profiles, 27 of them new; radio, telephone, ATIS, blocked transmissions; three new controls | the owner has heard samples: the radio effect is good enough, the voices sound rather like a robot |
| 11 | Recognition | improved | the telephone fault; corrections of one item; greetings; altimeter; a cut call is never applied in part | synthetic voices only |
| 12 | Language model | unchanged | rewords feedback, explanations and articles; off by default; cannot change anything; the text of its own if it is late or wrong | tried with a stand-in server only. Not used on the radio or telephone |
| 13 | ATIS | new | versions with letters; each crew has the one it heard; the letter is said, asked for and told | |
| 14 | Crews and computer controllers | improved | hesitation, missed calls, questions, corrections; computer controllers miss a readback now and then; no two takeoffs at once on runways whose traffic crosses | |
| 15 | Procedures | improved | rules by edition (7110.65CC from December 24, 2026, BB before); new: current information | letters of agreement were not read. ILS hold lines are missing at both airports. No public procedures were found for Norfolk |
| 16 | The world goes on | improved | at most 24 hours at a time; the same result every time; being away never counts against anybody | |
| 17 | Career | improved | colleagues write when it matters to the player, each thing once; shift lengths as they were | no real ratings |
| 18 | Training | improved | 15 lessons (3 new), 17 exercises (5 new); passed by what the record shows, not by a model | made-up situations; the kind of event they are based on is named |
| 19 | News | improved | articles about what the world counted: what began, updates, the end with its effects, a summary a day | marked as simulated |
| 20 | Investigations | improved | what the display showed, what was understood and how certain, who had the aircraft, telephone, edition of the rule; causes: controller, crew, recognition, equipment, computer controller, not observable, undetermined; only the first has consequences; appeal | whether a computer controller caused it is inferred from who spoke last |
| 21 | Interface | improved | labels on the ground map keep their places; tracks, ATIS, flight times, takeoff sequence, PUSH CTL | the design of 2A is kept |
| 22 | Performance | measured | section 4 | not on the target computer |

**Deferred**: Pocket TTS as the first engine with Kokoro behind it (asked for by the owner, next); a language model on the telephone; ILS hold lines; three center sectors at once; wingspan limits of taxiways.
**Blocked**: letters of agreement, a Norfolk procedure document, Richmond's ramp control and sensors (no public source found or reachable); anything that needs the real computer or a person.
**Not begun, as told**: more airports, 3D, multiplayer, a connection to any network, Alpha 3.

## 3. Faults found and fixed on the way

- Words spoken on the telephone went to the radio if the call ended while they were recognized. The line is now fixed when the key goes down.
- Speaking again at the moment an answer arrived could be refused with "still working on the last transmission".
- 27 new voices were first not mixed at all, because the file of voices has one more than there are names. A test now builds such a file and compares.
- "Altimeter 29.82" was not understood.
- Two takeoffs at once on runways 2 and 34, whose departures cross, by the computer's tower. It came up at 20 arrivals an hour; the earlier version could do it too.
- At a center the advice repeated "descend via the arrival" and never said to hand an aircraft on, so that following it failed the exercise. Also in 2A.
- The advice corrected a wrong readback in the air too late.
- Three or more aircraft could wait for each other in a circle on a ramp.

## 4. Measurements

On 4 virtual processors, without a graphics card. **These say nothing certain about the Ryzen 7 5800X3D and RX 9070 XT**; `atc.exe bench` measures there.

The same computer, one after the other, for 2A and 2B:

| | 2A | 2B |
|---|---|---|
| Work for a second of the game, 42 aircraft, median / 95 % | 0.43 / 0.92 ms | 0.49 / 1.24 ms |
| the same, 48 aircraft | 0.48 / 1.48 ms | 0.72 / 1.90 ms |
| the same, 71 aircraft | 0.92 / 2.77 ms | 1.05 / 3.03 ms |
| How much faster than real time, 71 aircraft | 860 times | 772 times |
| Memory for the world and the game | 119 MB | 120 MB |
| Drawing of the ground map with 60 aircraft, 1280 wide, 95 % | 0.4 ms | 2.7 ms |
| Drawing of the tower map, the same | 1.0 ms | 2.3 ms |
| Drawing of the radar with 120 aircraft, the same | 3.1 ms | 4.5 ms |
| From picture to picture, 95 % | 17 ms | 17 ms |

2B does more, and costs a little more. The ground map is slower to draw because labels now keep clear of each other (36 labels, none on another). A picture has 16.7 ms.

Speech, on the same computer:

| | Median | 95 % |
|---|---|---|
| From letting go of the key to the text, ordinary calls (100) | 0.16 s | 0.19 s |
| to the first sound of the answer | 0.81 s | 0.99 s |
| to its end | 1.42 s | 1.70 s |
| First sound, long clearances (15) | 0.97 s | 1.00 s |
| First sound, with two processors busy (15) | 1.57 s | 2.00 s |

The first answer after the start of the program takes about 3 s. Recognition takes about 690 MB of memory, everything together 2.6 GB.

A computer that works alone, eight shifts of two hours each, the same days for both versions:

| | Departures | Arrivals | Go-arounds | Losses of separation |
|---|---|---|---|---|
| 14 arrivals an hour, 2A | 200 | 210 | 1 | 1 minor |
| 14 arrivals an hour, 2B | 200 | 208 | 1 | 0 |
| 20 arrivals an hour, 2A | 278 | 245 | 2 | 0 |
| 20 arrivals an hour, 2B | 280 | 241 | 2 | 0 |

At 20 an hour a few arrivals fewer have landed when the two hours are over, and aircraft wait a little more often.

## 5. Tests

[TEST_RESULTS.md](TEST_RESULTS.md) has every check. The matrix of 118 checks ran once from beginning to end, on the code of commit 026e61b: 116 passed and 2 failed.

1. The list of data files had old hashes for the lessons and exercises. In mending it, the list was found to lack five files of center sectors, and the script that writes it would have dropped 1,037 photographs without a word. All of that is mended, and the check now also fails for a file that is not listed.
2. The check of the upgrade could not take relative paths. Mended.

As the owner wishes, only the failed checks were run again, and those of the final packages; both passed. The program itself did not change after the matrix. The test of the Tower Cab failed when run for pictures, because the browser halves the turns of the wheel at double size; the test now allows for it and passes both ways.

Not run: the days-long stress test, as agreed for later; more than two displays; another browser than Chromium.

## 6. Pocket TTS or Kokoro

[docs/VOICES.md](docs/VOICES.md) has the table. Pocket TTS begins to speak after 0.11 s instead of 1.06 s for a whole transmission and needs about half of the work, with the same intelligibility (19 against 16 of 123 words written differently). It has about 22 English voices, some not for commercial use, no control of pace, and no Windows build that was made or tested here. Kokoro has 53 with what was added and is within the aim for the wait. On these numbers Kokoro would have stayed. The owner then listened: Pocket TTS sounds more like real people, Kokoro "okay, more like a robot", and the radio effect is good enough. So Pocket TTS is to become the first engine and Kokoro the one behind it. That is not in this release, because it needs a Windows build, a voice for each crew from those with a clear license, a quicker pace (Pocket took nearly twice as long for some calls) and the tests for names and numbers again. Samples of the same sentences by both are in `compare/`.

## 7. Licenses and what is included

Nothing new was put into the program: no new library, model or picture. `THIRD_PARTY_NOTICES.md` and `DATA_MANIFEST.json` are complete by `scripts/check_notices.py`. The speech models are downloaded by the owner and checked by hash: Parakeet TDT 0.6B v2 (NVIDIA, CC BY 4.0) and Kokoro 82M v1.0 (hexgrad, Apache-2.0).
The samples of Pocket TTS in this report were made with its English model (Kyutai, CC BY 4.0) and its voice "michael" (VCTK corpus, speaker p360, CC BY 4.0).

## 8. Install, upgrade, go back

In [RELEASE_NOTES.md](RELEASE_NOTES.md). Careers of 2A open; a copy is made first, which 2A can still open (`scripts/check_upgrade.sh` tests both). A shift that was left unfinished in 2A is refused and dropped, because the same inputs would no longer lead to the same shift.

## 9. Known limits

- Everything in "Never tried" above.
- The confidence of the recognizer is an estimate from the sound and the text, not a number the model gives.
- Sometimes two taxiing aircraft pass at about 30 feet on a crowded ramp.
- The program is not signed; Windows will warn.
- The rest is in [IMPLEMENTATION_STATUS.md](IMPLEMENTATION_STATUS.md).
