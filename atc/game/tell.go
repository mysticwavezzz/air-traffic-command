package game

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/llm"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/atc/world"
)

// Told is a text for the player, made from what is known. A language model
// may give it another wording; it cannot add to it, and nothing that it says
// goes back into the game.
type Told struct {
	By      string   `json:"by"`
	Purpose string   `json:"-"`
	Text    string   `json:"text"`
	Facts   []string `json:"facts"`
	Rules   []string `json:"rules,omitempty"` // what it rests on
}

// Word has a language model reword it, if there is one. It needs no game, so
// that nothing has to wait for it.
func (e *Env) Word(ctx context.Context, t Told) llm.Text {
	return e.LLM.Reword(ctx, t.Purpose, t.Text, t.Facts)
}

// Tell explains something: a shift (debrief), an inquiry, an item of the
// bulletin, a rule, a lesson, how the player is doing (progress), or answers
// a question to a colleague.
func (g *Game) Tell(what, id string) (Told, error) {
	switch what {
	case "debrief":
		r, err := g.Session(id)
		if err != nil {
			return Told{}, err
		}
		return g.debrief(r), nil
	case "inquiry":
		return g.explains(id)
	case "bulletin":
		i := slices.IndexFunc(g.World.Bulletin, func(it *world.Item) bool { return it.ID == id })
		if i < 0 {
			return Told{}, fmt.Errorf("%w: no news %q", store.ErrNotFound, id)
		}
		it := g.World.Bulletin[i]
		return Told{By: "the bulletin", Purpose: "a facility's news bulletin", Text: it.Text, Facts: []string{it.Title, it.Text}}, nil
	case "rule":
		r := policy.ByID(id)
		if r == nil {
			return Told{}, fmt.Errorf("%w: no rule %q", store.ErrNotFound, id)
		}
		return g.rule(*r), nil
	case "lesson":
		l := career.FindLesson(id)
		if l == nil {
			return Told{}, fmt.Errorf("%w: no lesson %q", store.ErrNotFound, id)
		}
		text := l.Title + ". " + strings.Join(l.Body, " ")
		if l.Limits != "" {
			text += " In this simulation: " + l.Limits
		}
		return Told{By: "the training department", Purpose: "an instructor's explanation", Text: text, Facts: l.Body, Rules: l.Rules}, nil
	case "progress":
		return g.progress(), nil
	case "question":
		return g.answer(id)
	}
	return Told{}, errors.New("explain what?")
}

func (g *Game) debrief(r *Record) Told {
	rep := r.Report
	t := Told{By: "the supervisor", Purpose: "a supervisor's debriefing after a shift"}
	if p := g.World.Person(r.Setup.Mentor); p != nil {
		t.By = p.Name
	} else if p := g.supervisor(""); p != nil {
		t.By = p.Name
	}
	if !rep.Rated {
		t.Text = "This session was not rated, so there is nothing to go through."
		return t
	}
	t.Facts = append(t.Facts, fmt.Sprintf("The score is %d of 100.", rep.Score), fmt.Sprintf("%d findings were major and %d minor.", rep.Major, rep.Minor))
	text := []string{fmt.Sprintf("Let's go through %s. You had %d points.", r.Setup.ID, rep.Score)}
	if rep.Major+rep.Minor == 0 {
		text = append(text, "I saw nothing that went against a rule.")
	} else {
		text = append(text, fmt.Sprintf("There were %d major and %d minor findings.", rep.Major, rep.Minor))
	}
	for _, a := range rep.Advice {
		t.Facts = append(t.Facts, a.Text)
		text = append(text, a.Text)
	}
	for _, n := range r.Notes {
		t.Facts = append(t.Facts, n)
		text = append(text, "For the check: "+n+".")
	}
	if len(r.Cases)+len(r.Inquiries) > 0 {
		text = append(text, "Something will be looked at more closely: "+strings.Join(append(slices.Clone(r.Cases), r.Inquiries...), ", ")+".")
	}
	t.Text = strings.Join(text, " ")
	return t
}

func (g *Game) explains(id string) (Told, error) {
	q := g.Inquiry(id)
	if q == nil {
		return Told{}, fmt.Errorf("%w: no inquiry %q", store.ErrNotFound, id)
	}
	t := Told{By: "the supervisor", Purpose: "a supervisor explaining an investigation"}
	t.Text = fmt.Sprintf("%s is about %s: %s.", q.ID, engine.CallName(q.Callsign, ""), strings.TrimSuffix(q.Text, "."))
	if q.Outcome == nil {
		t.Text += " It is still being looked into. The radar track, the recording and what everybody says are kept."
		t.Facts = []string{q.Text}
		return t, nil
	}
	t.Facts = append([]string{q.Text, q.Outcome.Action}, q.Outcome.Findings...)
	t.Text += " What was found: " + strings.Join(q.Outcome.Findings, " ") + " " + q.Outcome.Action
	return t, nil
}

func (g *Game) rule(r policy.Rule) Told {
	t := Told{By: "the training department", Purpose: "an instructor's explanation of a rule", Rules: []string{r.ID}, Facts: []string{r.Summary}}
	t.Text = r.Title + ". " + r.Summary
	r, _, _ = r.On(g.World.Now)
	from := r.Source
	if r.Edition != "" {
		from += " (" + r.Edition + ")"
	}
	if r.Section != "" {
		from += ", paragraph " + r.Section
	}
	switch r.Status {
	case policy.Verified:
		t.Text += " That is from " + from + "."
	case policy.Simplified:
		t.Text += " That is a simplified form of " + from + "."
	case policy.Unverified:
		t.Text += " I could not check that against " + from + ", so nobody is graded by it."
	default:
		t.Text += " That is a rule of this game."
	}
	if s := policy.SourceOf(r); s != nil {
		if ok, why := s.InForce(g.World.Now); !ok && r.Status != policy.Unverified {
			t.Text += " Note: " + why + "."
		}
	}
	t.Facts = append(t.Facts, t.Text)
	return t
}

func (g *Game) progress() Told {
	t := Told{By: "the supervisor", Purpose: "a supervisor talking with a controller about their progress"}
	if p := g.supervisor(""); p != nil {
		t.By = p.Name
	}
	p := g.Profile
	t.Text = fmt.Sprintf("You have worked %d shifts and %.1f hours on position.", len(p.Shifts), p.Hours())
	if s := p.Next(); s == nil {
		t.Text += " You hold every qualification there is here."
	} else if s.Ready {
		t.Text += " You are ready for the next step: " + s.Title + "."
	} else {
		t.Text += " Next is " + s.Title + ". Still missing: " + strings.Join(s.Missing, ", ") + "."
	}
	if n := len(p.Shifts); n > 0 {
		sum, k := 0, 0
		for _, s := range p.Shifts[max(0, n-5):] {
			sum, k = sum+s.Score, k+1
		}
		t.Text += fmt.Sprintf(" Your latest shifts came to %d points on average.", sum/k)
	}
	t.Facts = []string{t.Text}
	return t
}

// common are words that say nothing about the subject of a question.
var common = strings.Fields("what when where which that this with from have does should would could there their about aircraft controller pilot need must know the and for how are can you why who may use rule tell")

// answer has a colleague answer a question from the rules on file. Somebody
// who does not find it says so.
func (g *Game) answer(q string) (Told, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 400 {
		return Told{}, errors.New("ask something in a sentence or two")
	}
	t := Told{By: "a colleague", Purpose: "a controller answering a colleague's question"}
	if ps := g.World.Mentors("tower"); len(ps) > 0 {
		t.By = ps[0].Name
	}
	split := func(s string) []string {
		ws := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !(r >= 'a' && r <= 'z') })
		out := ws[:0]
		for _, w := range ws {
			if len(w) > 2 && !slices.Contains(common, w) {
				out = append(out, stem(w))
			}
		}
		return out
	}
	ask := split(q)
	best, points := policy.Rule{}, 0
	for _, r := range policy.Search("", "", "", g.Profile.Mode) {
		n := 0
		title, body := split(r.Title+" "+strings.Join(r.Topics, " ")+" "+r.ID), split(r.Summary)
		for _, w := range ask {
			if slices.Contains(title, w) {
				n += 3
			} else if slices.Contains(body, w) {
				n++
			}
		}
		if n > points {
			best, points = r, n
		}
	}
	if points < 3 {
		t.Text = "I don't know that for sure, and I'd rather not guess. Look in the library or ask the training department."
		return t, nil
	}
	r := g.rule(best)
	t.Text, t.Facts, t.Rules = r.Text, r.Facts, r.Rules
	return t, nil
}

// stem takes common endings off, so that landing finds landings.
func stem(w string) string {
	for _, e := range []string{"ings", "ing", "es", "ed", "s"} {
		if s, ok := strings.CutSuffix(w, e); ok && len(s) > 3 {
			return s
		}
	}
	return w
}
