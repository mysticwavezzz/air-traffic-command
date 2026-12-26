# Alpha 3: report

Private alpha for the owner. **Simulation only. Not for real-world ATC, flight planning or certification.** Not connected with the FAA, VATSIM, VATUSA or the virtual Washington center; it awards none of their ratings, and none of them has looked at the lessons.

Measured on a rented Linux computer: 4 processors at 2.3 GHz, 16 GB, no graphics card. **Nothing here was run on real Windows, with a real microphone, a real voice or the owner's graphics card.** The Windows package ran under Wine only.

## 1. In short

- There is an academy, from observer to center: 32 lessons, 35 exercises, 114 questions, with instructors who talk, open the real charts, point at things, show, watch and judge.
- It works completely without a language model and without a network. One can be added.
- Raleigh-Durham was made for it from the FAA's charts and the virtual center's published procedures.
- The professional career, Richmond, Norfolk and the center work as before.
- **Not met:** the time for an answer by a language model. On this computer it took 6 s with a small model that says wrong things and 30 s with a better one. Without a model the answer begins after about 0.6 s.

## 2. What there is

| Part | State | What works | What does not |
|---|---|---|---|
| Courses OBS, S1, S2, S3, C1 | built | order, lessons, exercises, written, oral and practical examinations, solo endorsements, consolidation, appointments | the real hours are shortened, and the game says so |
| Specialists | partial | controller-in-charge, mentor, traffic management: classroom | no exercise; the second seat (data side) at a center sector is not simulated |
| Tier 1 (BWI, IAD, DCA) and other Potomac areas | blocked | shown as not available, with the reason | no surface maps or procedures as data |
| Instructor: classroom, demonstration, guided, independent | built | works the position through the same input as a player; hands back in 0.14 s; a rewind keeps the first attempt | a rewind of a classroom lesson is only *Back* |
| Charts and marks | built | 27 FAA pages; marks sit on words of the page and on aircraft, and follow zoom, turning and window size | charts of Raleigh only. Your own charts cannot be imported |
| Flight plan editor, data link | built | procedure, route, altitude, code, type, rules; history; VFR plans | an aircraft whose procedure or first altitude was changed is not flown differently for it by VICE; VFR flights leave the simulation after departure |
| Talking with the instructor | built | a key of its own, never on the radio; a question stops the answer before it | no hands-free microphone |
| Answers | built | from 100-odd rules and the text of the lessons, with the source; "I won't guess" if there is none | without a model they are sentences on file, not a conversation |
| Language model | partial | llama.cpp or Ollama on this computer, a cloud only if you allow it; every answer checked | see section 4 |
| Judging | built | by rules from the log; the same log gives the same result; a misheard word or another controller's mistake costs nothing | taste and tone of voice are not judged |
| Memory | built | attempts, notes, drawings, what went wrong; copy and deletion | |
| Virtual network | built | pilots who write (`/r`), beginners, a monthly event, letters from the academy | pilots who only read (`/t`) are not offered, because you would have to type |

What is taught at each position, each exercise with its setup, and what each competency is judged by: [docs/ACADEMY_COVERAGE.md](docs/ACADEMY_COVERAGE.md).

## 3. Sources

Read and used, with their paragraphs in the game's library: vZDC RDU-P-01F, RIC 7110.65B, PCT-P-01G (James River area only), ZDC-P-01J (areas, coordination and splits), A-02G; VATSIM GCAP 2.0; FAA JO 7110.65 editions BB and CC; FAA terminal procedures, cycle 2613. All is paraphrased. The FAA's pages are public domain in the United States and are included, with a hash for each; no document of vZDC, VATUSA or VATSIM is.

**Not read:** the general operating policy A-01H, agreements between facilities, other Potomac areas, VATUSA's courses and examinations (closed to the public), the FAA's preferred routes (the site was not reachable from here). Nothing is graded by them. More: [docs/SOURCES_AND_ASSUMPTIONS.md](docs/SOURCES_AND_ASSUMPTIONS.md).

## 4. Measured

| | Result | Aim |
|---|---|---|
| Written answer to a spoken question: first sound | 0.59, 0.60, 0.63 s | under 1 s: **met** |
| *Next* in a lesson | under 0.1 s (was up to 3.8 s, see section 5) | |
| Controls back after *Take over* | 0.14 s | |
| Radio call understood, with the instructor answering just before | middle 0.43, worst 0.46 s | no worse than before: **met** |
| Frames a second meanwhile | 60, longest 17 ms | 60: **met** |
| Memory, lesson at Raleigh, voices loaded | 1.1 GB and 0.35 GB for the voices | |
| Model Qwen2.5 1.5B on the processor | middle 6.3, 95 % 10.6 s | 2 and 5 s: **not met** |
| Model Qwen2.5 7B on the processor | middle 30, 95 % 60 s (limit) | **not met** |
| Any model on a graphics card | not measured | **open** |

**The radio while a language model works** (Qwen2.5 1.5B on three of the four processors, the instructor asked before each call): a call understood after 0.66 s in the middle, 0.71 s at worst, instead of 0.45 s; still 60 frames a second, longest 21 ms. The model takes 2.3 GB. The instructor's answer begins after 6.6 to 9.1 s. If no answer comes in the time allowed, the written one is said instead.

**About the models.** The small one invented a frequency and phraseology. The larger one was right in seven of ten answers; the other three mixed things up. The checks catch invented sources and numbers, not every wrong sentence. That is why it is off unless you start one, has *AI-worded* beside its sentences, and never judges. Details and what to install: [docs/LANGUAGE_MODEL.md](docs/LANGUAGE_MODEL.md).

Speech is as in 2C: an ordinary call is understood 0.12 s after letting go of the key, and the answer begins after 0.31 s. In 156 calls that were spoken to test it, some with noise, hum or cut off, none was understood wrongly.

The models have not changed: NVIDIA Parakeet TDT 0.6B v2 listens; Kyutai's Pocket TTS speaks, Kokoro 82M behind it. The instructor has one of the same voices, without the sound of the radio.

## 5. Found and mended on the way

- **Skipped sentences were still being spoken to the end, unheard.** The next one, and even the buttons, waited up to 4 s for them. A voice now stops when nobody listens. This helps the ordinary radio, too.
- **The review of an ordinary shift was laid out wrongly** by a style of the academy.
- **The radio key looked pressed** while you talked with the instructor. Nothing went out.
- **The instructor's key did not light up** while the clock stood still.
- **N3666 was not understood** when the recognizer heard one six less.
- **At Raleigh, arrivals landed against the departures** in calm wind, in every practice with arrivals (not in examinations). The approach controller took the first runway end by the alphabet for those already on their way when a session begins. The same could happen at Richmond in calm wind, also in 2C.
- **The tower at Raleigh could not be opened**: the page stumbled over the runway that is not in use.
- **Departure control began with six minutes of an empty screen.** The first aircraft is now there after half a minute.
- **A parked aircraft in the Tower Cab could not be selected** if it had arrived and had no strip any more. This is the click that sometimes did nothing in 2C.
- **The package would have lacked Raleigh's weather and airspace.** `atc selftest` now gives a lesson there.

## 6. Known limits

- Lessons are set on 22 December 2026, because real weather is on file for it; the charts begin on 24 December. The lessons say so.
- Taxiways, hold lines and stands of Raleigh are read off the diagram and are 30 to 60 ft off in places. One controller works the whole approach control, which has up to six in the procedures.
- Sector outlines of the center are approximate.
- No exercise has low visibility, a closed taxiway or a broken transponder at Raleigh; the older exercises at Richmond have some of that. Missed approaches happen, but no exercise asks for one. Satellite airports are not worked.
- At the full rate at the tower, aircraft that wait long ask how long it will be.
- Once in five tries the Tower Cab took up to 98 ms for a picture while 120 aircraft were about; otherwise under 1 ms.
- A live shift of 2C cannot go on in this version. Finish it first.
- Tried with Chromium only.

## 7. Tests

The whole matrix ran once: 142 checks passed, 2 failed, 11 were skipped because they need a person, a microphone, Windows or a graphics card. One failure was a real fault and is mended, one a test that waited too short a time. Only those two were run again. Everything: [TEST_RESULTS.md](TEST_RESULTS.md).

Also run: the simulation at 14, 30 and 40 flights an hour (as fast as in 2C: 0.6, 0.8 and 1.0 ms for a second), the upgrade of a career from 2C, the packages for Linux and for Windows (under Wine).

| | Covered by |
|---|---|
| A3-01 nothing lost | the older rows of the matrix, the page tests of each position, the upgrade check from 2C |
| A3-02, 17, 18 examinations and steps | `TestLadder`, `TestExamsKeepQuiet`, `TestSolo`, page test *exams* |
| A3-03, 11 chart, marks, plan, hand back | page tests *teaching*, *editing*, *academy*, *sizes* |
| A3-04 to 09 each position | `TestExercises` works every exercise to the end; `TestWrongPlanCleared`, `TestTwoSolutions` |
| A3-10 who may do what | `TestDemonstrationAndPractice`, `TestExamsKeepQuiet`, the observer in page test *looks* |
| A3-12 interruption, channels | page test *handover* |
| A3-13, 14 sources; no model, a broken one | `TestTalk`, `TestLibrary`, `TestInstruct`, `TestInjection`, `TestTalkWithModel` |
| A3-15 a real model | `TestModel`, by hand; **processor only** |
| A3-16 fairness | `TestIndependent`, `TestWhoseMistake`, `TestTwoSolutions` |
| A3-19, 20 memory, rewind | `TestLessonIsKept`, `TestTransfer`, `TestIndependent` |
| A3-21 the network | `TestStrangers`, `TestEvent`, `TestAcademyMail` |
| A3-22 speed | section 4; **Windows and the graphics card are open** |
| A3-23 licenses | `scripts/check_notices.py`, `TestCurriculum` |
| A3-24 a person | **open**: part 12 of [docs/VALIDATION.md](docs/VALIDATION.md) |

## 8. Pictures

From the program itself, in [docs/pictures/3](docs/pictures/3): the academy (01), a chart with marks (02), an answer with its source (03), a demonstration (04), correcting a flight plan (05), going back (06), a debriefing (07), lessons at ground, tower, departure, approach and center (08 to 12), an oral and a practical examination (13, 14), working alone (15), notes (16). The film shows a lesson, two spoken questions, a demonstration, practice and the debriefing.

## 9. On your computer

1. Finish or drop a shift in progress in 2C. Unpack `air-traffic-command-windows-amd64.zip` into a new folder.
2. Move `resources\models` over from the old folder, or run `get-speech.bat`.
3. `atc.exe selftest`, then `atc.exe`. Your careers are found; a copy is made first.
4. *Academy*, *Begin*.
5. If you want a language model: [docs/LANGUAGE_MODEL.md](docs/LANGUAGE_MODEL.md). For the RX 9070 XT take llama.cpp's Vulkan build or Ollama. Neither was tried here with that card.
6. Then part 12 of [docs/VALIDATION.md](docs/VALIDATION.md), about 45 minutes.

Going back to 2C: [RELEASE_NOTES.md](RELEASE_NOTES.md), *Upgrade, and going back*.
