"""Reads the FAA airport diagram: what the taxiways are called, where the
tower and the hot spots are, and which pavement the FAA draws.

The diagram is a vector drawing. Its runways are matched with the published
runway ends, which gives its scale without reading the degrees off its frame.
"""
import itertools
import math
import re

import numpy as np

NAME = re.compile(r'^[A-Z]{1,2}\d{0,2}$')
WORDS = set('BE IS OF TO UP IN ON AT OR NE SE NW SW NO BY AS IF US HS VA FT ID UTC W'.split()) - {'W'}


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
    def __init__(self, pdf, runways):
        """runways: [(end, end)] in feet, as published."""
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
        self.fit(bars, [np.array(r, float) for r in runways])
        if not self.ok:
            return
        words = page.get_text('words')
        self.words = [(w[4], self.to((w[0] + w[2]) / 2, (w[1] + w[3]) / 2)) for w in words]
        far = max(np.abs(np.array(r)).max() for r in runways) + 3000
        self.words = [w for w in self.words if np.abs(w[1]).max() < far]
        self.names = [(w, p) for w, p in self.words if NAME.match(w) and w not in WORDS]
        self.tower = [p for w, p in self.words if w in ('TWR', 'TOWER')]
        self.pavement = [np.array([self.to(*v) for v in outline(d)]) for d in draw
                         if d.get('fill') and .7 < min(d['fill']) and max(d['fill']) < .9 and 'f' in d['type']]
        self.hot = [(f'HS {b[0]}', p) for (a, p), b in zip(self.words, self.words[1:]) if a == 'HS' and re.match(r'^\d+$', b[0])]
        self.runway_text = [w for w, _ in self.words]

    def fit(self, bars, runways):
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
