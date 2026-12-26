#!/usr/bin/env python3
"""Turn FAA terminal procedures (public domain) into pictures with an index of
where each word is, so that a lesson can point at it.

usage: make_charts.py FOLDER_WITH_PDFS OUT_FOLDER
Needs pdftoppm and pdftotext (poppler) and Pillow."""
import hashlib, html, io, json, pathlib, re, subprocess, sys
from PIL import Image

SRC, OUT = map(pathlib.Path, sys.argv[1:3])
BASE = "https://aeronav.faa.gov/d-tpp/2613/"
C = [  # id, file, title, kind
    ("AD", "00516AD", "Airport diagram", "airport"), ("HOTSPOT", "SE2HOTSPOT", "Hot spots, southeast", "airport"),
    ("BEXGO5", "00516BEXGO", "BEXGO FIVE departure (RNAV)", "departure"), ("HOOKZ5", "00516HOOKZ", "HOOKZ FIVE departure (RNAV)", "departure"),
    ("HURIC4", "00516HURIC", "HURIC FOUR departure (RNAV)", "departure"), ("LWOOD5", "00516LWOOD", "LWOOD FIVE departure (RNAV)", "departure"),
    ("OXFRD5", "00516OXFRD", "OXFRD FIVE departure (RNAV)", "departure"), ("ROZBO5", "00516ROZBO", "ROZBO FIVE departure (RNAV)", "departure"),
    ("SHPRD4", "00516SHPRD", "SHPRD FOUR departure (RNAV)", "departure"), ("PACKK9", "00516PACKK", "PACKK NINE departure", "departure"),
    ("PACKK9-2", "00516PACKK_C", "PACKK NINE departure, text", "departure"), ("RALEIGH1", "00516RALEIGH", "RALEIGH ONE departure", "departure"),
    ("RALEIGH1-2", "00516RALEIGH_C", "RALEIGH ONE departure, text", "departure"),
    ("ALDAN", "00516ALDAN", "ALDAN arrival", "arrival"), ("BLOGS", "00516BLOGS", "BLOGS arrival", "arrival"), ("BRADE", "00516BRADE", "BRADE arrival", "arrival"),
    ("BUZZY", "00516BUZZY", "BUZZY arrival", "arrival"), ("DMSTR", "00516DMSTR", "DMSTR arrival", "arrival"), ("TAQLE", "00516TAQLE", "TAQLE arrival", "arrival"),
    ("ILS5L", "00516IL5L", "ILS or LOC runway 5L", "approach"), ("ILS5R", "00516IL5R", "ILS or LOC runway 5R", "approach"),
    ("ILS23L", "00516IL23L", "ILS or LOC runway 23L", "approach"), ("ILS23R", "00516IL23R", "ILS or LOC runway 23R", "approach"),
    ("RNAV5L", "00516RY5L", "RNAV (GPS) Y runway 5L", "approach"), ("RNAV5R", "00516RY5R", "RNAV (GPS) Y runway 5R", "approach"),
    ("RNAV23L", "00516RY23L", "RNAV (GPS) Y runway 23L", "approach"), ("RNAV23R", "00516RY23R", "RNAV (GPS) Y runway 23R", "approach"),
]
OUT.mkdir(parents=True, exist_ok=True)
index = {"airport": "KRDU", "cycle": "2613", "effective": "2026-12-24", "until": "2027-01-21", "publisher": "FAA", "license": "US Government work, public domain in the US (17 USC 105)", "charts": []}
for cid, name, title, kind in C:
    pdf = (SRC / f"{name}.PDF").resolve()
    b = pdf.read_bytes()
    assert b.startswith(b"%PDF"), pdf
    x = subprocess.run(["pdftotext", "-bbox", str(pdf), "-"], check=True, capture_output=True, text=True).stdout
    page = x.split("<page ", 1)[1].split("</page>", 1)[0]
    w, h = (float(re.search(k + r'="([\d.]+)"', page).group(1)) for k in ("width", "height"))
    words = []
    for m in re.finditer(r'<word xMin="([-\d.]+)" yMin="([-\d.]+)" xMax="([-\d.]+)" yMax="([-\d.]+)">(.*?)</word>', page):
        x0, y0, x1, y1 = (float(v) for v in m.groups()[:4])
        t = html.unescape(m.group(5)).strip()
        if t and 0 <= x0 < x1 <= w and 0 <= y0 < y1 <= h:
            words.append([t] + [round(v, 4) for v in (x0 / w, y0 / h, (x1 - x0) / w, (y1 - y0) / h)])
    png = subprocess.run(["pdftoppm", "-r", "200", "-gray", "-f", "1", "-l", "1", "-png", str(pdf)], check=True, capture_output=True).stdout
    im = Image.open(io.BytesIO(png))
    f = cid.lower() + ".webp"
    im.save(OUT / f, "WEBP", quality=60, method=6)
    index["charts"].append({"id": cid, "title": title, "kind": kind, "file": f, "width": im.width, "height": im.height,
                            "source": BASE + pdf.name, "source_sha256": hashlib.sha256(b).hexdigest(), "words": words})
    print(cid, im.size, len(words), (OUT / f).stat().st_size)
(OUT / "index.json").write_text(json.dumps(index, separators=(",", ":")))
