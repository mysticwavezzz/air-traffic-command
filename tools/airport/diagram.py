"""Reads the FAA airport diagram: what the taxiways are called, where the
tower and the hot spots are, and which pavement the FAA draws.

The diagram is a vector drawing. Its runways are matched with the published
runway ends, which gives its scale without reading the degrees off its frame.
"""
import itertools
import math
import re

import numpy as np

from . import letters

NAME = re.compile(r'^[A-Z]{1,2}\d{0,2}$')
WORDS = set('BE IS OF TO UP IN ON AT OR NE SE NW SW NO BY AS IF US HS VA FT ID UTC W'.split()) - {'W'}


AREA = {'ALLEY', 'APRON', 'RAMP'}


def whole(words):
    """Words without what only looks like the name of a taxiway: the halves of a
    slanted DOWN, beside a runway that slopes, and the name of an alley or an
    apron, with that word below it or after it."""
    out = []
    for w, x, y in words:
        near = {v for v, a, b in words if 0 < math.hypot(a - x, b - y) < 24}
        below = {v for v, a, b in words if abs(a - x) < 6 and 0 < b - y < 9 or abs(b - y) < 2 and 0 < a - x < 17}
        if w == 'DO' and 'WN' in near or w == 'WN' and 'DO' in near or w == 'DOWN' or NAME.match(w) and len(w) > 1 and below & AREA:
            continue
        out.append((w, x, y))
    return out


def outline(d):
    ps = []
    for it in d['items']:
        if it[0] == 'l':
            ps += [it[1], it[2]]
        elif it[0] == 'c':
            ps += [it[1], it[4]]
        elif it[0] == 're':
            r = it[1]
            ps += [r.tl, r.tr, r.br, r.bl]
        elif it[0] == 'qu':
            q = it[1]
            ps += [q.ul, q.ur, q.lr, q.ll]
    return np.array([(p.x, p.y) for p in ps], float).reshape(-1, 2)


def rings(d):
    """The outlines of a shape, each with its curves."""
    out, cur = [], []
    for it in d['items']:
        if it[0] == 'l':
            ps = [tuple(it[1]), tuple(it[2])]
        elif it[0] == 'c':
            c = np.array([tuple(v) for v in it[1:5]])
            k = np.linspace(0, 1, 9)[:, None]
            ps = [tuple(v) for v in (1 - k) ** 3 * c[0] + 3 * (1 - k) ** 2 * k * c[1] + 3 * (1 - k) * k * k * c[2] + k ** 3 * c[3]]
        elif it[0] == 're':
            r = it[1]
            ps = [tuple(v) for v in (r.tl, r.tr, r.br, r.bl, r.tl)]
        elif it[0] == 'qu':
            q = it[1]
            ps = [tuple(v) for v in (q.ul, q.ur, q.lr, q.ll, q.ul)]
        else:
            continue
        if cur and math.dist(cur[-1], ps[0]) > 1e-3:
            out.append(cur)
            cur = []
        cur += ps if not cur else ps[1:]
    if cur:
        out.append(cur)
    return [r for r in out if len(r) > 2]


def bar(p):
    """The middle line of a long narrow shape, with its width."""
    from shapely.geometry import MultiPoint
    r = MultiPoint(p).minimum_rotated_rectangle
    if r.geom_type != 'Polygon':
        return None
    c = np.array(r.exterior.coords)[:4]
    a, b = np.hypot(*(c[1] - c[0])), np.hypot(*(c[2] - c[1]))
    if a < b:
        c, a, b = np.roll(c, -1, 0), b, a
    return (c[0] + c[3]) / 2, (c[1] + c[2]) / 2, a, b


class Diagram:
    def __init__(self, pdf, runways, ends=None):
        """runways: [(end, end)] in feet, as published; ends: what they are
        called, in the same order."""
        import warnings
        with warnings.catch_warnings():
            warnings.simplefilter('ignore')
            import pymupdf
        page = pymupdf.open(stream=pdf, filetype='pdf')[0]
        self.ok, self.error = False, None
        draw = page.get_drawings()
        dark = [d for d in draw if d.get('fill') and max(d['fill']) < .3 and 'f' in d['type']]
        bars = []
        for d in dark:
            p = outline(d)
            if len(p) < 4 or max(np.ptp(p[:, 0]), np.ptp(p[:, 1])) < 25:
                continue
            b = bar(p)
            if b and b[3] > .3 and b[2] / b[3] > 8:
                bars.append(b)
        words = [(w[4], (w[0] + w[2]) / 2, (w[1] + w[3]) / 2) for w in page.get_text('words')]
        # On every third diagram the letters are only drawn.
        self.drawn = sum(bool(NAME.match(w[0])) for w in words) < 5
        if self.drawn:
            words = letters.words(draw)
        words = whole(words)
        self.fit(bars, [np.array(r, float) for r in runways], ends, words)
        if not self.ok:
            return
        self.words = [(w, self.to(x, y)) for w, x, y in words]
        far = max(np.abs(np.array(r)).max() for r in runways) + 3000
        self.words = [w for w in self.words if np.abs(w[1]).max() < far]
        self.names = [(w, p) for w, p in self.words if NAME.match(w) and w not in WORDS]
        self.tower = [p for w, p in self.words if w in ('TWR', 'TOWER')]
        # Taxiways and aprons are grey: each shape with its outlines, islands among them.
        self.pavement = [[np.array([self.to(*v) for v in r]) for r in rings(d)] for d in draw
                         if d.get('fill') and .7 < min(d['fill']) and max(d['fill']) < .9 and 'f' in d['type']]
        # Notes about the pavement's strength (S75) look like names, but are
        # not written on it.
        from shapely.geometry import Point, Polygon
        from shapely.ops import unary_union
        ground = unary_union([Polygon(r).buffer(0) for shape in self.pavement for r in shape if len(r) > 2])
        if not ground.is_empty:
            self.names = [(w, p) for w, p in self.names if ground.distance(Point(p)) < 250]
        self.hot = [(f'HS {b[0]}', p) for (a, p), b in zip(self.words, self.words[1:]) if a == 'HS' and re.match(r'^\d+$', b[0])]
        self.runway_text = [w for w, _ in self.words]

    def wrong_way(self, m, k, runways, ends, words):
        """Whether the runway numbers in the drawing are at the wrong ends.
        Runways may fit just as well upside down."""
        votes = 0
        for r, names in zip(runways, ends or []):
            at = {}
            for e in names:
                ps = [m * complex(x, -y) + k for w, x, y in words if w.lstrip('0') == e.lstrip('0')]
                if ps:
                    at[e] = [min(abs(p - complex(*v)) for p in ps) for v in r]
            for e, own in zip(names, (0, 1)):
                if e in at and abs(at[e][0] - at[e][1]) > 1000:
                    votes += 1 if at[e][own] < at[e][1 - own] else -1
        return votes < 0

    def fit(self, bars, runways, called=None, words=()):
        """The turn, scale and place at which its runways lie on the real ones."""
        best = (1e9, None)
        L = [np.hypot(*(r[1] - r[0])) for r in runways]
        first = int(np.argmax(L))
        ends = np.array([p for r in runways for p in r])
        E = np.array([v[0] + 1j * v[1] for v in ends])
        for b in sorted(bars, key=lambda b: -b[2])[:14]:
            for p, q in ((b[0], b[1]), (b[1], b[0])):
                # The page has y downwards.
                z = [complex(p[0], -p[1]), complex(q[0], -q[1])]
                w = [complex(*runways[first][0]), complex(*runways[first][1])]
                m = (w[1] - w[0]) / (z[1] - z[0])
                k = w[0] - m * z[0]
                if self.wrong_way(m, k, runways, called, words):
                    continue
                if len(runways) == 1:  # north is up or to the side on every diagram
                    turn = math.degrees(np.angle(m)) % 90
                    off = min(turn, 90 - turn)
                    up = abs((math.degrees(np.angle(m)) + 180) % 360 - 180)
                    score = off + up / 45
                    pairs = [(z[0], w[0]), (z[1], w[1])]
                else:
                    pairs, score = [], 0
                    T = [m * complex(v[0], -v[1]) + k for c in bars for v in c[:2]]
                    for e in E:
                        j = int(np.argmin([abs(t - e) for t in T]))
                        score += min(abs(T[j] - e), 1500)
                        c = bars[j // 2][j % 2]
                        pairs.append((complex(c[0], -c[1]), e))
                    score /= len(E)
                if score < best[0]:
                    best = (score, pairs)
        if best[1] is None:
            self.error = 'no runway was recognized in the drawing'
            return
        z, w = np.array([p[0] for p in best[1]]), np.array([p[1] for p in best[1]])
        keep = np.ones(len(z), bool)
        for _ in range(3):
            A = np.c_[z[keep], np.ones(keep.sum())]
            (m, k), *_ = np.linalg.lstsq(A, w[keep], rcond=None)
            e = abs(m * z + k - w)
            keep = e < max(60, 2.5 * np.median(e))
        self.m, self.k, self.off = m, k, float(np.median(e))
        if self.off > 150 or keep.sum() < max(2, .5 * len(z)):
            self.error = f'its runways do not lie on the published ones ({self.off:.0f} ft off)'
            return
        self.ok = True

    def to(self, x, y):
        v = self.m * complex(x, -y) + self.k
        return np.array([v.real, v.imag])

    def paved(self, photo, core, step=4):
        """What the FAA draws as taxiway and apron, as a map of the photograph's
        size. Only what hangs together with the known lines: the legend and the
        inset are grey too."""
        from PIL import Image, ImageDraw
        from scipy import ndimage as nd
        h, w = photo.rgb.shape[0] // step, photo.rgb.shape[1] // step
        m = np.zeros((h, w), bool)
        for shape in self.pavement:
            t = np.zeros((h, w), bool)
            for r in shape:
                im = Image.new('1', (w, h))
                ImageDraw.Draw(im).polygon([tuple(v) for v in photo.px(r) / step], fill=1)
                t ^= np.asarray(im)
            m |= t
        c = core[:h * step:step, :w * step:step]
        lab, n = nd.label(m)
        hit = np.bincount(lab[c], minlength=n + 1) * (step * photo.FT) ** 2 > 3000
        hit[0] = False
        m = hit[lab]
        if m.sum() < 200:
            return None
        return np.pad(np.kron(m, np.ones((step, step), bool)), ((0, photo.rgb.shape[0] - h * step), (0, photo.rgb.shape[1] - w * step)))
