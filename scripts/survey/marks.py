#!/usr/bin/env python3
"""Finds the other lines painted on an airport's pavement, and says what each is for.

The centerlines, the stand lines and the curves of turns.py are known. This
looks on the photograph's paint map for what is left. The lines that run along
the side of a taxiway are its edge lines. The rest is listed in *_ground.txt:

  mark PURPOSE x,y ...   a line by hand, moved onto the paint
                         edge_dashed   the taxiway's edge where an apron is next to it
                         taxilane      a lane on an apron that no aircraft is routed along
                         hold          a hold line of a second runway or an approach
                         intermediate  a dashed line across a taxiway at a junction
                         closed        a cross

Adds "markings" to resources/atc/sources/*_survey.json. Run it last.

    python3 -I scripts/survey/marks.py kric <directory of photograph and paint map>
"""
import json, math, os, sys
import numpy as np
from PIL import Image, ImageDraw
from scipy import ndimage as nd
from skimage.morphology import skeletonize

Image.MAX_IMAGE_PIXELS = None
here = os.path.dirname(os.path.abspath(__file__))


def load(name):
    """trace.py and turns.py are programs; this takes their parts."""
    m = {'__file__': os.path.join(here, name)}
    exec(open(m['__file__']).read().replace('main(*sys.argv[1:])', ''), m)
    return m


def strands(sk):
    """The lines of a skeleton, from end or fork to end or fork."""
    ys, xs = np.nonzero(sk)
    at = {(y, x) for y, x in zip(ys.tolist(), xs.tolist())}
    def near(p):
        four = [q for q in ((p[0], p[1] - 1), (p[0], p[1] + 1), (p[0] - 1, p[1]), (p[0] + 1, p[1])) if q in at]
        return four + [q for q in ((p[0] + a, p[1] + b) for a in (-1, 1) for b in (-1, 1)) if q in at and not any((q[0], p[1]) == f or (p[0], q[1]) == f for f in four)]
    nb = {p: near(p) for p in at}
    used, out = set(), []
    for p in sorted(at, key=lambda p: len(nb[p]) == 2):
        for q in nb[p]:
            if (p, q) in used: continue
            l = [p, q]
            used |= {(p, q), (q, p)}
            while len(nb[l[-1]]) == 2:
                n = [v for v in nb[l[-1]] if v != l[-2]]
                if not n or (l[-1], n[0]) in used: break
                used |= {(l[-1], n[0]), (n[0], l[-1])}
                l.append(n[0])
            out.append(l)
    return out


_TRACE = None


def _strip(k):
    return _TRACE(k)


def main(airport, at):
    T, C = load('trace.py'), load('turns.py')
    src = os.path.join(os.environ.get('ATC_SURVEY') or os.path.join(here, '..', '..', 'resources', 'atc', 'sources'), airport)
    f = json.load(open(src + '_survey.json'))
    paint = T['Paint'](at, airport)
    im, pos = paint.v, paint.at
    F = pos['ft']
    H, W = im.shape
    q = lambda v: ((v[0] - pos['x0']) / F, (pos['y1'] - v[1]) / F)
    P = {n['id']: (n['x'], n['y']) for n in f['nodes']}
    lines = {}
    for e in f['edges']:
        lines[e['from'], e['to']] = e['kind'], np.array([P[e['from']], *e.get('course', []), P[e['to']]], float)

    def drawn(items):
        c = Image.new('L', (W, H), 0)
        d = ImageDraw.Draw(c)
        for l, w in items: d.line([q(v) for v in l], fill=1, width=max(1, int(w / F)))
        return np.asarray(c) > 0

    def filled(shapes):
        c = np.zeros((H, W), bool)
        for r in shapes:
            t = Image.new('L', (W, H), 0)
            ImageDraw.Draw(t).polygon([q(v) for v in r], fill=1)
            c ^= np.asarray(t) > 0
        return c

    paved = filled(f['pavement'])
    width = {'runway': 172}
    known = drawn([(l, width.get(k, 20)) for k, l in lines.values()] + [(c, 20) for c in curves(C, f, lines)])
    inside = nd.distance_transform_edt(paved) * F
    taxi = nd.distance_transform_edt(~drawn([(l, 1) for k, l in lines.values() if k in ('taxiway', 'protected')])) * F
    lead = nd.distance_transform_edt(~drawn([(l, 1) for k, l in lines.values() if k == 'protected'])) * F  # nor is there one between a hold line and the runway
    built = nd.distance_transform_edt(~filled(f['buildings'])) * F if f['buildings'] else np.full((H, W), 1e6)
    m = (nd.gaussian_filter(im, 1) - nd.uniform_filter(im, int(30 / F)) > 5) & paved & ~known & (inside > 6) & ((inside < 40) | (taxi < 60)) & (inside < 85) & (taxi > 22) & (taxi < 150) & (built > 60)
    m = nd.binary_closing(m, np.ones((3, 3)), iterations=4)
    m = nd.binary_dilation(m, iterations=1)
    lb, n = nd.label(m, np.ones((3, 3)))
    size = np.bincount(lb.ravel()) * F * F
    m &= size[lb] > 200
    seeds = []
    for l in strands(skeletonize(m)):
        if len(l) < 12: continue
        p = np.array([(pos['x0'] + (x + .5) * F, pos['y1'] - (y + .5) * F) for y, x in l])
        for k in range(8, len(p) - 3, 25): seeds.append((len(l), p[k], math.atan2(*(p[min(k + 6, len(p) - 1)] - p[k - 6])[::-1])))
    seeds.sort(key=lambda s: -s[0])
    soft = nd.gaussian_filter(im, 1)
    at_ = lambda c, p: nd.map_coordinates(c, [((pos['y1'] - p[..., 1]) / F - .5).ravel(), ((p[..., 0] - pos['x0']) / F - .5).ravel()], order=1, mode='nearest').reshape(p.shape[:-1])
    ahead, turn = np.arange(4, 53, 4.0), np.radians(np.arange(-14, 14.1, 2))

    def follow(p, h):
        """Goes along a line of paint, over short gaps, as long as there is one."""
        way, good, poor = [p], 0, 0
        while len(way) < 1500:
            a = h + turn
            u = np.c_[np.cos(a), np.sin(a)]
            q = p + u[:, None] * ahead[None, :, None]
            n = np.c_[-u[:, 1], u[:, 0]][:, None]
            v = at_(soft, q) - (at_(soft, q + 7 * n) + at_(soft, q - 7 * n)) / 2
            s = np.clip(v, -4, 25).mean(1) - np.abs(turn) * 6
            k = int(s.argmax())
            h = h + turn[k] * .6
            p = p + 8 * np.array([math.cos(h), math.sin(h)])
            o = np.arange(-3, 3.1, 1.0)[:, None] * np.array([-math.sin(h), math.cos(h)])
            w = at_(soft, p + o)
            p = p + o[int((w - .8 * np.abs(np.arange(-3, 3.1, 1.0))).argmax())] * .4
            y, x = int((pos['y1'] - p[1]) / F), int((p[0] - pos['x0']) / F)
            if not (0 <= y < H and 0 <= x < W) or known[y, x] or not 3 < inside[y, x] < 95 or taxi[y, x] > 170: break  # it never crosses a centerline
            way.append(p)
            if len(way) > 25 and math.dist(p, way[0]) < 12: return way + [way[0]]  # around an island
            if s[k] > 3.5: good, poor = len(way), 0
            else: poor += 1
            if poor > 7: break
        return way[:good]

    marks, feet = [], 0

    def trace(seeds):
        """The edge lines that begin at some of the places."""
        found, had = [], np.zeros((0, 2))
        been = np.zeros((H // 6 + 2, W // 6 + 2), bool)  # where a line was followed, kept or not
        cell = lambda p: (((pos['y1'] - p[..., 1]) / F / 6).astype(int).clip(0, H // 6), ((p[..., 0] - pos['x0']) / F / 6).astype(int).clip(0, W // 6))
        for _, p, h in seeds:
            if been[cell(p)]: continue
            w = follow(p, h)
            if w and len(w) > 2 and w[-1] is w[0]: w = np.array(w)
            else: w = np.array(follow(p, h + math.pi)[:0:-1] + [p] + w[1:])
            been[cell(w)] = True
            if len(w) < 14: continue
            # Where it joins another one it ends.
            if len(had):
                free = np.array([np.hypot(*(had - v).T).min() > 7 for v in w])
                k = int(np.argmin(np.abs(w - p).sum(1)))
                a = k - int(np.argmin(np.r_[free[k::-1], False])) + 1; b = k + int(np.argmin(np.r_[free[k:], False]))
                w = w[max(0, a):b]
                if len(w) < 14: continue
            y, x = ((pos['y1'] - w[:, 1]) / F - .5).round().astype(int).clip(0, H - 1), ((w[:, 0] - pos['x0']) / F - .5).round().astype(int).clip(0, W - 1)
            d, c = inside[y, x], taxi[y, x]
            if known[y, x].mean() > .2 or (d < 3).mean() > .15 or np.median(c) < 25 or np.median(c) > 140 or np.median(built[y, x]) < 60: continue
            if np.median(d) > 75: continue
            had = np.vstack([had, w])
            g = np.c_[nd.gaussian_filter1d(w[:, 0], 1.5, mode='nearest'), nd.gaussian_filter1d(w[:, 1], 1.5, mode='nearest')]
            u = np.gradient(g, axis=0); u /= np.maximum(1e-9, np.hypot(*u.T))[:, None]
            n = np.c_[-u[:, 1], u[:, 0]]
            shows = float(np.clip(at_(soft, g) - (at_(soft, g + 7 * n) + at_(soft, g - 7 * n)) / 2, -5, 30).mean())
            if shows < 4: continue
            # A taxiway's edge line keeps its distance from the end of the pavement
            # or from the centerline. What wanders is a seam, a stain or a shadow.
            y, x = ((pos['y1'] - g[:, 1]) / F - .5).round().astype(int).clip(0, H - 1), ((g[:, 0] - pos['x0']) / F - .5).round().astype(int).clip(0, W - 1)
            def steady(v, most):
                m = nd.uniform_filter1d(v, 11, mode='nearest')
                return np.sqrt(np.maximum(0, nd.uniform_filter1d(v * v, 11, mode='nearest') - m * m)) < most
            ok = steady(inside[y, x], 1.6) & (inside[y, x] < 36) | steady(taxi[y, x], 1.3) & (taxi[y, x] < 95)
            ok &= lead[y, x] > 62
            ok = nd.binary_opening(nd.binary_closing(np.pad(ok, 3, mode='edge'), np.ones(5))[3:-3], np.ones(12))
            lb_, k_ = nd.label(ok)
            for i in range(1, k_ + 1):
                v = g[lb_ == i]
                if len(v) >= 18: found.append((len(v) * shows, v))
        return found

    # Each processor takes a strip of the airport; what two of them find is one line below.
    n = min(4, os.cpu_count() or 1)
    xs = np.quantile([p[0] for _, p, _ in seeds], np.linspace(0, 1, n + 1)[1:-1]) if seeds else []
    strips = [[v for v in seeds if int(np.searchsorted(xs, v[1][0])) == k] for k in range(n)]
    global _TRACE
    _TRACE = lambda k: trace(strips[k])
    try:
        import multiprocessing
        with multiprocessing.get_context('fork').Pool(n) as pool: found = sum(pool.map(_strip, range(n)), [])
    except (ValueError, OSError, AttributeError): found = trace(seeds)  # no fork here (Windows)
    # A taxiway has one edge line on a side: of two next to each other the
    # longer and clearer one is it, the other is a seam or the pavement's end.
    found.sort(key=lambda v: -v[0])
    had = np.zeros((0, 2))
    for _, g in found:
        if len(had):
            by = np.array([np.hypot(*(had - v).T).min() < 32 for v in g])
            if by.mean() > .4: continue
        if len(g) < 18: continue
        had = np.vstack([had, g])
        marks.append({'purpose': 'edge', 'line': [[round(float(x), 1), round(float(y), 1)] for x, y in T['thin'](g, .7)]})
        feet += 8 * len(g)
    print(airport, len(marks), 'edge lines,', round(feet), 'feet')
    for row in open(src + '_ground.txt') if os.path.exists(src + '_ground.txt') else []:
        w = row.split('#')[0].split()
        if not w or w[0] != 'mark': continue
        if w[1] == 'closed':  # a yellow cross
            marks.append({'purpose': 'closed', 'line': [[float(v) for v in w[2].split(',')]]})
            continue
        c, s = paint.pull(T['curve']([tuple(float(v) for v in x.split(',')) for x in w[2:]]), (False, False))
        marks.append({'purpose': w[1], 'line': [[round(float(x), 1), round(float(y), 1)] for x, y in T['thin'](c, .7)]})
        print(' ', w[1], w[2], 'on paint', round(float((s > 10).mean()), 2))
    f['markings'] = marks
    text = json.dumps(f, separators=(',', ':'))
    open(src + '_survey.json', 'w').write(text)


def curves(C, f, lines):
    out = {}
    for (a, b), (k, l) in lines.items():
        out.setdefault(a, []).append((b, l)); out.setdefault(b, []).append((a, l[::-1]))
    def far(n, m):
        l = next(x for t, x in out[n] if t == m)
        while True:
            u = -C['along'](l[::-1], 5)[1]
            for to, x in out[m]:
                if to != n and math.dist(l[0], l[-1]) < 650 and C['along'](x, 5)[1] @ u > .985: l = np.vstack([l, x[1:]]); n, m = m, to; break
            else: return l
    return [C['bend'](far(n, a), far(n, b), s) for a, n, b, s, seen in f['turns'] if seen >= C['SURE']]


if __name__ == '__main__':
    main(*sys.argv[1:])
