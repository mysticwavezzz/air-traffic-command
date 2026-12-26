package game

import (
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
)

// alone has the student work an exercise by a way of their own: instead looks
// at what would be suggested and says what they do.
func alone(t *testing.T, id string, d time.Duration, instead func(s *Shift, in *engine.Input) *engine.Input) (*Game, *Done) {
	t.Helper()
	g, _ := start(t, policy.Sandbox)
	for _, c := range academy.The.Courses {
		if c.Rating != "" {
			g.Academy.Held = append(g.Academy.Held, academy.Held{Award: c.Rating})
		}
	}
	m := &academy.The.Modules[slices.IndexFunc(academy.The.Modules, func(m academy.Module) bool { return m.Exercise == id })]
	teach(t, g, m.ID, academy.Independent)
	next := time.Time{}
	for range int(d / time.Second) {
		s := g.Shift
		if !s.Now().Before(next) {
			if in := s.Advise(s.Player); in != nil {
				if in = instead(s, in); in != nil {
					if _, err := s.Act(*in); err != nil {
						t.Logf("%s %s %s: %v", in.Kind, in.Callsign, in.Text, err)
					}
				}
				next = s.Now().Add(4 * time.Second)
			}
		}
		s.Step()
		g.Lesson.Tick()
	}
	r, err := g.Conclude("done")
	if err != nil {
		t.Fatal(err)
	}
	j := r.Attempt.Judged
	t.Logf("%s: %s, %d points, %d aircraft, %v", id, j.Outcome, j.Score, j.Report.Aircraft, j.Deficient)
	for _, i := range j.Items {
		if i.Status != academy.Passed {
			t.Logf("  %s %s %s %s: %s", i.At.Format("15:04:05"), i.Callsign, i.Status, i.Competency, i.Text)
		}
	}
	return g, r
}

// Somebody who sends a clearance with a plan that is wrong does not pass, is
// told where, and gets the lesson about it next.
func TestWrongPlanCleared(t *testing.T) {
	g, d := alone(t, "del-charts", 30*time.Minute, func(s *Shift, in *engine.Input) *engine.Input {
		if in.Kind == engine.DoAmend {
			return &engine.Input{Kind: engine.DoDigital, Callsign: in.Callsign}
		}
		return in
	})
	j := d.Attempt.Judged
	if j.Outcome != academy.Unsatisfactory || len(j.Priorities) == 0 {
		t.Fatalf("%s with %v", j.Outcome, j.Priorities)
	}
	if !slices.ContainsFunc(j.Items, func(i academy.Item) bool {
		return i.Status == academy.StudentError && i.Callsign != "" && i.Rule != "" && len(i.Events) > 0
	}) {
		t.Error("no error with an aircraft, a rule and what it was seen from")
	}
	if s := g.Academy.Suggest(); s == nil || s.Module != j.Priorities[0].Module {
		t.Errorf("next is %+v and not the lesson about %+v", s, j.Priorities[0])
	}
}

// Two ways of bringing arrivals to one runway: by vectors as suggested, and
// slowed down first and turned later. Both pass.
func TestTwoSolutions(t *testing.T) {
	for name, way := range map[string]func() func(*Shift, *engine.Input) *engine.Input{
		"vectors": func() func(*Shift, *engine.Input) *engine.Input {
			return func(_ *Shift, in *engine.Input) *engine.Input { return in }
		},
		"speed": func() func(*Shift, *engine.Input) *engine.Input {
			slowed := map[string]bool{}
			return func(s *Shift, in *engine.Input) *engine.Input {
				f, ok := s.Air.Target(in.Callsign)
				if in.Kind == engine.DoInstruct && ok && f.Arriving && !slowed[in.Callsign] {
					slowed[in.Callsign] = true
					return &engine.Input{Kind: engine.DoSay, Callsign: in.Callsign, Text: engine.CallName(in.Callsign, f.Telephony) + ", reduce speed to one niner zero"}
				}
				return in
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, d := alone(t, "app-ex", 36*time.Minute, way())
			if j := d.Attempt.Judged; j.Outcome != academy.Satisfactory {
				t.Errorf("%s: %v", j.Outcome, j.Deficient)
			}
		})
	}
}

// A controller who lets a wrong readback go is told, and one whose words were
// not recognized is not blamed for them.
func TestWhoseMistake(t *testing.T) {
	unheard := 0
	_, d := alone(t, "del-first", 26*time.Minute, func(s *Shift, in *engine.Input) *engine.Input {
		if unheard < 3 && in.Callsign != "" {
			unheard++
			return &engine.Input{Kind: engine.DoSay, Text: "mumble mumble"}
		}
		return in
	})
	j := d.Attempt.Judged
	if j.Outcome != academy.Satisfactory {
		t.Errorf("blamed for what was not recognized: %s %v", j.Outcome, j.Deficient)
	}
}
