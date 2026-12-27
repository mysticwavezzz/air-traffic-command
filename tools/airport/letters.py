"""Reads the words that are only drawn on an FAA airport diagram.

About one diagram in three has its letters as shapes, with no text behind
them. All diagrams use one drawing font, so each letter always has the same
outline but for its size and turn: letters.json has one outline of each, as
points. It was collected from the diagrams that do have text.
"""
import json
import math
import os

import numpy as np

FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'letters.json')
SAME = .9985  # how well an outline has to fit; the closest two letters are at .99
_known = None


def known():
    global _known
    if _known is None:
        with open(FILE) as f:
            _known = {int(n): [(c, unit(np.array(p[0::2]) + 1j * np.array(p[1::2]))[0], h) for c, p, h in ls] for n, ls in json.load(f).items()}
    return _known


def unit(z):
    """An outline without its place and size; and these."""
    c = z.mean()
    n = np.linalg.norm(z - c)
    return (z - c) / (n or 1), c, n


def points(d):
    """The corners of a drawn shape, with y upwards."""
    ps = []
    for it in d['items']:
        if it[0] == 'l':
            ps.append(complex(it[1].x, -it[1].y))
        elif it[0] == 'c':
            ps += [complex(q.x, -q.y) for q in it[1:4]]
        else:
            return None
    return np.array(ps) if len(ps) > 2 else None


def glyphs(draw):
    """The letters among the shapes, [middle, [(character, turn, height), if it
    may be more than one]]; and where the other small shapes are."""
    out, other = [], []
    for d in draw:
        if not d.get('fill') or max(d['fill']) > .3 or 'f' not in d['type'] or not 1 < max(d['rect'].width, d['rect'].height) < 14:
            continue
        r = d['rect']
        at = complex((r.x0 + r.x1) / 2, -(r.y0 + r.y1) / 2)
        z = points(d)
        ls = known().get(len(z)) if z is not None else None
        if not ls:
            other.append(at)
            continue
        u, _, size = unit(z)
        fits = []
        for c, t, h in ls:
            q = np.vdot(t, u)
            if abs(q) > SAME:
                fits.append((c, math.degrees(np.angle(q)), h * size))
        if fits:
            out.append((at, fits))
        else:
            other.append(at)
    return out, np.array(other, complex)


def upright(turn):
    return abs((turn + 180) % 360 - 180)


def words(draw):
    """[(text, x, y)] on the page. Letters belong together if they have the
    same turn and height and follow each other in that direction. What is only
    part of a word, because the rest was not read, is not given."""
    gs = []
    found, other = glyphs(draw)
    for at, fits in found:
        # A 6 is a 9 upside down: both are kept until the letters next to it
        # tell which way the word goes.
        for c, turn, h in sorted(fits, key=lambda f: upright(f[1])):
            gs.append([c, at, turn, h, len(fits) > 1])
    n = len(gs)
    follows, before = [None] * n, [None] * n
    order = []
    P = np.array([g[1] for g in gs]) if n else np.zeros(0, complex)
    for i, (_, at, turn, h, _) in enumerate(gs):
        v = (P - at) * np.exp(-1j * math.radians(turn))
        for j in np.nonzero((v.real > .1 * h) & (v.real < 1.25 * h) & (np.abs(v.imag) < .3 * h))[0]:
            if abs((gs[j][2] - turn + 180) % 360 - 180) < 9 and .8 < gs[j][3] / h < 1.25:
                order.append((v[j].real / h, i, int(j)))
    for _, i, j in sorted(order):
        if follows[i] is None and before[j] is None:
            follows[i], before[j] = j, i
    out, taken = [], {}
    chains = []
    for i in range(n):
        if before[i] is None:
            c, k = [i], follows[i]
            while k is not None and k not in c:
                c.append(k)
                k = follows[k]
            chains.append(c)
    # A shape that may be two letters goes to the longer word, then to the
    # one that stands more upright.
    for c in sorted(chains, key=lambda c: (-len(c), upright(gs[c[0]][2]))):
        if any(taken.get(gs[i][1]) for i in c if gs[i][4]):
            continue
        for i in c:
            taken[gs[i][1]] = True
        if set(gs[i][0] for i in c) == {'I'}:
            continue  # strokes, not letters
        turn, h = np.exp(-1j * math.radians(gs[c[0]][2])), gs[c[0]][3]
        rest = np.concatenate([other, P[[j for j in range(n) if j not in c and gs[j][0] != 'I' and P[j] not in P[c]]]])
        a, b = (rest - P[c[0]]) * turn, (rest - P[c[-1]]) * turn
        if ((np.abs(a.imag) < .45 * h) & (a.real < 0) & (a.real > -1.1 * h)).any() or ((np.abs(b.imag) < .45 * h) & (b.real > 0) & (b.real < 1.1 * h)).any():
            continue
        m = np.mean([gs[i][1] for i in c])
        out.append((''.join(gs[i][0] for i in c), float(m.real), float(-m.imag)))
    return out
