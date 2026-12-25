#!/usr/bin/env python3
"""Draws the taxi lines of a digitized airport diagram onto its pavement.

Reads the outlines of pavement and buildings out of the FAA diagram, moves the
junctions and hold points to the middle of the taxiways, bends every taxi line
so that it follows the pavement, and writes all of that back into the chart
file that cmd/atcimport reads. It reports what it could not keep on pavement.

  pdftocairo -svg 05999AD.PDF chart.svg
  python3 scripts/chart_shapes.py chart.svg resources/atc/sources/kric_taxi_chart.json

Needs numpy, scipy, scikit-image, pillow and shapely. A line that has "lead" places in
the chart file (the way to a stand) keeps those and is not moved; one that
has "by" places goes by them, where two taxiways share one wide piece.
"""
import json, math, re, sys
import numpy as np
from scipy import ndimage
from skimage.graph import MCP_Geometric
from skimage.morphology import skeletonize
from PIL import Image, ImageDraw
from shapely.geometry import LineString, Point, Polygon
from shapely.ops import unary_union

FT = 13.27          # feet per chart pixel (170 dpi); each chart has its own
Z = 4               # raster cells per chart pixel
PDF = 170 / 72


def outlines(d):
    """The rings of an SVG path, and whether it has curves."""
    out, cur, curved, cmd, i = [], [], False, '', 0
    t = re.findall(r'[MLCZ]|-?\d+\.?\d*(?:e-?\d+)?', d)
    while i < len(t):
        if t[i] in 'MLCZ':
            cmd = t[i]; i += 1
        if cmd in 'ZM':
            if len(cur) > 2: out.append(cur)
            cur = []
            if cmd == 'Z': continue
            cmd = 'L'
        if cmd == 'L':
            cur.append((float(t[i]), float(t[i + 1]))); i += 2
        else:
            curved = True
            a = cur[-1]; b, c, e = [(float(t[i + 2 * k]), float(t[i + 2 * k + 1])) for k in range(3)]; i += 6
            for q in (.25, .5, .75, 1):
                cur.append(tuple((1-q)**3*a[k] + 3*(1-q)**2*q*b[k] + 3*(1-q)*q*q*c[k] + q**3*e[k] for k in (0, 1)))
    if len(cur) > 2: out.append(cur)
    return out, curved


def shapes(svg):
    s = open(svg).read(); s = s[s.index('</defs>'):]
    grey, black = [], []
    for m in re.finditer(r'<path\b([^>]*)>', s):
        a = m[1]; f = re.search(r'fill="([^"]*)"', a)
        if not f or f[1] == 'none': continue
        tr = re.search(r'transform="matrix\(([^)]*)\)"', a)
        M = [float(x) for x in tr[1].split(',')] if tr else [1, 0, 0, 1, 0, 0]
        rings, curved = outlines(re.search(r' d="([^"]*)"', a)[1])
        P = None
        for r in rings:
            q = Polygon([((M[0]*x + M[2]*y + M[4])*PDF, (M[1]*x + M[3]*y + M[5])*PDF) for x, y in r]).buffer(0)
            P = q if P is None else P.symmetric_difference(q)
        if P is None or P.is_empty: continue
        if '81.1' in f[1]: grey.append(P)
        elif f[1].startswith('rgb(0%'): black.append((P, curved))
    # The diagram is made of many pieces with hairlines between them.
    return unary_union([p.buffer(.15) for p in grey]).buffer(-.13), black, grey


def main(svg, chartfile, *debug):
    global FT
    c = json.load(open(chartfile))
    (v0, lat0), (v1, lat1) = c['calibration']['y']; FT = abs((lat1 - lat0) / (v1 - v0)) * 60 * 6076.115
    paved, black, grey = shapes(svg)
    if 'aprons' in c: paved = paved.buffer(.5).buffer(-.5)
    # Runway ends are published; where the diagram shows them is near enough.
    cal = lambda q, v: q[0][0] + (v - q[0][1]) * (q[1][0] - q[0][0]) / (q[1][1] - q[0][1])
    fac = json.load(open(chartfile.replace('/sources/', '/facilities/').replace('_taxi_chart', '')))
    ends = {}
    for r in fac['runways']:
        ends[r['id']] = [(cal(c['calibration']['x'], e['lon']), cal(c['calibration']['y'], e['lat'])) for e in r['ends']]
    lines = [LineString(v) for v in ends.values()]
    runways = unary_union([p for p, _ in black if any(p.intersection(l).length > .8 * l.length for l in lines)])
    want = c['building_at']
    buildings = []
    for x, y in want:
        hit = [p for p, _ in black if not p.intersects(runways) and p.buffer(2).contains(Point(x, y))]
        assert hit, f'no building at {x},{y}'
        buildings.append(max(hit, key=lambda p: p.area))
    built = unary_union(buildings)
    nodes = {n['id']: n for n in c['nodes']}

    x0, y0, x1, y1 = [int(v) for v in unary_union([paved, runways]).bounds]; x0 -= 4; y0 -= 4; x1 += 4; y1 += 4
    shape = ((y1 - y0) * Z, (x1 - x0) * Z)
    def raster(g):
        im = Image.new('1', shape[::-1]); d = ImageDraw.Draw(im)
        for p in getattr(g, 'geoms', [g]):
            for r, v in [(p.exterior, 1)] + [(q, 0) for q in p.interiors]:
                d.polygon([((x - x0) * Z, (y - y0) * Z) for x, y in r.coords], fill=v)
        return np.array(im)
    rw, bd = raster(runways.buffer(.4)), raster(built)
    ground = (raster(paved) | rw) & ~bd
    # The aprons are pieces of their own in the diagram, so that the middle of
    # a taxiway beside one can be told.
    # Where they are not, the chart file says where the apron ends.
    aprons = unary_union([p for x, y in c.get('apron_at', []) for p in grey if p.contains(Point(x, y))] + [Polygon(v) for v in c.get('aprons', [])])
    lanes = ground & ~raster(aprons.buffer(.1))
    clear = ndimage.distance_transform_edt(ground) / Z * FT
    lane = ndimage.distance_transform_edt(lanes) / Z * FT
    if len(debug): Image.fromarray((ground * 90 + lanes * 160).astype('uint8')).save(debug[0])
    ridge = skeletonize(ndimage.binary_opening(lanes, iterations=3)) & ~rw
    rij = np.argwhere(ridge)
    cell = lambda p: (int(round((p[1] - y0) * Z)), int(round((p[0] - x0) * Z)))
    spot = lambda ij: ((ij[1]) / Z + x0, (ij[0]) / Z + y0)

    far = ndimage.distance_transform_edt(~rw)
    for n in c['nodes']:
        if n['kind'] in ('junction', 'hold') and not n.get('fixed') and 'on_runway' not in n and not n['id'].startswith('RAMP_'):
            i = cell((n['x'], n['y'])); d = np.hypot(rij[:, 0] - i[0], rij[:, 1] - i[1])
            if n['kind'] == 'hold':  # not closer to the runway
                d = np.where(far[rij[:, 0], rij[:, 1]] < far[i] - .5 * Z, 1e9, d)
            k = d.argmin()
            if d[k] / Z < 7:
                n['x'], n['y'] = [round(v, 1) for v in spot(rij[k])]
            else:
                print('not near the middle of anything:', n['id'], round(d[k] / Z * FT), 'ft')

    def at(i):
        n = nodes[i]
        if 'on_runway' not in n: return n['x'], n['y']
        a, b = ends[n['on_runway']]
        if n.get('y') is None:
            same = [m['id'] for m in c['nodes'] if m.get('on_runway') == n['on_runway'] and m.get('y') is None]
            return a if same[0] == i else b
        t = (n['y'] - a[1]) / (b[1] - a[1]); return a[0] + t*(b[0] - a[0]), n['y']

    # Where a taxiway crosses a runway, it does so in a line.
    for n in c['nodes']:
        if n.get('y') is None or 'on_runway' not in n: continue
        near = [nodes[a if b == n['id'] else b] for a, b in ((e['from'], e['to']) for e in c['edges'] if e['kind'] == 'protected') if n['id'] in (a, b)]
        if len(near) == 2 and all('on_runway' not in m for m in near):
            hit = LineString([at(m['id']) for m in near]).intersection(LineString(ends[n['on_runway']]))
            if not hit.is_empty: n['y'] = round(hit.y, 1)

    parked = unary_union([Point(n['x'], n['y']).buffer(110 / FT) for n in c['nodes'] if n['kind'] == 'parking'])
    parked = raster(parked)

    def smooth(line, sigma):
        l = LineString(line); n = max(8, int(l.length * FT / 8)); p = np.array([l.interpolate(k / n, normalized=True).coords[0] for k in range(n + 1)])
        s = sigma / (l.length * FT / n); m = int(4 * s) + 1
        q = np.vstack([2*p[0] - p[min(m, n):0:-1], p, 2*p[-1] - p[-2:-min(m, n) - 2:-1]])  # ends stay where they are
        return ndimage.gaussian_filter1d(q, s, axis=0, mode='nearest')[min(m, n):min(m, n) + n + 1]
    ok = unary_union([paved, runways]).buffer(.3).difference(built)
    worst = []
    for e in c['edges']:
        e.pop('course', None)
        if e['kind'] == 'runway': continue
        a, b = at(e['from']), at(e['to'])
        if 'lead' in e:
            line = smooth([a] + e['lead'] + [b], 14)
        else:
            free = ground if e['kind'] == 'protected' else ground & ~rw
            pull = lambda c, cap: 1 + 14 * (1 - np.minimum(c, cap) / cap) ** 2
            if e['kind'] == 'ramp':
                cost = pull(clear, 105.) * np.where(lanes, 2, 1) * np.where(parked, 12, 1)
            else:
                cost = np.where(lanes, 1 + 8 * (1 - np.minimum(lane, 36) / 36) ** 2 + .8 * (1 - np.minimum(lane, 80) / 80) ** 2, 4 * pull(clear, 105.))
            stops = [a, *map(tuple, e.get('by', [])), b]
            line = [a]
            for u, v in zip(stops, stops[1:]):
                i, j = cell(u), cell(v)
                lo = [max(0, min(i[k], j[k]) - 30 * Z) for k in (0, 1)]; hi = [max(i[k], j[k]) + 30 * Z for k in (0, 1)]
                mcp = MCP_Geometric(np.where(free, cost, 400)[lo[0]:hi[0], lo[1]:hi[1]]); mcp.find_costs([(i[0] - lo[0], i[1] - lo[1])])
                line += [spot((y + lo[0], x + lo[1])) for y, x in mcp.traceback((j[0] - lo[0], j[1] - lo[1]))[1:-1]] + [v]
            line = smooth(line, 90 if e['kind'] == 'ramp' else 45)
        l = LineString(line); s = l.simplify(.12)
        mid = [[round(x, 1), round(y, 1)] for x, y in list(s.coords)[1:-1]]
        straight = LineString([a, b])
        if max((straight.distance(Point(p)) for p in l.coords), default=0) * FT > 4 or 'lead' in e: e['course'] = mid
        if not e.get('course'): e.pop('course', None)
        l = LineString([a] + e.get('course', []) + [b])
        off = l.difference(ok).length * FT
        least = min(clear[cell(l.interpolate(k / 40, normalized=True).coords[0])] for k in range(41))
        ratio = l.length / max(straight.length, .1)
        worst.append((least, off, ratio, e.get('name', ''), e['from'], e['to']))
    for w in sorted(worst):
        if w[1] > 3 or w[0] < 22 or w[2] > 1.25: print('%-3s %s-%s: nearest edge %.0f ft, off pavement %.0f ft, %.2f times straight' % (w[3], w[4], w[5], *w[:3]))

    def rings(g, tol, least):
        out = []
        for p in getattr(g, 'geoms', [g]):
            p = p.simplify(tol)
            for r in [p.exterior, *p.interiors]:
                if Polygon(r).area > least: out.append([[round(x, 1), round(y, 1)] for x, y in list(r.coords)[:-1]])
        return out
    c['pavement'], c['buildings'] = rings(unary_union([paved, runways.buffer(.4)]).buffer(.3).buffer(-.3), .1, 3), rings(built, .1, 1)
    print(len(c['pavement']), 'outlines of pavement,', sum(map(len, c['pavement'])), 'corners;', len(c['buildings']), 'buildings')

    # One node or line to a row, so that changes can be read.
    row = lambda v: json.dumps(v, ensure_ascii=False)
    with open(chartfile, 'w') as f:
        f.write('{\n')
        for i, (k, v) in enumerate(c.items()):
            f.write(' ' + json.dumps(k) + ': ')
            if isinstance(v, list): f.write('[\n' + ',\n'.join('  ' + row(x) for x in v) + '\n ]')
            else: f.write(row(v))
            f.write(',\n' if i + 1 < len(c) else '\n')
        f.write('}\n')


if __name__ == '__main__':
    main(*sys.argv[1:])
