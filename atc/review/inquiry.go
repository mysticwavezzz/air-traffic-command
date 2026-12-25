package review

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
)

// Fix is where an aircraft was at a moment, as the radar recorded it.
type Fix struct {
	At       time.Time `json:"at"`
	Callsign string    `json:"callsign"`
	Lat      float64   `json:"lat"`
	Lon      float64   `json:"lon"`
	Altitude int       `json:"altitude"`
	Heading  int       `json:"heading"`
	Speed    int       `json:"speed"`
	Phase    string    `json:"phase,omitempty"`
	Owner    string    `json:"owner,omitempty"`
}

// Statement is what somebody involved says about an event. It is a claim,
// which the recording may contradict.
type Statement struct {
	By   string    `json:"by"`
	Role string    `json:"role"` // crew or controller
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Observed is a deviation as the shift reports it.
type Observed struct {
	Callsign string
	Position string
	Kind     string
	Text     string
	Event    uint64
	At       time.Time
	Notified bool
	Account  string
}

// Inquiry follows up on an aircraft that did something else than it was
// cleared to do. A case asks about a controller's work; an inquiry asks what
// happened, and may find that it was the controller, the crew or both.
type Inquiry struct {
	ID         string      `json:"id"`
	Session    string      `json:"session"`
	Opened     time.Time   `json:"opened"`
	Event      uint64      `json:"event"`
	Callsign   string      `json:"callsign"`
	Position   string      `json:"position"`
	Kind       string      `json:"kind"` // altitude, heading, taxi
	Text       string      `json:"text"`
	Notified   bool        `json:"notified"` // the crew was told on the frequency
	Worked     string      `json:"worked"`   // who had the position
	State      State       `json:"state"`
	Evidence   Evidence    `json:"evidence"`
	Statements []Statement `json:"statements"`
	Outcome    *Result     `json:"outcome,omitempty"`
	History    []Entry     `json:"history"`
}

// Result is what an inquiry finds.
type Result struct {
	By       string    `json:"by"`
	At       time.Time `json:"at"`
	Cause    Cause     `json:"cause"`
	Findings []string  `json:"findings"` // each rests on something in the evidence
	Action   string    `json:"action"`
	Lesson   string    `json:"lesson,omitempty"` // recommended to the controller, not required
	Serious  bool      `json:"serious"`          // separation was lost
}

// Inquire opens an inquiry for each deviation of a session.
func Inquire(session string, seen []Observed, events []event.Event, from int) []*Inquiry {
	var out []*Inquiry
	for _, d := range seen {
		i := slices.IndexFunc(events, func(e event.Event) bool { return e.Seq == d.Event })
		if i < 0 {
			continue
		}
		q := &Inquiry{ID: fmt.Sprintf("DEV-%04d", from+len(out)), Session: session, Opened: d.At, Event: d.Event, Callsign: d.Callsign, Position: d.Position,
			Kind: d.Kind, Text: d.Text, Notified: d.Notified, State: Open, Evidence: gather(events, i, "")}
		q.Worked = q.Evidence.Positions[d.Position]
		// What the simulation knows about the crew's mistake is not
		// evidence. The review has the recording and the statements.
		q.Evidence.Events = slices.DeleteFunc(q.Evidence.Events, func(e event.Event) bool { return e.Type == "pilot.deviation" })
		q.Evidence.Doubts = slices.DeleteFunc(q.Evidence.Doubts, func(s string) bool { return strings.Contains(s, "other than what it had read back") })
		if d.Account != "" {
			q.Statements = append(q.Statements, Statement{By: d.Callsign, Role: "crew", Text: d.Account, At: d.At})
		}
		q.History = append(q.History, Entry{d.At, Open, "quality office"})
		out = append(out, q)
	}
	return out
}

// Say adds the controller's statement.
func (q *Inquiry) Say(by, text string, at time.Time) error {
	if q.State != Open {
		return fmt.Errorf("%w: it is %s", ErrState, q.State)
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("the statement is empty")
	}
	q.Statements = append(q.Statements, Statement{By: by, Role: "controller", Text: text, At: at})
	q.State = Reported
	q.History = append(q.History, Entry{at, Reported, by})
	return nil
}

// Conclude finds what happened from the recording: what was said, what was
// read back, whether that was put right, and where the aircraft went.
func (q *Inquiry) Conclude(by string, at time.Time) error {
	if q.State != Open && q.State != Reported {
		return fmt.Errorf("%w: it is %s", ErrState, q.State)
	}
	o := &Result{By: by, At: at}
	var wrong, corrected, blocked, fault, lost bool
	for _, e := range q.Evidence.Events {
		if e.Time.After(q.Opened) && e.Type != "rule.finding" {
			continue
		}
		switch e.Type {
		case "radio.readback_error":
			wrong, corrected = true, false
		case "clearance.issued":
			corrected = corrected || wrong
		case "radio.blocked":
			blocked = true
		case "error":
			fault = true
		case "rule.finding":
			lost = lost || strings.Contains(e.Data["rule"], "separation")
		}
	}
	add := func(s string) { o.Findings = append(o.Findings, s) }
	if a, b, ok := q.span(); ok {
		add(fmt.Sprintf("the radar recording shows it between %d and %d feet in the two minutes around the event", a, b))
	}
	switch {
	case fault:
		o.Cause, o.Action = System, "No action. The recording has a technical fault."
		add("the simulation reported an error at the time")
	case wrong && !corrected:
		o.Cause, o.Lesson = Controller, lessonFor["readback"]
		o.Action = "The crew flew what it had read back. The lesson on readbacks is recommended to the controller."
		add("the crew read the clearance back wrongly, and nobody corrected it")
	case wrong:
		o.Cause = Pilot
		o.Action = "The crew is asked to look at how it confirms clearances."
		add("the crew read the clearance back wrongly, was corrected, and still flew something else")
	case blocked:
		o.Cause = Undetermined
		o.Action = "No action. The recording does not settle what the crew heard."
		add("a transmission was blocked shortly before")
	default:
		o.Cause = Pilot
		o.Action = "The crew is debriefed by its airline. No action against the controller."
		add("the clearance and its readback agree, and the aircraft did something else")
	}
	for _, s := range q.Statements {
		if s.Role == "crew" && strings.Contains(s.Text, "We flew what we read back") {
			if wrong {
				add("the crew's report agrees with the recording")
			} else {
				add("the crew's report, that it flew what it had read back, is not supported by the recording")
			}
		}
	}
	if !q.Notified && o.Cause == Pilot {
		add("the crew was not told of the possible deviation on the frequency")
	}
	if lost {
		o.Serious = true
		add("separation was lost, which is looked at separately")
		if o.Cause == Pilot {
			o.Action = "The event is referred to the office that oversees the airline. No action against the controller."
		}
	}
	q.Outcome, q.State = o, Closed
	q.History = append(q.History, Entry{at, Closed, by})
	return nil
}

// span is the lowest and highest altitude of the aircraft near the event.
func (q *Inquiry) span() (int, int, bool) {
	lo, hi := math.MaxInt, math.MinInt
	for _, f := range q.Evidence.Track {
		if f.Callsign == q.Callsign && f.Altitude > 0 && f.At.Sub(q.Opened).Abs() <= time.Minute {
			lo, hi = min(lo, f.Altitude), max(hi, f.Altitude)
		}
	}
	return lo, hi, lo <= hi
}
