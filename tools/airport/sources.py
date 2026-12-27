"""Where the facts about an airport come from, and a cache of them.

Every file is fetched once and kept under its address, with when it was
fetched and its SHA-256, so that a registration can be repeated without the
network and gives the same result.
"""
import concurrent.futures as cf
import csv
import datetime as dt
import hashlib
import io
import json
import math
import os
import re
import time
import urllib.error
import urllib.parse
import urllib.request
import zipfile

import numpy as np

FOOT = 60 * 6076.11549  # feet to a degree of latitude, as facility.Project has it
NASR = 'https://nfdc.faa.gov/webContent/28DaySub/extra/'
DTPP = 'https://aeronav.faa.gov/d-tpp/'
NAIP = 'https://imagery.nationalmap.gov/arcgis/rest/services/USGSNAIPImagery/ImageServer/'
PLUS = NAIP.replace('USGSNAIPImagery', 'USGSNAIPPlus') # the same photographs and some finer ones; answers when the other is busy
OVERTURE = 'https://overturemaps-us-west-2.s3.amazonaws.com/'
OVERTURE_RELEASE = '2026-12-16.0'
CYCLE0 = dt.date(2026, 12, 24)  # a day on which the FAA's 28-day cycle began, 2613


class SourceError(Exception):
    pass


class Missing(SourceError):
    pass


def cache_dir():
    return os.environ.get('ATC_AIRPORT_CACHE') or os.path.expanduser('~/.cache/atc-airport')


def save(path, data):
    """Writes a file in one step. Several registrations may run at once and
    want the same one, so each has its own name for the unfinished file."""
    new = f'{path}.{os.getpid()}.new'
    with open(new, 'wb') as f:
        f.write(data if isinstance(data, bytes) else data.encode())
    os.replace(new, path)


class Cache:
    """Files by their address. offline: never use the network."""

    def __init__(self, offline=False, refresh=False):
        self.dir = os.path.join(cache_dir(), 'files')
        os.makedirs(self.dir, exist_ok=True)
        self.offline, self.refresh, self.used = offline, refresh, {}

    def path(self, url, a=None, b=None):
        key = url if a is None else f'{url}#{a}-{b}'
        return os.path.join(self.dir, hashlib.sha256(key.encode()).hexdigest()[:24])

    def has(self, url):
        p = self.path(url)
        return os.path.exists(p) and os.path.exists(p + '.json')

    def about(self, url):
        with open(self.path(url) + '.json') as f:
            return json.load(f)

    def put(self, url, data, of):
        """Keeps what was cut out of the answer to another address."""
        p = self.path(url)
        meta = {'url': url, 'from': of, 'fetched': dt.datetime.now(dt.timezone.utc).isoformat(timespec='seconds'),
                'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}
        save(p, data)
        save(p + '.json', json.dumps(meta))

    def ask(self, urls, tries, good, patience=20.):
        """The answer of the first of several addresses that gives a good one,
        and which that was. Nothing is kept. One that does not answer for some
        time is not waited for alone: the next one is asked as well."""
        def one(u):
            r = urllib.request.Request(u, headers={'User-Agent': 'atc-airport-register'})
            data = urllib.request.urlopen(r, timeout=60).read()
            if not good(data):
                raise SourceError('the answer is not what was asked for')
            return data, u
        err, e = None, cf.ThreadPoolExecutor(len(urls))
        try:
            for k in range(0, tries, len(urls)):
                todo, asked, begun = {}, 0, time.time()
                while asked < len(urls) or todo:
                    if asked < len(urls):
                        todo[e.submit(one, urls[asked])] = asked
                        asked += 1
                    done, _ = cf.wait(todo, patience if asked < len(urls) else None, cf.FIRST_COMPLETED)
                    for f in done:
                        todo.pop(f)
                        if f.exception() is None:
                            return f.result()
                        err = f.exception()
                time.sleep(max(0., 1.5 * (k + 1) - (time.time() - begun)))
        finally:
            e.shutdown(wait=False)
        raise SourceError(f'{urls[0]}: {err}')

    def get(self, url, a=None, b=None, note=True, tries=5, good=None):
        """The bytes at an address, or of a part of it."""
        p = self.path(url, a, b)
        if os.path.exists(p) and os.path.exists(p + '.json') and not (self.refresh and a is None):
            data = open(p, 'rb').read()
            meta = json.load(open(p + '.json'))
        elif self.offline:
            raise SourceError(f'not in the cache, and working offline: {url}')
        else:
            err = None
            for k in range(tries):
                try:
                    r = urllib.request.Request(url, headers={'User-Agent': 'atc-airport-register'})
                    if a is not None:
                        r.add_header('Range', f'bytes={a}-{b}')
                    data = urllib.request.urlopen(r, timeout=90).read()
                    if good and not good(data):
                        raise SourceError('the answer is not what was asked for')
                    break
                except urllib.error.HTTPError as e:
                    if e.code in (403, 404):
                        raise Missing(f'{url}: {e}')
                    err = e
                except Exception as e:
                    err = e
                time.sleep(1.5 * (k + 1))
            else:
                raise SourceError(f'{url}: {err}')
            meta = {'url': url, 'fetched': dt.datetime.now(dt.timezone.utc).isoformat(timespec='seconds'),
                    'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}
            for q, v in ((p, data), (p + '.json', json.dumps(meta).encode())):
                save(q, v)
        if note:
            self.used[url] = meta
        return data


def cycle(day=None):
    """The FAA cycle that is in force on a day: when it began and its number."""
    n = ((day or dt.date.today()) - CYCLE0).days // 28
    begin = CYCLE0 + dt.timedelta(28 * n)
    first = begin - dt.timedelta(28 * ((begin.timetuple().tm_yday - 1) // 28))
    return begin, f'{begin:%y}{(begin - first).days // 28 + 1:02d}'


class Nasr:
    """The FAA's subscription: airports, runways, towers and frequencies."""

    def __init__(self, cache, day=None):
        self.cache = cache
        self.begin, self.number = cycle(day)
        self.zips, self.had = {}, {}

    def rows(self, part, table, **want):
        k = (part, table, *sorted(want.items()))
        if k not in self.had:  # each round of repairs asks for the same ones
            self.had[k] = self.read(part, table, want)
        return [dict(r) for r in self.had[k]]

    def read(self, part, table, want):
        url = f'{NASR}{self.begin:%d_%b_%Y}_{part}_CSV.zip'
        if part not in self.zips:
            self.zips[part] = zipfile.ZipFile(io.BytesIO(self.cache.get(url, good=lambda d: d[:2] == b'PK')))
        with self.zips[part].open(table + '.csv') as f:
            return [r for r in csv.DictReader(io.TextIOWrapper(f, 'latin1')) if all(r.get(k) == v for k, v in want.items())]

    def airport(self, icao):
        rs = self.rows('APT', 'APT_BASE', ICAO_ID=icao)
        if not rs:
            raise Missing(f'{icao} is not an airport in the FAA\'s data of {self.begin}. Give the four-letter ICAO code of an airport in the United States.')
        a = rs[0]
        site = a['SITE_NO']
        ends = {}
        for e in self.rows('APT', 'APT_RWY_END', SITE_NO=site):
            ends.setdefault(e['RWY_ID'], []).append(e)
        num = lambda v, d=0.0: float(v) if v not in (None, '') else d
        runways, skipped = [], []
        for r in self.rows('APT', 'APT_RWY', SITE_NO=site):
            es = ends.get(r['RWY_ID'], [])
            if r['RWY_ID'].startswith('H') or len(es) != 2:
                continue
            if any(e['LAT_DECIMAL'] == '' for e in es):
                skipped.append(r['RWY_ID'])
                continue
            es.sort(key=lambda e: r['RWY_ID'].split('/').index(e['RWY_END_ID']) if e['RWY_END_ID'] in r['RWY_ID'].split('/') else 9)
            runways.append({'id': '/'.join(clean(e['RWY_END_ID']) for e in es), 'length_ft': num(r['RWY_LEN']), 'width_ft': num(r['RWY_WIDTH']),
                            'surface': r['SURFACE_TYPE_CODE'],
                            'ends': [{'id': clean(e['RWY_END_ID']), 'lat': num(e['LAT_DECIMAL']), 'lon': num(e['LONG_DECIMAL']), 'elev': num(e['RWY_END_ELEV']),
                                      'heading': num(e['TRUE_ALIGNMENT'], None), 'ils': e.get('ILS_TYPE', ''), 'marking': e.get('RWY_MARKING_TYPE_CODE', ''),
                                      'approach': e.get('APCH_LGT_SYSTEM_CODE', ''), 'right_traffic': e.get('RIGHT_HAND_TRAFFIC_PAT_FLAG') == 'Y',
                                      'displaced': num(e.get('DISPLACED_THR_LEN'))} for e in es]})
        var = num(a['MAG_VARN']) * (1 if a['MAG_HEMIS'] == 'W' else -1)
        tower = [t for t in self.rows('ATC', 'ATC_BASE', ICAO_ID=icao) if 'ATCT' in t['FACILITY_TYPE']]
        return {'icao': icao, 'faa': a['ARPT_ID'], 'name': a['ARPT_NAME'], 'city': a['CITY'], 'lat': num(a['LAT_DECIMAL']), 'lon': num(a['LONG_DECIMAL']),
                'elevation': num(a['ELEV']), 'variation_west': var, 'center': a['RESP_ARTCC_ID'], 'center_name': a['ARTCC_NAME'].title(),
                'runways': runways, 'runways_without_position': skipped, 'tower': tower[0] if tower else None,
                'frequencies': self.rows('FRQ', 'FRQ', SERVICED_FACILITY=a['ARPT_ID'])}

    def source(self, part, covers):
        url = f'{NASR}{self.begin:%d_%b_%Y}_{part}_CSV.zip'
        return {'id': 'nasr-' + part.lower(), 'title': f'FAA NASR subscription, {part}', 'url': url, 'effective': f'{self.begin}',
                'sha256': self.cache.used[url]['sha256'], 'license': 'US Government work, public domain (17 USC 105)', 'covers': covers, 'verification': 'official'}


def clean(end):
    return re.sub(r'^0', '', end)


class Range(io.RawIOBase):
    """A file on a server of which only the parts that are read are fetched."""

    def __init__(self, cache, url, size):
        self.cache, self.url, self.size, self.at, self.have = cache, url, size, 0, (0, b'')

    def readable(self):
        return True

    def seekable(self):
        return True

    def tell(self):
        return self.at

    def seek(self, to, whence=0):
        self.at = to + (0, self.at, self.size)[whence]
        return self.at

    def read(self, n=-1):
        n = self.size - self.at if n < 0 else min(n, self.size - self.at)
        a, d = self.have
        if not (a <= self.at and self.at + n <= a + len(d)):
            a = self.at - self.at % (1 << 16)
            b = min(self.size, max(self.at + n, a + (1 << 17)))
            d = self.cache.get(self.url, a, b - 1, note=False)
            self.have = (a, d)
        r = d[self.at - a:self.at - a + n]
        self.at += n
        return r

    def readinto(self, b):
        d = self.read(len(b))
        b[:len(d)] = d
        return len(d)


class Overture:
    """OpenStreetMap's airport features and buildings, as the Overture Maps
    Foundation publishes them: a table of the world of which only the few
    groups of rows are read that the airport is in."""

    def __init__(self, cache, release=OVERTURE_RELEASE):
        self.cache, self.release = cache, release

    def index(self, kind):
        """Which part of the world each group of rows is of."""
        import pyarrow.parquet as pq
        p = os.path.join(cache_dir(), f'overture-{self.release}-{kind.replace("/", "-")}.json')
        if os.path.exists(p):
            return json.load(open(p))
        files, token = [], ''
        while True:
            x = self.cache.get(f'{OVERTURE}?list-type=2&prefix=release/{self.release}/{kind}/' + (f'&continuation-token={urllib.parse.quote(token)}' if token else ''), note=False).decode()
            files += re.findall(r'<Key>([^<]+)</Key>.*?<Size>(\d+)</Size>', x)
            m = re.search(r'<NextContinuationToken>([^<]+)', x)
            if not m:
                break
            token = m[1]
        if not files:
            raise Missing(f'Overture has no release {self.release}')

        def groups(f):
            url, n = OVERTURE + urllib.parse.quote(f[0], safe='/='), int(f[1])
            t = self.fresh(url, n - (1 << 16), n - 1)
            size = int.from_bytes(t[-8:-4], 'little')
            if size + 8 > len(t):
                t = self.fresh(url, n - size - 8, n - 1)
            m = pq.ParquetFile(io.BytesIO(b'PAR1' + t[-size - 8:])).metadata
            col = {m.schema.column(i).path: i for i in range(m.num_columns)}
            box = lambda g: [getattr(m.row_group(g).column(col['bbox.' + k]).statistics, s) for k, s in (('xmin', 'min'), ('ymin', 'min'), ('xmax', 'max'), ('ymax', 'max'))]
            return [url, n, [[round(v, 4) for v in box(g)] for g in range(m.num_row_groups)]]
        with cf.ThreadPoolExecutor(16) as e:
            out = list(e.map(groups, files))
        os.makedirs(cache_dir(), exist_ok=True)
        save(p, json.dumps(out))
        return out

    def fresh(self, url, a, b):
        if self.cache.offline:
            raise SourceError(f'not in the cache, and working offline: {url}')
        for k in range(5):
            try:
                return urllib.request.urlopen(urllib.request.Request(url, headers={'Range': f'bytes={a}-{b}'}), timeout=60).read()
            except Exception as e:
                err = e
                time.sleep(1 + k)
        raise SourceError(f'{url}: {err}')

    def read(self, kind, box, columns, keep):
        import pyarrow.parquet as pq
        import shapely
        key = hashlib.sha256(json.dumps([self.release, kind, [round(v, 5) for v in box], columns]).encode()).hexdigest()[:20]
        p = os.path.join(cache_dir(), f'overture-{key}.json')
        if os.path.exists(p):
            return json.load(open(p))
        x0, y0, x1, y1 = box
        hit = lambda b: b[0] <= x1 and b[2] >= x0 and b[1] <= y1 and b[3] >= y0
        jobs = [(url, n, i) for url, n, gs in self.index(kind) for i, b in enumerate(gs) if hit(b)]

        def rows(job):
            url, n, i = job
            t = pq.ParquetFile(Range(self.cache, url, n)).read_row_group(i, columns=['id', 'geometry', 'bbox', *columns])
            b = t.column('bbox').combine_chunks()
            m = np.ones(len(t), bool)
            for k, lo in (('xmin', x1), ('ymin', y1)):
                m &= b.field(k).to_numpy(zero_copy_only=False) <= lo
            for k, hi in (('xmax', x0), ('ymax', y0)):
                m &= b.field(k).to_numpy(zero_copy_only=False) >= hi
            import pyarrow as pa
            out = []
            for r in t.filter(pa.array(m)).to_pylist():
                if keep(r):
                    g = shapely.from_wkb(r.pop('geometry'))
                    r.pop('bbox')
                    r['tags'] = dict(r.pop('source_tags', None) or [])
                    r['shape'] = json.loads(shapely.to_geojson(g))
                    out.append(r)
            return out
        with cf.ThreadPoolExecutor(6) as e:
            out = sum(e.map(rows, jobs), [])
        out.sort(key=lambda r: r['id'])
        save(p, json.dumps(out, default=str))
        return out

    def airport(self, box):
        return self.read('theme=base/type=infrastructure', box, ['subtype', 'class', 'source_tags'],
                         lambda r: r['subtype'] == 'airport' or r['class'] == 'jet_bridge' or 'aeroway' in dict(r['source_tags'] or []))

    def buildings(self, box):
        return self.read('theme=buildings/type=building', box, ['subtype', 'class', 'names', 'height'], lambda r: True)

    def source(self):
        return {'id': 'osm', 'title': f'OpenStreetMap, by way of Overture Maps release {self.release}', 'url': 'https://www.openstreetmap.org/copyright',
                'effective': self.release[:10], 'license': '© OpenStreetMap contributors, Open Database License (ODbL) 1.0; a database made from it stays under that license',
                'covers': 'taxiway and taxilane centerlines, gates, jet bridges, aprons, buildings', 'verification': 'approximate'}


DOF = 'https://aeronav.faa.gov/Obst_Data/DAILY_DOF_CSV.ZIP'


def tower(cache, lat, lon):
    """Where the FAA's list of obstacles has the control tower: (lat, lon,
    height in feet, how exact, source), or None. The highest, where an old one
    still stands."""
    data = cache.get(DOF)
    best = None
    with zipfile.ZipFile(io.BytesIO(data)) as z, z.open(z.namelist()[0]) as f:
        for line in f:  # it is long, and few lines are of interest
            if b'CTRL TWR' not in line and b'OAS' not in line:
                continue
            v = next(csv.reader([line.decode('latin1')]))
            if v[0] == 'OAS':
                at = {k.strip(): i for i, k in enumerate(v)}
                continue
            y, x, h = float(v[at['LATDEC']]), float(v[at['LONDEC']]), int(v[at['AGL']])
            if math.hypot((y - lat) * 60, (x - lon) * 60 * math.cos(math.radians(lat))) < 2.5 and (best is None or h > best[2]):
                best = (y, x, h, {'1': '20 ft', '2': '50 ft', '3': '100 ft', '4': '250 ft'}.get(v[at['ACCURACY']].strip()[:1], 'an unknown distance'))
    if best is None:
        return None
    m = cache.used[DOF]
    return (*best, {'id': 'faa-dof', 'title': 'FAA Digital Obstacle File, daily', 'url': DOF, 'effective': m['fetched'][:10], 'sha256': m['sha256'], 'license': 'US Government work, public domain (17 USC 105)',
                    'covers': 'where the control tower is and how high', 'verification': 'official'})


def chart(cache, number, icao):
    """The FAA airport diagram, as a PDF, or None; and the names of the
    published procedures."""
    x = cache.get(f'{DTPP}{number}/xml_data/d-tpp_Metafile.xml').decode('utf8', 'ignore')
    i = x.find(f'icao_ident="{icao}"')
    if i < 0:
        return None, None, []
    x = x[x.rfind('<airport_name', 0, i):x.index('</airport_name>', i)]
    rs = [{k: (re.search(f'<{k}>(.*?)</{k}>', r) or [0, ''])[1] for k in ('chart_code', 'chart_name', 'pdf_name')} for r in re.findall(r'<record>(.*?)</record>', x, re.S)]
    pdf = next((r['pdf_name'] for r in rs if r['chart_code'] == 'APD'), None)
    procs = [{'kind': r['chart_code'], 'name': r['chart_name'], 'pdf': r['pdf_name']} for r in rs if r['chart_code'] in ('DP', 'ODP', 'STAR', 'IAP', 'HOT') and ', CONT' not in r['chart_name']]
    if not pdf:
        return None, None, procs
    url = f'{DTPP}{number}/{pdf}'
    return cache.get(url, good=lambda d: d[:4] == b'%PDF'), url, procs


BASE = 'https://basemap.nationalmap.gov/arcgis/rest/services/USGSImageryOnly/MapServer/tile/'


def tiles(cache, z, lat, lon, kx, xs, ys):
    """The USGS base map's picture, which is coarse and always there: the
    colors at places in feet."""
    from PIL import Image
    n = 2 ** z
    X = ((lon + xs / kx) + 180) / 360 * n
    Y = (1 - np.arcsinh(np.tan(np.radians(lat + ys / FOOT))) / np.pi) / 2 * n
    out = np.zeros((len(ys), len(xs), 3), np.uint8)
    got = {}
    want = [(x, y) for x in sorted(set(X.astype(int))) for y in sorted(set(Y.astype(int)))]

    def one(t):
        try:
            return np.asarray(Image.open(io.BytesIO(cache.get(f'{BASE}{z}/{t[1]}/{t[0]}', note=False, tries=3))).convert('RGB'))
        except SourceError:
            return None
    with cf.ThreadPoolExecutor(12) as e:
        got = dict(zip(want, e.map(one, want)))
    if all(v is None for v in got.values()):
        raise SourceError('the base map does not answer')
    for (x, y), a in got.items():
        if a is None:
            continue
        i, j = np.nonzero(X.astype(int) == x)[0], np.nonzero(Y.astype(int) == y)[0]
        out[np.ix_(j, i)] = a[np.ix_(((Y[j] - y) * 256).astype(int), ((X[i] - x) * 256).astype(int))]
    return out


def ahead(cache, z, lat, lon, kx, reach):
    """Fetches the base map around the airport, many pieces at a time."""
    n = 2 ** z
    X = lambda x: int((lon + x / kx + 180) / 360 * n)
    Y = lambda y: int((1 - np.arcsinh(np.tan(np.radians(lat + y / FOOT))) / np.pi) / 2 * n)
    want = [f'{BASE}{z}/{y}/{x}' for x in range(X(-reach), X(reach) + 1) for y in range(Y(reach), Y(-reach) + 1)]

    def one(u):
        try:
            cache.get(u, note=False, tries=2)
        except SourceError:
            pass
    with cf.ThreadPoolExecutor(24) as e:
        list(e.map(one, want))
    return len(want)


def rough(cache, lat, lon, kx, x0, y0, side, size):
    d = (np.arange(size) + .5) * side / size
    return tiles(cache, 16, lat, lon, kx, x0 + d, (y0 + side) - d)


class Photo:
    """The USDA's aerial photograph, two feet to a pixel, in feet from the
    airport reference point."""
    FT, SIZE, AROUND = 2.0, 1000, 350

    def __init__(self, cache, lat, lon, near, say=print):
        """near: places of the airfield; only the parts around them are fetched."""
        from PIL import Image
        Image.MAX_IMAGE_PIXELS = None
        self.lat, self.lon, self.kx = lat, lon, FOOT * math.cos(math.radians(lat))
        st = self.SIZE * self.FT
        near = np.asarray(near, float)
        ts = sorted({(int(i), int(j)) for dx in (-self.AROUND, self.AROUND) for dy in (-self.AROUND, self.AROUND)
                     for i, j in np.unique(np.floor((near + [dx, dy]) / st), axis=0)})
        i0, j0, i1, j1 = min(t[0] for t in ts), min(t[1] for t in ts), max(t[0] for t in ts) + 1, max(t[1] for t in ts) + 1
        self.x0, self.y1, S = i0 * st, j1 * st, self.SIZE
        self.rgb = np.zeros(((j1 - j0) * S, (i1 - i0) * S, 3), np.uint8)
        self.missing, self.parts, self.rough = 0, len(ts), []

        w = round(S / math.cos(math.radians(lat)))
        self.plus = 0

        def url(i, j, n=1, of=NAIP):
            b = f'{lon + i * st / self.kx:.7f},{lat + j * st / FOOT:.7f},{lon + (i + n) * st / self.kx:.7f},{lat + (j + n) * st / FOOT:.7f}'
            return f'{of}exportImage?bbox={b}&bboxSR=4326&imageSR=4326&size={n * w},{n * S}&bandIds=0,1,2&interpolation=RSP_CubicConvolution&format=jpg&compressionQuality=95&f=image'

        def put(i, j, a):
            self.rgb[(j1 - 1 - j) * S:(j1 - j) * S, (i - i0) * S:(i - i0 + 1) * S] = a

        def block(b):
            """Four parts at once: the server needs as long for them as for one."""
            want = [t for t in ts if (t[0] // 2, t[1] // 2) == b and not cache.has(url(*t))]
            if want and not cache.offline:
                try:
                    d, of = cache.ask([url(2 * b[0], 2 * b[1], 2), url(2 * b[0], 2 * b[1], 2, PLUS)], tries=8, good=lambda d: d[:3] == b'\xff\xd8\xff')
                    whole = Image.open(io.BytesIO(d)).convert('RGB')
                    for i, j in want:
                        c, r = i - 2 * b[0], 1 - (j - 2 * b[1])
                        f = io.BytesIO()
                        whole.crop((c * w, r * S, (c + 1) * w, (r + 1) * S)).save(f, 'JPEG', quality=95, subsampling=0)
                        cache.put(url(i, j), f.getvalue(), of)
                except SourceError:
                    pass

        def alone(t):
            """One part by itself, for the servers often have what they just refused."""
            i, j = t
            try:
                d, of = cache.ask([url(i, j), url(i, j, 1, PLUS)], tries=6, good=lambda d: d[:3] == b'\xff\xd8\xff')
                Image.open(io.BytesIO(d)).load()
                cache.put(url(i, j), d, of)
            except (SourceError, OSError):
                pass

        def lay(b):
            for i, j in ts:
                if (i // 2, j // 2) != b:
                    continue
                try:
                    if not cache.has(url(i, j)):
                        raise SourceError('no photograph')
                    d = cache.get(url(i, j), note=False)
                    put(i, j, np.asarray(Image.open(io.BytesIO(d)).convert('RGB').resize((S, S), Image.LANCZOS)))
                    self.plus += PLUS in cache.about(url(i, j)).get('from', '')
                except SourceError:
                    self.missing += 1
                    try:
                        put(i, j, rough(cache, lat, lon, self.kx, i * st, j * st, st, S))
                    except SourceError:
                        pass
                    self.rough.append([(i + .5) * st, (j + .5) * st])
        blocks = sorted({(i // 2, j // 2) for i, j in ts})
        with cf.ThreadPoolExecutor(6) as e:
            list(e.map(block, blocks))
        for wait in (5, 20):
            lost = [t for t in ts if not cache.has(url(*t))]
            if not lost or cache.offline:
                break
            say(f'  {len(lost)} of {len(ts)} parts did not come; trying them again')
            time.sleep(wait)
            with cf.ThreadPoolExecutor(3) as e:
                list(e.map(alone, lost))
        with cf.ThreadPoolExecutor(6) as e:
            list(e.map(lay, blocks))
        self.when = self.date(cache)

    def date(self, cache):
        q = urllib.parse.urlencode({'geometry': f'{self.lon},{self.lat}', 'geometryType': 'esriGeometryPoint', 'inSR': '4326', 'outFields': '*', 'returnGeometry': 'false', 'f': 'json'})
        try:
            fs = [x['attributes'] for x in json.loads(cache.get(f'{NAIP}query?{q}', note=False)).get('features', [])]
            best = max(fs, key=lambda a: a.get('acquisition_date') or a.get('Year') or 0)
            v = best.get('acquisition_date')
            if isinstance(v, (int, float)):
                return str(dt.datetime.fromtimestamp(v / 1000, dt.timezone.utc).date())
            return str(v or best.get('Year') or '')
        except Exception:
            return ''

    def px(self, p):
        p = np.asarray(p, float)
        return np.stack([(p[..., 0] - self.x0) / self.FT - .5, (self.y1 - p[..., 1]) / self.FT - .5], -1)

    def source(self):
        return {'id': 'naip', 'title': 'USDA NAIP aerial photograph, by way of the USGS National Map', 'url': NAIP[:-1], 'effective': self.when or 'unknown',
                'license': 'US Government work, public domain (17 USC 105)', 'covers': 'where the lines are painted, hold lines, pavement', 'verification': 'surveyed'}
