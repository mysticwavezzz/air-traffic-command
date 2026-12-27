package viceair

import (
	"testing"
	"time"

	"github.com/mmp/vice/math"
)

// A departure goes out over the far end of the runway, wherever on it the
// takeoff began. One that had entered the runway past the threshold, which is
// where its route begins, turned round to it after takeoff.
func TestDepartsStraightOut(t *testing.T) {
	day := time.Date(2025, 11, 7, 14, 0, 0, 0, time.UTC)
	for _, on := range []float32{0, 0.05, 0.3, 0.6} {
		cfg := Richmond(day, 4)
		a, err := Open(cfg, func(c *Catalog) Traffic {
			return Traffic{Departures: []Flight{{Callsign: "UAL126", Type: "B738", Route: c.Departures[0], At: day}}}
		})
		if err != nil {
			t.Fatal(err)
		}
		ac := a.Sim.Aircraft["UAL126"]
		if ac == nil {
			t.Fatal("it is not there")
		}
		from, to := ac.Nav.Waypoints[0].Location, ac.Nav.Waypoints[1].Location // the middle
		start := math.Lerp2f(2*on, from, to)
		if ok, err := a.Launch("UAL126", float64(start[1]), float64(start[0])); !ok || err != nil {
			t.Fatal(ok, err)
		}
		nm := a.Sim.State.NmPerLongitude
		way := math.Normalize2f(math.Sub2f(math.LL2NM(to, nm), math.LL2NM(from, nm)))
		far := float32(0)
		for range 150 {
			a.Step()
			p := math.Sub2f(math.LL2NM(ac.Position(), nm), math.LL2NM(start, nm))
			along := math.Dot(p, way)
			if far = max(far, along); along < far-0.3 && far < 1.5 {
				t.Fatalf("from %.0f%% of the runway: it turned back after %.1f miles", on*100, far)
			}
		}
		if far < 1.5 {
			t.Errorf("from %.0f%% of the runway: only %.1f miles out", on*100, far)
		}
	}
}
