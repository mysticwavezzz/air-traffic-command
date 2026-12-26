package game

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/policy"
)

// TestPlanCases gives clearance delivery at Raleigh-Durham every flight plan
// that can be wrong, corrects each and sends the clearance as text or by
// voice; then it is played back.
func TestPlanCases(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	x := Scenario{ID: "test-plans", Title: "Plans", Kind: "delivery", Facility: "KRDU", Start: time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC), Minutes: 60, Rate: 40, Only: "departures", Plans: engine.PlanCases}
	s, err := g.Begin(ShiftOptions{Kind: Practice, Recipe: &x, Academy: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("weather %s, fallback %v, flow %s", s.Air.Weather().METAR, s.Air.Weather().Fallback, s.Flow())
	seen := map[string]bool{}
	amend := func(cs, field, v string) {
		t.Helper()
		if _, err := s.Act(engine.Input{Kind: engine.DoAmend, Callsign: cs, To: field, Text: v, Outcome: "test"}); err != nil {
			t.Errorf("%s: %s to %s: %v", cs, field, v, err)
		}
	}
	say := func(f *engine.Flight, text string) {
		t.Helper()
		out, err := s.Act(engine.Input{Kind: engine.DoSay, Text: f.Said() + ", " + text})
		if err != nil || out.Clearance == nil {
			t.Errorf("%s: %q: %v %+v", f.Callsign, text, err, out.Result)
		}
	}
	told, next := map[string]int{}, time.Time{}
	for range 3600 {
		s.Step()
		if s.Now().Before(next) {
			continue
		}
		for _, f := range s.Flights() {
			if !f.Departure || s.Board.Owners[f.Callsign] != "RDU_DEL" {
				continue
			}
			if f.Case != "" && !seen[f.Case] {
				seen[f.Case] = true
				t.Logf("%s %s %s", f.Case, f.Callsign, strings.ReplaceAll(s.PDCText(f), "\n", " | "))
				is := s.PlanIssues(f)
				if fine := f.Case == engine.PlanClean || f.Case == engine.PlanReroute || f.Case == engine.PlanPDC; fine != (len(is) == 0) {
					t.Errorf("%s: %v", f.Case, is)
				}
			}
			if f.Request == "" && f.Given == nil && f.Filed.Rules != "VFR" || told[f.Callsign] > 3 {
				continue
			}
			if len(f.Amended) > 0 && len(s.Stale(f)) > 0 {
				p := s.Plan(f)
				say(f, "change to your clearance, cleared to "+f.Filed.DestNames[0]+" airport, "+p.SID[:len(p.SID)-1]+" "+p.SID[len(p.SID)-1:]+" departure, then as filed, maintain six thousand, departure one two four point niner five, squawk "+p.Squawk)
				told[f.Callsign]++
				next = s.Now().Add(15 * time.Second)
				break
			}
			if f.Given != nil {
				if f.Case == engine.PlanPDC && f.Crew.Cleared && !f.Crew.Confirmed {
					say(f, "squawk "+f.Filed.Squawk)
					next = s.Now().Add(10 * time.Second)
					break
				}
				if f.Crew.Cleared && !f.Crew.Confirmed {
					say(f, "readback correct, contact ground one two one point niner")
					next = s.Now().Add(10 * time.Second)
					break
				}
				continue
			}
			for _, i := range s.PlanIssues(f) {
				p, x := s.Plan(f), s.PlanFacts(f)
				if len(s.PlanIssues(f)) == 0 {
					break
				}
				switch i.Field {
				case "sid":
					if fit := fpl.Fitting(p, x); len(fit) > 0 {
						amend(f.Callsign, "sid", fit[0].ID)
					}
				case "sq":
					amend(f.Callsign, "sq", "auto")
				case "initial":
					amend(f.Callsign, "initial", itoa(x.Local.Initial[x.Class]))
				case "route":
					amend(f.Callsign, "route", strings.Join(slices.DeleteFunc(strings.Fields(p.Route), func(w string) bool { return fpl.Element(w) == "fix" && !x.Known(w) }), " "))
				case "cruise":
					for alt := min(p.Cruise+1000, max(x.Ceiling, 10000)); alt > 2000; alt -= 1000 {
						if p.Rules == "IFR" && fpl.Direction(alt, x.Course, false) {
							amend(f.Callsign, "cruise", itoa(alt/100))
							break
						}
					}
				}
			}
			if f.Filed.Rules == "VFR" {
				if f.Request == "" {
					continue
				}
				if f.Filed.Squawk == "" {
					amend(f.Callsign, "sq", "auto")
				}
				if f.Case == engine.PlanPattern {
					amend(f.Callsign, "pattern", "yes")
					say(f, "squawk "+f.Filed.Squawk)
				} else {
					ask := ""
					for _, r := range s.Radio {
						if r.From == f.Callsign && strings.Contains(r.Text, "flight following") {
							ask = r.Text
						}
					}
					to := map[string]string{"Greensboro": "KGSO", "Wilmington": "KILM", "Rocky": "KRWI", "Fayetteville": "KFAY"}
					for n, id := range to {
						if strings.Contains(ask, n) {
							amend(f.Callsign, "to", id)
						}
					}
					for w, alt := range map[string]string{"three thousand": "3500", "four thousand": "4500", "five thousand": "5500"} {
						if strings.Contains(ask, w) {
							amend(f.Callsign, "cruise", alt)
						}
					}
					amend(f.Callsign, "initial", "2000")
					say(f, "maintain VFR at or below two thousand, departure one two four point niner five, squawk "+f.Filed.Squawk)
				}
			} else if is := s.PlanIssues(f); len(is) > 0 {
				t.Errorf("%s %s is still wrong: %v", f.Case, f.Callsign, is)
				told[f.Callsign] = 9
				continue
			} else if _, err := s.Act(engine.Input{Kind: engine.DoDigital, Callsign: f.Callsign}); err != nil {
				t.Errorf("%s: %v", f.Callsign, err)
			}
			told[f.Callsign]++
			next = s.Now().Add(12 * time.Second)
			break
		}
	}
	for _, c := range engine.PlanCases {
		if !seen[c] {
			t.Errorf("no flight with %s", c)
		}
	}
	n := map[string]int{}
	for _, e := range s.Log.All() {
		if e.Type == "plan.delivered" || e.Type == "plan.rerouted" || e.Type == "plan.question" || e.Type == "clearance.acknowledged" {
			n[e.Type]++
			if e.Data["issues"] != "" {
				t.Errorf("%s was cleared with %s", e.Entity, e.Data["issues"])
			}
		}
	}
	for _, f := range s.Findings {
		if f.Rule != "wake-dep" {
			t.Logf("finding %s %s %s: %s", f.Rule, f.Severity, f.Callsign, f.Text)
		}
	}
	t.Log(n, "departures", s.Metrics().Departures)
	if s.Metrics().Departures < 10 {
		t.Error("few get away")
		for _, f := range s.Flights() {
			t.Log(f.Callsign, f.Type, f.Case, f.Phase, s.Board.Owners[f.Callsign], f.Request, f.Waits, f.Stand, f.Runway, f.Crew.Cleared, f.Crew.Confirmed, f.Filed.Ready.Format("15:04"), f.Created.Format("15:04"), f.Crew.HoldUntil.Format("15:04"))
		}
	}
	if n["plan.delivered"] < 14 || n["plan.rerouted"] != 1 || n["plan.question"] != 1 {
		t.Error("too little happened")
	}
	r, err := g.End()
	if err != nil {
		t.Fatal(err)
	}
	if d, err := g.Debrief(r.Setup.ID); err != nil {
		t.Error(err)
	} else if err := d.Player.Verify(r.Digest); err != nil {
		t.Error(err)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
