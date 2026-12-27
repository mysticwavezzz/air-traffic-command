package viceair

import (
	"maps"
	"slices"
	"testing"
	"time"

	av "github.com/mmp/vice/aviation"
)

// Philadelphia's scenario has the routes of its departures and says nothing of
// who flies them, so that nobody ever came or went there. Records of real
// flights fill the gap, on the exits and flows that such flights take. Tried at
// Richmond, whose airlines are taken away for it.
func TestWhoReallyFlies(t *testing.T) {
	flown, err := Recorded("KRIC")
	if err != nil || len(flown) == 0 {
		t.Skip("the records of real flights are not here: ", err)
	}
	a, err := Open(Richmond(time.Date(2026, 5, 4, 13, 0, 0, 0, time.UTC), 1), nil)
	if err != nil {
		t.Fatal(err)
	}
	listed := len(a.Catalog().Departures)
	if a.real = nil; listed == 0 {
		t.Fatal("the scenario lists nobody")
	}
	a.cfg.Flown = flown
	if n := len(a.Catalog().Departures); n != listed {
		t.Errorf("%d departures, not the %d that the scenario lists", n, listed)
	}

	ap := *a.Sim.State.Airports[a.airport]
	ap.Departures = nil
	a.Sim.State.Airports = maps.Clone(a.Sim.State.Airports)
	a.Sim.State.Airports[a.airport] = &ap
	a.ap, a.real = &ap, nil
	c := a.Catalog()
	if len(c.Departures) < 20 {
		t.Fatalf("only %d departures", len(c.Departures))
	}
	if again := a.Catalog(); len(again.Departures) != len(c.Departures) || !slices.EqualFunc(again.Departures, c.Departures, func(x, y Route) bool { return x.Airline == y.Airline && x.index == y.index }) {
		t.Error("it is another list the second time")
	}
	rates := a.Sim.State.LaunchConfig.DepartureRates[a.airport]
	for _, r := range c.Departures {
		if d := a.ap.Departures[r.index]; d.Destination != av.ICAOAirportCode(r.Other) || string(d.Exit) != r.Exit {
			t.Errorf("%s to %s leaves as %s over %s", r.Airline, r.Other, d.Destination, d.Exit)
		}
		for _, ty := range r.Types {
			if way, _ := leaves(a.ap, rates, r.Exit, ty); way == "" {
				t.Errorf("a %s has no runway to leave from over %s", ty, r.Exit)
			}
		}
	}
	if !slices.ContainsFunc(c.Departures, func(r Route) bool { return r.Other == "KATL" }) {
		t.Error("nobody flies to Atlanta")
	}
}
