"""What is ready and what is not, for programs (status.json) and for people
(REPORT.md)."""
import json

import numpy as np

SEVERITY = ('blocker', 'major', 'minor', 'info')
# What the checks find, and how bad it is.
CHECK = {'no-way': 'major', 'no-pushback': 'major', 'no-route-out': 'major', 'no-route-in': 'major', 'no-lane': 'major', 'no-parking': 'major', 'deadlock': 'major', 'jam-slow': 'blocker',
         'slow': 'minor', 'touch': 'minor', 'off-pavement': 'minor', 'hits-building': 'minor', 'not-clear': 'minor', 'turns-too-tight': 'minor', 'slides': 'minor', 'jumps': 'minor', 'not-lined-up': 'minor',
         'cannot-begin': 'blocker', 'play-crash': 'blocker', 'play-failed': 'blocker', 'check-crash': 'blocker', 'load-failed': 'blocker', 'refused': 'major', 'error': 'major',
         'nothing-to-do': 'minor', 'no-traffic': 'major', 'no-departures': 'minor', 'no-arrivals': 'minor', 'go-arounds': 'minor', 'stand-too-small': 'minor', 'ran-hold': 'blocker'}
SAY = {'no-way': 'Aircraft have no usable way to a stand', 'off-pavement': 'Aircraft leave the mapped pavement for a moment', 'hits-building': 'A wing passes close to a building',
       'turns-too-tight': 'A turn is tighter than the aircraft can make', 'slides': 'An aircraft slides sideways in a turn', 'jumps': 'An aircraft jumps where lines meet',
       'touch': 'Parts of two moving aircraft come over each other',
       'deadlock': 'Two aircraft wait for each other and nobody gives way', 'not-clear': 'An aircraft stops with its tail over the hold line after landing'}


def issues(notes, parts):
    out = []
    for i, n in enumerate(notes):
        if n['code'] == 'name-twice' and n['text'] in [m['text'] for m in notes[:i]]:
            continue  # said once for both places
        out.append({k: v for k, v in n.items() if v is not None} | {'from': 'data'})
    for p in parts:
        by = {}
        for q in p.get('problems', []):
            by.setdefault(q['code'], []).append(q)
        for code, qs in by.items():
            q = max(qs, key=lambda q: q.get('n', 0))
            n = len(qs)
            text = q['text'] if n == 1 or code not in SAY else f'{SAY[code]}, on {n} of the trips that were tried. For instance: {q["text"]}'
            i = {'code': code, 'severity': CHECK.get(code, 'major'), 'text': text[:1].upper() + text[1:] + ('' if text.endswith('.') else '.'), 'from': 'check ' + p['name'], 'count': n}
            if q.get('at'):
                i['at'] = q['at']
            if q.get('lat'):
                i['lat'], i['lon'] = round(q['lat'], 6), round(q['lon'], 6)
            out.append(i)
    out.sort(key=lambda i: (SEVERITY.index(i['severity']), i['code'], str(i.get('at'))))
    return out


def readiness(f, parts, all_):
    """Which positions can be worked. The physical layout is one thing, each
    position another."""
    by = {p['name']: p for p in parts}
    ok = lambda n: by.get(n, {}).get('ok', False)
    hard = [i for i in all_ if i['severity'] == 'blocker']
    share = lambda n: 1 - by[n]['failed'] / max(1, by[n]['tried']) if n in by else 0
    layout = 'failed' if hard or not ok('load') else 'ready' if ok('reach') and share('drive') > .97 else 'limited'
    out = {'layout': {'state': layout, 'why': '; '.join(i['text'] for i in hard[:2]) if hard else '' if layout == 'ready' else 'some stands or trips do not work; see the issues'}}
    shifts = {}
    play = by.get('play', {})
    for t in (play.get('data') or {}).get('shifts') or []:
        if t:
            shifts.setdefault(t['position'], []).append(t)
    bad = {}
    for q in play.get('problems', []):
        bad.setdefault(q.get('stand', ''), []).append(q)
    for k in ('delivery', 'ground', 'tower', 'approach', 'center'):
        p = next((p for p in f.positions if p['kind'] == k), None)
        why = f.ready.get(k, '')
        if k == 'center':
            out[k] = {'state': 'not here', 'why': 'Center sectors are airports of their own in the game (a file each). Departures are handed off to the sector named in the airspace.' if p else why or 'no airspace data'}
        elif p is None:
            out[k] = {'state': 'none', 'why': why or 'no source has this position'}
        elif layout == 'failed':
            out[k] = {'state': 'failed', 'why': 'the ground layout does not work'}
        elif (play.get('data') or {}).get('skipped'):
            out[k] = {'state': 'not tried', 'why': 'the simulator has no traffic for this airport without airspace data'}
        else:
            qs = [q for q in bad.get(k, []) if CHECK.get(q['code'], 'major') in ('blocker', 'major')]
            out[k] = {'state': 'limited' if qs else 'works' if k in shifts else 'not tried', 'why': qs[0]['text'] if qs else ''}
            if p.get('frequency') and not p.get('frequency_verified'):
                out[k]['why'] = (out[k]['why'] + ' The frequency is not verified.').strip()
            if k in shifts:
                if not any(t['departures'] or t['arrivals'] for t in shifts[k]):
                    out[k]['state'] = 'failed'  # a position without traffic is of no use
                out[k]['checked'] = f'{len(shifts[k])} shifts: {sum(t["departures"] for t in shifts[k])} departures, {sum(t["arrivals"] for t in shifts[k])} arrivals, {sum(t["instructions"] for t in shifts[k])} instructions'
    return out


def result(ready, all_):
    """In one word. Nothing here is ever called fully operational: no person has
    compared it with the airport's own procedures."""
    if any(i['severity'] == 'blocker' for i in all_) or ready['layout']['state'] == 'failed':
        return 'failed'
    if any(v['state'] in ('limited', 'failed', 'not tried') for v in ready.values()) or any(i['severity'] == 'major' for i in all_):
        return 'usable with limits'
    return 'usable'


MEANS = {'failed': 'It cannot be played as it is.', 'usable with limits': 'It can be tried in the game; the major issues below limit it.', 'usable': 'It can be tried in the game. What is estimated is listed below.'}


def write(status, path):
    s, a = status, status['airport']
    L = [f'# {a["icao"]} {a["name"]}: {s["result"].upper()}', '', f'{MEANS[s["result"]]} Simulation only. Made by the airport registration tool on {s["made"][:10]} from FAA cycle {s["cycle"]}; no person has checked it, and it is not part of the game that is shipped.', '']
    need = [i for i in s['issues'] if i['severity'] in ('blocker', 'major')]
    L += ['## What a person has to do', '']
    L += [f'{n}. **{i["severity"]}** {i["text"]}' + (f' *{i["fix"]}*' if i.get('fix') else '') + where(i) for n, i in enumerate(need, 1)] or ['Nothing is required. The minor issues are at the end.']
    L += ['', '## Positions', '', '| | state | |', '|---|---|---|']
    for k, v in s['ready'].items():
        L.append(f'| {k} | {v["state"]} | {"; ".join(x for x in (v.get("checked"), v.get("why")) if x)} |')
    g = s['geometry']
    L += ['', '## Ground', '', '| | |', '|---|---|'] + [f'| {k} | {v} |' for k, v in g.items()]
    L += ['', '## Checks', '', '| | result | |', '|---|---|---|'] + [f'| {p["name"]} | {"passed" if p["ok"] else "**not all**"} | {p["text"]} |' for p in s['checks']]
    if s['repairs']:
        L += ['', '## What the tool repaired by itself', '']
        for h in s['repairs']:
            kinds = {}
            for r in h['repairs']:
                kinds.setdefault(r['kind'], []).append(r)
            L.append(f'Round {h["round"]} ({h["before"]} failed before): ' + '; '.join(f'{len(v)} {NAMES[k]} (for instance {v[0]["why"]})' for k, v in kinds.items()) + '.')
            L.append('')
    if s.get('pictures'):
        L += ['', '## Pictures', ''] + [f'- [{t}](pictures/{p})' for p, t in s['pictures'].items()]
    if s.get('compared'):
        c = s['compared']
        L += ['', '## Compared with ' + c['with'], ''] + [f'- {x}' for x in c['text']]
    rest = [i for i in s['issues'] if i['severity'] in ('minor', 'info')]
    L += ['', '## Everything else that was noticed', ''] + ([f'- {i["severity"]}: {i["text"]}' + where(i) for i in rest] or ['Nothing.'])
    L += ['', '## Sources', ''] + [f'- {x["title"]} ({x.get("effective") or "undated"}): {x["covers"]}. {x["license"]}.' for x in s['sources']]
    with open(path, 'w') as f:
        f.write('\n'.join(L) + '\n')


NAMES = {'spans': 'stands kept for smaller aircraft', 'drop_stands': 'stands left out', 'other_way': 'stands given another lead-in', 'wider': 'places where pavement was missing in the outline', 'smoother': 'kinks smoothed', 'not_used': 'runway ends not used'}


def where(i):
    if i.get('lat'):
        return f' ({i["lat"]:.5f}, {i["lon"]:.5f})'
    return ''


def geometry(f):
    from . import paint as P
    n = lambda k: sum(P.length(e.p) for e in f.E if e.kind == k)
    area = {}
    for v in f.stands.values():
        area[v['area']] = area.get(v['area'], 0) + 1
    seen = sum(e.seen * P.length(e.p) for e in f.E if e.kind in ('taxiway', 'ramp', 'protected') and e.basis != 'derived')
    all_ = sum(P.length(e.p) for e in f.E if e.kind in ('taxiway', 'ramp', 'protected') and e.basis != 'derived')
    holds = [n for n in f.V if f.kind[n] == 'hold']
    return {'runways': ', '.join(r.id for r in f.runways), 'stands': ', '.join(f'{v} {k}' for k, v in sorted(area.items())) or 'none', 'taxiway and ramp lines': f'{(n("taxiway") + n("ramp")) / 5280:.1f} miles',
            'taxiways': ', '.join(sorted({e.name for e in f.E if e.name}, key=lambda s: (len(s.rstrip("0123456789")), s))), 'on paint in the photograph': f'{seen / max(1, all_):.0%} of the length',
            'hold lines': f'{len(holds)}, of which {sum(bool(f.hold.get(h, {}).get("seen")) for h in holds)} seen in the photograph', 'curves at junctions': len([t for t in f.turns if t[4] >= .6]),
            'tower': f.tower['basis'] if f.tower else 'none'}
