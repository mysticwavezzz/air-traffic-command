package game

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// A walk is one task taken apart into small steps. The clock stands while a
// step is explained, and nothing goes on before the student says so. The
// instructor does the task the first time; the next time the student does it,
// and each step waits until it is really done.
type walk struct {
	in    engine.Input
	task  string
	yours bool // the student does it
	back  bool // the controls go back to the student after it
	steps []step
	at    int
	state walkState
	since time.Time // of the state
	told  bool      // the student was reminded
	spoke time.Time // when it was said
}

type walkState int

const (
	holds  walkState = iota // the clock stands until the student goes on
	acts                    // the instructor waits for a gap to do it
	runs                    // something has to happen first, a readback above all
	yields                  // it is the student's turn
)

type step struct {
	name string // a few words, for the list
	say  func() string
	do   []academy.Act
	rule string
	// draft is what stands in the editor without being entered.
	draft map[string]string
	words string // to be said on the radio
	act   bool   // the instructor does the task when this has been explained
	// want is what the student has to do, and until what has to happen
	// after that or after the instructor's act.
	want, until func() bool
	runs        bool // the clock runs while it waits for want
	help        string
}

func says(s string) func() string { return func() string { return s } }

func mark(tool string, kv ...string) academy.Act {
	a := academy.Act{Tool: tool, Args: map[string]string{}}
	for i := 0; i+1 < len(kv); i += 2 {
		a.Args[kv[i]] = kv[i+1]
	}
	return a
}

func frame(element, label string) academy.Act {
	return mark("highlight_element", "element", element, "label", label)
}

// taskOf names what an input is for.
func taskOf(in *engine.Input) string {
	switch in.Kind {
	case engine.DoAmend:
		return "amend"
	case engine.DoSay, engine.DoInstruct:
	default:
		return in.Kind
	}
	text := strings.ToLower(in.Text)
	for _, x := range [][2]string{{"negative", "correct"}, {"readback correct", "confirm"}, {"amendment to your clearance", "inform"}, {"maintain vfr", "vfr"}, {"cleared to land", "land"}, {"cleared for takeoff", "takeoff"},
		{"line up", "lineup"}, {"go around", "goaround"}, {" approach", "approach"}, {"cleared to", "clear"}, {"hold short", "hold"}, {"cross", "cross"}, {"taxi", "taxi"}, {"push", "push"}, {"contact", "contact"},
		{"descend", "descend"}, {"climb", "climb"}, {"knots", "speed"}, {"speed", "speed"}, {"heading", "turn"}, {"turn", "turn"}, {"direct", "direct"}, {"continue", "continue"}, {"squawk", "code"}} {
		if strings.Contains(text, x[0]) {
			if x[1] == "approach" && !strings.Contains(text, "cleared") {
				return "expect"
			}
			return x[1]
		}
	}
	return "say"
}

// alike reports whether two suggestions are for the same thing.
func alike(a, b *engine.Input) bool {
	return a != nil && b != nil && a.Kind == b.Kind && a.Callsign == b.Callsign && a.ID == b.ID && a.To == b.To && taskOf(a) == taskOf(b)
}

// shown is how a finished task counts in this session.
func (l *Lesson) shown(task string) int { return l.learned[task] }

// opens begins a walk.
func (l *Lesson) opens(in *engine.Input, yours, back bool) {
	w := &walk{in: *in, task: taskOf(in), yours: yours, back: back}
	l.walk = w
	w.steps = l.steps(w)
	if yours {
		l.Reclaim(l.world())
	} else if l.Control != "instructor" {
		l.takes()
	}
	l.gives(0)
}

func (l *Lesson) takes() {
	if l.Mode == academy.Classroom {
		return // nobody has the controls there
	}
	l.Do(l.world(), academy.Call{SessionID: l.ID, Actor: "script", Tool: "start_demo"})
}

// gives shows a step and says it.
func (l *Lesson) gives(i int) {
	w := l.walk
	if i >= len(w.steps) {
		l.closes(true)
		return
	}
	w.at, w.since, w.told = i, l.Now(), false
	st := w.steps[i]
	w.state = holds
	if st.want != nil {
		w.state = yields
	}
	l.stop(!(w.state == yields && st.runs))
	l.shows(st)
	l.speaks(st.say(), st.rule)
}

// shows puts on the screen what goes with a step.
func (l *Lesson) shows(st step) {
	l.Clean()
	do := func(a academy.Act) {
		if a.Tool != "" {
			l.Do(l.world(), academy.Call{SessionID: l.ID, Actor: "script", Tool: a.Tool, Args: a.Args})
		}
	}
	if l.walk.in.Callsign != "" {
		do(mark("select_flight", "callsign", l.walk.in.Callsign))
	}
	for _, a := range st.do {
		do(a)
	}
	if st.rule != "" {
		do(mark("show_reference_card", "rule", st.rule))
	}
	l.sees()
}

// sees tells the page how far the walk is.
func (l *Lesson) sees() {
	w := l.walk
	if w == nil {
		l.Walk = nil
		l.Revision++
		return
	}
	st := w.steps[w.at]
	v := &academy.Walk{Title: titleOf(w), Callsign: w.in.Callsign, At: w.at + 1, Yours: w.yours, Draft: st.draft, Words: asSaid(st.words)}
	for _, x := range w.steps {
		v.Steps = append(v.Steps, x.name)
	}
	v.Waits = map[walkState]string{holds: "next", acts: "gap", runs: "pilot", yields: "you"}[w.state]
	l.Walk = v
	l.Revision++
}

func (l *Lesson) speaks(text, rule string) {
	var cite []string
	if rule != "" {
		cite = []string{rule}
	}
	if !l.Coach(l.world(), text, cite...) { // in guided practice it counts as help
		l.Announce(l.world(), text, cite...)
	}
}

// goesOn is the student saying that a step is understood.
func (l *Lesson) goesOn() {
	w := l.walk
	if w.state != holds {
		return
	}
	if w.steps[w.at].act {
		w.state, w.since = acts, l.Now()
		l.stop(false)
		l.sees()
		l.Watch()
		return
	}
	l.gives(w.at + 1)
}

// goesBack is a step before that nothing has been done since.
func (l *Lesson) goesBack() {
	w := l.walk
	if w.state == acts || w.state == runs {
		return
	}
	if w.at > 0 && !w.steps[w.at-1].act && w.steps[w.at-1].want == nil {
		l.gives(w.at - 1)
		return
	}
	l.gives(w.at)
}

// Watch looks whether what a walk waits for has come. It is called while the
// clock stands as well, since the student may do something then.
func (l *Lesson) Watch() {
	w, s := l.walk, l.g.Shift
	if w == nil || s == nil || l.Ended != "" {
		return
	}
	now, st := l.Now(), w.steps[w.at]
	in := func() *engine.Input { return s.Advise(s.Player) }
	switch w.state {
	case acts:
		x := in()
		if x != nil && x.Callsign != w.in.Callsign && w.waits() {
			x = &w.in // something else has come up, but this one was explained and is still to be done
		}
		if alike(x, &w.in) {
			if x.Kind == engine.DoAmend {
				x.Outcome = st.draft["why"]
			}
			before := 0
			if f := s.Flight(x.Callsign); f != nil {
				before = len(f.Amended)
			}
			if _, err := s.Act(*x); err == nil {
				w.in = *x
				if f := s.Flight(x.Callsign); f != nil {
					for i := before; i < len(f.Amended); i++ {
						l.Did = append(l.Did, fmt.Sprint(f.Callsign, " ", i))
					}
				}
				w.state, w.since = runs, now
				l.sees()
				if st.until == nil {
					l.gives(w.at + 1)
				}
				return
			}
		}
		// The frequency may be busy, or it has been overtaken.
		if now.Sub(w.since) > 25*time.Second {
			l.closes(false)
		}
	case runs:
		if st.until == nil || st.until() || now.Sub(w.since) > 50*time.Second {
			l.gives(w.at + 1)
		}
	case yields:
		if st.want() {
			if st.until == nil {
				l.gives(w.at + 1)
				return
			}
			w.state, w.since = runs, now
			l.stop(false)
			l.sees()
			return
		}
		if !st.runs {
			return
		}
		if w.in.Kind != engine.DoAmend && l.overtaken(in(), now) {
			l.closes(false) // it has been overtaken
			return
		}
		if !w.told && st.help != "" && now.Sub(w.since) > 40*time.Second {
			w.told = true
			l.speaks(st.help, "")
		}
	}
}

// waits reports whether a task can be done later just as well, so that what is
// more urgent does not take it out of the student's hands.
func (w *walk) waits() bool {
	return w.task == "clear" || w.task == "confirm" || w.in.Kind == engine.DoAmend
}

// overtaken reports whether what the student is to say no longer has to be said.
// That something else is more urgent now is not enough: a beginner takes a while.
func (l *Lesson) overtaken(x *engine.Input, now time.Time) bool {
	w, s := l.walk, l.g.Shift
	if alike(x, &w.in) || !l.quietAir() || now.Sub(w.since) <= 20*time.Second {
		return false
	}
	for i := len(s.Radio) - 1; i >= 0 && !s.Radio[i].Start.Before(w.since); i-- {
		if t := &s.Radio[i]; t.Speaker == radio.Controller && t.To == w.in.Callsign && now.Sub(t.End) < 5*time.Second {
			return false // it is being said
		}
	}
	if x == nil || x.Callsign == w.in.Callsign {
		return true
	}
	if f := s.Flight(w.in.Callsign); f == nil || w.task == "clear" && f.Given != nil {
		return true
	}
	if w.waits() {
		return now.Sub(w.since) > 3*time.Minute
	}
	return now.Sub(w.since) > 45*time.Second
}

// quietAir reports whether nobody speaks on the student's frequencies.
func (l *Lesson) quietAir() bool {
	s := l.g.Shift
	for _, p := range s.Board.Works(s.Player) {
		if c := s.Channels[p]; c != nil && c.Current != nil {
			return false
		}
	}
	return true
}

// closes ends a walk.
func (l *Lesson) closes(done bool) {
	w := l.walk
	l.walk = nil
	if done {
		if l.learned == nil {
			l.learned = map[string]int{}
		}
		l.learned[w.task]++
	}
	l.Clean()
	l.sees()
	switch {
	case l.Mode == academy.Classroom:
		l.stop(true)
		l.Forward()
	case w.back || l.Mode != academy.Demonstration:
		l.Reclaim(l.world())
		l.Coach(l.world(), "That's all of it. You have the controls. The next one is yours, and I'm still here.")
		l.quiet = l.Now().Add(30 * time.Second)
		l.stop(false)
	default:
		l.nextDemo = l.Now()
		l.stop(false)
		l.demonstrate(l.Now())
	}
}

// demonstrate finds the next thing to show, or to have done.
func (l *Lesson) demonstrate(now time.Time) {
	s := l.g.Shift
	if l.walk != nil {
		l.Watch()
		return
	}
	if now.Before(l.nextDemo) || s.Over() {
		return
	}
	if in := s.Advise(s.Player); in != nil {
		l.opens(in, l.shown(taskOf(in)) > 0, false)
		return
	}
	if now.Sub(l.nextDemo) < 5*time.Second {
		return
	}
	// Nothing to do for a while: nobody has to look at that.
	from := s.Now()
	for range 300 {
		n := len(s.Radio)
		s.Step()
		if !l.quietAir() || len(s.Radio) != n || s.Over() || s.Advise(s.Player) != nil {
			break
		}
	}
	if d := s.Now().Sub(from); d > 20*time.Second {
		l.Notes(l.world(), fmt.Sprintf("the clock went on %d seconds, to the next thing to do", int(d.Seconds())))
	}
	l.nextDemo = s.Now()
}

// Drafted is what the student has put into the editor and not entered yet.
func (l *Lesson) Drafted(callsign, field, value string) {
	w := l.walk
	if w == nil || !w.yours || w.state != yields || w.in.Kind != engine.DoAmend || callsign != w.in.Callsign || field != w.in.To {
		return
	}
	value = strings.ToUpper(strings.TrimSpace(value))
	l.draft = value
	switch s := l.g.Shift; {
	case value == strings.ToUpper(w.in.Text):
		l.Watch()
	case field == "sid" && value != "" && value != s.Plan(s.Flight(callsign)).SID:
		p := s.Plan(s.Flight(callsign))
		p.SID = value
		for _, i := range fpl.Check(p, s.PlanFacts(s.Flight(callsign))) {
			if i.Field == "sid" {
				l.speaks("Not that one. "+upper(i.Text)+". Look at the first fix of the route once more.", "")
				return
			}
		}
		// Another one that fits is as good.
		w.in.Text = value
		l.Watch()
	}
}

// Guide takes the student through what is to be done now.
func (l *Lesson) Guide() error {
	in, err := l.now()
	if err != nil {
		return err
	}
	if in == nil {
		return l.Help(l.world(), "Nothing needs you right now. When somebody calls, press this again, and we do it together.")
	}
	l.opens(in, true, true)
	return nil
}

func (l *Lesson) now() (*engine.Input, error) {
	switch {
	case l.Mode == academy.Exam:
		return nil, academy.ErrExam
	case l.g.Shift == nil || l.Mode == academy.Classroom && l.walk == nil:
		return nil, errNoWork
	}
	if l.Mode == academy.Independent {
		l.Mode = academy.Guided
	}
	return l.g.Shift.Advise(l.g.Shift.Player), nil
}

// begins starts the task that a lesson has come to: "show" or "try", and what.
func (l *Lesson) begins(what string) bool {
	s := l.g.Shift
	how, task, _ := strings.Cut(what, " ")
	task, field, _ := strings.Cut(task, " ")
	if s == nil {
		return false
	}
	var next time.Time
	for range 1200 {
		in := s.Advise(s.Player)
		if in != nil && taskOf(in) == task && (field == "" || in.To == field) {
			l.opens(in, how == "try", false)
			return true
		}
		// What comes before it is done by the instructor.
		if in != nil && !s.Now().Before(next) {
			s.Act(*in)
			next = s.Now().Add(4 * time.Second)
		}
		s.Step()
	}
	l.Notes(l.world(), "nothing to "+what)
	return false
}

// --- What there is to teach about each task ---------------------------------

// reply is the last thing that a flight said since a moment.
func (l *Lesson) reply(cs string, since time.Time) *radio.Transmission {
	s := l.g.Shift
	for i := len(s.Radio) - 1; i >= 0 && !s.Radio[i].Start.Before(since); i-- {
		if t := &s.Radio[i]; t.From == cs && t.Speaker != radio.Controller {
			return t
		}
	}
	return nil
}

func titleOf(w *walk) string {
	t := map[string]string{"amend": "Correct the flight plan", "clear": "Give the clearance", "inform": "Tell the pilot about the change", "confirm": "Answer the readback", "correct": "Correct a readback", engine.DoDigital: "Clearance by data link", "vfr": "Clear a VFR flight", "code": "Give a code",
		"push": "Approve the pushback", "taxi": "Give a taxi route", "hold": "Taxi and hold short", "cross": "Cross a runway", "contact": "Send it to the next frequency", "land": "Clear it to land", "takeoff": "Clear it for takeoff", "lineup": "Line up and wait", "goaround": "Send it around", "continue": "Answer an arrival",
		"approach": "Clear the approach", "expect": "Tell an arrival what to expect", "climb": "Climb it", "descend": "Descend it", "speed": "Change its speed", "turn": "Turn it", "direct": "Send it direct",
		engine.DoAccept: "Take a handoff", engine.DoHandoff: "Offer a handoff", engine.DoAnswer: "Answer the telephone", engine.DoHangUp: "Give an answer", engine.DoRing: "Call another controller"}[w.task]
	if t == "" {
		t = "The next call"
	}
	if w.in.Callsign != "" {
		t += ": " + w.in.Callsign
	}
	return t
}

func (l *Lesson) steps(w *walk) []step {
	switch w.in.Kind {
	case engine.DoAmend:
		return l.amending(w)
	case engine.DoSay, engine.DoInstruct:
		return l.talking(w)
	}
	return l.clicking(w)
}

// amending is a change to a flight plan, from finding it to telling the crew.
func (l *Lesson) amending(w *walk) []step {
	s := l.g.Shift
	in, f := &w.in, s.Flight(w.in.Callsign)
	p, name, field := s.Plan(f), f.Said(), fieldNames[in.To]
	el := planElement(in.To)
	right := in.Text
	var why, look, reason string
	code := ""
	for _, i := range s.PlanIssues(f) {
		if i.Field == in.To {
			code, why = i.Code, upper(i.Text)+"."
			break
		}
	}
	was := ""
	for _, v := range [][2]string{{"sid", p.SID}, {"route", p.Route}, {"cruise", num(p.Cruise)}, {"initial", num(p.Initial)}, {"sq", p.Squawk}, {"type", p.Type}, {"equip", p.Equip}, {"rules", p.Rules}, {"to", p.To}} {
		if v[0] == in.To {
			was = v[1]
		}
	}
	look = "Look at this field, the " + field + "."
	reason = "corrected"
	switch {
	case code == "old_sid":
		look = fmt.Sprintf("Look at the departure procedure in the plan of %s. It says %s.", name, was)
		why = fmt.Sprintf("The number at the end is the version. It goes up each time the procedure is changed. %s is out of date. The one in force now is %s.", was, right)
		reason = "current chart"
	case code == "transition":
		look = fmt.Sprintf("Look at two fields in the plan of %s: the departure procedure, %s, and right below it the start of the route, %s.", name, was, p.First())
		why += " So the procedure ends in one place, and the route begins in another. The right one here is " + right + "."
		reason = "procedure fits the route"
	case p.Rules == "VFR":
		look = fmt.Sprintf("%s wants to fly by visual rules, so there is no filed plan. You make one from what the pilot has told you. Next comes the %s.", name, field)
		reason = "as asked for"
		if in.To != "sq" {
			why = "What the pilot asked for is " + right + "."
			if in.To == "initial" {
				why = "Until departure control has it, it stays at or below " + right + " feet."
			}
			if in.To == "pattern" {
				why = "It wants to stay in the traffic pattern."
			}
		}
	case why != "" && right != "auto":
		why += " It should be " + right + "."
	case right != "auto":
		why = "It should be " + right + "."
	}
	if in.To == "sq" {
		why = "It has no usable code. Without one of its own, radar cannot tell who it is."
	}
	first := []academy.Act{mark("open_panel", "panel", "plan"), frame(el, "Look here")}
	if code == "transition" {
		first = append(first, frame("plan-route", "The route begins here"))
	}
	changed := func() bool {
		x := s.Plan(s.Flight(in.Callsign))
		if in.To == "sq" {
			return x.Squawk != "" && x.Squawk != was
		}
		q, err := p.Set(in.To, in.Text)
		return err == nil && !slices.ContainsFunc(fpl.Diff(x, q), func(c fpl.Change) bool { return c.Field == in.To })
	}
	gone := func() bool { return s.Flight(in.Callsign) == nil || changed() }
	var out []step
	out = append(out, step{name: "See what is wrong", do: first, rule: "vzdc-rdu-clearance", say: says(look + " " + why)})

	// The chart says who is right.
	if sid := s.F.Local().SID(right); in.To == "sid" && sid != nil && sid.Chart != "" {
		at := l.world().chartMark(sid.Chart, "("+right+"."+p.First()+")", right, sid.Name)
		say := fmt.Sprintf("How do you know? You look at the chart. This is the one for %s. The box is around its name, with the number that is in force.", sid.Name)
		if !w.yours {
			say += " You find all of them under Charts, at the top of the screen."
		}
		if len(sid.Exits) > 0 && !sid.Vectors {
			say += fmt.Sprintf(" It leads to %s, and that is where the route goes on. So it fits.", strings.Join(sid.Exits, " or "))
		}
		out = append(out, step{name: "Check the chart", do: []academy.Act{at}, say: says(say)})
	}

	// How the field is changed.
	where, what := "Click into the field "+upper(field)+".", "Take out what is there and type "+right+"."
	switch in.To {
	case "sid":
		where, what = "Now back to the flight plan. Click on the field Departure. A list opens with all the procedures of this airport.", "In the list, choose "+right+"."
	case "rules", "pattern":
		what = "Choose the right line in the list."
	}
	if in.To == "sq" {
		do := []academy.Act{mark("open_panel", "panel", "plan"), frame("plan-newcode", "Press this")}
		if w.yours {
			out = append(out, step{name: "Press New code", do: do, say: says("Your turn. Press the button New code, next to the code. The computer gives you one that nobody else has."), want: gone, help: "The button is called New code. It is on the right of the squawk field."})
		} else {
			out = append(out, step{name: "Press New code", do: do, draft: map[string]string{"why": "new code"}, say: says("You do not invent a code. Press the button New code, next to the field. The computer gives you one that nobody else has. I press it now."), act: true})
		}
	} else if w.yours {
		out = append(out,
			step{name: "Change the field", do: []academy.Act{mark("open_panel", "panel", "plan"), frame(el, "Click here")}, say: says("Your turn. " + where + " " + what),
				want: func() bool { return gone() || l.draft == strings.ToUpper(in.Text) }, help: where + " " + what},
			step{name: "Reason, then Amend", do: []academy.Act{frame("plan-why", "1. A short reason"), frame("plan-amend", "2. Press this")}, say: says("Good. It is changed on your screen, but it is not entered yet. Write a short reason here, for example: " + reason + ". Then press Amend."),
				want: gone, help: "Press the button Amend, below the flight plan. Before that, nobody else sees your change."})
	} else {
		d := map[string]string{in.To: right}
		full := map[string]string{in.To: right, "why": reason}
		out = append(out,
			step{name: "Open the field", do: []academy.Act{mark("open_panel", "panel", "plan"), frame(el, "1. Click here")}, say: says(where)},
			step{name: "Put in the right one", do: []academy.Act{frame(el, "2. "+right)}, draft: d, say: says(what + " The field gets a different color, because it is changed but not entered. Until it is entered, everybody else still sees the old plan.")},
			step{name: "Write why", do: []academy.Act{frame("plan-why", "3. A short reason")}, draft: full, say: says("Write a few words about why. I write: " + reason + ". Whoever has this flight after you can read it.")},
			step{name: "Press Amend", do: []academy.Act{frame("plan-amend", "4. Press this")}, draft: full, act: true, say: says("Now press Amend. Only this button really changes the plan. I press it now.")})
	}
	out = append(out, step{name: "Check that it is in", do: []academy.Act{frame("plan-history", "The change")}, rule: "amend-clearance",
		say: says("Always look here afterwards. In Changes to the plan you see the old value, the new one, who did it, when, and the reason. If it is not in this list, it did not happen.")})

	// The part that is forgotten most.
	tell := ""
	switch {
	case p.Rules == "VFR":
	case f.Given != nil:
		tell = fmt.Sprintf("Now the most important part: the pilot does not see your screen. %s was cleared with %s, and it will fly that. So you have to call it and say: amendment to your clearance, and then what is new.", name, orNone(was))
	case in.To == "sq":
		tell = "And the pilot? It gets the code as the last part of its clearance. That comes next."
	case in.To == "sid" || in.To == "route" || in.To == "initial" || in.To == "cruise":
		tell = fmt.Sprintf("Now the most important part: the pilot does not see your screen. The crew of %s filed %s and still has that in its computer. It has no clearance yet, so you do not need an extra call. You tell it in the clearance: you say the new %s, clearly, and you make sure that exactly this comes back in the readback.", name, orNone(was), field)
		if !w.yours {
			tell += " We do that next."
		}
	}
	if tell != "" {
		out = append(out, step{name: "Tell the pilot", rule: "amend-clearance", do: []academy.Act{frame(el, "The crew still has: "+orNone(was)), frame("ptt", "You tell it on the radio")}, say: says(tell)})
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "nothing"
	}
	return s
}

func num(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprint(n)
}

var altitudes = regexp.MustCompile(`\b\d{4,5}\b`)

// asSaid writes altitudes of a clearance as they are spoken: flight levels from
// 18,000 feet, and thousands with their comma, so that they are not read as codes.
func asSaid(words string) string {
	var b strings.Builder
	last := 0
	for _, at := range altitudes.FindAllStringIndex(words, -1) {
		n, _ := strconv.Atoi(words[at[0]:at[1]])
		before := strings.Fields(words[:at[0]])
		if len(before) == 0 || n%100 != 0 || !slices.Contains([]string{"maintain", "expect", "to", "at", "above", "below"}, before[len(before)-1]) {
			continue
		}
		b.WriteString(words[last:at[0]])
		if last = at[1]; n >= 18000 {
			fmt.Fprintf(&b, "flight level %d", n/100)
		} else {
			fmt.Fprintf(&b, "%d,%03d", n/1000, n%1000)
		}
	}
	return b.String() + words[last:]
}

// chartMark points at the first of some words that is on a chart.
func (p *place) chartMark(chart string, words ...string) academy.Act {
	if c := p.charts().Find(chart); c != nil {
		for _, w := range words {
			if _, ok := c.Where(w, 0); ok && w != "" {
				return mark("highlight_chart_region", "chart", chart, "word", w, "label", "Its name and number")
			}
		}
	}
	return mark("open_chart", "chart", chart)
}

// lore is what an instructor says about a kind of transmission: what to look
// at before, how it is put together, and what to listen or look for after.
type lore struct{ look, build, after, rule, where string }

func (l *Lesson) lore(w *walk) lore {
	n, s := w.name(l), l.g.Shift
	switch w.task {
	case "confirm":
		x := lore{"The pilot has read everything back, and it was right. But the pilot does not know that until you say so.", "It is short: the callsign, then readback correct.", "Now this crew knows that its clearance is good.", "readback", "strip"}
		if strings.Contains(w.in.Text, "contact") {
			x.build = "It is short. First the callsign, then readback correct. And because we are finished with it, we add who it calls next, with the frequency."
			x.after = "Now " + n + " changes to ground control. With that, delivery is finished with this flight: plan checked, clearance given, readback right, sent on."
		}
		return x
	case "correct":
		return lore{"Stop. Something in that readback was not what was said. Compare it part by part. Never let it go, because the crew will fly what it said, not what you said.", "Start with the callsign and the word negative. Then say it again, slowly, so that the pilot hears the difference.", "Listen again. You compare every readback, also the second one.", "readback", "strip"}
	case "inform":
		return lore{"The plan of " + n + " was changed after its clearance. The crew does not know that. Its computer still has the old one, and that is what it would fly.", "First you say what it is: amendment to your clearance. Then the clearance as it is now, with the new part in it.", "It has read back the new one. Only now does everybody have the same plan: you, the crew, and everybody after you.", "amend-clearance", "plan-history"}
	case "vfr":
		return lore{n + " flies by visual rules. It finds its own way, so it gets no route and is not cleared to anywhere.", "It gets three things, in this order: how high it may go for now, the frequency of departure control, and its code.", "Compare the readback: the altitude, the frequency, the code.", "vzdc-rdu-vfr", "plan"}
	case "code":
		return lore{n + " stays in the traffic pattern. It only needs a code.", "The callsign, then squawk, then the four digits, one by one.", "It has to read the four digits back.", "vzdc-rdu-vfr", "plan-code"}
	case "push":
		return lore{n + " wants to push back. Before you say yes, look behind it on the map: is anybody coming along that taxiway? A pushback takes two or three minutes, and nobody gets past.", "The callsign, then pushback approved. Then you say which way the tail points, so that it ends up facing the right way for its runway.", "The tug starts in a moment. On the map you see it move. When it is done, the crew calls you for taxi.", "vzdc-rdu-ground", "map"}
	case "taxi":
		return lore{n + " is ready to taxi. Find it on the map. Find its runway. Then follow the way with your finger, and note each taxiway in the order it comes.", "First the callsign, then the runway, then the word via, and every taxiway by name, in order. Leave none out, because the pilot does not guess.", "It has to read back the runway. Then watch the map, and see that it really takes that way.", "taxi-route", "map"}
	case "hold":
		return lore{"On the way of " + n + " is a runway. Runways belong to the tower, so it may not simply roll across.", "The runway it goes to, the taxiways, and then hold short of, with the name of the runway in the way.", "The hold short has to come back, with the runway in it. Roger is not enough. If it's missing, you ask again.", "readback-hold-short", "map"}
	case "cross":
		return lore{n + " waits at a runway. Look both ways: is anybody on it, or about to land? And the tower has to agree.", "The callsign, cross runway, and its name. Add at which taxiway.", "It reads back the runway. Watch until its tail is off the runway on the other side.", "cross-explicit", "map"}
	case "contact":
		return lore{n + " is finished with us. Nothing of ours is in its way, and the next controller is ready for it.", "The callsign, contact, who it calls, and the frequency.", "It reads back the frequency. After that it is gone from ours, so say everything that you have to say before this.", "comm-transfer", ""}
	case "land":
		return lore{n + " is on the final. Ask yourself two questions. Is the runway free, or will it be free in time? And is somebody else on the final in front of it?", "The callsign, the wind, the runway, and at the very end: cleared to land.", "It has to read back the runway and cleared to land. Then you watch it, until it has turned off.", "landing-clearance", "map"}
	case "takeoff":
		return lore{n + " is ready. Three looks before you say it. The runway: is it empty? The final: is nobody too close? And the one that left before: is it far enough away?", "The callsign, the wind, the runway, then the heading it flies after takeoff. The words cleared for takeoff come last, so that nobody rolls before you have finished.", "It reads back the heading, the runway and the clearance. Then it rolls. Watch that it turns to the heading you gave.", "takeoff-phrase", "map"}
	case "lineup":
		return lore{n + " goes soon, but not yet. It can already go onto the runway and wait there. That saves half a minute.", "The callsign, the runway, line up and wait. If somebody is on the final, tell it how far away.", "It has to read back line up and wait. Now do not forget it. An aircraft that waits on a runway is the first thing you look at.", "luaw", "map"}
	case "goaround":
		return lore{"This will not work any more: the runway will not be free in time for " + n + ". When you are in doubt, decide early.", "The callsign and go around, first. Everything else comes after, the heading and the altitude.", "It climbs away. Tell departure control about it, because it did not expect this one.", "vzdc-rdu-release", "map"}
	case "continue":
		return lore{n + " has called, but it is still a long way out. It is too early for the landing clearance, but the pilot wants to know that you have heard it.", "Just the callsign and continue.", "Now it knows that you have it. The landing clearance comes when the runway is sure.", "landing-clearance", "map"}
	case "approach":
		return lore{n + " is close to the final now. Check three things: is it at the right height, does it meet the final at a small angle, and is there enough space in front of it?", "The callsign, then cleared, then the exact name of the approach with the runway.", "It reads back the approach and the runway. From now on it flies the approach by itself. Next you watch the space, and then it goes to the tower.", "approach-clearance", "scope"}
	case "expect":
		return lore{n + " has just come to us. The crew wants to prepare the approach, so it has to know which one.", "The callsign, expect, and the approach with its runway. If it can go lower already, we say that in the same call.", "It reads back the approach and the altitude. Watch the altitude in its data block: it should start to change.", "vzdc-rdu-approach", "scope"}
	case "climb":
		return lore{"Look at the data block of " + n + ". The number is its altitude. " + l.level(w) + "Who is above it, and could they meet? Nobody is there, so it can climb.", "The callsign, climb and maintain, and the altitude.", "It reads back the altitude. Then look at the data block: the number has to go up.", "radar-separation", "scope"}
	case "descend":
		x := lore{"Look at the data block of " + n + ". The number is its altitude. " + l.level(w) + "Who is below it, and could they meet? Nobody is there, so it can come down.", "The callsign, descend and maintain, and the altitude.", "It reads back the altitude. Then look at the data block: the number has to go down.", "radar-separation", "scope"}
		if strings.Contains(w.in.Text, "via") {
			x.build = "The callsign and descend via the arrival. The altitudes are printed on the chart of that arrival, so you do not say them."
			x.after = "It reads back descend via, and the name of the arrival. From now on it comes down by itself, as the chart says. The number in the data block goes down."
		}
		return x
	case "speed":
		return lore{n + " is catching up with somebody. Look at the speeds in the two data blocks. Slowing down early is easier than turning later.", "The callsign, maintain, the speed, and knots.", "It takes a minute until you see it. The speed in the data block goes down, and the space stays.", "speed-control", "scope"}
	case "turn":
		return lore{n + " needs another direction, for space or to get to the final. Look where the new heading leads, and whether somebody is there.", "The callsign, then the heading, always with three digits.", "It reads back the heading. Watch the next few sweeps: it has to turn the way you meant.", "vectoring", "scope"}
	case "direct":
		return lore{n + " is clear of everybody. It does not have to fly your headings any longer. It can go straight to a point of its route.", "The callsign, proceed direct, and the name of the point.", "It reads back the point. Now it navigates by itself again.", "vectoring", "scope"}
	}
	_ = s
	return lore{n + " waits for an answer.", "The callsign first, then what it needs.", "Listen to what comes back.", "", ""}
}

// level says how high a flight is.
func (l *Lesson) level(w *walk) string {
	if t, ok := l.g.Shift.Air.Target(w.in.Callsign); ok && t.Airborne {
		return fmt.Sprintf("It is at %d feet now. ", int(t.Altitude/100+0.5)*100)
	}
	return ""
}

func (w *walk) name(l *Lesson) string {
	if f := l.g.Shift.Flight(w.in.Callsign); f != nil {
		return f.Said()
	}
	if n, _, ok := strings.Cut(w.in.Text, ","); ok {
		return n
	}
	if t, ok := l.g.Shift.Air.Target(w.in.Callsign); ok {
		return engine.CallName(t.Callsign, t.Telephony)
	}
	return w.in.Callsign
}

// talking is a transmission: look, put it together, say it, hear the answer.
func (l *Lesson) talking(w *walk) []step {
	s, in, n := l.g.Shift, &w.in, w.name(l)
	began := l.Now()
	heard := func() bool {
		from := w.spoke
		if from.IsZero() {
			from = w.since
		}
		t := l.reply(in.Callsign, from)
		return t != nil && !t.End.IsZero() && !s.Now().Before(t.End)
	}
	told := func() bool { // the student has said something to it that does the job
		for i := len(s.Radio) - 1; i >= 0 && !s.Radio[i].Start.Before(began); i-- {
			t := &s.Radio[i]
			if t.Speaker != radio.Controller || t.To != in.Callsign || len(t.Orders) == 0 || s.Now().Before(t.End) {
				continue
			}
			if taskOf(&engine.Input{Kind: engine.DoSay, Text: t.Text}) == w.task || l.quietAir() && !alike(s.Advise(s.Player), in) {
				w.spoke = t.Start
				return true
			}
		}
		return false
	}
	var out []step
	var after func() string
	talk := []academy.Act{frame("ptt", "Hold this, or the space bar"), mark("highlight_element", "element", "captions", "label", "The words appear here")}
	if w.task == "clear" {
		out, after = l.clearing(w)
	} else {
		k := l.lore(w)
		do := []academy.Act{}
		switch k.where {
		case "map", "scope":
			do = append(do, mark("annotate_map", "callsign", in.Callsign, "label", n))
		case "strip":
			do = append(do, mark("highlight_element", "element", "strip", "callsign", in.Callsign, "label", n))
		case "":
		default:
			do = append(do, mark("open_panel", "panel", "plan"), frame(k.where, "Look here"))
		}
		look := k.look
		if t := l.reply(in.Callsign, began.Add(-90*time.Second)); w.task == "correct" && t != nil {
			look = "Stop. Listen to what came back: " + strings.TrimSuffix(t.Text, ".") + ". Something in it is not what was said. " + strings.TrimPrefix(k.look, "Stop. Something in that readback was not what was said. ")
		}
		if w.yours && l.shown(w.task) > 1 { // it has been done before
			look = "Another one for you. " + first(k.look)
		}
		out = append(out, step{name: "Look first", do: do, rule: k.rule, say: says(look)})
		if l.shown(w.task) < 2 {
			out = append(out, step{name: "Put the words together", do: do, words: in.Text, rule: k.rule, say: says("This is how it is put together. " + k.build)})
		}
		after = says(k.after)
	}
	if w.yours {
		out = append(out, step{name: "Say it", do: talk, words: in.Text, runs: true, want: told, until: heard,
			say:  says("Your turn. Hold the space bar, wait a moment, and say what is in the box. Then let go and listen."),
			help: "Take your time. Hold the space bar down the whole time while you talk, and read what is in the box. If it was not understood, just say it again. Or press Show me, and I do it."})
	} else {
		how := "Now to the pilot. You hold the space bar, wait a moment, talk, and let go when you have finished. Then you are quiet and listen."
		if l.spoken++; l.spoken > 2 {
			how = "Now to the pilot."
		}
		out = append(out, step{name: "Say it", do: talk, words: in.Text, act: true, until: heard, say: says(how + " I say it now: " + in.Text + ".")})
	}
	return append(out, step{name: "Check the answer", do: talk[1:], say: func() string {
		text := after()
		if x := s.Advise(s.Player); x != nil && x.Callsign == in.Callsign && taskOf(x) == "correct" {
			return "That was the readback. Did you hear it? Something in it was wrong. We deal with that now."
		}
		if w.yours {
			es := s.Log.Since(l.seen)
			for i := len(es) - 1; i >= 0; i-- {
				if e := es[i]; e.Type == "rule.finding" && e.Actor == s.Player && e.Entity == in.Callsign && !e.Time.Before(w.spoke) && e.Data["ungraded"] == "" && e.Data["severity"] != policy.Info.String() {
					return "The pilot has heard you. But not everything was as it should be: " + e.Data["text"] + ". That happens at the beginning. If the crew has something wrong now, call it again and put it right."
				}
			}
			text = "Good, that went through. " + text
		}
		return text
	}})
}

// clearing is an IFR clearance read to a crew.
func (l *Lesson) clearing(w *walk) ([]step, func() string) {
	s, f := l.g.Shift, l.g.Shift.Flight(w.in.Callsign)
	p, n := s.Plan(f), f.Said()
	var changed []engine.Amendment // which the crew has not heard of
	for _, a := range f.Amended {
		if f.Given == nil && slices.Contains([]string{"sid", "route", "initial", "cruise"}, a.Field) {
			changed = append(changed, a)
		}
	}
	plan := func(as ...academy.Act) []academy.Act {
		return append([]academy.Act{mark("open_panel", "panel", "plan")}, as...)
	}
	look := n + " wants its clearance. Before you answer, you read its plan from top to bottom: the type and equipment, where it goes, the altitude, the departure, the route, the code. Here everything fits, so it can have it."
	if len(changed) > 0 {
		look = "Back to " + n + ". We have corrected its plan, so now it is right, and it can have its clearance."
	}
	if w.yours && l.shown(w.task) > 1 {
		look = "Another one for you: " + n + " wants its clearance. Read the plan first."
	}
	out := []step{{name: "Is the plan right?", do: plan(frame("plan", "From top to bottom")), rule: "vzdc-rdu-clearance", say: says(look)}}
	limit := f.Dest
	if len(f.Filed.DestNames) > 0 {
		limit = f.Filed.DestNames[0]
	}
	route := "the departure procedure, " + p.SID + ", then as filed."
	if p.SID == "" {
		route = "radar vectors, then as filed."
	}
	if l.shown(w.task) < 2 {
		out = append(out,
			step{name: "C and R: where to, and how", do: plan(frame("plan-to", "C: clearance limit"), frame("plan-sid", "R: departure"), frame("plan-route", "then as filed")), rule: "ifr-clearance",
				say: says("A clearance has five parts, always in the same order. The first letters make the word craft. C is the clearance limit: " + limit + ". R is the route: " + route)},
			step{name: "A, F and T: the numbers", do: plan(frame("plan-initial", "A: first altitude"), frame("plan-cruise", "A: expect later"), frame("plan-send", "F: frequency, T: code")), rule: "ifr-clearance",
				say: says(fmt.Sprintf("A is the altitude: %d first, and %d is what it can expect ten minutes after departure. F is the frequency of departure control: %s. T is the transponder code: %s. You read all of this from the page. You do not have to know it by heart.", p.Initial, p.Cruise, s.DepartureFrequencies(f)[0], spaced(p.Squawk)))})
	}
	for _, a := range changed {
		if a.Field == "sid" {
			out = append(out, step{name: "The change is in it", do: plan(frame("plan-sid", "Now "+a.To), frame("plan-history", "It was "+orNone(a.From))), rule: "amend-clearance",
				say: says(fmt.Sprintf("Remember: the pilot still has %s, and cannot see that we changed it. This clearance is how the pilot finds out. So say %s slowly and clearly. That is the word that has to come back.", orNone(a.From), a.To))})
			break
		}
	}
	return out, func() string {
		text := fmt.Sprintf("That was the readback. Now compare it with the plan, part by part: the departure, %s. The altitude, %d. The frequency. And the code, %s.", orNone(p.SID), p.Initial, spaced(p.Squawk))
		if len(changed) > 0 && changed[0].Field == "sid" {
			text += fmt.Sprintf(" The first one matters most here. It said %s and not %s, so the pilot knows about the change.", changed[0].To, orNone(changed[0].From))
		}
		return text + " All of it is right. But the pilot waits for one more thing: that you say so."
	}
}

func spaced(code string) string { return strings.Join(strings.Split(code, ""), " ") }

// clicking is what is done by hand: handoffs, telephone and data link.
func (l *Lesson) clicking(w *walk) []step {
	s, in, n := l.g.Shift, &w.in, w.name(l)
	began := l.Now()
	on := []academy.Act{}
	if in.Callsign != "" {
		on = append(on, mark("annotate_map", "callsign", in.Callsign, "label", in.Callsign))
	}
	click := []academy.Act{frame("handoff", "It is in this list")}
	var look, how, try, after, rule string
	done := func() bool { return !alike(s.Advise(s.Player), in) }
	next := "the center"
	if s.F.ID != "KRDU" && s.F.Local() == nil {
		next = "the next sector"
	}
	switch in.Kind {
	case engine.DoAccept:
		rule = "handoff"
		look = n + " is on its way to us. Its controller offers it: that is a handoff. Before you take it, look where it is, how high it is, and whether you have room. When you take it, you promise to keep it apart from everybody."
		how = "There is room, so take it. In the list of events its line says H O. Press ACPT there. You can also click on the aircraft itself. You say nothing on the radio for this."
		after = "Now it is ours. The other controller sees that, and tells the crew to call us. Until it calls, we say nothing to it."
	case engine.DoHandoff:
		rule = "handoff-first"
		look = n + " leaves our airspace soon. It may not cross the line before the next controller has taken it. So you offer it early, two or three minutes before. First check that it has no conflict with anybody of ours."
		how = "Click on the aircraft with the right mouse button. A small menu opens. Choose: hand off to " + next + ". Again, nothing is said on the radio."
		click = on
		after = "Now we wait. Its data block shows the offer. When " + next + " has taken it, and only then, we tell the crew to change the frequency."
	case engine.DoAnswer:
		look = "The telephone line rings. Another controller wants something from us. This is not the radio, so no pilot hears it."
		how = "In the list of events there is a line with TEL. Press ANSWER. From then on, the space bar talks to that controller and not to the radio."
		after = "The line is open. Listen to what they want."
	case engine.DoHangUp:
		look = "They wait for your answer. Look at the display first, and decide whether it works."
		how = "While the line is open, hold the space bar and talk. End with one clear word: approved, unable or roger. The answer here is: " + in.Text + "."
		after = "They have their answer, and the line is closed. The space bar talks to the radio again."
	case engine.DoRing:
		rule = "cross-explicit"
		look = "For this we need another controller. You never decide about somebody else's runway or airspace by yourself."
		how = "Open Facility, choose whom you call and what it is about, and press Call. Then say what you need: " + in.Text + "."
		after = "Wait for a clear answer. Approved means yes. Anything else means that nothing moves."
	case engine.DoDigital:
		return l.digital(w, done)
	default:
		look, how = "There is something to do.", in.Text
	}
	try = "Your turn. " + how
	out := []step{{name: "Look first", do: on, rule: rule, say: says(look)}}
	if w.yours {
		out = append(out, step{name: "Do it", do: click, runs: true, want: done, say: says(try), help: how})
	} else {
		settled := func() bool { return s.Now().Sub(began) > 3*time.Second }
		out = append(out, step{name: "Do it", do: click, act: true, until: settled, say: says(how + " I do it now.")})
	}
	return append(out, step{name: "What happens now", do: on, say: says(after)})
}

// digital is a clearance as text.
func (l *Lesson) digital(w *walk, done func() bool) []step {
	s, f := l.g.Shift, l.g.Shift.Flight(w.in.Callsign)
	p, n := s.Plan(f), f.Said()
	plan := func(as ...academy.Act) []academy.Act {
		return append([]academy.Act{mark("open_panel", "panel", "plan")}, as...)
	}
	out := []step{
		{name: "Is the plan right?", do: plan(frame("plan", "From top to bottom")), rule: "vzdc-rdu-pdc", say: says(n + " wants its clearance. The text is made from this plan, and nobody reads it aloud. So a mistake in the plan goes straight to the cockpit. Read it from top to bottom first: type, destination, altitude, departure, route, code. It is right.")},
		{name: "See what will be sent", do: plan(frame("plan-send", "The clearance")), rule: "vzdc-rdu-pdc", say: says("This airline has a data link, so you do not need the radio. Here is what the crew will get. Click on As text by data link, if you want to see the words. It is the same as when you talk: where to, route, altitude, frequency, code.")},
	}
	for _, a := range f.Amended {
		if a.Field == "sid" {
			out = append(out, step{name: "The change is in it", do: plan(frame("plan-sid", "Now "+a.To), frame("plan-history", "It was "+orNone(a.From))), rule: "amend-clearance", say: says(fmt.Sprintf("We changed the departure from %s to %s. The pilot does not know that yet. The text has the new one in it, and that is how the crew learns about it.", orNone(a.From), a.To))})
			break
		}
	}
	if w.yours {
		out = append(out, step{name: "Press Send", do: plan(frame("plan-pdc", "Press this")), runs: true, want: done, say: says("Your turn. Press Send by data link."), help: "The button Send by data link is below the clearance, on the right."})
	} else {
		out = append(out, step{name: "Press Send", do: plan(frame("plan-pdc", "Press this")), act: true, say: says("Now press Send by data link. I press it now.")})
	}
	return append(out, step{name: "What the crew does", do: plan(frame("plan-steps", "Cleared, then confirmed")), rule: "vzdc-rdu-pdc", say: says("The crew reads the text now. That takes up to a minute. If something is unclear, it calls you, and you answer by voice. If it calls nobody, it has accepted: " + orNone(p.SID) + ", and you see Confirmed up here. And one thing: if you change the plan from now on, the screen in the cockpit still has the old one. Then you have to call the crew.")})
}
