package radio

import (
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/order"
)

// Speaker is what kind of station is transmitting, in order of who gets the
// frequency first when several wait for it.
type Speaker int

const (
	Controller Speaker = iota
	PilotReadback
	PilotRequest
)

// Transmission is one use of a frequency.
type Transmission struct {
	ID       int           `json:"id"`
	Channel  string        `json:"channel"` // the position whose frequency it is
	Speaker  Speaker       `json:"speaker"`
	From     string        `json:"from"`
	To       string        `json:"to"`
	Text     string        `json:"text"`
	Orders   []order.Order `json:"orders,omitempty"` // what a controller said, or a pilot read back
	Ref      string        `json:"ref,omitempty"`    // the clearance it belongs to
	NotUntil time.Time     `json:"not_until"`
	Start    time.Time     `json:"start,omitzero"`
	End      time.Time     `json:"end,omitzero"`
	Blocked  bool          `json:"blocked,omitempty"` // another station transmitted at the same time
	Tries    int           `json:"tries,omitempty"`
}

// Duration is how long it takes to say something at a controller's pace.
func Duration(text string) time.Duration {
	n := len(strings.Fields(text))
	for _, w := range words(text) {
		if w.digit {
			n++ // digits take a word each, however they are written
		}
	}
	return time.Duration(400+n*300) * time.Millisecond
}

// Channel is a frequency. One station can use it at a time: when two start
// together, nobody understands either.
type Channel struct {
	Name    string
	Current *Transmission
	Queue   []*Transmission
	Uses    int
	Blocks  int
	// BusyFor adds up how long the frequency has been in use.
	BusyFor time.Duration
}

// Chance returns whether something with probability p happens.
type Chance func(p float64) bool

// blockChance is how likely it is that two pilots who both want the frequency
// start at the same moment.
const blockChance = 0.05

// Add queues a transmission for when the frequency is free.
func (c *Channel) Add(t Transmission) {
	t.Channel = c.Name
	c.Queue = append(c.Queue, &t)
}

// Key transmits without waiting, as a controller with the button pressed
// does. If someone is already talking, neither is understood: the result has
// Blocked set, and the frequency is in use until both have stopped.
func (c *Channel) Key(t Transmission, now time.Time) *Transmission {
	t.Channel, t.Start, t.End = c.Name, now, now.Add(Duration(t.Text))
	c.Uses++
	if c.Current == nil {
		c.Current = &t
		return &t
	}
	c.Blocks++
	t.Blocked, c.Current.Blocked = true, true
	if t.End.After(c.Current.End) {
		c.Current.End = t.End
	}
	return &t
}

// Busy reports whether somebody is talking or a controller waits to.
func (c *Channel) Busy() bool {
	return c.Current != nil || slices.ContainsFunc(c.Queue, func(t *Transmission) bool { return t.Speaker == Controller })
}

// Drop discards what a station has yet to say.
func (c *Channel) Drop(from string) {
	c.Queue = slices.DeleteFunc(c.Queue, func(t *Transmission) bool { return t.From == from })
}

// Waiting reports whether a station has something queued or is talking.
func (c *Channel) Waiting(from string) bool {
	return c.Current != nil && c.Current.From == from ||
		slices.ContainsFunc(c.Queue, func(t *Transmission) bool { return t.From == from })
}

// Step advances the frequency to now. It returns the transmission that ended,
// if one did; if it was blocked, nobody heard it.
func (c *Channel) Step(now time.Time, chance Chance) *Transmission {
	var done *Transmission
	if c.Current != nil && !now.Before(c.Current.End) {
		done, c.Current = c.Current, nil
		c.BusyFor += done.End.Sub(done.Start)
	}
	if c.Current != nil {
		return done
	}
	ready := func(t *Transmission) bool { return !now.Before(t.NotUntil) }
	best := -1
	pilots := 0
	for i, t := range c.Queue {
		if !ready(t) {
			continue
		}
		if t.Speaker == PilotRequest {
			pilots++
		}
		if best < 0 || t.Speaker < c.Queue[best].Speaker {
			best = i
		}
	}
	if best < 0 {
		return done
	}
	t := c.Queue[best]
	c.Queue = slices.Delete(c.Queue, best, best+1)
	t.Start, t.End = now, now.Add(Duration(t.Text))
	c.Uses++
	if t.Speaker == PilotRequest && pilots > 1 && chance(blockChance) {
		t.Blocked = true
		c.Blocks++
	}
	c.Current = t
	return done
}
