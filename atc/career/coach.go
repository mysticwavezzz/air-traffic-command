package career

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"
)

// Skill is how somebody has been doing in one subject. Recent sessions count
// for more than earlier ones.
type Skill struct {
	Level    float64  `json:"level"`  // 0 to 100
	Weight   float64  `json:"weight"` // how much there is to go by
	Faults   float64  `json:"faults"` // recent mistakes, fading
	Sessions int      `json:"sessions"`
	Last     []string `json:"last,omitempty"` // the sessions with mistakes, newest last
}

// Observed is what a session showed about a subject.
type Observed struct {
	Subject string  // a lesson, which is how subjects are divided here
	Score   float64 // 0 to 100, or below 0 if only the faults say something
	Faults  int
}

// fade is how much of what was known before remains after a session.
const fade = 0.75

// Learn takes note of a session, for the coach. It never changes a
// qualification.
func (p *Profile) Learn(session string, seen []Observed) {
	if p.Skills == nil {
		p.Skills = map[string]*Skill{}
	}
	for _, s := range p.Skills {
		s.Faults *= fade
	}
	for _, o := range seen {
		if FindLesson(o.Subject) == nil {
			continue
		}
		s := p.Skills[o.Subject]
		if s == nil {
			s = &Skill{Level: 80}
			p.Skills[o.Subject] = s
		}
		s.Sessions++
		if o.Score >= 0 {
			w := s.Weight * fade
			s.Level = (s.Level*w + o.Score) / (w + 1)
			s.Weight = w + 1
		}
		if o.Faults > 0 {
			s.Faults += float64(o.Faults)
			s.Last = append(s.Last, session)
			s.Last = s.Last[max(0, len(s.Last)-5):]
		}
	}
}

// Focus is a subject worth working on, and why.
type Focus struct {
	Subject  string   `json:"subject"`
	Title    string   `json:"title"`
	Need     float64  `json:"need"` // 0 to 100
	Why      string   `json:"why"`
	Sessions []string `json:"sessions,omitempty"` // where it showed
}

// Weak lists what the player should work on, the most needed first. What a
// review recommended comes before what the sessions show.
func (p *Profile) Weak() []Focus {
	var out []Focus
	for id, s := range p.Skills {
		l := FindLesson(id)
		if l == nil {
			continue
		}
		need := min(100, max(0, 85-s.Level)+15*s.Faults)
		if need < 8 {
			continue
		}
		f := Focus{Subject: id, Title: l.Title, Need: math.Round(need), Sessions: s.Last}
		switch {
		case s.Faults >= 1.5:
			f.Why = "mistakes with it in more than one recent session"
		case s.Faults >= 0.7:
			f.Why = "a mistake with it in the last session"
		default:
			f.Why = fmt.Sprintf("it has been going less well than the rest, %.0f points on average", s.Level)
		}
		out = append(out, f)
	}
	for _, r := range p.Advised {
		if !r.Done.IsZero() {
			continue
		}
		i := slices.IndexFunc(out, func(f Focus) bool { return f.Subject == r.Lesson })
		if i < 0 {
			out = append(out, Focus{Subject: r.Lesson, Title: FindLesson(r.Lesson).Title})
			i = len(out) - 1
		}
		out[i].Need, out[i].Why = 100, "recommended after "+r.Ref
	}
	slices.SortFunc(out, func(a, b Focus) int {
		return cmp.Or(cmp.Compare(b.Need, a.Need), cmp.Compare(a.Subject, b.Subject))
	})
	return out
}

// Advised is a lesson that somebody recommended. Nothing depends on taking
// it.
type Advised struct {
	Lesson string    `json:"lesson"`
	Ref    string    `json:"ref"`
	At     time.Time `json:"at"`
	Done   time.Time `json:"done,omitzero"`
}

// Recommend suggests a lesson.
func (p *Profile) Recommend(lesson, ref string, at time.Time) {
	if FindLesson(lesson) == nil || slices.ContainsFunc(p.Advised, func(a Advised) bool { return a.Lesson == lesson && a.Done.IsZero() }) {
		return
	}
	p.Advised = append(p.Advised, Advised{Lesson: lesson, Ref: ref, At: at})
}

// refreshed marks the recommendations for a lesson as followed.
func (p *Profile) refreshed(lesson string, now time.Time) {
	for i := range p.Advised {
		if a := &p.Advised[i]; a.Lesson == lesson && a.Done.IsZero() {
			a.Done = now
		}
	}
	if s := p.Skills[lesson]; s != nil {
		s.Faults /= 2
	}
}
