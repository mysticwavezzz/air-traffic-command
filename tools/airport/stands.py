"""Where aircraft park, and the lines that lead there.

A gate in the map is a door. Where the aircraft stands follows from the face
of the building, the end of the jet bridge and the paint of the lead-in line.
What of these was found says how sure the place is.
"""
import collections
import math
import re

import numpy as np
from shapely import STRtree
from shapely.geometry import LineString, Point, Polygon
from shapely.ops import nearest_points, unary_union

from . import paint as P
from .field import Edge, nearest, part, rounded, tangent, turned

BACK = 88.    # from the face of the building to the middle of the aircraft
APART = 78.   # between two stands in use at the same time, at least
REACH = 1000. # how far from a stand to the lane that serves it


def unit(v):
    return v / max(1e-9, float(np.hypot(*v)))


def right(v):
    return np.array([v[1], -v[0]])


class Stands:
    def __init__(self, field):
        self.f, self.leads = field, []
        self.walls = [b['g'].simplify(3) for b in field.buildings]
        self.tree = STRtree(self.walls)
        self.solid = unary_union([w.buffer(0) for w in self.walls]) if self.walls else Polygon()

    def face(self, q):
        """The wall next to a gate: the place on it, and which way is out."""
        best = None
        for i in self.tree.query(Point(q).buffer(170)):
            w = self.walls[i]
            if w.area < 2500:
                continue
            d = w.exterior.distance(Point(q))
            if best is None or d < best[0]:
                best = (d, w)
        if best is None:
            return None
        w = best[1]
        c = np.array(nearest_points(w.exterior, Point(q))[0].coords[0])
        # The wall as a whole, not a corner of a doorway: what is within 60 ft of there.
        r = np.array(w.exterior.simplify(12).coords)
        s = [(nearest(r[i:i + 2], c)[0] - .12 * min(150, np.hypot(*(r[i + 1] - r[i]))), i) for i in range(len(r) - 1)]
        i = min(s)[1]
        n = unit(right(r[i + 1] - r[i]))
        c = nearest(r[i:i + 2], q)[2]
        if w.contains(Point(c + n * 8)):
            n = -n
        return c, n, w

    def gates(self):
        f = self.f
        found = []
        seen = {}
        for g in f.gates:
            ref = re.sub(r'[^A-Z0-9]', '', g['ref'])[:5]
            if ref and ref in seen and np.hypot(*(seen[ref] - g['p'])) < 400:
                continue
            seen[ref or str(len(seen))] = g['p']
            x = self.face(g['p'])
            if x is None:
                f.note('gate-no-building', 'minor', f'Gate {ref or "without a number"} is more than 170 ft from any building; it was left out.', g['p'])
                continue
            c, n, w = x
            along = right(n)
            door = None
            for b in f.bridges:
                d = np.hypot(*(b - g['p']).T)
                if d.min() < 60:
                    out = (b - c) @ n
                    k = int(out.argmax())
                    if out[k] > 25 and (door is None or d.min() < door[0]):
                        door = (d.min(), b[k])
            lateral = 0.
            if door is not None:  # the aircraft's left side is at the bridge, seen from its tail
                lateral = float((door[1] - c) @ along) - 8 if abs((door[1] - c) @ along) < 110 else 0.
            found.append({'ref': ref, 'gate': g['p'], 'wall': c, 'out': n, 'along': along, 'side': lateral, 'bridge': door is not None, 'w': w})
        # Each looks for the painted line to its stand, the clearest first.
        for x in found:
            x['tries'] = self.lead(x)
        order = sorted(range(len(found)), key=lambda i: -found[i]['tries'][0][0])
        taken = []
        used = collections.Counter()
        for i in order:
            x = found[i]
            for q, at, out, seen_ in x['tries']:
                if all(np.hypot(*(at - o)) >= APART for o in taken):
                    break
            else:
                f.note('gate-no-room', 'minor', f'Gate {x["ref"] or "without a number"} has no room for an aircraft of its own beside the stands next to it. It was left out.', x['gate'])
                x['at'] = None
                continue
            taken.append(at)
            x.update(at=at, dir=out, seen=seen_)
        f.stands = {}
        for x in found:
            if x.get('at') is None:
                continue
            id = x['ref'] or 'G'
            if not x['ref'] or id in f.V:
                used[id] += 1
                while f'{id}{"" if not x["ref"] else "_"}{used[id]}' in f.V:
                    used[id] += 1
                id = f'{id}{"" if not x["ref"] else "_"}{used[id]}'
            self.attach(id, x['at'], x['dir'], 'terminal', f'Gate {x["ref"]}' if x['ref'] else 'Terminal stand', x['seen'], x['bridge'])

    def lead(self, x):
        """Lines from the wall outwards that could be this gate's, best first:
        (score, where the aircraft stands, which way is out, paint)."""
        f, paint = self.f, self.f.paint
        d = np.arange(20., 170., 5.)
        out = []
        for a in range(-40, 41, 5):
            t = math.radians(a)
            u = x['out'] * math.cos(t) + x['along'] * math.sin(t)
            m = right(u)
            for s in np.arange(-66, 67, 3.):
                foot = x['wall'] + x['along'] * (x['side'] + s)
                p = foot + u * d[:, None]
                o = np.arange(-12, 12.1, 1.)
                v = paint.sample(paint.line, p[:, None] + o[None, :, None] * m)
                on = v[:, 10:15].max(1) - np.median(v, 1) > 9
                run = float(on.mean())
                at = foot + u * BACK / max(.75, math.cos(t))
                if self.solid.distance(Point(at)) < 38:
                    continue
                score = run - abs(s) * (.004 if x['bridge'] else .0025) - abs(a) * .006 - (.15 if a else 0)
                out.append((score, at, u, run))
        if not out:
            out = [(-1., x['wall'] + x['out'] * BACK, x['out'], 0.)]
        out.sort(key=lambda v: -v[0])
        if out[0][3] < .5:  # no paint: straight out of the building
            straight = [v for v in out if np.dot(v[2], x['out']) > .999]
            out = sorted(straight, key=lambda v: -(v[0] - v[3])) or out
        return out[:400]

    def attach(self, id, at, out, area, label, seen, bridge=False, basis=None):
        """Joins a stand to the lane behind it."""
        f = self.f
        if id in getattr(f, 'dropped', ()):
            f.withheld.append(id)
            return False
        way = self.way(at, out, sum(x[0] == id for x in getattr(f, 'other_way', [])))
        if way is None:
            f.note('stand-cut-off', 'minor', f'No way over the apron was found from stand {id} to a taxiway. It was left out.', at)
            return False
        f.new(at, 'parking', id)
        p, e, s = way
        n = self.split(e, s)
        p[-1] = f.V[n]
        g = Edge(id, n, p, lane=True, kind='ramp', mapped=False)
        g.seen = f.paint.seen(p)
        f.E.append(g)
        f.stands[id] = {'area': area, 'label': label, 'paint': round(float(seen), 2), 'bridge': bool(bridge),
                        'basis': basis or ('surveyed' if seen >= .5 else 'approximate')}
        return True

    def split(self, e, s):
        """A place on a line; one that is there already if it is near."""
        f, n = self.f, P.length(e.p)
        for x, d in ((e.a, s), (e.b, n - s)):
            if d < 10 and f.kind[x] == 'junction':
                return x
        s = min(max(s, 6.), n - 6.)
        m = f.new(P.at(e.p, np.array([s]))[0])
        f.label[m] = 'keep'
        for a, b, q in ((e.a, m, part(e.p, 0, s)), (m, e.b, part(e.p, s, n))):
            g = Edge(a, b, q, e.name, e.lane, e.mapped, e.kind)
            g.seen, g.protects = e.seen, e.protects
            f.E.append(g)
        f.E.remove(e)
        return m

    def way(self, at, out, skip=0):
        """Straight back from the stand to the first lane, or else to the
        nearest one that no building is in front of."""
        f = self.f
        es = [e for e in f.E if e.kind in ('taxiway', 'ramp') and e.a not in f.stands and e.b not in f.stands and P.length(e.p) > 5]
        lines = [LineString(e.p) for e in es]
        tree = STRtree(lines)
        all_ = []
        for a in (0, -8, 8, -16, 16, -25, 25, -35, 35):
            t = math.radians(a)
            u = out * math.cos(t) + right(out) * math.sin(t)
            turn = at + out * 60  # it is pushed back straight before it turns
            ray = LineString([turn, turn + u * REACH])
            hit = None
            for i in tree.query(ray):
                x = ray.intersection(lines[i])
                for g in [] if x.is_empty else getattr(x, 'geoms', [x]):
                    c = np.array(g.coords[0])
                    d = float(np.hypot(*(c - turn)))
                    if hit is None or d < hit[0]:
                        hit = (d, i, c)
            if hit is None:
                continue
            l = np.array([at, turn, hit[2]])
            if not self.free(l[1:], 40):
                continue
            cost = hit[0] + abs(a) * 9
            cost += 350 * sum(LineString(l).crosses(o) for o in self.leads)
            all_.append((cost, l, es[hit[1]], hit[2]))
        if len(all_) <= skip or min(v[0] for v in all_) > 500:
            for i in tree.query(Point(at).buffer(420)):
                d, s, c = nearest(es[i].p, at + out * 60)
                l = np.array([at, at + out * 60, c])
                if turned(out, c - l[1]) < 100 and self.free(l[1:], 40):
                    cost = d + 1.2 * turned(out, c - l[1]) + 60
                    cost += 350 * sum(LineString(l).crosses(o) for o in self.leads)
                    all_.append((cost, l, es[i], c))
        # The best, and for another try the best that comes to another place.
        all_.sort(key=lambda v: v[0])
        kinds = []
        for v in all_:
            if all(np.hypot(*(v[3] - o[3])) > 60 for o in kinds):
                kinds.append(v)
        if len(kinds) <= skip:
            return None
        _, l, e, c = kinds[skip]
        self.leads.append(LineString(l))
        return rounded(l, 90), e, nearest(e.p, c)[1]

    def free(self, l, side):
        g = LineString(l)
        if self.solid.intersects(g.buffer(side)) and self.solid.distance(Point(l[-1])) > side:
            return False
        return all(g.distance(Point(self.f.V[s])) > 55 for s in self.f.stands)

    def others(self):
        """Ends of mapped lines on an apron: places where aircraft park, though
        no source says what they are called."""
        f = self.f
        at = f.by_node()
        near = lambda p, d: self.solid.distance(Point(p)) < d
        n = 0
        ends = [x for x in f.V if f.kind[x] == 'junction' and len(at[x]) == 1 and at[x][0].kind in ('ramp', 'taxiway')]
        ends.sort(key=lambda x: (-round(f.V[x][1] / 200), f.V[x][0]))
        for x in ends:
            p, e = f.V[x], at[x][0]
            inside = f.apron.distance(Point(p)) < 30 or near(p, 180)
            if not inside or P.length(e.p) < 40:
                if e.name and P.length(e.p) > 150 and f.kind[e.other(x)] != 'hold':
                    f.note('dead-end', 'info', f'Taxiway {e.name} ends in the map without leading anywhere.', p)
                continue
            if any(np.hypot(*(f.V[s] - p)) < (90 if v['area'] == 'ga' else 400) for s, v in f.stands.items()):
                continue  # beside a gate it is a part of the lines to the gates
            n += 1
            id = f'GA{n}'
            if id in getattr(f, 'dropped', ()):
                f.withheld.append(id)
                continue
            while id in f.V:
                n += 1
                id = f'GA{n}'
            f.V[id], f.kind[id] = f.V.pop(x), f.kind.pop(x) and 'parking'
            e.a, e.b = (id if e.a == x else e.a), (id if e.b == x else e.b)
            m = P.length(e.p)
            f.stands[id] = {'area': 'ga', 'label': f'General aviation {n}', 'paint': round(e.seen, 2), 'bridge': False, 'basis': 'approximate'}
            if e.kind == 'taxiway':  # its last part is the parking place
                q = e.way(e.other(id))
                if m > 260:
                    k = self.split(e, 130. if e.a == id else m - 130)
                    e = next(g for g in f.E if id in (g.a, g.b))
                e.kind, e.name, e.lane = 'ramp', '', True
        if n:
            f.note('unnumbered', 'info', f'{n} parking places are ends of mapped lines on an apron. Their numbers (GA1 and so on) are ours; no source has any.')

    def check(self):
        f = self.f
        if not f.stands:
            f.note('no-stands', 'blocker', 'No source has a gate or a parking place at this airport, so there is nowhere to taxi to or from.')
        guess = [s for s, v in f.stands.items() if v['basis'] == 'approximate' and v['area'] == 'terminal']
        if guess:
            f.note('stand-place', 'minor', f'{len(guess)} of {sum(v["area"] == "terminal" for v in f.stands.values())} gates have no lead-in line that shows on the photograph. Their stands follow from the building and the jet bridge: {", ".join(sorted(guess)[:40])}.')


def build(field):
    s = Stands(field)
    field.stands = {}
    s.gates()
    s.others()
    s.check()
    return s
