#!/usr/bin/env python3
"""Measures the curved lines at the junctions of an airport.

Where two lines meet there are curves painted from one onto the other. For
every turn that the list of lines allows, this tries curves of all sizes on the
photograph's paint map and keeps the one that lies on paint. Adds "turns" to
resources/atc/sources/*_survey.json: [from, at, to, feet, seen], where feet is
how far from the junction the curve begins and ends and seen is how much of it
has paint under it. Run it after trace.py and pavement.py.

    python3 -I scripts/survey/turns.py kric <directory of photograph and paint map>
"""
import hashlib, json, math, os, sys
import numpy as np
from PIL import Image
from scipy.ndimage import map_coordinates, white_tophat

Image.MAX_IMAGE_PIXELS = None
SURE = .6
RUNWAY_HALF = 80.  # feet from a runway centerline that a curve between two taxiways may not reach


def along(l, s):
    """The place s feet along a line, and the direction there."""
    d = np.hypot(*np.diff(l, axis=0).T)
    c = np.r_[0, np.cumsum(d)]
    i = min(max(int(np.searchsorted(c, s, side='right')) - 1, 0), len(d) - 1)
    t = (l[i + 1] - l[i]) / max(d[i], 1e-9)
    return l[i] + t * (s - c[i]), t


def bend(a, b, s):
    """The curve between two lines from a place, that begins s feet out."""
    p, u = along(a, s)
    q, v = along(b, s)
    u = -u  # towards the junction
    t = math.acos(np.clip(u @ v, -1, 1))
    w = math.dist(p, q)
    reach = w / 3 if t < .02 else min(4 / 3 * math.tan(t / 4) * w / 2 / math.sin(min(t, 3.12) / 2), w)
    k = np.linspace(0, 1, max(6, int(w / 6)))[:, None]
    P = [p, p + u * reach, q - v * reach, q]
    return (1 - k) ** 3 * P[0] + 3 * (1 - k) ** 2 * k * P[1] + 3 * (1 - k) * k ** 2 * P[2] + k ** 3 * P[3]


def away(p, l):
    a, b = l[:-1], l[1:]
    d = b - a
    t = np.clip(((p[:, None] - a) * d).sum(2) / np.maximum((d * d).sum(1), 1e-9), 0, 1)
    return np.hypot(*np.moveaxis(p[:, None] - (a + t[..., None] * d), 2, 0)).min(1)


_JOB = None


def _run_junction(i):
    return _JOB(i)


def main(airport, at):
    root = os.environ.get('ATC_SURVEY') or os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'resources', 'atc', 'sources')
    src = os.path.join(root, airport + '_survey.json')
    f = json.load(open(src))
    if os.path.exists(f'{at}/{airport}_t.npy'): img = np.load(f'{at}/{airport}_t.npy')  # somebody did it already
    else:
        img = np.asarray(Image.open(f'{at}/{airport}_l.png')).astype(np.float32)
        img = white_tophat(img, footprint=np.hypot(*np.mgrid[-3:4, -3:4]) <= 3.2)  # only narrow lines, as in trace.py
    pos = json.load(open(f'{at}/{airport}.pos'))

    def paint(p):
        x, y = (p[..., 0] - pos['x0']) / pos['ft'] - .5, (pos['y1'] - p[..., 1]) / pos['ft'] - .5
        return map_coordinates(img, [y.ravel(), x.ravel()], order=1, mode='nearest').reshape(x.shape)

    P = {n['id']: (n['x'], n['y']) for n in f['nodes']}
    kind = {n['id']: n['kind'] for n in f['nodes']}
    out = {}
    for e in f['edges']:
        l = np.array([P[e['from']], *e.get('course', []), P[e['to']]], float)
        out.setdefault(e['from'], []).append((e['to'], e['kind'], l))
        out.setdefault(e['to'], []).append((e['from'], e['kind'], l[::-1]))
    # A line goes on through its places: a curve off it may begin before the last one.
    def far(n, m, l):
        """The line along an arm from the junction, and the places it goes through."""
        path = [n, m]
        while True:
            u = -along(l[::-1], 5)[1]
            for to, k, x in out[m]:
                if to != n and math.dist(l[0], l[-1]) < 650 and along(x, 5)[1] @ u > .985:
                    l = np.vstack([l, x[1:]])
                    n, m = m, to
                    path.append(to)
                    break
            else:
                return l, path
    RUN = [np.array([P[e['from']], *e.get('course', []), P[e['to']]], float) for e in f['edges'] if e['kind'] == 'runway']
    turns, seen, none, bare = [], 0, [], {}

    def clash(c, at, ka, kb):
        """Why a curve may not be used, or '' if it may: it lies on a runway. Where it runs along another line, drawing shows the line once."""
        d = np.hypot(*(c - at).T)
        if ka not in ('runway', 'protected') and kb not in ('runway', 'protected'):  # a line may lead up to a runway: drawing cuts it off there
            near = c[d > 10]
            if len(near) and any((away(near, l) < RUNWAY_HALF).any() for l in RUN):
                return 'on a runway'
        return ''

    def same(c, kept, at):
        """Whether a curve lies along a curve already kept, for most of its length away from the junction."""
        far_ = c[np.hypot(*(c - at).T) > 25]
        return len(far_) >= 3 and (away(far_, kept) < 8).mean() > .5

    def junction(item):
        """The curves at one junction: (turns, seen, none, bare) for it alone.
        The same lines on the same photograph have the same curves: what was
        found at a junction in an earlier run is taken from there."""
        n, arms = item
        arms = [(m, k, *far(n, m, l)) for m, k, l in arms]
        key = hashlib.sha1(json.dumps([[k, kind[m] == 'parking', np.round(l).tolist()] for m, k, l, _ in arms]).encode()).hexdigest()
        names = [m for m, *_ in arms]
        if key not in known:
            i = {m: j for j, m in enumerate(names)}
            t_, s_, n_, b_ = work(n, arms)
            new = [[[i[a], i[b], s, q] for a, _, b, s, q in t_], s_, [[i[m], v] for (_, m), v in b_.items()]]
        else:
            new = known[key]
        return [[names[a], n, names[b], s, q] for a, b, s, q in new[0]], new[1], [], {(n, names[m]): v for m, v in new[2]}, key, new

    def work(n, arms):
        turns, seen, none, bare = [], 0, [], {}
        at = np.array(P[n], float)
        stub, cands = {}, []
        for i, (a, ka, la, pa) in enumerate(arms):
            for b, kb, lb, pb in arms[i + 1:]:
                if ka == kb == 'runway' or 'parking' in (kind[a], kind[b]): continue
                L = min(np.hypot(*np.diff(la, axis=0).T).sum(), np.hypot(*np.diff(lb, axis=0).T).sum())
                ua, ub = along(la, 20)[1], along(lb, 20)[1]
                turn = 180 - math.degrees(math.acos(np.clip(ua @ ub, -1, 1)))
                if turn < 12 or turn > 148: continue
                best = (0, 0)
                for s in np.arange(30, min(L, 620) + 1, 5):
                    c = bend(la, lb, s)
                    t = np.gradient(c, axis=0); t /= np.maximum(1e-9, np.hypot(*t.T))[:, None]
                    m = np.c_[-t[:, 1], t[:, 0]]
                    free = (away(c, la) > 5) & (away(c, lb) > 5)
                    if free.sum() < 4: continue
                    o = np.arange(-12, 12.1, 1.0)
                    v = paint(c[:, None] + o[None, :, None] * m[:, None])[free]
                    on = v[:, 10:15].max(1) - np.median(v, 1)
                    q = float((on > 9).mean())
                    q += float(min(on.mean(), 40)) / 400
                    if q > best[0]: best = (q, s)
                q, s = best
                q = min(1, q)
                c = bend(la, lb, s)
                why = clash(c, at, ka, kb)
                if why:
                    none.append((round(turn), n, a, b, int(s), why))
                    continue
                cands.append((q, a, b, int(s), c))
        # Where two curves lie on the same paint, only the one with more paint is kept.
        kept = []
        for q, a, b, s, c in sorted(cands, key=lambda v: -v[0]):
            if any(same(c, k[4], at) for k in kept):
                none.append((0, n, a, b, s, 'same as another'))
                continue
            kept.append((q, a, b, s, c))
        for q, a, b, s, c in kept:
            # The aircraft fly every curve; marks.go draws only one with paint under it.
            turns.append([a, n, b, s, round(q, 2)])
            if q < SURE: continue
            seen += 1
            for m in (a, b): stub[m] = min(stub.get(m, 1e9), s)
        # Between the junction and where the first curve leaves it, the line
        # itself may not be painted.
        for m, k, l, _ in arms:
            if m not in stub or k == 'runway': continue
            s = np.arange(6, stub[m] - 8, 5.0)
            if len(s) < 4: continue
            c = np.array([along(l, x)[0] for x in s])
            t = np.array([along(l, x)[1] for x in s])
            o = np.arange(-12, 12.1, 1.0)
            v = paint(c[:, None] + o[None, :, None] * np.c_[-t[:, 1], t[:, 0]][:, None])
            if ((v[:, 10:15].max(1) - np.median(v, 1)) > 9).mean() < .5: bare[n, m] = stub[m]

        return turns, seen, none, bare

    kept = f'{at}/{airport}_turns.json'
    known = json.load(open(kept)) if os.path.exists(kept) else {}
    global _JOB
    items = list(out.items())
    _JOB = lambda i: junction(items[i])
    results = None
    try:
        import multiprocessing
        if os.environ.get('ATC_SURVEY_SERIAL'):
            raise ValueError('serial on request')
        with multiprocessing.get_context('fork').Pool(min(4, os.cpu_count() or 1)) as pool:
            results = pool.map(_run_junction, range(len(items)))
    except (ValueError, OSError, AttributeError):
        results = None  # no fork here (Windows): the same work, one junction after another
    if results is None:
        results = [_JOB(i) for i in range(len(items))]
    for t_, s_, n_, b_, key, new in results:
        known[key] = new
        turns += t_
        seen += s_
        none += n_
        bare.update(b_)
    if os.environ.get('ATC_SURVEY'): json.dump(known, open(kept, 'w'))
    for e in f['edges']:
        L = [P[e['from']], *e.get('course', []), P[e['to']]]
        L = sum(math.dist(x, y) for x, y in zip(L, L[1:]))
        b = [bare.get((e['from'], e['to']), 0), bare.get((e['to'], e['from']), 0)]
        e.pop('bare', None)
        if sum(b): e['bare'] = [round(min(x, L / 2), 1) for x in b]
    print(airport, len(bare), 'line ends with curves only')
    f['turns'] = turns
    text = json.dumps(f, separators=(',', ':'))
    open(src, 'w').write(text)
    print(airport, len(turns), 'turns,', seen, 'on paint')
    print('not', sorted(none, key=lambda v: v[0]))


main(*sys.argv[1:])
