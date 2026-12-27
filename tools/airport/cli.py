"""airport register|validate|repair|update|rollback|report|list ICAO"""
import argparse
import datetime as dt
import hashlib
import json
import os
import re
import shutil
import sys
import time

import numpy as np

from . import build, imagery, overlay, report
from . import paint as P
from .registry import Registry, shipped
from .sources import Missing, SourceError

EXAMPLE = '''examples:
  ./airport register KCHO            get the data, build, check, repair, report
  ./airport register KCHO --dry-run  the same, but keep nothing
  ./airport validate KCHO            check again what is registered
  ./airport repair KCHO              get what was missing, use corrections.json, repair, check
  ./airport update KCHO              the newest FAA data and photograph
  ./airport rollback KCHO            the version before
  ./airport report KCHO              show the report again
  ./airport list                     what is registered
The guide is docs/HAIKU_AIRPORT_GUIDE.md.'''


def say(*a):
    print(*a, flush=True)


def digest(path):
    with open(path, 'rb') as f:
        return hashlib.sha256(f.read()).hexdigest()


def corrections(reg, icao):
    """What a person found out. Everything in it needs a source."""
    c = reg.read(icao, 'corrections.json', {}) or {}
    known = {'lines', 'stands', 'names', 'drop_stands', 'not_used', 'tower', 'about'}
    odd = set(c) - known
    if odd:
        raise SystemExit(f'corrections.json: {", ".join(sorted(odd))} is not something it can have. It can have: {", ".join(sorted(known))}.')
    for k in ('lines', 'stands', 'names', 'drop_stands', 'not_used'):
        for v in c.get(k, []):
            if not isinstance(v, dict) or not str(v.get('source', '')).strip():
                raise SystemExit(f'corrections.json: each of "{k}" needs a "source" that says where it is known from. Nothing may be made up.')
    if c.get('tower') and not c['tower'].get('source'):
        raise SystemExit('corrections.json: "tower" needs a "source".')
    return c


def make(reg, icao, a, fixes, refresh=False):
    """Builds a new version in the staging directory. Returns it and its status."""
    t0 = time.time()
    fix = corrections(reg, icao)
    s = build.gather(icao, a.offline, refresh, say, fix)
    fixes = {**build.empty(), **(fixes or {})}
    for v in fix.get('drop_stands', []):
        if v['stand'] not in fixes['drop_stands']:
            fixes['drop_stands'].append(v['stand'])
    for v in fix.get('not_used', []):
        if v['end'] not in fixes['not_used']:
            fixes['not_used'].append(v['end'])
    f, parts, fixes, history = build.make(s, icao, fixes, say, a.rounds)
    if fix.get('tower'):
        q = f.place(*fix['tower']['at'])
        f.tower = {'at': q, 'basis': fix['tower']['source']}
        f.notes = [n for n in f.notes if n['code'] != 'tower-place']
    d = reg.stage(icao)
    build.write(f, os.path.dirname(d))
    pictures = {}
    if not a.no_pictures:
        say('Pictures')
        os.makedirs(os.path.join(d, 'pictures'))
        pictures = draw(f, os.path.join(d, 'pictures'))
        if f.tower:
            imagery.make(s['cache'], s['photo'], f.airport, f.tower['at'], os.path.join(d, 'imagery'), say)
    all_ = report.issues(f.notes, parts)
    ready = report.readiness(f, parts, all_)
    st = {'tool': build.VERSION, 'made': dt.datetime.now(dt.timezone.utc).isoformat(timespec='seconds'), 'cycle': s['nasr'].number,
          'airport': {k: f.airport[k] for k in ('icao', 'faa', 'name', 'city')}, 'result': report.result(ready, all_), 'ready': ready, 'geometry': report.geometry(f), 'flows': f.flows,
          'airspace': getattr(f, 'source', None), 'checks': [{k: p.get(k) for k in ('name', 'ok', 'text', 'tried', 'failed', 'data')} for p in parts], 'issues': all_, 'repairs': history,
          'pictures': pictures, 'sources': f.file['sources'], 'files': s['cache'].used, 'sha256': digest(os.path.join(d, 'facility.json')), 'seconds': round(time.time() - t0)}
    if icao in shipped():
        st['compared'] = compare(f, icao)
    save(d, st)
    with open(os.path.join(d, 'fixes.json'), 'w') as h:
        json.dump(fixes, h, indent=1)
    if fix:
        with open(os.path.join(d, 'corrections.json'), 'w') as h:
            json.dump(fix, h, indent=1)
    return d, st


def save(d, st):
    with open(os.path.join(d, 'status.json'), 'w') as h:
        json.dump(st, h, indent=1, default=float)
    report.write(st, os.path.join(d, 'REPORT.md'))


def draw(f, d):
    """Before and after: the map's own lines, and what became of them."""
    out = {}
    raw = [((255, 60, 220), p) for p in f.raw]
    pts = np.vstack([e.p for e in f.E])
    box = (*(pts.min(0) - 300), *(pts.max(0) + 300))
    kw = dict(quality=86, optimize=True)

    def pair(name, box, title, scale=None):
        overlay.picture(f.photo, None, box, scale, lines=raw, title=f'{f.airport["icao"]} {title}: as mapped, before').save(os.path.join(d, name + '_before.jpg'), **kw)
        overlay.picture(f.photo, f, box, scale, title=f'{f.airport["icao"]} {title}: after').save(os.path.join(d, name + '_after.jpg'), **kw)
        out[name + '_before.jpg'], out[name + '_after.jpg'] = f'{title}, before', f'{title}, after'
    pair('field', box, 'whole airport')
    st = [f.V[n] for n, v in f.stands.items() if v['area'] == 'terminal'] or [f.V[n] for n in f.stands]
    if st:
        m = np.median(st, 0)
        pair('terminal', (m[0] - 1100, m[1] - 800, m[0] + 1100, m[1] + 800), 'terminal', 1.)
    # Where the most lines meet, and the end of the first runway.
    js = np.array([f.V[n] for n in f.V if f.kind[n] == 'junction'])
    if len(js) > 8:
        k = [(np.hypot(*(js - j).T) < 700).sum() for j in js]
        m = js[int(np.argmax(k))]
        pair('junctions', (m[0] - 900, m[1] - 700, m[0] + 900, m[1] + 700), 'busiest junctions', 1.2)
    if f.runways:
        m = f.runways[0].a
        pair('threshold', (m[0] - 900, m[1] - 700, m[0] + 900, m[1] + 700), 'runway end ' + f.runways[0].data['ends'][0]['id'], 1.2)
    return out


def compare(f, icao):
    """How it differs from the airport that the game has, which was made with
    more work by hand."""
    from .field import nearest
    g = json.load(open(os.path.join(build.ROOT, 'resources', 'atc', 'facilities', icao.lower() + '.json')))
    V = {n['id']: f.place(n['lat'], n['lon']) for n in g['nodes']}
    mine = [e.p for e in f.E if e.kind != 'runway']
    theirs = [np.array([V[e['from']]] + [f.place(*v) for v in e.get('via') or []] + [V[e['to']]]) for e in g['edges'] if e['kind'] in ('taxiway', 'protected')]
    lanes = [np.array([V[e['from']]] + [f.place(*v) for v in e.get('via') or []] + [V[e['to']]]) for e in g['edges'] if e['kind'] == 'ramp']

    def off(a, b):
        from shapely import STRtree
        from shapely.geometry import LineString, Point
        L = [LineString(x) for x in b]
        t = STRtree(L)
        q = np.vstack([P.resample(x, 25.) for x in a if P.length(x) > 30])
        i = t.query_nearest([Point(*x) for x in q], all_matches=False)[1]
        return np.array([Point(*x).distance(L[k]) for x, k in zip(q, i)])
    x, y = off(theirs, mine), off([e.p for e in f.E if e.kind in ('taxiway', 'protected') and e.basis != 'derived'], theirs + lanes)
    names = {e.get('name') for e in g['edges'] if e.get('name')}
    have = {e.name for e in f.E if e.name}
    n = lambda k: sum(v['kind'] == k for v in g['nodes'])
    hold = [V[v['id']] for v in g['nodes'] if v['kind'] == 'hold']
    own = np.array([f.V[h] for h in f.V if f.kind[h] == 'hold'])
    near = sum(np.hypot(*(own - h).T).min() < 60 for h in hold) if len(own) else 0
    return {'with': f'the {icao} that is part of the game', 'covered': round(float((x < 15).mean()), 3), 'median_ft': round(float(np.median(x)), 1), 'holds': [int(near), len(hold)], 'text': [
        f'{(x < 15).mean():.0%} of the taxiway lines of the game have one here within 15 ft (half of them within {np.median(x):.1f} ft).',
        f'{(y < 15).mean():.0%} of the taxiway lines here have one in the game within 15 ft. The others are lines that the game does not have.',
        f'{near} of the {len(hold)} hold lines of the game have one here within 60 ft; here there are {len(own)}.',
        f'{len(f.stands)} stands here, {n("parking")} in the game.',
        f'Taxiways only in the game: {", ".join(sorted(names - have)) or "none"}. Only here: {", ".join(sorted(have - names)) or "none"}.']}


def finish(reg, icao, st, where, kept=None, dry=False):
    say('')
    need = [i for i in st['issues'] if i['severity'] in ('blocker', 'major')]
    count = {s: sum(i['severity'] == s for i in st['issues']) for s in report.SEVERITY}
    for k, v in st['ready'].items():
        say(f'  {k:9} {v["state"]:10} {v["why"][:150]}')
    say('')
    for n, i in enumerate(need[:12], 1):
        say(f'  {n}. {i["severity"].upper()}: {i["text"]}' + (f'\n     FIX: {i["fix"]}' if i.get('fix') else ''))
    if len(need) > 12:
        say(f'  ... and {len(need) - 12} more in the report')
    say(f'ISSUES: {count["blocker"]} blocker, {count["major"]} major, {count["minor"]} minor, {count["info"]} info')
    say(f'REPORT: {os.path.join(where, "REPORT.md")}')
    if kept:
        say(f'BEFORE: the last version is kept; "./airport rollback {icao}" puts it back')
    if dry:
        say('DRY RUN: nothing was registered or changed')
    say(f'RESULT: {icao} {st["result"].upper()}')
    if st['result'] == 'failed':
        nxt = 'read the blockers above; fix what they name, then ./airport repair ' + icao
    elif need:
        nxt = 'nothing more can be done automatically. Tell the person who asked about the major issues above.'
    else:
        nxt = 'done. Tell the person who asked where the report is.'
    say('NEXT: ' + nxt)
    if not dry and st['result'] != 'failed':
        say(f'TRY IT: go run ./cmd/atc -airports {os.path.relpath(reg.dir, build.ROOT) if reg.dir.startswith(build.ROOT) else reg.dir}' + (' -airports-over' if icao in shipped() else ''))
    return 2 if st['result'] == 'failed' else 0


def worse(new, old):
    """Whether a new version is clearly not as good as the one that is there."""
    rank = ['failed', 'usable with limits', 'usable']
    if rank.index(new['result']) < rank.index(old['result']):
        return f'it is {new["result"]}, and what is there is {old["result"]}'
    n = lambda s: next((p['tried'] - p['failed'] for p in s['checks'] if p['name'] == 'reach'), 0)
    if n(new) < .7 * n(old):
        return f'only {n(new)} stands work, and {n(old)} do in what is there'
    return ''


def register(reg, icao, a):
    if reg.has(icao) and not a.force and not a.dry_run:
        say(f'{icao} is registered already. "./airport update {icao}" gets newer data, "./airport repair {icao}" tries to improve it, "--force" begins again.')
        return finish(reg, icao, reg.read(icao, 'status.json'), reg.at(icao))
    if icao in shipped():
        say(f'{icao} is a part of the game. This registration is separate and does not touch that.')
    d, st = make(reg, icao, a, None)
    return place(reg, icao, a, d, st, 'registered again')


def place(reg, icao, a, d, st, why):
    if a.dry_run:
        keep = os.path.join(reg.dir, '.dry-run', icao)
        shutil.rmtree(keep, ignore_errors=True)
        os.makedirs(os.path.dirname(keep), exist_ok=True)
        os.rename(d, keep)
        return finish(reg, icao, st, keep, dry=True)
    old = reg.read(icao, 'status.json') if reg.has(icao) else None
    if old and not a.force and (w := worse(st, old)):
        bad = os.path.join(reg.dir, '.dry-run', icao)
        shutil.rmtree(bad, ignore_errors=True)
        os.makedirs(os.path.dirname(bad), exist_ok=True)
        os.rename(d, bad)
        finish(reg, icao, st, bad, dry=True)
        say(f'KEPT: the version that was there stays, because the new one is worse: {w}. --force puts the new one in its place.')
        return 1
    kept = reg.put(icao, d, why)
    return finish(reg, icao, st, reg.at(icao), kept)


def there(reg, icao):
    if not reg.has(icao):
        raise SystemExit(f'{icao} is not registered. "./airport register {icao}" does that.')


def validate(reg, icao, a):
    """The checks alone, on what is registered. It changes only the report."""
    there(reg, icao)
    st = reg.read(icao, 'status.json')
    program = build.checker()
    parts = build.check(program, reg.dir, icao, 'load,reach,drive,jam', '-seeds', 8)
    parts += build.check(program, reg.dir, icao, 'play', '-minutes', 25)
    for p in parts:
        say(f'  {p["name"]:6} {"ok " if p["ok"] else "NOT"} {p["text"]}')
    changed = digest(reg.at(icao, 'facility.json')) != st['sha256']
    if changed:
        say('  facility.json was changed by hand since it was made.')

    class F:
        positions = json.load(open(reg.at(icao, 'facility.json')))['positions']
        ready = {k: v['why'] for k, v in st['ready'].items() if v['state'] in ('none', 'not here')}
    notes = [{k: v for k, v in i.items() if k not in ('from', 'count')} for i in st['issues'] if i['from'] == 'data' and i['code'] != 'edited']
    if changed:
        notes.append({'code': 'edited', 'severity': 'minor', 'text': 'facility.json was changed by hand since the tool made it. An update or repair will not have those changes; corrections.json is the place for them.'})
    st['issues'] = report.issues(notes, parts)
    st['ready'] = report.readiness(F, parts, st['issues'])
    st['result'] = report.result(st['ready'], st['issues'])
    st['checks'] = [{k: p.get(k) for k in ('name', 'ok', 'text', 'tried', 'failed', 'data')} for p in parts]
    st['validated'] = dt.datetime.now(dt.timezone.utc).isoformat(timespec='seconds')
    if not a.dry_run:
        save(reg.at(icao), st)
    return finish(reg, icao, st, reg.at(icao), dry=a.dry_run)


def repair(reg, icao, a):
    there(reg, icao)
    fixes = {} if a.afresh else reg.read(icao, 'fixes.json', {})
    d, st = make(reg, icao, a, fixes)
    return place(reg, icao, a, d, st, 'repaired')


def update(reg, icao, a):
    there(reg, icao)
    old = reg.read(icao, 'status.json')
    from .sources import cycle
    say(f'Registered from FAA cycle {old["cycle"]}; the one in force is {cycle()[1]}.')
    d, st = make(reg, icao, a, None, refresh=not a.offline)
    if st['sha256'] == old['sha256'] and st['cycle'] == old['cycle']:
        shutil.rmtree(d)
        say(f'Nothing has changed at {icao}.')
        return finish(reg, icao, old, reg.at(icao))
    return place(reg, icao, a, d, st, 'updated')


def rollback(reg, icao, a):
    if a.dry_run:
        vs = reg.versions(icao)
        say(f'Earlier versions of {icao}: {", ".join(vs) or "none"}')
        return 0
    v = reg.back(icao, a.version)
    say(f'{icao} is the version of {v} again. The one that was there is kept.')
    return finish(reg, icao, reg.read(icao, 'status.json'), reg.at(icao))


def show(reg, icao, a):
    there(reg, icao)
    return finish(reg, icao, reg.read(icao, 'status.json'), reg.at(icao))


def main(argv=None):
    p = argparse.ArgumentParser(prog='airport', description='Registers airports for the simulator from their ICAO identifier.', epilog=EXAMPLE, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('command', choices=['register', 'validate', 'repair', 'update', 'rollback', 'report', 'list'])
    p.add_argument('airport', nargs='*', help='ICAO identifiers, such as KCHO')
    p.add_argument('--dry-run', action='store_true', help='do everything but keep nothing')
    p.add_argument('--offline', action='store_true', help='only with files that are there already')
    p.add_argument('--force', action='store_true', help='replace what is there, even with something worse')
    p.add_argument('--afresh', action='store_true', help='repair: forget earlier automatic repairs')
    p.add_argument('--rounds', type=int, default=10, help='how often to repair and check again at most')
    p.add_argument('--no-pictures', action='store_true', help='no before and after pictures and no view from the tower')
    p.add_argument('--registry', help='another directory for the registered airports')
    p.add_argument('--version', help='rollback: which version')
    a = p.parse_args(argv)
    reg = Registry(a.registry and os.path.abspath(a.registry))
    if a.command == 'list':
        for icao in reg.all():
            s = reg.read(icao, 'status.json', {}) or {}
            say(f'{icao}  {s.get("result", "?"):20} cycle {s.get("cycle", "?")}  {s.get("airport", {}).get("name", "")}')
        if not reg.all():
            say('No airport is registered.')
        say(f'Part of the game: {", ".join(shipped())}')
        return 0
    if not a.airport:
        p.error('which airport? For instance: ./airport ' + a.command + ' KCHO')
    code = 0
    for icao in a.airport:
        icao = icao.strip().upper()
        if not re.fullmatch(r'[A-Z0-9]{3,4}', icao):
            say(f'RESULT: "{icao}" is not an airport identifier. It has four letters, such as KCHO.')
            code = max(code, 1)
            continue
        if len(icao) == 3:
            icao = 'K' + icao
        held = reg.lock(icao)
        try:
            code = max(code, {'register': register, 'validate': validate, 'repair': repair, 'update': update, 'rollback': rollback, 'report': show}[a.command](reg, icao, a))
        except (Missing, SourceError) as e:
            say(f'RESULT: {icao} NOT DONE. {e}')
            say('NEXT: ' + ('nothing was changed. Try again in ten minutes; everything that was fetched is kept.' if not isinstance(e, Missing) else 'nothing was changed. Check the identifier, or tell the person who asked that the tool cannot do this airport.'))
            code = max(code, 1)
        finally:
            shutil.rmtree(os.path.join(reg.dir, '.staging', icao), ignore_errors=True)
            held.close()
    return code


if __name__ == '__main__':
    sys.exit(main())
