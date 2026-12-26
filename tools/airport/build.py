"""One airport from its sources to the game's file, with the checks and what
they lead to."""
import copy
import hashlib
import json
import math
import os
import subprocess
import sys
import tempfile
import time

import numpy as np

from . import ground, procedures, stands
from . import paint as P
from .diagram import Diagram
from .field import Field, nearest
from . import sources
from .sources import FOOT, Cache, Missing, Nasr, Overture, Photo, SourceError, chart

ROOT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..'))
VERSION = 1
FIXES = ('spans', 'drop_stands', 'other_way', 'wider', 'smoother', 'not_used')


def empty():
    return {k: [] for k in FIXES}


class Built:
    """What came out: the field, the file and the checks."""


def gather(icao, offline=False, refresh=False, say=print, corrections=None):
    """Everything that the sources have about the airport."""
    c = Cache(offline, refresh)
    nasr = Nasr(c)
    say(f'FAA data, cycle {nasr.number} ({nasr.begin})')
    a = nasr.airport(icao)
    say(f'  {a["name"]}, {a["city"]}: runways {", ".join(r["id"] for r in a["runways"]) or "none"}')
    ov = Overture(c)
    kx = FOOT * math.cos(math.radians(a['lat']))
    R = [[((e['lon'] - a['lon']) * kx, (e['lat'] - a['lat']) * FOOT) for e in r['ends']] for r in a['runways']]
    if not R:
        raise Missing(f'{icao} has no runway with a published position.')
    far = np.abs(np.array(R)).max(axis=(0, 1)) + 5000
    box = (a['lon'] - far[0] / kx, a['lat'] - far[1] / FOOT, a['lon'] + far[0] / kx, a['lat'] + far[1] / FOOT)
    say('OpenStreetMap lines and buildings (Overture Maps)')
    features, buildings = ov.airport(box), ov.buildings(box)
    say(f'  {len(features)} airport features, {len(buildings)} buildings around it')
    for l in (corrections or {}).get('lines', []):
        features.append({'id': 'correction', 'class': 'taxiway', 'subtype': 'airport', 'tags': {'aeroway': l.get('kind', 'taxiway'), 'ref': l.get('name', '')},
                         'shape': {'type': 'LineString', 'coordinates': [[p[1], p[0]] for p in l['points']]}})
    pdf, url, procs = chart(c, nasr.number, icao)
    diagram = None
    if pdf:
        diagram = Diagram(pdf, R)
        say(f'FAA airport diagram: {"lies on the runways to within " + str(round(diagram.off)) + " ft" if diagram.ok else "cannot be used, " + diagram.error}; {len(getattr(diagram, "names", []))} taxiway labels')
    near = []
    for f in features:
        s = f['shape']
        if f['class'] in ('taxiway', 'taxilane', 'airport_gate') or f['tags'].get('aeroway') == 'apron':
            q = {'Point': lambda c: [c], 'LineString': lambda c: c, 'Polygon': lambda c: c[0]}.get(s['type'], lambda c: [])(s['coordinates'])
            near += [((v[0] - a['lon']) * kx, (v[1] - a['lat']) * FOOT) for v in q]
    near = [p for p in near if min(seg(p, r) for r in R) < 4500]
    for r in R:
        near += [(r[0][0] + (r[1][0] - r[0][0]) * k / 40, r[0][1] + (r[1][1] - r[0][1]) * k / 40) for k in range(41)]
    say('Aerial photograph (USGS NAIP); the first time this takes some minutes')
    photo = Photo(c, a['lat'], a['lon'], near, say)
    say(f'  {photo.parts} parts, {photo.missing} of them only coarse, taken {photo.when or "on an unknown day"}')
    try:
        tw = sources.tower(c, a['lat'], a['lon'])
    except SourceError as e:
        say(f'  the list of towers could not be had: {e}')
        tw = None
    say('Control tower: ' + (f'{tw[2]} ft high, known to {tw[3]} (FAA obstacle file)' if tw else 'none in the FAA obstacle file'))
    return dict(names=(corrections or {}).get('names', []), tower=tw, cache=c, nasr=nasr, airport=a, features=features, buildings=buildings, pdf=pdf, chart_url=url, procedures=procs, diagram=diagram, photo=photo, overture=ov)


def seg(p, r):
    a, b = np.array(r[0]), np.array(r[1])
    t = np.clip(np.dot(np.array(p) - a, b - a) / np.dot(b - a, b - a), 0, 1)
    return float(np.hypot(*(a + (b - a) * t - p)))


def network(s, say=print):
    """The taxiways, before the stands."""
    f = Field(s['airport'], s['features'], s['buildings'], s['photo'], s['diagram'], say=say)
    if f.photo.rough:
        f.note('photo-missing', 'major', f'{f.photo.missing} of {f.photo.parts} parts of the aerial photograph could not be fetched. Lines there are as they are in the map, and hold lines at the standard distance.',
               fix='Run "airport repair" again later: the parts that are there are kept.')
    for r in f.airport['runways_without_position']:
        f.note('runway-no-position', 'major', f'The FAA has no position for the ends of runway {r}. It was left out.')
    f.raw = [np.array(l['p']) for l in f.lines]
    f.join()
    f.dissolve()
    drift = f.snap()
    f.holds()
    f.connect()
    f.name()
    for v in s.get('names', []):
        q = f.place(*v['at'])
        e = min((e for e in f.E if e.kind != 'runway'), key=lambda e: nearest(e.p, q)[0])
        old, todo = e.name, [e]
        while todo:  # and what goes on from there under the same name
            e = todo.pop()
            e.name = v['name'].upper()
            todo += [g for g in f.E if g.name == old and g.name != e.name and {g.a, g.b} & {e.a, e.b} and nearest(g.p, q)[0] < 1200]
    f.twice()
    f.kinds()
    f.dissolve()
    f.entrances()
    f.connect()
    say(f'  {len(f.E)} lines; {drift["on_paint"]:.0%} of their length has paint, {drift["moved_median_ft"]} ft from where the map had it')
    say(f'  {f.found} hold lines seen on the photograph, {f.assumed} put at the standard distance')
    miss = [h for h, v in f.hold.items() if not v['seen'] and h in f.V]
    if miss:
        names = sorted({f.hold[h]['name'] or 'a connector without a name' for h in miss})
        f.note('hold-not-seen', 'minor', f'{len(miss)} of {f.found + f.assumed} hold lines were not found on the photograph. They are at the standard distance from the runway: {", ".join(names)}.', f.V[miss[0]],
               places=[f.back(f.V[h]) for h in miss])
    return f


def finish(f, s, fixes, work, last=True):
    """Stands, pavement, curves, positions, and the file."""
    f = clone(f)
    at = lambda q: min(f.E, key=lambda e: nearest(e.p, np.array(q, float))[0])
    for q in fixes['smoother']:
        e = at(q)
        n = max(3, int(P.length(e.p) / 8))
        r = P.resample(e.p, P.length(e.p) / n)
        from scipy.ndimage import gaussian_filter1d
        g = gaussian_filter1d(r, 3.5, axis=0, mode='nearest')
        g[0], g[-1] = r[0], r[-1]
        e.p = P.thin(g, .5)
    f.other_way = fixes['other_way']
    f.dropped = set(fixes['drop_stands'])
    f.withheld = []
    stands.build(f)
    f.contract(lanes=28.)
    f.distinct()
    if f.withheld:
        ids, n = sorted(set(f.withheld)), len(f.stands) + len(set(f.withheld))
        f.note('stand-withheld', 'major' if len(ids) > .1 * n else 'minor', f'{len(ids)} of {n} stands were left out, because the checks found no way to use them: {", ".join(ids)}.',
               fix='Look at the terminal pictures. Where a taxilane is missing in the map there, add it to corrections.json, then "airport repair --afresh".')
    f.connect()
    f.stands = {k: v for k, v in f.stands.items() if k in f.V}
    for st, w in fixes['spans']:
        if st in f.stands:
            f.stands[st]['span'] = min(w, f.stands[st].get('span') or w)
    f.widen = [at(q) for q in fixes['wider']]
    ground.pavement(f)
    ground.names(f)
    f.log = ground.curves(f, work, last)
    f.positions, f.ready = procedures.positions(f)
    air, flows, more = procedures.airspace(f, s['nasr'])
    f.ready.update(more)
    for w in flows:
        for k in ('departures', 'arrivals'):
            w[k] = [e for e in w[k] if e not in fixes['not_used']]
    flows = [w for w in flows if w['departures'] and w['arrivals']]
    f.flows = flows
    src = [s['nasr'].source('APT', 'airport reference point, runway ends, lengths, headings, elevations'), s['nasr'].source('FRQ', 'frequencies'),
           s['nasr'].source('ATC', 'the tower and who provides approach control'), s['overture'].source(), s['photo'].source()]
    if s['pdf']:
        src.append({'id': 'd-tpp', 'title': f'FAA Airport Diagram, cycle {s["nasr"].number}', 'url': s['chart_url'], 'effective': str(s['nasr'].begin), 'sha256': hashlib.sha256(s['pdf']).hexdigest(),
                    'license': 'US Government work, public domain (17 USC 105)', 'covers': 'what taxiways are called, where the tower is', 'verification': 'official'})
    if s['tower']:
        src.append(s['tower'][4])
    f.file = ground.export(f, src, f.positions, air, flows, procedures.dependencies(f))
    f.tower = tower(f, s['tower'])
    return f


def clone(f):
    """A copy whose photograph and paint are the same."""
    keep = {k: getattr(f, k) for k in ('photo', 'paint', 'diagram', 'say', 'buildings', 'aprons', 'apron', 'limit', 'bridges') if hasattr(f, k)}
    for k in keep:
        delattr(f, k)
    try:
        g = copy.deepcopy(f)
    finally:
        f.__dict__.update(keep)
    g.__dict__.update(keep)
    return g


def tower(f, known=None):
    """Where the control tower is."""
    if known:
        return {'at': f.place(known[0], known[1]), 'height': known[2], 'basis': f'FAA obstacle file, {known[2]} ft high, to within {known[3]}'}
    if f.diagram and f.diagram.ok and f.diagram.tower:
        walls = [np.array(w) for w in f.walls]
        ps = [p for p in f.diagram.tower if min(nearest(e.p, p)[0] for e in f.E) < 3000]
        if ps:
            p = min(ps, key=lambda p: min((np.hypot(*(w - p).T).min() for w in walls), default=0))
            return {'at': p, 'basis': 'the FAA airport diagram, to within about 150 ft'}
    for b in f.buildings:
        if 'control' in (b['class'] or '') or 'control tower' in b['name'].lower():
            c = b['g'].centroid
            return {'at': np.array([c.x, c.y]), 'basis': 'a building of the map'}
    if not f.airport['tower']:
        return None
    # The view needs a place: the middle of the terminal's roof.
    ps = [f.V[n] for n, v in f.stands.items() if v['area'] == 'terminal'] or [f.V[n] for n in f.stands]
    f.note('tower-place', 'minor', 'No source says where the control tower stands. The view from the tower is from a building at the terminal.',
           fix='Put "tower": {"at": [lat, lon], "source": "..."} into corrections.json.')
    if not ps:
        return None
    m = np.mean(ps, 0)
    big = [b['g'].centroid for b in f.buildings if b['g'].area > 15000]
    c = min(big, key=lambda c: np.hypot(c.x - m[0], c.y - m[1]), default=None)
    return {'at': np.array([c.x, c.y]) if c is not None else m, 'basis': 'a guess'}


def checker():
    """The program that tries the airport out, made anew when the game changed."""
    out = os.path.join(os.path.expanduser(os.environ.get('ATC_AIRPORT_CACHE') or '~/.cache/atc-airport'), 'airportcheck')
    r = subprocess.run(['go', 'build', '-o', out, './cmd/airportcheck'], cwd=ROOT, capture_output=True, text=True)
    if r.returncode:
        raise RuntimeError('the checker cannot be built (is Go installed?):\n' + r.stderr[-1500:])
    return out


def check(program, dir, icao, parts, *more, limit=900):
    r = subprocess.run([program, '-dir', dir, '-id', icao, '-parts', parts, *map(str, more)], cwd=ROOT, capture_output=True, text=True, timeout=limit)
    try:
        return json.loads(r.stdout)
    except ValueError:
        return [{'name': parts.split(',')[0], 'ok': False, 'tried': 1, 'failed': 1, 'seconds': 0, 'text': 'the checker stopped: ' + (r.stderr.strip().splitlines() or ['?'])[0][:300], 'problems': [{'code': 'check-crash', 'text': r.stderr[-800:]}]}]


def write(f, dir):
    d = os.path.join(dir, f.airport['icao'])
    os.makedirs(d, exist_ok=True)
    with open(os.path.join(d, 'facility.json'), 'w') as h:
        json.dump(f.file, h, indent=1)
        h.write('\n')


def remedies(f, parts, fixes, stage):
    """What to change because of what the checks found. Returns the changes,
    each with why; none if there is nothing left that the data support."""
    did, tried = [], set()
    by = {p['name']: p for p in parts}
    ends = {e for w in f.flows for k in ('departures', 'arrivals') for e in w[k]}

    def add(kind, what, why):
        if what not in fixes[kind]:
            fixes[kind].append(what)
            did.append({'kind': kind, 'what': what, 'why': why})
    # The file itself.
    if 'load' in by:
        for p in by['load']['problems']:
            if p['code'] == 'stand-too-small':
                add('drop_stands', p['stand'], p['text'])
    # A runway end that no stand has a way to, or from, is not for use.
    if 'reach' in by:
        lost = {}
        for p in by['reach']['problems']:
            if p['code'] in ('no-route-out', 'no-route-in'):
                lost.setdefault((p['end'], p['code']), set()).add(p['stand'])
        n = len(f.stands)
        whole = set()
        for (e, code), ss in lost.items():
            if len(ss) > .6 * n:
                whole.add((e, code))
                add('not_used', e, f'{len(ss)} of {n} stands have no way {"to" if code == "no-route-out" else "from"} runway {e}')
        for st, why in (by['reach'].get('data') or {}).get('limits', {}).items():
            add('spans', [st, by['reach']['data']['usable'][st]], why)
        for p in by['reach']['problems']:
            if (p.get('end'), p['code']) in whole or p['code'] == 'no-runway':
                continue
            again(fixes, add, p['stand'], p['text'], tried)
    if 'drive' in by:
        bad = {}
        for p in by['drive']['problems']:
            q = [p.get('at', [0, 0])[0], p.get('at', [0, 0])[1]]
            if p['code'] in ('turns-too-tight', 'slides', 'jumps'):
                if any(np.hypot(q[0] - x[0], q[1] - x[1]) < 60 for x in fixes['smoother']):
                    # It was smoothed before. Where it is the stand's own line,
                    # this aircraft is too large to turn in there.
                    size = (by.get('reach', {}).get('data') or {}).get('sizes', {})
                    less = [v for v in size.values() if v < size.get(p['type'], 0)]
                    if less and p['stand'] in f.stands and (not p.get('edge') or p['stand'] in p['edge']):
                        add('spans', [p['stand'], max(less) + 1], p['text'])
                else:
                    add('smoother', q, p['text'])
            elif p['code'] == 'off-pavement' and p['n'] >= 3:
                add('wider', q, f'{p["text"]} for {p["n"]} seconds')
            elif p['code'].startswith('stuck') or p['code'] in ('no-pushback', 'no-route-out', 'no-route-in', 'no-parking', 'ran-hold'):
                bad.setdefault(p['stand'], []).append(p)
        for st, ps in bad.items():
            again(fixes, add, st, ps[0]['text'], tried)
    if 'jam' in by:
        for p in by['jam']['problems']:
            if p['code'] == 'deadlock' and p.get('stand') in f.stands and len(f.stands) > 6:
                again(fixes, add, p['stand'], p['text'], tried)
    return did


def again(fixes, add, stand, why, tried):
    """Another way to a stand, and if two others did not do either, none. One
    step in each round, however much is wrong there: each has to be checked."""
    if stand in tried:
        return
    tried.add(stand)
    n = sum(x[0] == stand for x in fixes['other_way'])
    if n < 2:
        add('other_way', [stand, n + 1], why)
    else:
        add('drop_stands', stand, why)


def score(parts):
    return sum(p['failed'] for p in parts), sum(len(p['problems']) for p in parts)


def make(s, icao, fixes, say=print, rounds=6, base=None):
    """Builds, checks, repairs and checks again until it is right or nothing
    more can be done. Returns the field, the checks and the repairs."""
    say('Taxiways, runways and hold lines')
    base = base or network(s, say)
    program = checker()
    history, best = [], None
    with tempfile.TemporaryDirectory(prefix='airport-') as tmp:
        for k in range(rounds + 1):
            t = time.time()
            f = finish(base, s, fixes, os.path.join(tmp, 'work'), False)
            write(f, tmp)
            parts = check(program, tmp, icao, 'load,reach,drive,jam', '-seeds', 4)
            sc = score(parts)
            say(f'Check {k + 1}: ' + '; '.join(f'{p["name"]} {"ok" if p["ok"] else str(p["failed"]) + " of " + str(p["tried"]) + " failed"}' for p in parts) + f' ({time.time() - t:.0f} s)')
            if best is None or sc <= best[0]:
                best = (sc, f, parts, json.loads(json.dumps(fixes)))
            if k == rounds:
                break
            did = remedies(f, parts, fixes, tmp)
            if not did:
                break
            history.append({'round': k + 1, 'before': sc[0], 'repairs': did})
            say(f'  repairing: ' + ', '.join(f'{sum(d["kind"] == n for d in did)} {t}' for n, t in (('spans', 'stands for smaller aircraft only'), ('other_way', 'ways to stands'), ('drop_stands', 'stands left out'), ('wider', 'lines with more pavement'), ('smoother', 'curves smoothed'), ('not_used', 'runway ends not used')) if any(d['kind'] == n for d in did)))
        _, f, parts, fixes = best
        f = finish(base, s, fixes, os.path.join(tmp, 'work'))
        write(f, tmp)
        play = check(program, tmp, icao, 'play', '-minutes', 25)
        parts += play
        say('Playing every position: ' + play[0]['text'])
    return f, parts, fixes, history
