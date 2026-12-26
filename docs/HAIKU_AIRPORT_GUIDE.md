# Registering an airport: the short guide

For an assistant or a person who runs the tool. You do not have to know the
game, write code or change geometry. **Everything is one command.**

```
./airport register KCHO
```

It gets the data, builds the airport, checks it, repairs it, plays every
position, and writes a report. Allow 3 to 5 minutes for a small airport and up
to 30 for a very large one, and more the first time, when photographs are fetched. Run it
in the background and read its output when it ends. Do not start it twice for
the same airport.

## What to do

1. Run `./airport register ICAO`.
2. Read the last lines. They always have this form:
   ```
   RESULT: KCHO USABLE
   NEXT: what to do now
   ```
3. Do what `NEXT` says. If it says "done", stop.
4. Tell the person the result, the number of issues, and where the report is.

| RESULT | exit code | what it means |
|---|---|---|
| `USABLE` | 0 | Every check passed. |
| `USABLE WITH LIMITS` | 0 | It works, but some positions or stands do not. The report says which. |
| `FAILED` | 2 | A blocker is left. The report says what is needed. |
| `NOT DONE` | 1 | It could not run (no network, wrong identifier). Nothing was changed. |

## The commands

| | |
|---|---|
| `./airport register KCHO` | a new airport |
| `./airport register KCHO --dry-run` | the same, and nothing is kept |
| `./airport validate KCHO` | checks again what is there; changes no geometry |
| `./airport repair KCHO` | gets what was missing, uses `corrections.json`, repairs, checks |
| `./airport update KCHO` | newest FAA data; keeps the old version if the new one is worse |
| `./airport rollback KCHO` | the version before |
| `./airport report KCHO` | shows the report again |
| `./airport list` | all that are registered |

Add `--offline` to use only what was fetched before.

To try it in the game: `go run ./cmd/atc -airports airports`

## When something is wrong

- **"could not be fetched", "no answer"**: wait some minutes, then `./airport repair ICAO`. What was fetched is kept.
- **"photo-missing"**: the same.
- **A connector has the wrong name, a taxiway is missing, a gate is wrong**: write what is *known* into `airports/ICAO/corrections.json`, then `./airport repair ICAO`. Each entry needs a `source`:

```json
{
  "names":       [{"at": [37.50079, -77.32908], "name": "U3", "source": "FAA airport diagram"}],
  "lines":       [{"name": "B4", "kind": "taxiway", "points": [[42.36, -71.01], [42.361, -71.012]], "source": "NAIP photograph"}],
  "drop_stands": [{"stand": "C8", "source": "closed, airport website"}],
  "not_used":    [{"end": "32", "source": "FAA Chart Supplement: arrivals only"}],
  "tower":       {"at": [38.1389, -78.4498], "source": "FAA obstacle file"}
}
```

Use only the kinds that you need. If you do not know the answer, do not guess: leave it and tell the person.

## Never

- Never invent a gate, a taxiway, a hold line, a frequency or a procedure.
- Never edit `facility.json`, `status.json` or `fixes.json`.
- Never use `--force` unless the person asked for it. It replaces a good version with a worse one.
- Never copy an airport into `resources/`: that is the game that is given to players. A person decides that.
- Never say that an airport is "fully operational" when the report lists limits.
