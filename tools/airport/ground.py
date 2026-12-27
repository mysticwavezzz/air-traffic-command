"""The pavement, the curves at the junctions and the lines along the edges,
and the file that the game reads."""
import json
import math
import os
import re
import subprocess
import sys

import numpy as np
from PIL import Image, ImageDraw
from scipy import ndimage as nd
from shapely import STRtree
from shapely.geometry import LineString

from . import paint as P
from .field import turned, tangent

SURVEY = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'scripts', 'survey')


def mask(photo, items, width=None):
    """Lines or outlines as a map of ones."""
    h, w = photo.rgb.shape[:2]
    im = Image.new('L', (w, h), 0)
    d = ImageDraw.Draw(im)
    for p in items:
        q = [tuple(v) for v in photo.px(np.asarray(p, float)) + .5]
        if width:
            d.line(q, fill=1, width=max(1, int(width / photo.FT)), joint='curve')
        elif len(q) > 2:
            d.polygon(q, fill=1)
    return np.asarray(im) > 0


def distance(m, step=3):
    """How far each place is from the nearest one in m, in pixels. To within a
    few feet, which is enough here, and many times faster than exactly."""
    h, w = m.shape
    H, W = -(-h // step), -(-w // step)
    small = np.zeros((H * step, W * step), bool)
    small[:h, :w] = m
    small = small.reshape(H, step, W, step).any((1, 3))
    if not small.any():
        return np.full((h, w), 1e6, np.float32)
    d = nd.distance_transform_edt(~small).astype(np.float32) * step
    return d.repeat(step, 0).repeat(step, 1)[:h, :w]


def first(f, core):
    """What does not change while an airport is worked on: what looks like
    pavement, the aprons and the buildings. Worked out once for the photograph."""
    ph, ft = f.photo, f.photo.FT
    # The colour of the photograph never changes: it is filtered once.
    if getattr(ph, 'colour', None) is None:
        im = ph.rgb.astype(np.float32)
        r, g, b = [nd.gaussian_filter(im[..., i], 1.) for i in range(3)]
        top = np.maximum(r, g)
        ph.colour = ((top - b) / (np.maximum(top, b) + 1), (r + g + b) / 3, (g - r) / (g + r + 1), b)
    sat, lum, green, _ = ph.colour
    apron = np.zeros_like(core)
    for a in f.aprons:
        for g_ in getattr(a, 'geoms', [a]):
            apron |= mask(ph, [np.array(g_.exterior.coords)])
    near = distance(core | apron) * ft
    outlines = []
    for b_ in f.buildings:
        for g_ in getattr(b_['g'], 'geoms', [b_['g']]):
            c = np.array(g_.simplify(2).exterior.coords)
            q = ph.px(c).round().astype(int)
            ok = (q[:, 0] >= 0) & (q[:, 1] >= 0) & (q[:, 0] < core.shape[1]) & (q[:, 1] < core.shape[0])
            if ok.any() and near[q[ok, 1], q[ok, 0]].min() < 700:
                outlines.append(c[:-1])
    walls = mask(ph, outlines)
    # What the runway and the taxiways look like is what pavement looks like here.
    known = nd.binary_erosion(core, iterations=8) & ~ph_none(ph)
    if known.sum() < 500:
        known = core
    most, low = np.percentile(sat[known], 92), np.percentile(lum[known], 2)
    leaf = np.percentile(green[known], 97)
    look = {'saturation': round(float(np.clip(most, .07, .2)), 3), 'dark': round(float(low), 1)}
    grey = (sat < np.clip(most, .07, .2)) & (lum > low * .8) & (green < leaf + .02)
    grey = nd.binary_closing(grey, iterations=3)
    # Narrow things are roads.
    r_ = max(1, round(7.5 / ft))
    half = grey[::2, ::2]
    half = nd.distance_transform_edt(half) > r_
    half = nd.distance_transform_edt(~half) <= r_
    grey &= half.repeat(2, 0).repeat(2, 1)[:grey.shape[0], :grey.shape[1]]
    # What the FAA draws as pavement is pavement, whatever colour it has.
    chart = getattr(f, 'chart', None)
    ph.once = {'chart': np.zeros_like(core) if chart is None else chart, 'charted': chart is not None, 'grey': grey, 'walls': walls, 'outlines': outlines, 'look': look, 'apron': near_apron(apron, ft)}
    return ph.once


def near_apron(apron, ft):
    return distance(apron) * ft < 90 if apron.any() else apron


def pavement(f):
    """The outlines of what is paved: grey on the photograph, and near a line
    or on an apron of the map."""
    from skimage import measure
    ph, ft = f.photo, f.photo.FT
    lines = [e.p for e in f.E if e.kind != 'runway']
    core = mask(ph, lines, 56)
    if getattr(f, 'widen', None):
        core |= mask(ph, [e.p for e in f.widen], 92)
    for r_ in f.runways:
        w = r_.width / 2
        core |= mask(ph, [[r_.on(-20) + r_.n * w, r_.on(r_.length + 20) + r_.n * w, r_.on(r_.length + 20) - r_.n * w, r_.on(-20) - r_.n * w]])
    once = getattr(ph, 'once', None) or first(f, core)
    grey, walls, f.walls, f.grey = once['grey'], once['walls'], once['outlines'], once['look']
    close = once['apron'] | mask(ph, lines, 56 + 180)
    for r_ in f.runways:
        w = r_.width / 2 + 90
        close |= mask(ph, [[r_.on(-110) + r_.n * w, r_.on(r_.length + 110) + r_.n * w, r_.on(r_.length + 110) - r_.n * w, r_.on(-110) - r_.n * w]])
    if once['charted']:
        # The FAA's outline, which is clean, and what the photograph adds to it
        # on the aprons, where the diagram shows little. It is a small drawing: it
        # is known to some feet.
        far = distance(once['chart']) * ft
        # Beside it, only whole pieces of pavement count, as in the corners of a
        # junction: the colour alone would give it a ragged edge.
        n = max(1, round(10 / ft))
        disc = np.hypot(*np.mgrid[-n:n + 1, -n:n + 1]) <= n + .3
        ok = (far < 9) | grey & once['apron'] | core
        ok |= nd.binary_opening((grey & (far < 40)) | ok, disc)
    else:
        ok = grey & close | core
    ok &= ~walls
    lab = measure.label(ok, connectivity=1)
    keep = np.unique(lab[core & ok])
    ok = np.isin(lab, keep[keep > 0])
    ok = ~nd.binary_opening(~ok, iterations=4)
    hole = measure.label(~ok, connectivity=1)
    n = np.bincount(hole.ravel())
    n[0] = 0
    ok |= (hole > 0) & (n[hole] < 3000 / ft / ft) & ~walls
    f.paved = ok
    soft = nd.gaussian_filter(np.pad(ok, 1).astype(np.float32), 2.)
    rings = []
    for c in measure.find_contours(soft, .5):
        c = measure.approximate_polygon(c, 1.6)[:-1] - 1
        if len(c) < 3:
            continue
        x, y = ph.x0 + (c[:, 1] + .5) * ft, ph.y1 - (c[:, 0] + .5) * ft
        area = abs(np.dot(x, np.roll(y, 1)) - np.dot(y, np.roll(x, 1))) / 2
        if area > 2500:
            rings.append((area, np.c_[x, y]))
    rings.sort(key=lambda v: -v[0])
    f.pavement = [r for _, r in rings]


def ph_none(photo):
    return photo.rgb.sum(2) == 0


def names(f):
    """Gives the places names that say what they are."""
    at = f.by_node()
    new, used = {}, set(f.stands)
    def take(want):
        k, n = want, 1
        while k in used:
            n += 1
            k = f'{want}_{n}'
        used.add(k)
        return k
    order = sorted(f.V, key=lambda n: (round(-f.V[n][1]), round(f.V[n][0])))
    ends = {}
    for r in f.runways:
        for i, n in enumerate(r.nodes):
            ends[n] = f'R{r.data["ends"][0]["id"]}_{i + 1}'
    for n in order:
        k = f.kind[n]
        if k == 'parking':
            new[n] = n
        elif k == 'runway':
            new[n] = take(ends[n])
        elif k == 'hold':
            e = [e.name for e in at[n] if e.kind == 'protected' and e.name] + [e.name for e in at[n] if e.name]
            new[n] = take('H_' + (e[0] if e else 'X'))
        else:
            e = sorted({e.name for e in at[n] if e.name})
            new[n] = take('_'.join(e[:2]) if len(e) > 1 else (e[0] if e else 'RAMP') + '_J')
    f.V = {new[n]: f.V[n] for n in order}
    f.kind = {new[n]: k for n, k in f.kind.items()}
    f.hold = {new[n]: v for n, v in f.hold.items() if n in new}
    for e in f.E:
        e.a, e.b = new[e.a], new[e.b]
    for r in f.runways:
        r.nodes = [new[n] for n in r.nodes]


def curves(f, work, marks=True):
    """Runs the surveying programs that the other airports were made with. The
    marks that no aircraft goes by can wait for the last time."""
    a = f.airport['icao'].lower()
    os.makedirs(work, exist_ok=True)
    one = lambda p: [[round(float(x), 1), round(float(y), 1)] for x, y in p]
    s = {'nodes': [{'id': n, 'x': round(float(p[0]), 1), 'y': round(float(p[1]), 1), 'kind': f.kind[n]} for n, p in f.V.items()],
         'edges': [{'from': e.a, 'to': e.b, 'kind': e.kind, 'course': one(e.p[1:-1])} for e in f.E],
         'pavement': [one(r) for r in f.pavement], 'buildings': [one(r) for r in f.walls]}
    for name, v in ((a + '_survey.json', s), (a + '.pos', {'x0': f.photo.x0, 'y1': f.photo.y1, 'ft': f.photo.FT})):
        with open(os.path.join(work, name), 'w') as h:
            json.dump(v, h)
    if not os.path.exists(os.path.join(work, a + '_t.npy')):
        np.save(os.path.join(work, a + '_t.npy'), f.paint.line.astype(np.float32))
    log = ''
    for script in ('turns.py', 'marks.py') if marks else ('turns.py',):
        r = subprocess.run([sys.executable, '-I', os.path.join(SURVEY, script), a, work], env={**os.environ, 'ATC_SURVEY': work}, capture_output=True, text=True)
        log += r.stdout[-600:]
        if r.returncode:
            f.note('survey-failed', 'major', f'{script} stopped: {r.stderr.strip().splitlines()[-1] if r.stderr else "no reason given"}')
    s = json.load(open(os.path.join(work, a + '_survey.json')))
    # Where the map has a curve of its own from one line onto the other,
    # nobody takes the corner.
    at = f.by_node()
    by = {}
    for e in f.E:
        by[e.a, e.b] = by[e.b, e.a] = e
    f.turns = []
    lines = [e for e in f.E if e.kind != 'runway' and e.a not in f.stands and e.b not in f.stands]
    tree = STRtree([LineString(e.p) for e in lines])
    for frm, n, to, feet, seen in s.get('turns', []):
        x, y = by.get((frm, n)), by.get((n, to))
        if x is None or y is None:
            continue
        # The curve, and whether the map has a line where it goes.
        a, ea = ahead(at, by, n, frm, feet + 10)
        b, eb = ahead(at, by, n, to, feet + 10)
        c = bend(a, b, feet)
        off = np.minimum(away(c, a), away(c, b))
        if turned(-tangent(a, False, 20.), tangent(b, False, 20.)) < 40 and off.max() > 6:
            # Two lines that part at a small angle need no other line between them.
            feet, seen = max(20, round(feet * 6 / off.max())), min(seen, .4)
        free = c[off > 8]
        own = by.get((frm, to)) is not None
        if len(free) > 1:
            q = P.resample(free, 6.)
            others = [lines[i].p for i in tree.query(LineString(q).buffer(26)) if id(lines[i]) not in ea | eb]
            own = own or bool(others) and (np.min([away(q, o) for o in others], 0) < 24).mean() > .6
        if own and seen < .6:
            continue
        if own:
            seen = min(seen, .4)  # the paint is that of the other line
        f.turns.append([frm, n, to, feet, seen])
    f.bare = {(e['from'], e['to']): e['bare'] for e in s['edges'] if e.get('bare')}
    f.marks = s.get('markings', [])
    return log


def ahead(at, by, n, m, most):
    """The line from a place towards another and straight on from there, as
    turns.py follows it, and the edges it is made of."""
    e = by[n, m]
    p, used = e.way(n), {id(e)}
    while P.length(p) < most:
        u = -tangent(p, True, 5.)
        g = next((g for g in at[m] if id(g) not in used and turned(u, tangent(g.way(m), False, 5.)) < 10), None)
        if g is None:
            break
        used.add(id(g))
        p, m = np.vstack([p, g.way(m)[1:]]), g.other(m)
    return p, used


def bend(a, b, s):
    """The curve of turns.py."""
    p, q = P.at(a, np.array([s]))[0], P.at(b, np.array([s]))[0]
    u, v = p - P.at(a, np.array([s - 4.]))[0], q - P.at(b, np.array([s - 4.]))[0]
    u, v = -u / max(1e-9, np.hypot(*u)), v / max(1e-9, np.hypot(*v))
    t, w = math.acos(np.clip(u @ v, -1, 1)), float(np.hypot(*(q - p)))
    r = w / 3 if t < .02 else min(4 / 3 * math.tan(t / 4) * w / 2 / math.sin(min(t, 3.12) / 2), w)
    k = np.linspace(0, 1, 24)[:, None]
    return (1 - k) ** 3 * p + 3 * (1 - k) ** 2 * k * (p + u * r) + 3 * (1 - k) * k ** 2 * (q - v * r) + k ** 3 * q


def away(q, p):
    """How far places are from a line."""
    a, d = p[:-1], np.diff(p, axis=0)
    t = np.clip(((q[:, None] - a) * d).sum(2) / np.maximum((d * d).sum(1), 1e-9), 0, 1)
    return np.hypot(*np.moveaxis(q[:, None] - (a + t[..., None] * d), 2, 0)).min(1)


def labels(names, lines):
    """Where the FAA's diagram prints the names of taxiways that there is a line
    for. A P beside the end of a runway is the sign for its lights and no
    taxiway P: only what stands by its own taxiway counts."""
    from .field import nearest
    return [(w, p) for w, p in names if min((nearest(l, p)[0] for n, l in lines if n == w), default=999) < 120]


def export(f, sources, positions, airspace, flows, dependencies):
    a = f.airport
    ll = f.back
    out = {}
    if airspace:
        out['airspace'] = airspace
    out.update({
        'schema_version': 1, 'id': a['icao'], 'name': a['name'], 'fictional': False,
        'notice': 'SIMULATION ONLY. NOT FOR NAVIGATION. Made by the airport registration tool from FAA data, OpenStreetMap lines and an aerial photograph. Not checked by a person. See the registration report for what is estimated.',
        'sources': sources, 'ref_lat': a['lat'], 'ref_lon': a['lon'], 'elevation_ft': a['elevation'], 'magnetic_variation_west': a['variation_west'],
        'nodes': [], 'edges': [], 'runways': [], 'positions': positions})
    for n, p in f.V.items():
        q = ll(p)
        v = {'id': n, 'kind': f.kind[n], 'lat': q[0], 'lon': q[1]}
        if n in f.stands:
            v['label'], v['area'] = f.stands[n]['label'], f.stands[n]['area']
            if f.stands[n].get('span'):
                v['span'] = f.stands[n]['span']
        out['nodes'].append(v)
    for e in f.E:
        v = {'from': e.a, 'to': e.b, 'kind': e.kind}
        if e.name:
            v['name'] = e.name
        if e.protects:
            v['protects'] = e.protects
        if len(e.p) > 2:
            v['via'] = [ll(p) for p in e.p[1:-1]]
        if e.kind != 'runway':
            v['seen'] = round(max(.01, float(e.seen)), 2)
        if (e.a, e.b) in f.bare:
            v['bare'] = f.bare[e.a, e.b]
        out['edges'].append(v)
    for r in f.runways:
        d = r.data
        ends = []
        for i, x in enumerate(d['ends']):
            h = math.degrees(math.atan2(*(r.u if i == 0 else -r.u))) % 360
            ends.append({'id': x['id'], 'node': r.nodes[0 if i == 0 else -1], 'true_heading': x['heading'] if x['heading'] is not None else round(h, 1), 'lat': x['lat'], 'lon': x['lon'], 'elevation_ft': x['elev']})
        out['runways'].append({'id': r.id, 'length_ft': d['length_ft'], 'width_ft': d['width_ft'], 'ends': ends, 'nodes': r.nodes})
    if dependencies:
        out['runway_dependencies'] = dependencies
    out['flows'] = flows
    out['labels'] = [{'name': w, 'at': ll(p)} for w, p in labels(getattr(f.diagram, 'names', []), [(e.name, e.p) for e in f.E if e.name and e.kind != 'runway'])]
    out['pavement'] = [[ll(p) for p in r] for r in f.pavement]
    out['buildings'] = [[ll(p) for p in r] for r in f.walls]
    out['turns'] = [{'from': x, 'at': n, 'to': y, 'feet': ft, 'seen': seen} for x, n, y, ft, seen in f.turns]
    out['painted'] = [{'purpose': m['purpose'], 'basis': 'surveyed', 'places': [ll(p) for p in m['line']]} for m in f.marks]
    return out
