"""Takes the aerial photograph out of USGS US Topo maps.

US Topo maps are GeoPDF files with an orthophoto (NAIP) as one of their
layers, cut into strips. They are works of the US Government and in the
public domain. This puts the strips together and says where every pixel lies.
"""
import re, warnings
import numpy as np
import pymupdf
from PIL import Image
from pyproj import Transformer

UTM = Transformer.from_crs(4269, 26918, always_xy=True)  # NAD83, zone 18N

def photo(path):
    """Returns the picture as an array and a function from longitude and
    latitude to its pixels."""
    d = pymupdf.open(path)
    p = d[0]
    page = d.xref_object(p.xref, compressed=True)
    names = dict(re.findall(r'/(Im\d+) (\d+) 0 R', page))
    strips = []
    for m in re.finditer(rb'q\s+([\d.]+) 0 0 (-?[\d.]+) (-?[\d.]+) (-?[\d.]+) cm\s+/(Im\d+) Do', p.read_contents()):
        w, h, x, y = map(float, m.groups()[:4])
        xref = int(names[m[5].decode()])
        if d.xref_get_key(xref, 'Width')[1] == '9600' and abs(h) < 11:
            strips.append((x, y, w, h, xref))
    left, top = min(s[0] for s in strips), max(s[1] + max(s[3], 0) for s in strips)
    k = 9600 / strips[0][2]  # pixels to a point
    out = np.full((round((top - min(s[1] + min(s[3], 0) for s in strips)) * k) + 2, 9600, 3), 255, np.uint8)
    for x, y, w, h, xref in strips:
        pm = pymupdf.Pixmap(d, xref)
        if pm.n != 3:
            pm = pymupdf.Pixmap(pymupdf.csRGB, pm)
        a = np.frombuffer(pm.samples, np.uint8).reshape(pm.h, pm.w, 3)
        if h < 0:
            a = a[::-1]  # it is drawn upside down
            y, h = y + h, -h
        y += h
        r = round((top - y) * k)
        a = a[:out.shape[0] - r]
        # Strips are padded with white where they reach beyond the picture.
        out[r:r + a.shape[0]] = np.where(a.min(2, keepdims=True) > 253, out[r:r + a.shape[0]], a)
    # Where it lies: the map's viewport names four points of it.
    vp = re.search(r'/BBox\[([^\]]+)\]/Measure (\d+) 0 R/Name<FEFF004D00610070', page)
    x0, y0, x1, y1 = map(float, vp[1].split())
    m = d.xref_object(int(vp[2]), compressed=True)
    num = lambda key: np.array(re.search(key + r'\[([^\]]+)\]', m)[1].split(), float).reshape(-1, 2)
    at, ll = num('/LPTS'), num('/GPTS')
    pts = np.c_[x0 + at[:, 0] * (x1 - x0), y0 + at[:, 1] * (y1 - y0)]
    e, n = UTM.transform(ll[:, 1], ll[:, 0])
    A = np.c_[e, n, np.ones(4)]
    o = A[:, :2].mean(0)
    A[:, :2] -= o
    fit, *_ = np.linalg.lstsq(A, pts, rcond=None)
    off = np.abs(A @ fit - pts).max()
    if off > 0.5:
        raise SystemExit(f'{path}: the four points do not fit: {off:.2f} points off')
    def where(lon, lat):
        e, n = UTM.transform(lon, lat)
        q = (e - o[0])[..., None] * fit[0] + (n - o[1])[..., None] * fit[1] + fit[2]
        return (q[..., 0] - left) * k, (top - q[..., 1]) * k
    return out, where, 1 / np.hypot(*fit[0]) / k
