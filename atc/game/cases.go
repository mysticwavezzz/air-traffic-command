package game

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/review"
)

// ReportTime is how long the player has to write a report before a case is
// decided without one.
const ReportTime = 72 * time.Hour

// opened starts the reviews of what happened in a session.
func (g *Game) opened(r *Record, s *Shift, events []event.Event, kinds map[string]string) {
	cs := review.Find(r.Setup.ID, events, player, kinds, g.Settings.Cases+1)
	g.Settings.Cases += len(cs)
	for _, c := range cs {
		r.Cases = append(r.Cases, c.ID)
		c.Evidence.Track = track(s, c.Opened, c.Callsign, c.Text)
		for _, d := range s.Deviations {
			if d.Account != "" && (d.Callsign == c.Callsign || strings.Contains(c.Text, d.Callsign)) && d.At.Sub(c.Opened).Abs() < 4*time.Minute {
				c.Evidence.Statements = append(c.Evidence.Statements, review.Statement{By: d.Callsign, Role: "crew", Text: d.Account, At: d.At})
			}
		}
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
	for _, id := range g.World.Farewells {
		if p := g.World.Person(id); p != nil {
			g.Profile.Tell(g.World.Now, p.Name, fmt.Sprintf("Today was my last day here: I have %s. I enjoyed the %d shifts we worked together. Good luck.", p.Left, p.Worked), "")
		}
	}
	g.World.Farewells = nil
	defer g.mail()
	g.conclude()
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

// track takes from the recording where the aircraft concerned were from three
// minutes before an event to one after it.
func track(s *Shift, at time.Time, callsign, text string) []review.Fix {
	var out []review.Fix
	for _, f := range s.Tape.Frames {
		t := s.Tape.Start.Add(time.Duration(f.Tick) * time.Second)
		if t.Before(at.Add(-3*time.Minute)) || t.After(at.Add(time.Minute)) {
			continue
		}
		for _, m := range f.Marks {
			if m.Callsign == callsign || strings.Contains(text, m.Callsign) {
				out = append(out, review.Fix{At: t, Callsign: m.Callsign, Lat: m.Lat, Lon: m.Lon, Altitude: m.Altitude, Heading: m.Heading, Speed: m.Speed, Phase: m.Phase, Owner: m.Owner})
			}
		}
	}
	return out
}

// inquire opens inquiries into the aircraft that did not do as cleared at
// the player's positions.
func (g *Game) inquire(r *Record, s *Shift, events []event.Event) {
	var seen []review.Observed
	for _, d := range s.Deviations {
		if slices.Contains(s.Positions, d.Position) {
			seen = append(seen, review.Observed{Callsign: d.Callsign, Position: d.Position, Kind: d.Kind, Text: d.Text, Event: d.Event, At: d.At, Notified: d.Notified, Account: d.Account})
		}
	}
	qs := review.Inquire(s.ID, seen, events, g.Settings.Inquiries+1)
	g.Settings.Inquiries += len(qs)
	for _, q := range qs {
		q.Evidence.Track = track(s, q.Opened, q.Callsign, "")
		r.Inquiries = append(r.Inquiries, q.ID)
		g.Inquiries = append(g.Inquiries, q)
		g.Profile.Tell(r.End, "quality office", fmt.Sprintf("%s did not do as it was cleared at %s UTC (%s). The crew has made a report. You can add a statement of your own; without one it is decided on the recording.",
			q.Callsign, q.Opened.UTC().Format("15:04"), q.Text), q.ID)
	}
}

// Inquiry returns an inquiry, or nil.
func (g *Game) Inquiry(id string) *review.Inquiry {
	if i := slices.IndexFunc(g.Inquiries, func(q *review.Inquiry) bool { return q.ID == id }); i >= 0 {
		return g.Inquiries[i]
	}
	return nil
}

// State adds the player's statement to an inquiry.
func (g *Game) State(id, text string) (*review.Inquiry, error) {
	if g.Shift != nil {
		return nil, ErrBusy
	}
	if g.pending != nil {
		return nil, ErrPending
	}
	q := g.Inquiry(id)
	if q == nil {
		return nil, fmt.Errorf("no inquiry %q", id)
	}
	if err := q.Say(player, text, g.World.Now); err != nil {
		return nil, err
	}
	g.proceed()
	return q, g.Store()
}

// conclude ends the inquiries that are ready, and tells everybody.
func (g *Game) conclude() {
	now := g.World.Now
	for _, q := range g.Inquiries {
		if q.State != review.Reported && (q.State != review.Open || now.Sub(q.Opened) <= ReportTime) {
			continue
		}
		by := g.supervisor("")
		if by == nil || q.Conclude(by.ID, now) != nil {
			continue
		}
		o := q.Outcome
		text := "The inquiry " + q.ID + " about " + q.Callsign + " is closed. What was found: " + strings.Join(o.Findings, "; ") + ". " + o.Action
		if o.Lesson != "" && q.Worked == player {
			g.Profile.Recommend(o.Lesson, q.ID, now)
		}
		g.Profile.Tell(now, by.Name, text, q.ID)
		g.World.Found(q.ID, q.Kind, string(o.Cause), o.Serious)
	}
}

func outcome(d *review.Decision) string {
	cause := map[review.Cause]string{review.Controller: "The reason was the instruction given.", review.Pilot: "The reason was on the flight deck, not with you.",
		review.System: "The reason was technical, not your work.", review.Undetermined: "The reason cannot be put down to one person."}[d.Cause]
	what := map[review.Remedy]string{review.NoAction: "Nothing follows from it.", review.Coaching: "Please read the notes on it; nothing else follows.",
		review.Refresher: "Please take the lesson \"" + lessonTitle(d.Lesson) + "\" again. You can go on working.",
		review.Retrain:   "Please take the lesson \"" + lessonTitle(d.Lesson) + "\" again and do the practical check before you work the position again."}[d.Remedy]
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

// lessonTitle is a lesson as people call it.
func lessonTitle(id string) string {
	if l := career.FindLesson(id); l != nil {
		return l.Title
	}
	return id
}
