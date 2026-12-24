# Implementation status

State of 2026-12-24. Based on VICE `d78d4afa62cde136267d63c13e0e3a148ce888d4` (https://github.com/mmp/vice). It can be played on
a screen at clearance delivery, ground, tower and approach. The screens work, but their final look is for the project owner to design. Evidence for each line is in
[TEST_RESULTS.md](TEST_RESULTS.md).

*Done*: works and is tested. *Partial*: works within the limits named. *Not done*: nothing in the program pretends otherwise.

| Area | State | Where | Limits |
|---|---|---|---|
| VICE as the base | done | `sim`, `nav`, `scenario`, … | unchanged but for the hooks in `sim/surface.go` and three callers, `wx/model.go`, `util/resources.go` |
| KRIC surface | partial | `resources/atc/facilities/kric.json`, `cmd/atcimport`, `atc/facility` | runways and frequencies are official (NASR 2026-12-24); taxiways are read off the FAA chart, so positions are approximate; stands and ramp paths are the project's own |
| Ground movement | partial | `atc/ground` | hold short, crossings, line up, exits, closures, hot spot. Aircraft on the ramp are not kept apart from each other. Two aircraft sent towards each other on one taxiway stop and wait for new instructions |
| Tower | done | `atc/engine`, `atc/policy` | one landing runway at a time; same-runway and wake separation, also intersection departures. The exceptions for reduced arrival distance in daylight are not modelled, so the check is stricter than the order |
| Approach | partial | `atc/viceair` | VICE flies and understands radar commands; handoffs with the centre. The AI controller has no holding stacks and has a serious separation error about once in ten hours at Richmond's usual traffic (14 arrivals and 14 departures an hour). It keeps up with about 20 arrivals an hour; at 28 it falls behind and makes many errors. Suggestions for a player come from the same controller, so they are no better |
| Centre | partial | `atc/viceair` | only an AI position that takes and gives handoffs; it cannot be played |
| Pilots | done | `atc/pilot` | requests, delays, refusals, wrong readbacks, by a seed. VFR traffic is off by default |
| Radio | done | `atc/radio` | queueing, blocked transmissions, standard phraseology; other wording leads to "say again" |
| Voice | partial | `atc/voice`, `atc/voice/native` | push-to-talk, VICE's recognizer and voices, tested with synthetic speech only. The recognizer does not say how sure it is; the confidence is an estimate from the speaking rate. The displays do not open a microphone or play voices yet; they show captions and take clicks and typing |
| Coordination | done | `atc/coord` | handoffs, point-outs by telephone, combining, relief briefings |
| AI controllers | partial | `atc/engine/ai.go`, `atc/viceair/radar.go` | when busy they may miss a wrong readback |
| World | done | `atc/world` | made-up airlines' schedules and rotations, crews, weather, staff, news. Flights over Richmond and to other nearby airports are not flown |
| Careers and training | done | `atc/career`, `atc/policy/access.go` | 11 lessons with quizzes, practical checks, currency, offers. Checks and practice use made-up traffic outside of the world |
| Assessment, reviews, appeals | done | `atc/review` | |
| Replay | done | `atc/replay` | |
| Procedure library | partial | `atc/policy/rules.go` | paraphrases of FAA JO 7110.65CC with paragraph numbers and links. The local procedures of the virtual Washington centre could not be read, so none are included; two entries only point to them and are marked unverified |
| Observer | done | `atc/policy`, `atc/engine` | in a session on one computer. Watching over a network is not offered |
| Saves | done | `atc/store` | a program closed in the middle of a shift without saving goes back to the last save |
| Language model | partial | `atc/llm` | rewords feedback only; off by default; tried with a stand-in server, not with a real model |
| Playing together | partial | `atc/ui` | several windows on one computer can work different positions of the same shift, as one player. Not over a network. VICE's own server works as before, but knows nothing of the new systems |
| Displays | done | `atc/ui` | strips, airport map, radar, instruction panels, captions, coordination and relief for each position; pages for shifts, career, lessons, library, news, messages, airport, debriefing with replay, reviews. In a browser on the same computer; tried with Chromium only. A plain, working look: the owner's design is still to come |
| Other airports | not done | | the importer reads any airport's official data, but the taxiways must be drawn from the chart |
| Linux package | done | `scripts/package.sh` | reproducible |
| Windows package | partial | `scripts/package.sh`, `.github/workflows/atc.yml` | built here and run under Wine; never yet run on Windows. The workflow has not run either, as the repository is not on GitHub yet |
| VICE's graphical program on Linux | done | `build.sh` | its voices crash if it is built with a recent GCC, unless `scripts/fix-onnxruntime-symbols.sh` is run first |
