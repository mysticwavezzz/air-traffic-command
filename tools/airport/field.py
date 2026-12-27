"""Makes the network of taxiways out of the mapped lines.

    lines -> joined where they meet -> onto the paint -> runways and hold
    lines -> names -> edges between places

Nothing is drawn that no source has. What was joined, moved or left out is
written down in notes, each with how much it matters.
"""
import collections
import heapq
import math
import re

import numpy as np
from scipy.spatial import cKDTree as KD

from . import paint as P

SNAP = 15.   # feet between a line's end and another line that it was meant to reach
FAR = 45.    # how far short of a runway's centerline a line may end
SEVERITY = ('blocker', 'major', 'minor', 'info')


def turned(a, b):
    """The turn between two directions, in degrees."""
    return math.degrees(math.acos(np.clip(np.dot(a, b) / max(1e-9, np.hypot(*a) * np.hypot(*b)), -1, 1)))


def heading(v):
    return math.degrees(math.atan2(v[0], v[1])) % 360


def tangent(p, end=False, reach=25.):
    """Which way a line leaves its first place, or its last."""
    p = p[::-1] if end else p
    return P.at(p, np.array([min(reach, P.length(p))]))[0] - p[0]


def ways(q, reach):
    """The longest way through each piece of a drawing that is given as points,
    longest first."""
    from scipy.sparse import coo_matrix
    from scipy.sparse.csgraph import connected_components, dijkstra
    if len(q) < 2:
        return []
    g = KD(q).query_pairs(reach, output_type='ndarray')
    if not len(g):
        return []
    G = coo_matrix((np.hypot(*(q[g[:, 0]] - q[g[:, 1]]).T), (g[:, 0], g[:, 1])), (len(q), len(q))).tocsr()
    out = []
    for k, n in enumerate(np.bincount(lab := connected_components(G, False)[1])):
        if n < 3:
            continue
        d = dijkstra(G, False, int(np.argmax(lab == k)))
        a = int(np.where(np.isfinite(d), d, -1).argmax())
        d, pre = dijkstra(G, False, a, return_predecessors=True)
        way = [int(np.where(np.isfinite(d), d, -1).argmax())]
        far = d[way[0]]
        while pre[way[-1]] >= 0:
            way.append(int(pre[way[-1]]))
        out.append((far, way))
    return [w for _, w in sorted(out, key=lambda v: -v[0])]


def nearest(p, q):
    """The place on a line that is closest to a point: how far away it is, how
    far along, and where."""
    a, b = p[:-1], p[1:]
    d = b - a
    t = np.clip(((q - a) * d).sum(1) / np.maximum((d * d).sum(1), 1e-9), 0, 1)
    c = a + t[:, None] * d
    e = np.hypot(*(c - q).T)
    i = int(e.argmin())
    return float(e[i]), float(P.stations(p)[i] + t[i] * np.hypot(*d[i])), c[i]


def part(p, a, b):
    s = P.stations(p)
    m = (s > a + .01) & (s < b - .01)
    return np.vstack([P.at(p, np.array([a])), p[m], P.at(p, np.array([b]))])


def rounded(p, most=160.):
    """Makes arcs of the corners of a line that was mapped with few places."""
    if len(p) < 3:
        return p
    out = [p[0]]
    for i in range(1, len(p) - 1):
        u, v = p[i] - p[i - 1], p[i + 1] - p[i]
        a, b = np.hypot(*u), np.hypot(*v)
        t = turned(u, v)
        if t < 4 or a < 1 or b < 1:
            out.append(p[i])
            continue
        r = min(a * .5, b * .5, most * math.tan(math.radians(min(t, 150)) / 2))
        x, y = p[i] - u / a * r, p[i] + v / b * r
        k = np.linspace(0, 1, max(3, int(t / 6) + 2))[:, None]
        out += list((1 - k) ** 2 * x + 2 * k * (1 - k) * p[i] + k ** 2 * y)
    out.append(p[-1])
    out = np.array(out)
    return out[np.r_[True, np.hypot(*np.diff(out, axis=0).T) > .2]]


def eased(p, radius=80., most=110.):
    """Makes curves of the corners of a line, however many places it has: no
    aircraft can turn on the spot."""
    for _ in range(6):
        L = P.length(p)
        d = np.arange(10., L - 10., 4.)
        if len(d) == 0:
            return p
        a, b, c = P.at(p, d - 10), P.at(p, d), P.at(p, d + 10)
        u, v = b - a, c - b
        t = np.degrees(abs(np.angle(np.exp(1j * (np.arctan2(*v.T) - np.arctan2(*u.T))))))
        i = int(t.argmax())
        if t[i] < 26:
            return p
        # The turn as a whole, from before the corner to after it.
        w = np.array([max(0., d[i] - 40), max(0., d[i] - 12), min(L, d[i] + 12), min(L, d[i] + 40)])
        q = P.at(p, w)
        x = min(turned(q[1] - q[0], q[3] - q[2]), 150.)
        r = max(16., min(radius * math.tan(math.radians(x) / 2), most, d[i] - 1, L - d[i] - 1))
        lo, hi = max(0., d[i] - r), min(L, d[i] + r)
        s, m, e = P.at(p, np.array([lo, d[i], hi]))
        k = np.linspace(0, 1, max(5, int((hi - lo) / 6)))[:, None]
        p = np.vstack([part(p, 0., lo)[:-1] if lo > .5 else p[:0], (1 - k) ** 2 * s + 2 * k * (1 - k) * m + k ** 2 * e, part(p, hi, L)[1:] if hi < L - .5 else p[:0]])
    return p


class Runway:
    def __init__(self, r, place):
        self.data, self.id = r, r['id']
        self.a, self.b = [place(e['lat'], e['lon']) for e in r['ends']]
        self.length = float(np.hypot(*(self.b - self.a)))
        self.u = (self.b - self.a) / self.length
        self.n = np.array([self.u[1], -self.u[0]])
        self.width = r['width_ft'] or 100
        # Where hold lines are in the standards (FAA AC 150/5300-13B): by the
        # size of what uses the runway, and further out with an instrument
        # approach. The photograph has the last word.
        precise = any('ILS' in e['ils'] or e['marking'] == 'PIR' for e in r['ends'])
        d = 250. if self.width >= 100 and precise else 200. if self.width >= 100 else 150. if precise else 125.
        self.hold = [d, d]  # to the left and to the right
        self.nodes = []

    def st(self, p):
        v = np.asarray(p, float) - self.a
        return v @ self.u, v @ self.n

    def on(self, s):
        return self.a + self.u * s

    def inside(self, p, less=0.):
        s, t = self.st(p)
        d = np.where(t < 0, self.hold[0], self.hold[1]) - less
        return (abs(t) < d) & (s > -120) & (s < self.length + 120)


class Edge:
    def __init__(self, a, b, p, name='', lane=False, mapped=True, kind=None):
        self.a, self.b, self.p, self.name, self.lane, self.mapped, self.kind = a, b, np.asarray(p, float), name, lane, mapped, kind
        self.protects, self.seen, self.basis = [], 0., 'mapped'

    def way(self, frm):
        return self.p if frm == self.a else self.p[::-1]

    def other(self, n):
        return self.b if n == self.a else self.a


class Field:
    def __init__(self, airport, features, buildings, photo, diagram, fixes=None, say=print):
        self.airport, self.photo, self.diagram, self.say = airport, photo, diagram, say
        self.fixes = fixes or {}
        self.kx = photo.kx
        self.lat, self.lon = airport['lat'], airport['lon']
        self.notes, self.V, self.E, self.kind, self.label = [], {}, [], {}, {}
        self.count, self.look = 0, None
        self.runways = [Runway(r, self.place) for r in airport['runways']]
        self.paint = P.Paint(photo)
        self.read(features, buildings)

    def place(self, lat, lon):
        return np.array([(lon - self.lon) * self.kx, (lat - self.lat) * 60 * 6076.11549])

    def back(self, p):
        return [round(self.lat + float(p[1]) / (60 * 6076.11549), 7), round(self.lon + float(p[0]) / self.kx, 7)]

    def note(self, code, severity, text, at=None, fix=None, **more):
        n = {'code': code, 'severity': severity, 'text': text}
        if at is not None:
            n['at'] = [round(float(at[0])), round(float(at[1]))]
        if fix:
            n['fix'] = fix
        n.update(more)
        self.notes.append(n)

    def new(self, p, kind='junction', id=None):
        if id is None:
            self.count += 1
            id = f'n{self.count}'
        self.V[id], self.kind[id] = np.asarray(p, float), kind
        return id

    def arms(self, n):
        return [e for e in self.E if e.a == n or e.b == n]

    def by_node(self):
        d = collections.defaultdict(list)
        for e in self.E:
            d[e.a].append(e)
            if e.b != e.a:
                d[e.b].append(e)
        return d

    # The mapped lines and outlines, in feet.
    def read(self, features, buildings):
        from shapely.geometry import LineString, Point, Polygon, shape
        from shapely.ops import unary_union
        flat = lambda c: np.array([self.place(y, x) for x, y, *_ in c])
        self.lines, self.gates, self.aprons, self.bridges, self.outlines = [], [], [], [], []
        limit = None
        for r in features:
            t, s = r['tags'], r['shape']
            if t.get('aeroway') == 'aerodrome' and t.get('icao') == self.airport['icao'] and s['type'] in ('Polygon', 'MultiPolygon'):
                limit = shape(s)
        near = [Polygon([r.on(-1500) + r.n * 3500, r.on(r.length + 1500) + r.n * 3500, r.on(r.length + 1500) - r.n * 3500, r.on(-1500) - r.n * 3500]) for r in self.runways]
        near = unary_union(near)
        if limit is not None:
            g = [Polygon(flat(x.exterior.coords)) for x in getattr(limit, 'geoms', [limit])]
            limit = unary_union([x.buffer(0) for x in g]).buffer(250)
            near = near.intersection(limit) if near.intersects(limit) else near
        self.limit = near
        for r in features:
            t, s, c = r['tags'], r['shape'], r['class']
            a = t.get('aeroway', c)
            if s['type'] == 'LineString' and a in ('taxiway', 'taxilane', 'parking_position'):
                p = flat(s['coordinates'])
                p = p[np.r_[True, np.hypot(*np.diff(p, axis=0).T) > .5]]
                if len(p) < 2 or not near.intersects(LineString(p)):
                    continue
                name = (t.get('ref') or '').upper().replace('TAXIWAY', '').replace('-', '').strip()
                if ';' in name or ' ' in name or len(name) > 4:
                    name = name.split(';')[0].strip() if ';' in name and len(name.split(';')[0].strip()) <= 3 else ''
                lane = a != 'taxiway'
                if name and not re.fullmatch(r'[A-Z]{1,2}\d{0,2}[A-Z]?', name):
                    # "East", "6N": lanes of a ramp, which no clearance names.
                    name, lane = '', True
                self.lines.append({'p': p, 'name': name, 'lane': lane, 'stand': a == 'parking_position', 'id': r['id']})
            elif s['type'] == 'Point' and a in ('gate', 'airport_gate', 'parking_position'):
                q = self.place(s['coordinates'][1], s['coordinates'][0])
                if near.contains(Point(q)):
                    self.gates.append({'p': q, 'ref': (t.get('ref') or t.get('name') or '').strip().upper(), 'id': r['id']})
            elif a == 'apron' and s['type'] in ('Polygon', 'MultiPolygon'):
                for ring in ([s['coordinates']] if s['type'] == 'Polygon' else s['coordinates']):
                    g = Polygon(flat(ring[0]), [flat(h) for h in ring[1:]]).buffer(0)
                    if near.intersects(g):
                        self.aprons.append(g)
            elif c == 'jet_bridge' or a == 'jet_bridge':
                self.bridges.append(flat(s['coordinates'][0] if s['type'] == 'Polygon' else s['coordinates']) if s['type'] in ('LineString', 'Polygon') else None)
        self.bridges = [b for b in self.bridges if b is not None]
        self.buildings = []
        for r in buildings:
            for ring in ([r['shape']['coordinates']] if r['shape']['type'] == 'Polygon' else r['shape']['coordinates'] if r['shape']['type'] == 'MultiPolygon' else []):
                g = Polygon(flat(ring[0]), [flat(h) for h in ring[1:]]).buffer(0)
                if not g.is_empty and near.intersects(g) and g.area > 400:
                    self.buildings.append({'g': g, 'class': r.get('class'), 'name': ((r.get('names') or {}).get('primary') or '')})
        self.overhead([LineString(l['p']) for l in self.lines if not l['stand']])
        self.apron = unary_union(self.aprons) if self.aprons else Polygon()
        if not self.lines:
            self.note('no-taxiways', 'blocker', 'No source has a taxiway at this airport, so there is nothing for aircraft to taxi on.')

    def overhead(self, lines):
        """Leaves out narrow buildings that a line of the map goes right
        through. Nobody taxis through a wall: it is a footbridge high above, as
        between the concourses at LaGuardia, or it is not there any more."""
        from shapely import STRtree
        from shapely.ops import unary_union
        tree, keep, gone = STRtree(lines), [], []
        for b in self.buildings:
            g = b['g']
            over = [lines[i] for i in tree.query(g) if lines[i].intersection(g).length > 5]
            # Both parts of it beside the lines count, not a corner that is cut.
            left = g.difference(unary_union(over).buffer(1)) if over else g
            parts = sorted(x.area for x in getattr(left, 'geoms', [left]))
            through = len(parts) > 1 and parts[-2] > .08 * g.area and max(l.intersection(g).length for l in over) < 130 and 2 * g.area / g.length < 90
            (gone if through else keep).append(b)
        self.buildings = keep
        if gone:
            c = gone[0]['g'].centroid
            self.note('overhead', 'info', f'{len(gone)} narrow building{"s" * (len(gone) > 1)} of the map with a taxiway line right through: {", ".join(b.get("name") or "no name" for b in gone[:4])}. They are bridges above it, tunnels below it or gone, and are not in the way.', (c.x, c.y))

    # The FAA's drawing beside the photograph.
    def charted(self):
        """The pavement that the FAA draws, and the taxiways in it that the map
        has no line for: the middle of such a stretch, if the photograph has
        paint there."""
        from . import ground
        from scipy import ndimage as nd
        from skimage.morphology import skeletonize
        ph = self.photo
        core = ground.mask(ph, [l['p'] for l in self.lines] + [np.array([r.a, r.b]) for r in self.runways], 56)
        self.chart = self.diagram.paved(ph, core) if self.diagram and self.diagram.ok else None
        if self.chart is None:
            return
        self.around = nd.binary_dilation(self.chart[::4, ::4], iterations=3)  # 24 ft, for the drawing is a small one
        ft = ph.FT * 4
        m = self.chart[::4, ::4].copy()
        near = ground.distance(core)[::4, ::4] * ph.FT
        for r in self.runways:
            m &= ~ground.mask(ph, [np.array([r.on(-1200), r.on(r.length + 1200)])], r.width + 60)[::4, ::4]
        half = nd.distance_transform_edt(m) * ft
        sk = skeletonize(m) & (half < 130) & (near > 45)
        y, x = np.nonzero(sk)
        q = np.c_[ph.x0 + (x * 4 + 2) * ph.FT, ph.y1 - (y * 4 + 2) * ph.FT]
        # What is wide is an apron, or an old runway that is a taxiway now: only
        # where the diagram has a name that the map has not.
        have = {l['name'] for l in self.lines}
        lost = [p for w, p in self.diagram.names if w not in have and len(w) > 1]
        near_ = KD(np.array(lost)).query(q)[0] < 450 if lost and len(q) else np.zeros(len(q), bool)
        q = q[near_ | (half[y, x] < 75)]
        # The longest way through each piece, from one end to the other; then
        # through what is left beside it, until nothing drawn is left over.
        for _ in range(12):
            left, new = np.zeros(len(q), bool), False
            for way in ways(q, ft * 1.6):
                p = q[way]
                if P.length(p) >= 160 and self.drawn(p):
                    new = True
                    left |= KD(P.resample(self.lines[-1]['p'], 10.)).query(q)[0] < 50
            q = q[~left]
            if not new or not len(q):
                break  # what has no way on may have one to a line that is new

    def on_chart(self, p):
        """Whether all of a line is on pavement that the FAA draws."""
        x, y = np.floor(self.photo.px(P.resample(p, 12.))).astype(int).T
        h, w = self.chart.shape
        return bool(self.chart[np.clip(y, 0, h - 1), np.clip(x, 0, w - 1)].mean() > .93)

    def drawn(self, p):
        """A taxiway that only the FAA's drawing has, along p."""
        # Both ends lead on to a line that is there, or to a runway.
        ends = []
        for end in (0, -1):
            c = [(nearest(l['p'], p[end])[0], nearest(l['p'], p[end])[2]) for l in self.lines]
            for r in self.runways:
                s, t = r.st(p[end])
                if -60 < s < r.length + 60:
                    c.append((max(0., abs(t) - r.width / 2 - 30), r.on(float(np.clip(s, 0, r.length)))))
            ends.append(min(c, key=lambda v: v[0]))
        for (far, at), q in zip(ends, (p[0], p[-1])):
            # Where a junction is wide the middle of it is not drawn on.
            if far > 420 or far > 130 and not self.on_chart(np.array([q, at])):
                return False
        if np.hypot(*(ends[0][1] - ends[1][1])) < 150:
            return False
        p = np.vstack([ends[0][1], P.resample(p, 40.), ends[1][1]])
        v, _, on = self.paint.pull(rounded(p), 30.)
        see = self.paint.seen(v)
        mid = P.at(v, np.array([P.length(v) / 2]))[0]
        name = min(((nearest(v, at)[0], w) for w, at in self.diagram.names), default=(999, ''))
        name = name[1] if name[0] < 100 else ''
        # What goes round a building or over an open apron is no taxiway, but what
        # is left of the pavement there.
        from shapely.geometry import LineString
        q, g = P.resample(v, 20.), LineString(v)
        r, l = self.across(q, P.normals(q, 4))
        wide, wall = np.median(r + l) > 250, any(b['g'].distance(g) < 20 for b in self.buildings)
        straight = np.hypot(*(v[-1] - v[0])) > .7 * g.length
        if not name and (wall or wide and see < .6 or see < .4 and not straight):
            return False
        if see < .4 and self.on_chart(p[1:-1] if len(p) > 3 else p):
            # The diagram is of this month, and the photograph may be years old.
            v = rounded(p)
            self.lines.append({'p': v, 'name': name, 'lane': False, 'stand': False, 'id': 'chart'})
            self.note('from-chart', 'minor', f'The map has no line for {"taxiway " + name if name else "a taxiway"} here, and the photograph no paint. It was made from the FAA diagram, down the middle of what it draws.', mid)
            return True
        if see < .4:
            if not any(x['code'] == 'chart-only' and np.hypot(*(np.array(x['at']) - mid)) < 100 for x in self.notes):
                self.note('chart-only', 'minor', f'The FAA diagram draws a taxiway{" (" + name + ")" if name else ""} that the map has no line for, and the photograph shows no centerline there. It was left out: it may be closed or new.', mid)
            return False
        v[0], v[-1] = p[0], p[-1]
        self.lines.append({'p': v, 'name': name, 'lane': False, 'stand': False, 'id': 'chart'})
        self.note('from-chart', 'minor', f'The map has no line for {"taxiway " + name if name else "a taxiway"} here. It was made from the FAA diagram and the paint on the photograph ({see:.0%} of it is painted).', mid)
        return True

    def doubtful(self):
        """Lines that neither the FAA's drawing nor the photograph knows."""
        if getattr(self, 'chart', None) is None:
            return
        h, w = self.around.shape
        for e in list(self.E):
            if e.kind in ('runway', 'protected') or P.length(e.p) < 40:
                continue
            q = P.resample(e.p, 10.)
            c = (self.photo.px(q) / 4).astype(int)
            on = self.around[np.clip(c[:, 1], 0, h - 1), np.clip(c[:, 0], 0, w - 1)] | np.any([(abs(r.st(q)[1]) < r.width / 2 + 60) for r in self.runways], 0)
            if on.mean() < .45 and e.seen < .5:
                self.E.remove(e)
                self.note('not-charted', 'minor', f'{"Taxiway " + e.name if e.name else "A line"} of the map lies where the FAA diagram has no pavement and the photograph no paint. It was left out.', e.p[len(e.p) // 2])

    # Joining.
    def join(self):
        from shapely import STRtree
        from shapely.geometry import LineString, Point
        ls = []
        for l in self.lines:
            for q in self.off_runway(l['p']):
                ls.append({**l, 'p': q})
        # Only where no other line goes on from there.
        for i, l in enumerate(ls):
            q = self.onto(l['p'])
            if len(q) > len(l['p']):
                new = [k for k in (0, -1) if np.hypot(*(q[k] - l['p'][k])) > .1]
                if any(min(nearest(o['p'], l['p'][k])[0] for o in ls[:i] + ls[i + 1:] or [l]) > 8 for k in new):
                    l['p'] = q
                    self.extends = getattr(self, 'extends', 0) + 1
        if getattr(self, 'extends', 0):
            self.note('onto-runway', 'info', f'{self.extends} mapped lines end on a runway short of its centerline, and were continued to it.')
        ls += self.links(ls)
        self.lines = ls
        ends = 0
        # Ends that stop a little short of another line.
        L = [LineString(l['p']) for l in ls]
        tree = STRtree(L)
        for i, l in enumerate(ls):
            for end in (0, -1):
                q = l['p'][end]
                if any(abs(r.st(q)[1]) < FAR and -60 < r.st(q)[0] < r.length + 60 for r in self.runways):
                    continue
                best = None
                for j in tree.query(Point(q).buffer(SNAP)):
                    if j == i:
                        continue
                    d, s, c = nearest(ls[j]['p'], q)
                    if d < .6:
                        best = None
                        break
                    if d < SNAP and (best is None or d < best[0]):
                        best = (d, j, s, c)
                if best:
                    l['p'] = l['p'].copy()
                    l['p'][end] = best[3]
                    ends += 1
        if ends:
            self.note('joined', 'info', f'{ends} line ends stopped up to {SNAP:.0f} ft short of the line that they lead to, and were joined to it.')
        # Where lines meet or cross.
        cuts = [set() for _ in ls]
        L = [LineString(l['p']) for l in ls]
        tree = STRtree(L)
        for i, a in enumerate(L):
            for j in tree.query(a.buffer(1.)):
                if j <= i:
                    continue
                pts = []
                x = a.intersection(L[j])
                for g in [] if x.is_empty else getattr(x, 'geoms', [x]):
                    if g.geom_type == 'Point':
                        pts.append(np.array(g.coords[0]))
                    elif g.geom_type == 'LineString':
                        pts += [np.array(g.coords[0]), np.array(g.coords[-1])]
                for q in list(ls[i]['p'][[0, -1]]):
                    if nearest(ls[j]['p'], q)[0] < 1:
                        pts.append(q)
                for q in list(ls[j]['p'][[0, -1]]):
                    if nearest(ls[i]['p'], q)[0] < 1:
                        pts.append(q)
                for q in pts:
                    cuts[i].add(round(nearest(ls[i]['p'], q)[1], 1))
                    cuts[j].add(round(nearest(ls[j]['p'], q)[1], 1))
        # And where they meet a runway.
        grid = {}

        def at(q, runway=None, s=None):
            q = np.asarray(q)
            if runway is not None:
                for n in runway.nodes:
                    if abs(runway.st(self.V[n])[0] - s) < 12:
                        return n
                n = self.new(runway.on(s), 'runway')
                runway.nodes.append(n)
                return n
            k = (round(q[0] / 3), round(q[1] / 3))
            for a in (-1, 0, 1):
                for b in (-1, 0, 1):
                    for n in grid.get((k[0] + a, k[1] + b), []):
                        if np.hypot(*(self.V[n] - q)) < 3:
                            return n
            n = self.new(q)
            grid.setdefault(k, []).append(n)
            return n
        for l, c in zip(ls, cuts):
            p, n = l['p'], P.length(l['p'])
            marks = {round(v, 1): None for v in c | {0., n} if 0 <= v <= n + .1}
            for r in self.runways:
                s, t = r.st(p)
                d = P.stations(p)
                for i in np.nonzero((t[:-1] * t[1:] < 0))[0]:
                    f = t[i] / (t[i] - t[i + 1])
                    x = s[i] + f * (s[i + 1] - s[i])
                    if -40 < x < r.length + 40:
                        marks[round(d[i] + f * (d[i + 1] - d[i]), 1)] = (r, float(np.clip(x, 0, r.length)))
                for i in (0, len(p) - 1):
                    if abs(t[i]) < FAR and -40 < s[i] < r.length + 40:
                        marks[round(d[i], 1)] = (r, float(np.clip(s[i], 0, r.length)))
            ms = sorted(marks)
            keep = [ms[0]]  # marks next to each other are the same place
            for m in ms[1:]:
                if m - keep[-1] < 6:
                    if marks[m] is not None and marks[keep[-1]] is None or m == ms[-1] and marks[keep[-1]] is None:
                        keep[-1] = m
                    elif marks[m] is not None and marks[keep[-1]] is not None and m - keep[-1] >= 1 and marks[m][0] is not marks[keep[-1]][0]:
                        keep.append(m)
                    continue
                keep.append(m)
            for a, b in zip(keep, keep[1:]):
                q = part(p, a, min(b, n))
                x = at(q[0], *(marks[a] or ()))
                y = at(q[-1], *(marks[b] or ()))
                if x == y and P.length(q) < 60:
                    continue
                q[0], q[-1] = self.V[x], self.V[y]
                self.E.append(Edge(x, y, q, l['name'], l['lane']))
        self.tidy()

    def links(self, ls):
        """Lines from one runway over to another that the map does not have
        but the photograph has the paint of. They begin where a mapped line
        comes to the runway from the other side."""
        found = {}
        for l in ls:
            for end in (False, True):
                q, u = l['p'][-1 if end else 0], tangent(l['p'], end, 60.)
                go = -u / max(1e-9, np.hypot(*u))
                for r in self.runways:
                    s, t = r.st(q)
                    if abs(t) > 14 or not -20 < s < r.length + 20:
                        continue
                    best = None
                    for o in self.runways:
                        if o is r or abs(o.u @ r.u) > .985:
                            continue
                        for x in np.arange(0, o.length, 25.):
                            v = o.on(x) - q
                            d = np.hypot(*v)
                            if not 150 < d < 1100 or v @ go < .8 * d:
                                continue
                            w = np.linspace(q, o.on(x), int(d / 5) + 2)
                            free = (abs(r.st(w)[1]) > r.width / 2 + 5) & (abs(o.st(w)[1]) > o.width / 2 + 5)
                            if free.sum() < 12 or any(abs(k.st(w[free])[1]).min() < k.width / 2 for k in self.runways if k is not r and k is not o):
                                continue
                            see = self.paint.seen(w[free])
                            if see >= .7 and (best is None or see - d / 4000 > best[0]):
                                best = (see - d / 4000, see, o, x)
                    if best is None:
                        continue
                    _, see, o, x = best
                    m, k = (q + o.on(x)) / 2, tuple(sorted((r.id, o.id)))
                    # Not if a mapped line goes there, and one between two runways.
                    if any(nearest(v['p'], m)[0] < 40 for v in ls) or k in found and found[k][0] >= best[0]:
                        continue
                    w = P.resample(np.array([r.on(float(np.clip(s, 0, r.length))), o.on(x)]), 10.)
                    found[k] = (best[0], see, m, {'p': w, 'name': l['name'], 'lane': False, 'stand': False, 'id': 'photograph'})
                    break
        for (a, b), (_, see, m, l) in found.items():
            self.note('found-link', 'minor', f'The map has no line between runways {a} and {b} here, but the photograph shows one that continues {l["name"] or "a connector"} ({see:.0%} of it is painted). It was added.', m)
        return [v[3] for v in found.values()]

    def thresholds(self):
        """A connector at the end of a runway often joins the centerline some
        way in, where its painted curve ends. Departures begin at the end of the
        runway: there is a way there too, which leaves the curve at the edge of
        the runway."""
        have = {frozenset((e.a, e.b)) for e in self.E}
        n = 0
        for r in self.runways:
            ns = sorted(r.nodes, key=lambda n: r.st(self.V[n])[0])
            for end, s0 in ((ns[0], 0.), (ns[-1], r.length)):
                best = {}
                # Farther where nothing else leads there from that side: nobody
                # crosses a runway to take off from it.
                side = {np.sign(r.st(self.V[e.a if self.kind[e.a] == 'hold' else e.b])[1]) for e in self.E
                        if end in (e.a, e.b) and e.kind == 'protected' and 'hold' in (self.kind[e.a], self.kind[e.b])}
                for e in self.E:
                    if e.kind != 'protected':
                        continue
                    h, x = (e.a, e.b) if self.kind[e.a] == 'hold' else (e.b, e.a)
                    if self.kind[h] != 'hold' or x not in r.nodes or x == end:
                        continue
                    d = abs(r.st(self.V[x])[0] - s0)
                    if d < (200. if np.sign(r.st(self.V[h])[1]) in side else 480.) and frozenset((h, end)) not in have and (h not in best or d < best[h][0]):
                        best[h] = (d, e)
                for h, (d, e) in best.items():
                    p = P.resample(e.way(h), 8.)
                    k = np.nonzero(abs(r.st(p)[1]) < r.width / 2 + 25)[0]
                    k = k[0] if len(k) else len(p) - 1
                    goal, ways = self.V[end], []
                    for i in range(min(k, len(p) - 1), 0, -1):
                        go, on = goal - p[i], p[i] - p[i - 1]
                        # From there it has to turn onto the runway, too.
                        if turned(on, go) < 75 and np.hypot(*go) > 20 and turned(go, r.u if s0 == 0 else -r.u) < 135:
                            ways.append(i)
                            break
                    if not ways:
                        continue
                    q = eased(np.vstack([p[:ways[0] + 1], goal]), 95., 140.)
                    g = Edge(h, end, q, e.name, kind='protected')
                    g.protects, g.seen, g.basis = list(e.protects), e.seen * .5, 'derived'
                    self.E.append(g)
                    have.add(frozenset((h, end)))
                    n += 1
                    if d < 130:
                        # The two are the same place, and between them there is
                        # no room to turn onto the runway.
                        x = e.other(h)
                        g.seen, g.basis = e.seen, e.basis
                        self.E.remove(e)
                        if not any(x in (o.a, o.b) for o in self.E) and sum(x in o.nodes for o in self.runways) == 1:
                            r.nodes.remove(x)
                            self.V.pop(x), self.kind.pop(x)
        if n:
            self.note('to-threshold', 'info', f'{n} connectors join a runway a little way in. They got a way to the very end of it too, for departures.')

    def onto(self, p):
        """A line that ends on a runway, short of its centerline, goes on to it."""
        for end in (False, True):
            q, u = p[-1 if end else 0], tangent(p, end)
            for r in self.runways:
                s, t = r.st(q)
                if not FAR <= abs(t) < r.width / 2 + 60 or not -60 < s < r.length + 60:
                    continue
                away = -u / max(1e-9, np.hypot(*u))
                into = away @ r.n * (-1 if t > 0 else 1)
                if into < .2:
                    continue
                x = q + away * (abs(t) / into)
                if not -60 < r.st(x)[0] < r.length + 60:
                    x = r.on(float(np.clip(s, 0, r.length)))
                x = r.on(float(np.clip(r.st(x)[0], 0, r.length)))
                p = np.vstack([p, x]) if end else np.vstack([x, p])
                break
        return p

    def off_runway(self, p):
        """A line without the stretches where it runs down a runway."""
        d = np.arange(0, P.length(p), 20.)
        if len(d) < 8:
            return [p]
        q = P.at(p, d)
        bad = np.zeros(len(d), bool)
        for r in self.runways:
            s, t = r.st(q)
            bad |= (abs(t) < 12) & (s > 0) & (s < r.length)
        runs, i = [], 0
        while i < len(d):
            if bad[i]:
                j = i
                while j + 1 < len(d) and bad[j + 1]:
                    j += 1
                if j - i > 16:
                    runs.append((d[i], d[j]))
                i = j
            i += 1
        if not runs:
            return [p]
        self.note('on-runway', 'info', 'A line that runs along a runway was cut there: aircraft use the runway itself.')
        out, a = [], 0.
        for x, y in runs + [(P.length(p), None)]:
            if x - a > 40:
                out.append(part(p, a, x))
            a = y
        return out

    def tidy(self):
        """One edge between two places, and places that are two feet apart are one."""
        again = True
        while again:
            again = False
            at = self.by_node()
            for e in list(self.E):
                if e.a != e.b and P.length(e.p) < 12 and not (self.kind[e.a] == self.kind[e.b] == 'runway'):
                    stay, go = (e.a, e.b) if self.kind[e.a] in ('runway', 'hold', 'parking') else (e.b, e.a)
                    if self.kind[go] in ('runway', 'hold', 'parking'):
                        continue
                    self.E.remove(e)
                    for x in at[go]:
                        if x is e:
                            continue
                        x.p = x.p.copy()
                        if x.a == go:
                            x.a, x.p[0] = stay, self.V[stay]
                        if x.b == go:
                            x.b, x.p[-1] = stay, self.V[stay]
                    self.V.pop(go), self.kind.pop(go)
                    again = True
                    break
        self.distinct()
        used = {n for e in self.E for n in (e.a, e.b)}
        for n in list(self.V):
            if n not in used and self.kind[n] != 'runway':
                self.V.pop(n), self.kind.pop(n)

    def distinct(self):
        """One line between two places. A second one that lies elsewhere gets a place of its own."""
        self.E = [e for e in self.E if e.a != e.b]
        best = {}
        for e in sorted(self.E, key=lambda e: e.kind == 'ramp'):  # sorted keeps the order of the rest
            k = tuple(sorted((e.a, e.b)))
            if k not in best:
                best[k] = [e]
                continue
            # Two lines between the same places: a second one needs a place of its own.
            if all(max(nearest(o.p, q)[0] for q in P.resample(e.p, 20)) > 12 for o in best[k]):
                best[k].append(e)
            elif e.name and not best[k][0].name:
                best[k][0].name = e.name
        self.E = []
        for es in best.values():
            self.E.append(es[0])
            for e in es[1:]:
                m = P.length(e.p) / 2
                n = self.new(P.at(e.p, np.array([m]))[0], 'junction')
                self.label[n] = 'keep'
                for a, b, q in ((e.a, n, part(e.p, 0, m)), (n, e.b, part(e.p, m, 2 * m))):
                    x = Edge(a, b, q, e.name, e.lane, e.mapped, e.kind)
                    x.seen, x.basis = e.seen, e.basis
                    self.E.append(x)

    def dissolve(self):
        """Takes out places where nothing happens: one line goes on as itself."""
        at = self.by_node()
        for n in list(self.V):
            es = at[n]
            if self.kind[n] != 'junction' or self.label.get(n) == 'keep' or len(es) != 2 or es[0] is es[1]:
                continue
            a, b = es
            x, y = a.other(n), b.other(n)
            if x == y or (a.name, a.lane) != (b.name, b.lane) or a.kind != b.kind or any(e.other(x) == y for e in at[x] if e is not a):
                continue
            e = Edge(x, y, np.vstack([a.way(x), b.way(n)[1:]]), a.name, a.lane, a.mapped and b.mapped, a.kind)
            e.seen = (a.seen * P.length(a.p) + b.seen * P.length(b.p)) / max(1, P.length(e.p))
            for o in (a, b):
                self.E.remove(o)
            self.E.append(e)
            at[x] = [e if o is a else o for o in at[x]]
            at[y] = [e if o is b else o for o in at[y]]
            self.V.pop(n), self.kind.pop(n)

    def beside(self, p, n):
        """Whether places lie along one side of a taxiway of the FAA's drawing."""
        h, w = self.wide.shape
        d = np.arange(4., 121., 4.)
        def out(s):
            q = p[..., None, :] + s * d[:, None] * n[:, None, None]
            c = (self.photo.px(q) / 4).astype(int)
            off = ~self.wide[np.clip(c[..., 1], 0, h - 1), np.clip(c[..., 0], 0, w - 1)]
            return np.where(off.any(-1), d[off.argmax(-1)], 200.)
        r, l = out(1), out(-1)
        return (np.minimum(r, l) < 34) & (abs(r - l) > 20) & (r + l < 150) & (r + l > 44)

    # Onto the paint.
    def snap(self):
        on, total = 0., 0.
        moved = []
        pulled = {}
        side = None
        if getattr(self, 'chart', None) is not None:
            from . import ground
            self.wide = self.chart[::4, ::4] | ground.mask(self.photo, [np.array([r.a, r.b]) for r in self.runways], 400)[::4, ::4]
            side = self.beside
        for e in self.E:
            e.p = rounded(e.p)
            if P.length(e.p) < 24:
                continue
            q, off, seen = self.paint.pull(e.p, beside=side)
            pulled[id(e)] = (q, off, seen)
            on += seen.sum() * P.STEP
            total += len(seen) * P.STEP
            moved += list(abs(off[seen]))
        self.settle(pulled)
        for e in self.E:
            if self.middle(e.p) is not None:
                self.note('edge-line', 'minor', f'{e.name or "a line"}: the mapped line may lie along the edge of the pavement and not on the centerline. Look at the picture.', e.p[len(e.p) // 2])
        self.drift = {'on_paint': round(on / max(1, total), 3), 'moved_median_ft': round(float(np.median(moved)), 1) if moved else None,
                      'moved_most_ft': round(float(np.max(moved)), 1) if moved else None}
        return self.drift

    def settle(self, pulled):
        """Moves each place to where its lines were pulled, and the lines with it."""
        at = self.by_node()
        new = {}
        for n, es in at.items():
            A, b = [np.eye(2) * .25], [np.zeros(2)]
            for e in es:
                if id(e) not in pulled:
                    continue
                q, off, seen = pulled[id(e)]
                i = slice(0, 5) if e.a == n else slice(-5, None)
                if seen[i].any():
                    m = P.normals(q)[0 if e.a == n else -1]
                    A.append(m[None])
                    b.append(np.array([off[i][seen[i]].mean()]))
            d = np.linalg.lstsq(np.vstack(A), np.concatenate(b), rcond=None)[0]
            r = next((r for r in self.runways if n in r.nodes), None)
            if r is not None:
                d = r.u * (d @ r.u)
            new[n] = self.V[n] + d
        self.V.update(new)
        for e in self.E:
            q = pulled[id(e)][0] if id(e) in pulled else P.resample(e.p, 6)
            s = P.stations(q)
            for i, n in ((0, e.a), (-1, e.b)):
                gap = self.V[n] - q[i]
                f = np.clip(1 - (s if i == 0 else s[-1] - s) / min(70., s[-1]), 0, 1)
                q = q + gap * (3 * f ** 2 - 2 * f ** 3)[:, None]
            e.p = eased(self.smooth(q))
            e.seen = self.paint.seen(e.p)

    # Into the middle of what the FAA draws.
    def across(self, p, n, reach=130.):
        """How far the drawn pavement goes to the right and to the left."""
        d = np.arange(2., reach, 2.)
        h, w = self.chart.shape
        def out(s):
            c = np.floor(self.photo.px(p[:, None] + s * d[None, :, None] * n[:, None])).astype(int)
            off = ~self.chart[np.clip(c[..., 1], 0, h - 1), np.clip(c[..., 0], 0, w - 1)]
            return np.where(off.any(1), d[off.argmax(1)], 999.)
        return out(1), out(-1)

    def from_middle(self):
        """For each line: its places, how far the middle of its drawn taxiway
        is to the right of them, and where that says something: on a taxiway
        that has no other line beside this one, away from runways and aprons."""
        es = [e for e in self.E if e.kind != 'runway' and P.length(e.p) >= 60]
        dots = [P.resample(e.p, 12.) for e in es]
        if not dots:
            return []
        of, dots = np.repeat(np.arange(len(es)), [len(d) for d in dots]), np.vstack(dots)
        tree, out = KD(dots), []
        for i, e in enumerate(es):
            q = P.resample(e.p)
            n = P.normals(q, 4)
            r, l = self.across(q, n)
            ok = (r + l > 40) & (r + l < 150) & ~np.any([abs(x.st(q)[1]) < x.width / 2 + 60 for x in self.runways], 0)
            for k in np.nonzero(ok)[0]:
                j = np.array(tree.query_ball_point(q[k], max(r[k], l[k]) + 12))
                v = dots[j[of[j] != i]] - q[k]
                side = v @ n[k]
                ok[k] = not ((abs(v @ np.array([-n[k][1], n[k][0]])) < 14) & (side < r[k]) & (side > -l[k])).any()
            out.append((e, q, n, (r - l) / 2, ok))
        return out

    def line_up(self, near):
        """Shifts the drawing onto the painted taxiways, each part of it by what
        is needed there: some feet, for it is a small drawing."""
        sure = [(q[ok], n[ok], s[ok]) for e, q, n, s, ok in self.from_middle() if e.seen > .75 and ok.any()]
        if not sure:
            return
        Q, T, S = (np.concatenate([v[i] for v in sure]) for i in range(3))
        keep = abs(S) < 30
        Q, T, S = Q[keep], T[keep], S[keep]
        if len(S) < 50:
            return
        self.chart_off = round(float(np.median(abs(S))), 1)
        tree, ph = KD(Q), self.photo
        h, w = self.chart.shape
        step = max(1, int(300 / ph.FT))  # pixels between the places where it is worked out
        gy, gx = np.arange(0, h + step, step), np.arange(0, w + step, step)
        d = np.zeros((2, len(gy), len(gx)), np.float32)
        for a, y in enumerate(gy):
            for b, x in enumerate(gx):
                p = np.array([ph.x0 + x * ph.FT, ph.y1 - y * ph.FT])
                j = np.array(tree.query_ball_point(p, near), int)
                if len(j) >= 20:
                    g = np.exp(-np.hypot(*(Q[j] - p).T) / 700)
                    d[:, a, b] = np.linalg.lstsq(np.vstack([T[j] * g[:, None], np.eye(2) * .8]), np.r_[S[j] * g, 0, 0], rcond=None)[0]
        d = np.clip(d, -30, 30) / ph.FT
        from scipy.ndimage import map_coordinates
        out = np.zeros_like(self.chart)
        cols = np.arange(w, dtype=np.float32)
        for y0 in range(0, h, 512):  # in strips, for the photograph is large
            y, x = np.meshgrid(np.arange(y0, min(h, y0 + 512), dtype=np.float32), cols, indexing='ij')
            dx, dy = (map_coordinates(v, [y / step, x / step], order=1, mode='nearest') for v in d)
            out[y0:y0 + 512] = self.chart[np.clip(np.rint(y - dy).astype(int), 0, h - 1), np.clip(np.rint(x + dx).astype(int), 0, w - 1)]
        self.chart = out
        from scipy import ndimage as nd
        self.around = nd.binary_dilation(out[::4, ::4], iterations=3)

    def guide(self, near=1800.):
        """The FAA's drawing says where a taxiway is. Where the photograph has
        paint, that is more exact, and it also shows how far off the drawing is
        around there, so that it lines itself up; where there is no paint, the
        line goes down the middle of the drawn taxiway and not where somebody
        put it on the map."""
        if getattr(self, 'chart', None) is None:
            return
        self.line_up(near)
        all_ = self.from_middle()
        from scipy.ndimage import gaussian_filter1d, median_filter
        pulled, far = {}, []
        for e, q, n, s, ok in all_:
            if e.seen > .75 or ok.sum() < 5:
                continue
            _, o, on = self.paint.pull(e.p)
            if len(o) != len(q):
                continue
            s = np.where(ok, s, 0)
            use = ok & ~on & (abs(s) < 60)
            # What is within the drawing's own error is left as it is.
            if use.sum() < 5 or abs(np.median(s[use])) < 8:
                continue
            i = np.arange(len(q))
            s[use] = median_filter(s[use], 9, mode='nearest')
            know = use | on
            s = np.interp(i, i[know], np.where(on, o, s)[know])
            s = gaussian_filter1d(s, 6., mode='nearest')
            pulled[id(e)] = (q + n * s[:, None], s, know)
            far.append(abs(np.median(s[use])))
        if pulled:
            before = {id(e): e.seen for e in self.E}
            self.settle(pulled)
            # The paint may be in reach now.
            again = {id(e): self.paint.pull(e.p) for e in self.E if id(e) in pulled}
            self.settle({k: v for k, v in again.items() if v[2].any()})
            self.note('into-the-middle', 'info', f'{len(pulled)} lines without paint lay {np.median(far):.0f} ft (at most {max(far):.0f}) from the middle of their taxiway on the FAA diagram. They were put there.')

    def middle(self, p):
        """Where a line lies along one edge of a taxiway: a line down its middle."""
        if self.look is None:
            g = [P.sample_rgb(self.photo, np.array([r.on(x) + r.n * y for x in np.arange(200, r.length - 200, 60.) for y in (-r.width * .3, r.width * .3)])) for r in self.runways if r.length > 600]
            g = np.vstack(g) if g else np.zeros((1, 3))
            green = (g[:, 1] - g[:, 0]) / (g[:, 0] + g[:, 1] + 1)
            sat = (np.maximum(g[:, 0], g[:, 1]) - g[:, 2]) / (g.max(1) + 1)
            self.look = np.percentile(green, 98) + .015, np.clip(np.percentile(sat, 95), .07, .2)
        if P.length(p) < 60:
            return None
        q = P.resample(p)
        n = P.normals(q, 4)
        o = np.arange(-120, 120.1, 3.)
        g = P.sample_rgb(self.photo, (q[:, None] + o[None, :, None] * n[:, None]).reshape(-1, 2)).reshape(len(q), len(o), 3)
        soft = ((g[..., 1] - g[..., 0]) / (g[..., 0] + g[..., 1] + 1) > self.look[0]) | ((np.maximum(g[..., 0], g[..., 1]) - g[..., 2]) / (g.max(2) + 1) > self.look[1] + .03)
        zero = len(o) // 2
        side = lambda s: np.where(s.any(1), s.argmax(1) * 3., 999.)
        r, l = side(soft[:, zero:]), side(soft[:, zero::-1])
        wide = r + l
        ok = (np.minimum(r, l) < 27) & (abs(r - l) > 24) & (wide < 130) & (wide > 45)
        if ok.mean() < .45 or np.std(wide[ok]) > 8:
            return None
        off = np.interp(np.arange(len(q)), np.nonzero(ok)[0], ((r - l) / 2)[ok])
        from scipy.ndimage import gaussian_filter1d, median_filter
        off = gaussian_filter1d(median_filter(off, 9, mode='nearest'), 4, mode='nearest')
        if (np.sign(off) == np.sign(np.median(off))).mean() < .9:
            return None
        return q + n * off[:, None]

    def smooth(self, q):
        """Without points that stick out."""
        from scipy.ndimage import gaussian_filter1d
        if len(q) > 5:
            r = gaussian_filter1d(q, 1.2, axis=0, mode='nearest')
            r[0], r[-1] = q[0], q[-1]
            q = r
        return P.thin(q, .5)

    # Runways and hold lines.
    def ends(self):
        for r in self.runways:
            r.nodes.sort(key=lambda n: r.st(self.V[n])[0])
            for i, s in ((0, 0.), (-1, r.length)):
                k = r.data['ends'][i]['id']
                if not r.nodes or abs(r.st(self.V[r.nodes[i]])[0] - s) > 700:
                    n = self.new(r.on(s), 'runway')
                    r.nodes.insert(0 if i == 0 else len(r.nodes), n)
                    if len(r.nodes) > 1:
                        self.note('back-taxi', 'minor', f'No taxiway comes to the end of runway {k}: aircraft would have to taxi down the runway for its full length.', self.V[n])

    def parallels(self):
        """Hold lines are between a runway and the taxiway next to it."""
        for r in self.runways:
            for e in self.E:
                q = P.resample(e.p, 25.)
                s, t = r.st(q)
                h = np.gradient(q, axis=0)
                m = (abs(h @ r.n) < .06 * np.hypot(*h.T)) & (abs(t) > r.width / 2 + 40) & (abs(t) < 400) & (s > -300) & (s < r.length + 300)
                for side in (0, 1):
                    k = m & (t > 0 if side else t < 0)
                    if k.sum() >= 14:  # at least 350 feet of it
                        r.hold[side] = min(r.hold[side], max(75., float(np.median(abs(t[k]))) - 62))

    def holds(self):
        """Puts the hold points where the runways' protected areas begin, or
        where the photograph has their paint."""
        self.ends()
        self.contract()
        self.parallels()
        inside = lambda q, less=0.: np.any([r.inside(q, less) for r in self.runways], 0) if self.runways else np.zeros(len(q), bool)
        self.found = self.assumed = 0
        inner, outer = [], []
        hold, arms = {}, self.by_node()
        for e in self.E:
            n = P.length(e.p)
            d = np.linspace(0, n, max(3, int(n / 3)))
            m = inside(P.at(e.p, d))
            for i, x in ((0, e.a), (-1, e.b)):
                if self.kind[x] == 'runway':
                    m[i] = True
            # Short stretches do not count.
            runs = []
            for i, v in enumerate(m):
                if runs and runs[-1][0] == v:
                    runs[-1][2] = d[i]
                else:
                    runs.append([v, d[i], d[i]])
            fix = [runs[0]]
            for j, x in enumerate(runs[1:], 1):
                ends = self.kind[e.a] == 'runway' and j == len(runs) - 1 or self.kind[e.b] == 'runway' and j == len(runs) - 1
                if x[2] - x[1] < (40 if not x[0] else 60) and not ends or x[0] == fix[-1][0]:
                    fix[-1][2] = x[2]
                else:
                    fix.append(x)
            runs = fix
            if len(runs) == 1:
                (inner if runs[0][0] else outer).append(e)
                continue
            if len(runs) == 2 and not runs[0][0]:  # from the runway outward
                e.a, e.b, e.p = e.b, e.a, e.p[::-1]
                runs = [[True, 0., n - runs[1][1]], [False, n - runs[0][2], n]]
            at, prev = 0., e.a
            for x, y in zip(runs, runs[1:]):
                cut = (x[2] + y[1]) / 2
                lo, hi = max(at + 4, cut - 130), min(n + 60, cut + 130)
                out = y if not y[0] else x  # the stretch that is not protected
                lo = max(lo, x[1] + 10 if x[1] > 1 else 0)
                if y[2] < n - 1:
                    hi = min(hi, y[2] - 10)
                k, z = self.paint.hold(self.beyond(e, e.a, arms), lo, hi)
                if k and k > n - 4 and z >= 4.5 and not y[0] and y[2] > n - 1 and self.kind[e.b] == 'junction':
                    # It is past the end: on the lines that go on from there.
                    y[0] = True
                    break
                k = min(k, n - 4) if k and n > 20 else k
                q = P.at(e.p, np.array([k if k else cut]))[0]
                t = min((abs(r.st(q)[1]) for r in self.runways if -200 < r.st(q)[0] < r.length + 200), default=999)
                seen = bool(k) and z >= 4.5 and 70 < t < 420
                if seen:
                    cut = k
                h = self.new(P.at(e.p, np.array([cut]))[0], 'hold')
                hold[h] = {'seen': seen, 'strength': round(z, 1), 'name': e.name}
                if seen:
                    self.found += 1
                else:
                    self.assumed += 1
                g = Edge(prev, h, part(e.p, at, cut), e.name, e.lane)
                g.seen = e.seen
                (inner if x[0] else outer).append(g)
                at, prev = cut, h
            g = Edge(prev, e.b, part(e.p, at, n), e.name, e.lane)
            g.seen = e.seen
            (inner if runs[-1][0] else outer).append(g)
        self.hold = hold
        self.protect(inner, outer)

    def contract(self, less=10., lanes=10.):
        """Places a few feet from each other are one. On a ramp they may be
        further apart: an aircraft cannot follow so short a line."""
        while True:
            e = next((e for e in self.E if self.kind[e.a] == self.kind[e.b] == 'junction' and e.a != e.b and P.length(e.p) < (lanes if e.lane or e.kind == 'ramp' else less)), None)
            if e is None:
                js = [n for n in self.V if self.kind[n] == 'junction']
                X = np.array([self.V[n] for n in js]).reshape(-1, 2)
                e = next((Edge(js[i], js[j], X[[i, j]]) for i in range(len(js)) for j in np.nonzero(np.hypot(*(X[i + 1:] - X[i]).T) < 6)[0] + i + 1), None)
                if e is None:
                    return
            else:
                self.E.remove(e)
            to = self.V[e.a]
            for g in list(self.E):
                if e.b not in (g.a, g.b):
                    continue
                q = g.way(e.b).copy()
                far = np.clip(1 - P.stations(q) / 45., 0, 1)[:, None] if P.length(q) > 90 else np.linspace(1, 0, len(q))[:, None]
                q = q + far * (to - q[0])
                g.a, g.b, g.p = e.a, g.other(e.b), q
                if g.a == g.b:
                    self.E.remove(g)
            self.V.pop(e.b), self.kind.pop(e.b)

    def abreast(self, most=78.):
        """Lanes on a ramp so close beside each other that no two airliners fit
        on them are one lane: often the middle one is for the widest aircraft
        and the outer ones are never in use with it. The middle one stays, and
        of two the one with more paint."""
        lanes = [e for e in self.E if e.kind == 'ramp' and P.length(e.p) > 150]
        fine = {id(e): P.resample(e.p, 15.) for e in lanes}
        def beside(e, o):
            """How much of e has o close beside it, and on which side."""
            q, r = fine[id(e)], fine[id(o)]
            t, u = np.gradient(q, axis=0), np.gradient(r, axis=0)
            d = np.hypot(*np.moveaxis(q[:, None] - r[None], 2, 0))
            k = d.argmin(1)
            off, v = r[k] - q, u[k]
            along = np.abs((t * v).sum(1)) / np.maximum(np.hypot(*t.T) * np.hypot(*v.T), 1e-9)
            ok = (d.min(1) > 22) & (d.min(1) < most) & (along > .97)
            return ok, np.sign(t[:, 0] * off[:, 1] - t[:, 1] * off[:, 0])
        near = {}
        for e in lanes:
            lo, hi = e.p.min(0) - most, e.p.max(0) + most
            sides = np.zeros((2, len(fine[id(e)])), bool)
            for o in lanes:
                if o is e or (o.p.max(0) < lo).any() or (o.p.min(0) > hi).any() or {o.a, o.b} == {e.a, e.b}:
                    continue
                ok, side = beside(e, o)
                sides[0] |= ok & (side > 0)
                sides[1] |= ok & (side < 0)
            near[id(e)] = sides.mean(1)
        gone, self.led = 0, {n for n, es in self.by_node().items() if len(es) > 1}
        for e in sorted(lanes, key=lambda e: (near[id(e)].min(), e.seen)):  # those with one on one side only are first
            if near[id(e)].max() < .7:
                continue
            still = np.zeros(len(fine[id(e)]), bool)
            for o in self.E:
                if o is not e and id(o) in near:
                    still |= beside(e, o)[0]
            if still.mean() < .7 or not self.detour(e, P.length(e.p) + 600):
                continue
            self.E.remove(e)
            gone += 1
        while gone:  # what led only there
            at = self.by_node()
            loose = [e for e in self.E if e.kind == 'ramp' and P.length(e.p) < 300 and any(self.kind[n] == 'junction' and len(at[n]) == 1 and n in self.led for n in (e.a, e.b))]
            if not loose:
                break
            for e in loose:
                self.E.remove(e)
        if gone:
            self.dissolve()
            self.note('abreast', 'info', f'{gone} stretches of ramp lanes are less than {most:.0f} ft beside another one, too close for two airliners. They were left out, and one lane is used.')

    def detour(self, e, most):
        """Whether one can get from one end of a line to the other without it."""
        at, best, todo = self.by_node(), {e.a: 0.}, [(0., e.a)]
        while todo:
            d, n = heapq.heappop(todo)
            if n == e.b:
                return True
            for o in at[n]:
                m, c = o.other(n), d + P.length(o.p)
                if o is not e and o.kind != 'runway' and c < most and c < best.get(m, 1e9):
                    best[m] = c
                    heapq.heappush(todo, (c, m))
        return False

    def entrances(self, most=1100.):
        """A runway begins where aircraft get onto it. Where only another runway
        leads to its very end, that is the next taxiway."""
        for r in self.runways:
            for i in (0, -1):
                ns = sorted(r.nodes, key=lambda n: r.st(self.V[n])[0])
                ns = ns if i == 0 else ns[::-1]
                way = [n for n in ns if any(n in (e.a, e.b) and e.kind != 'runway' and self.kind[e.other(n)] == 'hold' for e in self.E)]
                if not way or way[0] == ns[0] or len(ns) - ns.index(way[0]) < 2:
                    continue
                d = float(np.hypot(*(self.V[ns[0]] - self.V[way[0]])))
                if d > most:
                    continue
                gone = set(ns[:ns.index(way[0])])
                self.note('starts-later', 'minor', f'No taxiway leads to one end of runway {r.id}. Aircraft get onto it {d:.0f} ft further on, and take off from there.', self.V[ns[0]])
                self.E = [e for e in self.E if e.a not in gone and e.b not in gone]
                r.nodes = [n for n in r.nodes if n not in gone]
                for n in gone:
                    self.V.pop(n), self.kind.pop(n)

    def beyond(self, e, n, arms, reach=70.):
        """A line from one of its ends, and on along what goes on most
        straight from the other: what is painted at an end can be past it."""
        p, m = e.way(n), e.other(n)
        ways = [g for g in arms.get(m, []) if g is not e and m in (g.a, g.b)]
        g = min(ways, key=lambda g: turned(-tangent(p, True), tangent(g.way(m))), default=None)
        if g is None or turned(-tangent(p, True), tangent(g.way(m))) > 40:
            return p
        q = g.way(m)
        return np.vstack([p, part(q, 0., min(reach, P.length(q)))[1:]])

    def protect(self, inner, outer):
        """Between a hold line and a runway there are only ways from the one to
        the other. Forks inside the protected area become a way each."""
        at = collections.defaultdict(list)
        for e in inner:
            at[e.a].append(e), at[e.b].append(e)
        # A place inside may also be at the end of a line outside, if that
        # reaches in without a hold point: it gets one there.
        outside = collections.defaultdict(list)
        for e in outer:
            outside[e.a].append(e), outside[e.b].append(e)
        for n in list(at):
            if n in outside and self.kind[n] == 'junction':
                # The paint may be a little further out, on each line from there.
                moved = []
                for e in outside[n]:
                    p, L = e.way(n), P.length(e.p)
                    if e not in outer or L < 12:
                        break
                    k, z = self.paint.hold(self.beyond(e, n, {**at, **outside}), 0., min(L + 15, 170.))
                    k = min(max(k, 4.), L - 4) if k is not None else k
                    q = P.at(p, np.array([k or 0.]))[0]
                    d = min((abs(r.st(q)[1]) for r in self.runways if -200 < r.st(q)[0] < r.length + 200), default=999)
                    if not k or z < 4.5 or not 70 < d < 420:
                        break
                    moved.append((e, p, k, z, q))
                if moved and len(moved) == len(outside[n]):
                    for e, p, k, z, q in moved:
                        h = self.new(q, 'hold')
                        self.hold[h] = {'seen': True, 'strength': round(z, 1), 'name': e.name}
                        self.found += 1
                        g, o = Edge(n, h, part(p, 0., k), e.name, e.lane), Edge(h, e.other(n), part(p, k, P.length(p)), e.name, e.lane)
                        g.seen = o.seen = e.seen
                        at[n].append(g), at[h].append(g)
                        outer[outer.index(e)] = o
                        for x in (e.a, e.b):
                            outside[x] = [o if v is e else v for v in outside[x]] if x != n else []
                    continue
                self.kind[n] = 'hold'
                self.hold[n] = {'seen': False, 'strength': 0, 'name': at[n][0].name}
                self.assumed += 1
        ends = [n for n in at if self.kind[n] in ('hold', 'runway')]
        ways = {}
        for a in ends:
            # The shortest ways that do not turn sharply and do not go over
            # another end.
            heap, done, i = [(0., 0, a, None, [])], set(), 0
            while heap:
                d, _, n, last, path = heapq.heappop(heap)
                if (n, id(last)) in done:
                    continue
                done.add((n, id(last)))
                if n != a and self.kind[n] in ('hold', 'runway'):
                    if a < n or (n, a) not in ways:
                        ways.setdefault(tuple(sorted((a, n))), (d, a, path))
                    continue
                for e in at[n]:
                    if e is last:
                        continue
                    q = e.way(n)
                    if last is not None and turned(-tangent(last.way(n)), tangent(q)) > 125:
                        continue
                    i += 1
                    heapq.heappush(heap, (d + P.length(q), i, e.other(n), e, path + [(e, n)]))
        out = []
        for (a, b), (d, frm, path) in sorted(ways.items()):
            p = np.vstack([path[0][0].way(path[0][1])] + [e.way(n)[1:] for e, n in path[1:]])
            p[0], p[-1] = self.V[frm], self.V[b if frm == a else a]
            p = eased(p)
            if self.kind[a] == self.kind[b] == 'runway':
                same = any(a in r.nodes and b in r.nodes for r in self.runways)
                if same:
                    continue
            if self.kind[a] == self.kind[b] == 'hold' and d > 900:
                continue
            names = collections.Counter()
            for e, _ in path:
                names[e.name] += P.length(e.p) * (1 if e.name else .01)
            g = Edge(frm, b if frm == a else a, p, names.most_common(1)[0][0], kind='protected')
            g.seen = sum(e.seen * P.length(e.p) for e, _ in path) / max(1, sum(P.length(e.p) for e, _ in path))
            q = P.resample(p, 10.)
            for r in self.runways:
                if a in r.nodes or b in r.nodes or r.inside(q, 25.).sum() > 3:
                    g.protects.append(r.id)
            if not g.protects:
                g.protects = [min(self.runways, key=lambda r: min(abs(r.st(self.V[v])[1]) for v in (a, b))).id]
            out.append(g)
        self.E = outer + out
        # The hold line before a runway from which a line goes straight on to
        # another runway is for both: there is nowhere to stop in between.
        for e in out:
            if self.kind[e.a] == self.kind[e.b] == 'runway':
                for g in out:
                    if g is not e and 'hold' in (self.kind[g.a], self.kind[g.b]) and {g.a, g.b} & {e.a, e.b}:
                        g.protects += [r for r in e.protects if r not in g.protects]
        self.thresholds()
        # Hold points that lead nowhere any more.
        while True:
            ok = self.by_node()
            bad = [n for n in self.V if self.kind[n] == 'hold' and not any(e.kind == 'protected' for e in ok[n])]
            for n in bad:
                self.kind[n] = 'junction'
                self.hold.pop(n, None)
            stray = [e for e in self.E if e.kind == 'protected' and 'hold' not in (self.kind[e.a], self.kind[e.b]) and not {self.kind[e.a], self.kind[e.b]} == {'runway'}]
            for e in stray:
                self.E.remove(e)
            if not bad and not stray:
                break
        for r in self.runways:
            r.nodes.sort(key=lambda n: r.st(self.V[n])[0])
            for a, b in zip(r.nodes, r.nodes[1:]):
                g = Edge(a, b, np.array([self.V[a], self.V[b]]), kind='runway')
                g.protects, g.seen = [r.id], 1.
                self.E.append(g)

    # Names.
    def name(self):
        """A line without a name is called what it is a part of: what goes on
        straight at its end, or what the diagram says beside it."""
        given = guess = 0
        for _ in range(4):
            at, did = self.by_node(), False
            for e in self.E:
                if e.name or e.kind == 'runway' or e.lane or P.length(e.p) > 900:
                    continue
                best = {}
                for n in (e.a, e.b):
                    u = tangent(e.way(n))
                    for o in at[n]:
                        if o is not e and o.name and o.kind != 'runway':
                            t = turned(-u, tangent(o.way(n)))
                            if t < 35:
                                best[o.name] = best.get(o.name, 0) + 40 - t + (15 if self.kind[o.other(n)] in ('hold', 'runway') else 0)
                if best:
                    e.name = max(best, key=lambda k: (best[k], k))
                    given, did = given + 1, True
            if not did:
                break
        if self.diagram and self.diagram.ok:
            for e in self.E:
                if e.name or e.kind == 'runway' or e.lane or P.length(e.p) < 60:
                    continue
                near = sorted((nearest(e.p, p)[0], w) for w, p in self.diagram.names)
                if near and near[0][0] < 90 and (len(near) < 2 or near[1][0] > near[0][0] + 40 or near[1][1] == near[0][1]):
                    e.name = near[0][1]
                    guess += 1
            self.correct()
        if given or guess:
            self.note('named', 'info', f'{given} short lines without a name were called what they continue, and {guess} what the diagram says beside them.')

    def on_lane(self, p):
        """Whether a name on the diagram stands at a lane without a name."""
        return any(e.lane and not e.name and nearest(e.p, p)[0] < 60 for e in self.E)

    def rename_parts(self, labels, again=2):
        """A name of the diagram that no line has belongs to a short taxiway
        that the map calls by an older name, or like the one it leaves."""
        more, have = False, {e.name for e in self.E if e.name}
        for w in sorted({w for w, _ in labels if len(w) > 1} - have):
            best = None
            if not any(v[0] == w[0] for v in have):
                continue  # the aprons have names of their own
            for p in [p for v, p in labels if v == w]:
                near = sorted(((nearest(e.p, p)[0], i) for i, e in enumerate(self.E) if e.kind != 'runway'))
                if not near or near[0][0] > 60:
                    continue
                e = self.E[near[0][1]]
                if not e.name or (best and best[0] <= near[0][0]):
                    continue
                part = self.together(e)
                if sum(P.length(x.p) for x in part if x.kind != 'protected') > 1600:
                    # The long taxiway itself, or a short one named after it: then nothing goes straight on.
                    part = [e] if e.kind == 'taxiway' and P.length(e.p) < 600 and w.startswith(e.name) and not self.goes_on(e) else None
                elif any(v == e.name and min(nearest(x.p, q)[0] for x in part) < 250 for v, q in labels):
                    part = None  # the diagram has that name there as well
                if part:
                    best = near[0][0], part, e.name, p
            if best:
                more = True
                for x in best[1]:
                    x.name = w
                self.note('renamed', 'info', f'The map calls a short taxiway {best[2]} where the FAA diagram has {w}. It is called {w}.', best[3])
        if more and again:  # what had that name has another one, too
            self.rename_parts(labels, again - 1)

    def together(self, e):
        """The lines with the same name that hang together with this one."""
        at, part, todo = self.by_node(), {id(e): e}, [e]
        while todo:
            x = todo.pop()
            for n in (x.a, x.b):
                if self.kind[n] == 'runway':
                    continue  # on the other side it may be called something else
                for o in at[n]:
                    if o.name == e.name and o.kind != 'runway' and id(o) not in part:
                        part[id(o)] = o
                        todo.append(o)
        return list(part.values())

    def goes_on(self, e):
        """Whether a line of the same name goes straight on at an end."""
        at = self.by_node()
        return any(o is not e and o.name == e.name and o.kind != 'runway' and turned(-tangent(e.way(n)), tangent(o.way(n))) < 35 for n in (e.a, e.b) for o in at[n])

    def between(self, labels):
        """A connector between two taxiways, K2 between J and K, that the map
        calls like the taxiway L that comes from beyond and ends there. The
        diagram has both names, each at its own part."""
        have = {e.name for e in self.E if e.name}
        for w in sorted({w for w, _ in labels if re.search(r'\d', w)} - have):
            near = [(d, i, p) for p in [p for v, p in labels if v == w] for i, e in enumerate(self.E)
                    if e.kind in ('taxiway', None) and e.name and (d := nearest(e.p, p)[0]) < 60]
            for _, i, p in sorted(near, key=lambda v: v[:2]):
                e = self.E[i]
                if w.startswith(e.name):
                    continue
                at = self.by_node()
                others = lambda n: {o.name for o in at[n] if o.name and o.name != e.name and o.kind != 'ramp'}
                same = lambda n, o: [x for x in at[n] if x is not o and x.name == e.name and x.kind != 'runway']

                def reach(on):  # what hangs together with it, as far as another taxiway
                    part, todo = {id(e): e}, [e]
                    while todo:
                        x = todo.pop()
                        for n in (x.a, x.b):
                            if self.kind[n] in ('hold', 'runway') or others(n):
                                continue
                            for o in same(n, x):
                                if id(o) not in part and on(n, o):
                                    part[id(o)] = o
                                    todo.append(o)
                    return list(part.values())
                size = lambda l: sum(P.length(x.p) for x in l)
                part = reach(lambda n, o: True)
                if size(part) > 1600:  # one that it meets has that name with more right: only the curves at its ends
                    part = reach(lambda n, o: len(at[n]) == 2 or P.length(o.p) < 350 and (others(o.a) or others(o.b)))
                ends = {v for x in part for n in (x.a, x.b) for v in others(n)}
                if size(part) > 1600 or not any(v[0] == w[0] for v in ends) or any(self.kind[n] == 'hold' for x in part for n in (x.a, x.b)):
                    continue
                own = [min(nearest(x.p, q)[0] for x in part) for v, q in labels if v == e.name]
                if not own or min(own) < 100 or len(part) == sum(x.name == e.name for x in self.E):
                    continue
                self.note('renamed', 'info', f'The map calls the connector between {" and ".join(sorted(ends)[:3])} {e.name}, like the taxiway that goes on from it. The FAA diagram has {w} there. It is called {w}.', p)
                for x in part:
                    x.name = w
                break

    def correct(self):
        """The FAA's diagram decides what a taxiway is called."""
        labels = self.diagram.names
        used = {w for w, _ in labels}
        self.renamed = {}
        groups = collections.defaultdict(list)  # connectors, by the name and the hold line
        for e in self.E:
            if e.kind == 'protected' and e.name:
                h = e.a if self.kind[e.a] == 'hold' else e.b
                groups[h].append(e)
        at = self.by_node()
        for h, es in groups.items():
            near = sorted((min(np.hypot(*(p - self.V[h])), min(nearest(e.p, p)[0] for e in es)), w) for w, p in labels)
            have = {e.name for e in es} | {e.name for e in at[h]}
            if not near or near[0][0] > 110 or near[0][1] in have:
                continue
            w = near[0][1]
            if any(d < 420 and v in have for d, v in near) or len(near) > 1 and near[1][0] < near[0][0] + 50 and near[1][1] != w:
                continue
            if len(w) < 2 and any(len(v) > 1 and v[0] == w for v in have):  # the taxiway beside it
                continue
            old = es[0].name
            for e in {id(e): e for e in es + at[h]}.values():
                if e.name == old:
                    e.name = w
            # And what goes on from the hold line on the other side, as far as the next junction.
            self.renamed[h] = (old, w)
            self.note('renamed', 'info', f'The map calls the connector {old} where the FAA diagram has {w}. It is called {w}.', self.V[h])
        self.rename_parts(labels)
        self.between(labels)
        names = {e.name for e in self.E if e.name}
        gone = sorted(names - used)
        lost = sorted(w for w in used - names if len(w) > 1)
        if getattr(self, 'chart', None) is not None:
            # A word far from every line and from all that is drawn is no name.
            def about(p):
                c = np.floor(self.photo.px(np.asarray(p, float))).astype(int)
                k, (h, w) = int(60 / self.photo.FT), self.chart.shape
                return self.chart[max(0, c[1] - k):max(0, min(h, c[1] + k)), max(0, c[0] - k):max(0, min(w, c[0] + k))].any()
            lost = [w for w in lost if any(v == w and (about(p) or min(nearest(e.p, p)[0] for e in self.E) < 120) for v, p in labels)]
        # Lanes and spots on an apron have names there too. The ramp gives those.
        apron = [w for w in lost if all(self.on_lane(p) for v, p in labels if v == w)]
        # And others of the same row, where no taxiway has that letter: Z1 beside Z2 to Z7.
        own = {w[0] for w in apron} - {v[0] for v in names}
        apron = [w for w in lost if w in apron or w[0] in own]
        if apron:
            lost = [w for w in lost if w not in apron]
            self.note('apron-names', 'info', f'The FAA diagram has names on the aprons that no taxiway has: {", ".join(apron)}. The game does not use names for lanes on a ramp.')
        if gone and len(used) > 3:
            self.note('not-on-diagram', 'minor', f'The map has taxiway names that the text of the FAA diagram has not: {", ".join(gone)}. They may have been renamed or closed.', names=gone)
        if lost:
            self.note('only-on-diagram', 'major' if len(lost) > 2 else 'minor', f'The FAA diagram has taxiway names that no mapped line has: {", ".join(lost)}.',
                      fix='If the picture shows a taxiway without a line there, it is missing in OpenStreetMap: it can be added to OpenStreetMap, or to corrections.json (see the guide).', names=lost)

    def twice(self):
        """A numbered connector is in one place. Where the map has it in two far
        apart, one of them is called something else."""
        by = collections.defaultdict(list)
        for e in self.E:
            if re.search(r'\d', e.name or ''):
                by[e.name].append(e)
        said = {n[0] for n in getattr(self.diagram, 'names', [])}
        for name, es in sorted(by.items()):
            left, parts = list(es), []
            while left:
                part_, todo = [], [left.pop()]
                while todo:
                    e = todo.pop()
                    part_.append(e)
                    near = [g for g in left if min(np.hypot(*(p - q)) for p in (g.p[0], g.p[-1]) for q in (e.p[0], e.p[-1])) < 700]
                    left = [g for g in left if g not in near]
                    todo += near
                parts.append(part_)
            mid = [np.mean([e.p.mean(0) for e in p], 0) for p in parts]
            if len(parts) < 2 or max(np.hypot(*(a - b)) for a in mid for b in mid) < 1500:
                continue
            letters, number = re.match(r'([A-Z]+)(\d+)', name).groups()
            used = {e.name for e in self.E}
            free = [f'{letters}{k}' for k in range(1, 20) if f'{letters}{k}' not in used and (f'{letters}{k}' in said or any(f'{letters}{j}' in used for j in range(k + 1, 20)))]
            for m in mid:
                self.note('name-twice', 'minor', f'The map calls connectors in {len(parts)} places {name}. One of them has another name{", perhaps " + " or ".join(free[:3]) if free else ""}: look at the FAA diagram.', m,
                          fix=f'Put into corrections.json: "names": [{{"at": [lat, lon], "name": "...", "source": "FAA airport diagram"}}], for the one that is wrong.')

    def kinds(self):
        """What is taxiway and what is apron."""
        from shapely.geometry import LineString
        for e in self.E:
            if e.kind in ('protected', 'runway', 'ramp'):
                continue
            e.kind = 'taxiway'
            if e.lane or not e.name and self.apron.intersection(LineString(e.p)).length > .6 * P.length(e.p):
                e.kind = 'ramp'
        # What is beyond the ramp has no name either.
        left = [e for e in self.E if e.kind == 'taxiway' and not e.name]
        for e in left:
            if all(self.kind[n] != 'hold' for n in (e.a, e.b)):
                e.kind = 'ramp'
        # A taxiway without a designator that comes from a runway.
        n = sum(P.length(e.p) for e in self.E if e.kind in ('taxiway', 'protected') and not e.name)
        if n:
            self.note('unnamed', 'minor', f'{n:.0f} ft of taxiway have no name in any source; clearances leave them out.')

    def connect(self):
        """Everything has to be reachable. Parts that are not are left out, and said so."""
        at = self.by_node()
        seen, parts = set(), []
        for n in self.V:
            if n in seen:
                continue
            part_, todo = {n}, [n]
            while todo:
                x = todo.pop()
                for e in at[x]:
                    y = e.other(x)
                    if y not in part_:
                        part_.add(y)
                        todo.append(y)
            seen |= part_
            parts.append(part_)
        if len(parts) < 2:
            return
        size = lambda s: sum(P.length(e.p) for e in self.E if e.a in s)
        parts.sort(key=size, reverse=True)
        keep = parts[0]
        known = {e.name for e in self.E if e.a in keep}
        lost = []
        for s in parts[1:]:
            ft = size(s)
            rs = [r for r in self.runways if any(n in s for n in r.nodes)]
            for r in rs:
                self.note('runway-cut-off', 'blocker', f'Runway {r.id} is not connected with the rest of the airport in the mapped taxiways.', self.V[r.nodes[0]])
            if ft > 100 and not rs:
                names = sorted({e.name for e in self.E if e.a in s and e.name})
                lost.append((ft, [n for n in names if n not in known], self.V[next(iter(s))]))
            self.E = [e for e in self.E if e.a not in s]
            for n in s:
                self.V.pop(n), self.kind.pop(n)
        if lost:
            # A taxiway that is nowhere else is missed; a piece of one that is
            # there, or a line on an apron, is not.
            names = sorted({n for _, v, _ in lost for n in v})
            lost.sort(key=lambda v: -v[0])
            self.note('island', 'major' if names else 'minor', f'{sum(v[0] for v in lost):.0f} ft of mapped lines in {len(lost)} place{"s" * (len(lost) > 1)}{" (" + ", ".join(names) + ")" if names else ""} are not connected with the other taxiways, and were left out.', lost[0][2],
                      places=[self.back(q) for _, _, q in lost])
        self.runways = [r for r in self.runways if all(n in self.V for n in r.nodes)]
