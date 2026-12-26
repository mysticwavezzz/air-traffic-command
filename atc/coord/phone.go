package coord

import (
	"fmt"
	"strconv"
	"time"
)

type CallState string

const (
	Ringing CallState = "ringing"
	Talking CallState = "talking"
	OnHold  CallState = "hold"
	Ended   CallState = "ended"
	Missed  CallState = "missed"
)

// Topic is what a call is about. It decides what an agreement does.
type Topic string

const (
	TopicRelease   Topic = "release"   // approval for a departure
	TopicPointOut  Topic = "point_out" // an aircraft that will pass through
	TopicRunway    Topic = "runway"    // a change of runways
	TopicSpacing   Topic = "spacing"   // more room between arrivals
	TopicStaffing  Topic = "staffing"  // open, combine or relieve a position
	TopicDeviation Topic = "deviation" // a possible deviation
	TopicInfo      Topic = "information"
)

type Line struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	Text string    `json:"text"`
}

// Call is an interphone call between two positions.
type Call struct {
	ID      int       `json:"id"`
	From    string    `json:"from"`
	To      string    `json:"to"`
	Topic   Topic     `json:"topic"`
	Subject string    `json:"subject,omitempty"` // a callsign, a runway, a position
	State   CallState `json:"state"`
	Since   time.Time `json:"since"`
	Lines   []Line    `json:"transcript"`
	Outcome string    `json:"outcome,omitempty"` // approved, denied, noted
	Heard   time.Time `json:"-"`                 // the key was last held down on it
}

// LastHeard is when something was last said on a call, by anybody, or the key
// was last held down on it. A call is not ended while it is being spoken.
func (c *Call) LastHeard() time.Time {
	t := c.Since
	if c.Heard.After(t) {
		t = c.Heard
	}
	if n := len(c.Lines); n > 0 && c.Lines[n-1].At.After(t) {
		t = c.Lines[n-1].At
	}
	return t
}

// RingTime is how long a call rings before the caller gives up.
const RingTime = 45 * time.Second

// Ring calls another position.
func (b *Board) Ring(from, to string, topic Topic, subject, text string, now time.Time) (*Call, error) {
	if b.Positions[to] == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoPosition, to)
	}
	if b.Working(from) == b.Working(to) {
		return nil, fmt.Errorf("%w: %s and %s are one position now", ErrInvalid, from, to)
	}
	for _, c := range b.Calls {
		if c.From == from && c.To == to && c.Topic == topic && c.Subject == subject && c.State != Ended && c.State != Missed {
			return nil, fmt.Errorf("%w: that call is on the line already", ErrState)
		}
	}
	c := &Call{ID: b.id(), From: from, To: to, Topic: topic, Subject: subject, State: Ringing, Since: now}
	if text != "" {
		c.Lines = []Line{{now, from, text}}
	}
	b.Calls = append(b.Calls, c)
	b.notify("phone.ringing", strconv.Itoa(c.ID), "from", from, "to", to, "topic", string(topic), "subject", subject)
	return c, nil
}

// Call returns a call by its number, or nil.
func (b *Board) Call(id int) *Call {
	for _, c := range b.Calls {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// party checks that somebody is on a call and returns the position they are
// on it as.
func (b *Board) party(id int, staff string, states ...CallState) (*Call, string, error) {
	c := b.Call(id)
	if c == nil {
		return nil, "", fmt.Errorf("%w: call %d", ErrState, id)
	}
	ok := false
	for _, s := range states {
		ok = ok || c.State == s
	}
	if !ok {
		return nil, "", fmt.Errorf("%w: the call is %s", ErrState, c.State)
	}
	for _, p := range []string{c.To, c.From} {
		if staff != "" && b.Staff(p) == staff {
			return c, p, nil
		}
	}
	return nil, "", fmt.Errorf("%w: not your call", ErrNotOwner)
}

func (b *Board) setCall(c *Call, s CallState, now time.Time) {
	c.State, c.Since = s, now
	b.notify("phone."+string(s), strconv.Itoa(c.ID), "from", c.From, "to", c.To, "topic", string(c.Topic), "outcome", c.Outcome)
}

func (b *Board) Answer(id int, staff string, now time.Time) error {
	c, as, err := b.party(id, staff, Ringing)
	if err != nil {
		return err
	}
	if as != c.To {
		return fmt.Errorf("%w: you are calling", ErrState)
	}
	b.setCall(c, Talking, now)
	return nil
}

// Hold puts a call on hold, or takes it off.
func (b *Board) Hold(id int, staff string, hold bool, now time.Time) error {
	from, to := Talking, OnHold
	if !hold {
		from, to = OnHold, Talking
	}
	c, _, err := b.party(id, staff, from)
	if err == nil {
		b.setCall(c, to, now)
	}
	return err
}

func (b *Board) Say(id int, staff, text string, now time.Time) error {
	c, as, err := b.party(id, staff, Talking)
	if err == nil {
		c.Lines = append(c.Lines, Line{now, as, text})
	}
	return err
}

// Keep says that the key is still held down on a call, so the call is not
// ended while it is being spoken.
func (b *Board) Keep(id int, staff string, now time.Time) error {
	c, _, err := b.party(id, staff, Talking)
	if err != nil {
		return err
	}
	c.Heard = now
	return nil
}

// Resolve ends a call with an outcome. Only the position that was called can
// approve or deny what was asked.
func (b *Board) Resolve(id int, staff, outcome, text string, now time.Time) error {
	c, as, err := b.party(id, staff, Talking)
	if err != nil {
		return err
	}
	switch outcome {
	case "approved", "denied":
		if as != c.To {
			return fmt.Errorf("%w: %s has to decide", ErrNotOwner, c.To)
		}
	case "noted":
	default:
		return fmt.Errorf("%w: outcome %q", ErrInvalid, outcome)
	}
	if text != "" {
		c.Lines = append(c.Lines, Line{now, as, text})
	}
	c.Outcome = outcome
	b.setCall(c, Ended, now)
	return nil
}

// ExpireCalls ends calls that rang for too long.
func (b *Board) ExpireCalls(now time.Time) {
	for _, c := range b.Calls {
		if c.State == Ringing && now.Sub(c.Since) > RingTime {
			b.setCall(c, Missed, now)
		}
	}
}

// BriefItem is a point of a position relief briefing.
type BriefItem struct {
	Topic string `json:"topic"`
	Text  string `json:"text"`
	Ack   bool   `json:"ack"`
}

// Relief is a change of controller on a position (7110.65 2-1-24).
type Relief struct {
	ID       int         `json:"id"`
	Position string      `json:"position"`
	Off      string      `json:"off"`
	On       string      `json:"on"`
	Into     string      `json:"into,omitempty"` // the position it is combined into
	Items    []BriefItem `json:"items"`
	Started  time.Time   `json:"started"`
	Done     time.Time   `json:"done,omitzero"`
	Dropped  bool        `json:"dropped,omitempty"`
}

// StartRelief begins a briefing. The position stays with who has it until the
// other one has acknowledged every item and takes it.
func (b *Board) StartRelief(position, on string, items []BriefItem, now time.Time) (*Relief, error) {
	p := b.Positions[position]
	if p == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoPosition, position)
	}
	off := b.Staff(position) // of the position it is combined into, if it is
	if on == "" || on == off {
		return nil, fmt.Errorf("%w: relieved by %q", ErrInvalid, on)
	}
	if b.briefing(position) {
		return nil, fmt.Errorf("%w: %s is being briefed already", ErrState, position)
	}
	r := &Relief{ID: b.id(), Position: position, Off: off, On: on, Items: items, Started: now}
	b.Reliefs = append(b.Reliefs, r)
	b.notify("relief.started", position, "off", r.Off, "on", on)
	return r, nil
}

// StartCombining begins the briefing for combining a position into another,
// whose controller takes it over.
func (b *Board) StartCombining(position, into string, items []BriefItem, now time.Time) (*Relief, error) {
	if b.Positions[into] == nil || into == position {
		return nil, fmt.Errorf("%w: into %q", ErrInvalid, into)
	}
	r, err := b.StartRelief(position, b.Staff(into), items, now)
	if err == nil {
		r.Into = into
	}
	return r, err
}

func (b *Board) briefing(position string) bool {
	for _, r := range b.Reliefs {
		if r.Position == position && r.Done.IsZero() && !r.Dropped {
			return true
		}
	}
	return false
}

// DropRelief ends a briefing without a change.
func (b *Board) DropRelief(id int) error {
	for _, r := range b.Reliefs {
		if r.ID == id && r.Done.IsZero() && !r.Dropped {
			r.Dropped = true
			b.notify("relief.dropped", r.Position, "off", r.Off, "on", r.On)
			return nil
		}
	}
	return ErrState
}

func (b *Board) AckRelief(id, item int) error {
	for _, r := range b.Reliefs {
		if r.ID == id && r.Done.IsZero() && item >= 0 && item < len(r.Items) {
			r.Items[item].Ack = true
			return nil
		}
	}
	return ErrState
}

// FinishRelief gives the position to the relieving controller.
func (b *Board) FinishRelief(id int, now time.Time) error {
	for _, r := range b.Reliefs {
		if r.ID != id || !r.Done.IsZero() || r.Dropped {
			continue
		}
		for _, it := range r.Items {
			if !it.Ack {
				return fmt.Errorf("%w: %s has not been acknowledged", ErrState, it.Topic)
			}
		}
		if b.Staff(r.Position) != r.Off {
			return fmt.Errorf("%w: %s no longer has %s", ErrState, r.Off, r.Position)
		}
		c := Change{Position: r.Position, Staff: r.On}
		if r.Into != "" {
			c = Change{Position: r.Position, Into: r.Into}
		}
		if err := b.Reconfigure([]Change{c}); err != nil { // it makes the whole change or none of it
			return err
		}
		r.Done = now
		b.notify("relief.complete", r.Position, "off", r.Off, "on", r.On, "items", strconv.Itoa(len(r.Items)))
		return nil
	}
	return ErrState
}
