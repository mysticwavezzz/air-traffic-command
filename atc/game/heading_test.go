package game

import (
	"testing"
	"time"

	"github.com/mmp/vice/atc/policy"
)

// TestTakeoffHeadings has the AI tower at Raleigh give its headings, and looks
// at whether the departures fly them and still get on course.
func TestTakeoffHeadings(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	x := Scenario{ID: "test-headings", Title: "Headings", Kind: "delivery", Facility: "KRDU", Start: time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC), Minutes: 60, Rate: 40, Only: "departures"}
	s, err := g.Begin(ShiftOptions{Kind: Practice, Recipe: &x, Academy: "test"})
	if err != nil {
		t.Fatal(err)
	}
	flew, late := map[string]bool{}, 0
	for range 45 * 60 {
		if in := s.Advise(s.Player); in != nil && s.Now().Second()%5 == 0 {
			s.Act(*in)
		}
		s.Step()
		for _, f := range s.Flights() {
			if g, ok := s.Air.Target(f.Callsign); ok && f.Turned && f.Turn > 0 && !flew[f.Callsign] {
				want := float64(f.Turn)
				if d := g.Heading - want; d > -4 && d < 4 {
					flew[f.Callsign] = true
				}
			}
		}
	}
	n := 0
	for _, e := range s.Log.All() {
		if e.Type == "clearance.issued" && len(e.Data["text"]) > 0 {
			if e.Data["position"] == "RDU_TWR" {
				t.Log(e.Data["text"])
			}
		}
		if e.Type == "flight.departed" {
			n++
		}
		if e.Type == "rule.finding" && e.Data["rule"] == "vzdc-rdu-tower" {
			t.Error(e.Data["text"])
		}
		if e.Type == "handoff.offered" || e.Type == "handoff.completed" {
			late++
		}
	}
	t.Log(n, "departures,", len(flew), "flew a heading,", late, "handoffs")
	if n < 5 || len(flew) < 2 {
		t.Error("too few")
	}
}
