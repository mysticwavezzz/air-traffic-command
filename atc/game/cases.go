package game

import (
	"fmt"
	"slices"
	"time"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/review"
)

// ReportTime is how long the player has to write a report before a case is
// decided without one.
const ReportTime = 72 * time.Hour

// opened starts the reviews of what happened in a session.
func (g *Game) opened(r *Record, events []event.Event, kinds map[string]string) {
	cs := review.Find(r.Setup.ID, events, player, kinds, g.Settings.Cases+1)
	g.Settings.Cases += len(cs)
	for _, c := range cs {
		r.Cases = append(r.Cases, c.ID)
		g.Cases = append(g.Cases, c)
		g.Profile.Tell(r.End, "quality office", fmt.Sprintf("We are looking at what happened at %s UTC in %s (%s). Please describe it from your point of view. Nothing has been decided about the reason.",
			c.Opened.UTC().Format("15:04"), r.Setup.ID, c.Text), c.ID)
	}
}

// Case returns a case, or nil.
func (g *Game) Case(id string) *review.Case {
	if i := slices.IndexFunc(g.Cases, func(c *review.Case) bool { return c.ID == id }); i >= 0 {
		return g.Cases[i]
	}
	return nil
}

func (g *Game) find(id string) (*review.Case, error) {
	if g.Shift != nil {
		return nil, ErrBusy
	}
	if g.pending != nil {
		return nil, ErrPending
	}
	if c := g.Case(id); c != nil {
		return c, nil
	}
	return nil, fmt.Errorf("no case %q", id)
}

// Submit hands in the player's report, which the supervisor then reviews.
func (g *Game) Submit(id, text string, factors ...string) (*review.Case, error) {
	c, err := g.find(id)
	if err != nil {
		return nil, err
	}
	if err := c.Submit(text, factors, g.World.Now); err != nil {
		return nil, err
	}
	g.proceed()
	return c, g.Store()
}

// Accept agrees with a decision.
func (g *Game) Accept(id string) (*review.Case, error) {
	c, err := g.find(id)
	if err != nil {
		return nil, err
	}
	if err := c.Accept(g.World.Now); err != nil {
		return nil, err
	}
	return c, g.Store()
}

// Appeal has a decision looked at again by somebody else.
func (g *Game) Appeal(id, text string) (*review.Case, error) {
	c, err := g.find(id)
	if err != nil {
		return nil, err
	}
	if err := c.Contest(text, g.World.Now); err != nil {
		return nil, err
	}
	g.proceed()
	return c, g.Store()
}

// past counts the earlier cases of the last ten shifts that were put down to
// the player.
func (g *Game) past(c *review.Case) int {
	recent := map[string]bool{}
	for i := len(g.Profile.Shifts) - 1; i >= 0 && len(recent) < 10; i-- {
		if s := g.Profile.Shifts[i]; !s.Practice {
			recent[s.Session] = true
		}
	}
	n := 0
	for _, o := range g.Cases {
		if o == c {
			break
		}
		if d := o.Final(); d != nil && d.Cause == review.Controller && recent[o.Session] {
			n++
		}
	}
	return n
}

// proceed moves cases on that wait for somebody other than the player.
func (g *Game) proceed() {
	now := g.World.Now
	for _, c := range g.Cases {
		switch {
		case c.State == review.Reported || c.State == review.Open && now.Sub(c.Opened) > ReportTime:
			by := g.supervisor("")
			if by == nil || c.Decide(by.ID, g.past(c), now) != nil {
				continue
			}
			g.apply(c, c.Decision)
			if c.Form != nil {
				g.World.Trusts(by.ID, 1, "reported openly in "+c.ID)
			}
			g.Profile.Tell(now, by.Name, "I have reviewed "+c.ID+". "+outcome(c.Decision)+" You can accept this or ask for a second review.", c.ID)
		case c.State == review.Appealed:
			by := g.supervisor(c.Decision.By)
			if by == nil || c.Hear(by.ID, now) != nil {
				continue
			}
			if c.Second.Remedy != c.Decision.Remedy {
				g.Profile.Waive(c.ID, now)
				g.apply(c, c.Second)
			}
			g.Profile.Tell(now, by.Name, "I have looked at "+c.ID+" again. "+outcome(c.Second), c.ID)
		}
	}
}

func outcome(d *review.Decision) string {
	cause := map[review.Cause]string{review.Controller: "The reason was the instruction given.", review.Pilot: "The reason was on the flight deck, not with you.",
		review.System: "The reason was technical, not your work.", review.Undetermined: "The reason cannot be put down to one person."}[d.Cause]
	what := map[review.Remedy]string{review.NoAction: "Nothing follows from it.", review.Coaching: "Please read the notes on it; nothing else follows.",
		review.Refresher: "Please take the lesson \"" + d.Lesson + "\" again. You can go on working.",
		review.Retrain:   "Please take the lesson \"" + d.Lesson + "\" again and do the practical check before you work the position again."}[d.Remedy]
	why := ""
	for i, r := range d.Reasons {
		if i > 0 {
			why += "; "
		}
		why += r
	}
	return cause + " (" + why + ".) " + what
}

// apply sets the training that a decision asks for.
func (g *Game) apply(c *review.Case, d *review.Decision) {
	switch d.Remedy {
	case review.Refresher:
		g.Profile.Require(career.Training{Case: c.ID, Kind: c.Kind, Lessons: []string{d.Lesson}, Set: d.At})
	case review.Retrain:
		check := c.Kind + "-basic"
		if review.ExerciseFor(check) == nil {
			check = ""
		}
		g.Profile.Require(career.Training{Case: c.ID, Kind: c.Kind, Lessons: []string{d.Lesson}, Check: check, Set: d.At, Suspends: true})
	}
}
