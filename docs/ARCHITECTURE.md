# How it is put together

VICE's `sim.Sim` flies every aircraft that is in the air. Everything new is under `atc/`, each package with a comment that says what it is for.

| Package | What it does |
|---|---|
| `event` | the log that only grows; everything reported later is derived from it |
| `facility` | the airport: taxi graph, runways, stands, positions, and where each of these was taken from |
| `ground` | aircraft on the surface; nobody enters a runway without an authorization for it |
| `surveil` | transponders, sensors, and the tracks made from them; all that a display or a controller knows of where aircraft are |
| `order` | the instructions there are, and clearances |
| `radio` | text to instructions, and who can be heard when |
| `pilot` | crews: what they want, how fast they answer, what they get wrong |
| `coord` | who works which position, who owns each aircraft, handoffs, telephone, relief |
| `policy` | the procedure library, the checks, and who may work what |
| `engine` | a session: joins all of the above, with controllers for the positions nobody plays |
| `viceair` | the engine's view of VICE, and the approach controller |
| `world` | airlines, rotations, crews, staff, weather, news |
| `career`, `review`, `replay` | learning and qualifications; assessments and follow-up; looking at sessions again |
| `store` | the file of saves |
| `academy` | the curriculum, lessons as a state machine, evidence and how it is weighed, the learner's file |
| `llm`, `voice`, `voice/native` | optional: rewording, push-to-talk, VICE's speech models |
| `game` | a save with all that belongs to it |
| `ui` | the displays: a server for this computer only, and the pages in `ui/web` |
| `console` | the game by typed commands |

Changes to VICE itself are few: `sim/surface.go` lets departures wait at the runway and arrivals leave it under the control of `ground`, with hooks in
three other files of `sim`; `wx/model.go` and `util/resources.go` find data more tolerantly.

## Rules that hold everywhere

- A session changes in two ways only: `Step`, which is one second, and `Do`, which takes an `Input`. Typed text, speech and buttons all become an `Input`. A
  session's configuration and inputs therefore reproduce it exactly, and `Digest` proves it. Saving a shift saves its inputs.
- A text becomes an instruction only if it names one aircraft for certain and is complete. Otherwise nothing changes and the crew asks.
- Crews and the played controllers' colleagues only know what they could see or hear.
- Displays get what `surveil` knows; `atc/ui/leak_test.go` fails if they get more. The true state is for the simulation, reviews and the Tower Cab, as far as it can be seen from there.
- Rules of the virtual network count only in the virtual career, at their facility and from their date (`policy.Graded`). `engine/release.go` is the one that changes what happens: a go-around stops the releases of departures.
- A finding names a rule in `policy` and the events that show it. A rule that could not be checked against its source says so.
- Nothing waits for a model. Speech and rewording run beside the simulation, with a limit on time and on the number of jobs.

## The academy

- `academy` knows nothing of the simulation. `game/academy.go` gives it a world to look at (`place`) and carries out what it asks for.
- Everything an instructor does is an `academy.Call`: a tool from a fixed list, with arguments, who asked (`script` or `model`) and what became of it. Each mode allows its own tools. A model may point, open, ask and explain; it cannot clear, amend or judge.
- A demonstration works the position with ordinary `Input`s, marked as the instructor's. They are not evidence.
- `game/walk.go` cuts a task into small steps (look, why, where to click, what to say, check). It comes from what `Shift.Advise` would do, so it is about the traffic that is there. A step ends with *Next*, or when the student has done it. The clock stands in between.
- Marks name what they belong to (a word on a chart, a fix, an aircraft, a button), never a place on the screen; the page works out where that is each time it draws.
- What was done is judged from the log by rules in `game/academy.go` and `academy/evidence.go`. The same log gives the same result. A rewind starts a new attempt from the inputs up to the checkpoint; the old one stays.
- The instructor's channel never reaches `radio`. It has its own key, queue and voice, and a new question cancels what is being said, down to the program that makes the voice.

## The displays

`atc ui` listens on 127.0.0.1 and opens a browser. `server.go` lets in only who has the token it made at the start, from its own address; `snapshot.go` turns the
session into what windows show, sent as server-sent events after every step; `verbs.go` has one function for each thing a window can do. The pages are plain
JavaScript modules without a build step: `work.js` is a position's desk, `surface.js` the airport, `scope.js` the radar, `view.js` what both share (panning, labels),
`office.js` everything outside of a shift. They keep no state of their own but what is selected and half written, so several windows can be open at once. They never
decide anything: a button sends the same `Input` as a typed sentence would become. An input from a display waits until the frequency is free (`Input.Wait`).

All colours, fonts and sizes are variables at the top of `app.css`.

## Another airport

An airport is one file in `resources/atc/facilities`; no code names one. `cmd/atcimport` writes it from the FAA's NASR files (runways, elevations, frequencies) and either

- `-chart FILE`, a digitized airport diagram, as for Richmond and Norfolk (`resources/atc/sources/*_taxi_chart.json`), or

  The chart file also has the outlines of pavement and buildings and the bends of every taxi line. `scripts/chart_shapes.py` puts them there from the FAA's diagram; tests in `atc/facility/course_test.go` fail if a line leaves the pavement, folds, runs into another taxiway or if a gate does not face the concourse. An edge keeps its bends in `via`, and `facility.On` and `HeadingOn` say where along it an aircraft is and which way it points.
- `-sketch FILE`, for an airport with one runway: a parallel taxiway, connectors, hold lines and stands are laid out by rule and marked approximate. No airport uses it now.

        pdftocairo -svg 00291AD.PDF chart.svg
        python3 scripts/chart_shapes.py chart.svg resources/atc/sources/korf_taxi_chart.json
        go run ./cmd/atcimport -apt APT_CSV.zip -frq FRQ_CSV.zip -chart resources/atc/sources/korf_taxi_chart.json -o resources/atc/facilities/korf.json

To add one:

1. Take the FAA diagram and the current NASR files. Put in the two graticule lines each way that give the scale.
2. List runways' nodes, hold points about 265 feet from the centerline, junctions, taxiways by name and the outline of each apron. `chart_shapes.py` moves them to the middle of the pavement and says what it could not.
3. Every stand leads to a junction on the ramp, not to a taxiway. Ramp junctions are at least 250 feet apart.
4. Lay the lines over the diagram and the photograph and look.
5. Add the airport to `each` in `atc/facility/course_test.go` and to `TestRamps` in `atc/ground/ramp_test.go`, in both directions of its flow. The second finds places where aircraft cannot pass each other; move the junction, or leave the stand out.

`airspace` in the file names the VICE scenarios that are flown and who is next. The importer refuses a field in which some way leads onto a runway without a hold line.
A sector of a center is the same kind of file without an airport (`"enroute": true`). Each entry says where it is from and whether it is official, approximate or made up.
Airports besides the home of the career are for practice.

## What another user interface has to do

Use the interface in [API.md](API.md). From Go, without it:

    env, _ := game.NewEnv(logDir)
    st, _ := store.Open(path)
    g, _ := game.Create(env, st, game.Options{...})   // or game.Open
    s, _ := g.Begin(game.ShiftOptions{Positions: []string{"RIC_GND"}, Relief: true})
    s.Step()                                          // once a second, or faster, or not at all: that is the pause
    out, err := s.Act(engine.Input{Kind: engine.DoSay, Text: text, Heard: confidence})
    rec, _ := g.End()

To draw: `s.Flights()`, `s.Surf.All()`, `s.Air.Targets()`, `s.Channels`, `s.Board`, `s.Log`, and `env.Facility` for the map. For voice: `voice.NewMic` with
`native.Recognizer()`, `Press`, `Feed`, `Release`; and `voice.NewSpeaker` with `Follow` after each step. After a shift: `g.Debrief(id)`, which has the
assessment, a recording and a player that can go to any second. None of these types may be used from two goroutines at once, except for `voice`.

## The pages (`atc/ui/web`)

Plain modules without a build step; what they send and get is in [API.md](API.md).

| File | What it is |
|---|---|
| `main.js`, `core.js`, `prefs.js`, `settings.js`, `app.css` | which page is shown, the connection, elements, what is kept, sound, speech and appearance |
| `work.js`, `duty.css` | a position: bar, windows, keys over the radar, push-to-talk |
| `events.js`, `panels.js`, `strips.js` | the list of what waits; what the windows show; strips and the flight plan at delivery. They are mixed into `Desk` |
| `scope.js`, `surface.js`, `view.js`, `windows.js`, `radio.js`, `capture.js` | radar, airport map, what both share, windows, microphone and voices |
| `cab.js`, `cabin.js`, `aircraft.js`, `types.js` | the Tower Cab: its view (camera, photograph, diagram, clouds, aircraft, data blocks), what stands around it (mixed into `Desk`), the outlines and the sizes of aircraft |
| `office.js`, `parts.js`, `replay.js`, `office.css` | the pages outside of a shift, their pieces, the debriefing |

The Tower Cab is `#/cab/ID`, the surface map `#/work/ID`, one part in its own window `#/window/ID/part` or, with the cab's settings, `#/window/ID/part/cab`. The cab keeps its settings under `ID cab`; notes and the order of strips are those of the position. Its photographs are tiles of 512 pixels at six scales in `resources/atc/imagery`, embedded in the program and served by `GET /imagery/`. `scripts/imagery/build.py` makes them from USGS US Topo maps, and `sharper.py` adds the finest scale from the USGS image service.

A layout is kept per position with a version (`LAYOUT` in `work.js`). When it is another one, all but notes and the order of strips is dropped.
