package game

import (
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/world"
)

// TestRampAndGates has the computer work a busy shift and looks at how the
// departures get away from their gates.
func TestRampAndGates(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	s, err := g.Begin(ShiftOptions{Role: policy.RoleObserver, Length: 3 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	cleared := map[string]time.Time{}
	asked, tails := map[string]bool{}, 0
	for range 2 * 3600 {
		s.Step()
		for _, f := range s.Flights() {
			if a := s.Surf.Get(f.Callsign); a != nil && f.Departure {
				if f.Crew.Cleared && cleared[f.Callsign].IsZero() {
					cleared[f.Callsign] = s.Now()
				}
				if a.Phase == ground.Taxiing && a.Tail != "" {
					tails++
					a.Tail = ""
				}
				if f.Request == "push" {
					asked[f.Callsign] = true
				}
			}
		}
	}
	n := map[string]int{}
	early := 0
	for _, e := range s.Log.All() {
		n[e.Type]++
		if e.Type == "surface.pushing" {
			if c := cleared[e.Entity]; !c.IsZero() && e.Time.Sub(c) > 3*time.Minute {
				early++ // it had its clearance well before it was ready
			}
		}
	}
	out, off := 0, 0
	for _, l := range g.World.Legs {
		if l.From == g.World.Net.Home && l.Attempts > 0 {
			out++
			if !l.ActOff.IsZero() {
				off++
				if d := l.ActOff.Sub(l.ActOut); d < 2*time.Minute || d > 90*time.Minute {
					t.Errorf("%s taxied for %s", l.Callsign, d)
				}
			}
		}
	}
	t.Logf("%d pushed by themselves, %d asked, %d with a tail direction, %d cleared early, %d out, %d off, %d returned, %d waited, gridlocks %d", n["ramp.pushed"], len(asked), tails, early, out, off,
		n["flight.returned"], n["ramp.waits"], n["surface.gridlock"])
	if n["ramp.pushed"] == 0 || len(asked) == 0 || tails == 0 || early == 0 || off < 5 {
		t.Error("something of it does not happen")
	}
	if n["error"] > 0 {
		t.Errorf("%d errors", n["error"])
	}
}

// TestBackToTheGate has a departure turn back and leave again.
func TestBackToTheGate(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	s, err := g.Begin(ShiftOptions{Role: policy.RoleObserver, Length: 3 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	var f *engine.Flight
	stage := 0
	for range 3 * 3600 {
		s.Step()
		if f == nil {
			for _, x := range s.Flights() {
				if a := s.Surf.Get(x.Callsign); a != nil && x.Departure && a.Phase == ground.Taxiing && s.Now().Sub(a.PhaseSince) < 5*time.Second && x.Leg != "" {
					f = x
					f.Back = "a warning light"
				}
			}
			continue
		}
		switch l := g.World.Legs[f.Leg]; {
		case stage == 0 && f.Returned:
			if stage = 1; l.Status != world.Scheduled || g.World.Because(l) == "" {
				t.Errorf("the leg is %s because of %q", l.Status, g.World.Because(l))
			}
		case stage == 1 && l.Status == world.Off:
			if l.Attempts != 2 || f.Off.IsZero() {
				t.Errorf("%d attempts", l.Attempts)
			}
			return
		}
	}
	t.Fatalf("it got to stage %d: %+v", stage, f)
}
