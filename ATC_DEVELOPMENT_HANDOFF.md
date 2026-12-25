# Air Traffic Command: post-development technical handoff

**Snapshot:** working tree `/home/user/air-traffic-command`, branch `main`, HEAD `9539632`, with uncommitted work on top. State at the last test runs of the session (container date 2026-12-25 UTC).
**Purpose:** independent technical review and planning of the next session. This document describes the project as it is, not as intended.
**Scope warning:** simulation only. Not for real-world ATC, flight planning or certification. No VATSIM network access, no real accounts, no real staff.

Evidence labels:

- **[T-today]** run while preparing this document. Output was saved in the session scratchpad, which is outside the repository.
- **[T-earlier]** recorded in `TEST_RESULTS.md` or observed earlier in the session, on an earlier state of the tree. Not re-run for this document.
- **[R]** read from source or data. Not executed.
- **[A]** assumption, or a claim not verified.

---

## 0. Summary for the reviewer

1. **What runs:** a single shift of four Richmond (KRIC) controller positions (clearance delivery, ground, tower, approach) on top of upstream VICE, pinned at `d78d4afa62cde136267d63c13e0e3a148ce888d4`. The displays are a local browser UI. Speech (push-to-talk, recognizer, voices) works on the Linux speech build.
2. **What is broken right now:** the last voice change made three test packages fail. The cause is the spelled-telephony change (`atc/radio/spelled.go`, used by `engine.CallName`). A single-variable experiment confirms it (section 3.4). Nothing was fixed in this session, because the instruction was to document only.
3. **Acceptance matrix on the current tree:** 52 of 59 entries passed, 7 failed (section 3.1).
4. **Repository documents are partly stale.** `IMPLEMENTATION_STATUS.md` says the displays have no microphone yet, which push-to-talk has since changed. `TEST_RESULTS.md` records passing results for rows that now fail (Voice, and rows citing the failing game and viceair tests). `CONTINUATION.md` predates today's changes.
5. **Scope:** the original brief (the uploaded `ATC_HANDOFF` folder) asks for a national persistent world, two career modes, a pilot flight-deck view, dynamic sectors, a supervisor role, a playable centre, nationwide traffic, replay and deviation workflows across all systems, and a verified procedure library. Most of that is absent or partial (section 5.1). The four positions work at prototype depth. The rest is mostly not built.
6. **Frontend readiness:** not yet. The one thing a frontend would build on is currently failing (section 6.3).

---

## 1. Implementation inventory

### 1.1 Status legend

- **Complete:** implemented and passing tests today.
- **Partial:** implemented, with limits stated below.
- **Failing:** a test covering it fails today.
- **Untested:** implemented, with no test that runs today.
- **Not built:** in the brief, absent from the repository.

### 1.2 Go packages under `atc/`

Totals: 79 Go files, 23,355 lines [R, `wc -l`]. Web front end under `atc/ui/web`: 1,993 lines of HTML, JS and CSS [R].

| Package | Files / lines | Function | Status | Evidence |
|---|---|---|---|---|
| `atc/engine` | 13 / 3,919 | Shift session. `Session.Step` and `Session.Do(Input)`, which records every input. Flights, AI controllers (`ai.go`), instruction execution (`execute.go`), radio comms (`comms.go`), input kinds (`input.go`), `CallName` (`session.go`) | Partial | [T-today] ok |
| `atc/viceair` | 7 / 1,982 | Binds the engine to VICE's airborne simulation. AI approach controller. Handoffs with the centre | Partial; **failing** | [T-today] `TestRichmond/south` FAIL |
| `atc/ground` | 3 / 1,776 | Taxi-graph movement, hold short, crossings, runway tokens, closures | Partial | [T-today] ok |
| `atc/facility` | 4 / 615 | Surface layout model and loader (taxi graph, runways, positions, flows, hot spots) | Partial | [T-today] ok |
| `atc/radio` | 5 / 1,735, plus `spelled.go` | Transcript to typed orders. Callsign addressing. Misheard names. Phraseology round trip | Partial; spelled-callsign test added | [T-today] ok |
| `atc/order` | 1 / 341 | Instruction types and their spoken and written forms | Untested (no test files) | [T-today] `? atc/order [no test files]` |
| `atc/voice` | 4 / 901 | Push-to-talk, `Speakable`, voice assignment per station, speaker cache | Partial | [T-today] ok |
| `atc/voice/native` | cgo | Recognizer (Parakeet, via VICE) and synthesis (Kokoro, via sherpa-onnx) | Partial; **TestSpokenShift failing** when enabled | [T-today] |
| `atc/ui` | 5 / 2,349 Go, plus web front end | Loopback HTTP server, SSE state stream, verbs, browser displays for the four positions and office pages | Partial; Go tests ok; Linux `ui_test.js delivery` passes | [T-today] |
| `atc/coord` | 3 / 779 | Position ownership, handoffs, phone (ring, answer, hold, hang up), combining, relief | Partial | [T-today] ok |
| `atc/pilot` | 2 / 435 | Crew model: requests, delays, refusals, readback errors, seeded | Partial | [T-today] ok |
| `atc/policy` | 3 / 588 | Rules registry (paraphrases of FAA JO 7110.65CC with paragraph numbers), access and qualification gates | Partial; `rules.go` has 3 `Unverified` mentions | [T-today] ok |
| `atc/world` | 9 / 1,951 | Made-up airlines' schedules and rotations, crews, weather, staffing, bulletins, incidents | Partial | [T-today] ok (`TestTwoWeeks`, `TestBulletinComesFromEvents`, others) |
| `atc/career` | 2 / 686 | Lessons with quizzes, practical checks, qualification records. The repo doc says 11 lessons [R] | Partial | [T-today] ok |
| `atc/game` | 5 / 1,972 | Joins save, world, career and shift. Offers begin, resume, abandon, end | Partial; **failing** | [T-today] `TestCareer`, `TestModesAndRoles` FAIL |
| `atc/console` | 2 / 974 | Typed-command driver. Its package comment says it is for testing | Test tool | [T-today] ok |
| `atc/store` | 2 / 676 | SQLite save file (`modernc.org/sqlite` v1.64.0), JSON documents, migrations, atomic rename | Partial | [T-today] ok |
| `atc/event` | 2 / 179 | Append-only event record | Partial | [T-today] ok |
| `atc/replay` | 2 / 341 | Replays recorded positions and inputs | Partial | [T-today] ok |
| `atc/review` | 3 / 901 | Assessments, deviation reviews, appeals | Partial | [T-today] ok |
| `atc/llm` | 2 / 255 | Optional language model that rewords feedback. Off by default | Partial; only a stand-in server was tried | [T-today] ok (`TestReword`, `TestFixtureInvalidLLM`) |
| `atc/testdata` | 3 JSON | `synthetic_facility.json`, `acceptance_scenarios.json`, `source_manifest.json`, copied from the brief | Used by tests | [R] |

Outside `atc/`:

- `cmd/atc`: the program. Speech code is in `speech.go` (build tag `speech && cgo`) and `speech_none.go`.
- `cmd/atcaccept`: the acceptance matrix runner, reading `cmd/atcaccept/matrix.json`.
- `cmd/atcimport`: importer for the KRIC bundle.
- `scripts/`: packaging, speech builds, `ui_test.js`, data fetch, notices, licences.
- `resources/atc/facilities/kric.json`: the KRIC facility bundle.

### 1.3 Brief items with no package of their own

| Brief | Where it lives now | Note |
|---|---|---|
| `atc/coordination` | `atc/coord` | Named differently |
| `atc/persistence` | `atc/store` | SQLite, as the brief asked |
| `atc/assessment` | `atc/review` | Named differently |
| `atc/importer` | `cmd/atcimport` | Named differently |
| `tests/` | none | Tests sit beside their packages. Headless fixtures are in `atc/testdata` |
| `tools/` | `scripts/`, `cmd/` | |
| `tools/fetch_faa_candidates.py` | not in repo | Present in the brief's ZIP, not copied |

### 1.4 Differences from the brief, and why

- **Display.** The brief allows reusing VICE's native GUI as a baseline. The project uses a browser UI served from loopback instead. [A] The reason is that the container has no display, so the browser UI can be tested headless with Chromium, and the native GUI cannot.
- **Talk-only controls.** The brief asks for a text or keyboard fallback. On the user's instruction, typing, the side panel, suggestions and map dragging were removed. `atc/ui/web` contains no text input elements [R]. `ui_test.js` does not assert their absence, so the removal is not tested.
- **Pilot flight deck.** Not built. Pilots are a request and error model (`atc/pilot`), not a flight-deck view.
- **Telephony names.** 439 telephony words are said as the airline's ICAO letters, for example "Romeo Papa Alfa 3879". The brief does not ask for this. It is a workaround for speech synthesis (section 4.4).
- **Other airports.** Not built. Only KRIC is modelled.
- **Airline schedules.** The brief calls for BTS-derived schedules. The world uses made-up airlines [R, repo doc]. No BTS data was imported.
- **Procedures.** The brief requires verified local procedures from the virtual centre's documents. They could not be read (host unreachable), so two entries are marked unverified (section 4.2).
- **VATSIM.** No VATSIM rules or career ratings are implemented. The brief keeps VATSIM-inspired modes as a requirement.
- **Language model.** Only a stand-in server was used. No real model was tested.

---

## 2. Architecture

### 2.1 Repository structure

Top level [R]:

```
.github/workflows/      atc.yml (Windows and Linux build, test, shift, measure), ci*.yml, staticcheck.yml
atc/                    project packages (section 1.2) and atc/testdata
aviation/ nav/ sim/ traffic/ scenario/ speech/ wx/ server/ client/ stars/ eram/ gui/ platform/ renderer/
                        upstream VICE packages
cmd/                    programs: atc, atcaccept, atcimport, viceserver, vice, and upstream tools
docs/                   ARCHITECTURE.md, VICE_README.md, pictures/ (earlier screenshots)
resources/              VICE data; atc/facilities/kric.json; models/ (not committed, see 7.4)
scripts/                package.sh, build_speech.sh, build_windows_voice.sh, ui_test.js, package/ (get-speech), licenses/
sherpa-onnx/            submodule, pinned 423509906d1d (heads/master)
whisper.cpp             submodule, pinned 5c45adb0 (heads/master)
CONTINUATION.md, IMPLEMENTATION_STATUS.md, TEST_RESULTS.md, README.md, DATA_MANIFEST.json, THIRD_PARTY_NOTICES.md
dist/                   build output, git-ignored
vice, backshop          binaries at the root, 86 MB and 81 MB, git-ignored; delete before packaging
```

### 2.2 Runtime structure

- One Go process (`dist/atc`). It starts a loopback HTTP server (`atc/ui`) and an engine `Session` in-process. The VICE airborne simulation runs in-process, bound through `atc/viceair`.
- The browser is the client. It is not part of the process.
- Speech runs in-process through cgo: the recognizer (`atc/voice/native`, Parakeet ggml model) and sherpa-onnx's Kokoro synthesiser [R].
- **State ownership:** the `Session` is the only writer. HTTP handlers take the server mutex and call `Session.Do` [R, `keyHeld` in `atc/ui/voice.go`]. Clients receive state snapshots over SSE.

### 2.3 HTTP interface, as registered [R, `atc/ui/server.go:195-200`]

| Route | Purpose |
|---|---|
| `GET /api/stream` | SSE stream of snapshots |
| `POST /api/{verb}` | Verb dispatch (section 6.1) |
| `POST /api/radio` | Audio in: 16 kHz int16 PCM. `?call=ID` routes to a phone call |
| `POST /api/keep?call=ID` | Keep-alive for a held phone call |
| `POST /api/speak` | JSON `{who, text}` in, int16 little-endian PCM out, with `X-Rate` header |
| `GET /` | Static UI |

Access control [R, `server.go` lines 3, 48–81, 207–227]: loopback listener only. Random token issued at startup, carried in cookie `atc_token`, or as a query token on GET. Host and Origin must match the server's host.

### 2.4 Data flow

**Spoken instruction:** browser microphone (`capture.js`, AudioWorklet) → 16 kHz PCM → `POST /api/radio` → recognizer → `radio.Parse` (addressing, instruction extraction, confidence) → engine input (`DoSay`, `DoInstruct`, ...) → execution → readback → `POST /api/speak` → browser playback (`radio.js`).

**Phone:** `DoRing`, `DoAnswer`, `DoTalk`, `DoKeep`, `DoHangUp`, `DoHold`, `DoUnhold`.

**Typed input:** removed from the UI. The `atc/console` package still accepts typed commands for tests.

**Events and replay:** `atc/event` is the append-only record. `atc/replay` rebuilds a session from recorded positions and inputs. Determinism: `Session.Do` appends every input to `Session.Inputs` [R, `engine/input.go` and its callers].

### 2.5 Persistence and schema

SQLite via `modernc.org/sqlite` v1.64.0 [R, `go.mod`; `atc/store/store.go:22`].

- Migrations: a list named `migrations` in `atc/store/store.go:29`. The version is kept in `PRAGMA user_version`. A file from a newer program is refused (`ErrNewer`).
- Migration 1 creates three tables: `save`, `doc`, and `event`. It also creates index `event_entity` on `event(save, entity, stream, seq)` [R, `store.go:31-44`]. Column definitions were not reproduced here. Read `store.go:29-45`.
- Values are stored as JSON (`json.Marshal`).
- Saves are written to a temporary file and renamed (`os.Rename`).
- [T-earlier] A program closed mid-shift without saving returns to the last save. Not re-tested today.

### 2.6 Existing VICE functionality versus additions

- **Upstream VICE** (imported in commit `3032c5a`, pinned `d78d4af`): `sim`, `nav`, `scenario`, `traffic`, `speech`, `wx`, `server`, `client`, `aviation`, `stars`, `eram`, `gui`, `platform`, `renderer`, `videomaps`, `util`, `resources`, the `vice` and `viceserver` programs, and the scenarios `PCT/JRV - RIC South` and `PCT/JRV - RIC North`. Both scenarios ran today under `vice -runsim` (section 3.1).
- **Hooks into VICE:** commit `00532f0` adds the surface hook in `sim/surface.go`. `IMPLEMENTATION_STATUS.md` also names `wx/model.go` and `util/resources.go` [R, repo doc]. Not re-diffed for this document.
- **Project additions:** the `atc/*` packages, `cmd/atc`, `cmd/atcaccept`, `cmd/atcimport`, `scripts/` (packaging, speech builds, UI test, data fetch, notices), `resources/atc/facilities/kric.json`, `DATA_MANIFEST.json`, `THIRD_PARTY_NOTICES.md`, `.github/workflows/atc.yml`.
- **Uncommitted at this snapshot:** 28 tracked files modified (+3,432 / −598 lines). Untracked: `atc/engine/callname_test.go`, `atc/radio/spelled.go`, `atc/ui/voice.go`, `atc/ui/web/capture.js`, `atc/ui/web/radio.js`, `cmd/atc/speech.go`, `cmd/atc/speech_none.go`, `scripts/build_speech.sh`, `scripts/build_windows_voice.sh`, `scripts/licenses/`, `scripts/package/`.

### 2.7 Interfaces for frontend work

Section 6.

---

## 3. Testing and validation

### 3.1 Runs made for this document

Environment: Linux container, no display, no GPU, 6 or more CPUs. Some runs overlapped with background jobs, so latency figures carry load noise.

**(a) Go unit and integration tests, all `atc/` packages [T-today]**

Command: `CGO_ENABLED=0 go test -count=1 ./atc/...`

- ok: career, console, coord, engine, event, facility, ground, llm, pilot, policy, radio, replay, review, store, ui, voice, world.
- **FAIL: `atc/game`**: `TestCareer`, `TestModesAndRoles`.
- **FAIL: `atc/viceair`**: `TestRichmond/south`.
- No test files: `atc/order`.
- There are 110 test functions under `atc/`.

Excerpt from `atc/game` (TestCareer):

```
game_test.go:130: "Mike X-ray Yankee 3078, runway 16, taxi via A, U1, hold short of runway 20" was not understood: nobody by that callsign
```

Excerpt from `atc/viceair` (TestRichmond/south):

```
viceair_test.go:88: traffic is not getting through
```

**(b) Acceptance matrix [T-today]**

Command: `cmd/atcaccept`, built with `CGO_ENABLED=0`. Result: 59 entries, **52 passed, 7 failed**.

Failed entries:

- `./atc/game TestModesAndRoles` (two entries)
- `./atc/game TestCareer` (three entries)
- `./atc/viceair TestRichmond`
- `./atc/voice/native TestSpokenShift`

Passed entries include: `vice -runsim "PCT/JRV - RIC South" -simseed 42`, `vice -runsim "PCT/JRV - RIC North" -simseed 42`, `dist/viceserver -smoketest 10s`, `unshare -rn dist/atc selftest` (run with no network namespace), `scripts/check_package.sh`, `python3 scripts/check_notices.py`, `./atc/ui`, `./atc/engine TestAirportRunsItself, TestManySeeds`, `./atc/world TestTwoWeeks`, `./atc/llm`, `./atc/store`, `./atc/console TestShiftByCommands`.

The runner's log records only pass or fail per entry, with no failure messages. The messages come from the direct runs above.

**(c) Full repository build tests [T-today]**

Command: `CGO_ENABLED=0 go test ./...`. Twenty-one packages fail to build: GUI, GL, imgui and cgo packages such as `platform`, `gui`, `scope`, `stars`, `eram`, `renderer`, `parakeet`, `speech/tts`, `cmd/backshop`. `TestNoUIDeps` in `cmd/viceserver` fails for the same reason, because `go list ./cmd/...` hits the GL packages. These failures come from building without cgo, not from this work.

**(d) Voice acceptance, `TestSpokenShift` [T-today]**

Command: `ATC_VOICE=1 CGO_ENABLED=1 go test -run TestSpokenShift -v ./atc/voice/native`. The test is skipped unless `ATC_VOICE=1` is set. The acceptance runner sets it.

Result on the current tree: **FAIL**.

```
native_test.go:127: 30 instructions spoken: 21 understood as meant, 0 to be repeated, 9 misunderstood
native_test.go:128: from release to text: median 945ms, 95% 1.812s; synthesis: median 3.025s, 95% 5.195s
native_test.go:137: too much is misunderstood without a question
```

Failing examples: "Mike X-ray Yankee 3928, cleared to Harry Reid International airport, KALLI7 departure …" heard as "… Cali seven departure …" or "… Kali Seven departure …".

**(e) Same test with the spelled list emptied, on a scratch copy [T-today]**

Result: **PASS**.

```
native_test.go:127: 30 instructions spoken: 25 understood as meant, 5 to be repeated, 0 misunderstood
native_test.go:128: from release to text: median 677ms, 95% 1.546s; synthesis: median 1.508s, 95% 4.558s
```

This matches the earlier recorded result in `TEST_RESULTS.md` (25 / 5 / 0).

**(f) Same experiment for `atc/game` and `atc/viceair` [T-today]**

On the scratch copy with the spelled list emptied, both packages pass (`ok atc/game 31.7s`, `ok atc/viceair 22.1s`). The scratch copy differed from the tree only in that list. The experiment therefore isolates the change.

**(g) Browser UI test, Linux [T-today]**

Command: `node scripts/ui_test.js delivery`, using the speech build `dist/atc`. Result: **PASS** (79 s).

```
ok   delivery   79 s  a clearance given, read back aloud, confirmed, sent to ground; a call to nobody refused. 2 calls spoken, 0 to be repeated; from letting go to understood: median 1.4 s, worst 1.4 s
```

The other UI parts (ground, tower, landing, approach, pages, frames) were not re-run after the last change. [T-earlier] they passed before it.

**(h) Telephony-name round trip [T-today]**

All 897 alphabetic telephony names in `resources/openscope-airlines.json` were said as "NAME three eight seven niner", synthesized with Kokoro on two voices (`am_michael`, `af_sarah`), and recognized with Parakeet. A name was counted as failed if its similarity to the recognized text was below 0.9 on either voice. Result: 439 names failed on at least one voice, and those are now spelled. The harness is not in the repository (section 5.2).

**(i) Windows package [T-today]**

`scripts/package.sh` exit 0. `dist/air-traffic-command-windows-amd64.zip`: 185,223,678 bytes, sha256 prefix `fc30cb58c064`. Not run under Wine after the last change.

### 3.2 Earlier results, not re-run [T-earlier, from `TEST_RESULTS.md` or this session]

- **Benchmark** `dist/atc bench 1200`, container with no GPU:

  | Aircraft | Tick p50 | Tick p95 | Tick p99 | Tick max | Text-to-clearance p95 | Heap |
  |---|---|---|---|---|---|---|
  | 25 | 0.12 ms | 0.21 ms | 0.27 ms | 1.73 ms | 0.04 ms | 941 MB |
  | 97 | 0.78 ms | 1.72 ms | 2.51 ms | 3.19 ms | 0.16 ms | 944 MB |

  The heap figure is unexplained and needs investigation (section 5.5).
- **Frames:** drawing p95 0.2 ms; frame-to-frame p95 16.7 ms, headless. The 60 FPS at 1440p target is **not measured** (no GPU).
- **Stress** `ATC_STRESS=40 ATC_RATE=14 go test ./atc/viceair -run Stress -v`: 40 two-hour shifts, 1,000 departures, 1,008 arrivals, 25 go-arounds, 8 serious and 48 lesser losses of separation, all by the AI approach controller. At 20 and 28 movements an hour per direction the errors grow, to 33 and 129 lesser losses respectively. Not re-run today.
- **Voice, earlier run:** release to text median 433 ms, 95% 954 ms; synthesis median 979 ms, 95% 2.25 s. Today's runs (section 3.1 d and e) are slower, which fits the background load.
- **Wine, delivery, before the last change:** PASS, median 2.9 s.

### 3.3 Failed, skipped and incomplete

**Failing today:**

- `atc/game` TestCareer, TestModesAndRoles (regression, section 3.4)
- `atc/viceair` TestRichmond/south (regression)
- `atc/voice/native` TestSpokenShift, when enabled (regression)

**Skipped:**

- TestSpokenShift unless `ATC_VOICE=1`
- Real microphone and real voice: no microphone here
- Windows CI workflow (`atc.yml`): the repository has no GitHub remote, so it has never run
- Windows run on real hardware: never done. Wine only

**Incomplete or not tested:**

- Stress test not re-run
- Browser UI parts other than `delivery` not re-run after the last change
- `atc/order` has no tests
- Screen readers, keyboard focus, and browsers other than Chromium: not tested
- The absence of typing and the side panel is not asserted by any test
- Background jobs were not run in isolation, so timings are noisy

### 3.4 The regression, in detail

**Change:** `atc/radio/spelled.go` lists 439 telephony words. `engine.CallName` writes the ICAO letters for those airlines ("Romeo Papa Alfa 3879"). The parser already accepts spelled ICAO prefixes in `matchStation` (`atc/radio/words.go:227-262`). Two new tests pass: `TestSpelledAirline` in `atc/radio` and `TestCallName` in `atc/engine`.

**Symptom:** the same spelled callsigns are not understood in the integrated tests. Examples: "Mike X-ray Yankee 3078 … nobody by that callsign" in `atc/game`; "traffic is not getting through" in `atc/viceair`; nine misheard instructions in `TestSpokenShift`.

**Proof:** with the list emptied, all three packages pass (section 3.1 e and f). The scratch copy differed only in that list.

**Not yet diagnosed:** why the unit test passes but the integrated tests fail. The letter table is not the cause: `atc/radio/words.go:26` maps `xray` to `X`, and `words.go:49` rewrites "x-ray" to "xray" [R]. Suspects, unverified: the callsign and telephony pairs in the game and viceair rosters, or the ordering in `matchStation` when the telephony partly matches [A].

**Impact:** any pilot readback that uses a spelled callsign may be rejected by the AI controllers. This affects the AI approach controller and the game's career flow.

### 3.5 Do all systems work together in one continuous simulation?

**No, not on the current tree.** The integrated path, `atc/game`, fails: its save, world, career and shift tests do not complete. Subsystems on their own pass: the engine (`TestAirportRunsItself`, `TestManySeeds`, `TestFixtureReplayDeterminism`), the world (`TestTwoWeeks`), the upstream scenario runner (`vice -runsim`, both PCT/JRV scenarios), the server smoke test, and the Linux browser delivery run. Those show the pieces work separately. They do not show one continuous shift from save through relief, which is what the brief asks for.

### 3.6 Performance: measured versus target

| Target (brief) | Measured | Status |
|---|---|---|
| UI 60 FPS at 1440p | Not measured with a GPU. Headless frame-to-frame p95 16.7 ms | Not measured |
| Radio: about 2 s from valid command to reply | Recognition p95 about 0.95 s (earlier). Synthesis p95 2.25 s (earlier), 5.2 s (today, under load). Game adds pilot delay on purpose | Partly |
| Tick at about 25 and about 100 aircraft | Tick p95 0.21 ms and 1.72 ms (earlier) | Measured on this container only |
| Bounded memory | Heap about 940 MB in the benchmark, unexplained | Concern |
| Nationwide aggregate | Not built | Not done |

### 3.7 Known bugs and weaknesses

1. **Regression** in game, viceair and voice tests (section 3.4). Blocking.
2. **Telephony names:** 439 names are spelled, which is a substitute for speech that people can understand. The list was drawn from a recognizer proxy. Whether a person hears the rest clearly was not tested.
3. **Procedure names:** KALLI7 is said as "kalli seven" but heard as "Cali seven", "Kali Seven" or "klie seven". The engine's sound-alike match (`sameProcedure`, consonants) accepts some of these. TestSpokenShift still records misses.
4. **Fix names:** all-caps names of 4–6 letters are spelled, for example "golf romeo alfa charlie oscar". The parser has no direct-to-fix order, so these are spoken only, and no parse-back test for them exists.
5. **Ramp:** aircraft on the ramp are not kept apart. Two aircraft sent head-to-head on a taxiway stop and wait for new instructions (repo doc).
6. **AI approach:** no holding stacks. Serious separation errors (section 3.2 stress). Keeps up with about 20 arrivals an hour; falls behind at 28.
7. **AI readback:** may miss a wrong readback when busy (repo doc).
8. **Repeats:** a transmission cut off by another is repeated only by the crew, not by AI controllers (`CONTINUATION.md`).
9. **Captions:** airline names are capitalized by rule, so "UPS" shows as "Ups" and "JetBlue" as "Jetblue" (`CONTINUATION.md`).
10. **Recognizer confidence:** an estimate from speaking rate, not the model's own confidence (repo doc).
11. **Microphone and echo:** no real microphone test. Echo from loudspeakers into the open microphone is untested.
12. **Windows:** never run on Windows. The first launch downloads about 1 GB of models (section 5.4).
13. **Recognizer licence:** `ggml-rasr-parakeet-v1-q8_0.bin` has no stated licence (`CONTINUATION.md` says ask its author before distribution).
14. **Display design:** plain. The owner's visual design is pending.
15. **Stale documents:** section 0, point 4.
16. **Measurement harness:** the telephony round-trip harness was deleted from the tree. The result cannot be reproduced from the repository as it stands.
17. **Unverified rules count:** the repo doc says two entries are unverified. `rules.go` has three `Unverified` mentions. Not reconciled.
18. **Go version:** `go.mod` declares `go 1.26.0`. An earlier note recorded a different version. Not verified.

---

## 4. Simulation accuracy

### 4.1 Aircraft and pilot behaviour

- **Aircraft performance:** VICE's models, unchanged [R].
- **Pilots:** crew model in `atc/pilot`. Requests, delays, refusals and readback errors are seeded. Crews differ (`TestCrewsDiffer`). Not calibrated against airline or pilot data [A].
- **Traffic:** made-up airlines in `atc/world`. No BTS data.
- **Flight deck:** not simulated. There are no autopilot modes or aircraft-state displays for the pilot.

### 4.2 FAA and VATSIM procedural accuracy

- **FAA:** `atc/policy/rules.go` paraphrases FAA JO 7110.65CC with paragraph numbers and links [R, repo doc]. The paraphrases were not re-checked against the source text for this document [A].
- **Separation:** wake and same-runway separation are modelled. Reduced-distance exceptions for daylight are not, so the check is stricter than the order [R, repo doc].
- **VATSIM and vZDC:** no VATSIM rules implemented. The virtual Washington centre's local procedures could not be read (host unreachable). Two entries point to them and are marked unverified. Copyright is marked on those documents, so they must not be redistributed [R, `DATA_MANIFEST.json`].
- **No network:** no network access to VATSIM. `unshare -rn dist/atc selftest` passed today.

### 4.3 Richmond facility accuracy and coverage

From `resources/atc/facilities/kric.json` [R]:

- 122 nodes, 152 edges, 2 runways, 5 positions, 1 runway dependency, 2 flows, 1 hot spot, 4 sources.
- Elevation 167.5 ft. Magnetic variation 10° west. Reference point 37.50518° N, 77.31974° W.
- `"fictional": false`, with a notice saying points were read from the FAA chart.

Accuracy by part [R, repo doc, DATA_MANIFEST]:

- **Official:** runways and frequencies, from the FAA NASR subscription, effective 2026-12-24.
- **Approximate:** taxiway geometry, read off airport diagram AL-347. Hold points are approximate.
- **Project's own, not verified:** stands and ramp paths.
- **Upstream:** the PCT approach and the centre, via VICE's PCT/JRV scenarios. The centre is an AI position only and cannot be played.
- **Not modelled:** other airports, VFR traffic in the pattern, overflights, Charlottesville.

The brief asks the surface display to avoid claiming surveillance or sight capabilities. The project's display does not claim them [R, repo doc], but this was not reviewed against the brief's wording.

### 4.4 Voice recognition, command interpretation and speech synthesis

- **Recognizer:** VICE's Parakeet (ggml, q8). Tested only with synthesized speech. Synthetic speech is easier for the recognizer than people's voices, so recognition figures are optimistic. Earlier run: 25 of 30 instructions understood as meant, 5 repeated, 0 wrong (section 3.2).
- **Interpretation:** `radio.Parse`. Round trip of phraseology passes (`TestPhraseologyRoundTrip`). Misheard names are handled (`TestMisheardName`). Unclear calls become questions (`TestParseAsksWhenUnsure`).
- **Synthesis:** Kokoro v1.0 through sherpa-onnx, 19 voices, one stable voice per station (`VoiceFor`). Speakable rules cover digits, altitudes, taxiways, procedure names and fix names (`atc/voice/voice.go`).
- **Pronunciation fixes:** `respelled` maps KALLI and WATSN to kalli and watson. Telephony words in the spelled list are said as letters.
- **Measured:** 897 names, two voices (section 3.1 h). 439 failed on at least one voice. Other voices and real people were not measured.
- **Not measured:** 17 of 19 voices for telephony names; real speech; background noise; loudspeaker echo.

### 4.5 Simulated controller behaviour and coordination

- **AI positions:** ground, tower, approach and clearance, through the same commands the player uses (`atc/engine/ai.go`, `atc/viceair/radar.go`). Errors are seeded.
- **Coordination:** handoffs (pending, accept, complete), phone calls with hold, answer and hang up, combined positions, relief briefings (`atc/coord`). Passing today: `TestRelief`. Earlier: `TestTelephone`, `TestTelephoneKeyHeld`, `TestKeyHeldKeepsCall`.
- **Not built:** supervisor and controller-in-charge, dynamic sector configurations, a playable centre.

### 4.6 Differences from real-world operations

- Richmond's surface layout is approximate. Stands are invented.
- AI approach separation is weaker than a real controller's. No holding stacks.
- Pilots have no flight-deck state. Their readbacks are generated, not composed from an aircraft model.
- Telephony names are spelled as letters for 439 airlines. Real pilots say the word.
- Speech recognition is tested with synthetic speech only.
- The world's airlines and schedules are made up.
- No real controller, pilot or airline data appears anywhere, and none should be added without licence review.

---

## 5. Remaining development

### 5.1 Unfinished features from the brief

| Feature (brief) | Status | Notes |
|---|---|---|
| Native display with the owner's design | Partial | Browser display exists. Design is the owner's to supply |
| Private multiplayer and network play | Not built | The VICE server runs but knows nothing of the new systems. Observer is local only |
| VATSIM career: ratings and endorsements | Partial | Lessons and checks exist. No VATSIM rules |
| FAA career and qualification record | Partial | `atc/career` profiles and qualification gates |
| Persistent national world, BTS-based schedules | Partial | Made-up airlines. No BTS data |
| Pilot flight-deck view | Not built | |
| Dynamic sectors, supervisor, controller-in-charge | Not built | |
| Phone system with transcript | Partial | Ring, answer, hold, hang up work for the four positions. Transcript in captions |
| Observer, read-only | Partial | Single computer only |
| Replay with scrubbing and debrief | Partial | `atc/replay` and a debrief page exist. Scrubbing not verified |
| Deviations, review, appeal | Partial | `atc/review`. Synthetic events only |
| Procedure library with search and verification badges | Partial | `atc/policy`, library page. Two entries unverified |
| News and operational bulletin | Partial | `atc/world` bulletins, derived from events |
| Training lessons and assessment | Partial | 11 lessons with quizzes, checks, unlock |
| Language model adapter | Partial | Stand-in only |
| Other airports via importer | Not built | Only KRIC |
| Ramp separation, pushback onto taxiway | Not built | |
| Holding stacks, AI approach sequencing | Not built | |
| VFR pattern, overflights | Not built | |
| Offline catch-up cap | Partial | `TestFixtureOfflineCap` passes |
| 60 FPS at 1440p | Not measured | No GPU |
| Windows CI workflow on GitHub | Written, not run | No remote |
| Licence and notice review | Partial | `check_notices.py` passes. Recognizer licence open |

### 5.2 Technical debt and temporary workarounds

- **Spelled-telephony list:** generated from a noisy proxy. No generator script is in the repository, so the list cannot be regenerated.
- **Pronunciation respellings:** hard-coded in `atc/voice/voice.go`.
- **Deleted harnesses:** the telephony round-trip harness and an earlier word-level round-trip harness were deleted. Restore them as committed tools, or the figures in section 4.4 cannot be reproduced.
- **Handler rename:** `Server.keep` was renamed `keyHeld` because `verbs.go` already had `keep`.
- **Browser UI:** functional and plain. Only Chromium tested.
- **UI test:** parts run one at a time. Running them in parallel was killed for lack of memory earlier.
- **Build outputs in the repository root:** `vice` (86 MB) and `backshop` (81 MB). Git-ignored, but they should be removed before packaging.
- **Stale documents:** `IMPLEMENTATION_STATUS.md`, `TEST_RESULTS.md`, `CONTINUATION.md`, `README.md`. Also the screenshots in `docs/pictures/`, which show the older displays.
- **Brief fixtures:** three JSON fixtures are copied into `atc/testdata`. `fetch_faa_candidates.py` is not included.

### 5.3 Missing data, assets and dependencies

- Virtual centre's local procedures: unreachable, and copyright-marked.
- BTS schedule data: not imported.
- Taxiway geometry: read off the chart, not checked against FAA data.
- Stands and ramp paths: project's own, not verified.
- Recognizer model licence: unknown.
- Other airports' data: none.
- Windows toolchain: mingw-w64 GCC 13 (posix). CMake and make for sherpa-onnx and whisper.cpp [A].
- Node, Playwright and Chromium for `ui_test.js`. Chromium is at `/opt/pw-browsers`.

### 5.4 Features that need testing on the user's Windows PC

- Real microphone capture and push-to-talk latency. Device selection. Echo from speakers.
- A real run of `atc.exe` on Windows. The exe is unsigned, so SmartScreen or antivirus may block it [A].
- `get-speech.bat`: the one-time download of about 1 GB from `vice-resources.pharr.org`, and its sha256 checks.
- Browser: Edge or Chrome on Windows, the displays at the PC's resolution and scaling.
- Performance on the user's Ryzen 7 5800X3D with an RX 9070 XT. The benchmark above was run without a GPU.
- Recognition of the user's own voice, which is the real test of the spelled-telephony decision.

### 5.5 Recommended improvements, ranked

1. **Fix the spelled-telephony regression** or revert to an empty list, then re-run `atcaccept` and aim for 59 of 59. *Critical, blocking.*
2. **Commit the work on a branch.** There is no remote yet. Commit the 11 untracked paths. Restore the measurement harnesses as committed tools. Generate the spelled list with a script that records its basis. *High.*
3. **Bring the documents up to date:** `IMPLEMENTATION_STATUS.md`, `TEST_RESULTS.md`, `CONTINUATION.md`, `README.md`. Remove claims that are not true today. *High.*
4. **Run every UI part** (ground, tower, landing, approach, pages, frames) on Linux and under Wine after the fix. *High.*
5. **Listen-test on the user's PC:** their voice, their microphone. Decide spelled versus spoken telephony for the 439 names on what is heard. *High.*
6. **Run the Windows build on a real Windows machine.** Check file paths, encodings, the model download and the DLLs. *High.*
7. **Settle the recognizer licence** before any distribution. *High, legal.*
8. **AI approach:** holding stacks and sequencing, to cut separation errors. *Medium.*
9. **Ramp separation and pushback onto taxiways.** *Medium.*
10. **Memory:** investigate the 940 MB heap reported by the benchmark. *Medium.*
11. **Procedure-name recognition:** KALLI7 and similar. *Medium.*
12. **Migration tests and corrupted-save diagnostics** for `atc/store`. *Medium.*
13. **Pilot flight-deck state**, after the frontend decision. *Medium-low.*
14. **Brief items beyond the four positions:** world, career, replay, observer, news. *Low, until the four positions are stable on both platforms.*

---

## 6. Frontend readiness

### 6.1 Backend interfaces

**Verbs** (`atc/ui/verbs.go`, dispatched at `POST /api/{verb}`). Each verb declares what must exist (`needNothing`, `needGame`, `needShift`) and whether it mutates state:

- Saves: `saves`, `create`, `open`, `close`
- Office and career: `office`, `lesson`, `quiz`, `library`, `bookmark`, `read`, `away`
- Cases: `case`, `report`, `accept`, `appeal`, `debrief`
- Game: `begin`, `resume`, `abandon`, `end`
- Shift: `rate`, `act`, `facility`, `chart`, `map`

`act` carries shift actions into `engine.Input`. The removed verbs (`suggest`, `words`, `route`, `say`, `instruct`) are no longer offered by the page [R, repo doc and summary; verify by grepping `verbs.go` before relying on this].

**Engine inputs** (`atc/engine/input.go`): `say`, `instruct`, `handoff`, `accept`, `reject`, `recall`, `reconfigure`, `ring`, `answer`, `hold`, `unhold`, `talk`, `keep`, `hang_up`, `relief`, `ack`, `finish_relief`, `close`, `reopen`.

**State:** snapshot JSON (`atc/ui/snapshot.go`) on the SSE stream. Snapshots are built from the session. [A] No schema version is included in the snapshot. Not verified.

**Event log:** `atc/event` in memory; the `event` table in SQLite.

**Determinism:** every input is recorded in `Session.Inputs`, so a session can be rebuilt from its inputs.

### 6.2 How a new frontend should connect

1. The launcher starts the server on loopback. `atc/ui` returns the URL `http://<host>/?token=<token>` (`server.go:81`). [A] The exact launch command was not re-verified today.
2. The frontend opens `GET /api/stream` with the `atc_token` cookie, and reads snapshots.
3. It sends commands as `POST /api/{verb}` with the same cookie. Host and Origin must match the loopback host.
4. It never mutates state directly. It sends `Input`s and renders what the snapshots say.
5. Audio: capture 16 kHz int16 PCM frames and post them to `/api/radio`. Play the response from `/api/speak`, respecting `X-Rate`.

### 6.3 Backend changes required before frontend work

1. **Fix the regression** (section 3.4). A new frontend would otherwise be built on failing behaviour.
2. **Version the snapshot schema** and document each field. [A] None is present.
3. **Document the error model**, for example the 409 returned for a call that has ended, and the verbs' preconditions.
4. **Write a headless API test suite.** Current coverage of the HTTP layer is through Playwright (`ui_test.js`) and the server tests in `atc/ui`.
5. **Confirm the removed verbs are gone** from `verbs.go`, and that the page offers no remaining typed command path.
6. **Make phone and keep-alive contracts explicit** (`/api/keep`, phone states).

### 6.4 Temporary testing tools

- `atc/ui/web`: the browser displays. Functional baseline. The owner's design replaces the styling, not the behaviour.
- `atc/console`: typed-command driver for tests. Not for players.
- `scripts/ui_test.js`: Playwright driver that plays controller speech through a fake microphone.
- `dist/atc bench`, `dist/atc synthesize`, `dist/atc speechtest`, `dist/atc selftest`: developer subcommands.
- `cmd/atcaccept`: acceptance matrix runner.
- Environment variables: `ATC_VOICE` (enables voice tests), `ATC_STRESS` and `ATC_RATE` (stress test), `ATC_EXE` and `ATC_PICTURES` (UI test).

---

## 7. Delivery

### 7.1 Git state

- **Repository:** `/home/user/air-traffic-command`.
- **Branch:** `main`. **HEAD:** `9539632` "Record the results with the displays", dated 2026-12-24 20:21 UTC. 18 commits in local history. VICE was imported at `3032c5a`, pinned to `d78d4af`.
- **Uncommitted:** 28 modified tracked files, and 11 untracked paths (section 2.6).
- **Remotes:** `upstream` points at `https://github.com/mmp/vice` with push disabled. There is no origin for this work. Nothing has been pushed.
- **Branch name:** the session instruction named `claude/quirky-tesla-ikg9ps` on `mysticwavezzz/Downloader`. That branch was not created or used.
- **Submodules:** `sherpa-onnx` at `423509906d1d`, `whisper.cpp` at `5c45adb0`. Both track `heads/master`, so these are commits, not tagged releases [R, `git submodule status`].

### 7.2 Build and launch: Linux

```bash
# VICE data (verified by hash)
python3 scripts/fetch_upstream_data.py --check

# Without speech (no cgo)
CGO_ENABLED=0 go build -o dist/ ./cmd/atc ./cmd/viceserver ./cmd/atcaccept

# With speech: builds sherpa-onnx and whisper.cpp, then links the speech build
CGO_ENABLED=1 go build -tags speech -o dist/atc ./cmd/atc   # [T-earlier] this worked
scripts/build_speech.sh linux dist/atc

# Packages: Linux tarball and Windows zip
scripts/package.sh

# Launch: prints a localhost URL with a token. Open it in Chromium.  [A: verify]
dist/atc

# Acceptance matrix and the browser UI test
dist/atcaccept
node scripts/ui_test.js delivery            # needs Node, Playwright, Chromium at /opt/pw-browsers
```

Models must be present in `resources/models` (section 7.4). The speech build needs them at runtime.

### 7.3 Build and launch: Windows

- `scripts/package.sh` cross-compiles with `x86_64-w64-mingw32-gcc-posix` (GCC 13) and `scripts/build_windows_voice.sh`. Output: `dist/air-traffic-command-windows-amd64.zip`, 185 MB [T-today].
- Contents [R, `package.sh`]: `atc.exe`, `libsherpa-onnx-c-api.dll`, `onnxruntime.dll`, `get-speech.bat`, `get-speech.ps1`, `resources/` (without the large models), `THIRD_PARTY_NOTICES.md`, and a README.
- **First run:** run `get-speech.bat` once. It downloads the recognizer and voices from `vice-resources.pharr.org` (about 1 GB) and checks each against the sha256 in `resources/models/manifest.json`.
- **Wine (test only):** `env -i PATH=$PATH HOME=<dir> WINEPREFIX=<prefix> WINEDEBUG=-all /usr/lib/wine/wine64 atc.exe`. Wine 9.0 was used. Running Wine under strace slowed recognition beyond the 8-second limit (earlier).

### 7.4 Software, dependencies and models

- **Go:** `go.mod` declares `go 1.26.0`. The toolchain used in the container was not recorded [A].
- **Direct dependencies** [R, `go.mod`]: `modernc.org/sqlite` v1.64.0; `github.com/AllenDang/cimgui-go` v1.4.0; `github.com/veandco/go-sdl2`; `github.com/go-gl/gl`; `github.com/mmp/squall`; `github.com/parquet-go/parquet-go`; `cloud.google.com/go/storage`; and others.
- **C and C++:** GCC. mingw-w64 for Windows. Submodules `sherpa-onnx` and `whisper.cpp`.
- **Models:**
  - `resources/models/ggml-rasr-parakeet-v1-q8_0.bin`, 668,757,119 bytes. Licence not stated.
  - `resources/models/kokoro-multi-lang-v1_0/`, Kokoro v1.0. Licence recorded as Apache-2.0 in project notes [A].
  - `resources/models/manifest.json`: the sha256 list used by `get-speech`.
- **Upstream data:** `scripts/fetch_upstream_data.py` and `scripts/upstream-data.json` fetch VICE's CIFP, GMTED2010 terrain, video maps and weather, each checked against a hash.
- **Container-only:** I installed `espeak-ng` 1.51 with `apt` to inspect phonemes. It is not a project dependency.

### 7.5 Transferring the project to the user's PC

1. Commit on a new branch. Nothing is committed yet. Check that `dist/`, `resources/models/` and the root binaries are excluded (they are git-ignored).
2. Options:
   - **(a)** `git bundle create atc.bundle --all`, plus the Windows zip from `dist/`.
   - **(b)** the Windows zip alone (185 MB). The PC then downloads about 1 GB of models on first run.
3. Do not redistribute the Parakeet model until its licence is settled.
4. Do not commit the 86 MB `vice` or 81 MB `backshop` binaries.

### 7.6 Test reports and documentation

| File | State |
|---|---|
| `README.md` | Install, build and run. Partly current |
| `IMPLEMENTATION_STATUS.md` | Stale: says there is no microphone |
| `TEST_RESULTS.md` | Stale: passing rows for tests that now fail |
| `CONTINUATION.md` | Stale: written before the push-to-talk changes |
| `DATA_MANIFEST.json` | 15 data sets with licence, status and synthetic flags. Not re-checked today |
| `THIRD_PARTY_NOTICES.md` | About 343 KB. `check_notices.py` passed today |
| `docs/ARCHITECTURE.md` | Not reviewed for this document |
| `docs/VICE_README.md` | Upstream |
| `docs/pictures/*.png` | Older displays |
| `cmd/atcaccept/matrix.json` | Acceptance matrix, 59 entries |
| `.github/workflows/atc.yml` | Windows and Linux build and test. Never run |

---

## Assessment: is the backend ready for frontend development?

**Not yet.**

- **Blocking:** the integrated path fails. Three packages regressed in the last change, and the acceptance matrix shows 7 failures. Building a frontend on top of this would mean building on a failing core.
- **Working:** the four positions run end to end on the Linux speech build, with tests that pass in isolation and one browser run that passes. The interfaces are small and workable: a handful of verbs, one SSE snapshot stream, and a deterministic `Input` log. A frontend could connect to them once the regression is fixed.
- **Not working or not built:** most of the brief. The persistent world, careers, pilot flight deck, supervisor role, dynamic sectors, nationwide traffic, the playable centre, replay and deviation workflows as one system, and the verified procedure library. Those systems exist as partial packages, not as one continuous product.
- **Not verified:** speech with a real human, on Windows, on the user's hardware. Every speech result in this document comes from synthetic speech.
- **Documents:** the repository's own status documents overstate the result in places and are out of date. Use this handoff, and the test output in section 3, as the source of truth until they are revised.

**What I would prioritize, in order:**

1. Fix the spelled-telephony regression, or revert it. Re-run the full acceptance matrix until it passes.
2. Commit the work on a branch. Restore the measurement harnesses as committed tools, and generate the telephony list with a script.
3. Re-run every UI part on Linux and Wine. Then run the Windows build on the user's PC.
4. Decide spelled versus spoken telephony for the 439 names by listening on the user's own voice and microphone.
5. Settle the recognizer licence.
6. Correct the stale documents so they match the tree.
7. Only then start the frontend work, on the four positions, with the snapshot schema versioned and the API tested headless.
8. Take the brief's larger systems one at a time after that, starting with AI approach separation and ramp movement, since those limit the shift the user can already play.
