#!/usr/bin/env python3
"""Puts the ground lines of an airport where they are painted.

Reads a list of places along each taxiway, lane and stand line (see
resources/atc/sources/*_ground.txt), looks for the yellow line in the aerial
photograph next to them, and moves the line onto it. Writes
resources/atc/sources/*_survey.json, which cmd/atcimport takes in place of
what the airport diagram gave.

    python3 -I scripts/survey/trace.py kric <directory of photograph and paint map>

fetch.py makes that directory. Coordinates are feet east and north of the
airport reference point, as everywhere in the program.

The list has one thing to a line:
  node ID x,y          a place; it goes to where its lines cross
  fixed ID x,y         a place that stays exactly there (a stand, a hold line)
  runway ID name y     a place on a runway's centerline, at that y
  new ID kind [label]  a place the diagram's list does not have
  drop A B             takes a line of the diagram's list out
  add A B kind name    a line it does not have
  line A B x,y ...     the places it goes by; moved onto the paint
  lane A B x,y ...     the same, but drawn as given: there is no paint to follow
  straight A B         straight on: the paint there only shows the ways round the corners
"""
import json, math, os, sys
import numpy as np
from PIL import Image
from scipy.ndimage import map_coordinates, gaussian_filter1d, white_tophat

Image.MAX_IMAGE_PIXELS = None
STEP, REACH = 6.0, 14.0
SERVICE = 'https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer'
PHOTO = {a: {'id': 'naip', 'title': f'USDA NAIP orthophotograph {tile}, 0.6 m, by the USGS National Map', 'url': SERVICE, 'effective': day}
         for a, tile, day in (('kric', 'm_3707730_sw_18_060_20231013', '2023-10-13'), ('korf', 'm_3607607_sw_18_060_20231009', '2023-10-09'),
                              ('krdu', 'm_3507802_se_17_060_20220902', '2022-09-02'))}
FOOT = 60 * 6076.11549


def curve(p):
    """Goes through all of the places, round where they bend (centripetal Catmull-Rom)."""
    p = np.asarray(p, float)
    keep = np.r_[True, np.hypot(*np.diff(p, axis=0).T) > .5]
    p = p[keep]
    if len(p) < 3:
        return resample(p)
    q = np.vstack([2 * p[0] - p[1], p, 2 * p[-1] - p[-2]])
    out = [p[0]]
    for i in range(1, len(q) - 2):
        a, b, c, d = q[i - 1:i + 3]
        t = [0]
        for u, v in ((a, b), (b, c), (c, d)):
            t.append(t[-1] + max(1e-6, math.hypot(*(v - u))) ** .5)
        for x in np.linspace(t[1], t[2], max(2, int(math.hypot(*(c - b)) / 4)))[1:]:
            L = lambda P, Q, s, e: P * (e - x) / (e - s) + Q * (x - s) / (e - s)
            A1, A2, A3 = L(a, b, t[0], t[1]), L(b, c, t[1], t[2]), L(c, d, t[2], t[3])
            out.append(L(L(A1, A2, t[0], t[2]), L(A2, A3, t[1], t[3]), t[1], t[2]))
    return resample(np.array(out))


def resample(p):
    s = np.r_[0, np.cumsum(np.hypot(*np.diff(p, axis=0).T))]
    n = max(2, int(round(s[-1] / STEP)) + 1)
    x = np.linspace(0, s[-1], n)
    return np.c_[np.interp(x, s, p[:, 0]), np.interp(x, s, p[:, 1])]


def normals(p):
    t = np.gradient(p, axis=0)
    t = np.c_[gaussian_filter1d(t[:, 0], 2, mode='nearest'), gaussian_filter1d(t[:, 1], 2, mode='nearest')]
    t /= np.maximum(1e-9, np.hypot(*t.T))[:, None]
    return np.c_[-t[:, 1], t[:, 0]]


def thin(p, tol=.4):
    """Leaves out places that do not matter (Douglas-Peucker)."""
    if len(p) < 3:
        return p
    a, b = p[0], p[-1]
    d = b - a
    n = math.hypot(*d)
    off = np.abs(d[0] * (p[:, 1] - a[1]) - d[1] * (p[:, 0] - a[0])) / n if n > 1e-6 else np.hypot(*(p - a).T)
    i = int(off.argmax())
    if off[i] <= tol:
        return np.array([a, b])
    return np.vstack([thin(p[:i + 1], tol)[:-1], thin(p[i:], tol)])


class Paint:
    def __init__(self, at, airport):
        self.v = np.load(f'{at}/{airport}_t.npy') if os.path.exists(f'{at}/{airport}_t.npy') else self.thin(np.asarray(Image.open(f'{at}/{airport}_l.png')).astype(np.float32))
        self.at = json.load(open(f'{at}/{airport}.pos'))

    @staticmethod
    def thin(v):
        """Only what is narrow and brighter than both of its sides. The edge of
        the pavement is not a line."""
        disc = np.hypot(*np.mgrid[-3:4, -3:4]) <= 3.2
        return white_tophat(v, footprint=disc)

    def __call__(self, p):
        x = (p[..., 0] - self.at['x0']) / self.at['ft'] - .5
        y = (self.at['y1'] - p[..., 1]) / self.at['ft'] - .5
        return map_coordinates(self.v, [y.ravel(), x.ravel()], order=1, mode='nearest').reshape(x.shape)

    def pull(self, p, ends):
        """Moves a line onto the paint. ends: whether the two ends are to stay."""
        score = np.zeros(len(p))
        for reach in (REACH, REACH * .6, 6.0):
            n = normals(p)
            o = np.arange(-reach, reach + .1, 1.0)
            v = self(p[:, None, :] + o[None, :, None] * n[:, None, :])
            v = gaussian_filter1d(v, 1.5, axis=0, mode='nearest') * (1 - .35 * np.abs(o) / reach)
            i = v.argmax(1)
            w = np.clip(v.max(1) - np.median(v, 1) - 8, 0, 80)
            score = v.max(1) - np.median(v, 1)
            s = 5
            num, den = gaussian_filter1d(o[i] * w, s, mode='nearest'), gaussian_filter1d(w, s, mode='nearest')
            off = num / (den + 4)
            d = np.arange(len(p)) * STEP
            if ends[0]: off *= np.clip(d / 40, 0, 1)
            if ends[1]: off *= np.clip((d[-1] - d) / 40, 0, 1)
            p = p + off[:, None] * n
            k = lambda c: gaussian_filter1d(c, 1.5, mode='nearest')
            m = np.c_[k(p[:, 0]), k(p[:, 1])]
            p = resample(np.vstack([p[:1], m[1:-1], p[-1:]]))
        return p, score


def main(airport, at):
    root = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'resources', 'atc')
    src = os.path.join(root, 'sources', airport)
    f = json.load(open(os.path.join(root, 'facilities', airport + '.json')))
    chart = json.load(open(src + '_taxi_chart.json'))
    la, lo = f['ref_lat'], f['ref_lon']
    kx = FOOT * math.cos(math.radians(la))
    paint = Paint(at, airport)
    ends = {r['id']: [((e['lon'] - lo) * kx, (e['lat'] - la) * FOOT) for e in r['ends']] for r in f['runways']}
    kinds = {n['id']: n['kind'] for n in chart['nodes']}
    edges = {}
    for e in chart['edges']:
        edges[e['from'], e['to']] = {k: v for k, v in e.items() if k in ('from', 'to', 'kind', 'name', 'protects')}
    P, how, course, made, direct = {}, {}, {}, {}, set()
    xy = lambda s: tuple(float(v) for v in s.split(','))
    for row, l in enumerate(open(src + '_ground.txt'), 1):
        w = l.split('#')[0].split()
        if not w: continue
        c = w[0]
        try:
            if c in ('node', 'fixed'): P[w[1]], how[w[1]] = xy(w[2]), c
            elif c == 'runway':
                (x0, y0), (x1, y1) = ends[w[2]]
                y = float(w[3]); P[w[1]], how[w[1]] = (x0 + (y - y0) / (y1 - y0) * (x1 - x0), y), 'fixed'
                made.setdefault('runways', {}).setdefault(w[2], []).append((y, w[1])); kinds[w[1]] = 'runway'
            elif c == 'new': made.setdefault('nodes', []).append({'id': w[1], 'kind': w[2], 'label': ' '.join(w[3:])}); kinds[w[1]] = w[2]
            elif c == 'gone': kinds.pop(w[1])
            elif c == 'drop': edges.pop((w[1], w[2]))
            elif c == 'add': edges[w[1], w[2]] = {'from': w[1], 'to': w[2], 'kind': w[3], **({'name': w[4]} if len(w) > 4 and w[4] != '-' else {}), **({'protects': w[5].split('+')} if len(w) > 5 else {})}
            elif c in ('line', 'lane'):
                if (w[1], w[2]) not in edges: raise KeyError((w[1], w[2]))
                course[w[1], w[2]] = (c, [xy(v) for v in w[3:]])
            elif c in ('building', 'grass', 'paved', 'mark'): pass  # for pavement.py and marks.py
            elif c == 'straight': edges[w[1], w[2]]; direct.add((w[1], w[2]))
            else: raise ValueError(c)
        except (KeyError, ValueError, IndexError) as e:
            sys.exit(f'{airport}_ground.txt:{row}: {l.strip()}: {e!r}')
    for k in kinds:
        if k not in P: sys.exit('no place for ' + k)
    # the runway's own lines go from node to node
    edges = {k: e for k, e in edges.items() if e['kind'] != 'runway'}
    pts = lambda k: [P[k[0]]] + course.get(k, ('line', []))[1] + [P[k[1]]]
    traced = lambda k: course.get(k, ('line' if edges[k]['kind'] != 'ramp' else 'lane', 0))[0] == 'line'
    # Where the lines go if they are free at the junctions, and so where the junctions are.
    lines = {}
    for k in edges:
        c = curve(pts(k))
        lines[k] = paint.pull(c, (False, False))[0] if traced(k) else c
    moved = {}
    for n in P:
        if how[n] != 'node': continue
        A, B = np.eye(2) * .02, np.array(P[n]) * .02
        for k, l in lines.items():
            if n not in k or not traced(k): continue
            l = l if k[0] == n else l[::-1]
            m = normals(l[:8])[3]
            A += np.outer(m, m); B += np.outer(m, m) @ l[3]
        q = np.linalg.solve(A, B)
        d = math.dist(q, P[n])
        if d < 40: moved[n] = d; P[n] = tuple(q)
        else: print('left', n, 'where it was: its lines cross', round(d), 'ft away')
    # A place that a line goes straight through is on that line: a hold line,
    # a junction on an apron.
    for n in P:
        if kinds[n] in ('parking', 'runway'): continue
        arms = []
        for k in edges:
            if n in k and traced(k):
                l = curve(pts(k) if k[0] == n else pts(k)[::-1])
                if len(l) > 6: arms.append(l)
        best = None
        for i, a in enumerate(arms):
            for b in arms[i + 1:]:
                u, v = a[min(len(a) - 1, 20)] - a[min(len(a) - 1, 8) // 2], b[min(len(b) - 1, 20)] - b[min(len(b) - 1, 8) // 2]
                c = -(u @ v) / max(1e-9, np.hypot(*u) * np.hypot(*v))
                if c > .9 and (best is None or c > best[0]): best = (c, a, b)
        if best is None: continue
        a, b = best[1][5:25], best[2][5:25]  # without the place itself
        if len(a) < 5 or len(b) < 5: continue
        l, s = paint.pull(resample(np.vstack([a[::-1], b])), (False, False))
        i = int(np.hypot(*(l - P[n]).T).argmin())
        d = math.dist(l[i], P[n])
        if .5 < d < 28 and (s > 9).mean() > .6: moved[n] = d; P[n] = tuple(l[i])
    out, low = [], []
    for k, e in edges.items():
        c = curve(pts(k))
        if k in direct:
            pass
        elif traced(k):
            c, s = paint.pull(c, (True, True))
            seen = float((s > 9).mean())
            if seen < .6: low.append((round(seen, 2), *k))
            e['on_paint'] = round(seen, 2)
        e['course'] = [[round(float(x), 1), round(float(y), 1)] for x, y in thin(c)[1:-1]]
        out.append(e)
    rw = {}
    for r, l in made.get('runways', {}).items():
        l.sort(reverse=ends[r][0][1] > ends[r][1][1]); rw[r] = [n for _, n in l]
        for a, b in zip(rw[r], rw[r][1:]): out.append({'from': a, 'to': b, 'kind': 'runway', 'protects': [r]})
    res = {'schema_version': 1, 'facility': airport.upper(), 'unit': 'feet east and north of the airport reference point',
           'nodes': [{'id': n, 'kind': kinds[n], 'x': round(P[n][0], 1), 'y': round(P[n][1], 1)} for n in kinds],
           'labels': {n['id']: n['label'] for n in made.get('nodes', []) if n['label']},
           'runways': rw, 'edges': out}
    res['photograph'] = dict(PHOTO[airport], license='US Government work, public domain (17 USC 105)')
    old = src + '_survey.json'
    if os.path.exists(old):
        for k in ('pavement', 'buildings'):
            if k in (o := json.load(open(old))): res[k] = o[k]
    json.dump(res, open(old, 'w'), separators=(',', ':'))
    print(airport, len(res['nodes']), 'places', len(out), 'lines; little paint on', sorted(low))
    print('moved most', sorted(((round(v), k) for k, v in moved.items()), reverse=True)[:12])


main(*sys.argv[1:])
