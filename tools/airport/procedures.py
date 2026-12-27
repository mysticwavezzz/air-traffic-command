"""Who works the airport, on which frequency, and which airspace is around it.

Frequencies are the FAA's. Routes, procedures and control positions of the
approach control come from the simulator's own scenarios, if one has this
airport. Nothing is made up for an airport that has none: its radar position
is then not ready, and the report says so.
"""
import collections
import functools
import glob
import json
import math
import os
import re

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'resources')
WIND = ('north', 'northeast', 'east', 'southeast', 'south', 'southwest', 'west', 'northwest')


def vhf(rows, *uses):
    out = []
    for r in rows:
        u = r['FREQ_USE'].upper()
        try:
            v = float(r['FREQ'].split()[0].rstrip('RTX'))
        except ValueError:
            continue
        if 118 <= v < 137 and any(re.search(x, u) for x in uses):
            out.append((r.get('SECTORIZATION') or '', f'{v:.3f}'.rstrip('0').rstrip('.') if v != int(v) else f'{v:.1f}', r))
    # The one that is for everybody comes first.
    out.sort(key=lambda x: (bool(re.search('HELI|EMERG|MIL', x[0].upper())), bool(x[0]), x[1]))
    return out


def dotted(v):
    return v if '.' in v else v + '.0'


def positions(f):
    a, rows = f.airport, f.airport['frequencies']
    faa, t = a['faa'], a['tower']
    out, ready = [], {}
    call = (t or {}).get('TWR_CALL', '').title()
    own = [r for r in rows if r['FACILITY_TYPE'] in ('ATCT', 'ATCT-A/C', 'ATCT-RAPCON', 'ATCT-RATCF', 'ATCT-TRACON', 'NON-ATCT') or r['FACILITY'] == faa]
    if not t or not call:
        f.note('no-tower', 'major', 'The FAA lists no control tower here. There is no delivery, ground or tower position to play.')
        for k in ('delivery', 'ground', 'tower'):
            ready[k] = 'none: the airport has no control tower'
    else:
        for kind, id, name, uses in (('delivery', 'DEL', 'Clearance', (r'^CD',)), ('ground', 'GND', 'Ground', (r'^GND',)), ('tower', 'TWR', 'Tower', (r'^LCL',))):
            v = vhf(own, *uses)
            if not v:
                if kind == 'delivery':
                    f.note('no-delivery', 'info', 'The FAA lists no frequency for clearance delivery: ground gives the clearances here.')
                    ready[kind] = 'none: ground gives clearances'
                else:
                    f.note('no-frequency', 'major', f'The FAA\'s data have no frequency for {name.lower()}.')
                    ready[kind] = 'none: no frequency is published'
                continue
            out.append({'id': f'{faa}_{id}', 'kind': kind, 'radio_name': f'{call} {name}', 'frequency': dotted(v[0][1]), 'frequency_verified': True})
            more = sorted({dotted(x[1]) + (f' ({x[0].lower()})' if x[0] else '') for x in v[1:]})
            if more:
                f.note('more-frequencies', 'info', f'{name} also has {", ".join(more)}. The game has one position for each kind.')
        hours = t.get('TWR_HRS', '')
        if hours and hours != '24':
            f.note('tower-hours', 'info', f'The real tower is open {hours} local time; the game has it open always.')
    return out, ready


@functools.lru_cache(1)
def scenarios(icao):
    """The simulator's scenarios in which the airport has departures and
    arrivals, with how much of each is about it."""
    out = []
    for p in sorted(glob.glob(os.path.join(ROOT, 'scenarios', '*.json'))):
        try:
            text = open(p, encoding='utf8').read()
            if f'"{icao}"' not in text:
                continue
            d = json.loads(text)
        except ValueError:
            continue
        if not d.get('tracon') or icao not in d.get('airports', {}):
            continue
        for name, s in d['scenarios'].items():
            share = lambda k: ([r for r in s.get(k) or [] if r['airport'] == icao], len(s.get(k) or []))
            (dep, nd), (arr, na) = share('departure_runways'), share('arrival_runways')
            base = lambda r: r['runway'].split('.')[0]
            if not dep or not arr or not any(icao in v for v in (s.get('inbound_rates') or {}).values()):
                continue  # some are for training one thing, and nobody arrives
            out.append({'file': os.path.basename(p), 'tracon': d['tracon'], 'name': name, 'departures': sorted({base(r) for r in dep}), 'arrivals': sorted({base(r) for r in arr}),
                        'share': (len(dep) + len(arr)) / max(1, nd + na), 'rate': sum(r.get('rate') or 0 for r in dep), 'final': 'final' in name.lower() or name.startswith('FV '), 'data': d})
    return out


def compass(f, ends):
    x = y = 0.
    for r in f.airport['runways']:
        for i, e in enumerate(r['ends']):
            if e['id'] in ends:
                g = next(q for q in f.runways if q.id == r['id'])
                u = g.u if i == 0 else -g.u
                x, y = x + u[0], y + u[1]
    return WIND[round((math.degrees(math.atan2(x, y)) % 360) / 45) % 8]


def airspace(f, nasr):
    """The approach control, the ways to use the runways and what follows."""
    a, t = f.airport, f.airport['tower'] or {}
    icao, ends = a['icao'], {e['id'] for r in f.airport['runways'] for e in r['ends']}
    have = {q.id for q in f.runways}
    usable = {e['id'] for r in f.airport['runways'] if r['id'] in have for e in r['ends']}
    all_ = scenarios(icao)
    seen = all_ and [s for s in all_ if set(s['departures']) | set(s['arrivals']) <= ends]
    if all_ and not seen:
        f.note('old-scenario', 'major', 'The simulator\'s scenarios use runway numbers that the airport does not have any more.')
    s_ = [s for s in seen or [] if not s['final']] or seen or []
    if not s_:
        f.note('no-airspace', 'major', f'The simulator has no scenario with departures and arrivals at {icao}. Approach and departure control, and traffic from the real routes, need one.',
               fix='A scenario with this airport has to be written from published procedures. That is work for a person or a larger model.')
        return None, flows(f, usable), dict(approach='none: no airspace data for this airport', center='none: no airspace data')
    # The approach control that the FAA says serves it, then what is most about it.
    want = t.get('APCH_P_PROVIDER', '')
    groups = collections.defaultdict(list)
    for s in s_:
        groups[s['tracon'], s['file']].append(s)
    key = max(groups, key=lambda k: (k[0] == want or k[0] == a['faa'], max(s['share'] for s in groups[k]), len(groups[k]), k))
    if key[0] != want and key[0] != a['faa']:
        f.note('other-tracon', 'minor', f'The FAA has {want or "nobody"} as the approach control; the simulator has the airport in {key[0]}.')
    g = groups[key]
    # One for each way to use the runways, the most typical first, and not the
    # same runway from both ends in one of them.
    night = lambda s: bool(re.search(r'\b(mid|mids|mid-shift|midnight|night)\b', s['name'], re.I))
    g.sort(key=lambda s: (night(s), -round(s['share'], 1), -len(set(s['departures']) | set(s['arrivals'])), -s['rate'], s['name']))
    default = g[0]['data'].get('default_scenario')
    if g[0]['share'] < .75:
        # It is one of several airports there. Those named after it come first.
        g.sort(key=lambda s: (icao not in s['name'], s['name'] != default))
    pairs = [{e['id'] for e in r['ends']} for r in f.airport['runways']]
    both = lambda s: any(p <= set(s['departures']) | set(s['arrivals']) for p in pairs)
    g.sort(key=both)
    pick, fl, used = [], [], set()
    for s in g:
        dep, arr = [r for r in s['departures'] if r in usable], [r for r in s['arrivals'] if r in usable]
        if not dep or not arr or (tuple(dep), tuple(arr)) in used or len(pick) >= 4:
            continue
        mine = set(dep) | set(arr)
        if fl and both(s):
            continue  # it stands for several ways at once
        if any(mine <= set(x['departures']) | set(x['arrivals']) for x in fl):
            continue
        used.add((tuple(dep), tuple(arr)))
        pick.append(s['name'])
        id = compass(f, mine)
        n = 1
        while any(x['id'] == id + (str(n) if n > 1 else '') for x in fl):
            n += 1
        fl.append({'id': id + (str(n) if n > 1 else ''), 'departures': dep, 'arrivals': arr})
    if not fl:
        f.note('no-airspace', 'major', 'None of the simulator\'s scenarios uses a runway that is in the ground map.')
        return None, flows(f, usable), dict(approach='none: no scenario fits the ground map', center='none')
    data = g[0]['data']
    # Whom departures go to: the center sector that gives this airport its arrivals.
    c = collections.Counter()
    for v in data['inbound_flows'].values():
        for x in v.get('arrivals') or []:
            if icao in json.dumps([x.get('airlines', {}), x.get('runway_waypoints', {}), x.get('airports', [])]):
                k = str(x.get('initial_controller', ''))
                if k and k[0].isalpha():
                    c[k] += 1
    if not c:
        for v in data['inbound_flows'].values():
            for x in v.get('arrivals') or []:
                k = str(x.get('initial_controller', ''))
                if k and k[0].isalpha():
                    c[k] += 1
    next_ = min(c, key=lambda k: (-c[k], k)) if c else ''
    if not next_:
        f.note('no-center-sector', 'major', 'No center sector next to the approach control is known, so departures cannot be handed off.')
    else:
        f.note('next-sector', 'minor', f'Departures are handed to {next_}, the center sector that most of the arrivals come from. The real sector depends on the route.')
    tw = next((p for p in f.positions if p['kind'] == 'tower'), None)
    out = {'tracon': key[0], 'scenarios': pick, 'airport': icao, 'center': a['center_name'] + ' Center', 'next': {'': next_}, 'vfr': 1, 'alternates': alternates(a, nasr)}
    if tw:
        out['tower'] = f'{tw["radio_name"]} {tw["frequency"]}'
    f.source = {'scenario': key[1], 'share': round(g[0]['share'], 2)}
    # Radar and center positions.
    call = (t.get('PRIMARY_APCH_RADIO_CALL') or key[0]).title()
    v = vhf(a['frequencies'], r'APCH/P', r'APCH', r'DEP/P')
    f.positions.append({'id': f'{a["faa"]}_APP', 'kind': 'approach', 'radio_name': f'{call} Approach', 'frequency': dotted(v[0][1]) if v else '', 'frequency_verified': bool(v)})
    f.positions.append({'id': 'CTR', 'kind': 'center', 'radio_name': a['center_name'] + ' Center', 'frequency': '', 'frequency_verified': False})
    return out, fl, {}


def flows(f, usable):
    """Without a scenario: each direction of the longest runways."""
    r = max((r for r in f.runways), key=lambda r: r.length, default=None)
    if r is None:
        return []
    out = []
    for i in (0, 1):
        e = [q.data['ends'][i if (q.u @ r.u) > 0 else 1 - i]['id'] for q in f.runways if abs(q.u @ r.u) > .97]
        e = [x for x in e if x in usable]
        out.append({'id': compass(f, e), 'departures': e, 'arrivals': e})
    f.note('flows-from-geometry', 'minor', 'How the runways are used follows from their directions only; no source for the real use was found.')
    return out


def dependencies(f):
    from shapely.geometry import LineString
    out = []
    for i, a in enumerate(f.runways):
        for b in f.runways[i + 1:]:
            x, y = LineString([a.a, a.b]), LineString([b.a, b.b])
            if x.intersects(y):
                out.append({'runways': [a.id, b.id], 'reason': 'They cross.'})
            elif x.distance(y) < 700 and abs(a.u @ b.u) < .97:
                out.append({'runways': [a.id, b.id], 'reason': f'They come within {x.distance(y):.0f} ft of each other and are not parallel.'})
            elif x.distance(y) < 2500 and abs(a.u @ b.u) >= .97 and x.distance(y) < 700:
                out.append({'runways': [a.id, b.id], 'reason': f'They are parallel and {x.distance(y):.0f} ft apart, less than what independent use needs.'})
    return out


def alternates(a, nasr):
    long = {r['SITE_NO'] for r in nasr.rows('APT', 'APT_RWY') if r['RWY_LEN'].isdigit() and int(r['RWY_LEN']) >= 7500 and int(r['RWY_WIDTH'] or 0) >= 150}
    out = []
    for r in nasr.rows('APT', 'APT_BASE'):
        if r['SITE_NO'] in long and r['ICAO_ID'] and r['FAR_139_TYPE_CODE'][:3] in ('I C', 'I D', 'I E') and r['TWR_TYPE_CODE'].startswith('ATCT'):
            dy, dx = (float(r['LAT_DECIMAL']) - a['lat']) * 60, (float(r['LONG_DECIMAL']) - a['lon']) * 60 * math.cos(math.radians(a['lat']))
            d = math.hypot(dx, dy)
            if 25 < d < 250:
                out.append((d, r['ICAO_ID']))
    return [i for _, i in sorted(out)[:4]]
