# Implementation status

State of 2026-12-25. Based on VICE `d78d4afa62cde136267d63c13e0e3a148ce888d4` (https://github.com/mmp/vice). It can be played on
a screen at clearance delivery, ground, tower, approach and five sectors of Washington Center. Evidence for each line is in
[TEST_RESULTS.md](TEST_RESULTS.md).

*Done*: works and is tested. *Partial*: works within the limits named. *Not done*: nothing in the program pretends otherwise.

| Area | State | Where | Limits |
|---|---|---|---|
| VICE as the base | done | `sim`, `nav`, `scenario`, … | unchanged but for the hooks in `sim/surface.go` and three callers, `wx/model.go`, `util/resources.go` |
| KRIC surface | partial | `resources/atc/facilities/kric.json`, `cmd/atcimport`, `atc/facility` | runways and frequencies are official (NASR 2026-12-24); taxiways are read off the FAA chart, so positions are approximate; stands and ramp paths are the project's own |
| Ground movement | partial | `atc/ground` | hold short, crossings, line up, exits, closures, hot spot. On the ramps aircraft wait for each other, pass right side to right side or are marshalled around one that stands; the ramps are drawn by the project, not surveyed. In a thousand random traffic pictures three passed each other at about 30 feet instead of more. At Norfolk, whose stands are drawn too close together, aircraft on the ramp take no account of each other. Two aircraft sent towards each other on one taxiway stop and wait for new instructions |
| Tower | done | `atc/engine`, `atc/policy` | one landing runway at a time; same-runway and wake separation, also intersection departures. The exceptions for reduced arrival distance in daylight are not modelled, so the check is stricter than the order |
| Approach | done | `atc/viceair` | VICE flies and understands radar commands; handoffs with the center; metering and holding of arrivals. In 24 shifts of two hours at 14 arrivals an hour the AI had no serious loss of separation and two minor ones (2.7 miles). Demand above what the runway takes is spread out before it arrives, so not every flight that is asked for comes within the shift |
| Center | partial | `resources/atc/facilities/zdc*.json`, `atc/viceair`, `atc/engine/sectors.go` | five sectors of Washington Center, with qualification, map, save and resume. ZDC 32 has a second sector beside it, which can be combined and split during a shift. Leaving a sector without a handoff or a point out is noted. Which sector comes next, and the edges, are approximate. No three sectors are worked together |
| Pilots | done | `atc/pilot`, `atc/engine/flightdeck.go` | a flight deck per aircraft: modes, assigned and actual values, configuration, workload, intentions, fuel; weather deviations, minimum fuel and emergencies, unstable approaches, wind limits, wrong readbacks, wrong altitudes, answers to questions. In the air, mistakes with altitudes and headings are only made while a person works the radar |
| Radio | done | `atc/radio` | queueing, blocked transmissions, standard phraseology; other wording leads to "say again" |
| Voice | partial | `atc/voice`, `atc/voice/native`, `atc/callsign` | push-to-talk in the browser; pilots and colleagues answer aloud, streamed while it is synthesized, each with a voice of their own and with or without the sound of a radio. Parakeet TDT 0.6B v2 listens, Whisper base.en can take its place, Kokoro speaks. Tested with synthetic speech only, never with a person and a microphone; nobody has judged blind how natural it sounds. The confidence is an estimate |
| Coordination | done | `atc/coord` | handoffs, point-outs by telephone, combining, splitting, relief briefings, suggestions to whoever is in charge |
| AI controllers | partial | `atc/engine/ai.go`, `atc/viceair/radar.go` | when busy they may miss a wrong readback |
| World | done | `atc/world` | 34 airports; schedules and rotations, swaps, alternates, crews with duty limits, national events, weather, closures, projects, staff with rest rules, vacancies, promotions, news. All schedules are made up. `atc import-traffic` can weigh them by the public on-time records of the Bureau of Transportation Statistics; that was tried with made-up records only, because the site cannot be reached from here |
| Careers and training | done | `atc/career`, `atc/policy/access.go`, `atc/game/scenarios.json` | 12 lessons, practical checks, controller-in-charge, a coach, 12 scenarios. The virtual career is not that of the VATSIM network, whose policy could not be read |
| Assessment, reviews, appeals, investigations | done | `atc/review`, `atc/game/cases.go` | an inquiry into a deviation uses the radar track, the recording and what everybody says |
| Replay | done | `atc/replay` | |
| Procedure library | partial | `atc/policy` | paraphrases of FAA JO 7110.65 and 7210.3 with paragraphs, links and dates. A shift is judged by the edition of its day (7110.65BB and 7210.3EE until 2026-12-24, CC and FF after), and only by rules of which the simulation can see what they need; the library says which. Local procedures of vZDC and Richmond, and VATSIM policy, could not be read: nothing rests on them |
| Observer | done | `atc/policy`, `atc/engine`, `atc/ui` | a second address for watching only, on this computer. Not over a network |
| Saves | done | `atc/store` | a program closed in the middle of a shift without saving goes back to the last save |
| Language model | partial | `atc/llm`, `atc/game/tell.go` | rewords feedback, debriefings, explanations, answers to questions, bulletins; off by default, with a text of its own for each. Tried with a stand-in server, not with a real model. It does not take part in radio or telephone calls and does not interpret what the player means |
| Playing together | partial | `atc/ui` | several windows on one computer can work different positions of the same shift, as one player. Not over a network. VICE's own server works as before, but knows nothing of the new systems |
| Interface for a frontend | done | `atc/ui`, `docs/API.md` | versioned, with a generated contract, codes for refusals, events, an observer and sample data |
| Displays | done | `atc/ui` | strips, airport map, radar, captions, coordination and relief for each position; pages for shifts, career, lessons, library, news, messages, airport, debriefing with replay, reviews, settings. In a browser on the same computer; tried with Chromium only |
| Other airports | partial | `cmd/atcimport` | Norfolk can be practised at, tower and approach; its taxiways are made up by rule. No more are planned for this version. The career stays at Richmond |
| Linux package | done | `scripts/package.sh` | reproducible |
| Windows package | partial | `scripts/package.sh`, `.github/workflows/atc.yml` | built here and run under Wine; never yet run on Windows |
| VICE's graphical program on Linux | done | `build.sh` | its voices crash if it is built with a recent GCC, unless `scripts/fix-onnxruntime-symbols.sh` is run first |
