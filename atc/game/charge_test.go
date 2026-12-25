package game

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
)

// TestInCharge: whoever is in charge decides on runways, closures and
// combined positions, and somebody who is not may not.
func TestInCharge(t *testing.T) {
	g, _ := start(t, policy.Professional)
	o := ShiftOptions{Kind: Practice, Positions: []string{"RIC_DEL"}, Length: 30 * time.Minute, InCharge: true}
	if _, err := g.Begin(o); err == nil {
		t.Fatal("a beginner is in charge")
	}
	for _, q := range []string{"p-delivery", "p-ground", "p-tower"} {
		g.Profile.Held[q] = g.World.Now
	}
	o.InCharge = false
	s, err := g.Begin(o)
	if err != nil {
		t.Fatal(err)
	}
	s.Run(time.Minute)
	try := func(in engine.Input) error { _, err := s.Act(in); return err }
	combine := engine.Input{Kind: engine.DoReconfigure, Changes: []coord.Change{{Position: "RIC_GND", Into: "RIC_TWR"}}}
	if try(engine.Input{Kind: engine.DoRunways, To: "north"}) == nil || try(engine.Input{Kind: engine.DoClose, To: "2/20", Text: "x"}) == nil {
		t.Error("the delivery controller runs the field")
	}
	if err := g.Abandon(); err != nil {
		t.Fatal(err)
	}
	g.Profile.Held["p-charge"] = g.World.Now
	o.InCharge = true
	if s, err = g.Begin(o); err != nil {
		t.Fatal(err)
	}
	s.Run(10 * time.Minute)
	was := s.Flow()
	other := map[string]string{"north": "south", "south": "north"}[was]
	if err := try(engine.Input{Kind: engine.DoRunways, To: other, Text: "test"}); err != nil {
		t.Fatal(err)
	}
	s.Run(6 * time.Minute)
	if s.Flow() != other {
		t.Error("the runways were not changed")
	}
	if err := try(combine); err != nil {
		t.Fatal(err)
	}
	s.Run(10 * time.Minute)
	for _, e := range s.Log.All() {
		if e.Type == "clearance.issued" && strings.Contains(e.Data["orders"], string(order.LineUp)) && e.Time.After(s.Now().Add(-10*time.Minute)) {
			t.Error("line up and wait at a combined position")
		}
	}
	if s.Metrics().Departures+s.Metrics().Arrivals == 0 {
		t.Error("nothing moves")
	}
	if _, err := g.End(); err != nil {
		t.Fatal(err)
	}
}
