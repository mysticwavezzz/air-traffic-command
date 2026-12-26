# What the registration tool made of five airports

FAA data of 2026-12-24 (cycle 2613). Nothing was corrected by hand: no airport
has a `corrections.json`. The five are trials in `airports/`, which is not part
of the repository or of the game that is given to players.

| | result | stands that work | trips without a fault | busy hours without a jam | shifts that went well | hold lines seen in the photograph | what a person has to do |
|---|---|---|---|---|---|---|---|
| KCHO, small | usable | 10 of 10 | 19 of 19 | 4 of 4 | 6 of 6 | 5 of 6 | nothing |
| KRIC | usable | 48 of 48 | 96 of 98 | 4 of 4 | 8 of 8 | 22 of 25 | nothing |
| KRDU | usable | 50 of 50 | 102 of 102 | 4 of 4 | 8 of 8 | 24 of 26 | nothing |
| KBOS, complex | usable | 103 of 103 | 210 of 214 | 4 of 4 | 10 of 10 | 50 of 65 | nothing |
| KATL, very large | usable | 207 of 207 | 416 of 419 | 4 of 4 | 8 of 8 | 125 of 140 | nothing |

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
| all | hold lines were missed | they are looked for with the red signs beside them |

## What is still not right

- 74 lead-in lines at gates in Boston and Atlanta, and some elsewhere, do not show in the photograph. They follow from the building and the jet bridge. Each report lists its own.
- Some gates were left out for want of room beside the next one. The reports list them.
- At KATL and KBOS aircraft leave the mapped outline of the pavement for a moment on many trips. In most places the outline is short, not the way.
- A wing passes close to a building on some trips, mostly at KATL.
- The game has one ground and one tower position. The real KATL has several.
- Departures are all handed to one center sector.
- Names of taxiways could not be read from the FAA diagrams of KRIC, KRDU and KATL, whose text is drawn. They come from the map alone. At KRIC the map calls a connector U1 that the diagram calls U3; the report points it out.

## Tests

- `python -m unittest` in `tools/airport/tests`: 20 tests.
- `go test ./atc/ground ./atc/facility ./atc/game ./atc/ui ./atc/radio ./sim`: passed. After the last change, to how taxiway names are heard, only `./atc/radio` and the KATL checks were run again.
- `./atc/engine` and `./atc/viceair` have five failures that were there before this work: TestRampsKeepMoving/20-5, TestManySeeds/20-17, TestGateConflict, and TestVoiceCases C19 and C20.
- The commands were tried on copies: register, dry run, validate, repair, update, rollback, report, list, a correction without a source, and wrong identifiers. Two registrations from the same data gave the same file.
- KCHO was opened in the game: map, strips, radar and the tower cab with its photograph.
