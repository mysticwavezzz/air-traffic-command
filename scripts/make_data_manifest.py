#!/usr/bin/env python3
"""Write DATA_MANIFEST.json: every set of data the simulator uses or was made
from, where it comes from, its license, its dates and its hashes."""
import hashlib, json, pathlib

ROOT = pathlib.Path(__file__).resolve().parents[1]
FAA = "US Government work, public domain in the US (17 USC 105)"


def entry(p):
    b = (ROOT / p).read_bytes()
    return {"path": p, "sha256": hashlib.sha256(b).hexdigest(), "size": len(b)}


man = json.loads((ROOT / "scripts/upstream-data.json").read_text())
fac = json.loads((ROOT / "resources/atc/facilities/kric.json").read_text())


def upstream(*prefixes):
    return [{k: f[k] for k in ("path", "sha256", "size")} for f in man["files"] if f["path"].startswith(prefixes)]


VICE = f"VICE at commit {man['commit']}, fetched and verified by scripts/fetch_upstream_data.py from {man['base_url']}"
sets = [
    {"id": "kric-facility", "title": "Richmond (KRIC) airport surface and positions", "source": "made by cmd/atcimport from the sources below",
     "license": "GPL-3.0-only (the work); the facts are from public domain sources", "status": "imported", "synthetic": False,
     "limits": "taxiway positions are read off the chart and approximate; stands and ramp paths are placed by the project",
     "made_from": fac["sources"], "files": [entry("resources/atc/facilities/kric.json"), entry("resources/atc/sources/kric_taxi_chart.json")]},
    {"id": "korf-facility", "title": "Norfolk (KORF), for practice", "source": "made by cmd/atcimport from the sources below", "license": "GPL-3.0-only (the work); the facts are from public domain sources",
     "status": "imported", "synthetic": False, "limits": "taxiway positions are read off the chart and approximate; stands and ramp paths are placed by the project; ILS hold lines are left out",
     "made_from": json.loads((ROOT / "resources/atc/facilities/korf.json").read_text())["sources"],
     "files": [entry("resources/atc/facilities/korf.json"), entry("resources/atc/sources/korf_taxi_chart.json")]},
    {"id": "krdu-facility", "title": "Raleigh-Durham (KRDU), where the academy trains", "source": "made by cmd/atcimport from the sources below", "license": "GPL-3.0-only (the work); the facts are from public domain sources",
     "status": "imported", "synthetic": False, "limits": "taxiway positions are read off the chart and approximate; stands and ramp paths are placed by the project",
     "made_from": json.loads((ROOT / "resources/atc/facilities/krdu.json").read_text())["sources"],
     "files": [entry("resources/atc/facilities/krdu.json")] + [entry(str(p.relative_to(ROOT))) for p in sorted((ROOT / "resources/atc/sources").glob("krdu*"))]},
    {"id": "krdu-local", "title": "How departures leave Raleigh-Durham: gates, departure procedures, altitudes, frequencies, headings", "source": "written for this project after the vZDC procedures (see vzdc-procedures) and the FAA's charts",
     "license": "GPL-3.0-only (the work)", "status": "included", "synthetic": False, "limits": "procedures of a virtual organization, not of the real tower; facts only, none of its text",
     "files": [entry("resources/atc/local/krdu.json")]},
    {"id": "krdu-charts", "title": "27 terminal procedures of Raleigh-Durham, as pictures with an index of words", "effective": "2026-12-24 to 2027-01-21", "source": "https://aeronav.faa.gov/d-tpp/2613/, by scripts/make_charts.py; the address and hash of each is in index.json",
     "license": FAA, "status": "included", "synthetic": False, "limits": "cycle 2613; the academy's sessions are on days before it, since the recorded weather ends on 2026-12-23",
     "files": [entry(str(p.relative_to(ROOT))) for p in sorted((ROOT / "resources/atc/charts").rglob("*")) if p.is_file()]},
    {"id": "curriculum", "title": "Courses, lessons, exercises, questions and examinations of the academy", "source": "written for this project in scripts/curriculum; they cite the procedures in atc/policy",
     "license": "GPL-3.0-only", "status": "included", "synthetic": True, "limits": "not training material of the FAA, VATSIM, VATUSA or vZDC, and nobody of theirs has reviewed it", "files": [entry("atc/academy/curriculum.json")]},
    {"id": "center-sectors", "title": "Sectors of Washington Center", "source": "made for this project from VICE's scenarios and video maps at " + man["commit"], "license": "GPL-3.0-only",
     "status": "included", "synthetic": False, "limits": "outlines are read from VICE's video map and approximate, and altitudes are practice values; they were not compared with the FAA's sectors",
     "files": [entry(str(p.relative_to(ROOT))) for p in sorted((ROOT / "resources/atc/facilities").glob("zdc*.json"))]},
    {"id": "scenarios-training", "title": "Practice scenarios", "source": "written for this project on recorded weather; three are loosely after kinds of events that have happened, with other places, companies and people",
     "license": "GPL-3.0-only", "status": "included", "synthetic": True, "files": [entry("atc/game/scenarios.json")]},
    {"id": "pronunciations", "title": "Pronunciation of names", "source": "written for this project; fixes and procedures come from VICE's say*.json", "license": "GPL-3.0-only", "status": "included", "synthetic": False,
     "files": [entry("atc/callsign/lexicon.txt"), entry("atc/callsign/names.json")]},
    {"id": "faa-7210.3", "title": "FAA Order JO 7210.3FF, Facility Operation and Administration", "effective": "2026-12-24", "source": "https://www.faa.gov/air_traffic/publications/atpubs/foa_html/index.html", "license": FAA,
     "status": "chapter 2 section 6 and 10-1-6 read while writing; not included. The library in atc/policy gives short paraphrases", "synthetic": False},
    {"id": "faa-7110.65", "title": "FAA Order JO 7110.65CC, Air Traffic Control, corrected basic", "effective": "2026-12-24",
     "source": "https://www.faa.gov/documentLibrary/media/Order/7110.65CC_Basic_dtd_12-24-26_Corrected.pdf", "license": FAA,
     "sha256": "5abe094a4878fdc0e05837a554f92ed0ae09e5022196bd655da9644696f2b3ba", "status": "read while writing; not included. The library in atc/policy gives short paraphrases with paragraph numbers and links", "synthetic": False},
    {"id": "faa-nasr-apt", "title": "FAA NASR subscription, airports and frequencies", "effective": "2026-12-24", "source": "https://nfdc.faa.gov/webContent/28DaySub/extra/",
     "license": FAA, "status": "KRIC extracted into kric-facility; the archives are not included; hashes are in kric-facility", "synthetic": False},
    {"id": "faa-airport-diagram", "title": "FAA airport diagram RIC, AL-347", "effective": "2026-12-24 to 2027-01-21", "source": "https://aeronav.faa.gov/d-tpp/2613/00347AD.PDF",
     "license": FAA, "status": "read into kric-facility; the chart is not included", "synthetic": False},
    {"id": "lessons", "title": "Lessons and quizzes", "source": "written for this project; they cite the procedures in atc/policy", "license": "GPL-3.0-only",
     "status": "included", "synthetic": True, "files": [entry("atc/career/lessons.json")]},
    {"id": "people-and-news", "title": "Staff, crews, bulletins, incidents, messages", "source": "generated while playing, by atc/world", "license": "GPL-3.0-only",
     "status": "included as code", "synthetic": True, "limits": "all persons and incidents are fictional"},
    {"id": "test-field", "title": "TEST_FIELD, a made-up airport, and the behavioural cases", "source": "the project brief", "license": "the project owner's", "status": "used by tests only",
     "synthetic": True, "files": [entry("atc/testdata/synthetic_facility.json"), entry("atc/testdata/acceptance_scenarios.json")]},
    {"id": "vzdc-procedures", "title": "Local procedures of the virtual Washington centre: Richmond ATCT SOP (B, 2024-07-05), Raleigh-Durham SOP (P-01F, 2026-01-21), Potomac TRACON SOP (P-01G, 2025-12-18), Washington ARTCC SOP (P-01J, 2026-06-03), training policy (A-02G, 2026-11-12)",
     "source": "https://vzdc.org/publications/downloads", "license": "copyright marked; not for redistribution",
     "status": "read while writing; not included. The library in atc/policy gives short paraphrases with paragraph numbers and links, for the virtual career only; one of them, releases after a go-around, is simulated and checked", "synthetic": False,
     "limits": "the letters of agreement were not read"},
    {"id": "vatsim-gcap", "title": "VATSIM Global Controller Administration Policy 2.0", "source": "https://vatsim.net/docs/policy/global-controller-administration-policy", "license": "VATSIM's; not for redistribution",
     "status": "read while writing; not included. Paraphrased in atc/policy. The game is not connected with VATSIM and awards none of its ratings", "synthetic": False},
    {"id": "bts-ontime", "title": "Reporting Carrier On-Time Performance, flights to and from Richmond, September 2025 to August 2026, summed by airline and airport", "source": "https://www.transtats.bts.gov/",
     "license": "US Government work, public domain (17 USC 105)", "status": "imported by `atc import-traffic`; the monthly files are not included, their hashes are in the file", "synthetic": False,
     "limits": "scheduled domestic flights of the larger United States airlines only; it sets how often routes are flown, the single flights are made up", "files": [entry("resources/atc/traffic/kric.json")]},
    {"id": "vice-cifp", "title": "FAA coded instrument flight procedures, as packed by VICE", "source": VICE, "license": FAA + ", as published by the FAA; see VICE's credits", "status": "fetched separately",
     "synthetic": False, "files": upstream("resources/FAACIFP18")},
    {"id": "vice-terrain", "title": "GMTED2010 terrain", "source": VICE, "license": "USGS and NGA, public domain", "status": "fetched separately", "synthetic": False, "files": upstream("resources/terrain")},
    {"id": "vice-videomaps", "title": "Radar video maps", "source": VICE, "license": "distributed with VICE (GPL-3.0-only); origins are not stated file by file", "status": "fetched separately", "synthetic": False,
     "files": upstream("resources/videomaps")},
    {"id": "vice-weather", "title": "Past weather: METAR 2025-07 to 2026-12, winds aloft, precipitation, TFRs", "source": VICE, "license": "NOAA and FAA data, public domain; packed by VICE",
     "status": "fetched separately; days outside of it use marked, made-up weather", "synthetic": False, "files": upstream("resources/wx")},
    {"id": "vice-traffic", "title": "Recorded and timetable traffic", "source": VICE, "license": "distributed with VICE (GPL-3.0-only); origins are not stated file by file",
     "status": "fetched separately; used by VICE's scenarios, not by this project's world, which makes its own flights", "synthetic": False, "files": upstream("resources/traffic")},
    {"id": "vice-text", "title": "Scenarios, aircraft performance, airlines, airports", "source": f"https://github.com/mmp/vice at {man['commit']}, in this repository", "license": "GPL-3.0-only; parts from openScope (MIT)",
     "status": "included", "synthetic": False},
    {"id": "vice-models", "title": "Speech models", "source": "https://github.com/k2-fsa/sherpa-onnx/releases, with hashes in atc/models/models.go", "license": "Pocket TTS: CC-BY-4.0, by Kyutai, from its page on Hugging Face, voices also CC0; Kokoro: Apache-2.0; Parakeet TDT 0.6B v2: CC-BY-4.0, NVIDIA; Whisper base.en: MIT", "status": "optional; not included in packages, downloaded by get-speech", "synthetic": False},
]
# The photographs of the Tower Cab and the sizes of aircraft are listed by
# whoever makes them (scripts/imagery); they stay as they are.
made = {s["id"] for s in sets}
sets += [s for s in json.loads((ROOT / "DATA_MANIFEST.json").read_text())["sets"] if s["id"] not in made]
(ROOT / "DATA_MANIFEST.json").write_text(json.dumps({
    "schema_version": 1, "notice": "Simulation only. Not for real-world ATC, flight planning or certification.",
    "checked_by": "scripts/check_notices.py", "sets": sets}, indent=1) + "\n")
