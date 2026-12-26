package game

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
)

// follows is a student who presses Next, and who does what is asked for when
// it is their turn: with the words that are in the box. The clock goes as the
// lesson wants it. It stops when done says so.
func follows(t testing.TB, g *Game, limit time.Duration, done func() bool) {
	t.Helper()
	l, runs, tried := g.Lesson, false, time.Time{}
	end := g.Shift.Now().Add(limit)
	for i := 0; i < 60000 && !done(); i++ {
		if p := l.Paused(); p != nil {
			runs = !*p
		}
		s := g.Shift
		if s.Now().After(end) {
			return
		}
		switch w := l.walk; {
		case w == nil && (l.Walk != nil || l.Mode == academy.Classroom):
			l.Forward()
			continue
		case w == nil:
		case w.state == holds:
			if runs {
				t.Fatalf("the clock runs while %q is explained", w.steps[w.at].name)
			}
			l.Forward()
			continue
		case w.state == yields && (!runs || s.Now().Sub(tried) > 45*time.Second):
			in := w.in
			if in.Kind == engine.DoInstruct {
				in = engine.Input{Kind: engine.DoSay, Text: in.Text, From: s.Positions[0]}
			}
			if in.Kind == engine.DoAmend && w.steps[w.at].name == "Change the field" {
				l.Drafted(in.Callsign, in.To, in.Text)
				continue
			}
			if l.Blocked() != nil {
				t.Fatal("it is the student's turn, but", l.Blocked())
			}
			tried = s.Now()
			if _, err := s.Act(in); err != nil {
				t.Logf("%s %s: %v", in.Kind, in.Text, err)
			}
			if !runs {
				l.Watch()
				continue
			}
		}
		if !runs {
			t.Fatalf("the clock stands and nobody can do anything: %+v", l.Walk)
		}
		s.Step()
		l.Tick()
	}
}

// TestTeachesTheChange follows a plan with an old procedure from the mistake
// to the readback: where to click, how it is entered, and that the pilot is
// told. After that the student does it.
func TestTeachesTheChange(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	g.Academy.Held = append(g.Academy.Held, academy.Held{Award: "sim-obs"})
	l := teach(t, g, "del-plan", academy.Demonstration)
	if l.Control != "instructor" || l.Blocked() == nil {
		t.Fatal("the instructor has no controls")
	}
	was := g.Shift.Now()
	if l.Tick(); l.walk != nil || !g.Shift.Now().Equal(was) {
		t.Error("it goes on before the student has pressed Next")
	}
	follows(t, g, 14*time.Minute, func() bool { return l.shown("amend") >= 2 && l.shown("clear") >= 3 })
	all := lines(l, 200)
	t.Log(all)
	for _, want := range []string{"Click on the field Departure", "In the list, choose SHPRD4", "Write a few words about why", "Now press Amend", "Changes to the plan", "the pilot does not see your screen",
		"This clearance is how the pilot finds out", "hold the space bar", "It said SHPRD4 and not SHPRD3", "readback correct", "Your turn."} {
		if !strings.Contains(all, want) {
			t.Errorf("nothing was said like %q", want)
		}
	}
	mine, given := 0, 0
	for _, e := range g.Shift.Log.All() {
		if e.Type == "plan.amended" && e.Actor == player && e.Data["field"] == "sid" {
			mine++
		}
		if e.Type == "plan.delivered" && e.Actor == player {
			given++
			if e.Data["issues"] != "" {
				t.Error("cleared with a wrong plan", e.Data)
			}
		}
	}
	if mine < 2 || given < 3 {
		t.Errorf("%d procedures corrected and %d clearances given", mine, given)
	}
	l.Take()
	if l.Control != "student" || l.Blocked() != nil || l.Walk != nil {
		t.Error("the controls were not given back at once")
	}
	if p := l.Paused(); p == nil || *p {
		t.Error("the clock does not go on for the student")
	}
	if _, err := g.Conclude("done"); err != nil {
		t.Fatal(err)
	}
	if k := g.Academy.Skills["del-chart"]; k != nil && k.Shown > 0 {
		t.Error("what was shown was credited", k)
	}
}

// TestTeachesEverywhere works each demonstration, and has the student do what
// was shown.
func TestTeachesEverywhere(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	g, _ := start(t, policy.Sandbox)
	for _, c := range academy.The.Courses {
		if c.Rating != "" {
			g.Academy.Held = append(g.Academy.Held, academy.Held{Award: c.Rating})
		}
	}
	for _, id := range []string{"gnd-taxi", "twr-departures", "dep-basics", "app-final", "ctr-boundary"} {
		l := teach(t, g, id, academy.Demonstration)
		follows(t, g, 14*time.Minute, func() bool { return false })
		t.Logf("%s: %v\n%s", id, l.learned, lines(l, 400))
		n, twice := 0, 0
		for _, k := range l.learned {
			if n++; k > 1 {
				twice++
			}
		}
		if n < 3 || twice < 2 {
			t.Errorf("%s: %v", id, l.learned)
		}
		g.Conclude("done")
	}
}

// TestTeachMe is guided practice: the student asks to be taken through a task,
// asks to be shown it instead, and has the controls afterwards.
func TestTeachMe(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	g.Academy.Held = append(g.Academy.Held, academy.Held{Award: "sim-obs"})
	l := teach(t, g, "del-chart", academy.Guided)
	for g.Shift.Advise(player) == nil {
		g.Shift.Step()
		l.Tick()
	}
	if err := l.Guide(); err != nil || l.walk == nil || !l.walk.yours || l.Blocked() != nil {
		t.Fatal(err, l.walk)
	}
	if err := l.Give(); err != nil || l.walk == nil || l.walk.yours || l.Blocked() == nil {
		t.Fatal(err, l.walk)
	}
	follows(t, g, 5*time.Minute, func() bool { return l.walk == nil })
	if l.Control != "student" || l.Blocked() != nil || len(l.Spans) == 0 {
		t.Error("control", l.Control, "helped", l.Spans)
	}
}

func TestAsSaid(t *testing.T) {
	for in, want := range map[string]string{
		"United 6000, climb and maintain 6000, expect 25000 one zero minutes after departure, squawk 4600": "United 6000, climb and maintain 6,000, expect flight level 250 one zero minutes after departure, squawk 4600",
		"Delta 12, runway 5L, cleared for takeoff":                                                         "Delta 12, runway 5L, cleared for takeoff",
	} {
		if got := asSaid(in); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// A beginner needs a minute before talking. The task stays, whatever else comes
// up, and the answer is looked at afterwards.
func TestWaitsForASlowStudent(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	g.Academy.Held = append(g.Academy.Held, academy.Held{Award: "sim-obs"})
	l := teach(t, g, "del-plan", academy.Demonstration)
	turn := func() bool {
		w := l.walk
		return w != nil && w.yours && w.state == yields && w.steps[w.at].name == "Say it" && w.task == "clear"
	}
	for range 3 {
		follows(t, g, 14*time.Minute, turn)
		if !turn() {
			t.Fatal("no clearance to give")
		}
		w := l.walk
		for range 100 {
			g.Shift.Step()
			l.Tick()
		}
		if l.walk != w || !turn() {
			t.Fatalf("it was taken away: %+v", l.Walk)
		}
		if _, err := g.Shift.Act(w.in); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 90 && l.walk == w && w.state != holds; i++ {
			g.Shift.Step()
			l.Tick()
		}
		if l.walk != w || w.steps[w.at].name != "Check the answer" {
			t.Fatalf("the answer is not looked at: %+v", l.Walk)
		}
		l.Forward()
	}
	if len(l.Did) == 0 {
		t.Error("what the instructor changed is not known")
	}
	for _, d := range l.Did {
		t.Log("the instructor changed ", d)
	}
}
