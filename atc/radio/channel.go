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
	Urgency  Urgency       `json:"urgency,omitempty"` // how long a request can wait for a gap
	Typed    bool          `json:"typed,omitempty"`   // it was written: nothing is heard, and the frequency stays free
}

// Urgency is what a pilot who has something to say gives way to.
type Urgency int

const (
	Patient   Urgency = iota // waits until the call before has been answered
	Pressing                 // close to the runway: waits only for an exchange to end
	Emergency                // waits for nobody
)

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
	// Held is set while a controller holds the key down: pilots listen.
	Held bool
	// Breath is until when pilots with something new to say let others go on
	// after a transmission, and Answer until when they leave the frequency to
	// the controller for an answer to a call.
	Breath, Answer time.Time
	// Types reports whether a station can only write, on a simulated network.
	Types func(from string) bool
}

// Pilots who have something new to say listen first. A call is given time to
// be answered, and after an exchange there is a moment in which the controller
// can go on. If no answer comes, somebody calls in the end.
const (
	answerTime = 9 * time.Second
	breathTime = 2 * time.Second
)

// ended notes that a transmission is over, and what others wait for now.
func (c *Channel) ended(t *Transmission) {
	c.Breath, c.Answer = t.End.Add(breathTime), time.Time{}
	if t.Speaker == PilotRequest && !t.Blocked {
		c.Answer = t.End.Add(answerTime)
	}
}

// Chance returns whether something with probability p happens.
type Chance func(p float64) bool

// blockChance is how likely it is that two pilots who both want the frequency
// start at the same moment.
const blockChance = 0.05

// Add queues a transmission for when the frequency is free.
func (c *Channel) Add(t Transmission) {
	t.Channel = c.Name
	if t.Speaker != Controller && c.Types != nil && c.Types(t.From) {
		t.Typed, t.NotUntil = true, t.NotUntil.Add(typing(t.Text))
	}
	c.Queue = append(c.Queue, &t)
}

// typing is how long it takes to write something.
func typing(text string) time.Duration {
	return min(2*time.Second+time.Duration(len(text))*60*time.Millisecond, 9*time.Second)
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

// SteppedOn is called when a controller presses the key. A pilot who has only
// just begun to talk is not heard and calls again; one who is nearly done is
// let finish. It returns the transmission that was lost, if one was.
func (c *Channel) SteppedOn(now time.Time) *Transmission {
	t := c.Current
	if t == nil || t.Speaker == Controller || t.End.Sub(now)*2 < t.End.Sub(t.Start) {
		return nil
	}
	c.Blocks++
	c.BusyFor += now.Sub(t.Start)
	t.Blocked, t.End, c.Current = true, now, nil
	return t
}

// Said puts something on the air that a controller has just finished saying
// into a microphone. It returns what everybody has heard by now, in order.
func (c *Channel) Said(t Transmission, took time.Duration, now time.Time) []Transmission {
	var done []Transmission
	if c.Current != nil {
		c.Current.End = now
		c.BusyFor += now.Sub(c.Current.Start)
		done = append(done, *c.Current)
		c.Current = nil
	}
	t.Channel, t.Start, t.End = c.Name, now.Add(-took), now
	c.Uses++
	c.BusyFor += took
	c.Held = false
	c.ended(&t)
	return append(done, t)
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
		c.ended(done)
	}
	if done == nil {
		// What is written does not wait for the frequency.
		if i := slices.IndexFunc(c.Queue, func(t *Transmission) bool { return t.Typed && !now.Before(t.NotUntil) }); i >= 0 {
			t := c.Queue[i]
			c.Queue = slices.Delete(c.Queue, i, i+1)
			t.Start, t.End = now, now
			return t
		}
	}
	if c.Current != nil || c.Held {
		return done
	}
	// Nobody new comes between an instruction and its readback.
	taken := now.Before(c.Breath) || slices.ContainsFunc(c.Queue, func(t *Transmission) bool { return t.Speaker != PilotRequest && !t.Typed })
	ready := func(t *Transmission) bool {
		if t.Typed || now.Before(t.NotUntil) {
			return false
		}
		return t.Speaker != PilotRequest || t.Urgency == Emergency || !taken && (t.Urgency == Pressing || !now.Before(c.Answer))
	}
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
