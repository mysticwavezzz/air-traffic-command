# What the registration tool made of five airports

FAA data of 2026-12-24 (cycle 2613). Only KCHO has a `corrections.json`: stands
that no map has, each with its source. The five are trials in `airports/`, which is not part
of the repository or of the game that is given to players.

| | result | stands that work | trips without a fault | busy hours without a jam | shifts that went well |
|---|---|---|---|---|---|
| KCHO, small | usable | 14 of 14 | 27 of 27 | 4 of 4 | 6 of 6 |
| KRIC | usable with limits | 46 of 46 | 93 of 96 | 4 of 4 | 8 of 8 |
| KRDU | usable | 52 of 52 | 108 of 108 | 4 of 4 | 8 of 8 |
| KBOS, complex | usable | 106 of 106 | 217 of 218 | 4 of 4 | 10 of 10 |
| KATL, very large | usable | 212 of 212 | 426 of 429 | 4 of 4 | 8 of 8 |

"Usable" means that these checks passed. It does **not** mean that an airport is
as at the real facility: no SOP or letter of agreement was read, and no person
has compared it.

## What the trials found, and what was changed for it

The tool or the game was changed, not the airports.

| found at | what was wrong | now |
|---|---|---|
| KBOS | the game stopped: the chosen scenario had no arrivals | only scenarios with traffic both ways are used, and the game does without what is not there |
| KBOS | no traffic: rates of zero, and exits with a name for each runway | both ways to write a scenario are read |
| KBOS | everybody waited for ever at a hold line past the end of runway 15L | the tower gives a clearance for that too |
| KBOS | no taxiway leads to the very end of 4R and of 15L | aircraft get on at the next one; the report says how far on |
| KBOS | 27 lines on the terminal ramp became parking places | near gates they are taken as what they are, lines to the gates |
| KBOS | gates for one jet counted as two for very small ones | they are taken as gates for one jet at a time |
| KATL | the game was too slow: it looked for ways that do not exist again and again | it remembers them; 70 minutes take 6 seconds |
| KATL | taxiways such as SG14 were not understood on the radio | they are, written and said |
| KRDU | an aircraft that stopped at a hold line was past it by a rounding error, and blocked runway 5L | it is not |
| KRIC | crossings were suggested in words that the game did not understand | the taxiway is named |
| KRIC | arrivals took an exit without a name, which leads nowhere, and blocked the airport for the rest of the day | it is not chosen for having no name |
| all | hold lines were missed | they are looked for with the red signs beside them |

## Whole days

The computer worked every position from midnight to midnight, with the traffic
of the career world. This is the game's own measure, not a comparison with the
real airport.

| | departures planned | took off | landed | taxi out, median and longest | out for more than an hour |
|---|---|---|---|---|---|
| KRIC | 110 | 128 | 131 | 10 and 15 min | none |
| KATL | 500 | 369 | 341 | 8 and 20 min | none |

What the whole days found, and what was changed in the game for it:

- One that went around was taken off its next approach again and again. It flew circles until the end of the day, and center held others back for it.
- A vehicle sent onto a runway as an aircraft was lined up on it: each waited for the other. The driver gives way now.
- Center counted departures as arrivals and held everybody when many left.
- All departures of KATL used one runway: both when they were scheduled and after a turn of the wind. They are shared out by direction now, as the scenario has it, and parallel runways keep their share when the wind turns. Where runways cross, the best one takes them all, as before.

## What is still not right

- The computer's approach controller lands everybody on one runway. That is about 20 an hour; the real KATL lands on three and has more than twice this traffic.
- On the whole day of KRIC the tower gave one landing clearance with a vehicle on the runway. That is not looked into yet.
- On the whole day of KATL aircraft came too close 12 times, mostly two departures from different runways that turned the same way at the same time, and 3 landing clearances were given with an aircraft on the runway. With all departures on one runway it was 205 times. The tower does not yet time the takeoffs of one runway by those of the other.
- 74 lead-in lines at gates in Boston and Atlanta, and some elsewhere, do not show in the photograph. They follow from the building and the jet bridge. Each report lists its own.
- Some gates were left out for want of room beside the next one. The reports list them.
- At KATL and KBOS aircraft leave the mapped outline of the pavement for a moment on many trips. In most places the outline is short, not the way.
- A wing passes close to a building on some trips, mostly at KATL.
- The game has one ground and one tower position. The real KATL has several.
- Departures are all handed to one center sector.
- Names of taxiways could not be read from the FAA diagrams of KRIC, KRDU and KATL, whose text is drawn. They come from the map alone. At KRIC the map calls a connector U1 that the diagram calls U3; the report points it out.

## Tests

- `python -m unittest` in `tools/airport/tests`: 22 tests.
- `go test ./atc/ground ./atc/facility ./atc/game ./atc/ui ./atc/radio ./sim`: passed. After the last change, to how taxiway names are heard, only `./atc/radio` and the KATL checks were run again.
- `./atc/engine` and `./atc/viceair` have five failures that were there before this work: TestRampsKeepMoving/20-5, TestManySeeds/20-17, TestGateConflict, and TestVoiceCases C19 and C20.
- The commands were tried on copies: register, dry run, validate, repair, update, rollback, report, list, a correction without a source, and wrong identifiers. Two registrations from the same data gave the same file.
- KCHO was opened in the game: map, strips, radar and the tower cab with its photograph.
