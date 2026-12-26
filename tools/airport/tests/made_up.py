"""A small airport that does not exist, drawn as a photograph would show it:
for the tests, so that they need neither network nor data."""
import math

import numpy as np
from PIL import Image, ImageDraw

LAT, LON, KX = 38., -78., 60 * 6076.11549 * math.cos(math.radians(38.))
SIDE = 4000.


class Photo:
    FT, x0, y1 = 2.0, -SIDE, SIDE
    missing, parts, rough, when, lat, lon, kx = 0, 1, [], '2024-06-01', LAT, LON, KX

    def __init__(self, holds=True, link=True):
        n = int(2 * SIDE / self.FT)
        im = Image.new('RGB', (n, n), (92, 104, 66))
        d = ImageDraw.Draw(im)
        at = lambda *ps: [tuple(self.px(np.array(p, float))) for p in ps]
        line = lambda ps, c, w: d.line(at(*ps), fill=c, width=max(1, round(w / self.FT)), joint='curve')
        gray, yellow = (120, 120, 118), (205, 170, 40)
        line([(-3000, 0), (3000, 0)], gray, 150)
        for x in (-2900, 0, 2900):
            line([(x, 0), (x, 500)], gray, 90)
        line([(-2945, 500), (2945, 500)], gray, 90)
        d.rectangle(at((-600, 1200), (600, 500))[0] + at((-600, 1200), (600, 500))[1], fill=(150, 150, 146))
        # The paint, some feet beside where the map has the lines.
        line([(-2900, 504), (2900, 504)], yellow, 2)
        for x in (-2900, 0, 2900):
            line([(x + 3, 0), (x + 3, 504)], yellow, 2)
            if holds:
                line([(x - 42, 262), (x + 42, 262)], yellow, 6)
        rng = np.random.default_rng(1)
        self.rgb = np.clip(np.asarray(im).astype(int) + rng.integers(-4, 5, (n, n, 1)), 0, 255).astype(np.uint8)

    def px(self, p):
        p = np.asarray(p, float)
        return np.stack([(p[..., 0] - self.x0) / self.FT - .5, (self.y1 - p[..., 1]) / self.FT - .5], -1)


def geo(x, y):
    return [LON + x / KX, LAT + y / (60 * 6076.11549)]


def end(id, x, heading):
    lon, lat = geo(x, 0)
    return {'id': id, 'lat': lat, 'lon': lon, 'heading': heading, 'ils': 'ILS', 'marking': 'PIR', 'elevation': 100, 'displaced_ft': 0}


def airport():
    return {'icao': 'KZZZ', 'faa': 'ZZZ', 'name': 'MADE UP', 'city': 'NOWHERE', 'lat': LAT, 'lon': LON, 'elevation': 100, 'runways_without_position': [],
            'runways': [{'id': '9/27', 'width_ft': 150, 'length_ft': 6000, 'ends': [end('9', -3000, 90), end('27', 3000, 270)]}]}


def way(name, *ps, kind='taxiway'):
    return {'id': name, 'class': kind, 'subtype': 'airport', 'tags': {'aeroway': kind, 'ref': name}, 'shape': {'type': 'LineString', 'coordinates': [geo(*p) for p in ps]}}


def features(more=()):
    return [way('A', (-2900, 500), (0, 500), (2900, 500)), way('A1', (-2900, 0), (-2900, 500)), way('A2', (0, 0), (0, 500)), way('A3', (2900, 0), (2900, 500)), *more]


def gathered(photo=None, more=(), names=()):
    return {'airport': airport(), 'features': features(more), 'buildings': [], 'photo': photo or Photo(), 'diagram': None, 'names': list(names)}
