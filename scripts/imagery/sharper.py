"""Adds the finest scale of the Tower Cab's photographs: 2.5 feet a pixel around
the airport, from the image service of the USGS (NAIP, public domain). Run it
once after build.py, which makes the other scales:

    python -I sharper.py KRIC|KORF <directory for what is fetched>

The survey is newer than the one build.py takes, so around the airport it also
replaces what the coarser scales show."""
import concurrent.futures, hashlib, json, math, os, subprocess, sys
import numpy as np
from PIL import Image

URL = 'https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer/exportImage'
FOOT, SIZE, FT = 60 * 6076.11549, 512, 2.5
N = 6            # tiles to each side of the reference point
PART = 3         # tiles to a request, each way

def main(airport, fetched):
    root = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'resources', 'atc')
    f = json.load(open(os.path.join(root, 'facilities', airport.lower() + '.json')))
    out = os.path.join(root, 'imagery', airport.lower())
    index = json.load(open(os.path.join(out, 'index.json')))
    if index['levels'][0]['ft'] == FT:
        sys.exit('it is there already; run build.py first')
    la0, lo0, kx = f['ref_lat'], f['ref_lon'], FOOT * math.cos(math.radians(f['ref_lat']))
    step = SIZE * FT
    os.makedirs(fetched, exist_ok=True)
    # The service widens an area until its pixels are square in degrees; so they are asked for that way.
    wide = round(PART * SIZE / math.cos(math.radians(la0)))

    def fetch(ij):
        i, j = ij
        path = os.path.join(fetched, f'{airport}_{i}_{j}.jpg')
        w, s, e, n = lo0 + i * step / kx, la0 + j * step / FOOT, lo0 + (i + PART) * step / kx, la0 + (j + PART) * step / FOOT
        for _ in range(12):
            try:
                Image.open(path).load()
                return path
            except (OSError, FileNotFoundError):
                subprocess.run(['curl', '-s', '-m', '90', '-o', path, f'{URL}?bbox={w},{s},{e},{n}&bboxSR=4326&imageSR=4326&size={wide},{PART * SIZE}&bandIds=0,1,2&interpolation=RSP_CubicConvolution&format=jpg&compressionQuality=95&f=image'])
        raise SystemExit('could not fetch ' + path)

    parts = [(i, j) for i in range(-N, N, PART) for j in range(-N, N, PART)]
    with concurrent.futures.ThreadPoolExecutor(3) as pool:
        paths = list(pool.map(fetch, parts))
    whole, old = Image.new('RGB', (2 * N * SIZE,) * 2), Image.new('RGB', (N * SIZE,) * 2)
    for (i, j), p in zip(parts, paths):
        whole.paste(Image.open(p).convert('RGB').resize((PART * SIZE, PART * SIZE), Image.LANCZOS), ((i + N) * SIZE, (N - j - PART) * SIZE))
    h = N // 2
    for i in range(-h, h):
        for j in range(-h, h):
            old.paste(Image.open(os.path.join(out, '0', f'{i}_{j}.webp')), ((i + h) * SIZE, (h - j - 1) * SIZE))
    # The survey is a newer one, in another season. Each color gets the curve
    # that spreads it as in the old one, from the darkest woods to the roofs.
    new, was, at = np.asarray(whole), np.asarray(old), [0, .5, 2, 5, 12, 25, 40, 55, 70, 82, 90, 95, 98, 99.5, 100]
    curves = [np.interp(np.arange(256), np.percentile(new[::4, ::4, c], at) + np.arange(len(at)) * 1e-3, np.percentile(was[::2, ::2, c], at)) for c in range(3)]
    whole = Image.fromarray(np.stack([curves[c][new[:, :, c]] for c in range(3)], 2).round().astype(np.uint8))
    # It takes the place of the old one in the coarser scales too, so that the
    # airport is the same at every distance. It fades out over the last 700 feet.
    edge = np.arange(2 * N * SIZE)
    edge = np.clip(np.minimum(edge, edge[::-1]) * FT / 700, 0, 1)
    fade = Image.fromarray((np.minimum(edge[:, None], edge[None, :]) * 255).astype(np.uint8))
    for l, level in enumerate(index['levels']):
        by, big = round(level['ft'] / FT), SIZE * level['ft']
        part, mask, half = whole.reduce(by), fade.reduce(by), N * step
        for i in range(math.floor(-half / big), math.ceil(half / big)):
            for j in range(math.floor(-half / big), math.ceil(half / big)):
                path = os.path.join(out, str(l), f'{i}_{j}.webp')
                t = Image.open(path).convert('RGB')
                t.paste(part, (round((-half - i * big) / level['ft']), round(((j + 1) * big - half) / level['ft'])), mask)
                t.save(path, quality=80, method=5)

    for l in reversed(range(len(index['levels']))):
        os.rename(os.path.join(out, str(l)), os.path.join(out, str(l + 1)))
    os.makedirs(os.path.join(out, '0'))
    tiles = [[i, j] for i in range(-N, N) for j in range(-N, N)]
    for i, j in tiles:
        x, y = (i + N) * SIZE, (N - j - 1) * SIZE
        whole.crop((x, y, x + SIZE, y + SIZE)).save(os.path.join(out, '0', f'{i}_{j}.webp'), quality=78, method=5)
    index['levels'].insert(0, {'ft': FT, 'tiles': tiles})
    index['resolution_m'] = FT * .3048
    index['service'] = [{'file': os.path.basename(p), 'sha256': hashlib.sha256(open(p, 'rb').read()).hexdigest()} for p in paths]
    json.dump(index, open(os.path.join(out, 'index.json'), 'w'), separators=(',', ':'))
    print(airport, len(tiles), 'tiles', round(sum(os.path.getsize(os.path.join(out, '0', t)) for t in os.listdir(os.path.join(out, '0'))) / 1e6, 1), 'MB')

main(*sys.argv[1:])
