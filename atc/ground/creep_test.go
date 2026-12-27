package ground

import (
	"math"
	"testing"
	"time"

	"github.com/mmp/vice/atc/facility"
)

func TestOutlines(t *testing.T) {
	o := facility.Point{}
	span, length := Span("B738"), 2*Nose("B738")
	for _, c := range []struct {
		what   string
		at     facility.Point
		h      float64
		lo, hi float64
	}{
		{"side by side", facility.Point{X: 200}, 0, 200 - span - 1, 200 - span + 1},
		{"nose to nose", facility.Point{Y: 200}, 180, 200 - length - 2*halfBody - 1, 200 - length + 1},
		{"across each other", facility.Point{Y: 20}, 90, 0, 0},
	} {
		if d := apart(outline("B738", o, 0), outline("B738", c.at, c.h)); d < c.lo || d > c.hi {
			t.Errorf("%s: %.0f ft apart, not %.0f to %.0f", c.what, d, c.lo, c.hi)
		}
	}
}

// junction finds a hold line with a taxiway some way behind it, and a way along
// that taxiway through the place where the two meet.
func junction(f *facility.Facility) (in, along []string) {
	for i := range f.Nodes {
		h := f.Nodes[i].ID
		if f.Nodes[i].Kind != facility.KindHold {
			continue
		}
		for _, a := range f.Arcs(h) {
			if a.Edge.Kind != facility.EdgeTaxiway || a.Edge.Length > 400 {
				continue
			}
			for _, x := range f.Arcs(a.To) {
				for _, y := range f.Arcs(a.To) {
					if x.To == h || y.To == h || x.To == y.To || x.Edge.Kind != facility.EdgeTaxiway || y.Edge.Kind != facility.EdgeTaxiway ||
						x.Edge.Length < 600 || !f.Corner(x.To, a.To, y.To).OK || !f.Corner(h, a.To, y.To).OK {
						continue
					}
					return []string{h, a.To, y.To}, []string{x.To, a.To, y.To}
				}
			}
		}
	}
	return nil, nil
}

// One that leaves a runway often has its nose on the taxiway before its tail is
// over the hold line. Whoever taxis there stays back, unless it is past already.
func TestLetsArrivalsOff(t *testing.T) {
	tried := 0
	for _, id := range fields {
		f := field(t, id)
		in, way := junction(f)
		if in == nil {
			continue
		}
		tried++
		s := New(f, time.Unix(0, 0), nil)
		o := &Aircraft{Callsign: "IN", Type: "B738", Phase: OffRunway, Path: in[:1], In: in}
		a := &Aircraft{Callsign: "OUT", Type: "B738", Phase: Taxiing, Path: way}
		n := f.EdgeBetween(way[0], way[1]).Length
		if d := s.oneWay(a, o); d > n-followGap || d < 0 {
			t.Errorf("%s: it may go on for %.0f ft, and the place where the other comes out is %.0f ft away", id, d, n)
		}
		a.Along = n - followGap/2
		if d := s.oneWay(a, o); !math.IsInf(d, 1) {
			t.Errorf("%s: it stops right where the other comes out", id)
		}
	}
	if tried == 0 {
		t.Fatal("no airport has such a place")
	}
}

// Two that wait for each other although there is room: one goes past the other.
func TestCreepsPast(t *testing.T) {
	for _, id := range fields {
		f := field(t, id)
		_, way := junction(f)
		if way == nil {
			continue
		}
		s := New(f, time.Unix(0, 0), nil)
		add := func(cs string, path []string, along float64) *Aircraft {
			a := &Aircraft{Callsign: cs, Type: "CRJ9", Phase: Taxiing, Path: path, Along: along, Lag: Nose("CRJ9")}
			s.aircraft[cs], s.order = a, append(s.order, cs)
			line := s.line(a)
			a.P, a.Heading = s.curve(a, line, a.Lag), s.pointing(a, line, a.Lag)
			return a
		}
		a := add("A", way, 100)
		o := add("O", way, 100)
		o.P = a.P.Toward(a.Heading+90, 150).Toward(a.Heading, 60) // beside the way, clear of it
		o.Heading = a.Heading
		a.Blocked, a.BlockedBy = "traffic", "O"
		if d := s.clearFor(a, o, 300); d < 300 {
			t.Errorf("%s: there is room beside it, and it can go only %.0f ft", id, d)
		}
		o.P = a.P.Toward(a.Heading, 250)
		if d := s.clearFor(a, o, 300); d > 250-Nose("CRJ9") {
			t.Errorf("%s: it goes %.0f ft and somebody stands in its way", id, d)
		}
		o.P, o.Heading = a.P.Toward(a.Heading, 60), a.Heading+90
		if d := s.clearFor(a, o, 300); d > 0 {
			t.Errorf("%s: the two touch, and it goes on for %.0f ft", id, d)
		}
		return
	}
	t.Fatal("no airport has such a place")
}

// Two that taxi stop before their bodies touch, whatever the rules for the
// lines say, and they are not kept waiting for it for ever.
func TestBodiesKeepApart(t *testing.T) {
	tried := 0
	for _, id := range fields {
		f := field(t, id)
		_, way := junction(f)
		if way == nil {
			continue
		}
		tried++
		s := New(f, time.Unix(0, 0), nil)
		add := func(cs string) *Aircraft {
			a := &Aircraft{Callsign: cs, Type: "CRJ9", Phase: Taxiing, Path: way, Along: 100, Lag: Nose("CRJ9")}
			s.aircraft[cs], s.order = a, append(s.order, cs)
			line := s.line(a)
			a.P, a.Heading = s.curve(a, line, a.Lag), s.pointing(a, line, a.Lag)
			return a
		}
		a, o := add("A"), add("O")
		o.P = a.P.Toward(a.Heading, 2*Nose("CRJ9")+40)
		if d, who := s.bodies(a); who != "O" || d > 40 {
			t.Errorf("%s: it may go on for %.0f ft (%q), and the other one stands 40 ft ahead", id, d, who)
		}
		s.Now = s.Now.Add(7 * nearFor)
		if d, _ := s.bodies(a); !math.IsInf(d, 1) {
			t.Errorf("%s: it still waits for one that does not go away", id)
		}
		o.P = a.P.Toward(a.Heading+90, 200)
		a.Near = ""
		if d, _ := s.bodies(a); !math.IsInf(d, 1) {
			t.Errorf("%s: it stops for one that is well beside it", id)
		}
	}
	if tried == 0 {
		t.Fatal("no airport has such a place")
	}
}

// One that came off at the same place and is in front does not wait for the one
// that lands behind it: that one waits for it.
func TestInFrontOfTheNextArrival(t *testing.T) {
	tried := 0
	for _, id := range fields {
		f := field(t, id)
		in, _ := junction(f)
		if in == nil {
			continue
		}
		tried++
		s := New(f, time.Unix(0, 0), nil)
		o := &Aircraft{Callsign: "NEXT", Type: "B738", Phase: Landing, Path: in[:1], In: in}
		a := &Aircraft{Callsign: "FIRST", Type: "B738", Phase: Taxiing, Path: in}
		if d := s.oneWay(a, o); !math.IsInf(d, 1) {
			t.Errorf("%s: it stops after %.0f ft for one that is behind it", id, d)
		}
	}
	if tried == 0 {
		t.Fatal("no airport has such a place")
	}
}

// Two that a tug pushes back together, nose to tail: the one in front waits for
// the one behind it, and does not give up because that one still stands there.
func TestQueueGoesBack(t *testing.T) {
	tried := 0
	for _, id := range fields {
		f := field(t, id)
		_, way := junction(f)
		if way == nil {
			continue
		}
		s := New(f, time.Unix(0, 0), nil)
		add := func(cs string, along float64) *Aircraft {
			a := &Aircraft{Callsign: cs, Type: "CRJ9", Phase: Taxiing, Path: way, Along: along, Lag: Nose("CRJ9")}
			for a.Leg < len(way)-2 && a.Along > f.EdgeBetween(way[a.Leg], way[a.Leg+1]).Length {
				a.Along -= f.EdgeBetween(way[a.Leg], way[a.Leg+1]).Length
				a.Leg++
			}
			s.aircraft[cs], s.order = a, append(s.order, cs)
			line := s.line(a)
			a.P, a.Heading = s.curve(a, line, a.Lag), s.pointing(a, line, a.Lag)
			return a
		}
		close := 2*Nose("CRJ9") + 13 // as near as they come to each other
		front, behind := add("A", 180+close), add("B", 180)
		for _, a := range []*Aircraft{front, behind} {
			b := *a
			if !s.rewind(&b, 100) {
				tried--
				break
			}
			a.Back = 100
		}
		tried++
		if front.Back == 0 || behind.Back == 0 {
			continue
		}
		p, q := front.P, behind.P
		for i := 0; i < 60 && front.Back+behind.Back > 0; i++ {
			s.backing(front, 1)
			s.backing(behind, 1)
			if d := front.P.Dist(behind.P); d < 2*Nose("CRJ9") {
				t.Fatalf("%s: they come within %.0f ft of each other", id, d)
			}
		}
		if front.P.Dist(p) < 80 || behind.P.Dist(q) < 80 {
			t.Errorf("%s: the one in front went back %.0f ft and the other one %.0f, and both had to go 100", id, front.P.Dist(p), behind.P.Dist(q))
		}
	}
	if tried == 0 {
		t.Fatal("no airport has such a place")
	}
}
