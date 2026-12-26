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


if __name__ == '__main__':
    unittest.main()
