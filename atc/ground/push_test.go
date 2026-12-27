package ground

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// A tug takes an aircraft straight back off its gate before it turns, and
// leaves it with its nose along the way to the runway that it departs from.
func TestPushbackFacesTheRunway(t *testing.T) {
	var fs []*facility.Facility
	for _, id := range fields {
		fs = append(fs, field(t, id))
	}
	if p := os.Getenv("ATC_FIELD"); p != "" { // another one, to look at
		r, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		f, err := facility.Load(r)
		if err != nil {
			t.Fatal(err)
		}
		fs = []*facility.Facility{f}
	}
	for _, f := range fs {
		s := New(f, time.Unix(0, 0), nil)
		tried, away, crooked := 0, 0, 0
		for _, n := range f.Parking() {
			if n.Area == "ga" || !s.Fits(n.ID, "E75S") {
				continue
			}
			if _, err := s.Park("T1", "E75S", "F", n.ID); err != nil {
				continue
			}
			a := s.Get("T1")
			for _, w := range f.Flows {
				for _, d := range w.Departures {
					r, i := f.Runway(d)
					to := r.Ends[i].Node
					at := f.Arcs(n.ID)[0].To
					ws := s.ways(a, at, to)
					route, err := FindRoute(f, at, to, Options{})
					if len(ws) == 0 || err != nil || len(route.Nodes) < 2 {
						continue
					}
					tried++
					if math.Abs(facility.Turned(ws[0].nose, f.HeadingOn(at, route.Nodes[1], 30))) > 90 {
						away++
					}
					tow, h := ws[0].tow, f.Facing(n.ID)+180
					for x := 10.0; x < 45; x += 10 {
						if along(tow, x).Dist(tow[0].Toward(h, x)) > 4 {
							crooked++
							break
						}
					}
				}
			}
			s.Remove("T1")
		}
		t.Logf("%s: %d pushbacks, %d face away from the runway, %d do not begin straight", f.ID, tried, away, crooked)
		if tried == 0 || away > tried/10 || crooked > tried/20 {
			t.Errorf("%s: of %d pushbacks %d face away from the runway and %d do not begin straight", f.ID, tried, away, crooked)
		}
	}
}
