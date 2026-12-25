package review

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/policy"
)

// State is how far a case has got.
type State string

const (
	Open     State = "awaiting_report" // the controller is asked for their view
	Reported State = "under_review"
	Decided  State = "decided"
	Appealed State = "appealed"
	Closed   State = "closed"
)

// Cause is what a review takes the reason of an event to be.
type Cause string

const (
	Controller   Cause = "controller"
	Pilot        Cause = "pilot"
	System       Cause = "system" // of the simulation or the facility
	Undetermined Cause = "undetermined"
)

// Remedy is what follows from a review.
type Remedy string

const (
	NoAction  Remedy = "no_action"
	Coaching  Remedy = "coaching"
	Refresher Remedy = "refresher" // a lesson again
	Retrain   Remedy = "retrain"   // a lesson and a check, off the position until then
)

// Evidence is what a case is judged by, taken from the log when it is opened.
type Evidence struct {
	Events     []event.Event     `json:"events"`
	Transcript []string          `json:"transcript"`
	Positions  map[string]string `json:"positions"` // who worked what
	Weather    string            `json:"weather,omitempty"`
	Aircraft   int               `json:"aircraft"`            // on the controller's frequencies then
	Inherited  bool              `json:"inherited,omitempty"` // taken over less than two minutes before
	Doubts     []string          `json:"doubts,omitempty"`
	Track      []Fix             `json:"track,omitempty"`      // where the aircraft concerned were
	Statements []Statement       `json:"statements,omitempty"` // of the crews
	Known      Known             `json:"known,omitzero"`
}

// Form is the controller's own report.
type Form struct {
	Text    string   `json:"text"`
	Factors []string `json:"factors,omitempty"`
	At      time.Time
}

// Factors a report may name.
var Factors = []string{"workload", "misunderstanding", "coordination", "distraction", "equipment", "traffic", "none"}

// Decision ends a review.
type Decision struct {
	By      string    `json:"by"`
	At      time.Time `json:"at"`
	Cause   Cause     `json:"cause"`
	Remedy  Remedy    `json:"remedy"`
	Reasons []string  `json:"reasons"`
	Lesson  string    `json:"lesson,omitempty"`
}

// Case follows up on one event.
type Case struct {
	ID       string    `json:"id"`
	Session  string    `json:"session"`
	Opened   time.Time `json:"opened"`
	Event    uint64    `json:"event"` // the finding
	Rule     string    `json:"rule"`
	Severity string    `json:"severity"`
	Text     string    `json:"text"`
	Who      string    `json:"who"`
	Position string    `json:"position"`
	Kind     string    `json:"kind"` // of the position
	Callsign string    `json:"callsign"`
	Again    []uint64  `json:"again,omitempty"` // the same in the same session
	State    State     `json:"state"`
	Evidence Evidence  `json:"evidence"`
	Form     *Form     `json:"form,omitempty"`
	Decision *Decision `json:"decision,omitempty"`
	Appeal   *Form     `json:"appeal,omitempty"`
	Second   *Decision `json:"second,omitempty"` // after the appeal
	History  []Entry   `json:"history"`
}

// Entry is a step of a case.
type Entry struct {
	At    time.Time `json:"at"`
	State State     `json:"state"`
	By    string    `json:"by"`
}

var ErrState = errors.New("not possible at this point of the case")

func (c *Case) enter(s State, by string, at time.Time) {
	c.State = s
	c.History = append(c.History, Entry{at, s, by})
}

// Find opens cases for the major findings about somebody's work in a
// session, one for each rule. kinds gives the kind of each position.
func Find(session string, events []event.Event, who string, kinds map[string]string, from int) []*Case {
	var out []*Case
	for i, e := range events {
		if e.Type != "rule.finding" || e.Actor != who || e.Data["severity"] != policy.Major.String() {
			continue
		}
		if i := slices.IndexFunc(out, func(c *Case) bool { return c.Rule == e.Data["rule"] }); i >= 0 {
			out[i].Again = append(out[i].Again, e.Seq)
			continue
		}
		c := &Case{ID: fmt.Sprintf("CASE-%04d", from+len(out)), Session: session, Event: e.Seq, Rule: e.Data["rule"], Severity: e.Data["severity"],
			Text: e.Data["text"], Who: who, Position: e.Data["position"], Kind: kinds[e.Data["position"]], Callsign: e.Entity,
			Evidence: gather(events, i, who)}
		c.Opened = e.Time
		c.enter(Open, "quality office", e.Time)
		out = append(out, c)
	}
	return out
}

// gather collects what bears on the finding at index i.
func gather(events []event.Event, i int, who string) Evidence {
	f := events[i]
	ev := Evidence{Positions: map[string]string{}}
	about := func(e event.Event) bool {
		if e.Entity == f.Entity || e.Actor == f.Entity {
			return true
		}
		return e.Entity != "" && strings.Contains(f.Data["text"], e.Entity) || e.Actor != "" && e.Actor != who && strings.Contains(f.Data["text"], e.Actor)
	}
	on := map[string]time.Time{}
	owned := time.Time{}
	for k, e := range events {
		if e.Time.After(f.Time.Add(time.Minute)) {
			break
		}
		switch e.Type {
		case "position.opened":
			ev.Positions[e.Entity] = e.Data["staff"]
		case "position.combined":
			ev.Positions[e.Entity] = "combined with " + e.Data["into"]
		case "relief.complete":
			ev.Positions[e.Entity] = e.Data["on"]
			if e.Data["on"] == who && f.Time.Sub(e.Time) < 2*time.Minute && !e.Time.After(f.Time) {
				ev.Inherited = true
			}
		case "runway.flow":
			if e.Data["metar"] != "" {
				ev.Weather = e.Data["metar"]
			}
		case "ownership.transferred":
			if e.Entity == f.Entity && !e.Time.After(f.Time) {
				owned = e.Time
			}
		case "clearance.issued":
			if e.Actor == who && !e.Time.After(f.Time) {
				on[e.Entity] = e.Time
			}
		}
		if e.Time.Before(f.Time.Add(-4 * time.Minute)) {
			continue
		}
		near := about(e)
		if near && e.Type != "radar.assist" || e.Type == "error" {
			ev.Events = append(ev.Events, e)
		}
		if near && (e.Type == "radio.transmission" || e.Type == "radio.blocked") {
			ev.Transcript = append(ev.Transcript, e.Time.UTC().Format("15:04:05")+" "+e.Actor+": "+e.Data["text"])
		}
		if k > i {
			continue
		}
		switch {
		case near && e.Type == "radio.readback_error":
			ev.Doubts = append(ev.Doubts, "the crew read something back wrongly")
		case near && e.Type == "radio.blocked":
			ev.Doubts = append(ev.Doubts, "a transmission was blocked")
		case near && e.Type == "pilot.deviation":
			ev.Doubts = append(ev.Doubts, "the crew did something other than what it had read back")
		case e.Type == "error":
			ev.Doubts = append(ev.Doubts, "the simulation reported an error")
		}
	}
	for _, t := range on {
		if f.Time.Sub(t) < 10*time.Minute {
			ev.Aircraft++
		}
	}
	// An aircraft that somebody else had until just now came with its
	// problem, unless something was said to it since.
	if !owned.IsZero() && f.Time.Sub(owned) < 2*time.Minute && on[f.Entity].Before(owned) {
		ev.Inherited = true
	}
	var more []string
	ev.Known, more = knew(events, f, who, about)
	ev.Doubts = append(ev.Doubts, more...)
	if r := policy.ByID(f.Data["rule"]); r != nil && r.Status == policy.Simplified {
		ev.Doubts = append(ev.Doubts, "the rule is checked in a simplified form")
	}
	return ev
}

// Submit adds the controller's report.
func (c *Case) Submit(text string, factors []string, at time.Time) error {
	if c.State != Open {
		return fmt.Errorf("%w: it is %s", ErrState, c.State)
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("the report is empty")
	}
	for _, f := range factors {
		if !slices.Contains(Factors, f) {
			return fmt.Errorf("unknown factor %q", f)
		}
	}
	c.Form = &Form{Text: text, Factors: factors, At: at}
	c.enter(Reported, c.Who, at)
	return nil
}

// Busy is how many aircraft count as a heavy load.
const Busy = 8

// watched are the rules that a controller keeps by looking at the display.
var watched = []string{"radar-separation", "sector-boundary", "handoff", "same-runway-arr"}

// Cause works out the reason of the event from the evidence, not from who
// was on position.
func (c *Case) cause() (Cause, []string) {
	doubt := func(s string) bool {
		return slices.ContainsFunc(c.Evidence.Doubts, func(d string) bool { return strings.Contains(d, s) })
	}
	switch {
	case doubt("other than what it had read back"):
		return Pilot, []string{"the crew did not do what it was told and had read back"}
	case doubt("reported an error"):
		return System, []string{"the simulation had a fault at the time"}
	case doubt("the display did not show") && slices.Contains(watched, c.Rule):
		return Unobservable, []string{"the display did not show the aircraft, or not where it was"}
	case doubt("recognizer was not certain"):
		return Recognition, []string{"the instruction was understood with little certainty, so it may not be what was said"}
	case doubt("the last instruction to"):
		return Computer, []string{"it followed from what a simulated controller had told the aircraft"}
	case c.Evidence.Inherited:
		return Undetermined, []string{"the situation had only just been taken over"}
	case doubt("read something back wrongly") && !strings.HasPrefix(c.Rule, "readback"):
		return Undetermined, []string{"the crew had misunderstood something, which was not caught"}
	}
	return Controller, []string{"the clearance led to the event"}
}

// Decide is the supervisor's review. past is how many earlier cases in the
// last ten shifts were put down to the same controller. A case can be
// decided without a report once the controller had the chance to write one.
func (c *Case) Decide(by string, past int, at time.Time) error {
	if c.State != Open && c.State != Reported {
		return fmt.Errorf("%w: it is %s", ErrState, c.State)
	}
	if by == c.Who {
		return errors.New("nobody decides their own case")
	}
	d := &Decision{By: by, At: at}
	d.Cause, d.Reasons = c.cause()
	switch d.Cause {
	case Pilot, System, Recognition, Computer, Unobservable:
		d.Remedy = NoAction
	case Undetermined:
		d.Remedy = NoAction
		if past > 1 {
			d.Remedy = Coaching
		}
	case Controller:
		level := min(past, 2)
		if past > 0 {
			d.Reasons = append(d.Reasons, fmt.Sprintf("%d earlier cases in the last ten shifts", past))
		}
		if n := len(c.Again); n > 0 {
			d.Reasons = append(d.Reasons, fmt.Sprintf("it happened %d times in the session", n+1))
			if n >= 2 {
				level = min(level+1, 2)
			}
		}
		if c.Form != nil {
			d.Reasons = append(d.Reasons, "the controller reported it")
			if level == 2 && past < 4 {
				level = 1
			}
		}
		d.Remedy = []Remedy{Coaching, Refresher, Retrain}[level]
	}
	if d.Remedy == Refresher || d.Remedy == Retrain {
		if d.Lesson = lessonFor[c.Rule]; d.Lesson == "" {
			d.Remedy = Coaching
		}
	}
	c.Decision = d
	c.enter(Decided, by, at)
	return nil
}

// Contest appeals against a decision.
func (c *Case) Contest(text string, at time.Time) error {
	if c.State != Decided || c.Second != nil {
		return fmt.Errorf("%w: it is %s", ErrState, c.State)
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("the appeal gives no reason")
	}
	c.Appeal = &Form{Text: text, At: at}
	c.enter(Appealed, c.Who, at)
	return nil
}

// Hear is the second review, by somebody else. It weighs what the first did
// not have to: the doubts and the workload.
func (c *Case) Hear(by string, at time.Time) error {
	if c.State != Appealed {
		return fmt.Errorf("%w: it is %s", ErrState, c.State)
	}
	if by == c.Who || by == c.Decision.By {
		return errors.New("an appeal is heard by somebody who has not decided the case")
	}
	d := *c.Decision
	d.By, d.At, d.Reasons = by, at, nil
	order := []Remedy{NoAction, Coaching, Refresher, Retrain}
	level := slices.Index(order, d.Remedy)
	if len(c.Evidence.Doubts) > 0 {
		level--
		d.Reasons = append(d.Reasons, "there is doubt: "+strings.Join(unique(c.Evidence.Doubts), "; "))
	}
	if c.Evidence.Aircraft >= Busy {
		level--
		d.Reasons = append(d.Reasons, fmt.Sprintf("%d aircraft were being worked", c.Evidence.Aircraft))
	}
	if len(d.Reasons) == 0 {
		d.Reasons = []string{"nothing in the record speaks against the first decision"}
	}
	d.Remedy = order[max(0, level)]
	if d.Remedy == NoAction || d.Remedy == Coaching {
		d.Lesson = ""
	}
	c.Second = &d
	c.enter(Closed, by, at)
	return nil
}

// Accept closes a case without an appeal.
func (c *Case) Accept(at time.Time) error {
	if c.State != Decided {
		return fmt.Errorf("%w: it is %s", ErrState, c.State)
	}
	c.enter(Closed, c.Who, at)
	return nil
}

// Final is the decision that counts, or nil.
func (c *Case) Final() *Decision {
	if c.Second != nil {
		return c.Second
	}
	return c.Decision
}

func unique(ss []string) []string {
	ss = slices.Clone(ss)
	slices.Sort(ss)
	return slices.Compact(ss)
}
