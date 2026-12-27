package viceair

import (
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
)

// One that goes around comes back and lands. Its next approach clearance was
// taken for the one that it had broken off, again and again, so it flew
// circles for the rest of the day, and center held the others back for it.
func TestLandsAfterGoingAround(t *testing.T) {
	day := time.Date(2025, 11, 7, 14, 0, 0, 0, time.UTC)
	cfg := Richmond(day, 4)
	a, err := Open(cfg, func(c *Catalog) Traffic {
		return Traffic{Arrivals: []Flight{{Callsign: "UAL126", Type: "B738", Route: c.Arrivals[0], At: day.Add(time.Second)}}}
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := engine.New(engine.Config{Facility: kric(t), Air: a, Seed: 4, Mode: policy.Virtual})
	if err != nil {
		t.Fatal(err)
	}
	var broke time.Time
	for range 3 * 3600 {
		s.Step()
		f := s.Flight("UAL126")
		if f != nil && broke.IsZero() && f.Phase == engine.Final && f.Miles < 1.5 {
			broke = s.Now()
			s.Surf.Occupy(s.Surf.F.Runways[slices.IndexFunc(s.Surf.F.Runways, func(r facility.Runway) bool { return r.Ends[0].ID == f.Runway || r.Ends[1].ID == f.Runway })].ID, "OPS9")
		}
		if !broke.IsZero() && s.Now().Sub(broke) > 2*time.Minute {
			for _, r := range s.Surf.F.Runways {
				s.Surf.Vacate(r.ID, "OPS9")
			}
		}
		if s.Metrics().Arrivals == 1 {
			break
		}
	}
	if m := s.Metrics(); m.GoArounds == 0 || m.Arrivals != 1 {
		t.Fatalf("%d went around, %d landed", m.GoArounds, m.Arrivals)
	}
	if d := s.Now().Sub(broke); d > 40*time.Minute {
		t.Errorf("it took %s to come back", d)
	}
}
