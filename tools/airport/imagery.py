"""The picture under the view from the tower, in the form that the game reads
(atc/ui/web/cab.js): square tiles in feet from the airport reference point."""
import json
import math
import os

import numpy as np
from PIL import Image, ImageEnhance

from .sources import SourceError, ahead, tiles

SIZE = 512
# Feet to a pixel, how far it reaches, how well it is kept, and the level of the
# base map that it is made of. The finest is of the airport's photograph.
LEVELS = [(2.5, None, 74, None), (5, 11000, 78, 16), (10, 24000, 74, 15), (20, 54000, 70, 14), (40, 54000, 74, 13), (80, 54000, 80, 12)]


def look(a):
    """The photograph is flat; this gives it the contrast it has to the eye."""
    return ImageEnhance.Color(Image.fromarray(np.clip((a.astype(np.float32) - 112) * 1.12 + 108, 0, 255).astype(np.uint8))).enhance(1.1)


def make(cache, photo, airport, tower, out, say=print):
    """Writes the tiles and their index to a directory, and returns how many
    there are and how many could not be had."""
    lat, lon, kx = photo.lat, photo.lon, photo.kx
    levels, n, bad, size = [], 0, 0, 0
    for ft, reach, _, z in LEVELS:
        if reach:
            ahead(cache, z, lat, lon, kx, math.ceil(reach / SIZE / ft) * SIZE * ft)
    for l, (ft, reach, q, z) in enumerate(LEVELS):
        step, have = SIZE * ft, []
        if reach is None:
            H, W = photo.rgb.shape[:2]
            i0, i1 = math.floor(photo.x0 / step), math.ceil((photo.x0 + W * 2) / step)
            j0, j1 = math.floor((photo.y1 - H * 2) / step), math.ceil(photo.y1 / step)
        else:
            i0, i1, j0, j1 = -math.ceil(reach / step), math.ceil(reach / step), -math.ceil(reach / step), math.ceil(reach / step)
        d = os.path.join(out, str(l))
        os.makedirs(d, exist_ok=True)
        for i in range(i0, i1):
            for j in range(j0, j1):
                X, Y = i * step, (j + 1) * step
                gx, gy = X + (np.arange(SIZE) + .5) * ft, Y - (np.arange(SIZE) + .5) * ft
                if reach is None:
                    c, r = ((gx - photo.x0) / 2).astype(int), ((photo.y1 - gy) / 2).astype(int)
                    c_, r_ = np.clip(c, 0, W - 1), np.clip(r, 0, H - 1)
                    a = photo.rgb[r_][:, c_].copy()
                    empty = (a.sum(2) == 0) | ((c != c_)[None, :] | (r != r_)[:, None])
                    if empty.mean() > .98:
                        continue # nothing is there but what the coarser ones have
                    if empty.any():
                        try:
                            a[empty] = tiles(cache, 16, lat, lon, kx, gx, gy)[empty]
                        except SourceError:
                            continue
                else:
                    try:
                        a = tiles(cache, z, lat, lon, kx, gx, gy)
                    except SourceError:
                        bad += 1
                        continue
                p = os.path.join(d, f'{i}_{j}.webp')
                look(a).save(p, quality=q, method=3)
                size += os.path.getsize(p)
                have.append([i, j])
                n += 1
        levels.append({'ft': ft, 'tiles': have})
    with open(os.path.join(out, 'index.json'), 'w') as f:
        json.dump({'size': SIZE, 'levels': levels, 'tower': [round(float(tower[0])), round(float(tower[1]))],
                   'credit': 'Aerial photograph: USDA NAIP and the USGS National Map (public domain)', 'resolution_m': .6096}, f, separators=(',', ':'))
    say(f'  {n} pictures for the view from the tower, {size / 1e6:.1f} MB' + (f'; {bad} could not be had' if bad else ''))
    return n, bad
