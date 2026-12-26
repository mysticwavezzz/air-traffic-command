# Implementation status

State of 2026-12-26, private alpha 3. Based on VICE `d78d4afa62cde136267d63c13e0e3a148ce888d4` (https://github.com/mmp/vice). It can be played on
a screen at clearance delivery, ground, tower, approach and five sectors of Washington Center. Evidence for each line is in
[TEST_RESULTS.md](TEST_RESULTS.md).

*Done*: works and is tested. *Partial*: works within the limits named. *Not done*: nothing in the program pretends otherwise.

| Area | State | Where | Limits |
|---|---|---|---|
| VICE as the base | done | `sim`, `nav`, `scenario`, … | unchanged but for the hooks in `sim/surface.go` and three callers, `wx/model.go`, `util/resources.go` |
| KRIC surface | partial | `resources/atc/facilities/kric.json`, `cmd/atcimport`, `atc/facility` | runways and frequencies are official (NASR 2026-12-24); taxiways are read off the FAA chart, so positions are approximate; stands and ramp paths are the project's own |
| Ground movement | partial | `atc/ground` | hold short, crossings, line up, exits, closures, hot spot. On the ramps aircraft wait for each other, pass right side to right side or are marshalled around one that stands; the ramps are drawn by the project, not surveyed. Two aircraft sent towards each other on one taxiway stop and wait for new instructions |
| Ramps and pushback | done | `atc/engine/rampwork.go`, `atc/ground/ramparea.go` | who runs Richmond's ramps is assumed; the line between ramp and movement area is approximated |
| Transponders, sensors, tracks | done | `atc/surveil`, `atc/engine/eyes.go` | plain models of sensors, not Richmond's real ones; the displays show tracks, never the truth |
| ATIS | done | `atc/engine/atis.go` | versions with letters; each crew has the one it heard |
| Tower | done | `atc/engine`, `atc/policy` | one landing runway at a time; same-runway and wake separation, also intersection departures. The exceptions for reduced arrival distance in daylight are not modelled, so the check is stricter than the order |
| Approach | done | `atc/viceair` | VICE flies and understands radar commands; handoffs with the center; metering and holding of arrivals. In 24 shifts of two hours at 14 arrivals an hour the AI had no serious loss of separation and two minor ones (2.7 miles). Demand above what the runway takes is spread out before it arrives, so not every flight that is asked for comes within the shift |
| Center | partial | `resources/atc/facilities/zdc*.json`, `atc/viceair`, `atc/engine/sectors.go` | five sectors of Washington Center, with qualification, map, save and resume. ZDC 32 has a second sector beside it, which can be combined and split during a shift. Leaving a sector without a handoff or a point out is noted. Which sector comes next, and the edges, are approximate. No three sectors are worked together |
| Pilots | done | `atc/pilot`, `atc/engine/flightdeck.go` | a flight deck per aircraft: modes, assigned and actual values, configuration, workload, intentions, fuel; weather deviations, minimum fuel and emergencies, unstable approaches, wind limits, wrong readbacks, wrong altitudes, answers to questions. In the air, mistakes with altitudes and headings are only made while a person works the radar |
| Radio | done | `atc/radio`, `atc/pilot` | queueing, blocked transmissions, standard phraseology; other wording leads to "say again" |
| Voice | partial | `atc/voice`, `atc/voice/native`, `atc/callsign` | push-to-talk in the browser; pilots and colleagues answer aloud, streamed while it is synthesized, each with a voice of their own and with or without the sound of a radio: 19 voices of Pocket TTS and 53 profiles of Kokoro, used together. The telephone and the ATIS sound different ([docs/VOICES.md](docs/VOICES.md)). Parakeet TDT 0.6B v2 listens, Whisper base.en can take its place, Kokoro speaks. Tested with synthetic speech only, never with a person and a microphone; nobody has judged blind how natural it sounds. The confidence is an estimate |
| Coordination | done | `atc/coord` | handoffs, point-outs by telephone, combining, splitting, relief briefings, suggestions to whoever is in charge |
| AI controllers | partial | `atc/engine/ai.go`, `atc/viceair/radar.go` | they may miss a wrong readback, more often when busy |
| World | done | `atc/world` | 34 airports; schedules and rotations, swaps, alternates, crews with duty limits, turnarounds with reasons for delay, returns to the gate, national events, weather, closures, projects, staff with rest rules, vacancies, promotions, news. All schedules are made up. `atc import-traffic` can weigh them by the public on-time records of the Bureau of Transportation Statistics; a summary of twelve months at Richmond (38,557 flights, September 2025 to August 2026) comes with the game and is used for new careers; single flights are still made up. Cancellations are rarer here than in those records (well under 1% against 3%) |
| Careers and training | done | `atc/career`, `atc/policy/access.go`, `atc/game/scenarios.json` | 15 lessons, practical checks, controller-in-charge, a coach, 17 exercises, messages from colleagues. The virtual career follows the steps of VATSIM's policy 2.0 under names of its own; it is not connected with the network and awards nothing there |
| Assessment, reviews, appeals, investigations | done | `atc/review`, `atc/game/cases.go` | an inquiry into a deviation uses the radar track, the recording and what everybody says. A review also has what the display showed, what was understood, who had the aircraft, the telephone and the edition of the rule, and tells causes apart that are not the controller's |
| Tower Cab | done | `atc/ui/web/cab.js`, `resources/atc/imagery` | 2D view from above for ground and tower, see [TOWER_CAB_REPORT.md](TOWER_CAB_REPORT.md). |
| Interface | done | `atc/ui/web` | rebuilt in alpha 2A, see [ALPHA2A_UI_REPORT.md](ALPHA2A_UI_REPORT.md). Simulated displays, not copies of real ones. Never seen on a real Windows computer |
| Replay | done | `atc/replay` | |
| Procedure library | partial | `atc/policy` | paraphrases of FAA JO 7110.65 and 7210.3 with paragraphs, links and dates. A shift is judged by the edition of its day (7110.65BB and 7210.3EE until 2026-12-24, CC and FF after), and only by rules of which the simulation can see what they need; the library says which. In the virtual career the library also has the virtual network's procedures for Richmond, Potomac and Washington Center and its rating policy, read and paraphrased with dates. One is simulated and scored: releases stop after a go-around. The others are for reading. The letters of agreement were not read |
| Observer | done | `atc/policy`, `atc/engine`, `atc/ui` | a second address for watching only, on this computer. Not over a network |
| Saves | done | `atc/store` | a program closed in the middle of a shift without saving goes back to the last save |
| Language model | partial | `atc/llm`, `atc/game/tell.go` | rewords feedback, debriefings, explanations, answers to questions, bulletins; off by default, with a text of its own for each. Tried with a stand-in server, not with a real model. It does not take part in radio or telephone calls and does not interpret what the player means |
| Playing together | partial | `atc/ui` | several windows on one computer can work different positions of the same shift, as one player. Not over a network. VICE's own server works as before, but knows nothing of the new systems |
| Interface for a frontend | done | `atc/ui`, `docs/API.md` | versioned, with a generated contract, codes for refusals, events, an observer and sample data |
| Displays | done | `atc/ui` | strips, airport map, radar, captions, coordination and relief for each position; pages for shifts, career, lessons, library, news, messages, airport, debriefing with replay, reviews, settings. In a browser on the same computer; tried with Chromium only |
| Other airports | partial | `cmd/atcimport` | Norfolk can be practised at, tower and approach; its taxiways and pavement are read off the FAA diagram, its stands are placed by the project at the real concourses. ILS hold lines are left out. No more are planned for this version. The career stays at Richmond |
| Linux package | done | `scripts/package.sh` | reproducible |
| Windows package | partial | `scripts/package.sh`, `.github/workflows/atc.yml` | built here and run under Wine; never yet run on Windows |
| VICE's graphical program on Linux | done | `build.sh` | its voices crash if it is built with a recent GCC, unless `scripts/fix-onnxruntime-symbols.sh` is run first |

## Alpha 3, by the sections of its assignment

| Section | State | Where | Limits |
|---|---|---|---|
| Courses from observer to C1, specialists, appointments | done; specialists partial | `atc/academy`, `scripts/curriculum`, `atc/game/academy.go` | controller-in-charge, mentor and traffic management are classroom only; Tier 1 and other Potomac areas are shown as not available |
| Raleigh-Durham | partial | `resources/atc/facilities/krdu.json`, `atc/viceair` | taxiways and stands read off the FAA diagram; one controller for the approach control; practice only, no career there |
| Lessons, demonstrations, guided and independent work, checkpoints | done | `atc/academy`, `atc/game/academy.go` | |
| Marks, charts, actions of the instructor on the screen | done | `atc/ui/web/teach.js`, `charts.js`, `resources/atc/charts` | 27 FAA pages of Raleigh; no import of your own |
| Flight plan editor, data link | partial | `atc/engine/plan.go`, `atc/fpl` | VICE does not fly an aircraft differently for an amended procedure or first altitude |
| Conversation, sources, memory | done | `atc/game/talk.go`, `library.go`, `atc/policy` | without a model the sentences are on file |
| Language model with tools | partial | `atc/llm` | too slow without a graphics card; never tried on one |
| Judging, examinations, endorsements, consolidation | done | `atc/academy/evidence.go`, `atc/game/academy.go` | nobody at VATUSA or vZDC has looked at it |
| Text pilots, beginners, events, letters | done | `atc/engine`, `atc/game` | the shares are guesses |
| Second seat at a center sector | not done | | |

## Alpha 2C, by the sections of its assignment

*Implemented*, *partial* and *not implemented* are about the program. Everything that a person has to hear, feel or judge, and everything on real Windows, **awaits human testing** throughout.

| Section | State | What there is | What there is not |
|---|---|---|---|
| Eight bugs | implemented | see [ALPHA2C_REPORT.md](ALPHA2C_REPORT.md), section 2 | |
| Radio in context | implemented | standby, number and expected time are remembered; a crew asks about the thing it waits for; nobody calls while somebody owes a readback; the ATIS letter is said once; blocked calls are made again; calls spread with the load | **not implemented:** pilots talking to each other |
| Start of a shift, handover | implemented | 14 minutes of real simulation before you sign on, a relief briefing, a quiet start for practice, invented people who log on and off on the virtual network | nothing on the screen lists who is online; you are told by telephone |
| Airport ecosystem | implemented | cleaning, bags, fuel, catering, tugs, crews and deicing trucks are shared at Richmond; late passengers, defects, swaps, crews out of duty time, cancellations | single workers and passengers do not exist |
| Ramp and pushback | implemented | nobody asks for a push before it is ready; an approved push happens or the crew says what is in the way; standoffs are led apart | surveyed ramps; dimensions are by class of aircraft |
| Gate conflicts | implemented | an arrival waits for its gate or gets another one | |
| Traffic by time | implemented | hour, weekday, season, special days, waves, delays that carry on | |
| Pilots who last | implemented | character of a crew follows from who it is, fatigue, familiarity with the airport; a voice stays with a crew over a save | |
| Virtual flight deck | partial | ride, weather, more time after a runway change, unstable approaches, minimum fuel, diversions | **not implemented:** a crew that refuses a speed |
| Neighbouring controllers | partial | workload, splits and combining, refused handoffs, point-outs, calls about programs, missed readbacks | **not implemented:** asking each other for help in words, and remembering you from shift to shift |
| Traffic management | implemented | ground stops, delay programs, departure times on strips, windows, new times, a rule for them | miles-in-trail and reroutes from outside as programs of their own |
| Vehicles and events | partial | inspections, snow removal, a check after an emergency, one aircraft in the pattern, closures, equipment that fails | **not implemented:** other vehicles in the movement area; a full stop from the pattern; a crossing by a vehicle |
| Weather | implemented | runways, capacity, deicing, ATIS, uncertain forecasts, continuity in a career | turbulence is an assumption |
| Voice | implemented | the older voices load only when they are needed; a queue that drops what is out of date; one speaker at a time costs one processor | |
| Instructor and career | partial | what recurs in your last shifts is named; words that the recognizer got wrong are listed apart and not scored | supervisors and colleagues write messages; they do not talk with you about them |
| News | implemented | an editor picks, groups and follows up; no two alike on one day | |
| Diagnostics | implemented | *Settings, About, Save a diagnostic file*; no sound and no name in it | |
| More airports, 3D, networks | not implemented | on purpose | |
