package engine

import (
	"testing"

	"github.com/mmp/vice/atc/facility"
)

// offers is an airspace that lets departures go from more than one runway.
type offers struct {
	*Synthetic
	runways []string
}

func (o offers) DepartureRunways() []string        { return o.runways }
func (o offers) AssignRunway(string, string) error { return nil }

// After a turn of the wind parallel runways keep sharing the departures. Where
// the runways cross, everybody takes the best one: the other strip may be the
// one that is landed on.
func TestDeparturesAfterATurnOfTheWind(t *testing.T) {
	for _, c := range []struct {
		airport, flow, was, want string
	}{
		{"KRDU", "northeast", "23L", "5R"},
		{"KRDU", "northeast", "23R", "5L"},
		{"KRDU", "northeast", "5R", "5R"},
		{"KRIC", "north", "16", "2"},
		{"KRIC", "north", "20", "2"},
	} {
		f, err := facility.Builtin(c.airport)
		if err != nil {
			t.Fatal(err)
		}
		var runways []string
		for _, fl := range f.Flows {
			if fl.ID == c.flow {
				runways = fl.Departures
			}
		}
		s := session(t, f, runways[0], func(cfg *Config, a *Synthetic) { cfg.Air = offers{a, runways} })
		s.flow = c.flow
		fl := &Flight{Callsign: "SIM201", Runway: c.was}
		if s.toFlow(fl); fl.Runway != c.want {
			t.Errorf("%s: from %s to %s, not %s", c.airport, c.was, fl.Runway, c.want)
		}
	}
}
