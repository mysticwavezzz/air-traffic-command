"""Pictures of the network over the photograph."""
import numpy as np

from .paint import at, length
from shapely.geometry import LineString
from shapely.ops import unary_union
from PIL import Image, ImageDraw, ImageFont

RUNWAY_HALF = 75.  # feet from a runway's centerline to its edge


def line_parts(g):
    """The lines of a shapely geometry, one by one."""
    if g.is_empty:
        return []
    if g.geom_type == 'LineString':
        return [g]
    return [x for x in getattr(g, 'geoms', []) if x.geom_type == 'LineString' and not x.is_empty]


COLOR = {'taxiway': (255, 210, 0), 'ramp': (0, 220, 255), 'protected': (255, 70, 70), 'runway': (255, 255, 255)}


def font(n):
    try:
        return ImageFont.load_default(n)
    except TypeError:
        return ImageFont.load_default()


def picture(photo, field=None, box=None, scale=None, lines=None, nodes=True, title='', most=2600):
    """field: what build made; lines: [(color, points)] to draw instead."""
    if box is None:
        pts = np.vstack([e.p for e in field.E]) if field else np.vstack([p for _, p in lines])
        box = (*(pts.min(0) - 250), *(pts.max(0) + 250))
    x0, y0, x1, y1 = box
    scale = scale or min(1.5, most / max(x1 - x0, y1 - y0))
    w, h = int((x1 - x0) * scale), int((y1 - y0) * scale)
    a, b = photo.px(np.array([x0, y1])), photo.px(np.array([x1, y0]))
    im = Image.fromarray(photo.rgb).transform((w, h), Image.AFFINE, ((b[0] - a[0]) / w, 0, a[0], 0, (b[1] - a[1]) / h, a[1]), Image.BICUBIC)
    im = Image.eval(im, lambda v: int(v * .75))
    d = ImageDraw.Draw(im)
    px = lambda p: [((v[0] - x0) * scale, (y1 - v[1]) * scale) for v in p]
    wide = max(1, round(1.6 * max(1, scale)))
    for c, p in lines or []:
        d.line(px(p), fill=c, width=wide)
    if field:
        # Every stretch is drawn once, and not on a runway: a line leads up to the runway's edge.
        for e in field.E:
            if e.kind == 'runway':
                d.line(px(e.p), fill=COLOR['runway'], width=wide)
        runways = [LineString(e.p).buffer(RUNWAY_HALF) for e in field.E if e.kind == 'runway' and len(e.p) > 1]
        band = unary_union(runways) if runways else None
        covered = []  # what is drawn already, each with its bounds
        frame = np.array([x0 - 20, y0 - 20, x1 + 20, y1 + 20])
        for e in sorted((e for e in field.E if e.kind not in ('runway', 'protected')), key=lambda e: e.kind != 'taxiway'):  # a runway crossing is not painted
            g = LineString(e.p)
            u = np.array(g.bounds)
            if u[0] > frame[2] or u[2] < frame[0] or u[1] > frame[3] or u[3] < frame[1]:
                continue
            if band is not None:
                g = g.difference(band)
            near = [c for v, c in covered if v[0] <= u[2] and v[2] >= u[0] and v[1] <= u[3] and v[3] >= u[1]]
            if near and not g.is_empty:
                g = g.difference(unary_union(near))
            c = COLOR.get(e.kind, (255, 210, 0))
            col = c if e.seen >= .5 else tuple(int(v * .62 + 30) for v in c)
            for piece in line_parts(g):
                d.line(px(list(piece.coords)), fill=col, width=wide)
            if not g.is_empty:  # lines on the same paint are one line
                g = g.buffer(6)
                covered.append((g.bounds, g))
        if nodes:
            f = font(max(10, int(11 * min(1.6, scale))))
            r = max(1.5, 4 * scale / 1.0)
            for n, p in field.V.items():
                x, y = px([p])[0]
                if not (0 <= x < w and 0 <= y < h):
                    continue
                k = field.kind[n]
                c = {'hold': (255, 0, 0) if field.hold.get(n, {}).get('seen') else (255, 140, 0), 'runway': (255, 255, 255), 'parking': (0, 255, 90)}.get(k, (255, 230, 120))
                if k == 'junction':
                    d.ellipse([x - r / 2, y - r / 2, x + r / 2, y + r / 2], fill=c)
                else:
                    d.ellipse([x - r, y - r, x + r, y + r], outline=c, width=2)
                if k == 'parking' and scale > .45:
                    d.text((x + r, y - r), n, fill=c, font=f)
            # The longest lines first. A name is not written again near itself,
            # and never over another one.
            took = []
            long = [e for e in field.E if e.name and e.kind == 'taxiway']
            for e in sorted(long, key=lambda e: -length(e.p)):
                x, y = px(at(e.p, np.array([length(e.p) / 2])))[0]
                if not (0 <= x < w and 0 <= y < h):
                    continue
                r = d.textbbox((x, y), e.name, font=f, anchor='mm')
                if any(n == e.name and np.hypot(x - u, y - v) < 320 or r[0] - 4 < s[2] and r[2] + 4 > s[0] and r[1] - 3 < s[3] and r[3] + 3 > s[1] for n, u, v, s in took):
                    continue
                took.append((e.name, x, y, r))
                d.text((x, y), e.name, fill=(255, 255, 255), font=f, anchor='mm', stroke_width=2, stroke_fill=(0, 0, 0))
    if title:
        d.text((10, 8), title, fill=(255, 255, 255), font=font(20), stroke_width=2, stroke_fill=(0, 0, 0))
    return im
