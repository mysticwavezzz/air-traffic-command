package academy

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// World is what a session needs from the program around it. A classroom has
// one without a shift.
type World interface {
	Now() time.Time // simulated
	// Where resolves a place that a mark names, or says why there is none.
	Where(a Act) (Mark, error)
	// Flight finds a callsign from one or from a name in the script: $next,
	// $bad, or $ and a case.
	Flight(ref string) string
	Chart(query string) (id string, ok bool)
	Rules(query string) []string // ids, the best first
	// State is what is on the student's screen, for a reader of text.
	State() map[string]any
	// Demo does the next thing a controller would do, as the student's
	// position but tagged as the instructor's, and says what it was.
	Demo(what string) (did string, err error)
	Pause(bool)
	Event(kind, what string) error
	Skills() map[string]any
}

// Line is something that was said or done in a session.
type Line struct {
	N    int       `json:"n"`
	At   time.Time `json:"at"`   // simulated
	Who  string    `json:"who"`  // instructor, student or system
	Kind string    `json:"kind"` // say, ask, answer, hint, tool, note or control
	Text string    `json:"text"`
	Cite []string  `json:"cite,omitempty"` // rules
	By   string    `json:"by,omitempty"`   // script or model
}

// Walk is a task that is shown or done one small step at a time.
type Walk struct {
	Title    string            `json:"title"`
	Callsign string            `json:"callsign,omitempty"`
	Steps    []string          `json:"steps"`           // their names
	At       int               `json:"at"`              // from 1
	Yours    bool              `json:"yours,omitempty"` // the student does it
	Waits    string            `json:"waits"`           // for the student to go on (next) or to do it (you), for a pilot, or for a gap on the frequency
	Words    string            `json:"words,omitempty"` // to be said on the radio
	Draft    map[string]string `json:"draft,omitempty"` // what the instructor has put into the flight plan editor
}

// Checkpoint is a moment to come back to.
type Checkpoint struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	At     time.Time `json:"at"`
	Ticks  int       `json:"ticks"`
	Inputs int       `json:"inputs"`
	Digest string    `json:"digest"`
	Step   int       `json:"step"`
	Marks  []Mark    `json:"marks,omitempty"`
	Desk   Desk      `json:"desk"`
}

// Session is a meeting with an instructor. It is not safe for concurrent use.
type Session struct {
	ID       string       `json:"id"`
	Attempt  string       `json:"attempt"`
	Module   string       `json:"module"`
	Exercise string       `json:"exercise,omitempty"`
	Mode     Mode         `json:"mode"`
	With     string       `json:"with"`
	Began    time.Time    `json:"began"`
	Revision int          `json:"revision"`
	Step     int          `json:"step"`    // the next one to be given
	Control  string       `json:"control"` // student or instructor
	Paused   bool         `json:"paused"`
	Desk     Desk         `json:"desk"`
	Marks    []Mark       `json:"marks"`
	Hidden   bool         `json:"hidden,omitempty"` // the student has the marks switched off
	Asked    string       `json:"asked,omitempty"`  // a question that waits
	Tries    int          `json:"tries,omitempty"`
	Saying   *Line        `json:"saying,omitempty"`  // what is to be spoken once the page shows Revision
	Shown    int          `json:"shown"`             // the last revision that the page says it shows
	Stopped  bool         `json:"stopped,omitempty"` // the voice was interrupted
	Lines    []Line       `json:"lines"`
	Spans    []Span       `json:"spans,omitempty"`
	Did      []string     `json:"did,omitempty"` // the changes of plans that the instructor made: callsign and number
	Points   []Checkpoint `json:"checkpoints,omitempty"`
	Ended    string       `json:"ended,omitempty"`
	Parent   string       `json:"parent,omitempty"`
	Walk     *Walk        `json:"walk,omitempty"` // a task that is taken step by step now
	// Thinking is while a language model looks for an answer, and Trouble why
	// it could not the last time.
	Thinking bool   `json:"thinking,omitempty"`
	Trouble  string `json:"trouble,omitempty"`

	did     map[string]Result // by request, so that one sent twice is done once
	recent  []time.Time       // calls of a model, for the limit
	clock   func() time.Time
	nextID  int
	helping time.Time
}

var (
	ErrExam  = errors.New("in an examination the instructor does not help")
	ErrEnded = errors.New("the session is over")
)

// Begin opens a session.
func Begin(id, attempt string, m *Module, x *Exercise, mode Mode, with string, now time.Time) *Session {
	s := &Session{ID: id, Attempt: attempt, Module: m.ID, Mode: mode, With: with, Began: now, Revision: 1, Control: "student", Marks: []Mark{}, Lines: []Line{}, did: map[string]Result{}, clock: time.Now, nextID: 1}
	if x != nil {
		s.Exercise = x.ID
	}
	return s
}

// Asking lets a model point at something, since the student has just asked.
func (s *Session) Asking() { s.helping = s.Began }

// Restore makes a session that was read from a file work again.
func (s *Session) Restore() {
	s.Thinking, s.Walk = false, nil
	s.did, s.clock, s.nextID = map[string]Result{}, time.Now, 1
	for _, m := range s.Marks {
		s.nextID = max(s.nextID, m.ID+1)
	}
}

func (s *Session) module() *Module { return The.Module(s.Module) }

func (s *Session) say(w World, who, kind, text, by string, cite ...string) *Line {
	l := Line{N: len(s.Lines) + 1, At: w.Now(), Who: who, Kind: kind, Text: text, By: by, Cite: cite}
	s.Lines = append(s.Lines, l)
	s.Revision++
	return &s.Lines[len(s.Lines)-1]
}

// speak has the instructor say something. It is heard once the page shows
// what goes with it.
func (s *Session) speak(w World, kind, text, by string, cite ...string) {
	l := *s.say(w, "instructor", kind, text, by, cite...)
	s.Saying, s.Stopped = &l, false
}

// Ack is the page saying that it shows a revision.
func (s *Session) Ack(revision int) {
	if revision <= s.Revision {
		s.Shown = max(s.Shown, revision)
	}
}

// Voice returns what may be spoken now, or nil: nothing before the page has
// drawn what is being talked about.
func (s *Session) Voice() *Line {
	if s.Saying == nil || s.Stopped || s.Shown < s.Revision {
		return nil
	}
	return s.Saying
}

// Hush stops the voice.
func (s *Session) Hush() {
	if s.Saying != nil {
		s.Stopped = true
	}
}

const (
	modelCalls = 6 // that a language model may make in
	modelTime  = 10 * time.Second
)

// Do carries out a tool.
func (s *Session) Do(w World, c Call) Result {
	if r, ok := s.did[c.RequestID]; ok && c.RequestID != "" {
		return r
	}
	r := Result{RequestID: c.RequestID, Status: "refused"}
	done := func() Result {
		r.Revision = s.Revision
		if c.RequestID != "" {
			s.did[c.RequestID] = r
		}
		return r
	}
	t, ok := Tools[c.Tool]
	switch {
	case s.Ended != "":
		r.Reason = ErrEnded.Error()
		return done()
	case c.SessionID != s.ID:
		r.Status, r.Reason = "stale", "that is another session"
		return done()
	case c.Mode != "" && c.Mode != s.Mode:
		r.Status, r.Reason = "stale", "the session is in mode "+string(s.Mode)
		return done()
	case !ok:
		r.Reason = fmt.Sprintf("there is no tool %q", c.Tool)
		return done()
	case s.Mode == Exam:
		r.Reason = ErrExam.Error()
		return done()
	case len(t.modes) > 0 && !slices.Contains(t.modes, s.Mode):
		r.Reason = fmt.Sprintf("%s is not for a session in mode %s", c.Tool, s.Mode)
		return done()
	case !t.reads && c.Revision != 0 && c.Revision < s.Revision-3:
		r.Status, r.Reason = "stale", "too much has happened since"
		return done()
	}
	if c.Actor == "model" {
		now := s.clock()
		s.recent = slices.DeleteFunc(s.recent, func(t time.Time) bool { return now.Sub(t) > modelTime })
		switch {
		case !t.model:
			r.Reason = c.Tool + " is not for a language model"
			return done()
		case len(s.recent) >= modelCalls:
			r.Reason = "too many at once"
			return done()
		case s.Mode == Independent && !t.reads && s.helping.IsZero():
			r.Reason = "nobody has asked for help"
			return done()
		}
		s.recent = append(s.recent, now)
	}
	a := Act{Tool: c.Tool, Args: c.Args}
	if err := Valid(a); err != nil {
		r.Reason = err.Error()
		return done()
	}
	seen, err := s.tool(w, a, c.Actor)
	if err != nil {
		r.Reason = err.Error()
		return done()
	}
	if !t.reads {
		s.Revision++
		s.say(w, "system", "tool", c.Tool, c.Actor)
	}
	r.Status, r.Observed = "success", seen
	return done()
}

func (s *Session) tool(w World, a Act, actor string) (map[string]any, error) {
	arg := a.Args
	mark := func(layer, shape string) (map[string]any, error) {
		if arg["callsign"] != "" {
			cs := w.Flight(arg["callsign"])
			if cs == "" {
				return nil, fmt.Errorf("there is no such flight now")
			}
			b := map[string]string{}
			for k, v := range arg {
				b[k] = v
			}
			b["callsign"], a.Args = cs, b
			arg = b
		}
		m, err := w.Where(a)
		if err != nil {
			return nil, err
		}
		m.ID, m.By, m.Layer, m.At, m.Label = s.nextID, "instructor", layer, w.Now(), arg["label"]
		if m.Shape == "" {
			m.Shape = shape
		}
		if arg["shape"] != "" {
			m.Shape = arg["shape"]
		}
		if actor == "student" {
			m.By = "student"
		}
		s.nextID++
		if len(s.Marks) >= 60 {
			s.Marks = s.Marks[1:]
		}
		s.Marks = append(s.Marks, m)
		return map[string]any{"mark": m}, nil
	}
	switch a.Tool {
	case "get_visible_state":
		return w.State(), nil
	case "get_lesson_context":
		m := s.module()
		return map[string]any{"module": m.ID, "title": m.Title, "goal": m.Goal, "step": s.Step, "steps": len(m.Steps), "mode": s.Mode, "control": s.Control, "limits": m.Limits}, nil
	case "get_trainee_competencies":
		return w.Skills(), nil
	case "look_up_rule", "find_reference":
		return map[string]any{"rules": w.Rules(arg["query"])}, nil
	case "find_chart":
		id, ok := w.Chart(arg["query"])
		if !ok {
			return nil, fmt.Errorf("no chart like %q", arg["query"])
		}
		return map[string]any{"chart": id}, nil
	case "open_chart":
		id, ok := w.Chart(arg["chart"])
		if !ok {
			return nil, fmt.Errorf("no chart %q", arg["chart"])
		}
		s.Desk.Chart, s.Desk.Panel = id, "charts"
	case "open_reference", "show_reference_card":
		rs := w.Rules(arg["rule"])
		if len(rs) == 0 {
			return nil, fmt.Errorf("no rule %q", arg["rule"])
		}
		s.Desk.Rule = rs[0]
		if a.Tool == "open_reference" {
			s.Desk.Panel = "references"
		}
	case "open_panel":
		s.Desk.Panel = arg["panel"]
	case "select_flight":
		cs := w.Flight(arg["callsign"])
		if cs == "" {
			return nil, fmt.Errorf("there is no such flight now")
		}
		s.Desk.Flight = cs
		return map[string]any{"callsign": cs}, nil
	case "scroll_to":
		s.Desk.Scroll = arg["element"]
	case "highlight_element":
		return mark("screen", "box")
	case "highlight_chart_region", "annotate_chart":
		id, ok := w.Chart(arg["chart"])
		if !ok {
			return nil, fmt.Errorf("no chart %q", arg["chart"])
		}
		s.Desk.Chart, s.Desk.Panel = id, "charts"
		return mark("chart", "box")
	case "annotate_map":
		return mark("map", "circle")
	case "clear_annotations":
		s.Marks = slices.DeleteFunc(s.Marks, func(m Mark) bool { return m.By == "instructor" || actor == "student" })
	case "save_annotation":
		return map[string]any{"marks": len(s.Marks)}, nil // the caller keeps them with a note
	case "ask_question":
		q := The.Question(arg["question"])
		if q == nil {
			return nil, fmt.Errorf("no question %q", arg["question"])
		}
		s.Asked, s.Tries = q.ID, 0
	case "start_demo":
		s.takes(w)
	case "demonstrate_step":
		if s.Control != "instructor" {
			return nil, errors.New("the student has the controls")
		}
		did, err := w.Demo(arg["what"])
		if err != nil {
			return nil, err
		}
		return map[string]any{"did": did}, nil
	case "relinquish_control":
		s.Reclaim(w)
	case "request_pause":
		s.Paused = true
		w.Pause(true)
	case "resume":
		s.Paused = false
		w.Pause(false)
	case "spawn_scenario_event":
		return nil, w.Event(arg["kind"], arg["what"])
	case "request_roleplay":
		return nil, errors.New("the pilots and the other controllers of the exercise play every part here")
	default: // reset_exercise, rewind_to_checkpoint and conclude_session need a new attempt
		return nil, fmt.Errorf("%s is for the program to do", a.Tool)
	}
	return map[string]any{"desk": s.Desk}, nil
}

// takes gives the instructor the controls.
func (s *Session) takes(w World) {
	if s.Control == "instructor" {
		return
	}
	s.Control = "instructor"
	s.Spans = append(s.Spans, Span{From: w.Now(), To: far, What: "demonstration"})
	s.say(w, "system", "control", s.With+" has the controls", "script")
}

// far is an end that has not come yet.
var far = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// Reclaim gives the student the controls, at once and whatever is going on.
func (s *Session) Reclaim(w World) {
	if s.Control != "instructor" {
		return
	}
	s.Control = "student"
	for i := range s.Spans {
		if s.Spans[i].To.Equal(far) && s.Spans[i].What == "demonstration" {
			s.Spans[i].To = w.Now()
		}
	}
	s.say(w, "system", "control", "you have the controls", "script")
}

// helps marks the next minute and a half as helped.
func (s *Session) helps(w World) {
	now := w.Now()
	s.helping = now
	if n := len(s.Spans); n > 0 && s.Spans[n-1].What == "help" && !now.After(s.Spans[n-1].To) {
		s.Spans[n-1].To = now.Add(90 * time.Second)
		return
	}
	s.Spans = append(s.Spans, Span{From: now, To: now.Add(90 * time.Second), What: "help"})
}

// Next goes on with the script: the next step is shown and said. done is true
// at its end.
func (s *Session) Next(w World) (done bool) {
	m := s.module()
	if s.Ended != "" || s.Mode == Exam {
		return true
	}
	if s.Asked != "" { // it is passed over
		s.Asked = ""
	}
	if s.Step >= len(m.Steps) {
		s.Saying = nil
		s.Revision++
		return true
	}
	st := m.Steps[s.Step]
	s.Step++
	s.give(w, st, false)
	return false
}

// Back repeats the step before, and Repeat the one that is on.
func (s *Session) Back(w World) {
	s.Step = max(0, s.Step-2)
	s.Next(w)
}

func (s *Session) Repeat(w World) {
	if s.Step == 0 || s.Mode == Exam {
		return
	}
	s.give(w, s.module().Steps[s.Step-1], true)
}

func (s *Session) give(w World, st Step, again bool) {
	s.Marks = slices.DeleteFunc(s.Marks, func(m Mark) bool { return m.By == "instructor" })
	s.Desk.Rule = "" // a rule stays only as long as it is talked about
	for _, a := range st.Do {
		s.Revision++
		if _, err := s.tool(w, a, "script"); err != nil {
			// It is said without the picture, and the log says why.
			s.say(w, "system", "note", a.Tool+": "+err.Error(), "script")
		}
	}
	if st.Ask != "" {
		s.Asked, s.Tries = st.Ask, 0
	}
	text := st.Say
	if st.Ask != "" {
		if q := The.Question(st.Ask); q != nil {
			text = strings.TrimSpace(text + " " + q.Text)
		}
	}
	s.speak(w, "say", text, "script", rulesIn(st)...)
}

func rulesIn(st Step) []string {
	var rs []string
	for _, a := range st.Do {
		if r := a.Args["rule"]; r != "" {
			rs = append(rs, r)
		}
	}
	return rs
}

// Answer takes an answer to the question that waits. After a second wrong
// one the instructor explains and goes on.
func (s *Session) Answer(w World, option int, words string) (right bool, err error) {
	if s.Mode == Exam {
		return false, ErrExam
	}
	q := The.Question(s.Asked)
	if q == nil {
		return false, errors.New("nothing was asked")
	}
	said := words
	if said == "" && option >= 0 && option < len(q.Options) {
		said = q.Options[option]
	}
	s.say(w, "student", "answer", said, "")
	if option < 0 && len(q.Options) > 0 && q.Choose(words) < 0 {
		s.speak(w, "say", "I'm not sure which one you mean. Say its number, please.", "script")
		return false, nil
	}
	if right = q.Grade(option, words); right {
		s.Asked = ""
		s.speak(w, "say", "That's right. "+q.Why, "script", q.Rule)
		return true, nil
	}
	s.Tries++
	if s.Tries >= 2 {
		s.Asked = ""
		text := "Not quite. "
		if len(q.Options) > 0 {
			text += "It is: " + strings.TrimSuffix(q.Options[q.Answer], ".") + ". "
		}
		s.speak(w, "say", text+q.Why, "script", q.Rule)
		return false, nil
	}
	s.speak(w, "say", "Not quite. Have another think, and look it up if you like.", "script")
	return false, nil
}

// Help is asked for by the student. In independent practice what follows for
// a while counts as helped; in an examination there is none.
func (s *Session) Help(w World, hint string, cite ...string) error {
	if s.Mode == Exam {
		return ErrExam
	}
	if s.Mode == Guided || s.Mode == Independent {
		s.helps(w)
	}
	s.speak(w, "hint", hint, "script", cite...)
	return nil
}

// Coach is the instructor speaking up without having been asked, which they
// only do in guided practice.
func (s *Session) Coach(w World, text string, cite ...string) bool {
	if s.Mode != Guided || s.Ended != "" {
		return false
	}
	s.helps(w)
	s.speak(w, "hint", text, "script", cite...)
	return true
}

// Replies is what the instructor answers, from a script or a model, to
// something the student said.
func (s *Session) Replies(w World, asked, text, by string, cite ...string) error {
	if s.Mode == Exam {
		return ErrExam
	}
	if asked != "" {
		s.say(w, "student", "answer", asked, "")
	}
	if s.Mode == Independent || s.Mode == Guided {
		s.helps(w)
	}
	s.speak(w, "say", text, by, cite...)
	return nil
}

// Announce is the instructor saying something that helps with nothing.
func (s *Session) Announce(w World, text string, cite ...string) {
	s.speak(w, "say", text, "script", cite...)
}

// Notes is a line for the log that nobody speaks.
func (s *Session) Notes(w World, text string) { s.say(w, "system", "control", text, "script") }

// Clean takes away what the instructor has marked.
func (s *Session) Clean() {
	s.Marks = slices.DeleteFunc(s.Marks, func(m Mark) bool { return m.By == "instructor" })
	s.Desk.Rule = ""
	s.Revision++
}

// Heard notes what the student said.
func (s *Session) Heard(w World, text string) { s.say(w, "student", "answer", text, "") }

// Draw is a mark by the student.
func (s *Session) Draw(w World, m Mark) (Mark, error) {
	if !slices.Contains([]string{"chart", "map"}, m.Layer) || len(m.Points) > 4000 || len(m.Label) > 200 {
		return m, errors.New("that cannot be drawn")
	}
	m.ID, m.By, m.At, m.Element, m.Callsign = s.nextID, "student", w.Now(), "", ""
	s.nextID++
	s.Marks = append(s.Marks, m)
	s.Revision++
	return m, nil
}

// Erase takes one mark away, or with 0 all of the student's.
func (s *Session) Erase(id int) {
	s.Marks = slices.DeleteFunc(s.Marks, func(m Mark) bool { return m.ID == id || id == 0 && m.By == "student" })
	s.Revision++
}

// Mark keeps a moment to come back to.
func (s *Session) Checkpoint(w World, title string, ticks, inputs int, digest string) Checkpoint {
	c := Checkpoint{ID: "C" + strconv.Itoa(len(s.Points)+1), Title: title, At: w.Now(), Ticks: ticks, Inputs: inputs, Digest: digest, Step: s.Step, Marks: slices.Clone(s.Marks), Desk: s.Desk}
	s.Points = append(s.Points, c)
	s.Revision++
	return c
}

// End closes it. An open demonstration or help ends with it.
func (s *Session) End(w World, why string) {
	if s.Ended != "" {
		return
	}
	now := w.Now()
	for i := range s.Spans {
		if s.Spans[i].To.After(now) {
			s.Spans[i].To = now
		}
	}
	s.Control, s.Saying, s.Asked, s.Walk, s.Ended = "student", nil, "", nil, why
	s.Revision++
}
