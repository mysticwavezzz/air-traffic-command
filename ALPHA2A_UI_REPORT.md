# Alpha 2A: the interface, rebuilt

**Simulation only. Not for real-world ATC, flight planning or certification.** Not affiliated with the FAA, VATSIM or any maker of a display shown as a reference.

## 1. What was done

Every screen was replaced: six position displays in five designs, and all pages outside of a shift. The simulation, careers, assessment, saves and API are as in alpha 1.1; no API call was added or changed. Alpha 1.1 (stands and taxi lines at Richmond) is the base and is included.

One fault outside the interface was fixed because a test met it: a clearance heard as "maintain**ed** 5000" was refused with "squawk code not heard".

Nothing of the remaining Alpha 2 features was begun.

The Tower Cab came after this report and has [its own](TOWER_CAB_REPORT.md).

## 2. Starting, finding and resetting

- Windows: unpack, run `atc.exe selftest`, `get-speech.bat` once, then `atc.exe`.
- **Work:** Control, choose kind, facility and position, Start. A career shift is also one button on Home.
- **Talk:** hold Space, or PTT in the bar. Its light is green when ready, red while you talk, yellow while it recognizes. Without speech there is one short note in the bar.
- **Keys:** T transcript, S strips or list, M ruler, Alt+1 to 4 positions, 0 whole view.
- **Reset a display:** View, "Reset this workspace". Notes and the order of strips stay.
- **Theme and size:** Settings, Appearance. The displays of a shift are always dark.

## 3. The positions

Pictures are in `pictures/`: `before/` is alpha 1, `controlling/` this version, both at 1280x720 and 2560x1440, 100% zoom, device pixel ratio 1. References are the files of the handoff ZIP and are not included here or in the program.

| Position | Before | After | Reference | What is new | What differs from the reference |
|---|---|---|---|---|---|
| Delivery | `before/RIC_DEL-*` | `controlling/RIC_DEL-*` | 06 vStrips, 07 vTDLS | strips laid out as FAA departure strips, with boxes to write in; requesting, awaiting readback, filed, transferred; at the right the state, the clearance in the order it is read, the plan as filed, the field | no data link: clearances are spoken. Nothing is cleared by moving a strip |
| Ground | `before/RIC_GND-*` | `controlling/RIC_GND-*` | 04 ASDE-X, 08 FAA diagram | pavement in true width, turnable, second map of the terminal ramp, two-line labels with destination or stand and the open request; compact strips | no radar tracks or coast lists: positions are the simulation's own. Our letters for stands |
| Tower | `before/RIC_TWR-*` | `controlling/RIC_TWR-*` | 03 Tower Cab, 04 ASDE-X | board per runway in use: occupied, final to 12 miles, who waits; radar beside the map, movable, or on another monitor | no 3D view |
| Approach | `before/PCT_RIC-*` | `controlling/PCT_RIC-*` | 01 STARS, 09 VICE | green key block, half keys, status and list text on the display, blue targets with fading history, maps switched one by one | fewer keys, all of which do something; own wording and layout |
| Center 32, 12 | `before/ZDC_*` | `controlling/ZDC_*` | 02 ERAM | flat key row, boxed time, yellow four-line blocks, limited blocks for others, slashes and diamonds, opens on its own sector | no keyboard command line, no CPDLC, no conflict probe |

**Common.** One bar of 28 pixels. The radars have more than 85% of the window (93% at approach). Handoffs, calls, releases, alerts and advice are lines of one small list, "Coordination", at the edge; ACK takes an advice off the list and changes nothing else, and a conflict alert has no ACK: it stays as long as the conflict. Windows move, fold away, are kept per position and are brought back if the window is smaller.

### Data blocks

| Display | Line 1 | Line 2 | Line 3 | Line 4 |
|---|---|---|---|---|
| Approach, own | callsign, and who a handoff was offered to | altitude in hundreds, trend, speed in tens, wake category; in turn with runway, exit or airport and type | assigned altitude, only when selected and not reached | |
| Approach, others | callsign | altitude and trend; VFR: altitude only | | |
| Center, own | callsign | altitude, `C` level at the assigned one, or arrow and assigned | type and speed; `H-IN`, `H-` and sector during a handoff | destination or exit |
| Center, others | callsign | altitude | | |
| Tower radar | callsign | altitude, speed in tens, type | | |
| Airport maps | callsign | type, and destination or stand; speed over 40 knots | the open request, `*TAXI` | |

`CA` stands above a block in conflict, which is also red and ringed.

## 4. Outside of a shift

References: 01 to 03 Apple Calendar, Mail and Settings, 04 and 05 MSFS, 06 and 07 FlightGlobal, 10 VICE session window.

| Page | Before | After (`-light`, `-dark`) | What is new |
|---|---|---|---|
| Home | `before/office-home` | `home` | one next step with its button; messages, news, qualification, shifts |
| Control | `before/office-control` | `control` | kind, facility, positions with eligibility, options, one Start |
| Schedule | `before/office-schedule` | `schedule` | week of suggested and worked shifts, now line, details beside it |
| Career | `before/office-career` | `career` | tree with what each takes and what is done |
| Training, Lessons, Procedures | `before/office-training` | `training`, `lessons`, `library` | lists with a reading view and the test |
| Facility | `before/office-facility` | `facility` | flights to sort and filter, roster, map and its sources |
| Messages | `before/office-messages` | `messages` | search, unread, link to the shift or review meant |
| Aviation News | `before/office-news` | `news`, `news-first` | lead story, sections, article page; all marked as simulated |
| Records | `before/office-records` | `records`, `sessions` | filter, debriefing with score, replay with marks |
| Settings | `before/office-settings` | `settings`, `settings-appearance` | grouped; radio and sound first |

`off-duty-new-virtual/` is a career a day old in the VATSIM-inspired mode, `off-duty-progressed-professional/` one in the FAA-inspired mode after four shifts and two checks. That second one was played by the program's own test through the normal engine; nothing in it was written in by hand. `off-duty-start/` is the first screen, empty and with a career.

`controlling-details/`: selected flight, rotated map, telephone, zoom with list and transcript, maps, menu, settings, relief, observer.

## 5. Tests

On Linux, in Chromium without a graphics card. After the suites ran, three small things were changed and checked by themselves: the message for a shift that cannot go on, a stray note on the first screen, and a margin there.

| Check | Result |
|---|---|
| Go tests, all packages under `atc/` | passed; `radio`, `ui`, `voice` and `console` again after the last change to them |
| Spoken by a synthetic voice through the page's push-to-talk: delivery, ground, tower, landing, approach, center | passed. In the first round tower failed once while two tests shared the computer (section 6) and delivery met the "maintained" fault; both passed when run again, delivery with the fix |
| Releases stopped and given again by telephone | passed |
| Windows, notes, order of strips, another monitor; moving a strip gives no clearance | passed |
| Every page: nothing cut off, contrast 4.5 or more, names, focus, keys, back; positions at 5 sizes, 15 pages at 2 | passed |
| Old layout replaced and notes kept, reset, light and dark on 12 pages, an observer cannot act (new test `looks`) | passed |
| A shift of this version left in the middle, opened and resumed | passed |
| A career of alpha 1 | opens. **A shift that alpha 1 left unfinished cannot be resumed**, see section 6 |

Drawing with 120 aircraft on radar and 60 on the ground (`scripts/ui_test.js dense`):

| Position | Width | Drawing p50 | p95 | Frame to frame p95 |
|---|---|---|---|---|
| RIC_GND | 1280 | 0.7 ms | 1.7 ms | 17 ms |
| RIC_TWR | 1280 | 0.5 ms | 1.0 ms | 17 ms |
| PCT_RIC | 1280 | 2.3 ms | 3.1 ms | 17 ms |
| RIC_GND | 2560 | 0.7 ms | 1.3 ms | 17 ms |
| RIC_TWR | 2560 | 0.5 ms | 0.9 ms | 17 ms |
| PCT_RIC | 2560 | 1.7 ms | 2.3 ms | 17 ms |

In pictures at double pixel density (5120 wide, without a graphics card) drawing took up to 24 ms at p95, more than a frame. Nothing here says how fast your computer is.


**Not run for this version**, at the owner's wish until the first trial: the full acceptance matrix (33 minutes; last passed at alpha 1), the package check under Wine, and the days-long stress run. The last stress run, on alpha 1.1, had one minor finding in 12 days: two aircraft at 1.9 miles and 885 feet in the air.

**Still open for you:** a real Windows computer, a real microphone and headset, a real voice, a graphics card.

## 6. Defects and limits

- A shift that alpha 1 left in the middle cannot go on. It is resumed by playing it again, and alpha 1.1 drew the stands and taxi lines anew. The program now says so and offers to drop the shift; the career, hours and records are not affected. Finish open shifts before updating.
- On a loaded computer recognition takes four seconds instead of about one. If a telephone call ends in that time, the words go to the radio and get "say again".
- At 1280 pixels, data blocks in a crowded corner of the terminal ramp can cover each other; the ramp window or zoom helps. Below 1100 pixels the ramp window is hidden.
- The schedule draws worked shifts one hour long, because the records list has no length.
- News texts are short, so an article is one or two paragraphs.
- With a save of alpha 1, windows and radar settings start anew once.
- The line under a runway name in the tower's board shows only flights already on final.
