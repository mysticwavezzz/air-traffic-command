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

## Added 2026-12-25

`releases_stopped` in a shift is true while departures may not leave after a go-around (virtual career, Richmond). The tower asks for them with a call to approach on the topic `release`.
