package academy

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// Record is what the academy knows about a trainee. It is kept with the save,
// can be exported and can be deleted by the person it is about.
type Record struct {
	Schema     int                  `json:"schema"`
	Curriculum string               `json:"curriculum"`
	Modules    map[string]*Progress `json:"modules"`
	Skills     map[string]*Skill    `json:"skills"` // by competency
	Exams      []Sitting            `json:"exams,omitempty"`
	Held       []Held               `json:"held,omitempty"`
	Solos      []Solo               `json:"solos,omitempty"`
	Attempts   []Attempt            `json:"attempts,omitempty"`
	Notes      []Note               `json:"notes,omitempty"`
	Booked     []Appointment        `json:"booked,omitempty"`
	Alerts     []string             `json:"alerts,omitempty"` // to the training administrator
	Next       int                  `json:"next"`             // number for attempts, sittings and appointments
	// Free is the record of a sandbox: everything is open in any order, and
	// nothing is awarded.
	Free bool `json:"free,omitempty"`
}

type Progress struct {
	Taught      time.Time `json:"taught,omitzero"`
	Quiz        int       `json:"quiz"` // best, in percent
	Demo        int       `json:"demo,omitempty"`
	Guided      int       `json:"guided,omitempty"`
	Independent int       `json:"independent,omitempty"` // satisfactory ones
	Failed      int       `json:"failed,omitempty"`      // unsatisfactory since the last satisfactory one
	Seen        int       `json:"seen,omitempty"`        // how far a lesson was left
	Last        time.Time `json:"last,omitzero"`
}

// Skill is how often a competency was shown. Practice with help is counted
// by itself and qualifies for nothing.
type Skill struct {
	Shown    int       `json:"shown"`
	Assisted int       `json:"assisted,omitempty"`
	Errors   int       `json:"errors,omitempty"`
	Recent   []bool    `json:"recent,omitempty"` // the last sessions that had to do with it
	Last     time.Time `json:"last,omitzero"`
}

// Sitting is one examination.
type Sitting struct {
	ID       string    `json:"id"`
	Exam     string    `json:"exam"`
	Kind     string    `json:"kind"`
	At       time.Time `json:"at"`
	Percent  int       `json:"percent"`
	Passed   bool      `json:"passed"`
	Wrong    []string  `json:"wrong,omitempty"` // competencies to look at again, not the questions
	Examiner string    `json:"examiner,omitempty"`
	Attempt  string    `json:"attempt,omitempty"`
	Void     string    `json:"void,omitempty"` // why it does not count
}

type Held struct {
	Award string    `json:"award"`
	At    time.Time `json:"at"`
	By    string    `json:"by"`
	How   string    `json:"how"` // earned, or transferred from an earlier version
}

// Solo lets a student work a position alone before the check, for a time.
type Solo struct {
	Kind     string    `json:"kind"` // of position
	From     time.Time `json:"from"`
	Until    time.Time `json:"until"`
	Extended int       `json:"extended,omitempty"`
	Ended    string    `json:"ended,omitempty"`
}

// Attempt is one session at an exercise. A rewound session goes on as a new
// attempt with the old one as its parent; both are kept.
type Attempt struct {
	ID        string    `json:"id"`
	Module    string    `json:"module"`
	Exercise  string    `json:"exercise"`
	Mode      Mode      `json:"mode"`
	Session   string    `json:"session,omitempty"` // for the replay
	Parent    string    `json:"parent,omitempty"`
	At        time.Time `json:"at"`
	Minutes   int       `json:"minutes"`
	With      string    `json:"with"` // the instructor or examiner
	Judged    *Judged   `json:"judged,omitempty"`
	Spans     []Span    `json:"spans,omitempty"`
	Abandoned string    `json:"abandoned,omitempty"`
}

// Note is written by the student or kept by an instructor for them to read.
type Note struct {
	ID     int       `json:"id"`
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Module string    `json:"module,omitempty"`
	Text   string    `json:"text"`
	Drawn  []Mark    `json:"drawn,omitempty"` // annotations that go with it
	Chart  string    `json:"chart,omitempty"`
}

// Appointment is a session that is booked. Nobody has to wait for one.
type Appointment struct {
	ID     int       `json:"id"`
	Module string    `json:"module"`
	Mode   Mode      `json:"mode"`
	With   string    `json:"with"`
	At     time.Time `json:"at"`
	State  string    `json:"state"` // booked, done, cancelled
}

var (
	ErrLocked = errors.New("not open yet")
	ErrBad    = errors.New("that does not work")
)

// NewRecord begins one.
func NewRecord() *Record {
	return &Record{Schema: 1, Curriculum: The.Version, Modules: map[string]*Progress{}, Skills: map[string]*Skill{}, Next: 1}
}

// Fix fills in what an older file has not.
func (r *Record) Fix() {
	if r.Modules == nil {
		r.Modules = map[string]*Progress{}
	}
	if r.Skills == nil {
		r.Skills = map[string]*Skill{}
	}
	r.Schema, r.Next = 1, max(r.Next, 1)
}

func (r *Record) number() int { r.Next++; return r.Next - 1 }

// Progress of a module; it is made if there is none.
func (r *Record) Progress(module string) *Progress {
	p := r.Modules[module]
	if p == nil {
		p = &Progress{}
		r.Modules[module] = p
	}
	return p
}

func (r *Record) Holds(award string) bool {
	return slices.ContainsFunc(r.Held, func(h Held) bool { return h.Award == award })
}

// Staff are the made-up people of the training department. Who teaches a
// stage does not examine it.
type Person struct {
	Name string `json:"name"`
	Role string `json:"role"` // instructor, mentor, administrator or facility engineer
	Text string `json:"text"` // how they are
}

// The names are made up. Nobody here is meant to be anyone on a real network.
var Staff = []Person{
	{"Morgan Ellery", "instructor", "Patient and exact. Likes to start from the chart."},
	{"Devon Marsh", "mentor", "Works through things step by step and lets you try early."},
	{"Quinn Halloran", "instructor", "Calm, says little, and sees everything."},
	{"Avery Stroud", "mentor", "Radar person. Talks about where aircraft will be, not where they are."},
	{"Rowan Castellane", "administrator", "Runs the training department and signs endorsements."},
	{"Skyler Bright", "facility engineer", "Keeps the maps and the procedures up to date."},
}

// Teacher is who teaches a course, and Examiner who checks it.
func Teacher(course string) string {
	return map[string]string{"obs": "Morgan Ellery", "s1": "Devon Marsh", "s2": "Devon Marsh", "s3": "Avery Stroud", "c1": "Avery Stroud"}[course]
}

func (r *Record) teacher(course string) string {
	if t := Teacher(course); t != "" {
		return t
	}
	return "Morgan Ellery"
}

// Examiner is somebody qualified who has not taught this student the course.
func (r *Record) Examiner(course string) string {
	taught := map[string]bool{r.teacher(course): true}
	for _, a := range r.Attempts {
		if m := The.Module(a.Module); m != nil && m.Course == course && a.Mode != Exam {
			taught[a.With] = true
		}
	}
	for _, p := range []Person{Staff[2], Staff[0]} {
		if !taught[p.Name] {
			return p.Name
		}
	}
	return Staff[4].Name
}

// State is where somebody stands with a course.
type State struct {
	Course   *Course  `json:"course"`
	Status   string   `json:"status"` // qualified, ready for check, in training, open, locked, endorsement only, unavailable
	Missing  []string `json:"missing,omitempty"`
	Modules  []MState `json:"modules"`
	Written  *Sitting `json:"written,omitempty"` // the best
	Oral     *Sitting `json:"oral,omitempty"`
	Skills   []string `json:"skills_passed,omitempty"`
	Teacher  string   `json:"teacher"`
	Examiner string   `json:"examiner"`
}

type MState struct {
	Module   *Module   `json:"module"`
	Progress *Progress `json:"progress,omitempty"`
	Status   string    `json:"status"` // required, taught, demonstrated, complete, unavailable
}

// Complete says whether a module is done: its lesson, its quiz, and once by
// oneself if it has an exercise.
func (r *Record) Complete(m *Module) bool {
	p := r.Modules[m.ID]
	switch {
	case m.Unavailable != "":
		return true // nobody can be asked for it
	case p == nil:
		return false
	case p.Taught.IsZero() || len(m.Quiz) > 0 && p.Quiz < 80:
		return false
	}
	return m.Exercise == "" || p.Independent > 0
}

// best is the latest passed sitting of an exam, or else the latest.
func (r *Record) best(exam string) *Sitting {
	var out *Sitting
	for i := range r.Exams {
		if x := &r.Exams[i]; x.Exam == exam && (out == nil || !out.Passed || x.Passed) {
			out = x
		}
	}
	return out
}

func (r *Record) passedExam(exam string) bool { s := r.best(exam); return s != nil && s.Passed }

// Course returns the state of one.
func (r *Record) Course(id string) State {
	c := The.Course(id)
	s := State{Course: c, Teacher: r.teacher(id), Examiner: r.Examiner(id)}
	if c == nil {
		return s
	}
	begun := false
	for _, m := range The.Of(id) {
		x := MState{Module: m, Progress: r.Modules[m.ID], Status: "required"}
		p := x.Progress
		switch {
		case m.Unavailable != "":
			x.Status = "unavailable"
		case r.Complete(m):
			x.Status = "complete"
		case p != nil && p.Independent > 0:
			x.Status = "demonstrated"
		case p != nil && !p.Taught.IsZero():
			x.Status = "taught"
		}
		begun = begun || p != nil
		if x.Status != "complete" && x.Status != "unavailable" {
			s.Missing = append(s.Missing, "module: "+m.Title)
		}
		s.Modules = append(s.Modules, x)
	}
	for _, q := range c.Requires {
		o := The.Course(q)
		if o.Rating != "" && !r.Holds(o.Rating) {
			s.Missing = append([]string{"course: " + o.Title}, s.Missing...)
		}
	}
	s.Written, s.Oral = r.best(c.Written), r.best(c.Oral)
	for _, k := range c.Skills {
		if r.passedExam(k) {
			s.Skills = append(s.Skills, k)
		}
	}
	ready := len(s.Missing) == 0
	if c.Written != "" && !r.passedExam(c.Written) {
		s.Missing = append(s.Missing, "written examination")
	}
	if c.Oral != "" && !r.passedExam(c.Oral) {
		s.Missing = append(s.Missing, "oral examination")
	}
	for _, k := range c.Skills {
		if !r.passedExam(k) {
			s.Missing = append(s.Missing, "practical: "+The.Exercise(k).Title)
		}
	}
	switch locked := r.locked(c); {
	case c.Unavailable != "":
		s.Status, s.Missing = "unavailable", []string{c.Unavailable}
	case c.Rating != "" && r.Holds(c.Rating) || c.Rating == "" && ready && !locked && c.Written == "":
		s.Status, s.Missing = "qualified", nil
	case locked:
		s.Status = "locked"
	case ready:
		s.Status = "ready for check"
	case begun:
		s.Status = "in training"
	default:
		s.Status = "open"
	}
	return s
}

func (r *Record) locked(c *Course) bool {
	if r.Free {
		return false
	}
	return slices.ContainsFunc(c.Requires, func(q string) bool {
		o := The.Course(q)
		return o != nil && o.Rating != "" && !r.Holds(o.Rating)
	})
}

// MayTake says why a module may not be taken in a mode yet, or nil. Lessons
// can be read ahead; practice needs the course to be open, and the check
// everything before it.
func (r *Record) MayTake(m *Module, mode Mode) error {
	c := The.Course(m.Course)
	switch {
	case m.Unavailable != "":
		return fmt.Errorf("%w: %s", ErrLocked, m.Unavailable)
	case c.Unavailable != "":
		return fmt.Errorf("%w: %s", ErrLocked, c.Unavailable)
	case mode == Classroom:
		return nil
	case mode == Demonstration && m.Demo == "" || mode != Demonstration && m.Exercise == "":
		return fmt.Errorf("%w: %q has no such exercise", ErrBad, m.Title)
	case r.locked(c):
		return fmt.Errorf("%w: %s comes first", ErrLocked, The.Course(c.Requires[0]).Title)
	}
	return nil
}

// MayCheck says why a practical check may not be taken yet, or nil.
func (r *Record) MayCheck(course, exercise string) error {
	s := r.Course(course)
	switch {
	case s.Course == nil || !slices.Contains(s.Course.Skills, exercise):
		return fmt.Errorf("%w: the course has no such check", ErrBad)
	case s.Status == "qualified":
		return fmt.Errorf("%w: you have passed this course", ErrBad)
	case s.Status == "locked" || s.Status == "unavailable":
		return fmt.Errorf("%w: %s", ErrLocked, strings.Join(s.Missing, ", "))
	}
	if r.Free {
		return nil
	}
	for _, m := range s.Modules {
		if m.Status != "complete" && m.Status != "unavailable" {
			return fmt.Errorf("%w: the module %q is not complete", ErrLocked, m.Module.Title)
		}
	}
	if s.Course.Written != "" && !r.passedExam(s.Course.Written) {
		return fmt.Errorf("%w: the written examination comes first", ErrLocked)
	}
	return nil
}

// Draw picks the questions of an examination. They differ from one sitting to
// the next and are the same for the same sitting.
func Draw(e *Paper, seed string) []*Question {
	var pool []*Question
	for i := range The.Questions {
		if q := &The.Questions[i]; q.Course == e.Course && q.Oral == (e.Kind == "oral") {
			pool = append(pool, q)
		}
	}
	h := fnv.New64a()
	h.Write([]byte(e.ID + seed))
	rng := rand.New(rand.NewPCG(h.Sum64(), 3))
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	return pool[:min(e.Questions, len(pool))]
}

// Sit records a written or oral examination.
func (r *Record) Sit(e *Paper, right []bool, qs []*Question, now time.Time, void string) Sitting {
	n := 0
	s := Sitting{ID: fmt.Sprintf("X%04d", r.number()), Exam: e.ID, Kind: e.Kind, At: now, Examiner: r.Examiner(e.Course), Void: void}
	for i, ok := range right {
		if ok {
			n++
		} else if !slices.Contains(s.Wrong, qs[i].Competency) {
			s.Wrong = append(s.Wrong, qs[i].Competency)
		}
	}
	s.Percent = n * 100 / max(len(right), 1)
	s.Passed = s.Percent >= e.Pass && void == ""
	r.Exams = append(r.Exams, s)
	r.award(e.Course, now)
	return s
}

// Finish records an attempt, and what it says about the student's skills.
func (r *Record) Finish(a Attempt, now time.Time) *Sitting {
	r.Attempts = append(r.Attempts, a)
	if a.Judged == nil || a.Abandoned != "" {
		return nil
	}
	m := The.Module(a.Module)
	touched := map[string]bool{}
	for _, i := range a.Judged.Items {
		if i.Competency == "" || a.Mode == Demonstration {
			continue
		}
		k := r.Skills[i.Competency]
		if k == nil {
			k = &Skill{}
			r.Skills[i.Competency] = k
		}
		switch i.Status {
		case Passed:
			if a.Mode == Guided {
				k.Assisted++
				continue
			}
			k.Shown++
			if _, ok := touched[i.Competency]; !ok {
				touched[i.Competency] = true
			}
		case Assisted:
			k.Assisted++
		case StudentError, Missing:
			k.Errors++
			touched[i.Competency] = false
		default:
			continue
		}
		k.Last = now
	}
	for id, ok := range touched {
		k := r.Skills[id]
		k.Recent = append(k.Recent, ok)
		k.Recent = k.Recent[max(0, len(k.Recent)-8):]
	}
	if m != nil {
		p := r.Progress(m.ID)
		p.Last = now
		switch a.Mode {
		case Demonstration:
			p.Demo++
		case Guided:
			p.Guided++
		case Independent:
			helped := slices.ContainsFunc(a.Spans, func(s Span) bool { return true })
			switch {
			case a.Judged.Outcome == Satisfactory && !helped:
				p.Independent, p.Failed = p.Independent+1, 0
			case a.Judged.Outcome == Satisfactory:
				p.Guided++ // with help it is guided practice
			case a.Judged.Outcome == Unsatisfactory:
				if p.Failed++; p.Failed == 2 {
					r.Alerts = append(r.Alerts, fmt.Sprintf("%s: two unsatisfactory sessions in %q; %s suggests the lesson again before the next one.", now.Format(time.DateOnly), m.Title, a.With))
				}
			}
		}
	}
	if a.Mode != Exam {
		return nil
	}
	s := Sitting{ID: fmt.Sprintf("X%04d", r.number()), Exam: a.Exercise, Kind: "practical", At: now, Percent: a.Judged.Score, Examiner: a.With, Attempt: a.ID}
	s.Passed = a.Judged.Outcome == Satisfactory && len(a.Spans) == 0
	if len(a.Spans) > 0 {
		s.Void = "help was given"
	}
	for _, p := range a.Judged.Priorities {
		s.Wrong = append(s.Wrong, p.Competency)
	}
	r.Exams = append(r.Exams, s)
	for i := range The.Courses {
		if slices.Contains(The.Courses[i].Skills, a.Exercise) {
			r.award(The.Courses[i].ID, now)
		}
	}
	return &r.Exams[len(r.Exams)-1]
}

// award gives what a course leads to once nothing is missing any more.
func (r *Record) award(course string, now time.Time) {
	s := r.Course(course)
	if r.Free || s.Course == nil || s.Course.Rating == "" || r.Holds(s.Course.Rating) || len(s.Missing) > 0 {
		return
	}
	r.Held = append(r.Held, Held{Award: s.Course.Rating, At: now, By: s.Examiner, How: "earned"})
	for i := range r.Solos {
		if r.Solos[i].Ended == "" && s.Course.Rating != "" {
			r.Solos[i].Ended = "the course was passed"
		}
	}
}

// Transfer takes over a qualification of the virtual career from before there
// was an academy, with everything below it.
func (r *Record) Transfer(career string, at, now time.Time) []string {
	top := -1
	for _, a := range The.Awards {
		if a.Career == career && a.Kind == "rating" {
			top = a.Order
		}
	}
	var got []string
	for _, a := range The.Awards {
		if a.Kind == "rating" && a.Order <= top && !r.Holds(a.ID) {
			r.Held = append(r.Held, Held{Award: a.ID, At: at, By: Staff[4].Name, How: "transferred: it was earned in your career before the academy opened"})
			got = append(got, a.Title)
		}
	}
	return got
}

// Solo endorsements, after the rule "vzdc-solo".
const (
	soloDays     = 30
	soloMost     = 45
	soloSessions = 3
)

// sessions counts satisfactory sessions by oneself on a kind of position.
func (r *Record) sessions(kind string, since time.Time) int {
	n := 0
	for _, a := range r.Attempts {
		if x := The.Exercise(a.Exercise); x != nil && x.Kind == kind && a.Mode == Independent && a.Judged != nil && a.Judged.Outcome == Satisfactory && len(a.Spans) == 0 && a.At.After(since) {
			n++
		}
	}
	return n
}

// ActiveSolo returns the one that is in force, or nil.
func (r *Record) ActiveSolo(now time.Time) *Solo {
	for i := range r.Solos {
		if s := &r.Solos[i]; s.Ended == "" && now.Before(s.Until) {
			return s
		}
	}
	return nil
}

// Endorse gives a solo endorsement, or extends the one there is.
func (r *Record) Endorse(kind string, now time.Time) (*Solo, error) {
	if s := r.ActiveSolo(now); s != nil {
		if s.Kind != kind {
			return nil, fmt.Errorf("%w: one solo endorsement at a time, and you have one for %s", ErrLocked, s.Kind)
		}
		if r.sessions(kind, s.From) <= s.Extended {
			return nil, fmt.Errorf("%w: it is extended after another satisfactory session", ErrLocked)
		}
		most := s.From.AddDate(0, 0, soloMost)
		if !s.Until.Before(most) {
			return nil, fmt.Errorf("%w: %d days are the most without the training administrator", ErrLocked, soloMost)
		}
		s.Extended++
		if s.Until = s.Until.AddDate(0, 0, 7); s.Until.After(most) {
			s.Until = most
		}
		return s, nil
	}
	if n := r.sessions(kind, time.Time{}); n < soloSessions {
		return nil, fmt.Errorf("%w: it takes %d satisfactory sessions by yourself on the position, and you have %d", ErrLocked, soloSessions, n)
	}
	if slices.ContainsFunc(r.Solos, func(s Solo) bool { return s.Kind == kind }) {
		return nil, fmt.Errorf("%w: a second one for the same position is up to the training administrator", ErrLocked)
	}
	r.Solos = append(r.Solos, Solo{Kind: kind, From: now, Until: now.AddDate(0, 0, soloDays)})
	return &r.Solos[len(r.Solos)-1], nil
}

// Suggestion is what to do next.
type Suggestion struct {
	Module string `json:"module,omitempty"`
	Exam   string `json:"exam,omitempty"`
	Course string `json:"course"`
	Mode   Mode   `json:"mode"`
	Title  string `json:"title"`
	Why    string `json:"why"`
}

// Suggest names the next session: what went wrong twice first, then the next
// thing that is missing.
func (r *Record) Suggest() *Suggestion {
	for i := len(r.Attempts) - 1; i >= 0 && i >= len(r.Attempts)-3; i-- {
		a := r.Attempts[i]
		if a.Judged == nil || a.Mode == Demonstration || a.Judged.Outcome != Unsatisfactory || len(a.Judged.Priorities) == 0 {
			continue
		}
		p := a.Judged.Priorities[0]
		m := The.Module(p.Module)
		if m == nil || r.taughtSince(m.ID, a.At) {
			break
		}
		return &Suggestion{Module: m.ID, Course: m.Course, Mode: Classroom, Title: m.Title, Why: "from your last session: " + p.Why}
	}
	for i := range The.Courses {
		c := &The.Courses[i]
		s := r.Course(c.ID)
		if s.Status == "qualified" || s.Status == "locked" || s.Status == "unavailable" || c.Optional {
			continue
		}
		for _, x := range s.Modules {
			if x.Status == "complete" || x.Status == "unavailable" {
				continue
			}
			g := &Suggestion{Module: x.Module.ID, Course: c.ID, Mode: Classroom, Title: x.Module.Title, Why: "the next lesson of " + c.Title}
			if p := x.Progress; p != nil && !p.Taught.IsZero() && x.Module.Exercise != "" {
				switch {
				case len(x.Module.Quiz) > 0 && p.Quiz < 80:
					g.Why = "its quiz is still to be passed"
				case p.Guided == 0:
					g.Mode, g.Why = Guided, "you have had the lesson; now with an instructor beside you"
				default:
					g.Mode, g.Why = Independent, "you have practised it with help; now by yourself"
				}
			}
			return g
		}
		if c.Written != "" && !r.passedExam(c.Written) {
			return &Suggestion{Exam: c.Written, Course: c.ID, Mode: Exam, Title: The.Exam(c.Written).Title, Why: "every module of " + c.Title + " is complete"}
		}
		if c.Oral != "" && !r.passedExam(c.Oral) {
			return &Suggestion{Exam: c.Oral, Course: c.ID, Mode: Exam, Title: The.Exam(c.Oral).Title, Why: "the written part is passed"}
		}
		for _, k := range c.Skills {
			if !r.passedExam(k) {
				return &Suggestion{Exam: k, Course: c.ID, Mode: Exam, Title: The.Exercise(k).Title, Why: "you are ready for the practical check with " + s.Examiner}
			}
		}
	}
	return nil
}

func (r *Record) taughtSince(module string, t time.Time) bool {
	p := r.Modules[module]
	return p != nil && p.Taught.After(t)
}

// Forget deletes history: a note, an attempt, or everything but what is held.
func (r *Record) Forget(what, id string) error {
	switch what {
	case "note":
		n := len(r.Notes)
		r.Notes = slices.DeleteFunc(r.Notes, func(x Note) bool { return fmt.Sprint(x.ID) == id })
		if len(r.Notes) == n {
			return fmt.Errorf("%w: no note %s", ErrBad, id)
		}
	case "attempt":
		n := len(r.Attempts)
		r.Attempts = slices.DeleteFunc(r.Attempts, func(x Attempt) bool { return x.ID == id })
		if len(r.Attempts) == n {
			return fmt.Errorf("%w: no attempt %s", ErrBad, id)
		}
	case "everything":
		free := r.Free
		*r = *NewRecord()
		r.Free = free
	default:
		return fmt.Errorf("%w: what is to be deleted?", ErrBad)
	}
	return nil
}
