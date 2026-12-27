"""Finds the aircraft that are parked on the photograph.

Where one stands is where they stand: that is better evidence of a stand than
anything a map has. An aircraft is a bright or coloured cross on grey pavement,
with a nose, swept wings, and nothing beside it before and behind the wings.
"""
import math
import os

import numpy as np
from scipy import ndimage as nd

SIZES = (88., 104., 122., 145., 185., 220.)  # ft: how long they are, from a regional jet to a wide body
SURE = 1.05  # below this it may be a jet bridge or a row of carts


def contrast(photo):
    """How much each place stands out against the pavement around it."""
    im = photo.rgb
    top, low = im.max(2).astype(np.float32), im.min(2).astype(np.float32)
    k = 8
    h, w = low.shape[0] // k, low.shape[1] // k

    def around(x):
        """What most of the ground within 130 ft is: the pavement."""
        small = x[:h * k, :w * k].reshape(h, k, w, k).mean((1, 3))
        small = nd.median_filter(small[::2, ::2], 9)
        i = np.minimum(np.arange(x.shape[0]) // (2 * k), small.shape[0] - 1)
        j = np.minimum(np.arange(x.shape[1]) // (2 * k), small.shape[1] - 1)
        return small[i][:, j]
    # White is what has no colour missing: on yellowish concrete the lowest of
    # the three colours tells it best. On bright concrete there is less to see.
    base = around(low)
    f = (low - base) * np.clip(75 / np.maximum(258 - base, 1), 1., 1.8)
    colour = top - low
    f = np.maximum(f, (colour - around(colour) - 14.) * .8)
    return nd.uniform_filter(np.clip(f, -40, 70), 3)


def shape():
    """Places on an aircraft and beside it, for a length of one: how far behind
    the nose, how far to the side."""
    body = [(t, 0.) for t in np.linspace(.05, .9, 13)]
    wing = [(.36 + .2 * k, s * .46 * k) for k in (.35, .55, .75) for s in (-1, 1)]
    off = [(t, s * d) for t in (.08, .16, .24) for s in (-1, 1) for d in (.11, .16)]
    off += [(t, s * d) for t in (.68, .76) for s in (-1, 1) for d in (.12, .19)]
    off += [(-.05, 0.), (-.09, 0.)]
    return np.array(body), np.array(wing), np.array(off)


def near(photo, at, out, wide=130., deep=(8., 150.)):
    """The aircraft with its nose in front of a door: (how sure, nose, which
    way is out, length), the surest first."""
    f = getattr(photo, 'stands_out', None)
    if f is None:
        f = photo.stands_out = contrast(photo)
    H, W = f.shape
    side = np.array([out[1], -out[0]])
    a, b = np.meshgrid(np.arange(deep[0], deep[1], 5.), np.arange(-wide, wide + 1, 5.), indexing='ij')
    nose = at + a.reshape(-1, 1) * out + b.reshape(-1, 1) * side
    body, wing, off = shape()
    few = np.array([[.12, 0.], [.34, 0.], [.56, 0.], [.78, 0.]])
    bare = np.array([[.16, .13], [.16, -.13], [.72, .15], [.72, -.15]])

    def maybe(p, u, n, L):
        """The noses that are worth a full look: four places on the body are
        brighter than the places beside it."""
        def at_(q):
            x = photo.px(p[:, None] + (q[:, :1] * u + q[:, 1:] * n) * L).round().astype(int)
            return f[np.clip(x[..., 1], 0, H - 1), np.clip(x[..., 0], 0, W - 1)]
        on, no = np.sort(at_(few), 1), np.sort(at_(bare), 1)
        return p[on[:, 1] - no[:, 1] > 12]

    def look(p, u, n, L):
        """p: noses (n, 2); returns the picture at the places of a shape."""
        def at_(q):
            v = p[:, None] + (q[:, :1] * u + q[:, 1:] * n) * L
            x = photo.px(v).round().astype(int)
            return f[np.clip(x[..., 1], 0, H - 1), np.clip(x[..., 0], 0, W - 1)]
        on, wi, no = at_(body), at_(wing), at_(off)
        on.sort(1), wi.sort(1), no.sort(1)
        # Nearly all of the body has to stand out, and nearly nothing beside it.
        base = no[:, len(off) // 2]
        # Both wings have to be there, over their whole length: a jet bridge with things beside it has one at most.
        bright = on.mean(1) - base
        return np.minimum.reduce([(on[:, 2] - base) / 16, (on.mean(1) - no[:, -5]) / 22, (wi[:, 1] - base) / 9, (wi[:, 0] - base) / np.maximum(4, .19 * bright)])

    found = []
    t0 = math.atan2(out[0], out[1])
    for t in np.radians(np.arange(-114, 115, 6.)):
        u = np.array([math.sin(t0 + t), math.cos(t0 + t)])
        n = np.array([u[1], -u[0]])
        for L in SIZES:
            some = maybe(nose, u, n, L)
            if not len(some):
                continue
            z = look(some, u, n, L)
            for i in np.argsort(-z)[:2]:
                if z[i] > .4:
                    found.append((float(z[i]), some[i], t0 + t, L))
    found.sort(key=lambda v: -v[0])
    out_ = []
    few, middles = [], []
    for v in found:  # the best few of each aircraft, not only of the clearest one
        m = v[1] + np.array([math.sin(v[2]), math.cos(v[2])]) * v[3] * .45
        if sum(np.hypot(*(m - q)) < 45 for q in middles) < 4:
            few.append(v), middles.append(m)
        if len(few) >= 20:
            break
    for z, p, t, L in few:
        # A closer look around there.
        best = (z, p, t, L)
        for step, turn in ((2.5, 2.), (1.2, 1.)):
            z, p, t, L = best
            d = np.stack(np.meshgrid([-step, 0, step], [-step, 0, step]), -1).reshape(-1, 2)
            for k in (-turn, 0., turn):
                for m in (L * .94, L, L * 1.06):
                    v = t + math.radians(k)
                    u = np.array([math.sin(v), math.cos(v)])
                    s = look(p + d, u, np.array([u[1], -u[0]]), m)
                    i = int(s.argmax())
                    if s[i] > best[0]:
                        best = (float(s[i]), p + d[i], v, m)
        z, p, t, L = best
        p, t = along(f, photo, p, t, L)
        u = np.array([math.sin(t), math.cos(t)])
        m = p + u * L * .45
        if z >= SURE and all(np.hypot(*(m - (q + v * l * .45))) > 60 for _, q, v, l in out_):
            out_.append((z, p, u, L))
    return out_

def along(f, photo, p, t, L):
    """The same aircraft with its middle line where its fuselage is brightest
    over the whole length, against what is just beside it."""
    s = np.linspace(.06, .88, 24) * L
    s = s[(s < .3 * L) | (s > .62 * L)]  # not between the wings
    c = p + np.array([math.sin(t), math.cos(t)]) * L * .45
    best = None
    for k in np.arange(-9., 9.1, 1.):
        v = t + math.radians(k)
        u = np.array([math.sin(v), math.cos(v)])
        n = np.array([u[1], -u[0]])
        o = np.arange(-20., 20.1, 1.)
        q = c + ((s - L * .45)[:, None, None] * u + o[None, :, None] * n)
        x = photo.px(q).round().astype(int)
        g = f[np.clip(x[..., 1], 0, f.shape[0] - 1), np.clip(x[..., 0], 0, f.shape[1] - 1)].mean(0)
        for i in range(11, len(o) - 11):
            w = g[i - 4:i + 5].mean() - (g[i - 11:i - 7].mean() + g[i + 8:i + 12].mean()) / 2 - .15 * abs(k) - .15 * abs(o[i])
            if best is None or w > best[0]:
                best = (w, c + n * o[i] - u * L * .45, v)
    return best[1], best[2]


_JOB = None


def _one(i):
    return _JOB(i)


def spread(work, n):
    """The results of some work for 0 to n - 1, on all processors."""
    global _JOB
    _JOB = work
    try:
        import multiprocessing
        with multiprocessing.get_context('fork').Pool(min(4, os.cpu_count() or 1)) as pool:
            return pool.map(_one, range(n), chunksize=max(1, min(4, n // 8)))
    except (ValueError, OSError, AttributeError):  # no fork here (Windows)
        return [work(i) for i in range(n)]


def parked(photo, doors, solid, bridges=()):
    """All aircraft at some doors, (place on the wall, which way is out): each
    is found once, the surest first, and none on a roof."""
    from shapely.geometry import LineString
    from shapely.ops import unary_union
    if getattr(photo, 'stands_out', None) is None:
        photo.stands_out = contrast(photo)

    def one(i):
        at, out = doors[i]
        got = []
        for z, p, u, L in near(photo, at, out):
            # A jet bridge begins at the door and points away from it, askew to the wall.
            v = p - at
            v = v / max(1., float(np.hypot(*v)))
            if z < 1.6 and v @ u > .97 and u @ out < .93:
                continue
            got.append((z, p, u, L, out))
        return got

    all_ = sum(spread(one, len(doors)), [])
    all_.sort(key=lambda v: -v[0])
    kept = []
    known = unary_union([LineString(b) for b in bridges if len(b) > 1]).buffer(11) if len(bridges) else None
    for z, p, u, L, out in all_:
        if known is not None and LineString([p, p + u * L * .9]).intersection(known).length > .4 * L:
            continue  # it is the jet bridge
        askew = math.degrees(math.acos(max(-1., min(1., float(u @ out)))))
        if z < 1.6 and askew > 20 and solid.intersects(LineString([p, p - u * 48])):
            continue  # one that no map has: it begins at the wall, an aircraft's nose does not
        if askew > 70 and z < 1.5:
            continue
        n = np.array([u[1], -u[0]])
        if solid.distance(LineString([p, p + u * L * .9])) < 6 or solid.distance(LineString([p + (u * .5 - n * .3) * L, p + (u * .5 + n * .3) * L])) < 3:
            continue
        m = p + u * L * .4
        if all(np.hypot(*(m - (q + v * l * .4))) > max(62., .28 * (L + l)) for _, q, v, l in kept):
            kept.append((z, p, u, L))
    return kept
