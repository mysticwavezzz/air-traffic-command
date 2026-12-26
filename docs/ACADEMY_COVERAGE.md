# What the academy teaches, and by what it is judged

Made by `scripts/curriculum/coverage.py` from `atc/academy/curriculum.json`; change the files in `scripts/curriculum`, not this one.

> A simulation for learning. It is not connected with the FAA, VATSIM, VATUSA or the virtual Washington center, awards none of their ratings, and is not for real air traffic control.

## Courses

| Course | Lessons | Exercises | Examinations | State |
|---|---|---|---|---|
| Observer: before you control | 5 | 0 | written | classroom only |
| S1: Clearance delivery and ground | 10 | 15 | written, oral, practical: s1-del-check, practical: s1-gnd-check | complete, for Raleigh-Durham |
| S2: Tower | 4 | 5 | written, oral, practical: s2-check | complete, for Raleigh-Durham |
| S3: Terminal radar | 5 | 10 | written, oral, practical: s3-dep-check, practical: s3-app-check, practical: s3-check | complete, for Raleigh-Durham |
| C1: Washington Center | 3 | 5 | written, oral, practical: c1-check | complete, for sector 32 |
| Controller-in-charge and supervisor | 2 | 0 | – | classroom only |
| Mentor and instructor | 1 | 0 | – | classroom only |
| Traffic management and data-side | 2 | 0 | – | classroom only |
| Tier 1 endorsements: Baltimore, Dulles and National | 0 | 0 | – | **not available:** There is no surface map or procedure data for these airports in this version, so there is nothing to practise on. |
| Potomac approach endorsements | 0 | 0 | – | **not available:** These areas are not simulated in this version. The James River area around Richmond is, in the career. |

## Competencies

"Seen in" are the exercises that ask for it to be shown. Where there are none, it is judged by the rules alone, or by questions.

| Competency | Rules it is judged by | Lessons | Seen in | Questions |
|---|---|---|---|---|
| How the network and its training work (`gen-network`) | `gcap-ratings`, `gcap-topdown`, `vzdc-endorsements`, `vzdc-training-path`, `vzdc-written`, `vzdc-solo`, `vzdc-consolidation` | obs-welcome, obs-local, mentor-teach | – | 8 |
| Who controls what (`gen-airspace`) | `duty-priority`, `first-served` | obs-airspace, obs-local, obs-watch | – | 5 |
| Clear transmissions (`radio-phrase`) | `message-format`, `numbers`, `takeoff-phrase`, `no-conditional` | obs-radio | – | 4 |
| Hearing what is read back (`radio-readback`) | `readback`, `readback-hold-short` | del-voice | – | 2 |
| Coordination by telephone and handoff (`coord-phone`) | `handoff`, `comm-transfer`, `relief`, `handoff-first`, `vzdc-zdc-turns` | gnd-runways, dep-handoffs, ctr-boundary, cic-shift, tmu-data | dep-demo, dep-ex, dep-hand-ex, app-final-ex, s3-both-ex, s3-dep-check, s3-app-check, s3-check, ctr-demo, ctr-hand-ex, ctr-arr-ex, c1-check | 6 |
| Reviewing and correcting a flight plan (`del-plan`) | `vzdc-rdu-clearance`, `amend-clearance` | del-plan, del-chart, del-changes | del-demo, del-chart-demo, del-first, del-charts, del-aircraft-ex, del-voice-ex, del-pdc-ex, del-changes-ex, s1-del-check | 6 |
| Choosing a departure procedure from the charts (`del-chart`) | `vzdc-ric-clearance` | del-chart | del-charts | 4 |
| Altitudes by direction, type and equipment (`del-altitude`) | `flight-direction`, `rvsm` | del-aircraft | del-aircraft-ex | 3 |
| Complete clearances (`del-clearance`) | `ifr-clearance`, `vzdc-rdu-frequency` | del-voice, del-changes | del-first, del-voice-ex | 4 |
| Digital clearances (`del-pdc`) | `vzdc-rdu-pdc` | del-pdc | del-pdc-ex | 3 |
| VFR departures (`del-vfr`) | `vzdc-rdu-vfr`, `vfr-altitude` | del-vfr | del-vfr-ex | 3 |
| Pushbacks and the ramps (`gnd-push`) | – | gnd-push | – | 2 |
| Taxi routes (`gnd-route`) | `taxi-route`, `vzdc-rdu-ground`, `vzdc-ric-ground` | gnd-taxi, gnd-push | gnd-demo, gnd-first, gnd-push-ex, gnd-cross-ex, s1-gnd-check | 3 |
| Keeping traffic off runways (`gnd-runway`) | `cross-explicit`, `cross-traffic`, `vehicle-runway` | gnd-runways | – | 4 |
| Current information (`gnd-atis`) | `atis`, `weather-duty` | gnd-taxi | – | 3 |
| Runway separation (`twr-runway`) | `same-runway-dep`, `same-runway-arr`, `landing-clearance`, `cancel-takeoff` | twr-departures, twr-arrivals, twr-mixed, twr-pattern | twr-arr-ex, twr-mixed-ex, s2-check | 6 |
| Line up and wait (`twr-luaw`) | `luaw`, `luaw-combined` | twr-departures, twr-mixed | – | 3 |
| Wake turbulence (`twr-wake`) | `wake-dep` | twr-departures, twr-mixed | – | 2 |
| Departure headings and releases (`twr-heading`) | `vzdc-rdu-tower`, `vzdc-rdu-release`, `vzdc-ric-release`, `vzdc-ric-tower`, `flow-time` | twr-departures, twr-mixed, tmu-flow | twr-demo, twr-dep-ex, twr-mixed-ex, s2-check | 8 |
| Departure control (`dep-climb`) | `radar-identification`, `vectoring`, `vzdc-rdu-departure` | dep-basics, dep-handoffs, s3-combined | – | 4 |
| Radar separation (`rad-separation`) | `radar-separation`, `safety-alert`, `visual-separation` | dep-basics, app-sequence, s3-combined, ctr-sector | – | 4 |
| Building a sequence (`app-sequence`) | `speed-control`, `vzdc-rdu-approach`, `vzdc-pct-ric` | app-sequence, app-final, s3-combined, ctr-arrivals | – | 6 |
| Turning onto the final and clearing the approach (`app-final`) | `final-vectors`, `approach-clearance` | app-final | app-demo, app-ex, app-final-ex, s3-both-ex, s3-app-check, s3-check | 5 |
| Working a sector (`ctr-sector`) | `vzdc-zdc-split`, `vzdc-zdc-ric` | ctr-sector, ctr-arrivals, tmu-flow | – | 5 |
| Boundaries and handoffs (`ctr-boundary`) | `sector-boundary`, `vzdc-pct-points` | ctr-boundary | ctr-first, ctr-hand-ex, ctr-arr-ex, c1-check | 4 |
| Running a shift (`sup-shift`) | `in-charge`, `combining`, `active-runway`, `rest`, `pilot-deviation` | cic-shift, sup-unusual | – | 3 |
| Things that go wrong (`gen-unusual`) | `emergency`, `lost-comm` | sup-unusual | – | 4 |

## Exercises

All start at the time given, with the weather that is on file for it unless "calm" is said. The traffic follows from the seed of the career, the number of the session and the exercise, so another try has other flights and the same faults; a rewind has the same flights. The seed of a session is kept in its record.

| Exercise | Position | Start | Minutes | Flights an hour | Set up | At least | To pass |
|---|---|---|---|---|---|---|---|
| `del-demo` Clearance delivery, shown | KRDU delivery | 2026-12-22T15:00Z | 15 | 30 | northeast flow; only departures; calm; plans: clean, old_sid, wrong_sid, clean | 1 aircraft; 1× cleared with a flight plan that is right | 0 points, at most 1 mistakes |
| `del-chart-demo` A wrong procedure, shown | KRDU delivery | 2026-12-22T15:00Z | 15 | 30 | northeast flow; only departures; calm; plans: old_sid, wrong_sid, old_sid | 1 aircraft; 1× cleared with a flight plan that is right | 0 points, at most 1 mistakes |
| `del-first` Your first clearances | KRDU delivery | 2026-12-22T15:00Z | 25 | 18 | northeast flow; only departures; calm; plans: clean, clean, no_code, clean, initial | 4 aircraft; 4× cleared with a flight plan that is right; 4× clearance read or sent | 70 points, at most 2 mistakes |
| `del-charts` Procedures that do not fit | KRDU delivery | 2026-12-22T15:00Z | 30 | 20 | northeast flow; only departures; calm; plans: old_sid, clean, wrong_sid, clean, no_sid | 4 aircraft; 4× cleared with a flight plan that is right; 2× departure procedure corrected | 70 points, at most 1 mistakes |
| `del-aircraft-ex` Altitudes and equipment | KRDU delivery | 2026-12-22T15:00Z | 30 | 20 | northeast flow; only departures; calm; plans: direction, no_rnav, clean, ceiling, clean | 4 aircraft; 4× cleared with a flight plan that is right; 1× altitude corrected | 70 points, at most 1 mistakes |
| `del-voice-ex` Clearances by voice | KRDU delivery | 2026-12-22T15:00Z | 25 | 18 | northeast flow; only departures; calm; plans: clean | 4 aircraft; 4× clearance read by voice; 4× cleared with a flight plan that is right | 70 points, at most 1 mistakes |
| `del-pdc-ex` Clearances by data link | KRDU delivery | 2026-12-22T15:00Z | 25 | 22 | northeast flow; only departures; calm; plans: clean, pdc_question, clean, old_sid | 4 aircraft; 3× clearance sent by data link; 4× cleared with a flight plan that is right | 70 points, at most 1 mistakes |
| `del-vfr-ex` VFR departures | KRDU delivery | 2026-12-22T15:00Z | 30 | 20 | northeast flow; only departures; calm; plans: vfr_follow, clean, vfr_pattern, clean | 4 aircraft; 2× VFR departure given a code and an altitude | 70 points, at most 2 mistakes |
| `del-changes-ex` Changes after the clearance | KRDU delivery | 2026-12-22T15:00Z | 35 | 20 | northeast flow; only departures; calm; plans: reroute, clean, old_sid, clean | 4 aircraft; 1× amended clearance given again; 4× cleared with a flight plan that is right | 70 points, at most 1 mistakes |
| `s1-del-check` S1 check: clearance delivery | KRDU delivery | 2026-12-22T15:00Z | 40 | 24 | northeast flow; only departures; plans: clean, old_sid, clean, direction, vfr_follow, clean, wrong_sid, pdc_question, clean, reroute | 7 aircraft; 6× cleared with a flight plan that is right; 2× wrong plan corrected | 75 points, at most 1 mistakes |
| `gnd-demo` Ground, shown | KRDU ground | 2026-12-22T15:00Z | 15 | 30 | northeast flow; calm | 1 aircraft; 1× taxi clearance with a route | 0 points, at most 1 mistakes |
| `gnd-first` First taxi routes | KRDU ground | 2026-12-22T15:00Z | 25 | 20 | northeast flow; calm | 4 aircraft; 4× taxi clearance with a route | 70 points, at most 2 mistakes |
| `gnd-push-ex` Pushbacks onto Alpha | KRDU ground | 2026-12-22T15:00Z | 30 | 26 | northeast flow; calm; quiet: True | 4 aircraft; 4× taxi clearance with a route | 70 points, at most 2 mistakes |
| `gnd-cross-ex` Across the east runway | KRDU ground | 2026-12-22T15:00Z | 30 | 28 | northeast flow; calm | 4 aircraft; 4× taxi clearance with a route | 70 points, at most 1 mistakes |
| `s1-gnd-check` S1 check: ground | KRDU ground | 2026-12-22T15:00Z | 40 | 28 | northeast flow | 8 aircraft; 7× taxi clearance with a route | 75 points, at most 1 mistakes |
| `twr-demo` Tower, shown | KRDU tower | 2026-12-22T15:00Z | 15 | 34 | northeast flow; calm | 1 aircraft; 1× takeoff clearance with a heading | 0 points, at most 1 mistakes |
| `twr-dep-ex` Departures only | KRDU tower | 2026-12-22T15:00Z | 30 | 24 | northeast flow; only departures; calm | 4 aircraft; 4× takeoff clearance with a heading | 70 points, at most 1 mistakes |
| `twr-arr-ex` Arrivals only | KRDU tower | 2026-12-22T15:00Z | 30 | 20 | northeast flow; only arrivals; calm | 4 aircraft; 4× landing clearance | 70 points, at most 1 mistakes |
| `twr-mixed-ex` Departures between arrivals | KRDU tower | 2026-12-22T15:00Z | 35 | 24 | northeast flow; calm | 4 aircraft; 4× takeoff clearance with a heading; 4× landing clearance | 70 points, at most 1 mistakes |
| `s2-check` S2 check: tower | KRDU tower | 2026-12-22T15:00Z | 40 | 24 | northeast flow | 10 aircraft; 5× takeoff clearance with a heading; 5× landing clearance | 75 points, at most 1 mistakes |
| `dep-demo` Departure control, shown | KRDU approach | 2026-12-22T15:00Z | 15 | 24 | northeast flow; only departures; calm | 1 aircraft; 1× departure offered to the next sector | 0 points, at most 1 mistakes |
| `app-demo` Approach control, shown | KRDU approach | 2026-12-22T15:00Z | 20 | 18 | northeast flow; only arrivals; calm | 1 aircraft; 1× approach clearance | 0 points, at most 1 mistakes |
| `dep-ex` Departures only | KRDU approach | 2026-12-22T15:00Z | 30 | 18 | northeast flow; only departures; calm | 4 aircraft; 3× departure offered to the next sector | 70 points, at most 2 mistakes |
| `dep-hand-ex` Departures and the center | KRDU approach | 2026-12-22T15:00Z | 35 | 24 | northeast flow; only departures; calm | 4 aircraft; 5× departure offered to the next sector | 70 points, at most 1 mistakes |
| `app-ex` Two streams, one runway | KRDU approach | 2026-12-22T15:00Z | 35 | 14 | northeast flow; only arrivals; calm | 4 aircraft; 3× approach clearance | 70 points, at most 2 mistakes |
| `app-final-ex` Onto the final | KRDU approach | 2026-12-22T15:00Z | 35 | 18 | northeast flow; only arrivals; calm | 4 aircraft; 4× approach clearance; 3× arrival sent to the tower | 70 points, at most 1 mistakes |
| `s3-both-ex` Departures and arrivals | KRDU approach | 2026-12-22T15:00Z | 40 | 24 | northeast flow; calm | 4 aircraft; 3× approach clearance; 3× departure offered to the next sector | 70 points, at most 1 mistakes |
| `s3-dep-check` S3 check: departure control | KRDU approach | 2026-12-22T15:00Z | 35 | 24 | northeast flow; only departures | 7 aircraft; 6× departure offered to the next sector | 78 points, at most 1 mistakes |
| `s3-app-check` S3 check: approach control | KRDU approach | 2026-12-22T15:00Z | 40 | 18 | northeast flow; only arrivals | 6 aircraft; 5× approach clearance; 4× arrival sent to the tower | 78 points, at most 1 mistakes |
| `s3-check` S3 check: all of it | KRDU approach | 2026-12-22T15:00Z | 45 | 26 | northeast flow | 9 aircraft; 3× approach clearance; 4× departure offered to the next sector | 78 points, at most 1 mistakes |
| `ctr-demo` The center, shown | ZDC32 center | 2026-12-22T15:00Z | 15 | 24 | calm | 1 aircraft; 1× aircraft offered to the next sector | 0 points, at most 1 mistakes |
| `ctr-first` Your first sector | ZDC32 center | 2026-12-22T15:00Z | 30 | 18 | calm | 4 aircraft; 3× aircraft taken from another sector | 70 points, at most 2 mistakes |
| `ctr-hand-ex` In and out | ZDC32 center | 2026-12-22T15:00Z | 40 | 24 | calm | 4 aircraft; 4× aircraft taken from another sector; 3× aircraft offered to the next sector | 70 points, at most 1 mistakes |
| `ctr-arr-ex` Arrivals | ZDC32 center | 2026-12-22T15:00Z | 40 | 26 | calm | 4 aircraft; 4× aircraft taken from another sector; 3× aircraft offered to the next sector | 70 points, at most 1 mistakes |
| `c1-check` C1 check: Gordonsville | ZDC32 center | 2026-12-22T15:00Z | 50 | 28 |  | 9 aircraft; 7× aircraft taken from another sector; 5× aircraft offered to the next sector | 80 points, at most 1 mistakes |

## Charts

Published by the FAA, cycle 2613, 2026-12-24 to 2027-01-21; United States government works. Pictures of these pages are in `resources/atc/charts/krdu`, with their sources and hashes in `index.json`.

| Chart | Kind | Words on it that can be marked |
|---|---|---|
| Airport diagram | airport | 16 |
| Hot spots, southeast | airport | 495 |
| BEXGO FIVE departure (RNAV) | departure | 214 |
| HOOKZ FIVE departure (RNAV) | departure | 210 |
| HURIC FOUR departure (RNAV) | departure | 211 |
| LWOOD FIVE departure (RNAV) | departure | 224 |
| OXFRD FIVE departure (RNAV) | departure | 221 |
| ROZBO FIVE departure (RNAV) | departure | 204 |
| SHPRD FOUR departure (RNAV) | departure | 201 |
| PACKK NINE departure | departure | 263 |
| PACKK NINE departure, text | departure | 147 |
| RALEIGH ONE departure | departure | 283 |
| RALEIGH ONE departure, text | departure | 186 |
| ALDAN arrival | arrival | 249 |
| BLOGS arrival | arrival | 375 |
| BRADE arrival | arrival | 240 |
| BUZZY arrival | arrival | 181 |
| DMSTR arrival | arrival | 187 |
| TAQLE arrival | arrival | 309 |
| ILS or LOC runway 5L | approach | 493 |
| ILS or LOC runway 5R | approach | 533 |
| ILS or LOC runway 23L | approach | 531 |
| ILS or LOC runway 23R | approach | 511 |
| RNAV (GPS) Y runway 5L | approach | 378 |
| RNAV (GPS) Y runway 5R | approach | 411 |
| RNAV (GPS) Y runway 23L | approach | 408 |
| RNAV (GPS) Y runway 23R | approach | 404 |
