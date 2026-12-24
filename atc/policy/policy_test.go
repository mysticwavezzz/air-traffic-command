package policy

import (
	"strings"
	"testing"
	"time"
)

func TestWakeInterval(t *testing.T) {
	for _, c := range []struct {
		ahead, behind string
		min           float64
	}{{"A", "B", 3}, {"A", "A", 0}, {"B", "F", 2}, {"D", "D", 2}, {"C", "D", 0}, {"C", "E", 2}, {"E", "I", 2}, {"E", "H", 0},
		{"F", "I", 0}, {"", "F", 0}} {
		if got := WakeInterval(c.ahead, c.behind).Minutes(); got != c.min {
			t.Errorf("%s behind %s: %v min, want %v", c.behind, c.ahead, got, c.min)
		}
	}
}

func TestDepartureDistance(t *testing.T) {
	for _, c := range []struct {
		ahead, behind SRS
		want          float64
	}{{1, 1, 3000}, {2, 1, 3000}, {1, 2, 4500}, {2, 2, 4500}, {3, 1, 6000}, {1, 3, 6000}} {
		if got := DepartureDistance(c.ahead, c.behind); got != c.want {
			t.Errorf("%d behind %d: %v", c.behind, c.ahead, got)
		}
	}
	if SRSFor(true, 1, 2550) != 1 || SRSFor(true, 2, 5500) != 2 || SRSFor(false, 2, 170000) != 3 {
		t.Error("wrong categories")
	}
}

func rules(fs []Finding) string {
	var ids []string
	for _, f := range fs {
		ids = append(ids, f.Rule)
	}
	return strings.Join(ids, " ")
}

func TestRunwayChecks(t *testing.T) {
	now := time.Unix(1e9, 0)
	r := Runway{ID: "2/20", Now: now}
	if fs := CheckTakeoff(r, "F", 3); len(fs) != 0 {
		t.Errorf("empty runway: %v", fs)
	}
	r.Last = &Departed{Callsign: "UPS1", CWT: "B", SRS: 3, RollStart: now.Add(-70 * time.Second), CrossedEnd: true}
	if got := rules(CheckTakeoff(r, "F", 3)); got != "wake-dep" {
		t.Errorf("behind a heavy: %s", got)
	}
	r.Last = &Departed{Callsign: "DAL1", CWT: "F", SRS: 3, RollStart: now.Add(-30 * time.Second), Airborne: true, Distance: 5000}
	if got := rules(CheckTakeoff(r, "F", 3)); got != "same-runway-dep" {
		t.Errorf("too close behind: %s", got)
	}
	r.Last.Distance = 6100
	r.Arrivals = []Arriving{{"AAL1", 40, true}}
	if got := rules(CheckTakeoff(r, "F", 3)); got != "same-runway-arr" {
		t.Errorf("arrival on short final: %s", got)
	}
	if got := rules(CheckLineUp(r, true)); got != "luaw" {
		t.Errorf("line up with an arrival cleared to land: %s", got)
	}
	if got := rules(CheckLanding(Runway{ID: "2/20", Now: now, Occupied: []string{"X"}, LinedUp: []string{"X"}}, 90)); got != "landing-clearance" {
		t.Errorf("landing over a line up: %s", got)
	}
	if got := rules(CheckCrossing(Runway{ID: "2/20", Now: now}, true)); got != "cross-traffic" {
		t.Errorf("crossing: %s", got)
	}
}

func TestRegistryIsHonest(t *testing.T) {
	for _, r := range Rules {
		if r.Summary == "" || r.Source == "" || len(r.Topics) == 0 {
			t.Errorf("%s is incomplete", r.ID)
		}
		if r.Status == Unverified && r.Enforced {
			t.Errorf("%s is enforced although it was never verified", r.ID)
		}
		if (r.Status == Verified || r.Status == Simplified) && (r.Section == "" || r.Edition == "" || !strings.HasPrefix(r.URL, "https://")) {
			t.Errorf("%s has no citation", r.ID)
		}
	}
	if got := Search("wake departure", "tower", Verified, ""); len(got) != 1 || got[0].ID != "wake-dep" {
		t.Errorf("search: %v", got)
	}
	if len(Search("", "", "", Professional)) >= len(Rules) {
		t.Error("the mode filter does nothing")
	}
}

func TestQualificationGates(t *testing.T) {
	v, _ := For(Virtual)
	p, _ := For(Professional)
	s, _ := For(Sandbox)
	if v.MayWork(nil, "tower") == nil || p.MayWork([]string{"p-delivery"}, "ground") == nil {
		t.Error("let an unqualified controller in")
	}
	if v.MayWork([]string{"v-ground"}, "delivery") != nil || p.MayWork([]string{"p-ground"}, "ground") != nil || s.MayWork(nil, "tower") != nil {
		t.Error("kept a qualified controller out")
	}
	if !v.TopDown() || p.TopDown() {
		t.Error("the careers do not differ in top-down cover")
	}
	if MayCommand(RoleObserver) == nil || MayCommand(RoleController) != nil {
		t.Error("wrong command rights")
	}
	if _, err := For("real"); err == nil {
		t.Error("accepted an unknown mode")
	}
}
