package ui

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

var errNoLesson = errors.New("no session with an instructor is going on")

// lessonState is what the windows show of a session with an instructor. In an
// examination it has no result, and the answers to questions are never in it.
type lessonState struct {
	ID       string         `json:"id"`
	Attempt  string         `json:"attempt"`
	Module   string         `json:"module"`
	Title    string         `json:"title"`
	Goal     string         `json:"goal"`
	Limits   string         `json:"limits,omitempty"`
	Exercise string         `json:"exercise,omitempty"`
	Brief    string         `json:"brief,omitempty"`
	Mode     academy.Mode   `json:"mode"`
	With     string         `json:"with"`
	Revision int            `json:"revision"`
	Step     int            `json:"step"`
	Steps    int            `json:"steps"`
	Control  string         `json:"control"`
	Paused   bool           `json:"paused"`
	Desk     academy.Desk   `json:"desk"`
	Marks    []academy.Mark `json:"marks"`
	Lines    []academy.Line `json:"lines"`
	Saying   *academy.Line  `json:"saying,omitempty"` // may be spoken now, since the page shows what goes with it
	Asked    *asked         `json:"asked,omitempty"`
	Walk     *academy.Walk  `json:"walk,omitempty"`
	Points   []moment       `json:"checkpoints"`
	Paper    *paper         `json:"paper,omitempty"`
	Assisted bool           `json:"assisted,omitempty"`
	Over     bool           `json:"over,omitempty"`     // the time of the exercise is up
	Thinking bool           `json:"thinking,omitempty"` // a language model looks for an answer
	Model    string         `json:"model"`              // off, local or cloud
}

type asked struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Options []string `json:"options,omitempty"`
}

type moment struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	At    time.Time `json:"at"`
}

type paper struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Kind      string  `json:"kind"`
	Pass      int     `json:"pass"`
	Questions []asked `json:"questions"` // of an oral one, only the one that is being asked
	Of        int     `json:"of"`
	Answered  int     `json:"answered"`
}

func (s *Server) lessonNow() *lessonState {
	l := s.g.Lesson
	if l == nil {
		return nil
	}
	m := academy.The.Module(l.Module)
	v := &lessonState{ID: l.ID, Attempt: l.Attempt, Module: l.Module, Title: m.Title, Goal: m.Goal, Limits: m.Limits, Exercise: l.Exercise, Mode: l.Mode, With: l.With, Revision: l.Revision,
		Step: l.Step, Steps: len(m.Steps), Control: l.Control, Paused: l.Session.Paused, Desk: l.Desk, Walk: l.Walk, Marks: slices.Clone(l.Marks), Saying: l.Voice(), Points: []moment{}, Thinking: l.Thinking, Model: "off"}
	if s.env.LLM.Cloud() {
		v.Model = "cloud"
	} else if s.env.LLM.On() {
		v.Model = "local"
	}
	if v.Marks == nil {
		v.Marks = []academy.Mark{}
	}
	if x := academy.The.Exercise(l.Exercise); x != nil && l.Mode != academy.Classroom {
		v.Title, v.Brief = x.Title, x.Brief
	}
	v.Lines = []academy.Line{}
	for _, x := range l.Lines {
		if x.Kind != "tool" && x.Kind != "note" {
			v.Lines = append(v.Lines, x)
		}
	}
	v.Lines = v.Lines[max(0, len(v.Lines)-30):]
	if q := academy.The.Question(l.Asked); q != nil {
		v.Asked = &asked{q.ID, q.Text, q.Options}
	}
	for _, c := range l.Points {
		v.Points = append(v.Points, moment{c.ID, c.Title, c.At})
	}
	if e, qs, n := l.Papers(); e != nil {
		v.Title, v.Goal, v.Limits = e.Title, "", ""
		v.Paper = &paper{ID: e.ID, Title: e.Title, Kind: e.Kind, Pass: e.Pass, Of: len(qs), Answered: n}
		if e.Kind == "oral" {
			qs = qs[n:min(n+1, len(qs))]
		}
		for _, q := range qs {
			v.Paper.Questions = append(v.Paper.Questions, asked{q.ID, q.Text, q.Options})
		}
	}
	v.Assisted = l.Mode == academy.Independent && len(l.Spans) > 0
	v.Over = s.g.Shift != nil && s.g.Shift.Over()
	return v
}

// clockwork does with the clock what the instructor wants. The caller holds
// s.mu.
func (s *Server) clockwork() {
	if s.g == nil || s.g.Lesson == nil {
		return
	}
	p := s.g.Lesson.Paused()
	switch {
	case p != nil && *p:
		if s.rate > 0 {
			s.before = s.rate
		}
		s.rate = 0
	case p != nil && s.rate == 0:
		s.rate = max(1, s.before)
	}
}

// brief is a module in a list.
type brief struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Minutes     int               `json:"minutes"`
	Difficulty  int               `json:"difficulty"`
	Facility    string            `json:"facility,omitempty"`
	Goal        string            `json:"goal"`
	Limits      string            `json:"limits,omitempty"`
	Unavailable string            `json:"unavailable,omitempty"`
	Status      string            `json:"status"`
	Progress    *academy.Progress `json:"progress,omitempty"`
	Practice    bool              `json:"practice"` // it has an exercise
	Demo        bool              `json:"demo"`
	Quiz        int               `json:"quiz"`
	Steps       int               `json:"steps"`
	Locked      string            `json:"locked,omitempty"` // why it cannot be practised yet
}

type check struct {
	ID        string           `json:"id"`
	Kind      string           `json:"kind"` // written, oral or practical
	Title     string           `json:"title"`
	Questions int              `json:"questions,omitempty"`
	Minutes   int              `json:"minutes,omitempty"`
	Pass      int              `json:"pass"`
	About     string           `json:"about,omitempty"`
	Best      *academy.Sitting `json:"best,omitempty"`
	Passed    bool             `json:"passed"`
}

type courseView struct {
	*academy.Course
	Status   string   `json:"status"`
	Missing  []string `json:"missing"`
	Teacher  string   `json:"teacher"`
	Examiner string   `json:"examiner"`
	Modules  []brief  `json:"modules"`
	Checks   []check  `json:"checks"`
}

// tried is an attempt in a list.
type tried struct {
	academy.Attempt
	Judged   none   `json:"judged,omitzero"` // left out: see the attempt itself
	Spans    none   `json:"spans,omitzero"`
	Title    string `json:"title"`
	Outcome  string `json:"outcome,omitempty"`
	Score    int    `json:"score"`
	Assisted bool   `json:"assisted"`
}

func titleOf(a academy.Attempt) string {
	if x := academy.The.Exercise(a.Exercise); x != nil {
		return x.Title
	}
	if m := academy.The.Module(a.Module); m != nil {
		return m.Title
	}
	return a.Module
}

// academyPage is everything about the student's training.
func (s *Server) academyPage(none) (any, error) {
	r := s.g.Academy
	type skill struct {
		academy.Competency
		*academy.Skill
	}
	type held struct {
		academy.Held
		Title string `json:"title"`
		Like  string `json:"like"`
		Kind  string `json:"kind"`
	}
	type solo struct {
		academy.Solo
		Active bool `json:"active"`
	}
	v := struct {
		Version  string                `json:"version"`
		Notice   string                `json:"notice"`
		Mode     string                `json:"mode"`
		Now      time.Time             `json:"now"`
		Next     *academy.Suggestion   `json:"next,omitempty"`
		Courses  []courseView          `json:"courses"`
		Skills   []skill               `json:"skills"`
		Held     []held                `json:"held"`
		Exams    []academy.Sitting     `json:"exams"`
		Solos    []solo                `json:"solos"`
		Attempts []tried               `json:"attempts"`
		Notes    []academy.Note        `json:"notes"`
		Booked   []academy.Appointment `json:"booked"`
		Staff    []academy.Person      `json:"staff"`
		Titles   map[string]string     `json:"titles"` // of modules, exercises, examinations and competencies
	}{Version: academy.The.Version, Notice: academy.The.Notice, Mode: string(s.g.Profile.Mode), Now: s.now(), Next: r.Suggest(), Courses: []courseView{}, Skills: []skill{}, Held: []held{}, Exams: []academy.Sitting{},
		Solos: []solo{}, Attempts: []tried{}, Notes: []academy.Note{}, Booked: []academy.Appointment{}, Staff: academy.Staff, Titles: map[string]string{}}
	for i := range academy.The.Courses {
		st := r.Course(academy.The.Courses[i].ID)
		c := courseView{Course: st.Course, Status: st.Status, Missing: append([]string{}, st.Missing...), Teacher: st.Teacher, Examiner: st.Examiner, Modules: []brief{}, Checks: []check{}}
		for _, x := range st.Modules {
			m := x.Module
			b := brief{ID: m.ID, Title: m.Title, Minutes: m.Minutes, Difficulty: m.Difficulty, Facility: m.Facility, Goal: m.Goal, Limits: m.Limits, Unavailable: m.Unavailable, Status: x.Status, Progress: x.Progress,
				Practice: m.Exercise != "", Demo: m.Demo != "", Quiz: len(m.Quiz), Steps: len(m.Steps)}
			if m.Exercise != "" {
				if err := r.MayTake(m, academy.Guided); err != nil {
					b.Locked = err.Error()
				}
			}
			c.Modules = append(c.Modules, b)
			v.Titles[m.ID] = m.Title
		}
		for _, id := range []string{st.Course.Written, st.Course.Oral} {
			if e := academy.The.Exam(id); e != nil {
				best := st.Written
				if e.Kind == "oral" {
					best = st.Oral
				}
				c.Checks = append(c.Checks, check{ID: e.ID, Kind: e.Kind, Title: e.Title, Questions: e.Questions, Pass: e.Pass, Best: best, Passed: best != nil && best.Passed})
				v.Titles[e.ID] = e.Title
			}
		}
		for _, id := range st.Course.Skills {
			x := academy.The.Exercise(id)
			c.Checks = append(c.Checks, check{ID: id, Kind: "practical", Title: x.Title, Minutes: x.Minutes, Pass: x.Score, About: x.Brief, Passed: slices.Contains(st.Skills, id)})
		}
		v.Courses = append(v.Courses, c)
	}
	for i := range academy.The.Exercises {
		v.Titles[academy.The.Exercises[i].ID] = academy.The.Exercises[i].Title
	}
	for _, c := range academy.The.Competencies {
		v.Titles[c.ID] = c.Title
		if k := r.Skills[c.ID]; k != nil {
			v.Skills = append(v.Skills, skill{c, k})
		}
	}
	for _, h := range r.Held {
		if a := academy.The.Award(h.Award); a != nil {
			v.Held = append(v.Held, held{h, a.Title, a.Like, a.Kind})
		}
	}
	for _, x := range r.Solos {
		v.Solos = append(v.Solos, solo{x, x.Ended == "" && x.Until.After(v.Now)})
	}
	v.Exams = append(v.Exams, r.Exams...)
	slices.Reverse(v.Exams)
	for i := len(r.Attempts) - 1; i >= 0 && len(v.Attempts) < 100; i-- {
		a := r.Attempts[i]
		t := tried{Attempt: a, Title: titleOf(a), Assisted: len(a.Spans) > 0}
		if a.Judged != nil {
			t.Outcome, t.Score = a.Judged.Outcome, a.Judged.Score
		}
		v.Attempts = append(v.Attempts, t)
	}
	v.Notes = append(v.Notes, r.Notes...)
	slices.Reverse(v.Notes)
	for _, b := range r.Booked {
		if b.State == "booked" {
			v.Booked = append(v.Booked, b)
		}
	}
	return v, nil
}

// card is a rule for somebody to read, with where it is from.
type card struct {
	ID      string        `json:"id"`
	Title   string        `json:"title"`
	Text    string        `json:"text"`
	Source  string        `json:"source"`
	Section string        `json:"section,omitempty"`
	Edition string        `json:"edition,omitempty"`
	URL     string        `json:"url,omitempty"`
	Status  policy.Status `json:"status"`
	Checked bool          `json:"checked"` // the simulation judges it
	InForce bool          `json:"in_force"`
	Why     string        `json:"why,omitempty"`
}

func cardOf(id string, at time.Time) *card {
	r := policy.ByID(id)
	if r == nil {
		return nil
	}
	as, ok, why := r.On(at)
	if !ok {
		as = *r
	}
	return &card{ID: r.ID, Title: as.Title, Text: as.Summary, Source: as.Source, Section: as.Section, Edition: as.Edition, URL: as.URL, Status: as.Status, Checked: as.Enforced, InForce: ok, Why: why}
}

func (s *Server) ruleCard(q byID) (any, error) {
	at := s.now()
	if s.g.Shift != nil {
		at = s.g.Shift.Now()
	}
	if c := cardOf(q.ID, at); c != nil {
		return c, nil
	}
	return nil, errors.New("no such rule")
}

// academyModule is one module with its quiz, whose answers stay here.
func (s *Server) academyModule(q byID) (any, error) {
	m := academy.The.Module(q.ID)
	if m == nil {
		return nil, errors.New("no such module")
	}
	type wanted struct {
		What  string `json:"what"`
		Least int    `json:"least"`
	}
	v := struct {
		ID        string   `json:"id"`
		Title     string   `json:"title"`
		Goal      string   `json:"goal"`
		Limits    string   `json:"limits,omitempty"`
		Rules     []*card  `json:"rules"`
		Charts    []string `json:"charts"`
		Quiz      []asked  `json:"quiz"`
		Brief     string   `json:"brief,omitempty"` // of the exercise
		Minutes   int      `json:"minutes,omitempty"`
		Score     int      `json:"score,omitempty"`
		Shows     []wanted `json:"shows"` // what has to be seen in it
		Solutions string   `json:"solutions,omitempty"`
	}{ID: m.ID, Title: m.Title, Goal: m.Goal, Limits: m.Limits, Rules: []*card{}, Charts: append([]string{}, m.Charts...), Quiz: []asked{}, Shows: []wanted{}}
	for _, id := range m.Rules {
		if c := cardOf(id, s.now()); c != nil {
			v.Rules = append(v.Rules, c)
		}
	}
	for _, id := range m.Quiz {
		if x := academy.The.Question(id); x != nil {
			v.Quiz = append(v.Quiz, asked{x.ID, x.Text, x.Options})
		}
	}
	if x := academy.The.Exercise(m.Exercise); x != nil {
		v.Brief, v.Minutes, v.Score, v.Solutions = x.Brief, x.Minutes, x.Score, x.Solutions
		for _, k := range x.Shows {
			v.Shows = append(v.Shows, wanted{k.What, k.Least})
		}
	}
	return v, nil
}

func (s *Server) attempt(q byID) (any, error) {
	i := slices.IndexFunc(s.g.Academy.Attempts, func(a academy.Attempt) bool { return a.ID == q.ID })
	if i < 0 {
		return nil, errors.New("no such session")
	}
	a := s.g.Academy.Attempts[i]
	at := map[string]string{} // titles of the competencies
	for _, c := range academy.The.Competencies {
		at[c.ID] = c.Title
	}
	return map[string]any{"attempt": a, "title": titleOf(a), "competencies": at}, nil
}

func (s *Server) teach(q struct {
	Module string       `json:"module"`
	Mode   academy.Mode `json:"mode"`
}) (any, error) {
	l, err := s.g.Teach(q.Module, q.Mode)
	return s.met(l, err)
}

func (s *Server) checkRide(q struct {
	Course   string `json:"course"`
	Exercise string `json:"exercise"`
}) (any, error) {
	l, err := s.g.Check(q.Course, q.Exercise)
	return s.met(l, err)
}

func (s *Server) paper(q byID) (any, error) {
	l, err := s.g.Paper(q.ID)
	return s.met(l, err)
}

func (s *Server) met(l *game.Lesson, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	s.started()
	s.before = 1
	_ = l.Paused()
	v := map[string]any{"id": l.ID, "shift": s.g.Shift != nil}
	if s.g.Shift != nil {
		v["positions"] = s.g.Shift.Positions
	}
	return v, nil
}

func (s *Server) handIn(q struct {
	Answers []int `json:"answers"`
}) (any, error) {
	return s.done(s.g.HandIn(q.Answers))
}

// done is the end of a session. There may be more of an oral examination, and
// then there is no result yet.
func (s *Server) done(d *game.Done, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if d == nil {
		return none{}, nil
	}
	s.rate, s.trouble = 0, ""
	s.office++
	return d, nil
}

func (s *Server) moduleQuiz(q struct {
	Module  string `json:"module"`
	Answers []int  `json:"answers"`
}) (any, error) {
	p, wrong, err := s.g.Quiz(q.Module, q.Answers)
	if err != nil {
		return nil, err
	}
	return map[string]any{"percent": p, "wrong": wrong, "passed": p >= 80}, nil
}

func (s *Server) endorse(q struct {
	Kind string `json:"kind"`
}) (any, error) {
	return none{}, s.g.Endorse(q.Kind)
}

func (s *Server) book(q struct {
	Module string       `json:"module"`
	Mode   academy.Mode `json:"mode"`
	Hours  float64      `json:"hours"`
	Cancel int          `json:"cancel"`
}) (any, error) {
	if q.Cancel != 0 {
		return none{}, s.g.Unbook(q.Cancel)
	}
	if !(q.Hours >= 0 && q.Hours <= 24*14) {
		return nil, errors.New("within two weeks")
	}
	return none{}, s.g.Book(q.Module, q.Mode, time.Duration(q.Hours*float64(time.Hour)))
}

func (s *Server) keepNote(q struct {
	Text  string `json:"text"`
	Marks bool   `json:"marks"`
}) (any, error) {
	return none{}, s.g.Keep(q.Text, q.Marks)
}

func (s *Server) forget(q struct {
	What string `json:"what"`
	ID   string `json:"id"`
}) (any, error) {
	return none{}, s.g.Forget(q.What, q.ID)
}

// academyExport is the whole record, for the person it is about to keep.
func (s *Server) academyExport(none) (any, error) { return s.g.Academy, nil }

func (s *Server) discuss(q struct {
	Attempt string `json:"attempt"`
	Text    string `json:"text"`
}) (any, error) {
	text, cite, err := s.g.Discuss(q.Attempt, q.Text)
	if err != nil {
		return nil, err
	}
	return map[string]any{"text": text, "cite": append([]string{}, cite...)}, nil
}

// instructor is what the student does with the buttons of the lesson.
func (s *Server) instructor(q struct {
	Do       string        `json:"do"`
	Revision int           `json:"revision"`
	Option   int           `json:"option"`
	ID       int           `json:"id"`
	Point    string        `json:"checkpoint"`
	Chart    string        `json:"chart"`
	Mark     *academy.Mark `json:"mark"`
	Callsign string        `json:"callsign"`
	Field    string        `json:"field"`
	Value    string        `json:"value"`
}) (any, error) {
	l := s.g.Lesson
	if l == nil {
		return nil, errNoLesson
	}
	defer s.clockwork()
	var err error
	switch q.Do {
	case "shown": // the page has drawn a revision
		l.Ack(q.Revision)
	case "next":
		l.Forward()
	case "back":
		l.Backward()
	case "repeat":
		l.Again()
	case "answer":
		err = l.Reply(q.Option)
	case "hint":
		err = l.Hint()
	case "take":
		l.Take()
	case "give":
		err = l.Give()
	case "teach":
		err = l.Guide()
	case "draft": // something was put into the flight plan editor
		l.Drafted(q.Callsign, q.Field, q.Value)
	case "hush":
		l.Hush()
	case "pause":
		s.pauses(true)
	case "resume":
		s.pauses(false)
	case "draw":
		if q.Mark == nil {
			return nil, badRequest{errors.New("nothing was drawn")}
		}
		err = l.Sketch(*q.Mark)
	case "erase":
		l.Erase(q.ID)
	case "chart": // the student opens one
		l.Desk.Chart = q.Chart
		l.Revision++
	case "rewind":
		if _, err = s.g.Rewind(q.Point); err == nil {
			s.started()
			s.before = 1
			return map[string]any{"id": s.g.Shift.ID, "positions": s.g.Shift.Positions}, nil
		}
	case "end":
		return s.done(s.g.Conclude("ended by the student"))
	default:
		return nil, badRequest{fmt.Errorf("the instructor cannot %q", q.Do)}
	}
	if err != nil {
		return nil, err
	}
	return none{}, nil
}

func (s *Server) pauses(yes bool) {
	switch {
	case s.g.Shift == nil || s.g.Lesson.Mode == academy.Classroom:
	case yes:
		s.before, s.rate = max(1, s.rate), 0
	case s.rate == 0:
		s.rate = max(1, s.before)
	}
	s.g.Lesson.Session.Paused = yes
	s.g.Lesson.Revision++
}

// chartList are the charts of an airport and of what cycle they are.
func (s *Server) chartList(q byID) (any, error) {
	if q.ID == "" {
		q.ID = "KRDU"
		if s.g != nil && s.g.Shift != nil {
			q.ID = s.g.Shift.F.ID
		}
	}
	type line struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Kind   string `json:"kind"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	v := struct {
		Airport   string `json:"airport"`
		Cycle     string `json:"cycle"`
		Effective string `json:"effective"`
		Until     string `json:"until"`
		Publisher string `json:"publisher"`
		Charts    []line `json:"charts"`
	}{Airport: q.ID, Charts: []line{}}
	if c := facility.ChartsOf(q.ID); c != nil {
		v.Cycle, v.Effective, v.Until, v.Publisher = c.Cycle, c.Effective, c.Until, c.Publisher
		for _, x := range c.Charts {
			v.Charts = append(v.Charts, line{x.ID, x.Title, x.Kind, x.Width, x.Height})
		}
	}
	return v, nil
}

func (s *Server) chartPicture(w http.ResponseWriter, r *http.Request) {
	c := facility.ChartsOf(r.PathValue("facility"))
	if c == nil {
		http.NotFound(w, r)
		return
	}
	b, err := c.Picture(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(b)
}

// procedures is what the facility's own documents say about departures.
func (s *Server) procedures(none) (any, error) {
	l := s.g.Shift.F.Local()
	if l == nil {
		return nil, errors.New("there are no local procedures as data for this airport")
	}
	return l, nil
}

// planOf is the part of a flight plan that delivery works with. What is wrong
// with it is for the controller to find.
type planOf struct {
	Rules   string             `json:"rules"`
	Equip   string             `json:"equip"`
	SID     string             `json:"sid"`
	Route   string             `json:"route"` // after the departure procedure
	Remarks string             `json:"remarks,omitempty"`
	Pattern bool               `json:"pattern,omitempty"`
	Freqs   []string           `json:"freqs"`
	Given   *fpl.Plan          `json:"given,omitempty"` // what the crew was cleared for
	Stale   []fpl.Change       `json:"stale"`           // what has changed since
	Amended []engine.Amendment `json:"amended"`
	Digital string             `json:"digital,omitempty"` // the text that a data link would send
}

func (s *Server) planOf(f *engine.Flight) *planOf {
	g := s.g.Shift
	if g.F.Local() == nil || !f.Departure || f.Phase != engine.Preflight {
		return nil
	}
	p := g.Plan(f)
	v := &planOf{Rules: p.Rules, Equip: p.Equip, SID: p.SID, Route: p.Route, Remarks: p.Remarks, Pattern: p.Pattern, Freqs: g.DepartureFrequencies(f), Given: f.Given, Stale: append([]fpl.Change{}, g.Stale(f)...), Amended: append([]engine.Amendment{}, f.Amended...)}
	if l := s.g.Lesson; l != nil {
		for i, a := range v.Amended { // what the instructor did at the student's position
			if a.By == g.Player && (slices.Contains(l.Did, fmt.Sprint(f.Callsign, " ", i)) || slices.ContainsFunc(l.Spans, func(x academy.Span) bool {
				return x.What == "demonstration" && a.At.After(x.From) && a.At.Before(x.To)
			})) {
				v.Amended[i].By = l.With
			}
		}
	}
	if g.F.Local().PDC && p.Rules == "IFR" {
		v.Digital = g.PDCText(f)
	}
	return v
}

// ask is a question or an answer to the instructor in writing, for whoever
// has no microphone, and instructorVoice the same by voice. Neither can ever
// reach the radio.
func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		reply(w, http.StatusUnsupportedMediaType, problem{"not JSON", "not_json"})
		return
	}
	var q struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q); err != nil {
		reply(w, http.StatusBadRequest, problem{"nothing was said", "invalid"})
		return
	}
	s.converse(w, r, q.Text, time.Now(), 0, "")
}

// spokenTo is what became of something said to the instructor.
type spokenTo struct {
	Heard      string     `json:"heard"`
	OK         bool       `json:"ok"`
	Why        string     `json:"why,omitempty"`
	Done       *game.Done `json:"done,omitempty"`        // the examination is over
	Recognized int        `json:"recognized_ms"`         // from the key being let go
	Answered   int        `json:"answered_ms,omitempty"` // to the text of the answer
	By         string     `json:"by,omitempty"`          // script or model
	Repaired   bool       `json:"repaired,omitempty"`    // the model's first answer could not be used
}

func (s *Server) converse(w http.ResponseWriter, r *http.Request, words string, from time.Time, recognized int, session string) {
	s.mu.Lock()
	if s.g == nil || s.g.Lesson == nil || session != "" && s.g.Lesson.ID != session {
		s.mu.Unlock()
		refuse(w, http.StatusConflict, "no_lesson", errNoLesson)
		return
	}
	g := s.g
	if s.asking != nil {
		s.asking() // the question before is not waited for any more
		s.asking, g.Lesson.Thinking = nil, false
	}
	o, d, err := g.Talk(words)
	s.clockwork()
	out := spokenTo{Heard: words, OK: err == nil, Done: d, Recognized: recognized, By: "script"}
	if d != nil {
		s.rate = 0
		s.office++
	}
	if err != nil {
		out.Why = err.Error()
	}
	if o == nil {
		out.Answered = int(time.Since(from) / time.Millisecond)
		s.publish()
		s.mu.Unlock()
		reply(w, http.StatusOK, out)
		return
	}
	// The model takes its time. Everything else goes on.
	ctx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
	defer stop()
	s.asking = stop
	s.publish()
	s.mu.Unlock()
	a, err := o.Answer(ctx, s.env.LLM)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.g != g || errors.Is(ctx.Err(), context.Canceled) {
		out.OK, out.Why = false, "another question came first"
		reply(w, http.StatusOK, out)
		return
	}
	s.asking = nil
	g.Answered(o, a, err)
	if err == nil {
		out.By, out.Repaired = "model", a.Repaired
	}
	out.Answered = int(time.Since(from) / time.Millisecond)
	s.clockwork()
	s.publish()
	reply(w, http.StatusOK, out)
}

// instructorVoice is what was said while the instructor's own key was down.
func (s *Server) instructorVoice(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		reply(w, http.StatusUnsupportedMediaType, problem{"not audio", "invalid"})
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, longest))
	if err != nil {
		reply(w, http.StatusRequestEntityTooLarge, problem{"that was more than half a minute", "too_long"})
		return
	}
	released := time.Now().Add(-tail)
	audio := make([]int16, len(b)/2)
	for i := range audio {
		audio[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	clear(b)
	defer clear(audio)
	// The session is the one in which the key went down.
	session := r.URL.Query().Get("session")
	s.mu.Lock()
	mic, listens := s.voice.mic, s.voice.Listens
	here := s.g != nil && s.g.Lesson != nil && s.g.Lesson.ID == session
	s.voice.heard = &capture{call: aside}
	s.mu.Unlock()
	switch {
	case !here:
		refuse(w, http.StatusConflict, "no_lesson", errNoLesson)
		return
	case !listens:
		reply(w, http.StatusConflict, problem{"speech recognition is not installed", "no_speech"})
		return
	}
	if err := mic.Press(); err != nil {
		refuse(w, http.StatusConflict, "failed", err)
		return
	}
	mic.Feed(audio)
	h := <-mic.Release()
	took := int(time.Since(released) / time.Millisecond)
	why := ""
	switch {
	case h.Err != nil:
		why = h.Err.Error()
	case h.Cancelled:
		why = "the button was not held long enough"
	case h.Text == "":
		why = "nothing was understood"
	}
	if why != "" {
		reply(w, http.StatusOK, spokenTo{Why: why, Recognized: took})
		return
	}
	s.converse(w, r, radio.Tidy(h.Text), released, took, session)
}

// aside is the number of a call that is none: words to the instructor.
const aside = -1
