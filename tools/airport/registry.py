"""Where registered airports are kept, apart from those of the game.

    <registry>/<ICAO>/facility.json      what the game reads
                      status.json        what is ready, and every issue
                      REPORT.md          the same to read
                      corrections.json   what a person found out (stays)
                      fixes.json         what the checks led to
                      imagery/           for the view from the tower
                      pictures/          before and after
    <registry>/.history/<ICAO>/<time>/   earlier versions, for rollback

A new version is made completely beside the old one and then takes its place,
so that one that fails or is interrupted changes nothing.
"""
import datetime as dt
import json
import os
import shutil

from .build import ROOT

KEEP = 5


def home():
    return os.path.abspath(os.environ.get('ATC_AIRPORTS') or os.path.join(ROOT, 'airports'))


def shipped():
    return sorted(f[:-5].upper() for f in os.listdir(os.path.join(ROOT, 'resources', 'atc', 'facilities')) if f.endswith('.json'))


class Registry:
    def __init__(self, dir=None):
        self.dir = dir or home()
        self.past = os.path.join(self.dir, '.history')

    def at(self, icao, *more):
        return os.path.join(self.dir, icao, *more)

    def has(self, icao):
        return os.path.exists(self.at(icao, 'facility.json'))

    def all(self):
        return sorted(a for a in os.listdir(self.dir) if self.has(a)) if os.path.isdir(self.dir) else []

    def read(self, icao, name, other=None):
        try:
            with open(self.at(icao, name)) as f:
                return json.load(f)
        except FileNotFoundError:
            return other
        except ValueError as e:
            raise SystemExit(f'{self.at(icao, name)} is not correct JSON: {e}')

    def lock(self, icao):
        """One at a time for each airport. It ends with the program."""
        import fcntl
        d = os.path.join(self.dir, '.locks')
        os.makedirs(d, exist_ok=True)
        f = open(os.path.join(d, icao), 'w')
        try:
            fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            raise SystemExit(f'RESULT: {icao} NOT DONE. Another "airport" command is at work on it.\nNEXT: wait until that one has ended.')
        return f

    def stage(self, icao):
        d = os.path.join(self.dir, '.staging', icao)
        shutil.rmtree(d, ignore_errors=True)
        os.makedirs(d)
        return d

    def versions(self, icao):
        d = os.path.join(self.past, icao)
        return sorted(os.listdir(d)) if os.path.isdir(d) else []

    def store(self, icao, why):
        """Keeps the version that is there."""
        if not self.has(icao):
            return None
        d = os.path.join(self.past, icao)
        os.makedirs(d, exist_ok=True)
        stamp = name = dt.datetime.now(dt.timezone.utc).strftime('%Y%m%dT%H%M%S')
        n = 1
        while os.path.exists(os.path.join(d, name)):
            n += 1
            name = f'{stamp}-{n}'
        os.rename(self.at(icao), os.path.join(d, name))
        with open(os.path.join(d, name, 'replaced.txt'), 'w') as f:
            f.write(why + '\n')
        for old in self.versions(icao)[:-KEEP]:
            shutil.rmtree(os.path.join(d, old))
        return name

    def put(self, icao, staged, why):
        """Has a finished version take the place of the one that is there."""
        kept = self.store(icao, why)
        try:
            os.rename(staged, self.at(icao))
        except OSError:
            if kept:
                os.rename(os.path.join(self.past, icao, kept), self.at(icao))
            raise
        return kept

    def back(self, icao, version=None):
        """Puts an earlier version back; the present one is kept in its turn."""
        vs = self.versions(icao)
        if not vs:
            raise SystemExit(f'There is no earlier version of {icao}.')
        version = version or vs[-1]
        if version not in vs:
            raise SystemExit(f'{icao} has no version {version}. There are: {", ".join(vs)}')
        d = self.stage(icao)
        os.rmdir(d)
        shutil.copytree(os.path.join(self.past, icao, version), d)
        if os.path.exists(os.path.join(d, 'replaced.txt')):
            os.remove(os.path.join(d, 'replaced.txt'))
        self.put(icao, d, f'rolled back to {version}')
        return version
