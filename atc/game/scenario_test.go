package game

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/review"
)

func TestScenariosAreComplete(t *testing.T) {
	kinds := map[string]bool{}
	for _, x := range Scenarios {
		kinds[x.Kind] = true
		if x.Title == "" || x.Story == "" || x.Goals.Score == 0 || x.Start.IsZero() || len(x.Subjects) == 0 {
			t.Errorf("%s is thin", x.ID)
		}
		if x.BasedOn != "" && !strings.Contains(x.BasedOn, "made up") {
			t.Errorf("%s does not say that it is made up", x.ID)
		}
		for _, s := range x.Subjects {
			if career.FindLesson(s) == nil {
				t.Errorf("%s: no lesson %s", x.ID, s)
			}
		}
		for _, r := range x.Goals.Without {
			if policy.ByID(r) == nil {
				t.Errorf("%s: no rule %s", x.ID, r)
			}
		}
	}
	if len(kinds) != 5 {
		t.Errorf("scenarios for %d kinds of position", len(kinds))
	}
}

// TestScenarios plays each to its end with what is suggested, saving one
// with a closure in the middle. ATC_LONG plays all, otherwise three.
func TestScenarios(t *testing.T) {
	games := make([]*Game, len(Scenarios))
	for i := range games { // making an airport ready is not for several at once
		games[i], _ = start(t, policy.Sandbox)
	}
	only := os.Getenv("ATC_SCENARIO")
	for i, x := range Scenarios {
		if only != "" && !strings.Contains(only, x.ID) {
			continue
		}
		if only == "" && os.Getenv("ATC_LONG") == "" && x.ID != "closed-taxiway" && x.ID != "wrong-altitude" && x.ID != "fog-crossing" {
			continue
		}
		t.Run(x.ID, func(t *testing.T) {
			g := games[i]
			t.Parallel()
			s, err := g.Begin(ShiftOptions{Kind: Practice, Scenario: x.ID})
			if err != nil {
				t.Fatal(err)
			}
			follow(t, s, 10*time.Minute)
			if err := g.Store(); err != nil {
				t.Fatal(err)
			}
			want := s.Digest()
			if g, err = Open(g.Env, g.St, "a"); err != nil {
				t.Fatal(err)
			}
			if err := g.Resume(); err != nil {
				t.Fatal(err)
			}
			if s = g.Shift; s.Digest() != want {
				t.Fatal("not where it was left")
			}
			follow(t, s, s.Length-s.Elapsed())
			if x.Kind != "center" && s.Metrics().Departures < 3 {
				t.Errorf("only %d left", s.Metrics().Departures)
			}
			closed := 0
			for _, in := range s.Inputs {
				if in.Who == "facility" && slices.Contains([]string{engine.DoClose, engine.DoReopen, engine.DoFault, engine.DoRunways, engine.DoPushControl}, in.Kind) {
					closed++
				}
			}
			if closed != len(x.Events) {
				t.Errorf("%d of %d things happened", closed, len(x.Events))
			}
			r, err := g.End()
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%+v, score %d, %d aircraft, passed %v %v, metrics %+v", s.Air.Weather(), r.Report.Score, r.Report.Aircraft, *r.Passed, r.Notes, s.Metrics())
			if !*r.Passed {
				t.Errorf("cannot be done: %v", r.Notes)
			}
		})
	}
}

// TestInquiryInGame follows a deviation from the shift to the bulletin.
func TestInquiryInGame(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	g.Profile.Held["v-ground"] = g.World.Now
	s, err := g.Begin(ShiftOptions{Positions: []string{"RIC_DEL"}, Length: 20 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	follow(t, s, 10*time.Minute)
	at := s.Log.All()[len(s.Log.All())-1]
	s.Deviations = append(s.Deviations, &engine.Deviation{ID: 1, Callsign: "AAL1", Position: "RIC_DEL", Kind: "taxi", Text: "x", Event: at.Seq, At: at.Time, Notified: true, Account: "We took a wrong turn."})
	r, err := g.End()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Inquiries) != 1 {
		t.Fatal("no inquiry")
	}
	q, err := g.State(r.Inquiries[0], "It went the other way.")
	if err != nil {
		t.Fatal(err)
	}
	if q.State != review.Closed || q.Outcome.Cause != review.Pilot {
		t.Fatalf("%+v", q)
	}
	b := g.World.Bulletin[len(g.World.Bulletin)-1]
	if !strings.Contains(b.Title, "Safety") || strings.Contains(b.Text, "AAL") {
		t.Errorf("bulletin: %+v", b)
	}
	h, err := Open(g.Env, g.St, "a")
	if err != nil || len(h.Inquiries) != 1 || h.Inquiries[0].Outcome == nil {
		t.Error("the inquiry was not kept", err)
	}
}
