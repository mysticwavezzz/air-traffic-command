# The airport registration tool

`./airport register ICAO` makes an airport of the simulator from its identifier
alone. [HAIKU_AIRPORT_GUIDE.md](HAIKU_AIRPORT_GUIDE.md) says how to use it. This
page says how it works, where everything comes from, and what it cannot do.

Simulation only. Not for real-world air traffic control, flight planning or
certification.

[AIRPORT_TOOL_RESULTS.md](AIRPORT_TOOL_RESULTS.md) has what came of five airports.

## What it does

| step | in | what comes out |
|---|---|---|
| get the data | `sources.py`, `diagram.py` | files in `~/.cache/atc-airport`, each with its sha256; nothing is fetched twice |
| lines | `field.py`, `paint.py`, `diagram.py` | the map, the FAA airport diagram and the photograph together (see below): the mapped lines, moved onto the paint that the photograph shows; joined where they meet; curves; hold lines where they are painted |
| stands | `stands.py`, `aircraft.py` | gates with the jet bridge or the building that they belong to, which way the aircraft stands, the lead-in line, where it is pushed to |
| ground | `ground.py` | pavement, buildings, curves for each turn and size of aircraft, the file that the game reads |
| procedures | `procedures.py` | positions and frequencies, runways in use, airspace, SIDs, STARs and approaches |
| check | `cmd/airportcheck` | the game itself tries every stand, turn and position |
| repair | `build.py` | what the checks found is put right where the data allows it, and the checks run again |
| keep | `registry.py`, `report.py` | a new version replaces the old one in one step; the old one is kept |

Everything lands in `airports/ICAO/`, apart from the airports that the game
comes with (`resources/atc/facilities/`), which are never touched. The game
reads the directory only when it is told to: `atc -airports airports`. Where
both have an airport, the game's own one is used, unless `-airports-over` is
given.

## How lines are recognized

The FAA's airport diagram comes first. Two other sources help it, and nobody
has to line anything up:

1. **The FAA airport diagram** says which taxiways there are, what they are called, what shape the pavement has and where the names are printed. Its runways are laid on the published ones. Then it lines itself up: where the photograph shows a centerline, the tool measures how far the middle of the drawn taxiway is from it, and shifts the drawing by that around there (`line_up`). Before this the drawing was typically 4 to 7 ft from the paint at the airports measured.
2. **The map** (OpenStreetMap) says how lines join, and has what the diagram leaves out: lanes and gates on the aprons. A mapped line where the diagram has no pavement and the photograph no paint is left out (`not-charted`). A taxiway that only the diagram has is added down its middle (`from-chart`), with or without paint, unless it only goes round a building or over an open apron.
3. **The photograph** says exactly where the paint is. Lines are pulled onto it. The diagram tells the middle line from the edge stripe beside it. Where there is no paint and the line is more than 8 ft from the middle of the drawn taxiway, it is put there (`into-the-middle`).

What is drawn: every line looks the same, painted or not, and nothing comes or
goes with the zoom. Where lines lie on the same paint, one of them. Turning
lines lead up to a runway and end at its edge. The lead-in lines of gates are
not drawn. With the whole airport in view the names of taxiways stand where
the FAA's diagram prints them; closer in they are placed so that every taxiway
in sight has its name.

## How gates are placed

1. The door comes from the map; the wall and the way out from the building.
2. `aircraft.py` looks for aircraft parked at the doors: body, both wings, nothing beside them. Each is given to the gate that fits it best. Its stand is where it stood, at the angle at which it stood.
3. Gates without an aircraft: all gates along one wall are placed together, at one angle, at least 78 ft apart and in order, where the paint speaks most for it.
4. The line goes straight out to the taxilane. Only if that cannot be, it bends once, and only as the last resort it is searched for on a grid.

Stands that no map has can be put into `corrections.json`, each with its source:
`"stands": [{"id": "N1", "at": [lat, lon], "out": 215, "label": "...", "source": "..."}]`
(`out`: the true direction in which the tail points).

## Sources

| source | for what | license |
|---|---|---|
| FAA NASR subscription (28 days) | runways, elevations, frequencies, tower, approach control | public domain |
| FAA d-TPP | the airport diagram: names of taxiways; the list of procedures | public domain |
| FAA Digital Obstacle File | the control tower: where, how high, how exact | public domain |
| OpenStreetMap, by way of Overture Maps | taxiway lines, gates, jet bridges, aprons, buildings | **ODbL 1.0: "© OpenStreetMap contributors" has to be shown, and a database made from it stays under that license** |
| USDA NAIP and USGS National Map | the photograph: paint, hold lines, pavement, the view from the tower | public domain |
| the simulator's scenarios (VICE) | airspace, traffic, routes | GPL-3.0, as the game |

Where sources differ: the FAA's runways are taken over the map's, the paint in
the photograph over the map's lines, and the diagram's names over the map's.
Each `REPORT.md` names the sources with their dates.

**Not read by the tool**: SOPs and letters of agreement. They are written for
people, differ from facility to facility and often may not be passed on. Which
position has which airspace comes from the simulator's scenarios. The report
does not claim more.

## What is never made up

- A gate is only where the map has one, and only with room for an aircraft. Its number is the map's. Parking places without a number are called GA1, CARGO1 and so on, and the report says that these numbers are ours.
- A taxiway is only where the map or paint in the photograph has one. What is found by paint alone is listed in the report.
- A hold line that cannot be seen is put at the distance that the airport's own geometry gives, and is listed as such.
- The end of a line on a ramp is a parking place only away from the gates. Within 400 ft of one it is a part of the lines to the gates.
- Where no taxiway leads to the very end of a runway, aircraft get onto it at the next one, and the report says how far on that is.
- A frequency that the FAA does not list is not there, and the position is left out.
- An airport without airspace in the simulator gets its layout, and its positions are "not tried".

## The checks

| | |
|---|---|
| `load` | the game accepts the file |
| `reach` | each stand has a way to and from every runway end in use, with a push back |
| `drive` | aircraft of several sizes drive there: do they stay on pavement, clear of buildings, without sliding, jumping or turning tighter than they can |
| `jam` | an hour of heavy traffic: does anything get stuck |
| `play` | every position and direction is worked by the computer for 25 minutes: departures, arrivals, instructions refused, runway incursions |

What repairs can do: make a stand for smaller aircraft only, find another way
to push back, leave out a stand that nothing can use, smooth a line, add
pavement that the outline lacked, take out of use a runway end that no arrival
or departure can use. All of it is in the report and in `fixes.json`.

A result is the same whenever it is made from the same files
(`--offline`), apart from the dates in the report.

Two gates that are too close for two regional jets are taken as gates for one
jet: the checks try the largest type on each while the other one is empty.

## Limits

- Only airports in the United States: the FAA and NAIP cover no others.
- The photograph can be some years old. New taxiways are missing in it.
- OpenStreetMap differs in quality. Where a gate is not mapped, it is missing in the game too.
- About one FAA diagram in three has its text as drawings. `letters.py` reads their letters by shape; a word that it reads wrongly may be missing or be reported as a name without a line.
- The diagram is a small drawing and no survey. How far lines are from the real ones has only been measured against the photograph.
- Traffic, airlines and routes come from the simulator's scenarios, and so do the arrival and departure procedures that are flown.
- `play` shows that a position works, not that it is worked as at the real facility.

## Tests

```
go test ./atc/facility ./atc/ground ./cmd/airportcheck
~/.cache/atc-airport/venv/bin/python -m unittest discover -s tools/airport/tests -t tools
```
