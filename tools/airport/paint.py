"""Finds painted lines on the photograph, and puts lines onto them."""
import numpy as np
from scipy import ndimage as nd

STEP = 8.0


def length(p):
    return float(np.hypot(*np.diff(p, axis=0).T).sum()) if len(p) > 1 else 0.


def stations(p):
    return np.r_[0, np.cumsum(np.hypot(*np.diff(p, axis=0).T))]


def at(p, d):
    s = stations(p)
    return np.stack([np.interp(d, s, p[:, 0]), np.interp(d, s, p[:, 1])], -1)


def resample(p, step=STEP):
    n = max(2, int(round(length(p) / step)) + 1)
    return at(p, np.linspace(0, length(p), n))


def normals(p, soft=1.5):
    t = np.gradient(p, axis=0)
    if len(p) > 4:
        t = nd.gaussian_filter1d(t, soft, axis=0, mode='nearest')
    t /= np.maximum(1e-9, np.hypot(*t.T))[:, None]
    return np.c_[t[:, 1], -t[:, 0]]  # to the right


def sample_rgb(photo, p):
    """The colors at places, over about ten feet."""
    q = photo.px(p).round().astype(int)
    h, w = photo.rgb.shape[:2]
    out = np.zeros((len(p), 3), np.float32)
    for a, b in ((0, 0), (-2, 0), (2, 0), (0, -2), (0, 2)):
        out += photo.rgb[np.clip(q[:, 1] + b, 0, h - 1), np.clip(q[:, 0] + a, 0, w - 1)]
    return out / 5


def thin(p, tol=.5):
    """Leaves out places that do not matter (Douglas-Peucker)."""
    if len(p) < 3:
        return p
    a, b = p[0], p[-1]
    d = b - a
    n = np.hypot(*d)
    v = p - a
    e = np.hypot(*v.T) if n < 1e-6 else abs(d[0] * v[:, 1] - d[1] * v[:, 0]) / n
    if n > 1e-6:
        s = v @ d / n
        e = np.where(s < 0, np.hypot(*v.T), np.where(s > n, np.hypot(*(p - b).T), e))
    i = int(e.argmax())
    if e[i] <= tol:
        return np.array([a, b])
    return np.vstack([thin(p[:i + 1], tol)[:-1], thin(p[i:], tol)])


class Paint:
    """How yellow and how line-like each place on the photograph is."""

    def __init__(self, photo):
        self.photo = photo
        im = photo.rgb.astype(np.float32)
        yellow = (im[..., 0] + im[..., 1]) / 2 - im[..., 2]
        self.light = im.mean(2)
        self.red = im[..., 0] - (im[..., 1] + im[..., 2]) / 2
        d = yellow - nd.uniform_filter(yellow, 13)
        # White lines on old pavement count for hold lines and stands: they have faded.
        best = np.full(d.shape, -9e9, np.float32)
        for k in range(12):
            t, n = np.pi * k / 12, 13
            ker = np.zeros((n, n), np.float32)
            for s in np.linspace(-6, 6, 25):
                ker[int(round(6 + s * np.sin(t))), int(round(6 + s * np.cos(t)))] = 1
            best = np.maximum(best, nd.convolve(d, ker / ker.sum()))
        v = np.clip(best * 16, 0, 255)
        self.raw = v
        disc = np.hypot(*np.mgrid[-3:4, -3:4]) <= 3.2
        self.line = nd.white_tophat(v, footprint=disc)
        self.yellow = d
        self.none = im.sum(2) == 0  # no photograph here

    def sample(self, img, p, order=1):
        q = self.photo.px(p)
        return nd.map_coordinates(img, [q[..., 1].ravel(), q[..., 0].ravel()], order=order, mode='nearest').reshape(q.shape[:-1])

    def profile(self, p, reach, inc=1.0, img=None):
        o = np.arange(-reach, reach + .01, inc)
        return o, self.sample(self.line if img is None else img, p[:, None] + o[None, :, None] * normals(p)[:, None])

    def seen(self, p):
        """How much of a line has paint under it, 0 to 1."""
        q = resample(p, 5.)
        o, v = self.profile(q, 14)
        m = abs(o) <= 3
        return float((v[:, m].max(1) - np.median(v, 1) > 9).mean())

    def pull(self, p, reach=16., beside=None):
        """Moves a line sideways onto the paint beside it, smoothly. Returns
        it, how far each place moved, and where there was paint. beside says
        for places whether they lie along the side of the pavement: the paint
        there is the taxiway's edge, and the centerline is looked for further off."""
        q = resample(p)
        wrong = None
        if beside is not None and len(q) > 3:
            wide = np.arange(-34., 34.1, 1.)
            wrong = beside(q[:, None] + wide[None, :, None] * normals(q)[:, None], normals(q))
            if wrong[:, 34].sum() * STEP < 50:
                wrong = None
            else:
                reach = 34.
        o, v = self.profile(q, reach)
        v = np.minimum(v - np.median(v, 1)[:, None], 60) - .35 * abs(o)[None]
        if wrong is not None:
            v = v - 45. * wrong
            v[~wrong[:, 34]] -= 60. * (abs(o) > 16)
        # The way through the offsets that sees the most paint and bends least.
        n, m = v.shape
        cost = abs(o[:, None] - o[None])
        cost = np.where(cost > 3, 1e6, cost * 14)
        best, back = v[0].copy(), np.zeros((n, m), int)
        for i in range(1, n):
            t = best[None] - cost
            back[i] = t.argmax(1)
            best = t[np.arange(m), back[i]] + v[i]
        j = int(best.argmax())
        off = np.zeros(n)
        for i in range(n - 1, -1, -1):
            off[i] = o[j]
            j = back[i, j] if i else j
        on = self.sample(self.line, q + normals(q) * off[:, None]) - np.median(self.profile(q, reach)[1], 1) > 9
        on = nd.binary_opening(nd.binary_closing(on, iterations=2), iterations=1) if n > 6 else on
        if on.mean() < .25:
            return q, np.zeros(n), np.zeros(n, bool)
        # Between what is painted, the line keeps the offset that it has beside it.
        i = np.arange(n)
        off = np.interp(i, i[on], off[on])
        off = nd.gaussian_filter1d(off, 2., mode='nearest') if n > 4 else off
        return q + normals(q) * off[:, None], off, on

    def hold(self, line, lo, hi):
        """Looks for a runway hold line across a taxiway between two distances
        along it: a yellow band across the whole width, not only where the
        centerline is. The red signs that are painted beside most of them count
        for it. Returns where, and how sure that is: from 4.5 on it is one."""
        if hi - lo < 3:
            return None, 0
        n = length(line)
        d = np.arange(max(0., lo - 24), min(n, hi + 24), 2.)
        if len(d) < 6:
            return None, 0
        p = at(line, d)
        s = normals(p, 6)
        o = np.arange(-32, 32.1, 2.)
        o = o[abs(o) > 4]
        r = self.sample(self.red, p[:, None] + o[None, :, None] * s[:, None])
        r = np.sort(r - np.median(r, 1)[:, None], 1)[:, -10:].mean(1)
        r = nd.maximum_filter1d(nd.uniform_filter1d(r, 5), 27) - np.median(r)
        o = o[abs(o) <= 24]
        cut = len(o) // 5
        z = np.zeros(len(d))
        # It need not be square to the line.
        for t in np.radians([0, -12, 12, -24, 24, -36, 36]):
            v = s * np.cos(t) + np.c_[-s[:, 1], s[:, 0]] * np.sin(t)
            g = p[:, None] + o[None, :, None] * v[:, None]
            y = np.sort(self.sample(self.yellow, g), 1)[:, cut:-cut].mean(1)
            w = nd.uniform_filter1d((self.sample(self.raw, g) > 25).mean(1), 3)
            z = np.maximum(z, np.where((w > .8) & (y > 2), y + np.clip(r / 3, 0, 4) - abs(t) * 2, 0))
        z[(d < lo) | (d > hi)] = 0
        i = int(z.argmax())
        return float(d[i]), float(z[i])
