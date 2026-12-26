package game

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/review"
	"github.com/mmp/vice/atc/store"
)

// Lesson is a session with an instructor that is going on, with the shift that
// it takes place in unless it is only talk.
type Lesson struct {
	*academy.Session

	g        *Game
	paper    []*academy.Question // of a written or oral examination
	exam     *academy.Paper
	given    []bool
	next     int
	seen     uint64    // the last event that coaching has looked at
	quiet    time.Time // coaching says nothing before
	acts     time.Time // when the demonstration does what was announced
	plan     *engine.Input
	nextDemo time.Time
	hinted   map[string]time.Time
	pause    *bool // what the instructor asked of the clock
}

// lessonDoc is how one is saved.
type lessonDoc struct {
	Session *academy.Session `json:"session,omitempty"`
	Exam    string           `json:"exam,omitempty"`
	Given   []bool           `json:"given,omitempty"`
}

var (
	errLesson = errors.New("a session with an instructor is going on")
	errNone   = errors.New("no session is going on")
)

// Paused returns what the instructor wants of the clock since the last time,
// or nil.
func (l *Lesson) Paused() *bool { p := l.pause; l.pause = nil; return p }

// Now is the simulated time.
func (l *Lesson) Now() time.Time {
	if l.g.Shift != nil {
		return l.g.Shift.Now()
	}
	return l.g.World.Now
}

// Teach begins a session at a module.
func (g *Game) Teach(module string, mode academy.Mode) (*Lesson, error) {
	m := academy.The.Module(module)
	switch {
	case m == nil:
		return nil, fmt.Errorf("no module %q", module)
	case !mode.Valid() || mode == academy.Exam:
		return nil, fmt.Errorf("a module is not taught in mode %q", mode)
	case g.Lesson != nil:
		return nil, errLesson
	case g.Shift != nil:
		return nil, ErrBusy
	case g.pending != nil:
		return nil, ErrPending
	}
	if err := g.Academy.MayTake(m, mode); err != nil {
		return nil, err
	}
	id := m.Exercise
	if mode == academy.Demonstration || mode == academy.Classroom && m.Demo != "" {
		id = m.Demo
	}
	x := academy.The.Exercise(id)
	if mode == academy.Classroom && m.Facility == "" {
		x = nil
	}
	return g.meet(m, x, mode, academy.Teacher(m.Course), "", nil)
}

// Check begins the practical part of an examination.
func (g *Game) Check(course, exercise string) (*Lesson, error) {
	switch {
	case g.Lesson != nil:
		return nil, errLesson
	case g.Shift != nil:
		return nil, ErrBusy
	case g.pending != nil:
		return nil, ErrPending
	}
	if err := g.Academy.MayCheck(course, exercise); err != nil {
		return nil, err
	}
	ms := academy.The.Of(course)
	return g.meet(ms[len(ms)-1], academy.The.Exercise(exercise), academy.Exam, g.Academy.Examiner(course), "", nil)
}

func recipe(x *academy.Exercise) (*Scenario, error) {
	at, err := time.Parse(time.RFC3339, x.Start)
	if err != nil {
		return nil, err
	}
	s := &Scenario{ID: "academy-" + x.ID, Title: x.Title, Kind: x.Kind, Also: x.Also, Facility: x.Facility, Start: at, Minutes: x.Minutes, Rate: x.Rate, Errors: x.Errors, Calm: x.Calm, Quiet: x.Quiet, Only: x.Only, Flow: x.Flow, Plans: x.Plans}
	for _, e := range x.Events {
		s.Events = append(s.Events, Happens{After: e.After, Kind: e.Kind, What: e.What, Text: e.Text})
	}
	return s, nil
}

// ready is for how long a lesson lets the traffic build up unseen before it
// begins to talk about it.
const ready = 6 * time.Minute

func (g *Game) meet(m *academy.Module, x *academy.Exercise, mode academy.Mode, with, parent string, s *Shift) (*Lesson, error) {
	attempt := fmt.Sprintf("T%04d", g.Academy.Next)
	id := attempt
	if x != nil && s == nil {
		r, err := recipe(x)
		if err != nil {
			return nil, err
		}
		kind := Practice
		if mode == academy.Exam {
			kind = Exam
		}
		if s, err = g.Begin(ShiftOptions{Kind: kind, Recipe: r, Academy: attempt}); err != nil {
			return nil, err
		}
		// With somebody at every other position, there is something to see.
		if mode == academy.Classroom {
			for range int(ready / time.Second) {
				s.Step()
				if s.Elapsed() > 90*time.Second && (&place{g: g, l: &Lesson{}}).Flight("$next") != "" && (len(x.Plans) == 0 || s.F.Local() == nil || (&place{g: g, l: &Lesson{}}).Flight("$bad") != "") {
					break
				}
			}
		}
	}
	if s != nil {
		id = s.ID
	}
	g.Academy.Next++
	l := &Lesson{Session: academy.Begin(id, attempt, m, x, mode, with, g.now()), g: g, hinted: map[string]time.Time{}}
	l.Parent = parent
	if i := slices.IndexFunc(g.Academy.Booked, func(a academy.Appointment) bool { return a.State == "booked" && a.Module == m.ID && a.Mode == mode }); i >= 0 {
		g.Academy.Booked[i].State = "done"
	}
	if s != nil {
		l.seen = s.Log.Next() - 1
	}
	g.Lesson = l
	switch mode {
	case academy.Classroom:
		l.stop(true)
		if p := g.Academy.Modules[m.ID]; p != nil && p.Seen > 0 && p.Seen < len(m.Steps) {
			l.Step = p.Seen
		}
		l.Next(l.world())
	case academy.Demonstration:
		l.Do(l.world(), academy.Call{SessionID: l.ID, Tool: "start_demo", Actor: "script"})
		l.Replies(l.world(), "", "I'll work the position now and tell you what I look at. Your controls are off. Take them back whenever you like. "+x.Brief, "script")
		l.nextDemo = l.Now().Add(20 * time.Second)
	case academy.Guided:
		l.Coach(l.world(), "You have the position. I'm next to you and I'll speak up when something can be better. "+x.Brief+" Ask me whenever you want.")
		l.Spans = nil // a greeting is no help
	case academy.Independent:
		l.Announce(l.world(), "It's yours. I'm watching and I'll say nothing unless you ask. If you do, this session counts as practice with help.")
	case academy.Exam:
		l.Announce(l.world(), "I'm "+with+", and I'll check you today. I won't help and I can't answer questions. "+x.Brief+" Good luck.")
	}
	l.checkpoint("The beginning")
	return l, g.Store()
}

func (g *Game) now() time.Time {
	if g.Shift != nil {
		return g.Shift.Now()
	}
	return g.World.Now
}

func (l *Lesson) world() *place { return &place{g: l.g, l: l} }

// Forward goes on with the lesson, Backward to the step before and Again gives
// the same one once more.
func (l *Lesson) Forward()  { l.Next(l.world()) }
func (l *Lesson) Backward() { l.Back(l.world()) }
func (l *Lesson) Again()    { l.Repeat(l.world()) }

// Reply answers a question with one of its options.
func (l *Lesson) Reply(option int) error {
	_, err := l.Answer(l.world(), option, "")
	return err
}

// Sketch is something that the student draws.
func (l *Lesson) Sketch(m academy.Mark) error {
	_, err := l.Draw(l.world(), m)
	return err
}

func (l *Lesson) stop(yes bool) { l.pause = &yes }

func (l *Lesson) checkpoint(title string) {
	if s := l.g.Shift; s != nil && l.Mode != academy.Exam {
		l.Checkpoint(l.world(), title, s.Metrics().Ticks, len(s.Inputs), s.Digest())
	}
}

// Tick is called after each second of the shift, for what the instructor does
// by themselves.
func (l *Lesson) Tick() {
	s := l.g.Shift
	if s == nil || l.Ended != "" {
		return
	}
	now := s.Now()
	if n := len(l.Points); l.Mode != academy.Exam && l.Mode != academy.Classroom && n > 0 && n < 40 && now.Sub(l.Points[n-1].At) >= 5*time.Minute {
		l.checkpoint(fmt.Sprintf("After %d minutes", int(s.Elapsed().Minutes())))
	}
	switch {
	case l.Control == "instructor":
		l.demonstrate(now)
	case l.Mode == academy.Guided:
		l.coach(now)
	}
}

// demonstrate works the position, saying what is about to be done and why
// before doing it.
func (l *Lesson) demonstrate(now time.Time) {
	s := l.g.Shift
	switch {
	case l.plan != nil && !now.Before(l.acts):
		// The frequency may be busy now, or somebody else has done it.
		in := *l.plan
		switch x := s.Advise(s.Player); {
		case x == nil && now.Sub(l.acts) < 20*time.Second:
			return
		case x == nil || x.Kind != in.Kind || x.Callsign != in.Callsign:
			l.plan, l.nextDemo = nil, now
			return
		default:
			in = *x
		}
		l.plan, l.nextDemo = nil, now.Add(10*time.Second)
		if _, err := s.Act(in); err != nil {
			l.nextDemo = now.Add(2 * time.Second)
		}
	case l.plan == nil && !now.Before(l.nextDemo):
		in := s.Advise(s.Player)
		if in == nil {
			l.nextDemo = now.Add(3 * time.Second)
			return
		}
		text, rule := l.reason(in, true)
		l.plan, l.acts = in, now.Add(time.Duration(3+len(text)/16)*time.Second)
		if in.Callsign != "" {
			l.Do(l.world(), academy.Call{SessionID: l.ID, Actor: "script", Tool: "select_flight", Args: map[string]string{"callsign": in.Callsign}})
		}
		if in.Kind == engine.DoAmend {
			l.Do(l.world(), academy.Call{SessionID: l.ID, Actor: "script", Tool: "clear_annotations"})
			l.Do(l.world(), academy.Call{SessionID: l.ID, Actor: "script", Tool: "highlight_element", Args: map[string]string{"element": planElement(in.To), "label": "This changes"}})
		}
		l.Announce(l.world(), text, rule...)
	}
}

func planElement(field string) string {
	if e := map[string]string{"sid": "plan-sid", "route": "plan-route", "cruise": "plan-cruise", "initial": "plan-initial", "sq": "plan-code", "type": "plan-equip", "equip": "plan-equip", "rules": "plan-rules"}[field]; e != "" {
		return e
	}
	return "plan"
}

var fieldNames = map[string]string{"sid": "departure procedure", "route": "route", "cruise": "cruising altitude", "initial": "first altitude", "sq": "beacon code", "type": "aircraft type", "equip": "equipment", "rules": "flight rules", "to": "destination", "pattern": "stay in the pattern", "remarks": "remarks"}

// reason explains what an input is for. With said, it includes the words that
// are transmitted.
func (l *Lesson) reason(in *engine.Input, said bool) (text string, rules []string) {
	s := l.g.Shift
	f := s.Flight(in.Callsign)
	name := in.Callsign
	if f != nil {
		name = f.Said()
	}
	say := func(why string) string {
		if !said || in.Text == "" {
			return why
		}
		return strings.TrimSuffix(why, ".") + ". I say: " + in.Text
	}
	has := func(ws ...string) bool {
		return slices.ContainsFunc(ws, func(w string) bool { return strings.Contains(strings.ToLower(in.Text), w) })
	}
	switch in.Kind {
	case engine.DoAmend:
		to := in.Text
		if to == "auto" {
			to = "a free one"
		}
		why := in.Outcome
		if why == "to be right" {
			why = "that is what the crew asked for, or what the procedures want"
		}
		return fmt.Sprintf("Look at the %s of %s: %s. I change it to %s.", fieldNames[in.To], name, strings.TrimSuffix(why, "."), to), []string{"vzdc-rdu-clearance"}
	case engine.DoDigital:
		return "The plan of " + name + " is right, and it has a data link. I send its clearance as text.", []string{"vzdc-rdu-pdc"}
	case engine.DoAccept:
		return name + " is offered to us. There is room, so I take it.", []string{"handoff"}
	case engine.DoHandoff:
		return name + " leaves our airspace soon, and nothing of ours is near it. I offer it to the next controller.", []string{"handoff-first"}
	case engine.DoAnswer:
		return "The line rings. I answer it.", nil
	case engine.DoHangUp:
		return "I give them an answer: " + in.Text + ".", nil
	case engine.DoRing:
		return "I need the tower for this. I call: " + in.Text + ".", []string{"cross-explicit"}
	}
	switch {
	case has("negative"):
		return say("That readback was wrong. I give the part again"), []string{"readback"}
	case has("readback correct"):
		return say("I compared the readback with the strip, and it is right"), []string{"readback"}
	case has("maintain vfr"):
		return say(name + " flies by visual rules, so it gets a limit, a frequency and a code, and no route"), []string{"vzdc-rdu-vfr"}
	case has("cleared to land"):
		return say("The runway is free for " + name + ", or will be in time"), []string{"landing-clearance"}
	case has("cleared for takeoff"):
		return say("The runway is free, the final is far enough, and the one before has gone. " + name + " can go"), []string{"vzdc-rdu-tower"}
	case has("line up"):
		return say(name + " goes in a moment, and nobody is about to land"), []string{"luaw"}
	case has("go around"):
		return say("This will not work any more"), []string{"same-runway-arr"}
	case has("approach") && has("cleared"):
		return say(name + " is close to the final and at the right height. I clear it for the approach"), []string{"approach-clearance"}
	case has("cleared to"):
		return say("I have looked through the plan of " + name + ", and it is right. Limit, route, altitude, frequency, code"), []string{"ifr-clearance"}
	case has("hold short"):
		return say(name + " gets its way, and stops before the runway"), []string{"readback-hold-short"}
	case has("cross"):
		return say("The runway is free, and the tower agrees. " + name + " goes across"), []string{"cross-explicit"}
	case has("taxi"):
		return say(name + " is ready to taxi. It gets the runway and every taxiway by name"), []string{"taxi-route"}
	case has("push"):
		return say("Nobody comes along behind " + name), []string{"vzdc-rdu-ground"}
	case has("contact"):
		return say(name + " is finished with us, and the next controller expects it"), []string{"comm-transfer"}
	case has("knots", "speed"):
		return say("The space is getting small. Speed first"), []string{"speed-control"}
	case has("turn", "heading"):
		return say(name + " needs another direction for the space or the final"), []string{"vectoring"}
	case has("climb"):
		return say("Nothing is above " + name), []string{"radar-separation"}
	case has("descend"):
		return say("Nothing is below " + name), []string{"radar-separation"}
	}
	return say("Next is " + name), nil
}

// coach speaks up in guided practice: after a mistake, and when somebody has
// waited for long. It does not talk all the time.
func (l *Lesson) coach(now time.Time) {
	s := l.g.Shift
	es := s.Log.Since(l.seen)
	l.seen = s.Log.Next() - 1
	for _, e := range es {
		if e.Type != "rule.finding" || e.Actor != s.Player || e.Data["ungraded"] != "" || e.Data["severity"] == policy.Info.String() {
			continue
		}
		major := e.Data["severity"] == policy.Major.String()
		if !major && (now.Before(l.quiet) || now.Sub(l.hinted[e.Data["rule"]]) < 5*time.Minute) {
			continue
		}
		text := upper(e.Data["text"]) + "."
		if r := policy.ByID(e.Data["rule"]); r != nil {
			text += " " + first(r.Summary)
		}
		l.quiet, l.hinted[e.Data["rule"]] = now.Add(25*time.Second), now
		l.Coach(l.world(), text, e.Data["rule"])
		return
	}
	if now.Before(l.quiet) || now.Second()%10 != 0 {
		return
	}
	for _, f := range s.Flights() {
		if f.Request == "" || f.CalledAt.IsZero() || now.Sub(f.CalledAt) < 50*time.Second || f.Told().After(f.CalledAt) || s.Board.Staff(s.Board.Owners[f.Callsign]) != s.Player || now.Sub(l.hinted[f.Callsign]) < 4*time.Minute {
			continue
		}
		l.quiet, l.hinted[f.Callsign] = now.Add(30*time.Second), now
		l.Coach(l.world(), fmt.Sprintf("%s has waited for a while. If you can't deal with it yet, say stand by.", f.Said()), "duty-priority")
		return
	}
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// first is the first sentence of a text.
func first(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
}

// Hint is what the student gets who asks what to do: first where to look, and
// if they ask again, what to say.
func (l *Lesson) Hint() error {
	if l.Mode == academy.Exam {
		return academy.ErrExam
	}
	s := l.g.Shift
	if s == nil || l.Mode == academy.Classroom {
		l.Repeat(l.world())
		return nil
	}
	in := s.Advise(s.Player)
	if in == nil {
		return l.Help(l.world(), "Nothing needs you right now. Use the time to look around: who will call next, and what will you say?")
	}
	key := "hint " + in.Kind + in.Callsign
	text, rules := l.reason(in, false)
	if now := s.Now(); now.Sub(l.hinted[key]) > 2*time.Minute {
		l.hinted[key] = now
		if in.Kind == engine.DoAmend {
			text = fmt.Sprintf("Compare the %s of %s with the rest of its plan, and with the chart.", fieldNames[in.To], in.Callsign)
		}
		return l.Help(l.world(), text, rules...)
	}
	delete(l.hinted, key)
	if in.Text != "" && in.Kind != engine.DoAmend {
		text = "You could say: " + in.Text
	}
	return l.Help(l.world(), text, rules...)
}

// Take is the student taking the controls back in a demonstration.
func (l *Lesson) Take() {
	l.plan = nil
	l.Reclaim(l.world())
	if l.Mode == academy.Demonstration {
		l.Mode = academy.Guided // from here on they do it, with somebody beside them
		l.Revision++
	}
}

// Give is the student asking the instructor to show it.
func (l *Lesson) Give() error {
	if l.Mode == academy.Exam {
		return academy.ErrExam
	}
	if l.g.Shift == nil || l.Mode == academy.Classroom {
		return errors.New("there is nothing to work here")
	}
	if l.Mode == academy.Independent {
		l.Mode = academy.Guided
	}
	r := l.Do(l.world(), academy.Call{SessionID: l.ID, Actor: "script", Tool: "start_demo"})
	if r.Status != "success" {
		return errors.New(r.Reason)
	}
	l.plan, l.nextDemo = nil, l.Now().Add(2*time.Second)
	return nil
}

// Blocked says why the student cannot do anything at the position now, or nil.
func (l *Lesson) Blocked() error {
	switch {
	case l == nil:
		return nil
	case l.Control == "instructor":
		return fmt.Errorf("%s has the controls; take them back first", l.With)
	case l.Mode == academy.Classroom:
		return errors.New("this is the classroom; the position is worked in practice")
	}
	return nil
}

// Rewind goes back to a checkpoint. What was done since stays in the records
// as an attempt of its own, and the session goes on as a new one.
func (g *Game) Rewind(checkpoint string) (*Lesson, error) {
	l, s := g.Lesson, g.Shift
	if l == nil || s == nil {
		return nil, errNone
	}
	if l.Mode == academy.Exam {
		return nil, academy.ErrExam
	}
	i := slices.IndexFunc(l.Points, func(c academy.Checkpoint) bool { return c.ID == checkpoint })
	if i < 0 {
		return nil, fmt.Errorf("no checkpoint %q", checkpoint)
	}
	c := l.Points[i]
	u := s.Setup
	in := slices.Clone(s.Inputs[:c.Inputs])
	if in == nil {
		in = []engine.Input{}
	}
	n, err := u.begin(g.Env, nil, in, c.Ticks)
	if err != nil {
		return nil, err
	}
	if n.Digest() != c.Digest {
		return nil, errors.New("the way back to that moment did not come out the same; the session goes on as it is")
	}
	if err := g.file(s); err != nil {
		return nil, err
	}
	old := *l.Session
	g.Academy.Finish(academy.Attempt{ID: old.Attempt, Module: old.Module, Exercise: old.Exercise, Mode: old.Mode, Session: s.ID, Parent: old.Parent, At: old.Began, Minutes: int(s.Elapsed().Minutes()), With: old.With,
		Spans: slices.Clone(old.Spans), Abandoned: "rewound to: " + c.Title}, g.World.Now)
	g.Settings.Sessions++
	n.Setup.ID = fmt.Sprintf("S%04d", g.Settings.Sessions)
	n.Setup.Academy = fmt.Sprintf("T%04d", g.Academy.Next)
	g.Shift = n
	m := academy.The.Module(old.Module)
	w := &Lesson{Session: academy.Begin(n.ID, n.Setup.Academy, m, academy.The.Exercise(old.Exercise), old.Mode, old.With, old.Began), g: g, hinted: map[string]time.Time{}, seen: n.Log.Next() - 1}
	g.Academy.Next++
	w.Parent, w.Step, w.Marks, w.Desk = old.Attempt, c.Step, slices.Clone(c.Marks), c.Desk
	w.Points, w.Revision = slices.Clone(l.Points[:i+1]), old.Revision+1
	for _, x := range old.Spans {
		if !x.From.After(c.At) {
			x.To = minTime(x.To, c.At)
			w.Spans = append(w.Spans, x)
		}
	}
	w.Spans = append(w.Spans, academy.Span{From: c.At, To: c.At, What: "rewound"}) // a second try is not a first one
	g.Lesson = w
	w.Announce(w.world(), "We are back at "+strings.ToLower(c.Title)+". Try it another way. What you did before is kept in your history.")
	return w, g.Store()
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// file keeps a session of the academy for its replay.
func (g *Game) file(s *Shift) error {
	events := s.Log.All()
	r := &Record{Setup: s.Setup, Inputs: s.Inputs, Ticks: s.Metrics().Ticks, Digest: s.Digest(), End: s.Now(), Report: review.Assess(events, player), Events: len(events)}
	r.Report.Rules = policy.At(s.Mode, s.F.ID, s.Start())
	tape, err := s.Tape.Pack()
	if err != nil {
		return err
	}
	return g.St.Write(g.Save.ID, store.Batch{App: App, Docs: []store.Doc{{Kind: "session", ID: s.ID, Value: r}, {Kind: "tape", ID: s.ID, Value: tape}}, Events: map[string][]event.Event{s.ID: events}})
}

// Done is what there is to say at the end of a session.
type Done struct {
	Attempt academy.Attempt  `json:"attempt"`
	Sitting *academy.Sitting `json:"sitting,omitempty"`
	Awards  []string         `json:"awards,omitempty"`
	Quiz    []string         `json:"quiz,omitempty"` // that is still to be done
	Text    string           `json:"text"`
}

// Conclude ends the session with the instructor.
func (g *Game) Conclude(why string) (*Done, error) {
	l, s := g.Lesson, g.Shift
	if l == nil {
		return nil, errNone
	}
	if l.exam != nil {
		g.Lesson = nil // a paper that is not handed in is not marked
		return &Done{Text: "The examination was not handed in and is not marked."}, g.Store()
	}
	m := academy.The.Module(l.Module)
	over := s != nil && s.Over()
	l.End(l.world(), why)
	a := academy.Attempt{ID: l.Attempt, Module: l.Module, Exercise: l.Exercise, Mode: l.Mode, Parent: l.Parent, At: l.Began, With: l.With, Spans: l.Spans}
	if s != nil {
		a.Session, a.Minutes = s.ID, int(s.Elapsed().Minutes())
	}
	d := &Done{}
	held := len(g.Academy.Held)
	now := g.World.Now
	if l.Mode == academy.Classroom {
		p := g.Academy.Progress(m.ID)
		p.Seen, p.Last = l.Step, now
		if l.Step >= len(m.Steps) {
			p.Taught, p.Seen = now, 0
			d.Text = "That was the lesson."
			if len(m.Quiz) > 0 && p.Quiz < 80 {
				d.Quiz, d.Text = m.Quiz, d.Text+" A few questions are left."
			}
		} else {
			d.Text = "You can go on from here another time."
		}
		a.Exercise, a.Session = "", ""
	} else {
		j := academy.Judge(academy.The.Exercise(l.Exercise), s.Log.All(), player, l.Spans, over)
		a.Judged = &j
		if err := g.file(s); err != nil {
			return nil, err
		}
	}
	d.Sitting = g.Academy.Finish(a, now)
	d.Attempt = a
	if a.Judged != nil {
		d.Text = l.closing(a)
	}
	g.Lesson, g.Shift = nil, nil
	for _, h := range g.Academy.Held[held:] {
		d.Awards = append(d.Awards, academy.The.Award(h.Award).Title)
	}
	g.awarded()
	return d, g.Store()
}

// closing is how the instructor begins the debriefing. Its facts come from the
// evidence.
func (l *Lesson) closing(a academy.Attempt) string {
	j := a.Judged
	var good []string
	for _, i := range j.Items {
		if i.Status == academy.Passed {
			if c := academy.The.Competency(i.Competency); c != nil && !slices.Contains(good, strings.ToLower(c.Title)) {
				good = append(good, strings.ToLower(c.Title))
			}
		}
	}
	t := ""
	if len(good) > 0 {
		t = "What went well: " + strings.Join(good[:min(3, len(good))], ", ") + ". "
	}
	switch {
	case a.Mode == academy.Demonstration:
		return "That was the demonstration. Next time it's you, with me beside you."
	case j.Outcome == academy.Incomplete:
		return t + "We stopped early, so there is no result. " + strings.Join(j.Deficient[:min(2, len(j.Deficient))], "; ")
	case a.Mode == academy.Exam && j.Outcome == academy.Satisfactory:
		return t + "You have passed this part."
	case a.Mode == academy.Exam:
		return t + "This part is not passed. What was missing: " + strings.Join(j.Deficient, "; ") + ". You can repeat it after some practice."
	case j.Outcome == academy.Satisfactory && len(a.Spans) > 0:
		return t + "That was good, with some help. Next, do it by yourself."
	case j.Outcome == academy.Satisfactory:
		return t + "That was good, and all your own."
	}
	return t + "We'll do this again. Work on: " + strings.Join(j.Deficient[:min(3, len(j.Deficient))], "; ") + "."
}

// awarded passes what was earned on to the career, in a mode that goes by it.
func (g *Game) awarded() {
	if g.Profile.Mode != policy.Virtual {
		return
	}
	for _, h := range g.Academy.Held {
		a := academy.The.Award(h.Award)
		if a == nil || a.Career == "" {
			continue
		}
		if _, ok := g.Profile.Held[a.Career]; !ok {
			g.Profile.Held[a.Career] = g.World.Now
			g.Profile.Tell(g.World.Now, h.By, "Congratulations. You now hold: "+a.Title+". It is part of this simulation only.", "")
		}
	}
	g.Profile.Solo = map[string]time.Time{}
	if s := g.Academy.ActiveSolo(g.World.Now); s != nil {
		g.Profile.Solo[s.Kind] = s.Until
	}
}

// migrate brings what an older career holds into the academy.
func (g *Game) migrate() {
	if g.Profile.Mode != policy.Virtual || len(g.Academy.Held) > 0 {
		return
	}
	var got []string
	for _, a := range academy.The.Awards {
		if at, ok := g.Profile.Held[a.Career]; ok && a.Career != "" {
			got = append(got, g.Academy.Transfer(a.Career, at, g.World.Now)...)
		}
	}
	if len(got) > 0 {
		g.Profile.Tell(g.World.Now, "the training department", "The academy has opened. What you hold was taken over: "+strings.Join(got, "; ")+". Nothing has to be repeated.", "")
	}
}

// Paper opens a written or oral examination. Its answers stay here.
func (g *Game) Paper(id string) (*Lesson, error) {
	e := academy.The.Exam(id)
	switch {
	case e == nil:
		return nil, fmt.Errorf("no examination %q", id)
	case g.Lesson != nil:
		return nil, errLesson
	case g.Shift != nil:
		return nil, ErrBusy
	}
	st := g.Academy.Course(e.Course)
	switch {
	case st.Status == "locked" || st.Status == "unavailable":
		return nil, fmt.Errorf("%w: %s", career.ErrLocked, strings.Join(st.Missing, ", "))
	case st.Status == "qualified":
		return nil, errors.New("you have passed this course")
	}
	for _, m := range st.Modules {
		if !g.Academy.Free && m.Status != "complete" && m.Status != "unavailable" {
			return nil, fmt.Errorf("%w: the module %q is not complete", career.ErrLocked, m.Module.Title)
		}
	}
	if e.Kind == "oral" {
		if c := academy.The.Course(e.Course); c.Written != "" && !g.Academy.Free && (st.Written == nil || !st.Written.Passed) {
			return nil, fmt.Errorf("%w: the written examination comes first", career.ErrLocked)
		}
	}
	ms := academy.The.Of(e.Course)
	attempt := fmt.Sprintf("T%04d", g.Academy.Next)
	g.Academy.Next++
	l := &Lesson{Session: academy.Begin(attempt, attempt, ms[0], nil, academy.Exam, g.Academy.Examiner(e.Course), g.World.Now), g: g, exam: e, paper: academy.Draw(e, g.Save.ID+attempt), hinted: map[string]time.Time{}}
	g.Lesson = l
	if e.Kind == "oral" {
		l.Announce(l.world(), "Answer in your own words. "+l.paper[0].Text)
	}
	return l, g.Store()
}

// Papers returns the questions of the examination that is going on, without
// their answers, and how many have been answered.
func (l *Lesson) Papers() (e *academy.Paper, qs []*academy.Question, answered int) {
	return l.exam, l.paper, len(l.given)
}

// HandIn marks a written examination. answers has the number of an option for
// each question, or -1.
func (g *Game) HandIn(answers []int) (*Done, error) {
	l := g.Lesson
	if l == nil || l.exam == nil || l.exam.Kind != "written" {
		return nil, errors.New("there is no written examination to hand in")
	}
	if len(answers) != len(l.paper) {
		return nil, fmt.Errorf("%d answers for %d questions", len(answers), len(l.paper))
	}
	right := make([]bool, len(answers))
	for i, a := range answers {
		right[i] = a >= 0 && l.paper[i].Grade(a, "")
	}
	return g.mark(right)
}

// Says answers the question of an oral examination that is being asked. What
// was right is not said until the end.
func (g *Game) Says(words string) (*Done, error) {
	l := g.Lesson
	if l == nil || l.exam == nil || l.exam.Kind != "oral" {
		return nil, errors.New("there is no oral examination")
	}
	q := l.paper[len(l.given)]
	l.given = append(l.given, q.Grade(-1, words))
	l.Heard(l.world(), words)
	if n := len(l.given); n < len(l.paper) {
		l.Announce(l.world(), "Thank you. Next: "+l.paper[n].Text)
		return nil, g.Store()
	}
	return g.mark(l.given)
}

func (g *Game) mark(right []bool) (*Done, error) {
	l := g.Lesson
	held := len(g.Academy.Held)
	s := g.Academy.Sit(l.exam, right, l.paper, g.World.Now, "")
	d := &Done{Sitting: &s, Text: fmt.Sprintf("%d percent, and %d are needed. ", s.Percent, l.exam.Pass)}
	if s.Passed {
		d.Text += "Passed."
	} else {
		d.Text += "Not passed this time. The subjects to look at again are listed. The next paper has other questions."
	}
	for _, h := range g.Academy.Held[held:] {
		d.Awards = append(d.Awards, academy.The.Award(h.Award).Title)
	}
	g.Lesson = nil
	g.awarded()
	return d, g.Store()
}

// Quiz marks the questions of a module. Unlike an examination it says what
// was wrong and why.
func (g *Game) Quiz(module string, answers []int) (percent int, wrong map[string]string, err error) {
	m := academy.The.Module(module)
	if m == nil || len(m.Quiz) == 0 {
		return 0, nil, fmt.Errorf("no quiz for %q", module)
	}
	if g.Lesson != nil && g.Lesson.Mode == academy.Exam {
		return 0, nil, academy.ErrExam
	}
	if len(answers) != len(m.Quiz) {
		return 0, nil, fmt.Errorf("%d answers for %d questions", len(answers), len(m.Quiz))
	}
	n := 0
	wrong = map[string]string{}
	for i, id := range m.Quiz {
		if q := academy.The.Question(id); answers[i] >= 0 && q.Grade(answers[i], "") {
			n++
		} else {
			wrong[id] = q.Why
		}
	}
	percent = n * 100 / len(m.Quiz)
	p := g.Academy.Progress(module)
	p.Quiz, p.Last = max(p.Quiz, percent), g.World.Now
	return percent, wrong, g.Store()
}

// Forget deletes what the academy keeps of the student: a note, an attempt, or
// everything. Recordings of sessions belong to the career's history, and what a
// career holds to the career; both stay.
func (g *Game) Forget(what, id string) error {
	if g.Lesson != nil {
		return errLesson
	}
	if err := g.Academy.Forget(what, id); err != nil {
		return err
	}
	if what == "everything" {
		g.migrate()
	}
	g.awarded()
	return g.Store()
}

// Endorse gives or extends a solo endorsement.
func (g *Game) Endorse(kind string) error {
	if g.Profile.Mode != policy.Virtual {
		return errors.New("solo endorsements belong to the virtual career")
	}
	s, err := g.Academy.Endorse(kind, g.World.Now)
	if err != nil {
		return err
	}
	g.Profile.Tell(g.World.Now, academy.Staff[4].Name, fmt.Sprintf("You may work %s alone until %s. It is not for events, and it ends when you pass the check.", kind, s.Until.Format("January 2")), "")
	g.awarded()
	return g.Store()
}

// Book makes an appointment. It can be begun at any time, before it as well.
func (g *Game) Book(module string, mode academy.Mode, in time.Duration) error {
	m := academy.The.Module(module)
	if m == nil {
		return fmt.Errorf("no module %q", module)
	}
	if err := g.Academy.MayTake(m, mode); err != nil {
		return err
	}
	g.Academy.Booked = append(g.Academy.Booked, academy.Appointment{ID: g.Academy.Next, Module: module, Mode: mode, With: academy.Teacher(m.Course), At: g.World.Now.Add(max(0, in)), State: "booked"})
	g.Academy.Next++
	return g.Store()
}

// Unbook cancels an appointment.
func (g *Game) Unbook(id int) error {
	i := slices.IndexFunc(g.Academy.Booked, func(a academy.Appointment) bool { return a.ID == id && a.State == "booked" })
	if i < 0 {
		return fmt.Errorf("no appointment %d", id)
	}
	g.Academy.Booked[i].State = "cancelled"
	return g.Store()
}

// Keep saves a note, with the marks that are on the screen if marks is set.
func (g *Game) Keep(text string, marks bool) error {
	if text = strings.TrimSpace(text); text == "" && !marks || len(text) > 4000 {
		return errors.New("a note needs a text of up to 4,000 letters")
	}
	n := academy.Note{ID: g.Academy.Next, At: g.now(), By: "you", Text: text}
	if l := g.Lesson; l != nil {
		if l.Mode == academy.Exam {
			return academy.ErrExam
		}
		n.Module = l.Module
		if marks {
			n.Drawn, n.Chart = slices.Clone(l.Marks), l.Desk.Chart
		}
	}
	g.Academy.Next++
	g.Academy.Notes = append(g.Academy.Notes, n)
	return g.Store()
}

// place is the world that a lesson takes place in.
type place struct {
	g *Game
	l *Lesson
}

func (p *place) Now() time.Time {
	return p.g.now()
}

func (p *place) facility() *facility.Facility {
	if p.g.Shift != nil {
		return p.g.Shift.F
	}
	return nil
}

func (p *place) charts() *facility.Charts {
	if f := p.facility(); f != nil {
		if c := facility.ChartsOf(f.ID); c != nil {
			return c
		}
	}
	return facility.ChartsOf("KRDU")
}

func (p *place) Chart(query string) (string, bool) {
	if c := p.charts().Find(query); c != nil {
		return c.ID, true
	}
	return "", false
}

func (p *place) Rules(query string) []string {
	if policy.ByID(query) != nil {
		return []string{query}
	}
	mode, f, at := policy.Virtual, "", p.g.World.Now
	if s := p.g.Shift; s != nil {
		mode, f, at = s.Mode, s.F.ID, s.Now()
	}
	var ids []string
	for _, r := range Lookup(query, mode, f, at) {
		ids = append(ids, r.ID)
	}
	return ids
}

// Lookup finds rules for a question in words. Those that do not apply at the
// facility or the time are left out.
func Lookup(query string, mode policy.Mode, facility string, at time.Time) []policy.Rule {
	score := map[string]int{}
	by := map[string]policy.Rule{}
	for _, w := range strings.FieldsFunc(strings.ToLower(query), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') }) {
		if len(w) < 3 || slices.Contains(plainWords, w) {
			continue
		}
		w = strings.TrimSuffix(strings.TrimSuffix(w, "s"), "ing")
		for _, r := range policy.Search(w, "", "", mode) {
			if o := policy.SourceOf(r); o != nil && facility != "" && len(o.Facilities) > 0 && !slices.Contains(o.Facilities, facility) {
				continue
			}
			if _, ok, _ := r.On(at); !ok {
				continue
			}
			by[r.ID] = r
			score[r.ID]++
			if strings.Contains(strings.ToLower(r.Title), w) || strings.Contains(r.ID, w) {
				score[r.ID] += 3
			}
		}
	}
	ids := slices.Sorted(maps.Keys(score))
	slices.SortStableFunc(ids, func(a, b string) int { return score[b] - score[a] })
	var rs []policy.Rule
	for _, id := range ids[:min(5, len(ids))] {
		if score[id] >= 3 || len(ids) < 4 {
			rs = append(rs, by[id])
		}
	}
	return rs
}

var plainWords = strings.Fields("the and for what when how why does should with this that from are was can you your have has who which where about into tell give show explain mean did not")

// Flight finds the flight that a script talks about.
func (p *place) Flight(ref string) string {
	s := p.g.Shift
	if s == nil {
		return ""
	}
	if !strings.HasPrefix(ref, "$") {
		if s.Flight(ref) != nil {
			return ref
		}
		if _, ok := s.Air.Target(ref); ok {
			return ref
		}
		for _, f := range s.Flights() {
			if strings.EqualFold(f.Said(), ref) || strings.EqualFold(f.Callsign, ref) {
				return f.Callsign
			}
		}
		return ""
	}
	mine := func(f *engine.Flight) bool { return s.Board.Staff(s.Board.Owners[f.Callsign]) == s.Player }
	switch ref {
	case "$bad":
		for _, want := range []bool{true, false} { // one with a procedure that is wrong is the best example
			for _, f := range s.Flights() {
				if f.Departure && f.Given == nil {
					for _, i := range s.PlanIssues(f) {
						if !want || i.Field == "sid" {
							return f.Callsign
						}
					}
				}
			}
		}
	default:
		if l := p.l; l != nil && l.Session != nil && l.Desk.Flight != "" && s.Flight(l.Desk.Flight) != nil {
			return l.Desk.Flight // it goes on with the same one
		}
		if in := s.Advise(s.Player); in != nil && in.Callsign != "" {
			return in.Callsign
		}
		for _, f := range s.Flights() {
			if mine(f) {
				return f.Callsign
			}
		}
	}
	return ""
}

// Where finds the place of a mark.
func (p *place) Where(a academy.Act) (academy.Mark, error) {
	g, f := a.Args, p.facility()
	switch a.Tool {
	case "highlight_element":
		return academy.Mark{Element: g["element"], Callsign: g["callsign"]}, nil
	case "highlight_chart_region", "annotate_chart":
		c := p.charts().Find(g["chart"])
		if c == nil {
			return academy.Mark{}, fmt.Errorf("no chart %q", g["chart"])
		}
		m := academy.Mark{Chart: c.ID}
		if g["word"] != "" {
			n, _ := strconv.Atoi(g["nth"])
			b, ok := c.Where(g["word"], n)
			if !ok {
				return m, fmt.Errorf("%q is not on the chart", g["word"])
			}
			const pad = 0.006
			m.X, m.Y, m.W, m.H = b.X-pad, b.Y-pad, b.W+2*pad, b.H+2*pad
			return m, nil
		}
		for k, v := range map[string]*float64{"x": &m.X, "y": &m.Y, "w": &m.W, "h": &m.H} {
			*v, _ = strconv.ParseFloat(g[k], 64)
		}
		if m.X == 0 && m.Y == 0 {
			return m, errors.New("where on the chart?")
		}
		return m, nil
	}
	if f == nil {
		return academy.Mark{}, errors.New("there is no map in this lesson")
	}
	m := academy.Mark{Callsign: g["callsign"]}
	at := func(q facility.Point) { m.Lat, m.Lon = f.Unproject(q) }
	line := func(ps []facility.Point) {
		m.Shape = "line"
		for _, q := range ps {
			la, lo := f.Unproject(q)
			m.Points = append(m.Points, lo, la)
		}
		at(ps[len(ps)/2])
	}
	switch {
	case g["callsign"] != "":
		return m, nil
	case g["node"] != "":
		n := f.Node(g["node"])
		if n == nil {
			return m, fmt.Errorf("no place %q on the map", g["node"])
		}
		at(n.P)
	case g["runway"] != "":
		r, _ := f.Runway(g["runway"])
		if r == nil {
			return m, fmt.Errorf("no runway %q", g["runway"])
		}
		line([]facility.Point{f.Node(r.Ends[0].Node).P, f.Node(r.Ends[1].Node).P})
	case g["taxiway"] != "":
		// Its edges, each as a line of its own.
		var ps []facility.Point
		for _, e := range f.Edges {
			if e.Name == g["taxiway"] {
				ps = append(ps, f.Node(e.From).P, f.Node(e.To).P)
			}
		}
		if len(ps) == 0 {
			return m, fmt.Errorf("no taxiway %q", g["taxiway"])
		}
		line(ps)
		m.Shape = "segments"
	case g["lat"] != "" && g["lon"] != "":
		m.Lat, _ = strconv.ParseFloat(g["lat"], 64)
		m.Lon, _ = strconv.ParseFloat(g["lon"], 64)
	default:
		return m, errors.New("where on the map?")
	}
	return m, nil
}

// State is what the student can see, in words. It has nothing that the
// screen does not have: no planted faults, and no hidden state of a crew.
func (p *place) State() map[string]any {
	s := p.g.Shift
	if s == nil {
		return map[string]any{"screen": "a conversation without a position"}
	}
	var fs []map[string]any
	for _, f := range s.Flights() {
		if s.Board.Staff(s.Board.Owners[f.Callsign]) != s.Player || len(fs) >= 12 {
			continue
		}
		q := s.Plan(f)
		fs = append(fs, map[string]any{"callsign": f.Callsign, "said": f.Said(), "type": q.Type, "equipment": q.Equip, "to": q.To, "cruise": q.Cruise, "initial": q.Initial, "sid": q.SID, "route": q.Route, "code": q.Squawk, "runway": f.Runway, "waits_for": f.Request, "cleared": f.Given != nil})
	}
	return map[string]any{"facility": s.F.ID, "positions": s.Positions, "time": s.Now().Format("15:04Z"), "weather": s.Air.Weather().METAR, "flow": s.Flow(), "flights": fs}
}

func (p *place) Demo(string) (string, error) {
	if p.l == nil || p.g.Shift == nil {
		return "", errors.New("there is nothing to work here")
	}
	in := p.g.Shift.Advise(p.g.Shift.Player)
	if in == nil {
		return "nothing needs doing", nil
	}
	text, _ := p.l.reason(in, true)
	_, err := p.g.Shift.Act(*in)
	return text, err
}

func (p *place) Pause(yes bool) {
	if p.l != nil {
		p.l.stop(yes)
	}
}

func (p *place) Event(kind, what string) error {
	s := p.g.Shift
	if s == nil {
		return errors.New("there is no exercise")
	}
	switch kind {
	case "reroute", "close", "reopen", "runways":
	default:
		return fmt.Errorf("there is no event %q", kind)
	}
	s.happen(Happens{Kind: kind, What: what, Text: "for the exercise"})
	return nil
}

func (p *place) Skills() map[string]any {
	out := map[string]any{}
	for id, k := range p.g.Academy.Skills {
		out[id] = map[string]int{"shown": k.Shown, "with_help": k.Assisted, "errors": k.Errors}
	}
	return out
}

func (l *Lesson) doc() lessonDoc {
	if l == nil {
		return lessonDoc{}
	}
	d := lessonDoc{Session: l.Session, Given: l.given}
	if l.exam != nil {
		d.Exam = l.exam.ID
	}
	return d
}

// reopen goes on with a session that was saved with its shift. A paper that
// was not handed in is gone, and so is talk without a shift.
func (g *Game) reopen() error {
	d := lessonDoc{}
	err := g.St.Read(g.Save.ID, "lesson", "", &d)
	if errors.Is(err, store.ErrNotFound) || err == nil && (d.Session == nil || d.Session.Ended != "" || d.Exam != "" || g.Shift == nil || g.Shift.Academy != d.Session.Attempt) {
		return nil
	}
	if err != nil {
		return err
	}
	d.Session.Restore()
	g.Lesson = &Lesson{Session: d.Session, g: g, hinted: map[string]time.Time{}, seen: g.Shift.Log.Next() - 1, nextDemo: g.Shift.Now().Add(5 * time.Second)}
	return nil
}

// drop leaves a session without a result.
func (g *Game) drop(why string) {
	l := g.Lesson
	if l.exam == nil {
		l.End(l.world(), why)
		g.Academy.Finish(academy.Attempt{ID: l.Attempt, Module: l.Module, Exercise: l.Exercise, Mode: l.Mode, Parent: l.Parent, At: l.Began, With: l.With, Spans: l.Spans, Abandoned: why}, g.World.Now)
	}
	g.Lesson = nil
}
