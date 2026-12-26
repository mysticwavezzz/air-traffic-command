package game

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/store"
)

func teach(t testing.TB, g *Game, module string, m academy.Mode) *Lesson {
	t.Helper()
	l, err := g.Teach(module, m)
	if err != nil {
		t.Fatal(module, m, err)
	}
	return l
}

// works plays by the suggestions for a time, as fast as they come.
func works(t testing.TB, g *Game, d time.Duration) {
	t.Helper()
	next := time.Time{}
	for range int(d / time.Second) {
		s := g.Shift
		if g.Lesson.Blocked() == nil && !s.Now().Before(next) {
			if in := s.Advise(s.Player); in != nil {
				if _, err := s.Act(*in); err != nil {
					t.Logf("%s %s %s: %v", in.Kind, in.Callsign, in.Text, err)
				}
				next = s.Now().Add(4 * time.Second)
			}
		}
		s.Step()
		g.Lesson.Tick()
	}
}

func lines(l *Lesson, n int) string {
	var b strings.Builder
	for _, x := range l.Lines[max(0, len(l.Lines)-n):] {
		b.WriteString("\n  " + x.At.Format("15:04:05 ") + x.Who + " " + x.Kind + ": " + x.Text)
	}
	return b.String()
}

// TestLessons gives every classroom lesson and looks at whether each picture
// that goes with it can be shown.
func TestLessons(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	for _, c := range academy.The.Courses { // everything is open
		if c.Rating != "" {
			g.Academy.Held = append(g.Academy.Held, academy.Held{Award: c.Rating})
		}
	}
	for _, m := range academy.The.Modules {
		if m.Unavailable != "" {
			if _, err := g.Teach(m.ID, academy.Classroom); err == nil {
				t.Error(m.ID, "is not available, but was given")
			}
			continue
		}
		l := teach(t, g, m.ID, academy.Classroom)
		for i := 0; !l.Next(l.world()); i++ {
			if l.Asked != "" {
				q := academy.The.Question(l.Asked)
				if ok, err := l.Answer(l.world(), q.Answer, ""); !ok || err != nil {
					t.Error(m.ID, q.ID, ok, err)
				}
			}
		}
		for _, x := range l.Lines {
			if x.Who == "system" && x.Kind == "note" {
				t.Errorf("%s: %s", m.ID, x.Text)
			}
		}
		if d, err := g.Conclude("done"); err != nil || g.Academy.Modules[m.ID].Taught.IsZero() {
			t.Fatal(m.ID, d, err)
		}
	}
}

// TestDemonstrationAndPractice has the instructor work clearance delivery,
// takes the controls back, goes wrong on purpose and rewinds.
func TestDemonstrationAndPractice(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	g.Academy.Held = append(g.Academy.Held, academy.Held{Award: "sim-obs"})
	l := teach(t, g, "del-chart", academy.Demonstration)
	if l.Control != "instructor" || l.Blocked() == nil {
		t.Fatal("the instructor has no controls")
	}
	works(t, g, 6*time.Minute)
	t.Log(lines(l, 40))
	n := 0
	for _, e := range g.Shift.Log.All() {
		if e.Type == "plan.amended" && e.Data["field"] == "sid" && e.Actor == player {
			n++
		}
	}
	if n == 0 {
		t.Error("the demonstration corrected no departure procedure")
	}
	l.Take()
	if l.Control != "student" || l.Blocked() != nil {
		t.Error("the controls were not given back at once")
	}
	d, err := g.Conclude("done")
	if err != nil {
		t.Fatal(err)
	}
	if k := g.Academy.Skills["del-chart"]; k != nil && k.Shown > 0 {
		t.Error("what the instructor did was credited", k)
	}
	t.Log(d.Text)

	// Guided: a mistake is spoken about, and it is not independent work.
	l = teach(t, g, "del-chart", academy.Guided)
	bad := ""
	for range 600 {
		g.Shift.Step()
		l.Tick()
		if bad = l.world().Flight("$bad"); bad != "" && g.Shift.Flight(bad).Request != "" {
			break
		}
	}
	if _, err := g.Shift.Act(engine.Input{Kind: engine.DoDigital, Callsign: bad}); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		g.Shift.Step()
		l.Tick()
	}
	t.Log(lines(l, 4))
	if last := l.Lines[len(l.Lines)-1]; last.Kind != "hint" || len(last.Cite) == 0 {
		t.Error("nothing was said about a wrong plan that was cleared", last)
	}
	if err := l.Hint(); err != nil {
		t.Error(err)
	}
	if err := l.Hint(); err != nil {
		t.Error(err)
	}
	t.Log(lines(l, 2))
	if d, err = g.Conclude("done"); err != nil {
		t.Fatal(err)
	}
	if !contains(d.Attempt.Judged.Items, academy.Assisted) && len(d.Attempt.Spans) == 0 {
		t.Error("help left no trace")
	}
}

func contains(is []academy.Item, s academy.Status) bool {
	for _, i := range is {
		if i.Status == s {
			return true
		}
	}
	return false
}

// TestExercises has every exercise worked by the suggestions, as somebody who
// makes no mistakes, and expects that this passes.
func TestExercises(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	g, _ := start(t, policy.Sandbox)
	for _, c := range academy.The.Courses {
		if c.Rating != "" {
			g.Academy.Held = append(g.Academy.Held, academy.Held{Award: c.Rating})
		}
	}
	for i := range academy.The.Exercises {
		x := &academy.The.Exercises[i]
		if x.Aircraft < 2 || only != "" && !strings.Contains(x.ID, only) {
			continue
		}
		m := &academy.The.Modules[slices.IndexFunc(academy.The.Modules, func(m academy.Module) bool { return m.Exercise != "" })]
		if _, err := g.meet(m, x, academy.Independent, "Devon Marsh", "", nil); err != nil {
			t.Fatal(x.ID, err)
		}
		works(t, g, time.Duration(x.Minutes)*time.Minute+time.Minute)
		d, err := g.Conclude("done")
		if err != nil {
			t.Fatal(x.ID, err)
		}
		j := d.Attempt.Judged
		t.Logf("%-18s %s %d points, %d aircraft %v", x.ID, j.Outcome, j.Score, j.Report.Aircraft, j.Deficient)
		if j.Outcome != academy.Satisfactory {
			for _, i := range j.Items {
				t.Logf("    %s %s %s %s: %s", i.At.Format("15:04:05"), i.Callsign, i.Status, i.Competency, i.Text)
			}
			t.Errorf("%s was not passed", x.ID)
		}
	}
}

var only = os.Getenv("ATC_EXERCISE")

func TestIndependent(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	g.Academy.Held = append(g.Academy.Held, academy.Held{Award: "sim-obs"})
	l := teach(t, g, "del-plan", academy.Independent)
	works(t, g, 11*time.Minute)
	if len(l.Points) < 3 || len(l.Spans) > 0 {
		t.Fatalf("%d checkpoints, helped %v", len(l.Points), l.Spans)
	}
	before := len(g.Shift.Inputs)
	id := l.Attempt
	c := l.Points[1]
	n, err := g.Rewind(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n.Attempt == id || n.Parent != id || !g.Shift.Now().Equal(c.At) || len(g.Shift.Inputs) >= before {
		t.Errorf("rewound to %s with %d inputs of %d, attempt %s of %s", g.Shift.Now(), len(g.Shift.Inputs), before, n.Attempt, n.Parent)
	}
	if a := g.Academy.Attempts[0]; a.ID != id || a.Abandoned == "" {
		t.Error("the first attempt was not kept", a)
	}
	works(t, g, 21*time.Minute)
	d, err := g.Conclude("done")
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range d.Attempt.Judged.Items {
		t.Logf("%s %s: %s", i.Status, i.Competency, i.Text)
	}
	t.Log(d.Attempt.Judged.Outcome, d.Attempt.Judged.Deficient, d.Text)
	if p := g.Academy.Modules["del-plan"]; p.Independent != 0 {
		t.Error("a session that was rewound counts as a first try")
	}

	// Without a rewind it counts.
	teach(t, g, "del-plan", academy.Independent)
	works(t, g, 26*time.Minute)
	if d, err = g.Conclude("done"); err != nil || d.Attempt.Judged.Outcome != academy.Satisfactory || g.Academy.Modules["del-plan"].Independent != 1 {
		t.Fatal(d.Attempt.Judged.Outcome, d.Attempt.Judged.Deficient, err)
	}
	// The same log is judged the same.
	b, err := g.Debrief(d.Attempt.Session)
	if err != nil {
		t.Fatal(err)
	}
	j := academy.Judge(academy.The.Exercise("del-first"), b.Events, player, nil, true)
	if j.Outcome != d.Attempt.Judged.Outcome || j.Score != d.Attempt.Judged.Score || len(j.Items) != len(d.Attempt.Judged.Items) {
		t.Error("judged differently the second time")
	}
}

// TestExamsKeepQuiet tries every kind of help in an examination.
func TestExamsKeepQuiet(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	if _, err := g.Paper("s1-written"); err == nil {
		t.Error("the S1 examination was open to an observer")
	}
	if _, err := g.Check("s1", "s1-del-check"); err == nil {
		t.Error("the S1 check was open to an observer")
	}
	pass(t, g, "obs")
	if !g.Academy.Holds("sim-obs") || len(g.Profile.Held) != 0 {
		t.Error("the basic examination opens training and gives no position", g.Profile.Held)
	}
	complete(g, "s1")
	written(t, g, "s1-written", true)
	l, err := g.Check("s1", "s1-del-check")
	if err != nil {
		t.Fatal(err)
	}
	if l.With == academy.Teacher("s1") {
		t.Error("the teacher examines")
	}
	w := l.world()
	for n := range academy.Tools {
		if r := l.Do(w, academy.Call{SessionID: l.ID, Tool: n, Actor: "model", RequestID: n}); r.Status != "refused" {
			t.Error(n, "worked in an examination:", r)
		}
	}
	if !errors.Is(l.Hint(), academy.ErrExam) || !errors.Is(l.Give(), academy.ErrExam) || !errors.Is(l.Replies(w, "help", "x", "model"), academy.ErrExam) || l.Coach(w, "x") || !errors.Is(g.Keep("note", true), academy.ErrExam) {
		t.Error("there was help")
	}
	if _, err := g.Rewind("C1"); !errors.Is(err, academy.ErrExam) {
		t.Error("an examination was rewound")
	}
	works(t, g, 41*time.Minute)
	d, err := g.Conclude("done")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(d.Text, d.Attempt.Judged.Score, d.Attempt.Judged.Deficient)
	if d.Sitting == nil || !d.Sitting.Passed || len(d.Awards) > 0 {
		t.Errorf("%+v %v", d.Sitting, d.Awards)
	}
}

// complete marks the modules of a course as done, for tests of what follows.
func complete(g *Game, course string) {
	for _, m := range academy.The.Of(course) {
		*g.Academy.Progress(m.ID) = academy.Progress{Taught: g.World.Now, Quiz: 100, Independent: 1}
	}
}

func written(t testing.TB, g *Game, id string, well bool) *Done {
	t.Helper()
	l, err := g.Paper(id)
	if err != nil {
		t.Fatal(err)
	}
	_, qs, _ := l.Papers()
	var as []int
	for i, q := range qs {
		if well || i%2 == 0 {
			as = append(as, q.Answer)
		} else {
			as = append(as, (q.Answer+1)%len(q.Options))
		}
	}
	d, err := g.HandIn(as)
	if err != nil || d.Sitting.Passed != well {
		t.Fatal(id, d, err)
	}
	return d
}

func pass(t testing.TB, g *Game, course string) {
	t.Helper()
	complete(g, course)
	c := academy.The.Course(course)
	written(t, g, c.Written, false)
	written(t, g, c.Written, true)
	if c.Oral != "" {
		l, err := g.Paper(c.Oral)
		if err != nil {
			t.Fatal(err)
		}
		_, qs, _ := l.Papers()
		for _, q := range qs {
			var ws []string
			for _, a := range q.Accept {
				ws = append(ws, a[0])
			}
			if _, err := g.Says(strings.Join(ws, " ")); err != nil {
				t.Fatal(err)
			}
		}
	}
}

var _ = engine.DoSay

// TestLadder goes from observer to center controller by the examinations, and
// looks at what each step opens.
func TestLadder(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	opens := map[string]string{"s1": "ground", "s2": "tower", "s3": "approach", "c1": "center"}
	for _, id := range []string{"obs", "s1", "s2", "s3", "c1"} {
		c := academy.The.Course(id)
		if k := opens[id]; k != "" && g.Profile.May(k, g.World.Now).OK {
			t.Errorf("%s was open before %s", k, id)
		}
		if _, err := g.Teach(academy.The.Of(id)[0].ID, academy.Classroom); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Conclude("done"); err != nil {
			t.Fatal(err)
		}
		pass(t, g, id)
		for _, x := range c.Skills {
			if g.Academy.Holds(c.Rating) {
				t.Errorf("%s was given before %s", c.Rating, x)
			}
			if _, err := g.Check(id, x); err != nil {
				t.Fatal(err)
			}
			works(t, g, time.Duration(academy.The.Exercise(x).Minutes)*time.Minute+time.Minute)
			d, err := g.Conclude("done")
			if err != nil || !d.Sitting.Passed {
				t.Fatal(x, d.Text, err)
			}
			t.Log(x, d.Awards)
		}
		if !g.Academy.Holds(c.Rating) {
			t.Fatal("no", c.Rating, g.Academy.Course(id).Missing)
		}
		if k := opens[id]; k != "" && !g.Profile.May(k, g.World.Now).OK {
			t.Errorf("%s is not open after %s", k, id)
		}
	}
	if s := g.Academy.Course("c1"); s.Status != "qualified" {
		t.Error(s.Status)
	}
	// It is all there after the program was closed.
	n, err := Open(g.Env, g.St, g.Save.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Academy.Held) != 5 || len(n.Academy.Attempts) != len(g.Academy.Attempts) || !n.Profile.May("center", n.World.Now).OK {
		t.Error("the record was not kept", n.Academy.Held)
	}
	if n.Academy.Forget("everything", "") != nil || len(n.Academy.Held) != 0 {
		t.Error("the record cannot be deleted")
	}
}

// TestLessonIsKept closes the program in the middle of a session.
func TestLessonIsKept(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	g.Academy.Held = append(g.Academy.Held, academy.Held{Award: "sim-obs"})
	l := teach(t, g, "del-plan", academy.Guided)
	works(t, g, 4*time.Minute)
	if _, err := l.Draw(l.world(), academy.Mark{Layer: "chart", Shape: "stroke", Chart: "OXFRD5", Points: []float64{0.1, 0.1, 0.2, 0.2}}); err != nil {
		t.Fatal(err)
	}
	if err := g.Keep("read the exit first", true); err != nil {
		t.Fatal(err)
	}
	n, err := Open(g.Env, g.St, g.Save.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Resume(); err != nil {
		t.Fatal(err)
	}
	if n.Lesson == nil || n.Lesson.Attempt != l.Attempt || len(n.Lesson.Marks) != 1 || len(n.Academy.Notes) != 1 || len(n.Academy.Notes[0].Drawn) != 1 {
		t.Fatal("the session was not kept", n.Lesson)
	}
	works(t, n, 2*time.Minute)
	if _, err := n.Conclude("done"); err != nil {
		t.Fatal(err)
	}
}

// TestTransfer opens a save from before there was an academy.
func TestTransfer(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	g.Profile.Academy = false
	g.Profile.Held["v-ground"], g.Profile.Held["v-tower"] = g.World.Now, g.World.Now
	if err := g.St.Write(g.Save.ID, store.Batch{App: App, Docs: []store.Doc{{Kind: "profile", Value: g.Profile}}}); err != nil {
		t.Fatal(err)
	}
	n, err := Open(g.Env, g.St, g.Save.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !n.Academy.Holds("sim-obs") || !n.Academy.Holds("sim-s1") || !n.Academy.Holds("sim-s2") || n.Academy.Holds("sim-s3") || !n.Profile.May("tower", n.World.Now).OK {
		t.Error("what was held did not come along", n.Academy.Held)
	}
	if !strings.Contains(n.Academy.Held[0].How, "transferred") {
		t.Error(n.Academy.Held[0].How)
	}
}

func TestSolo(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	if g.Endorse("tower") == nil {
		t.Error("an endorsement without a session")
	}
	for range 3 {
		g.Academy.Attempts = append(g.Academy.Attempts, academy.Attempt{Exercise: "twr-dep-ex", Mode: academy.Independent, At: g.World.Now, Judged: &academy.Judged{Outcome: academy.Satisfactory}})
	}
	if err := g.Endorse("tower"); err != nil {
		t.Fatal(err)
	}
	if a := g.Profile.May("tower", g.World.Now); !a.OK || !a.Training {
		t.Error(a)
	}
	if g.Profile.May("tower", g.World.Now.AddDate(0, 0, 31)).OK {
		t.Error("it does not run out")
	}
	if g.Endorse("tower") == nil {
		t.Error("extended without another session")
	}
	if g.Endorse("approach") == nil {
		t.Error("two at once")
	}
}
