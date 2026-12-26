# Interface for a frontend

`atc ui` serves everything a user interface needs on 127.0.0.1. The pages in `atc/ui/web` are one client of it; another can replace them without a change to the
program. **The contract itself is served at `GET /api/v2/contract`** and stored in [api/contract.v2.json](api/contract.v2.json). It is generated from the program's own
types, and a test fails when it changes unnoticed. Sample states are in [api/samples](api/samples); a test checks that they still fit.

## Version

The version is in the path (`/api/v2/…`), in the header `ATC-API-Version` of every answer, and in the field `version` of the state. Within a version, fields and
requests are added but none is removed or changes its meaning, so clients have to ignore what they do not know. `/api/…` without a version is the present one.

## Who may do what

The program prints two addresses, each with a token that is new at every start. Opening one sets a cookie (`atc_token` for the player, `atc_watch` for an observer);
a client that is not a browser sends that cookie. Requests from other computers, other host names and other origins are refused.

An observer can read `state`, `stream`, `events`, `contract`, and ask for `facility`, `chart`, `map`, `library` and `scenarios`. Everything else is answered with
403 and the code `read_only`.

## Requests

`POST /api/v2/{request}` with a JSON body. An answer with status 200 is the result. Any other is

    {"error": "text for people, may change", "code": "for_programs"}

| Code | Meaning |
|---|---|
| `no_save`, `no_shift` | open a save, or begin a shift, first |
| `shift_in_progress`, `shift_pending` | one is going on; one that was saved has to be resumed or abandoned |
| `locked` | the career does not allow it yet; the text says what is missing |
| `not_yours`, `wrong_state`, `not_found`, `invalid` | about what was asked for |
| `spoken_only` | instructions to aircraft are given by voice |
| `hidden` | only instructors, supervisors and the sandbox see into cockpits |
| `read_only`, `forbidden` | see above |
| `no_speech`, `too_long` | the speech models are missing; more than half a minute of speech |
| `save_damaged`, `save_newer`, `replay_differs` | about files |
| `not_json`, `unknown_request`, `failed`, `internal` | |

The main ones: `saves` `create` `open` `close` for saves; `office` for everything outside of a shift (career, offers, access to positions, roster, news, messages,
coach, inquiries); `begin` `resume` `end` `abandon` `rate` for shifts; `act` for what a controller does by hand (`actions` in the contract lists the kinds); `facility`
`chart` `map` for drawing; `lesson` `quiz` `library` `sources` `scenarios` for learning; `debrief` and `bookmark` for replays; `inquiry`, `state` (a statement), `case`, `report`, `accept` and `appeal` for
reviews; `cockpits` for instructors; `metrics` for how well it runs; `tell` for explanations in words.

`tell` takes `{"what": "debrief|inquiry|bulletin|rule|lesson|progress|question", "id": "…"}`. `said.text` is what to show; `said.fallback` says that no language model
was used; `facts` and `rules` are what it rests on.

## Streams

Both are server-sent events.

- `GET /api/v2/stream`: the whole state after each change, at most five times a second. A slow client misses states, never the latest.
- `GET /api/v2/events?after=N&types=clearance.,rule.`: each entry of the log once, in order. The id is `session:number`; sent back as `Last-Event-ID`, the stream goes
  on there. Outside of a shift it is the world's log. What nobody in the simulation knows yet, such as a crew's mistake, is left out until the debriefing.

## Identity

A flight is `cs` (its callsign) in every list of a shift, and the leg's `id` in the world. `said` is what it is called on the radio; it is not an identifier. Positions
(`RIC_GND`), facilities (`KRIC`, `ZDC52`), sessions (`S0001`), cases, inquiries (`DEV-0001`), news (`NEWS-1`), rules and lessons keep their ids for good. Times are
RFC 3339 in UTC and are the simulation's, except in `metrics`.

## Sound

Raw 16 bit little-endian mono samples at 16 kHz.

1. `POST /api/v2/key?down=1` when the key goes down: the frequency is taken, and pilots wait.
2. `POST /api/v2/radio` with what was said, when it is let go; `?call=ID` on the telephone. The answer says what was understood. An unclear call changes nothing.
   `key?down=0` lets go without a word, and `keep?call=ID` tells every few seconds that the key is still down.
3. `POST /api/v2/speak` with `who` (`from`) and `text` (`speech`) of an entry of `shift.radio` streams its voice while it is made.

## Without a frontend

`go test ./atc/ui` drives all of this without a display. `atc play` takes the same instructions as typed commands, for tests.

## The academy

Added in alpha 3. `state.lesson` is there while a session with an instructor or an examiner goes on, in the classroom without `state.shift`; `docs/api/samples/lesson.json` shows one.

| Request | What it does |
|---|---|
| `academy`, `academy_module`, `attempt`, `rule_card` | the overview with the next session, a lesson, one attempt with its evidence, a rule with its source |
| `teach` `{module, mode}` | begins a session: `classroom`, `demonstration`, `guided`, `independent` |
| `instructor` `{do, …, revision}` | everything in a session: `shown` (with the `revision` that is drawn) `next` `back` `repeat` `answer` (`option`) `hint` `teach` `draft` (`callsign`, `field`, `value`: what stands in the editor and is not entered yet) `take` `give` `hush` `pause` `resume` `draw` (`mark`) `erase` (`id`) `chart` `rewind` (`checkpoint`) `end` |
| `ask` (in writing, or with sound to `POST /api/ask`) | a question to the instructor. It never reaches a frequency |
| `paper`, `hand_in`, `module_quiz` | a written examination, without its answers until it is handed in |
| `check` `{course, exercise}` | a practical examination |
| `amend`, `digital` in `act` | the flight plan editor, and a clearance by data link |
| `charts`, `GET /charts/{airport}/{id}` | the list of charts, with their cycle; the picture of one |
| `book`, `endorse`, `keep_note`, `forget`, `academy_export`, `discuss` | appointments, endorsements, notes, deletion, a copy, questions about a debriefing |

**The order of things.** An instruction to show something comes with a new `revision`. The page draws it and answers `shown`; only then is the sentence spoken. `lesson.marks` are what is drawn: on a
`chart` in parts of the page from 0 to 1, on the `map` or `scope` in degrees or by callsign, on the `screen` by the name of an element (`data-teach`).

`lesson.walk` is a task in small steps: `title`, `callsign`, `steps`, `at` (from 1), `yours` (the student does it), `waits` (`next`: for the button; `you`: for the student; `pilot`; `gap`), `words` (to be said),
`draft` (what the instructor writes into the editor). The clock stands while it waits for `next`.

**In an examination** `lesson` has no steps, marks or hints, and what would be help is refused with `examination`.

`typed` in an entry of `radio`, and `types` in a flight, are for pilots who listen but answer in writing.

## Added 2026-12-25

`releases_stopped` in a shift is true while departures may not leave after a go-around (virtual career, Richmond). The tower asks for them with a call to approach on the topic `release`.
