// Package academy teaches controlling: a curriculum in data, lessons that an
// instructor goes through, the evidence of what somebody has shown they can
// do, and their record. Everything in it works without a language model.
//
// It is modeled on how a virtual center trains its volunteers. Nothing it
// awards is a rating or certificate of any real organization or network.
package academy

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mmp/vice/atc/policy"
)

// Competency is something a controller can do. Rules are what it is judged
// by; evidence comes from the log of a session.
type Competency struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Area   string   `json:"area"` // delivery, ground, tower, departure, approach, center, general
	Rules  []string `json:"rules,omitempty"`
	Remedy string   `json:"remedy"` // the module that teaches it
}

// Course is a stage of training and ends with an examination.
type Course struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Rating   string   `json:"rating,omitempty"` // what passing its examinations gives, by the id of an award
	Requires []string `json:"requires,omitempty"`
	Facility string   `json:"facility,omitempty"`
	About    string   `json:"about"`
	Written  string   `json:"written,omitempty"`
	Skills   []string `json:"skills,omitempty"` // exercises to pass in exam mode
	Oral     string   `json:"oral,omitempty"`
	Optional bool     `json:"optional,omitempty"`
	// Unavailable says why it cannot be taken; then it is only listed.
	Unavailable string `json:"unavailable,omitempty"`
}

// Module is a lesson with what belongs to it.
type Module struct {
	ID           string   `json:"id"`
	Course       string   `json:"course"`
	Title        string   `json:"title"`
	Minutes      int      `json:"minutes"`
	Difficulty   int      `json:"difficulty"` // 1 to 5
	Facility     string   `json:"facility,omitempty"`
	Competencies []string `json:"competencies"`
	Rules        []string `json:"rules"`
	Charts       []string `json:"charts,omitempty"`
	Requires     []string `json:"requires,omitempty"`
	Goal         string   `json:"goal"`
	Limits       string   `json:"limits,omitempty"`
	Unavailable  string   `json:"unavailable,omitempty"`
	Steps        []Step   `json:"steps,omitempty"`    // the classroom
	Demo         string   `json:"demo,omitempty"`     // an exercise the instructor works
	Exercise     string   `json:"exercise,omitempty"` // that the student works
	Quiz         []string `json:"quiz,omitempty"`     // questions, by id
}

// Step is one thing an instructor says and does.
type Step struct {
	Say string `json:"say"`
	Do  []Act  `json:"do,omitempty"`
	Ask string `json:"ask,omitempty"` // a question, by id
	// Walk is a task that follows, one small step at a time: "show" or "try",
	// and which.
	Walk string `json:"walk,omitempty"`
}

// Act is a use of one of the instructor's tools.
type Act struct {
	Tool string            `json:"tool"`
	Args map[string]string `json:"args,omitempty"`
}

// Question is asked in a lesson, a quiz or an examination. One with options
// is answered by number, and any by words: Accept has groups of words, of
// each of which one has to be in the answer.
type Question struct {
	ID         string     `json:"id"`
	Course     string     `json:"course"`
	Competency string     `json:"competency"`
	Text       string     `json:"text"`
	Options    []string   `json:"options,omitempty"`
	Answer     int        `json:"answer"`
	Accept     [][]string `json:"accept,omitempty"`
	Why        string     `json:"why"`
	Rule       string     `json:"rule"`
	Oral       bool       `json:"oral,omitempty"`
}

// Exercise is a situation with traffic and what has to be shown in it.
type Exercise struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Facility  string   `json:"facility"`
	Kind      string   `json:"kind"` // of position
	Also      []string `json:"also,omitempty"`
	Brief     string   `json:"brief"`
	Start     string   `json:"start"` // RFC 3339; the weather is what was recorded then
	Minutes   int      `json:"minutes"`
	Rate      int      `json:"rate"`
	Errors    float64  `json:"errors"`
	Only      string   `json:"only,omitempty"`
	Calm      bool     `json:"calm,omitempty"`
	Quiet     bool     `json:"quiet,omitempty"`
	Flow      string   `json:"flow,omitempty"`
	Plans     []string `json:"plans,omitempty"`
	Events    []Event  `json:"events,omitempty"`
	Shows     []Shown  `json:"shows"`
	Score     int      `json:"score"`    // the least
	Aircraft  int      `json:"aircraft"` // the least
	Allow     int      `json:"allow"`    // minor errors of one competency that still pass
	Solutions string   `json:"solutions,omitempty"`
}

// Event is something that happens in it, as in game.Happens.
type Event struct {
	After int    `json:"after_s"`
	Kind  string `json:"kind"`
	What  string `json:"what"`
	Text  string `json:"text,omitempty"`
}

// Shown is what the log has to show, for a competency.
type Shown struct {
	Competency string            `json:"competency"`
	What       string            `json:"what"`
	Event      string            `json:"event"`
	Data       map[string]string `json:"data,omitempty"` // each has to contain it; "" means that it is empty
	Any        bool              `json:"any,omitempty"`  // whoever did it
	Least      int               `json:"least"`
}

// Paper is a written or oral examination.
type Paper struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Course    string `json:"course"`
	Kind      string `json:"kind"` // written or oral
	Questions int    `json:"questions"`
	Pass      int    `json:"pass"` // percent
}

// Award is a simulated rating or endorsement.
type Award struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Like   string `json:"like"`             // what it is modeled on
	Career string `json:"career,omitempty"` // the qualification of the virtual career that goes with it
	Kind   string `json:"kind"`             // rating, endorsement
	Order  int    `json:"order"`
}

// Curriculum is all of it.
type Curriculum struct {
	Version      string       `json:"version"`
	Notice       string       `json:"notice"`
	Competencies []Competency `json:"competencies"`
	Awards       []Award      `json:"awards"`
	Courses      []Course     `json:"courses"`
	Modules      []Module     `json:"modules"`
	Exercises    []Exercise   `json:"exercises"`
	Questions    []Question   `json:"questions"`
	Exams        []Paper      `json:"exams"`
}

//go:embed curriculum.json
var data []byte

// The is the curriculum that comes with the program.
var The = func() *Curriculum {
	c := &Curriculum{}
	if err := json.Unmarshal(data, c); err != nil {
		panic(err)
	}
	return c
}()

func find[T any](list []T, id string, of func(*T) string) *T {
	if i := slices.IndexFunc(list, func(x T) bool { return of(&x) == id }); i >= 0 {
		return &list[i]
	}
	return nil
}

func (c *Curriculum) Course(id string) *Course {
	return find(c.Courses, id, func(x *Course) string { return x.ID })
}
func (c *Curriculum) Module(id string) *Module {
	return find(c.Modules, id, func(x *Module) string { return x.ID })
}
func (c *Curriculum) Exercise(id string) *Exercise {
	return find(c.Exercises, id, func(x *Exercise) string { return x.ID })
}
func (c *Curriculum) Question(id string) *Question {
	return find(c.Questions, id, func(x *Question) string { return x.ID })
}
func (c *Curriculum) Exam(id string) *Paper {
	return find(c.Exams, id, func(x *Paper) string { return x.ID })
}
func (c *Curriculum) Award(id string) *Award {
	return find(c.Awards, id, func(x *Award) string { return x.ID })
}
func (c *Curriculum) Competency(id string) *Competency {
	return find(c.Competencies, id, func(x *Competency) string { return x.ID })
}

// Of lists the modules of a course.
func (c *Curriculum) Of(course string) []*Module {
	var ms []*Module
	for i := range c.Modules {
		if c.Modules[i].Course == course {
			ms = append(ms, &c.Modules[i])
		}
	}
	return ms
}

// ForRule finds the competency that a rule belongs to.
func (c *Curriculum) ForRule(rule string) *Competency {
	for i := range c.Competencies {
		if slices.Contains(c.Competencies[i].Rules, rule) {
			return &c.Competencies[i]
		}
	}
	return nil
}

// Check looks for references that lead nowhere. chart says whether there is
// one of an ID at a facility.
func (c *Curriculum) Check(chart func(facility, id string) bool) error {
	var bad []string
	no := func(format string, a ...any) { bad = append(bad, fmt.Sprintf(format, a...)) }
	seen := map[string]bool{}
	once := func(kind, id string) {
		if id == "" || seen[kind+id] {
			no("%s %q is there twice or has no name", kind, id)
		}
		seen[kind+id] = true
	}
	rule := func(where, id string) {
		if policy.ByID(id) == nil {
			no("%s: no rule %q", where, id)
		}
	}
	comp := func(where, id string) {
		if c.Competency(id) == nil {
			no("%s: no competency %q", where, id)
		}
	}
	for _, x := range c.Competencies {
		once("competency", x.ID)
		for _, r := range x.Rules {
			rule(x.ID, r)
		}
		if c.Module(x.Remedy) == nil {
			no("%s: no module %q", x.ID, x.Remedy)
		}
	}
	for _, x := range c.Courses {
		once("course", x.ID)
		if x.Unavailable != "" {
			continue
		}
		if len(c.Of(x.ID)) == 0 {
			no("course %s has no modules", x.ID)
		}
		for _, r := range x.Requires {
			if c.Course(r) == nil {
				no("course %s: no course %q", x.ID, r)
			}
		}
		for _, s := range x.Skills {
			if c.Exercise(s) == nil {
				no("course %s: no exercise %q", x.ID, s)
			}
		}
		for _, e := range []string{x.Written, x.Oral} {
			if e != "" && c.Exam(e) == nil {
				no("course %s: no exam %q", x.ID, e)
			}
		}
		if x.Rating != "" && c.Award(x.Rating) == nil {
			no("course %s: no award %q", x.ID, x.Rating)
		}
	}
	for _, m := range c.Modules {
		once("module", m.ID)
		if c.Course(m.Course) == nil {
			no("module %s: no course %q", m.ID, m.Course)
		}
		if m.Unavailable == "" && len(m.Steps) == 0 {
			no("module %s teaches nothing and does not say why", m.ID)
		}
		for _, r := range m.Rules {
			rule(m.ID, r)
		}
		for _, k := range m.Competencies {
			comp(m.ID, k)
		}
		for _, h := range m.Charts {
			if !chart(m.Facility, h) {
				no("module %s: no chart %q", m.ID, h)
			}
		}
		for _, e := range []string{m.Demo, m.Exercise} {
			if e != "" && c.Exercise(e) == nil {
				no("module %s: no exercise %q", m.ID, e)
			}
		}
		for _, q := range m.Quiz {
			if c.Question(q) == nil {
				no("module %s: no question %q", m.ID, q)
			}
		}
		for i, s := range m.Steps {
			if s.Ask != "" && c.Question(s.Ask) == nil {
				no("module %s, step %d: no question %q", m.ID, i+1, s.Ask)
			}
			for _, a := range s.Do {
				if err := Valid(a); err != nil {
					no("module %s, step %d: %v", m.ID, i+1, err)
				}
				if h := a.Args["chart"]; h != "" && !chart(m.Facility, h) {
					no("module %s, step %d: no chart %q", m.ID, i+1, h)
				}
			}
		}
	}
	for _, e := range c.Exercises {
		once("exercise", e.ID)
		if len(e.Shows) == 0 && e.Score == 0 {
			no("exercise %s asks for nothing", e.ID)
		}
		for _, s := range e.Shows {
			comp(e.ID, s.Competency)
		}
	}
	for _, q := range c.Questions {
		once("question", q.ID)
		rule(q.ID, q.Rule)
		comp(q.ID, q.Competency)
		if len(q.Options) > 0 && (q.Answer < 0 || q.Answer >= len(q.Options)) || len(q.Options) == 0 && len(q.Accept) == 0 || q.Why == "" {
			no("question %s has no answer", q.ID)
		}
	}
	for _, e := range c.Exams {
		once("exam", e.ID)
		n := 0
		for _, q := range c.Questions {
			if q.Course == e.Course && q.Oral == (e.Kind == "oral") {
				n++
			}
		}
		if n < e.Questions {
			no("exam %s has %d questions to draw %d from", e.ID, n, e.Questions)
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("the curriculum: %s", strings.Join(bad, "; "))
	}
	return nil
}

// Grade says whether an answer is right. By words, it needs one of each group.
func (q *Question) Grade(option int, words string) bool {
	if len(q.Options) > 0 {
		if option < 0 {
			option = q.Choose(words)
		}
		return option == q.Answer
	}
	w := " " + plain(words) + " "
	for _, g := range q.Accept {
		if !slices.ContainsFunc(g, func(k string) bool { return strings.Contains(w, " "+plain(k)) }) {
			return false
		}
	}
	return len(q.Accept) > 0
}

// Choose finds the option that somebody means who says its number or its
// words, or returns -1 if that is not clear.
func (q *Question) Choose(words string) int {
	w := plain(words)
	for i, n := range []string{"one", "two", "three", "four", "five"} {
		if i < len(q.Options) && (w == n || w == "option "+n || w == "number "+n || w == "answer "+n || w == string(rune('a'+i)) || w == "option "+string(rune('a'+i)) || w == fmt.Sprintf("option %d", i+1) || w == fmt.Sprintf("number %d", i+1)) {
			return i
		}
	}
	for i, o := range q.Options {
		if plain(o) == w {
			return i
		}
	}
	if n, err := strconv.Atoi(w); err == nil && n >= 1 && n <= len(q.Options) {
		return n - 1
	}
	said := strings.Fields(w)
	best, second, at := 0.0, 0.0, -1
	for i, o := range q.Options {
		n, all := 0, 0
		for _, k := range strings.Fields(plain(o)) {
			if slices.Contains([]string{"the", "a", "an", "it", "to", "of", "is", "or", "and", "in", "at", "on"}, k) {
				continue
			}
			all++
			if slices.Contains(said, k) {
				n++
			}
		}
		switch s := float64(n) / float64(max(all, 1)); {
		case s > best:
			best, second, at = s, best, i
		case s > second:
			second = s
		}
	}
	if best < 0.5 || best-second < 0.2 {
		return -1
	}
	return at
}

func plain(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), ",0", "0") // 6,000
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }), " ")
}
