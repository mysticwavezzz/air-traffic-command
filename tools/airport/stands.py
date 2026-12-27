"""Where aircraft park, and the lines that lead there.

A gate in the map is a door. Where the aircraft stands follows from the face
of the building, the end of the jet bridge and the paint of the lead-in line.
What of these was found says how sure the place is.
"""
import collections
import heapq
import math
import os
import re

import numpy as np
import shapely
from scipy import ndimage as nd
from scipy.optimize import linear_sum_assignment
from shapely import STRtree
from shapely.geometry import LineString, Point, Polygon
from shapely.ops import nearest_points, unary_union

from . import aircraft, paint as P
from .field import Edge, nearest, part, rounded, tangent, turned

BACK = 88.    # from the face of the building to the middle of the aircraft
NOSE = 50.    # from the wall: an aircraft that stands askew is turned about its nose
APART = 78.   # between two stands in use at the same time, at least
CELL = 8.     # ft: the grid on which the lines to the stands are routed
SPAN = 380.   # ft around a stand that they may use
KEEP = 8.  # ft around another stand's point that a lane may not cross (its own cell and the next)
ANGLES = tuple(range(-50, 51, 5))  # degrees that a stand may lie askew to its wall
REACH = 560.  # ft: how far a straight line from a stand may go to its taxilane
ROOM = 42.  # ft that such a line keeps from the middle of another stand
MEET = 28.  # ft: two places on a taxilane are not closer than this, or no aircraft can follow the line
NEAR = 48.  # ft within which a lane pays more to pass another stand


def unit(v):
    return v / max(1e-9, float(np.hypot(*v)))


def right(v):
    return np.array([v[1], -v[0]])


def gate_name(ref):
    """The number of a gate as it is written there. The map may have the numbers
    of all its positions in one: "G11;G11A" is G11."""
    ref = re.sub(r'^GATE\b', '', re.split(r'[;,/&+|]', ref.strip().upper())[0].strip())
    return re.sub(r'[^A-Z0-9]', '', ref)[:5]


class Stands:
    def __init__(self, field):
        self.f, self.leads, self.ok, self.painted = field, [], None, None
        self.over = False  # whether a line may go over another stand's: only if there is no other way
        self._lines, self._dear = None, []  # worked out once, see lines() and route()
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
        # Out is where there is less of the building, beyond a notch or a doorway too.
        inside = [sum(w.contains(Point(c + n * k * d)) for d in (8, 20, 35, 50, 70)) for k in (1, -1)]
        if inside[0] > inside[1]:
            n = -n
        return c, n, w

    def gates(self):
        f = self.f
        found = []
        seen = {}
        for g in f.gates:
            ref = gate_name(g['ref'])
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
        # Each looks for the evidence of its stand. The photograph does not
        # change from one round to the next, so what was found is kept.
        kept = getattr(self.f.photo, 'leads_kept', None)
        if kept is None:
            kept = self.f.photo.leads_kept = {}
        for x in found:
            x['key'] = (*np.round([*x['wall'], *x['out'], x['side']], 2).tolist(), bool(x['bridge']))
        new = [x for x in found if x['key'] not in kept]
        for x, v in zip(new, aircraft.spread(lambda i: self.lead(new[i]), len(new))):
            kept[x['key']] = v
        for x in found:
            x['table'] = kept[x['key']]
        f.stands = {}
        self.parked(found)
        found = self.mapped(found)
        for row in self.rows(found):
            self.row(row)
        order = sorted(range(len(found)), key=lambda i: -found[i]['tries'][0][0] if found[i]['tries'] else 99.)
        taken = [(f.V[k], APART) for k in f.stands]
        used = collections.Counter()
        for i in order:
            x = found[i]
            id = x['ref'] or 'G'
            if not x['ref'] or id in f.V:
                used[id] += 1
                while f'{id}{"" if not x["ref"] else "_"}{used[id]}' in f.V:
                    used[id] += 1
                id = f'{id}{"" if not x["ref"] else "_"}{used[id]}'
            # The first place that has room and a way over the apron, for this gate.
            name = f'Gate {x["ref"]}' if x['ref'] else 'the stand without a number'
            routed, why, tried = None, None, 0
            free = [v for v in x['tries'] if all(np.hypot(*(v[1] - o)) >= r for o, r in taken)]
            tried = len(free)
            # Straight out from any of its places is better than a bend from the first.
            for bend, most, self.over in ((0, 40, False), (45, 6, False), (95, 6, False), (95, 6, True)):
                for q, at, out, seen_ in free[:most]:
                    if self.plain(at, out, set(), bend) is not None:
                        routed = (at, out, seen_)
                        break
                    why = getattr(self, 'why', None) or 'enclosed'
                    if q > 19 and bend == 0 and self.plain(at, out, set(), 60) is not None:
                        routed = (at, out, seen_)  # an aircraft stood here, so this is the place
                        break
                if routed is not None:
                    break
            if routed is None and tried:  # nothing plain: the grid, for the best place that has room
                for q, at, out, seen_ in x['tries'][:40]:
                    if all(np.hypot(*(at - o)) >= r for o, r in taken):
                        if self.route(at, out, set()) is not None:
                            routed = (at, out, seen_)
                        why = getattr(self, 'why', None)
                        break
            if routed is None:
                if why is None:
                    f.note('gate-no-room', 'minor', f'{name.capitalize()} has no room for an aircraft of its own beside the stands next to it. It was left out.', x['gate'])
                else:
                    text = {'outside': 'it is off the photograph', 'no-pavement': 'no pavement or paint is seen next to it', 'enclosed': 'buildings, other stands and lines walls it in'}.get(why, 'the checks found no way')
                    f.note('stand-cut-off', 'minor', f'No way over the apron was found from {name} to a taxiway: {text}. It was left out.', x['gate'])
                continue
            at, out, seen_ = routed
            z = x.get('plane')
            taken.append((at, max(APART, z[3] * .45 + 39) if z is not None and at is x['tries'][0][1] else APART))
            self.attach(id, at, out, 'terminal', f'Gate {x["ref"]}' if x['ref'] else 'Terminal stand', seen_, x['bridge'])
            self.over = False

    def lead(self, x):
        """How much speaks for each line from the wall outwards that could be
        this gate's paint: by angle and by place along the wall."""
        paint = self.f.paint
        d = np.arange(10., 230., 5.)
        o = np.arange(-24., 24.1, 1.5)
        mid, near = abs(o) <= 3, abs(o) <= 12
        # Seen from the terminal the bridge is on the aircraft's left, so the aircraft is beside the door.
        usual = 0. if x['bridge'] else -26.
        s = np.arange(-75., 66.1, 3.)
        score, clue = np.full((len(ANGLES), len(s)), -np.inf), np.zeros((len(ANGLES), len(s)))
        for j, a in enumerate(ANGLES):
            u, at = self.spot(x, a, s)
            foot = x['wall'] + x['out'] * NOSE + x['along'] * (x['side'] + s)[:, None]
            q = foot[:, None, None] + u * (d - NOSE)[None, :, None, None] + o[None, None, :, None] * right(u)
            v = paint.sample(paint.line, q)
            run = (v[..., mid].max(2) - np.median(v[..., near], 2) > 9)[:, 2:].mean(1)
            free = np.array([self.solid.distance(Point(q_)) >= 38 for q_ in at])
            score[j] = np.where(free, run - abs(s - usual) * (.004 if x['bridge'] else .003), -np.inf)
            clue[j] = run
        return s, score, clue

    def parked(self, found):
        """Gives each gate the aircraft that stood at it on the day of the
        photograph. Nothing says better where its stand is, and at what angle."""
        ph = self.f.photo
        kept = getattr(ph, 'planes_kept', None)
        key = [tuple(np.round([*x['wall'], *x['out']], 1).tolist()) for x in found]
        if kept is None or kept[0] != key:
            kept = ph.planes_kept = (key, aircraft.parked(ph, [(x['wall'], x['out']) for x in found], self.solid, self.f.bridges))
        planes = [v for v in kept[1] if self.solid.distance(Point(v[1] + v[2] * v[3] * .4)) >= 38]
        for x in found:
            x['plane'] = None
        if not planes or not found:
            return
        cost = np.full((len(found), len(planes)), 1e4)
        for i, x in enumerate(found):
            door = x['wall'] + x['out'] * NOSE + x['along'] * (x['side'] - (0 if x['bridge'] else 26))
            for k, (z, p, u, L) in enumerate(planes):
                d = float(np.hypot(*(p - door)))
                if d < 135 and (p - x['wall']) @ x['out'] > 0:
                    cost[i, k] = d
        for i, k in zip(*linear_sum_assignment(cost)):
            if cost[i, k] < 1e4:
                found[i]['plane'] = planes[k]

    def spot(self, x, a, s):
        """Which way is out at an angle to the wall, and where the aircraft stands."""
        t = math.radians(a)
        u = x['out'] * math.cos(t) + x['along'] * math.sin(t)
        return u, x['wall'] + x['out'] * NOSE + x['along'] * (x['side'] + np.atleast_1d(s))[:, None] + u * (BACK - NOSE)

    def mapped(self, found):
        """A line of the map that ends in front of a gate is the way to its
        stand: the aircraft stands on it, at its usual distance from the wall.
        Returns the gates that have none."""
        f, at = self.f, self.f.by_node()
        pairs = []
        for n in f.V:
            if f.kind[n] != 'junction' or len(at[n]) != 1 or at[n][0].kind not in ('ramp', 'taxiway') or P.length(at[n][0].p) < 40:
                continue
            p = at[n][0].way(at[n][0].other(n))
            u = unit(p[-1] - P.at(p, np.array([max(0., P.length(p) - 30)]))[0])
            hit = self.solid.boundary.intersection(LineString([p[-1] - u * 60, p[-1] + u * 260]))
            if hit.is_empty:
                continue
            h = np.array(nearest_points(hit, Point(p[-1] - u * 60))[0].coords[0])
            place = h - u * BACK
            if self.solid.distance(Point(place)) < 38:
                continue
            for i, x in enumerate(found):
                d = float(np.hypot(*(x['wall'] - h)))
                if d < 100 and u @ x['out'] < -.6:
                    pairs.append((d, i, n, place, -u))
        pairs.sort(key=lambda v: v[0])
        done, ends, taken = set(), set(), []
        for d, i, n, place, out in pairs:
            x = found[i]
            id = x['ref']
            if i in done or n in ends or not id or id in f.V or id in getattr(f, 'dropped', ()) or any(y[0] == id for y in getattr(f, 'other_way', [])):
                continue
            if any(np.hypot(*(place - o)) < APART for o in taken):
                continue
            e = at[n][0]
            o = e.other(n)
            p = e.way(o)
            s = nearest(p, place)
            if P.length(p) - s[1] > 2:  # it is drawn up to the wall
                if s[1] < 60:
                    continue
                p = part(p, 0., s[1])
            p = np.vstack([p, place]) if np.hypot(*(p[-1] - place)) > 1 else np.vstack([p[:-1], place])
            if len(p) < 2 or P.length(p) < 70:
                continue
            f.E.remove(e)
            g = Edge(id, o, p[::-1], lane=True, kind='ramp', mapped=True)
            f.V.pop(n), f.kind.pop(n), f.label.pop(n, None)
            f.new(place, 'parking', id)
            if P.length(p) > 330:  # only its last part is the way to the stand
                f.E.append(g)
                k = self.split(g, 240.)
                for q in f.E:
                    if k in (q.a, q.b) and id not in (q.a, q.b):
                        q.name, q.lane, q.kind, q.seen = e.name, e.lane, e.kind, e.seen
                g = next(q for q in f.E if id in (q.a, q.b))
            else:
                f.E.append(g)
            g.seen = f.paint.seen(g.p)
            f.stands[id] = {'area': 'terminal', 'label': f'Gate {id}', 'paint': round(float(g.seen), 2), 'bridge': bool(x['bridge']), 'basis': 'surveyed'}
            self._lines = None
            self.leads.append(LineString(g.p))
            self._dear.append(P.resample(g.p, 4.))
            done.add(i), ends.add(n), taken.append(place)
        return [x for i, x in enumerate(found) if i not in done]

    def roads(self):
        """Service roads that the map calls taxilanes: unnamed, long, and no
        wider than a truck needs nearly all the way. No aircraft goes there."""
        from . import ground
        f = self.f
        self.roll()
        far, FT = None, f.photo.FT
        for e in [e for e in f.E if e.kind == 'ramp' and not e.name and e.a not in f.stands and e.b not in f.stands and P.length(e.p) > 400]:
            if far is None:
                far = f.photo.once.get('far')
                if far is None:
                    far = f.photo.once['far'] = ground.distance(~(f.photo.once['grey'] & ~f.photo.grass)) * FT
            x = np.round(f.photo.px(P.resample(e.p, 6.))).astype(int)
            wide = [far[max(0, b - 6):b + 7, max(0, a - 6):a + 7].max(initial=0.) for a, b in x]
            if np.percentile(wide, 60) > 14:
                continue
            f.E.remove(e)
            f.note('road', 'minor', 'A line that the map calls a taxilane runs on a narrow service road. It was left out.', e.p[len(e.p) // 2])
            at = f.by_node()
            for n in {e.a, e.b}:
                if not at.get(n) and f.kind.get(n) == 'junction':
                    f.V.pop(n), f.kind.pop(n), f.label.pop(n, None)
        self._lines = None

    def prune(self):
        """Short lines of the map on an apron that end at nothing."""
        f, gone = self.f, 0
        while True:
            at = f.by_node()
            e = next((at[n][0] for n in f.V if f.kind[n] == 'junction' and len(at[n]) == 1 and at[n][0].kind == 'ramp' and P.length(at[n][0].p) < 420), None)
            if e is None:
                break
            f.E.remove(e)
            for n in (e.a, e.b):
                if len(at[n]) == 1:
                    f.V.pop(n), f.kind.pop(n), f.label.pop(n, None)
            gone += 1
        if gone:
            f.note('stub', 'info', f'{gone} short lines of the map end on an apron where no gate is. They were left out.')

    def rows(self, found):
        """The gates along one wall."""
        left, out = list(range(len(found))), []
        while left:
            row, todo = [], [left.pop(0)]
            while todo:
                i = todo.pop()
                row.append(i)
                a = found[i]
                near = [j for j in left if a['out'] @ found[j]['out'] > .99 and abs((found[j]['wall'] - a['wall']) @ a['out']) < 45
                        and np.hypot(*(found[j]['wall'] - a['wall'])) < 330]
                left = [j for j in left if j not in near]
                todo += near
            out.append([found[i] for i in row])
        return out

    def row(self, xs):
        """Aircraft along one wall stand side by side at the same angle, each at
        its own gate and in the order of the gates. The places that together
        have the most evidence are the ones; none is taken by a neighbour."""
        S = xs[0]['table'][0]
        for x in xs:  # where the aircraft at it crosses the line of the noses, and how askew it is
            if x['plane'] is not None:
                _, p, u, L = x['plane']
                x['askew'] = math.degrees(math.atan2(float(u @ x['along']), float(u @ x['out'])))
                q = p + u * ((NOSE - (p - x['wall']) @ x['out']) / max(.3, float(u @ x['out'])))
                x['cross'] = float((q - x['wall']) @ x['along']) - x['side']
        got = [np.array([max(-1., x['table'][1][j].max()) for x in xs]).sum() - len(xs) * (abs(a) * .012 + (.2 if a else 0)) for j, a in enumerate(ANGLES)]
        got = [v - sum(min(1., abs(x['askew'] - a) / 15) for x in xs if x['plane'] is not None) for v, a in zip(got, ANGLES)]
        j = int(np.argmax(got))
        g = xs[0]['along']
        xs = sorted(xs, key=lambda x: float(x['wall'] @ g) + x['side'])
        at = [float(x['wall'] @ g) + x['side'] + S * float(x['along'] @ g) for x in xs]
        val = [np.where(np.isfinite(x['table'][1][j]), x['table'][1][j], -3.) for x in xs]
        val = [v if x['plane'] is None else np.where(abs(S - np.clip(x['cross'], S[0], S[-1])) < 4, 3., -3.) for x, v in zip(xs, val)]
        best, back = [val[0]], []
        for i in range(1, len(xs)):
            gap = at[i][:, None] - at[i - 1][None]
            v = best[-1][None] - 40. * (gap < APART / math.cos(math.radians(ANGLES[j])))
            back.append(v.argmax(1))
            best.append(v.max(1) + val[i])
        k = int(best[-1].argmax())
        pick = [k]
        for b in back[::-1]:
            pick.append(int(b[pick[-1]]))
        for x, k in zip(xs, pick[::-1]):
            _, score, clue = x['table']
            tries = []
            if x['plane'] is not None:
                z, p, u, L = x['plane']
                tries = [(20. + z, p + u * L * .4, u, 1.)]
            for jj in sorted(range(len(ANGLES)), key=lambda v: (v != j, abs(ANGLES[v]))):
                if jj != j and ANGLES[jj] and abs(ANGLES[jj]) > 15:
                    continue
                u, ps = self.spot(x, ANGLES[jj], S)
                for i in range(len(S)):
                    if np.isfinite(score[jj, i]):
                        first = 10. if jj == j and i == k else 0.
                        tries.append((first + score[jj, i] - (0 if jj == j else .5), ps[i], u, float(clue[jj, i])))
            tries.sort(key=lambda v: -v[0])
            # Places next to each other are one try.
            some = []
            for v in tries:
                if all(np.hypot(*(v[1] - w[1])) > 11 for w in some):
                    some.append(v)
                if len(some) > 30:
                    break
            x['tries'] = some

    def attach(self, id, at, out, area, label, seen, bridge=False, basis=None):
        """Joins a stand to the lane behind it."""
        f = self.f
        if id in getattr(f, 'dropped', ()):
            f.withheld.append(id)
            return False
        way = self.way(at, out, sum(x[0] == id for x in getattr(f, 'other_way', [])))
        if way is None:
            why = {'outside': 'the stand is off the photograph', 'no-pavement': 'no pavement or paint is seen next to it', 'enclosed': 'it is walled in by buildings, other stands and lines'}.get(getattr(self, 'why_last', ''), 'the checks found no way')
            f.note('stand-cut-off', 'minor', f'No way over the apron was found from stand {id} to a taxiway: {why}. It was left out.', at)
            return False
        f.new(at, 'parking', id)
        p, e, s = way
        n = self.split(e, s)
        p[-1] = f.V[n]
        g = Edge(id, n, p, lane=True, kind='ramp', mapped=False)
        g.seen = f.paint.seen(p)
        self._lines = None
        f.E.append(g)
        f.stands[id] = {'area': area, 'label': label, 'paint': round(float(seen), 2), 'bridge': bool(bridge),
                        'basis': basis or ('surveyed' if seen >= .5 else 'approximate')}
        return True

    def split(self, e, s):
        """A place on a line; one that is there already if it is near."""
        self._lines = None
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

    def failed(self, why):
        self.why = why
        return None

    def roll(self):
        """Where an aircraft can roll: what the photograph shows as pavement or
        as paint, near a line of the map or an apron, and not a building."""
        if self.ok is None:
            from . import ground
            f, ph = self.f, self.f.photo
            lines = [e.p for e in f.E if e.kind != 'runway']
            # Each round of repairs asks again, and the photograph is still the same.
            once = getattr(ph, 'once', None) or ground.first(f, ground.mask(ph, lines, 56))
            # Ground near a building is apron where aircraft park, even where no line or apron is mapped.
            if 'near' not in once:
                once['near'] = ground.distance(once['walls']) * ph.FT < 260 if once['walls'].any() else once['walls']
                once['wide'] = nd.binary_dilation(once['walls'], iterations=max(1, round(12 / ph.FT)))
            near, walls = once['near'], once['wide']
            # The paint never changes, so its zone is worked out once.
            if getattr(ph, 'paint_zone', None) is None:
                ph.paint_zone = nd.binary_dilation(f.paint.line > 9, iterations=2)
                # Dry grass is yellow too. What is wide and has not the colour of
                # pavement is grass and no paint, unless the FAA draws pavement there.
                odd = ~once['grey'] & (ph.colour[0] > 1.4 * once['look']['saturation'])
                deep = ground.distance(~odd) * ph.FT > 12
                ph.grass = (ground.distance(deep) * ph.FT < 14) & odd & ~once['chart'] if deep.any() else deep
            paint_ = ph.paint_zone & ~ph.grass
            close = once['apron'] | ground.mask(ph, lines, 56 + 180) | near
            self.ok = (once['grey'] | paint_ | once['chart']) & close & ~walls & ~ph.grass
            self.painted = paint_
        return self.ok

    def way(self, at, out, skip=0):
        """The line from a stand to the first taxiway or ramp line that it can
        reach over the pavement. skip takes the next best one, for another try."""
        used = set()
        for _ in range(skip + 1):
            r = self.plain(at, out, used) or self.route(at, out, {k for k in used if isinstance(k, int)})
            if r is None:
                self.why_last = self.why
                return None
            used.add(r[3])
        self.leads.append(LineString(r[0]))
        self._dear.append(P.resample(np.asarray(r[0], float), 4.))
        return r[:3]

    def clear(self, p, at):
        """Whether an aircraft can roll along a line: it is paved, and nothing
        stands in the way. The first feet are the stand itself."""
        f = self.f
        q = P.resample(p, 6.)
        ok = self.roll()
        px = np.round(f.photo.px(q)).astype(int)
        inside = (px[:, 0] >= 0) & (px[:, 1] >= 0) & (px[:, 0] < ok.shape[1]) & (px[:, 1] < ok.shape[0])
        if not inside.all():
            return False
        go = np.hypot(*(q - at).T) > 60
        if not go.any():
            return True
        if ok[px[go, 1], px[go, 0]].mean() < .8 or self.solid.distance(LineString(q[go]) if go.sum() > 1 else Point(q[go][0])) < 25:
            return False
        # Vehicles and shadows are no obstacle, but a wide gap in the pavement is.
        bad = ~ok[px[:, 1], px[:, 0]] & go
        if nd.binary_opening(bad, np.ones(9)).any():
            return False
        # It does not go over the line of another stand, only beside it into the same place.
        line = LineString(q)
        for l in () if self.over else self.leads:
            if l.crosses(line):
                c = l.intersection(line).centroid
                if min(c.distance(Point(l.coords[-1])), c.distance(Point(l.coords[0]))) > 45:
                    return False
        others = [f.V[s] for s in f.stands if np.hypot(*(f.V[s] - at)) > 1]
        return not others or np.hypot(*np.moveaxis(q[:, None] - np.array(others)[None], 2, 0)).min() > ROOM

    def plain(self, at, out, used, most=95):
        """The line as it is painted at a gate: straight out to the taxilane
        behind the stand. If that cannot be, one bend and straight on again."""
        f, at = self.f, np.asarray(at, float)
        es, pts, tree = self.lines()
        if tree is None:
            return None
        ray = LineString([at, at + out * REACH])
        hits = []
        for i in tree.query(ray):
            e = es[i]
            if e.a in f.stands or e.b in f.stands:
                continue
            x = ray.intersection(LineString(e.p))
            for g in [] if x.is_empty else getattr(x, 'geoms', [x]):
                q = np.array(g.coords[0])
                hits.append((float(np.hypot(*(q - at))), q, e))
        hits.sort(key=lambda h: h[0])
        for d, q, e in hits:
            if ('straight', e.a, e.b) in used:
                continue
            _, s, _ = nearest(e.p, q)
            cross = turned(out, P.at(e.p, np.array([min(s + 5, P.length(e.p))]))[0] - P.at(e.p, np.array([max(s - 5, 0)]))[0])
            if d < 75 or min(cross, 180 - cross) < 33:
                continue
            q, s = self.meet(e, s)
            p = self.eased(at, out, q)
            if self.clear(p, at):
                return p, e, s, ('straight', e.a, e.b)
            break  # beyond it are other lines, but the first is the one behind the stand
        if not most:
            return None
        near = [i for i in tree.query(Point(at).buffer(REACH)) if es[i].a not in f.stands and es[i].b not in f.stands]
        todo = []
        for i in near:
            if ('bend', es[i].a, es[i].b) in used:
                continue
            p, L = pts[i], P.length(es[i].p)
            step = max(1, round(18 / 3))
            q = p[::step]
            t = np.gradient(p, axis=0)[::step]
            for first in (75., 110., 150., 200., 260.):
                b = at + out * first
                v = q - b
                n = np.hypot(*v.T)
                bend = np.degrees(np.arccos(np.clip(v @ out / np.maximum(n, 1e-9), -1, 1)))
                c = np.degrees(np.arccos(np.clip(abs((v * t).sum(1)) / np.maximum(n * np.hypot(*t.T), 1e-9), 0, 1)))
                for k in np.nonzero((n > 45) & (n < REACH) & (bend < most) & (c > 25))[0]:
                    todo.append((first + n[k] + 2.2 * bend[k] + max(0., 60 - c[k]) * 1.5, i, first, k * step))
        # Lines that all come in at one place are hard to tell apart: apart if they can.
        ends = np.array([l.coords[-1] for l in self.leads if len(l.coords)] or [[1e9, 1e9]])
        todo = [(v[0] + max(0., 130 - np.hypot(*(ends - pts[v[1]][v[3]]).T).min()), *v[1:]) for v in todo]
        todo.sort(key=lambda v: v[0])
        tried, theirs = 0, np.array([es[j].fine[2] for j in near], object)
        for cost, i, first, k in todo:
            e = es[i]
            s = P.length(e.p) * k / max(1, len(pts[i]) - 1)
            q, s = self.meet(e, s)
            b = at + out * first
            p = rounded(np.vstack([at, b, q]), 90.)
            # It does not go over a line that it could have joined.
            if any(nearest(es[near[j]].p, q)[0] > 5 for j in np.nonzero(shapely.crosses(LineString(p), theirs))[0]):
                continue
            tried += 1
            if self.clear(p, at):
                return p, e, s, ('bend', e.a, e.b)
            if tried > 160:
                break
        return None

    def meet(self, e, s):
        """Where on a taxilane a line comes in: at a place that is there
        already if there is one so near that two would be too close."""
        f, n = self.f, P.length(e.p)
        for x, d in sorted(((e.a, s), (e.b, n - s)), key=lambda v: v[1]):
            if d < MEET and f.kind[x] == 'junction':
                return f.V[x], 0. if x == e.a else n
        return P.at(e.p, np.array([s]))[0], s

    def eased(self, at, out, q):
        """Straight out, and over the last part sideways to where it meets."""
        n = float((q - at) @ out)
        off = q - (at + out * n)
        k = np.linspace(0, 1, max(4, int(n / 8)))
        a = np.clip((k * n - 70) / max(1., n - 70), 0, 1)
        p = at + out * (k * n)[:, None] + off * (3 * a ** 2 - 2 * a ** 3)[:, None]
        return p if np.hypot(*off) > 1 else np.vstack([at, q])

    def lines(self):
        """The taxiway and ramp lines, with their points three feet apart. Kept
        until a line is split or added, since a round makes many routes."""
        if self._lines is None:
            es = [e for e in self.f.E if e.kind in ('taxiway', 'ramp') and P.length(e.p) > 5]
            for e in es:  # most lines are the same as before
                if getattr(e, 'fine', (None,))[0] is not e.p:
                    e.fine = (e.p, P.resample(e.p, 3.), LineString(e.p))
            self._lines = (es, [e.fine[1] for e in es], STRtree([e.fine[2] for e in es]) if es else None)
        return self._lines

    def route(self, at, out, excluded):
        """A search on a grid of the photograph, from the stand out. It follows
        the paint where there is paint, keeps off buildings and other stands,
        and keeps away from the lines already made for other stands."""
        f = self.f
        ok = self.roll()
        n = int(2 * SPAN / CELL) + 1
        o = np.asarray(at, float) - SPAN
        cell = lambda p: tuple(int(v) for v in np.round((np.asarray(p, float) - o) / CELL))
        inside_grid = lambda c: 0 <= c[0] < n and 0 <= c[1] < n
        ij = np.stack(np.meshgrid(np.arange(n), np.arange(n), indexing='ij'), -1).reshape(-1, 2)
        pts = o + ij * CELL
        px = np.round(f.photo.px(pts)).astype(int)
        inside = (px[:, 0] >= 0) & (px[:, 1] >= 0) & (px[:, 0] < ok.shape[1]) & (px[:, 1] < ok.shape[0])
        g = np.zeros(len(pts), bool)
        g[inside] = ok[px[inside, 1], px[inside, 0]]
        g = g.reshape(n, n)
        pt = np.zeros(len(pts), bool)
        pt[inside] = self.painted[px[inside, 1], px[inside, 0]]
        pt = pt.reshape(n, n)

        def on_grid(points):
            """The cells (column, row) of some points that are on the grid."""
            c = np.round((np.asarray(points, float) - o) / CELL).astype(int)
            m = (c[:, 0] >= 0) & (c[:, 0] < n) & (c[:, 1] >= 0) & (c[:, 1] < n)
            return c[m]

        # The lines to be reached, cell by cell; the first that is reached is the one.
        all_es, all_pts, tree = self.lines()
        box = LineString([o, o + [2 * SPAN, 0], o + [2 * SPAN, 2 * SPAN], o + [0, 2 * SPAN]]).envelope
        hits = [int(i) for i in tree.query(box)] if tree is not None else []
        keep = [i for i in hits if all_es[i].a not in f.stands and all_es[i].b not in f.stands]
        es = [all_es[i] for i in keep]
        lane = np.full(n * n, -1)
        parts = [(k, all_pts[i]) for k, i in enumerate(keep) if k not in excluded]
        if parts:
            pts_ = np.vstack([q for _, q in parts])
            who = np.concatenate([np.full(len(q), k) for k, q in parts])
            c = np.round((pts_ - o) / CELL).astype(int)
            m = (c[:, 0] >= 0) & (c[:, 0] < n) & (c[:, 1] >= 0) & (c[:, 1] < n)
            flat = c[m, 0] * n + c[m, 1]
            _, first = np.unique(flat, return_index=True)  # the first line in order keeps a cell
            lane[flat[first]] = who[m][first]
        lane = lane.reshape(n, n)
        # Other stands are kept clear, and passed only at a price nearby: packed
        # stands must not wall in the stand they are beside.
        block, soft = np.zeros((n, n), bool), np.zeros((n, n), bool)

        def mark(mask, c, r):
            # Only the cells on the grid: a stand outside it must not wrap round the slice.
            x0, x1 = max(0, c[0] - r), min(n, c[0] + r + 1)
            y0, y1 = max(0, c[1] - r), min(n, c[1] + r + 1)
            if x0 < x1 and y0 < y1:
                mask[x0:x1, y0:y1] = True

        for s in f.stands:
            c = cell(f.V[s])
            mark(block, c, max(1, int(round(KEEP / CELL))))
            mark(soft, c, int(NEAR / CELL) + 1)
        # The lines made for other stands are dear: a new one keeps off them.
        dear = np.zeros((n, n), bool)
        if self._dear:
            d = on_grid(np.vstack(self._dear))
            dear[d[:, 0], d[:, 1]] = True
        start = cell(np.asarray(at, float) + out * 60)
        if not inside_grid(start):
            return self.failed('outside')
        # The way out of the stand itself stays open, whatever stands beside it.
        block[max(0, start[0] - 5):start[0] + 6, max(0, start[1] - 5):start[1] + 6] = False
        allowed = (g | (lane >= 0)) & ~block
        allowed &= ~np.isin(lane, [k for k in excluded]) if excluded else True
        if not allowed[start]:
            near = [(abs(i - start[0]) + abs(j - start[1]), (i, j)) for i in range(max(0, start[0] - 3), min(n, start[0] + 4)) for j in range(max(0, start[1] - 3), min(n, start[1] + 4)) if allowed[i, j]]
            if not near:
                return self.failed('no-pavement')
            start = min(near)[1]
        goal_dist = nd.distance_transform_edt(lane < 0) * CELL
        step = np.where(pt, .8, 1.) * CELL * np.where(soft, 4., 1.)
        best, come, heap = {start: 0.}, {}, [(.8 * goal_dist[start], 0., start)]
        found = None
        while heap:
            _, gc, c = heapq.heappop(heap)
            if gc > best.get(c, math.inf):
                continue
            if lane[c] >= 0:
                found = c
                break
            for di in (-1, 0, 1):
                for dj in (-1, 0, 1):
                    d = (c[0] + di, c[1] + dj)
                    if (di == dj == 0) or not inside_grid(d) or not allowed[d]:
                        continue
                    w = step[d] * (1.414 if di and dj else 1.) + (2 * CELL if dear[d] else 0.)
                    nc = gc + w
                    if nc < best.get(d, math.inf):
                        best[d], come[d] = nc, c
                        heapq.heappush(heap, (nc + .8 * goal_dist[d], nc, d))
        if found is None:
            return self.failed('enclosed')
        chain = [found]
        while chain[-1] in come:
            chain.append(come[chain[-1]])
        chain.reverse()
        k = int(lane[found])
        mid = [o + np.array(c, float) * CELL for c in chain]
        _, _, end = nearest(es[k].p, mid[-1])
        turn = np.asarray(at, float) + out * 60
        l = np.array([np.asarray(at, float), turn, *mid[1:], end])  # none between, if it stands next to the lane
        # The steps of the grid are smoothed out; the ends stay where they are.
        l = P.resample(np.array(LineString(l).simplify(3.).coords), 6.)
        if len(l) > 6:
            g = nd.gaussian_filter1d(l, 4., axis=0, mode='nearest')
            g[0], g[-1] = l[0], l[-1]
            l = P.thin(g, .5)
        return rounded(l, 45.), es[k], nearest(es[k].p, end)[1], k

    def told(self):
        """Stands that a person found on the photograph and no map has."""
        f = self.f
        for v in getattr(f, 'known', []):
            id = str(v['id'])
            if id in f.V:
                continue
            h = math.radians(v['out'])
            self.attach(id, f.place(*v['at']), np.array([math.sin(h), math.cos(h)]), v.get('area', 'terminal'), v.get('label', f'Stand {id}'), 0., basis='surveyed')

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
    s.roads()
    s.gates()
    s.told()
    s.others()
    s.prune()
    s.check()
    return s
