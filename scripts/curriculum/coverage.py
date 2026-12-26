#!/usr/bin/env python3
"""Writes docs/ACADEMY_COVERAGE.md from the curriculum: what is taught at each
position, what a competency is judged by, and every exercise with what is in it."""
import json, pathlib
root = pathlib.Path(__file__).resolve().parents[2]
c = json.loads((root / 'atc/academy/curriculum.json').read_text())
charts = json.loads((root / 'resources/atc/charts/krdu/index.json').read_text())
o = []
w = o.append
w('# What the academy teaches, and by what it is judged\n')
w('Made by `scripts/curriculum/coverage.py` from `atc/academy/curriculum.json`; change the files in `scripts/curriculum`, not this one.\n')
w(f"> {c['notice']}\n")
w('## Courses\n\n| Course | Lessons | Exercises | Examinations | State |\n|---|---|---|---|---|')
ex = {}
for x in c['exercises']: ex[x['id']] = x
for k in c['courses']:
    ms = [m for m in c['modules'] if m['course'] == k['id']]
    es = [e for e in c['exams'] if e['course'] == k['id']]
    n = {m.get('exercise') for m in ms} | {m.get('demo') for m in ms} | set(k.get('skills', []))
    w(f"| {k['title']} | {len(ms)} | {len(n - {None})} | {', '.join([e['kind'] for e in es] + ['practical: ' + p for p in k.get('skills', [])]) or '–'} | {'**not available:** ' + k['unavailable'] if k.get('unavailable') else 'classroom only' if not n - {None} else 'complete, for Raleigh-Durham' if k['id'] != 'c1' else 'complete, for sector 32'} |")
w('\n## Competencies\n\n"Seen in" are the exercises that ask for it to be shown. Where there are none, it is judged by the rules alone, or by questions.\n')
w('| Competency | Rules it is judged by | Lessons | Seen in | Questions |\n|---|---|---|---|---|')
for k in c['competencies']:
    i = k['id']
    ms = [m['id'] for m in c['modules'] if i in m.get('competencies', [])]
    xs = [x['id'] for x in c['exercises'] if any(s['competency'] == i for s in x.get('shows', []))]
    q = sum(1 for q in c['questions'] if q['competency'] == i)
    w(f"| {k['title']} (`{i}`) | {', '.join('`' + r + '`' for r in k.get('rules', [])) or '–'} | {', '.join(ms) or '–'} | {', '.join(xs) or '–'} | {q} |")
w('\n## Exercises\n\nAll start at the time given, with the weather that is on file for it unless "calm" is said. The traffic follows from the seed of the career, the number of the session and the exercise, '
  'so another try has other flights and the same faults; a rewind has the same flights. The seed of a session is kept in its record.\n')
w('| Exercise | Position | Start | Minutes | Flights an hour | Set up | At least | To pass |\n|---|---|---|---|---|---|---|---|')
for x in c['exercises']:
    up = [x.get('flow', '') and x['flow'] + ' flow', x.get('only', '') and 'only ' + x['only'], 'calm' if x.get('calm') else '', ', '.join(x.get('plans', [])) and 'plans: ' + ', '.join(x['plans'])]
    known = {'id', 'title', 'facility', 'kind', 'brief', 'start', 'minutes', 'rate', 'errors', 'score', 'aircraft', 'allow', 'shows', 'plans', 'flow', 'only', 'calm', 'solutions'}
    up += [f'{k}: ' + (json.dumps(v) if isinstance(v, (dict, list)) and not all(isinstance(e, str) for e in v) else ', '.join(v) if isinstance(v, list) else str(v)) for k, v in x.items() if k not in known]
    must = '; '.join(f"{s['least']}× {s['what']}" for s in x.get('shows', []))
    w(f"| `{x['id']}` {x['title']} | {x['facility']} {x['kind']} | {x.get('start', '')[:16]}Z | {x.get('minutes', '')} | {x.get('rate', '')} | {'; '.join(u for u in up if u).replace('|', '/')} | {x.get('aircraft', 0)} aircraft{'; ' + must if must else ''} | {x.get('score', '')} points, at most {x.get('allow', 0)} mistakes |")
w('\n## Charts\n\n' + f"Published by the {charts['publisher']}, cycle {charts['cycle']}, {charts['effective']} to {charts['until']}; United States government works. Pictures of these pages are in `resources/atc/charts/krdu`, with their sources and hashes in `index.json`.\n")
w('| Chart | Kind | Words on it that can be marked |\n|---|---|---|')
for x in charts['charts']: w(f"| {x['title']} | {x['kind']} | {len(x.get('words', x.get('marks', x.get('features', []))) or [])} |")
(root / 'docs/ACADEMY_COVERAGE.md').write_text('\n'.join(o) + '\n')
print(len(o), 'lines')
