#!/usr/bin/env python3
"""Outlines the pavement of an airport as the aerial photograph has it.

    python3 -I scripts/survey/pavement.py kric <directory of photograph>

Pavement is grey; grass, trees and earth are not. What is more than 90 feet
from the pavement of the FAA diagram and from every ground line is left out:
car parks and roads are pavement too. Buildings of the diagram are moved to
where the photograph has their edges; those that a "building" line in
*_ground.txt outlines are taken from there. Run it after trace.py.
"""
import json, math, os, sys
import numpy as np
from PIL import Image, ImageDraw
from scipy import ndimage as nd
from skimage import measure

Image.MAX_IMAGE_PIXELS = None
FOOT = 60 * 6076.11549
GREY = {'kric': .085, 'korf': .085, 'krdu': .085}  # how much color pavement has at most
TAN = .15  # and next to a line that aircraft follow, where the concrete is yellowish


def main(airport, at):
    root = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'resources', 'atc')
    src = os.path.join(root, 'sources', airport)
    f = json.load(open(os.path.join(root, 'facilities', airport + '.json')))
    chart, survey = json.load(open(src + '_taxi_chart.json')), json.load(open(src + '_survey.json'))
    pos = json.load(open(f'{at}/{airport}.pos'))
    ft = pos['ft']
    im = Image.open(f'{at}/{airport}.png').convert('RGB')
    size = im.size
    rgb = np.asarray(im).astype(np.float32)
    r, g, b = [nd.gaussian_filter(rgb[..., i], 1.0) for i in range(3)]
    top = np.maximum(r, g)
    sat = (top - b) / (np.maximum(top, b) + 1)
    lum = (r + g + b) / 3
    kx = FOOT * math.cos(math.radians(f['ref_lat']))
    cal = chart['calibration']
    line = lambda c, v: c[0][1] + (v - c[0][0]) * (c[1][1] - c[0][1]) / (c[1][0] - c[0][0])
    place = lambda p: ((line(cal['x'], p[0]) - f['ref_lon']) * kx, (line(cal['y'], p[1]) - f['ref_lat']) * FOOT)
    px = lambda p: ((p[0] - pos['x0']) / ft, (pos['y1'] - p[1]) / ft)

    # Buildings first: they are cut out of the pavement.
    fixed, islands, extra = [], [], []
    for l in open(src + '_ground.txt'):
        w = l.split('#')[0].split()
        if w and w[0] in ('building', 'grass', 'paved'):
            {'building': fixed, 'grass': islands, 'paved': extra}[w[0]].append([tuple(map(float, v.split(','))) for v in w[1:]])
    grad = nd.gaussian_gradient_magnitude(lum, 1.2)
    grad = np.minimum(grad, np.percentile(grad, 97))
    buildings = [list(r) for r in fixed]
    done = Image.new('1', size)
    for r in fixed: ImageDraw.Draw(done).polygon([px(p) for p in r], fill=1)
    done = nd.binary_dilation(np.asarray(done), iterations=8)
    for ring in chart['buildings']:
        p = np.array([px(place(v)) for v in ring])
        p = np.vstack([p, p[:1]])
        s = np.r_[0, np.cumsum(np.hypot(*np.diff(p, axis=0).T))]
        q = np.arange(0, s[-1], 2)
        o = np.c_[np.interp(q, s, p[:, 0]), np.interp(q, s, p[:, 1])]
        best = (-1, 0, 0)
        for dx in range(-32, 33, 2):
            for dy in range(-32, 33, 2):
                y, x = (o[:, 1] + dy).astype(int), (o[:, 0] + dx).astype(int)
                if x.min() < 0 or y.min() < 0 or x.max() >= size[0] or y.max() >= size[1]: continue
                v = grad[y, x].mean() - .02 * math.hypot(dx, dy)
                best = max(best, (v, dx, dy))
        if best[0] < 0: continue
        moved = [(pos['x0'] + (x + best[1]) * ft, pos['y1'] - (y + best[2]) * ft) for x, y in p[:-1]]
        m = Image.new('1', size); ImageDraw.Draw(m).polygon([px(v) for v in moved], fill=1); m = np.asarray(m)
        if not m.any() or (m & done).sum() > .08 * m.sum(): continue
        buildings.append(moved)
        print('building at', round(moved[0][0]), round(moved[0][1]), 'moved', best[1] * ft, best[2] * -ft)

    drawn, dd = Image.new('1', size), None
    dd = ImageDraw.Draw(drawn)
    # An outline within another is an island: they are filled in turn.
    acc = np.zeros((size[1], size[0]), bool)
    for ring in chart['pavement']:
        m = Image.new('1', size); ImageDraw.Draw(m).polygon([px(place(v)) for v in ring], fill=1)
        acc ^= np.asarray(m)
    N = {n['id']: (n['x'], n['y']) for n in survey['nodes']}
    for e in survey['edges']:
        dd.line([px(v) for v in [N[e['from']]] + e.get('course', []) + [N[e['to']]]], fill=1, width=int(80 / ft))
    core = np.asarray(drawn)
    zone = nd.distance_transform_edt(~(acc | core)) < 90 / ft
    road = nd.distance_transform_edt(~core)
    grey = ((sat < GREY[airport]) | (sat < TAN) & ((road < 25 / ft) | (nd.distance_transform_edt(acc) > 55 / ft))) & (lum > 60)
    for r in islands:
        m = Image.new('1', size); ImageDraw.Draw(m).polygon([px(v) for v in r], fill=1); grey &= ~np.asarray(m)
    grey = nd.binary_closing(grey, iterations=4)
    grey = measure.label(~grey, connectivity=1)
    n = np.bincount(grey.ravel()); n[0] = 0
    grey = (grey == 0) | (n[grey] < 5000 / ft / ft)
    # narrow things are roads
    d = nd.distance_transform_edt(grey) > 15 / ft
    grey = nd.distance_transform_edt(~d) <= 15 / ft
    ok = grey & zone
    # what the lines go over is paved, whatever it looks like: rubber, shade, oil
    ok |= nd.binary_erosion(core, iterations=int(15 / ft))
    for r in extra:
        m = Image.new('1', size); ImageDraw.Draw(m).polygon([px(v) for v in r], fill=1); ok |= np.asarray(m)
    m = Image.new('1', size)
    for r in buildings: ImageDraw.Draw(m).polygon([px(v) for v in r], fill=1)
    ok &= ~np.asarray(m)
    lab = measure.label(ok, connectivity=1)
    keep = np.unique(lab[core & ok]); ok = np.isin(lab, keep[keep > 0])
    ok = ~nd.binary_opening(~ok, iterations=5)
    hole = measure.label(~ok, connectivity=1); n = np.bincount(hole.ravel()); n[0] = 0
    ok |= (hole > 0) & (n[hole] < 2500 / ft / ft)
    soft = nd.gaussian_filter(np.pad(ok, 1).astype(np.float32), 2.0)
    rings = []
    for c in measure.find_contours(soft, .5):
        c = measure.approximate_polygon(c, 2.0)[:-1] - 1
        if len(c) < 3: continue
        x, y = pos['x0'] + (c[:, 1] + .5) * ft, pos['y1'] - (c[:, 0] + .5) * ft
        area = abs(np.dot(x, np.roll(y, 1)) - np.dot(y, np.roll(x, 1))) / 2
        if area > 2500: rings.append((area, [[round(float(a), 1), round(float(b), 1)] for a, b in zip(x, y)]))
    rings.sort(key=lambda v: -v[0])
    survey['pavement'] = [r for _, r in rings]
    survey['buildings'] = [[[round(float(x), 1), round(float(y), 1)] for x, y in r] for r in buildings]
    json.dump(survey, open(src + '_survey.json', 'w'), separators=(',', ':'))
    print(airport, len(rings), 'outlines of pavement with', sum(len(r) for _, r in rings), 'corners;', len(buildings), 'buildings')


main(*sys.argv[1:])
