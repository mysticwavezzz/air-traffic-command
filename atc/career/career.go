// Package career keeps what a player has learned and done. A profile belongs
// to one save and one mode; the policy package says what each mode asks for.
// Nothing in it is a rating or certificate of any real organization.
package career

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/policy"
)

// Question is one of a lesson's quiz.
type Question struct {
	Text    string   `json:"text"`
	Options []string `json:"options"`
	Answer  int      `json:"answer"`
	Why     string   `json:"why"`
	Rule    string   `json:"rule,omitempty"`
}

// Lesson teaches something. Rules lists what it is based on, which can be
// looked up in the procedure library.
type Lesson struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Minutes int        `json:"minutes"`
	Body    []string   `json:"body"`
	Rules   []string   `json:"rules"`
	Limits  string     `json:"limits,omitempty"` // what the simulation does otherwise
	Quiz    []Question `json:"quiz"`
}

//go:embed lessons.json
var lessonData []byte

var lessons = func() []Lesson {
	var ls []Lesson
	if err := json.Unmarshal(lessonData, &ls); err != nil {
		panic(err)
	}
	return ls
}()

// Lessons returns all lessons, in teaching order.
func Lessons() []Lesson { return lessons }

// FindLesson returns a lesson, or nil.
func FindLesson(id string) *Lesson {
	if i := slices.IndexFunc(lessons, func(l Lesson) bool { return l.ID == id }); i >= 0 {
		return &lessons[i]
	}
	return nil
}

// Study is how far somebody has got with a lesson.
type Study struct {
	Best   float64   `json:"best"` // share of right answers
	Tries  int       `json:"tries"`
	Passed time.Time `json:"passed,omitzero"`
}

// PassMark is the share of a quiz that has to be right.
const PassMark = 0.75

// Check is the result of a practical exercise.
type Check struct {
	ID      string    `json:"id"`
	Session string    `json:"session"`
	At      time.Time `json:"at"`
	Score   int       `json:"score"`
	Passed  bool      `json:"passed"`
	Notes   []string  `json:"notes,omitempty"`
}

// Shift is an entry of the log.
type Shift struct {
	Session   string        `json:"session"`
	Kinds     []string      `json:"kinds"` // of position that were worked
	Positions []string      `json:"positions"`
	From      time.Time     `json:"from"`
	To        time.Time     `json:"to"`
	Worked    time.Duration `json:"worked"`
	Score     int           `json:"score"`
	Practice  bool          `json:"practice,omitempty"`
	Override  bool          `json:"override,omitempty"` // opened without the qualification
	Aircraft  int           `json:"aircraft"`
	Mentor    string        `json:"mentor,omitempty"`
	Scenario  string        `json:"scenario,omitempty"`
}

// Training is what somebody has to do before they work a kind of position
// again. It comes from the review of an event.
type Training struct {
	Case    string    `json:"case"`
	Kind    string    `json:"kind"`
	Lessons []string  `json:"lessons,omitempty"`
	Check   string    `json:"check,omitempty"`
	Set     time.Time `json:"set"`
	Done    time.Time `json:"done,omitzero"`
	// Suspends means that the kind is closed until it is done.
	Suspends bool `json:"suspends,omitempty"`
}

// Message is something in the player's inbox.
type Message struct {
	ID   int       `json:"id"`
	At   time.Time `json:"at"`
	From string    `json:"from"`
	Text string    `json:"text"`
	Ref  string    `json:"ref,omitempty"` // a case, session or event
	Read bool      `json:"read,omitempty"`
	Key  string    `json:"key,omitempty"` // what it is about, so that it is said once
}

// Profile is a player in one save.
type Profile struct {
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	Mode      policy.Mode          `json:"mode"`
	Began     time.Time            `json:"began"` // in simulated time, like all times here
	Held      map[string]time.Time `json:"held"`
	Studies   map[string]*Study    `json:"studies"`
	Checks    []Check              `json:"checks,omitempty"`
	Shifts    []Shift              `json:"shifts,omitempty"`
	Training  []Training           `json:"training,omitempty"`
	Inbox     []Message            `json:"inbox,omitempty"`
	Bookmarks []string             `json:"bookmarks,omitempty"` // rules
	Mentor    string               `json:"mentor,omitempty"`
	Skills    map[string]*Skill    `json:"skills,omitempty"` // for the coach
	Advised   []Advised            `json:"advised,omitempty"`
	// Academy means that the steps of the virtual career are taken at the
	// academy, with its lessons and examinations, and not with the short ones
	// here. Solo has the kinds of position that its student may work alone,
	// and until when.
	Academy bool                 `json:"academy,omitempty"`
	Solo    map[string]time.Time `json:"solo,omitempty"`
}

var (
	ErrLocked = errors.New("not yet open to you")
	ErrBad    = errors.New("that does not work")
)

// New makes a profile.
func New(id, name string, mode policy.Mode, now time.Time) (*Profile, error) {
	if _, err := policy.For(mode); err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("%w: a profile needs a name", ErrBad)
	}
	return &Profile{ID: id, Name: name, Mode: mode, Began: now, Held: map[string]time.Time{}, Studies: map[string]*Study{}}, nil
}

func (p *Profile) adapter() policy.Adapter {
	a, err := policy.For(p.Mode)
	if err != nil {
		panic(err) // New and Validate have checked it
	}
	return a
}

// Validate checks a profile that was read from a file.
func (p *Profile) Validate() error {
	a, err := policy.For(p.Mode)
	if err != nil {
		return err
	}
	for id := range p.Held {
		if !slices.ContainsFunc(a.Ladder(), func(q policy.Qualification) bool { return q.ID == id }) {
			return fmt.Errorf("the profile holds %q, which mode %s does not have", id, p.Mode)
		}
	}
	if p.Held == nil {
		p.Held = map[string]time.Time{}
	}
	if p.Studies == nil {
		p.Studies = map[string]*Study{}
	}
	return nil
}

func (p *Profile) held() []string {
	var ids []string
	for id := range p.Held {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// Answered is how a quiz went, question by question.
type Answered struct {
	Share  float64  `json:"share"`
	Passed bool     `json:"passed"`
	Right  []bool   `json:"right"`
	Why    []string `json:"why"`
}

// Answer grades a quiz. Passing a lesson once is enough.
func (p *Profile) Answer(lesson string, answers []int, now time.Time) (Answered, error) {
	l := FindLesson(lesson)
	if l == nil {
		return Answered{}, fmt.Errorf("%w: no lesson %q", ErrBad, lesson)
	}
	if len(answers) != len(l.Quiz) {
		return Answered{}, fmt.Errorf("%w: the quiz has %d questions", ErrBad, len(l.Quiz))
	}
	var a Answered
	n := 0
	for i, q := range l.Quiz {
		ok := answers[i] == q.Answer
		if ok {
			n++
		}
		a.Right, a.Why = append(a.Right, ok), append(a.Why, q.Why)
	}
	a.Share = float64(n) / float64(len(l.Quiz))
	a.Passed = a.Share >= PassMark
	s := p.Studies[lesson]
	if s == nil {
		s = &Study{}
		p.Studies[lesson] = s
	}
	s.Tries++
	s.Best = max(s.Best, a.Share)
	if a.Passed {
		if s.Passed.IsZero() {
			s.Passed = now
		}
		p.trained(now)
		p.refreshed(lesson, now)
		p.award(now)
	}
	return a, nil
}

func (p *Profile) passed(lesson string) (time.Time, bool) {
	s := p.Studies[lesson]
	if s == nil || s.Passed.IsZero() {
		return time.Time{}, false
	}
	return s.Passed, true
}

// Hours returns the simulated time worked on a kind of position. Practice
// and overridden shifts do not count.
func (p *Profile) Hours(kinds ...string) float64 {
	var h float64
	for _, s := range p.Shifts {
		if !s.Practice && !s.Override && slices.ContainsFunc(s.Kinds, func(k string) bool { return len(kinds) == 0 || slices.Contains(kinds, k) }) {
			h += s.Worked.Hours()
		}
	}
	return h
}

// Step is a qualification and what is missing for it.
type Step struct {
	policy.Qualification
	Held    bool     `json:"held"`
	Missing []string `json:"missing,omitempty"` // before the check
	Ready   bool     `json:"ready"`             // for the check
}

// Ladder shows the way through the career.
func (p *Profile) Ladder() []Step {
	var out []Step
	for _, q := range p.adapter().Ladder() {
		s := Step{Qualification: q}
		_, s.Held = p.Held[q.ID]
		if !s.Held {
			for _, r := range q.Requires {
				if _, ok := p.Held[r]; !ok {
					s.Missing = append(s.Missing, "qualification "+r)
				}
			}
			if p.Academy && p.Mode == policy.Virtual {
				s.Missing = append(s.Missing, "the course at the academy")
				out = append(out, s)
				continue
			}
			for _, l := range q.Lessons {
				if _, ok := p.passed(l); !ok {
					s.Missing = append(s.Missing, "lesson "+l)
				}
			}
			if h := p.Hours(); h+1e-9 < q.Hours {
				s.Missing = append(s.Missing, fmt.Sprintf("%.2g more hours on position", math.Ceil((q.Hours-h)*10)/10))
			}
			s.Ready = len(s.Missing) == 0
		}
		out = append(out, s)
	}
	return out
}

// Next is the step that is worked toward, or nil at the top.
func (p *Profile) Next() *Step {
	for _, s := range p.Ladder() {
		if !s.Held {
			return &s
		}
	}
	return nil
}

// Checked records a practical exercise, and the qualification that goes with
// it if it was passed.
func (p *Profile) Checked(qual string, c Check) error {
	for _, s := range p.Ladder() {
		if s.ID != qual {
			continue
		}
		if s.Held {
			return fmt.Errorf("%w: %s is held already", ErrBad, s.Title)
		}
		if !s.Ready {
			return fmt.Errorf("%w: missing %s", ErrLocked, strings.Join(s.Missing, ", "))
		}
		if c.ID != s.Check {
			return fmt.Errorf("%w: %s needs the check %s", ErrBad, s.Title, s.Check)
		}
		p.Checks = append(p.Checks, c)
		if c.Passed {
			p.Held[qual] = c.At
			p.Tell(c.At, "training department", "You now hold: "+s.Title+". It is part of this simulation only.", c.Session)
		} else {
			p.Tell(c.At, "training department", "The check for "+s.Title+" was not passed this time: "+strings.Join(c.Notes, "; ")+". You can repeat it at any time.", c.Session)
		}
		return nil
	}
	return fmt.Errorf("%w: no qualification %q", ErrBad, qual)
}

// Access is what a player gets when asking for a kind of position.
type Access struct {
	OK         bool   `json:"ok"`
	Why        string `json:"why,omitempty"`
	Training   bool   `json:"training,omitempty"`    // allowed as a trainee
	NotCurrent bool   `json:"not_current,omitempty"` // advice, not a bar
}

// CurrencyDays is after how long without a shift a position feels strange.
// It leads to advice and a gentler briefing and to nothing else.
const CurrencyDays = 30

// May says whether the player may work a kind of position. Somebody who has
// done the lessons for the next qualification may work it as a trainee,
// which is how they get to the check.
func (p *Profile) May(kind string, now time.Time) Access {
	for _, t := range p.Training {
		if t.Suspends && t.Done.IsZero() && t.Kind == kind {
			return Access{Why: "suspended until the training from case " + t.Case + " is done"}
		}
	}
	a := p.adapter()
	if err := a.MayWork(p.held(), kind); err != nil {
		if until := p.Solo[kind]; now.Before(until) {
			return Access{OK: true, Training: true, Why: "alone, with a solo endorsement until " + until.Format("January 2")}
		}
		if s := p.Next(); s != nil && slices.Contains(s.Kinds, kind) && !slices.ContainsFunc(s.Missing, func(m string) bool { return !strings.HasSuffix(m, "on position") }) {
			return Access{OK: true, Training: true, Why: "as a trainee for " + s.Title}
		}
		return Access{Why: err.Error()}
	}
	ac := Access{OK: true}
	if a.Mode() != policy.Sandbox {
		var last time.Time
		for _, s := range p.Shifts {
			if slices.Contains(s.Kinds, kind) && s.To.After(last) {
				last = s.To
			}
		}
		if !last.IsZero() && now.Sub(last) > CurrencyDays*24*time.Hour {
			ac.NotCurrent, ac.Why = true, fmt.Sprintf("you last worked %s on %s", kind, last.Format("January 2"))
		}
	}
	return ac
}

// Log adds a shift.
func (p *Profile) Log(s Shift) {
	p.Shifts = append(p.Shifts, s)
	p.award(s.To)
}

// award gives the qualifications that take no check once all else is done.
func (p *Profile) award(now time.Time) {
	for _, s := range p.Ladder() {
		if s.Check == "" && !s.Held && s.Ready {
			p.Held[s.ID] = now
			p.Tell(now, "training department", "You now hold: "+s.Title+". It is part of this simulation only.", "")
		}
	}
}

// Require adds training that was decided on.
func (p *Profile) Require(t Training) {
	p.Training = append(p.Training, t)
	// A lesson that led to an event is taken again.
	for _, l := range t.Lessons {
		if s := p.Studies[l]; s != nil {
			s.Passed = time.Time{}
		}
	}
}

// Waive ends training early, after an appeal.
func (p *Profile) Waive(caseID string, now time.Time) {
	for i := range p.Training {
		if t := &p.Training[i]; t.Case == caseID && t.Done.IsZero() {
			t.Done = now
			for _, l := range t.Lessons {
				if s := p.Studies[l]; s != nil && s.Passed.IsZero() && s.Best >= PassMark {
					s.Passed = now
				}
			}
		}
	}
}

// Retrained records the practical part of training.
func (p *Profile) Retrained(c Check) {
	p.Checks = append(p.Checks, c)
	for i := range p.Training {
		if t := &p.Training[i]; c.Passed && t.Check == c.ID && t.Done.IsZero() {
			t.Check = ""
		}
	}
	p.trained(c.At)
}

// trained closes training of which nothing is left to do.
func (p *Profile) trained(now time.Time) {
	for i := range p.Training {
		t := &p.Training[i]
		if !t.Done.IsZero() || t.Check != "" {
			continue
		}
		if !slices.ContainsFunc(t.Lessons, func(l string) bool { _, ok := p.passed(l); return !ok }) {
			t.Done = now
			p.Tell(now, "training department", "The training from case "+t.Case+" is complete.", t.Case)
		}
	}
}

// Tell puts a message in the inbox.
func (p *Profile) Tell(at time.Time, from, text, ref string) {
	p.Inbox = append(p.Inbox, Message{ID: len(p.Inbox) + 1, At: at, From: from, Text: text, Ref: ref})
}

// Unread counts the messages that have not been read.
func (p *Profile) Unread() int {
	n := 0
	for _, m := range p.Inbox {
		if !m.Read {
			n++
		}
	}
	return n
}

// MarkRead marks a message, or all of them if id is 0.
func (p *Profile) MarkRead(id int) {
	for i := range p.Inbox {
		if id == 0 || p.Inbox[i].ID == id {
			p.Inbox[i].Read = true
		}
	}
}

// Bookmark adds a rule to the bookmarks, or takes it off.
func (p *Profile) Bookmark(rule string, on bool) error {
	if policy.ByID(rule) == nil {
		return fmt.Errorf("%w: no procedure %q", ErrBad, rule)
	}
	p.Bookmarks = slices.DeleteFunc(p.Bookmarks, func(r string) bool { return r == rule })
	if on {
		p.Bookmarks = append(p.Bookmarks, rule)
	}
	return nil
}

// Offer is a shift the player may take. Offers are suggestions: a shift can
// start at any time, for any length.
type Offer struct {
	From    time.Time `json:"from"`
	Hours   float64   `json:"hours"`
	Kind    string    `json:"kind"`
	Traffic int       `json:"traffic"` // flights at the airport in that time
	Why     string    `json:"why"`
}

// Outlook is what suggestions are made from.
type Outlook struct {
	Now     time.Time
	Flights func(from, to time.Time) int
	Empty   func(kind string, at time.Time) bool // nobody is rostered there
}

// Suggest proposes shifts for the kinds the player may work.
func (p *Profile) Suggest(o Outlook, seed uint64) []Offer {
	var kinds []string
	for _, k := range []string{"delivery", "ground", "tower", "approach", "center"} {
		if p.May(k, o.Now).OK {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		return nil
	}
	r := rand.New(rand.NewPCG(seed, uint64(o.Now.Unix()/3600)))
	var out []Offer
	for i := range 4 {
		from := o.Now.Truncate(time.Hour).Add(time.Duration(1+i*3+r.IntN(2)) * time.Hour)
		of := Offer{From: from, Hours: []float64{0.5, 1, 1.5, 2}[r.IntN(4)], Kind: kinds[len(kinds)-1-i%min(2, len(kinds))]}
		of.Traffic = o.Flights(from, from.Add(time.Duration(of.Hours*float64(time.Hour))))
		switch {
		case o.Empty(of.Kind, from):
			of.Why = "nobody is on the roster for it"
		case float64(of.Traffic) > 14*of.Hours:
			of.Why = "a busy period"
		case float64(of.Traffic) < 5*of.Hours:
			of.Why = "a quiet period, good for practice"
		default:
			of.Why = "ordinary traffic"
		}
		out = append(out, of)
	}
	return out
}
