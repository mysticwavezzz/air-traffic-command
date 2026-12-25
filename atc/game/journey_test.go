package game

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/world"
)

// TestJourney is the whole game in one piece: a career is made, learned for
// and checked, shifts are chosen from what the facility needs, worked while
// things change, handed over, debriefed and replayed, and the world goes on
// through saving, closing and opening again. After each step the parts have
// to agree about who, what and when.
func TestJourney(t *testing.T) {
	g, clock := start(t, policy.Professional)
	reopen := func() {
		t.Helper()
		if err := g.Store(); err != nil {
			t.Fatal(err)
		}
		now, legs, shifts, told := g.World.Now, len(g.World.Legs), len(g.Profile.Shifts), len(g.Profile.Inbox)
		var err error
		if g, err = Open(g.Env, g.St, "a"); err != nil {
			t.Fatal(err)
		}
		if g.World.Now.Before(now) || len(g.World.Legs) < legs/2 || len(g.Profile.Shifts) != shifts || len(g.Profile.Inbox) < told {
			t.Fatalf("something was lost: %v %d %d %d", g.World.Now, len(g.World.Legs), len(g.Profile.Shifts), len(g.Profile.Inbox))
		}
		if err := g.World.Check(); err != nil {
			t.Fatal(err)
		}
	}

	// Training for the first two qualifications, and the checks.
	for _, x := range []struct{ q, kind string }{{"p-delivery", "delivery"}, {"p-ground", "ground"}} {
		next := g.Profile.Next()
		if next == nil || next.ID != x.q {
			t.Fatalf("next is %+v", next)
		}
		study(t, g, next.Lessons...)
		for tries := 0; g.Profile.Hours() < next.Hours; tries++ {
			if tries > 6 {
				t.Fatalf("no progress to %v hours", next.Hours)
			}
			work(t, g, x.kind, clock, tries == 1)
			reopen()
		}
		s, err := g.Begin(ShiftOptions{Kind: Exam})
		if err != nil {
			t.Fatal(err)
		}
		follow(t, s, s.Length)
		r, err := g.End()
		if err != nil {
			t.Fatal(err)
		}
		if r.Passed == nil || !*r.Passed {
			t.Fatalf("%s: %v", x.q, r.Notes)
		}
		if _, ok := g.Profile.Held[x.q]; !ok {
			t.Fatalf("the check gave no %s", x.q)
		}
		reopen()
	}

	// Coming back after a week: the world went on for a day, and nothing
	// was held against the player.
	before := *g.Profile
	*clock = clock.Add(7 * 24 * time.Hour)
	h, err := Open(g.Env, g.St, "a")
	if err != nil {
		t.Fatal(err)
	}
	g = h
	if g.Away == nil || !g.Away.Capped {
		t.Errorf("away: %+v", g.Away)
	}
	if len(g.Profile.Training) != len(before.Training) || len(g.Profile.Held) != len(before.Held) {
		t.Error("being away had consequences")
	}
	work(t, g, "ground", clock, false)

	// What people say afterwards rests on the records.
	d, err := g.Tell("progress", "")
	if err != nil || !strings.Contains(d.Text, "shifts") {
		t.Errorf("%+v %v", d, err)
	}
	if a, err := g.Tell("question", "How much separation does a small aircraft need behind a heavy for wake turbulence?"); err != nil || len(a.Rules) == 0 {
		t.Errorf("%+v %v", a, err)
	}
	if a, _ := g.Tell("question", "Where is the best pizza?"); len(a.Rules) > 0 || !strings.Contains(a.Text, "don't know") {
		t.Errorf("made up: %+v", a)
	}
	for _, it := range g.World.Bulletin {
		if len(it.Sources) == 0 || !it.Simulated {
			t.Errorf("%s has no source", it.ID)
		}
	}
	t.Logf("%d shifts, %.1f hours, holds %d, %d messages, %d news, world at %s", len(g.Profile.Shifts), g.Profile.Hours(), len(g.Profile.Held),
		len(g.Profile.Inbox), len(g.World.Bulletin), g.World.Now.Format("Jan 2 15:04"))
}

// work takes a shift that the facility offers, with a briefing and something
// unexpected in the middle, and checks what is left of it.
func work(t *testing.T, g *Game, kind string, clock *time.Time, surprise bool) {
	t.Helper()
	var at time.Time
	pos := g.Env.Facility.PositionOf(kind).ID
	if i := slices.IndexFunc(g.Offers(), func(o career.Offer) bool { return o.Kind == kind }); i >= 0 {
		at = g.Offers()[i].From
	}
	s, err := g.Begin(ShiftOptions{Positions: []string{pos}, Relief: true, At: at, Length: 50 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	s.Run(2 * time.Minute)
	id, items, err := s.TakeOver(pos)
	if err != nil {
		t.Fatal(err)
	}
	for i := range items {
		if _, err := s.Act(engine.Input{Kind: engine.DoAck, ID: id, Item: i}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Act(engine.Input{Kind: engine.DoFinishRelief, ID: id}); err != nil {
		t.Fatal(err)
	}
	follow(t, s, 12*time.Minute)
	if surprise {
		if _, err := s.Do(engine.Input{Who: "facility", Role: policy.RoleSupervisor, Kind: engine.DoClose, To: "2/20", Text: "debris"}); err != nil {
			t.Fatal(err)
		}
		follow(t, s, 10*time.Minute)
		if _, err := s.Do(engine.Input{Who: "facility", Role: policy.RoleSupervisor, Kind: engine.DoReopen, To: "2/20"}); err != nil {
			t.Fatal(err)
		}
		// The program is closed and opened in the middle of it.
		digest := s.Digest()
		if err := g.Store(); err != nil {
			t.Fatal(err)
		}
		*clock = clock.Add(time.Hour)
		h, err := Open(g.Env, g.St, "a")
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Resume(); err != nil {
			t.Fatal(err)
		}
		*g, s = *h, h.Shift
		if s.Digest() != digest {
			t.Fatal("the shift is not where it was left")
		}
	}
	follow(t, s, s.Length-s.Elapsed())
	ended := s.Now()
	r, err := g.End()
	if err != nil {
		t.Fatal(err)
	}
	if r.Report.Score < 75 || r.Report.Major > 0 {
		t.Errorf("%s: %s", r.Setup.ID, r.Report.Text())
	}
	last := g.Profile.Shifts[len(g.Profile.Shifts)-1]
	if last.Session != r.Setup.ID || last.Score != r.Report.Score || !slices.Contains(last.Kinds, kind) {
		t.Errorf("the career has %+v of %s", last, r.Setup.ID)
	}
	if g.World.Now.Before(ended.Add(-10 * time.Minute)) {
		t.Errorf("the world is at %s, the shift ended at %s", g.World.Now, ended)
	}
	flown := map[string]bool{}
	for _, e := range g.World.Log.All() {
		if e.Type == "leg.out" && e.Data["session"] == "true" {
			flown[e.Entity] = true
		}
	}
	if len(flown) == 0 {
		t.Error("no flight of the shift is in the world")
	}
	for id := range flown {
		if l := g.World.Legs[id]; l != nil && l.Status == world.Scheduled {
			t.Errorf("%s has left and is still scheduled", id)
		}
	}
	d, err := g.Debrief(r.Setup.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Player.Verify(r.Digest); err != nil {
		t.Error(err)
	}
	if x, err := g.Tell("debrief", r.Setup.ID); err != nil || !strings.Contains(x.Text, r.Setup.ID) {
		t.Errorf("%+v %v", x, err)
	}
	if err := g.World.Check(); err != nil {
		t.Error(err)
	}
}
