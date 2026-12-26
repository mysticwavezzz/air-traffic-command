package game

import (
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
)

// TestArrivalsGoWithTheFlow looks at arrivals that were on their way before
// the session began. In calm wind they used to come in against the
// departures.
func TestArrivalsGoWithTheFlow(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	seen := 0
	check := func(what string, o ShiftOptions) {
		s, err := g.Begin(o)
		if err != nil {
			t.Fatal(what, err)
		}
		s.Autoplay(10*time.Minute, nil)
		i := slices.IndexFunc(s.F.Flows, func(f facility.Flow) bool { return f.ID == s.Flow() })
		for _, f := range s.Flights() {
			if f.Departure || f.Runway == "" || f.Filed.Rules == "VFR" {
				continue
			}
			seen++
			if !slices.Contains(s.F.Flows[i].Arrivals, f.Runway) {
				t.Errorf("%s: %s lands on %s, and the runways are %s", what, f.Callsign, f.Runway, s.Flow())
			}
		}
		if err := g.Abandon(); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"gnd-demo", "twr-arr-ex", "app-ex", "s2-check"} {
		r, err := recipe(academy.The.Exercise(id))
		if err != nil {
			t.Fatal(err)
		}
		check(id, ShiftOptions{Kind: Practice, Recipe: r})
	}
	check("Richmond", ShiftOptions{Kind: Practice, Positions: []string{"RIC_TWR"}, Length: 20 * time.Minute, Calm: true})
	if seen < 8 {
		t.Errorf("only %d arrivals were looked at", seen)
	}
}
