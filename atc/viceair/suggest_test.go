package viceair

import (
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
)

// TestSuggestedRadar has a person at the approach position who does what is
// suggested, and expects arrivals to land and departures to leave.
func TestSuggestedRadar(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates an hour")
	}
	cfg := Richmond(days["north"], 4)
	s := shift(t, cfg, 12, engine.Config{Seed: 7, Player: "p1", Role: policy.RoleController, Positions: []string{"PCT_RIC"}})
	var next time.Time
	said, offered := 0, 0
	for range 3600 {
		if !s.Now().Before(next) {
			before := s.Digest()
			in := s.Advise("p1")
			if s.Digest() != before {
				t.Fatal("asking for a suggestion changed the session")
			}
			if in != nil {
				if _, err := s.Do(*in); err != nil {
					t.Errorf("%s %s %q: %v", in.Kind, in.Callsign, in.Text, err)
				}
				if in.Kind == engine.DoInstruct {
					said++
				} else if in.To == engine.Center {
					offered++
				}
				next = s.Now().Add(3 * time.Second)
			}
		}
		s.Step()
	}
	m := s.Metrics()
	serious := 0
	for _, f := range s.Findings {
		t.Log(f)
		if f.Severity == policy.Major {
			serious++
		}
	}
	t.Logf("%d instructions, %d handoffs, %d landed, %d departed, %d findings", said, offered, m.Arrivals, m.Departures, len(s.Findings))
	if said < 30 || offered < 5 || m.Arrivals < 6 || serious > 0 {
		t.Error("the suggestions do not work")
	}
	for _, e := range s.Log.Since(0) {
		if e.Type == "radar.command" && e.Data["error"] != "" {
			t.Errorf("%v", e)
		}
	}
}

func TestWords(t *testing.T) {
	a := open(t, Richmond(days["north"], 4), 12)
	var cs string
	for _, x := range a.Targets() {
		if x.Ours {
			cs = x.Callsign
		}
	}
	if cs == "" {
		t.Fatal("nobody is on the frequency")
	}
	name := a.Name(cs)
	for in, want := range map[string]string{
		"H090 D20":  name + ", fly heading 090, descend and maintain 2,000",
		"L270 S170": name + ", turn left heading 270, maintain 170 knots",
		"C240":      name + ", climb and maintain flight level 240",
		"EI34":      name + ", expect ILS Runway 34 approach",
		"CI34 TO":   name + ", cleared ILS Runway 34 approach, contact Richmond Tower 121.1",
		"DCASEE":    name + ", proceed direct CASEE",
	} {
		if got, err := a.Words(cs, in); err != nil || got != want {
			t.Errorf("%s: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "H9", "H999", "S9000", "XYZZY", "EI99", "H090 BAD"} {
		if got, err := a.Words(cs, in); err == nil {
			t.Errorf("%q was put into words: %q", in, got)
		}
	}
	c := a.Chart()
	if len(c.Approaches) < 4 || len(c.Fixes) < 10 || len(c.Maps) < 10 || len(a.Map(c.Maps[0].ID, 60)) == 0 || a.Map("nothing", 60) != nil {
		t.Errorf("the chart lacks something: %d approaches, %d fixes, %d maps", len(c.Approaches), len(c.Fixes), len(c.Maps))
	}
}
