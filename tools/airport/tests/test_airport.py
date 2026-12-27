"""python -m unittest discover -s tools/airport/tests -t tools"""
import json
import os
import tempfile
import unittest

import numpy as np

from airport import build, cli, report
from airport import paint as P
from airport.registry import Registry
from airport.tests import made_up

quiet = lambda *a: None


def network(**k):
    return build.network(made_up.gathered(**k), quiet)


class Lines(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.photo = made_up.Photo()
        cls.f = network(photo=cls.photo)

    def test_lines_go_to_the_paint(self):
        ys = np.concatenate([e.p[:, 1] for e in self.f.E if e.name == 'A' and P.length(e.p) > 900])
        self.assertLess(abs(np.median(ys) - 504), 1.5)

    def test_hold_lines_are_where_they_are_painted(self):
        self.assertEqual((self.f.found, self.f.assumed), (3, 0))
        for h, v in self.f.hold.items():
            self.assertTrue(v['seen'])
            self.assertLess(abs(self.f.V[h][1] - 262), 6)

    def test_a_hold_line_that_is_not_seen_is_said(self):
        f = network(photo=made_up.Photo(holds=False))
        self.assertEqual((f.found, f.assumed), (0, 3))
        n = [n for n in f.notes if n['code'] == 'hold-not-seen']
        self.assertEqual(len(n), 1)
        self.assertEqual(len(n[0]['places']), 3)

    def test_no_line_twice(self):
        k = [tuple(sorted((e.a, e.b))) for e in self.f.E]
        self.assertEqual(len(k), len(set(k)))

    def test_everything_is_connected(self):
        at, seen, todo = self.f.by_node(), set(), [next(iter(self.f.V))]
        while todo:
            n = todo.pop()
            if n not in seen:
                seen.add(n)
                todo += [e.other(n) for e in at[n]]
        self.assertEqual(seen, set(self.f.V))

    def test_protected_lines_say_what_they_protect(self):
        for e in self.f.E:
            if 'runway' in (self.f.kind[e.a], self.f.kind[e.b]) and e.kind != 'runway':
                self.assertEqual((e.kind, e.protects), ('protected', ['9/27']))

    def test_an_island_is_left_out_and_said(self):
        f = network(photo=self.photo, more=[made_up.way('Q', (-2000, -1500), (-1000, -1500))])
        self.assertNotIn('Q', {e.name for e in f.E})
        self.assertIn('island', {n['code'] for n in f.notes})

    def test_ramp_lanes_are_no_taxiways(self):
        f = network(photo=self.photo, more=[made_up.way('EAST', (300, 504), (300, 1100))])
        e = [e for e in f.E if max(e.p[:, 1]) > 900]
        self.assertEqual({(x.name, x.kind) for x in e}, {('', 'ramp')})

    def test_a_connector_name_in_two_places_is_said_and_can_be_corrected(self):
        other = [made_up.way('A1', (1500, 500), (1500, 0))]
        f = network(photo=self.photo, more=other)
        self.assertEqual(len([n for n in f.notes if n['code'] == 'name-twice']), 2)
        lon, lat = made_up.geo(1500, 400)
        f = network(photo=self.photo, more=other, names=[{'at': [lat, lon], 'name': 'A4', 'source': 'test'}])
        self.assertEqual([n for n in f.notes if n['code'] == 'name-twice'], [])
        self.assertIn('A4', {e.name for e in f.E})

    def test_a_runway_begins_where_aircraft_get_onto_it(self):
        f = network(photo=self.photo)
        r = f.runways[0]
        ns = sorted(r.nodes, key=lambda n: r.st(f.V[n])[0])
        f.E = [e for e in f.E if ns[0] not in (e.a, e.b) or e.kind == 'runway']
        gap = float(np.hypot(*(f.V[ns[0]] - f.V[ns[1]])))
        f.entrances(most=gap - 5)
        self.assertIn(ns[0], r.nodes)
        f.entrances(most=gap + 5)
        self.assertNotIn(ns[0], r.nodes)
        self.assertNotIn(ns[0], f.V)
        self.assertIn('starts-later', [n['code'] for n in f.notes])

    def test_the_same_again(self):
        g = network(photo=self.photo)
        self.assertEqual([(e.a, e.b, e.p.round(3).tolist()) for e in self.f.E], [(e.a, e.b, e.p.round(3).tolist()) for e in g.E])


class Keeping(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.reg = Registry(self.tmp.name)

    def put(self, text, why='test'):
        d = self.reg.stage('KZZZ')
        with open(os.path.join(d, 'facility.json'), 'w') as f:
            json.dump(text, f)
        return self.reg.put('KZZZ', d, why)

    def test_versions_and_rollback(self):
        self.put(1), self.put(2)
        self.assertEqual(self.reg.read('KZZZ', 'facility.json'), 2)
        self.reg.back('KZZZ')
        self.assertEqual(self.reg.read('KZZZ', 'facility.json'), 1)
        self.reg.back('KZZZ')  # and back again
        self.assertEqual(self.reg.read('KZZZ', 'facility.json'), 2)

    def test_only_some_versions_are_kept(self):
        for i in range(9):
            self.put(i)
        self.assertEqual(len(self.reg.versions('KZZZ')), 5)

    def test_what_is_not_finished_changes_nothing(self):
        self.put(1)
        self.reg.stage('KZZZ')
        self.assertEqual(self.reg.read('KZZZ', 'facility.json'), 1)
        self.assertEqual(self.reg.all(), ['KZZZ'])

    def test_one_at_a_time(self):
        a = self.reg.lock('KZZZ')
        with self.assertRaises(SystemExit):
            self.reg.lock('KZZZ')
        a.close()
        self.reg.lock('KZZZ').close()

    def test_a_worse_one_does_not_replace(self):
        s = lambda r, n: {'result': r, 'checks': [{'name': 'reach', 'tried': n, 'failed': 0}]}
        self.assertTrue(cli.worse(s('failed', 9), s('usable', 9)))
        self.assertTrue(cli.worse(s('usable', 5), s('usable', 10)))
        self.assertFalse(cli.worse(s('usable', 10), s('usable with limits', 10)))

    def test_corrections_need_a_source(self):
        self.put(1)
        for bad in ({'names': [{'at': [1, 2], 'name': 'B'}]}, {'gates': []}, {'tower': {'at': [1, 2]}}):
            with open(self.reg.at('KZZZ', 'corrections.json'), 'w') as f:
                json.dump(bad, f)
            with self.assertRaises(SystemExit):
                cli.corrections(self.reg, 'KZZZ')

    def test_not_an_identifier(self):
        self.assertNotEqual(cli.main(['register', '../x', '--registry', self.tmp.name]), 0)
        self.assertEqual(self.reg.all(), [])


class Reports(unittest.TestCase):
    def test_a_blocker_is_never_usable(self):
        i = report.issues([], [{'name': 'load', 'ok': False, 'problems': [{'code': 'load-failed', 'text': 'x'}]}])
        self.assertEqual(i[0]['severity'], 'blocker')
        self.assertEqual(report.result({'layout': {'state': 'failed'}}, i), 'failed')

    def test_a_limited_position_is_not_usable_without_limits(self):
        r = {'layout': {'state': 'ready'}, 'ground': {'state': 'limited'}, 'center': {'state': 'not here'}}
        self.assertEqual(report.result(r, []), 'usable with limits')


class Aircraft(unittest.TestCase):
    """The finder of parked aircraft, on a drawn one."""
    class Photo:
        FT = 1.

        def __init__(self, wings):
            from PIL import Image, ImageDraw
            im = Image.new('RGB', (900, 900), (150, 150, 145))
            d = ImageDraw.Draw(im)
            u = np.array([np.sin(np.radians(30)), np.cos(np.radians(30))])
            n = np.array([u[1], -u[0]])
            p = np.array([450., 420.])
            to = lambda q: (q[0], 899 - q[1])
            d.line([to(p), to(p + u * 110)], fill=(245, 245, 245), width=13)
            if wings:
                for s in (-1, 1):
                    d.line([to(p + u * 38), to(p + u * 62 + n * s * 52)], fill=(235, 235, 235), width=11)
            self.rgb = np.array(im)

        def px(self, p):
            p = np.asarray(p, float)
            return np.stack([p[..., 0], 899 - p[..., 1]], -1)

    def find(self, wings):
        from airport import aircraft
        from shapely.geometry import box
        return aircraft.parked(self.Photo(wings), [(np.array([440., 370.]), np.array([0., 1.]))], box(300, 200, 600, 370))

    def test_an_aircraft_is_found_as_it_stands(self):
        got = self.find(True)
        self.assertEqual(len(got), 1)
        _, p, u, _ = got[0]
        self.assertLess(np.degrees(np.arccos(u @ [.5, .866])), 5)
        self.assertLess(abs((p - [450, 420]) @ [u[1], -u[0]]), 5)

    def test_a_jet_bridge_is_none(self):
        self.assertEqual(self.find(False), [])


class Gates(unittest.TestCase):
    """A gate is for airliners: another line before a smaller aircraft."""

    class Field:
        flows = [{'departures': ['1'], 'arrivals': ['1']}]
        stands = {'A1': {'area': 'terminal'}, 'G1': {'area': 'ga'}}

    def fix(self, fixes, limits, usable, problems=()):
        return build.remedies(self.Field, [{'name': 'reach', 'problems': list(problems), 'data': {'limits': limits, 'usable': usable}}], fixes, '')

    def test_another_line_first_and_the_best_of_three(self):
        x = build.empty()
        for n, most in enumerate((88, 60, 36)):
            self.assertTrue(self.fix(x, {'A1': 'why'}, {'A1': most}))
            if n < 2:
                self.assertEqual((x['other_way'][-1], x['spans']), (['A1', n + 1], []))
        self.assertEqual((x['other_way'], x['spans'], x['drop_stands']), ([], [['A1', 88]], []))
        self.assertFalse(self.fix(x, {'A1': 'why'}, {'A1': 88}))

    def test_not_left_out_if_one_line_did(self):
        x = build.empty()
        self.fix(x, {'A1': 'why'}, {'A1': 88})
        none = [{'code': 'no-way', 'stand': 'A1', 'text': 'none'}]
        self.fix(x, {}, {}, none)
        self.fix(x, {}, {}, none)
        self.assertEqual((x['other_way'], x['spans'], x['drop_stands']), ([], [['A1', 88]], []))
        self.fix(x, {}, {}, none)  # and not round and round
        self.assertEqual(x['drop_stands'], ['A1'])

    def test_other_stands_at_once(self):
        x = build.empty()
        self.fix(x, {'G1': 'why'}, {'G1': 37})
        self.assertEqual((x['other_way'], x['spans']), ([], [['G1', 37]]))

    def test_not_along_a_building(self):
        class Field(self.Field):
            V = {'A1': np.array([0., 0.])}
        def hit(at, n):
            return [{'name': 'reach', 'problems': [], 'data': {'sizes': {'B738': 118, 'CRJ9': 82}}},
                    {'name': 'drive', 'problems': [{'code': 'hits-building', 'stand': 'A1', 'type': 'B738', 'at': at, 'n': n, 'text': 'why'}]}]
        x = build.empty()
        self.assertFalse(build.remedies(Field, hit([2000, 0], 9), x, ''))  # not on its own way
        self.assertFalse(build.remedies(Field, hit([200, 0], 1), x, ''))
        self.assertTrue(build.remedies(Field, hit([200, 0], 6), x, ''))
        self.assertEqual((x['other_way'], x['spans']), ([['A1', 1]], []))


class Asking(unittest.TestCase):
    """Of two servers the one that answers first is used."""

    def ask(self, answers, **more):
        import io
        import tempfile
        import time
        from unittest import mock
        from airport import sources
        asked = []

        def urlopen(r, timeout):
            u = r.full_url
            asked.append(u)
            wait, data = answers[u]
            time.sleep(wait)
            if data is None:
                raise OSError('504')
            return io.BytesIO(data)
        with tempfile.TemporaryDirectory() as d, mock.patch.object(sources.urllib.request, 'urlopen', urlopen), mock.patch.object(sources.time, 'sleep', lambda s: None):
            c = sources.Cache.__new__(sources.Cache)
            return c.ask(list(answers), 4, lambda d: d == b'good', **more), asked

    def test_first_is_enough(self):
        self.assertEqual(self.ask({'http://a': (0, b'good'), 'http://b': (0, b'good')}), ((b'good', 'http://a'), ['http://a']))

    def test_the_other_one(self):
        self.assertEqual(self.ask({'http://a': (0, None), 'http://b': (0, b'good')})[0][1], 'http://b')
        self.assertEqual(self.ask({'http://a': (0, b'bad'), 'http://b': (0, b'good')})[0][1], 'http://b')

    def test_neither(self):
        from airport import sources
        self.assertRaises(sources.SourceError, self.ask, {'http://a': (0, None), 'http://b': (0, b'bad')})


class Overhead(unittest.TestCase):
    def test_bridge_and_terminal(self):
        """A footbridge over a lane is not in the way; a terminal whose corner
        a line cuts, or that is large, stays."""
        from airport.field import Field
        from shapely.geometry import LineString, box
        f = Field.__new__(Field)
        f.notes = []
        f.note = lambda *a, **k: f.notes.append(a)
        bridge, corner, hall = box(-200, 0, 200, 60), box(30, 300, 230, 360), box(-300, 600, 300, 1000)
        f.buildings = [{'g': g} for g in (bridge, corner, hall)]
        f.overhead([LineString([(0, -500), (0, 1500)]), LineString([(20, 340), (50, 370)])])
        self.assertEqual([b['g'] for b in f.buildings], [corner, hall])
        self.assertEqual(f.notes[0][0], 'overhead')


class ChartWords(unittest.TestCase):
    def test_no_taxiways(self):
        """At Minneapolis a slanted DOWN was read as DO and WN, and EF is an alley."""
        from airport.diagram import whole
        ws = [('DO', 189., 304.), ('WN', 199., 310.), ('EF', 227., 268.), ('ALLEY', 227., 275.), ('W7', 210., 318.), ('D', 220., 270.)]
        self.assertEqual([w for w, *_ in whole(ws)], ['ALLEY', 'W7', 'D'])


class ChartFirst(unittest.TestCase):
    """The FAA's drawing lines itself up with the paint, and lines without
    paint go down the middle of what it draws."""
    def field(self):
        from airport.field import Edge, Field
        f = Field.__new__(Field)
        class Photo:
            FT, x0, y1 = 2., 0., 2000.
            rgb = np.zeros((1000, 1500, 3), np.uint8)
            def px(self, p):
                p = np.asarray(p, float)
                return np.stack([(p[..., 0] - self.x0) / self.FT, (self.y1 - p[..., 1]) / self.FT], -1)
        class Paint:  # only what lies at y = 1500 is painted
            def seen(self, p):
                return float(abs(p[:, 1] - 1500).max() < 3)
            def pull(self, p, *a, **k):
                from airport import paint as P
                q = P.resample(p)
                return q, np.zeros(len(q)), np.full(len(q), bool(self.seen(q)))
        f.photo, f.paint, f.runways, f.notes = Photo(), Paint(), [], []
        f.note = lambda *a, **k: f.notes.append(a)
        f.V = {k: np.array(v, float) for k, v in {'a': (100, 1500), 'b': (2900, 1500), 'c': (100, 780), 'd': (2900, 780)}.items()}
        f.kind = dict.fromkeys(f.V, 'junction')
        f.E = [Edge('a', 'b', np.array([f.V['a'], f.V['b']])), Edge('c', 'd', np.array([f.V['c'], f.V['d']]))]
        for e in f.E:
            e.seen = f.paint.seen(e.p)
        # Two taxiways, 80 ft wide and drawn 12 ft too far north: at 1500 and 800.
        f.chart = np.zeros((1000, 1500), bool)
        for y in (1512, 812):
            f.chart[int((2000 - y - 40) / 2):int((2000 - y + 40) / 2)] = True
        return f

    def test_lines_itself_up(self):
        f = self.field()
        f.guide()
        self.assertAlmostEqual(f.chart_off, 12, delta=2)
        self.assertLess(abs(np.median(f.E[0].p[:, 1]) - 1500), 1.)  # on its paint
        self.assertLess(abs(np.median(f.E[1].p[:, 1]) - 800), 4.)   # and this one 20 ft from where the map had it
        self.assertEqual(f.notes[0][0], 'into-the-middle')

    def test_small_differences_stay(self):
        f = self.field()
        f.V['c'][1] = f.V['d'][1] = 797
        f.E[1].p = np.array([f.V['c'], f.V['d']])
        f.guide()
        self.assertEqual(float(f.E[1].p[0, 1]), 797.)


class Labels(unittest.TestCase):
    def test_only_beside_its_taxiway(self):
        """P at the end of a runway stands for its lights."""
        from airport.ground import labels
        p, far = np.array([500., 40]), np.array([5000., 900])
        self.assertEqual([tuple(q) for _, q in labels([('P', p), ('P', far), ('RT', p)], [('P', np.array([[0., 0], [1000, 0]]))])], [(500., 40.)])


class GateNames(unittest.TestCase):
    def test_as_written_there(self):
        from airport.stands import gate_name
        for ref, name in {'A12': 'A12', 'Gate 7': '7', 'G11;G11A': 'G11', 'G13;G13A;G13B': 'G13', 'b-4': 'B4', '': '', 'GATEWAY': 'GATEW'}.items():
            self.assertEqual(gate_name(ref), name)


class Renamed(unittest.TestCase):
    """The FAA's diagram decides what a short taxiway is called."""

    def field(self, *lines):
        from airport.field import Edge, Field
        f = Field.__new__(Field)
        f.E, f.V, f.kind, f.notes = [], {}, {}, []
        for i, (name, a, b) in enumerate(lines):
            for n in (a, b):
                f.V[str(n)] = np.array(n, float)
                f.kind.setdefault(str(n), 'junction')
            f.E.append(Edge(str(a), str(b), np.array([a, b], float), name))
            f.E[-1].kind = 'taxiway'
        return f

    def names(self, f, *labels):
        f.rename_parts([(w, np.array(p, float)) for w, p in labels])
        return [e.name for e in f.E]

    def test_older_name(self):
        lines = ('A', (0, 0), (2000, 0)), ('A6', (500, 0), (500, 300))
        self.assertEqual(self.names(self.field(*lines), ('A4', (510, 150))), ['A', 'A4'])
        # Not if the diagram has the map's name there, or the name belongs to nothing near.
        self.assertEqual(self.names(self.field(*lines), ('A4', (510, 150)), ('A6', (520, 200))), ['A', 'A6'])
        self.assertEqual(self.names(self.field(*lines), ('A4', (900, 250))), ['A', 'A6'])

    def test_a_long_taxiway_keeps_its_name(self):
        f = self.field(('B', (0, 0), (500, 0)), ('B', (500, 0), (3000, 0)), ('B', (500, 0), (500, 300)))
        self.assertEqual(self.names(f, ('B1', (250, 10)), ('B2', (510, 200))), ['B', 'B', 'B2'])

    def test_one_after_the_other(self):
        f = self.field(('E', (0, 0), (3000, 0)), ('E8', (500, 0), (500, 300)), ('E9', (1200, 0), (1200, 300)))
        self.assertEqual(self.names(f, ('E9', (510, 150)), ('E10', (1210, 150))), ['E', 'E9', 'E10'])

    def test_between_two_taxiways(self):
        """K2 between J and K, where the map lets L go on to J."""
        lines = ('K', (0, 0), (900, 0)), ('K', (900, 0), (2000, 0)), ('J', (0, 300), (900, 300)), ('J', (900, 300), (2000, 300)), ('L', (900, 300), (900, 0)), ('L', (900, 0), (900, -1500))
        for labels, want in (((('K2', (920, 150)), ('L', (900, -500))), 'K2'), ((('K2', (920, 150)), ('L', (920, 170))), 'L'), ((('N2', (920, 150)), ('L', (900, -500))), 'L')):
            f = self.field(*lines)
            f.between([(w, np.array(p, float)) for w, p in labels])
            self.assertEqual([e.name for e in f.E], ['K', 'K', 'J', 'J', want, 'L'])

    def test_rows_of_spots(self):
        """Z1 is no lost taxiway where Z2 and Z3 stand on lanes of the apron."""
        import types
        f = self.field(('A', (0, 0), (2000, 0)), ('', (0, 900), (2000, 900)))
        f.E[1].lane, f.E[1].kind = True, 'ramp'
        f.diagram = types.SimpleNamespace(names=[(w, np.array(p, float)) for w, p in (('A', (100, 0)), ('Z1', (300, 500)), ('Z2', (600, 905)), ('Z3', (900, 905)), ('A7', (1500, 400)))])
        f.correct()
        said = {n['code']: n for n in f.notes}
        self.assertIn('Z1, Z2, Z3', said['apron-names']['text'])
        self.assertEqual(said['only-on-diagram']['names'], ['A7'])


class Curves(unittest.TestCase):
    def test_corners_become_curves(self):
        from airport.field import eased, turned
        p = np.array([[0., 0], [300, 0], [300 + 200 * np.cos(np.radians(70)), 200 * np.sin(np.radians(70))]])
        for q in (p, P.resample(p, 5.)):  # drawn with few places, and with many
            r = eased(q)
            s = P.at(r, np.arange(0, P.length(r), 8.))
            most = max(turned(b - a, c - b) for a, b, c in zip(s, s[1:], s[2:]))
            self.assertLess(most, 14)  # degrees in 8 feet
            self.assertLess(max(np.hypot(*(r[0] - p[0])), np.hypot(*(r[-1] - p[-1]))), .1)

    def test_what_is_smooth_stays(self):
        from airport.field import eased
        a = np.linspace(0, 1.5, 60)
        p = 200 * np.stack([np.cos(a), np.sin(a)], 1)
        self.assertIs(eased(p), p)

    def test_no_line_has_a_corner(self):
        for e in network().E:
            if e.kind == 'runway' or P.length(e.p) < 40:
                continue
            d = np.arange(10., P.length(e.p) - 10, 5.)
            u, v = P.at(e.p, d) - P.at(e.p, d - 10), P.at(e.p, d + 10) - P.at(e.p, d)
            t = np.degrees(abs(np.angle(np.exp(1j * (np.arctan2(*v.T) - np.arctan2(*u.T))))))
            self.assertLess(t.max(), 40, e.name)


class Drawings(unittest.TestCase):
    def test_reads_letters_that_are_only_drawn(self):
        import pymupdf
        from airport import letters
        have = {}
        for ls in letters.known().values():
            for c, z, h in ls:
                have.setdefault(c, (z, h))
        doc = pymupdf.open()
        page = doc.new_page()
        for word, x, y in (('B7', 100, 200), ('K', 300, 420)):
            for c in word:
                z, h = have[c]
                z = z * 6 / (z.imag.max() - z.imag.min())
                z = z - z.real.min()
                s = page.new_shape()
                s.draw_polyline([(x + v.real, y - v.imag) for v in z] + [(x + z[0].real, y - z[0].imag)])
                s.finish(fill=(0, 0, 0), color=None)
                s.commit()
                x += z.real.max() + .8
        page = pymupdf.open(stream=doc.tobytes()).load_page(0)
        got = {w for w, *_ in letters.words(page.get_drawings())}
        self.assertEqual(got, {'B7', 'K'})

    def test_a_drawing_that_is_upside_down(self):
        from airport.diagram import Diagram
        r = [np.array([[0., 0], [9000, 0]])]
        words = [('9', 0, 0), ('27', 9000, 0)]
        d = Diagram.__new__(Diagram)
        self.assertFalse(d.wrong_way(1, 0, r, [['9', '27']], words))
        self.assertTrue(d.wrong_way(-1, 9000, r, [['9', '27']], words))


if __name__ == '__main__':
    unittest.main()
