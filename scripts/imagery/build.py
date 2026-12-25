#!/usr/bin/env python3
"""Makes the aerial pictures for the Tower Cab out of US Topo maps.

    pip install pymupdf numpy pillow pyproj
    python3 -I scripts/imagery/build.py KRIC /path/to/maps

The maps (see AIRPORTS) come from
https://prd-tnm.s3.amazonaws.com/StagedProducts/Maps/USTopo/PDF/VA/ . Each
picture is turned into the simulator's own flat coordinates, feet from the
airport reference point, so that it lies under the runways without any more
arithmetic, and is cut into square tiles at several scales.
"""
import hashlib, json, math, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
from PIL import Image, ImageEnhance
import quads

Image.MAX_IMAGE_PIXELS = None
SIZE = 512
FOOT = 60 * 6076.11549  # feet to a degree of latitude, as facility.Project has it
# How many feet a pixel is, and how far from the middle the tiles reach. The
# photograph has pixels of 5 feet.
LEVELS = [(5, 11000), (10, 24000), (20, 54000), (40, 54000), (80, 54000)]
AIRPORTS = {
    # The tower stands where the FAA airport diagram has it.
    'KRIC': dict(tower=(37.51354, -77.33292), maps={
        'Drewrys_Bluff_20220920': (37.375, -77.5), 'Dutch_Gap_20220920': (37.375, -77.375), 'Roxbury_20220920': (37.375, -77.25),
        'Richmond_20220920': (37.5, -77.5), 'Seven_Pines_20220920': (37.5, -77.375), 'Quinton_20220920': (37.5, -77.25),
        'Yellow_Tavern_20220920': (37.625, -77.5), 'Studley_20220920': (37.625, -77.375), 'Manquin_20220920': (37.625, -77.25)}),
    'KORF': dict(tower=(36.8900, -76.1952), bay=(3200, 15100, (58, 88, 76)), maps={
        'Norfolk_South_20220921': (36.75, -76.375), 'Kempsville_20230731': (36.75, -76.25), 'Princess_Anne_20220921': (36.75, -76.125),
        'Norfolk_North_20220921': (36.875, -76.375), 'Little_Creek_20220921': (36.875, -76.25), 'Cape_Henry_20220921': (36.875, -76.125)}),
}

def main(airport, maps):
    a = AIRPORTS[airport]
    root = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'resources', 'atc')
    f = json.load(open(os.path.join(root, 'facilities', airport.lower() + '.json')))
    la0, lo0 = f['ref_lat'], f['ref_lon']
    kx = FOOT * math.cos(math.radians(la0))
    out = os.path.join(root, 'imagery', airport.lower())
    tiles, sources = {}, []
    for name, (south, west) in a['maps'].items():
        path = os.path.join(maps, f'VA_{name}_TM_geo.pdf')
        full, where, res = quads.photo(path)
        sources.append({'map': f'VA_{name}_TM_geo.pdf', 'sha256': hashlib.sha256(open(path, 'rb').read()).hexdigest()})
        x0, x1, y0, y1 = (west - lo0) * kx, (west + .125 - lo0) * kx, (south - la0) * FOOT, (south + .125 - la0) * FOOT
        # The survey's own processing is flat; this gives it the contrast it has to the eye.
        pic, by = ImageEnhance.Color(Image.fromarray(np.clip((full.astype(np.float32) - 112) * 1.22 + 104, 0, 255).astype(np.uint8))).enhance(1.12), 1
        for l, (ft, reach) in enumerate(LEVELS):
            if l:
                pic, by = pic.reduce(2), by * 2
            step = SIZE * ft
            for i in range(math.floor(max(x0, -reach) / step), math.ceil(min(x1, reach) / step)):
                for j in range(math.floor(max(y0, -reach) / step), math.ceil(min(y1, reach) / step)):
                    X, Y = i * step, (j + 1) * step  # its upper left corner
                    px, py = where(np.array([X, X + step, X]) / kx + lo0, np.array([Y, Y, Y - step]) / FOOT + la0)
                    px, py = px / by, py / by
                    m = ((px[1] - px[0]) / SIZE, (px[2] - px[0]) / SIZE, px[0], (py[1] - py[0]) / SIZE, (py[2] - py[0]) / SIZE, py[0])
                    part = pic.transform((SIZE, SIZE), Image.AFFINE, m, Image.BICUBIC)
                    # Only what lies inside the map's own borders; the sheet next to it has the rest.
                    gx, gy = X + (np.arange(SIZE) + .5) * ft, Y - (np.arange(SIZE) + .5) * ft
                    # The very edge of a sheet is white paper: what is just inside is drawn out over it.
                    e, near = 8 + 1.5 * ft, lambda v, lo, hi: np.clip(np.arange(SIZE), *(lambda k: (k[0], k[-1]) if len(k) else (0, SIZE - 1))(np.where((v >= lo + e) & (v < hi - e))[0]))
                    part = Image.fromarray(np.asarray(part)[near(gy, y0, y1)][:, near(gx, x0, x1)])
                    if 'bay' in a: # there is no photograph of the open water, and the map is white there
                        bx, by_, water = a['bay']
                        px_ = np.array(part)
                        px_[((gx > bx)[None, :] & (gy > by_)[:, None]) & (px_.min(2) > 150)] = water
                        part = Image.fromarray(px_)
                    mask = ((gx >= x0 - ft) & (gx < x1 + ft))[None, :] & ((gy >= y0 - ft) & (gy < y1 + ft))[:, None]
                    t = tiles.setdefault((l, i, j), Image.new('RGB', (SIZE, SIZE), a.get('beyond', (44, 62, 58))))
                    t.paste(part, (0, 0), Image.fromarray(mask))
        print(name, f'{res:.3f} m')
    n = 0
    for (l, i, j), t in tiles.items():
        d = os.path.join(out, str(l))
        os.makedirs(d, exist_ok=True)
        p = os.path.join(d, f'{i}_{j}.webp')
        t.save(p, quality=[80, 74, 70, 74, 80][l], method=5)
        n += os.path.getsize(p)
    tx, ty = (a['tower'][1] - lo0) * kx, (a['tower'][0] - la0) * FOOT
    have = {}
    for l, i, j in sorted(tiles):
        have.setdefault(l, []).append([i, j])
    json.dump({'size': SIZE, 'levels': [{'ft': ft, 'tiles': have[l]} for l, (ft, _) in enumerate(LEVELS)], 'tower': [round(tx), round(ty)],
               'credit': 'Aerial photograph: USDA NAIP, by way of USGS US Topo (public domain)', 'resolution_m': 1.524, 'sources': sources},
              open(os.path.join(out, 'index.json'), 'w'), separators=(',', ':'))
    print(len(tiles), 'tiles', round(n / 1e6, 1), 'MB')

main(*sys.argv[1:])
