package radio

import (
	"testing"
	"time"
)

// A call leaves room for the answer to it, an exchange is not broken into, and
// what cannot wait does not.
func TestTurns(t *testing.T) {
	never := func(float64) bool { return false }
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	call := func(from string, u Urgency) Transmission {
		return Transmission{Speaker: PilotRequest, From: from, Text: "ground, " + from + ", ready", Urgency: u, NotUntil: t0}
	}
	// begun runs the frequency until somebody starts to talk.
	begun := func(c *Channel, now *time.Time, who string) time.Duration {
		from := *now
		for range 60 {
			c.Step(*now, never)
			if c.Current != nil && c.Current.From == who {
				return now.Sub(from)
			}
			*now = now.Add(time.Second)
		}
		t.Fatalf("%s never got to talk", who)
		return 0
	}
	for _, x := range []struct {
		u        Urgency
		min, max time.Duration
	}{{Patient, 9 * time.Second, 11 * time.Second}, {Pressing, 2 * time.Second, 4 * time.Second}, {Emergency, 0, time.Second}} {
		c, now := &Channel{}, t0
		c.Add(call("A", Patient))
		begun(c, &now, "A")
		c.Add(call("B", x.u))
		now = c.Current.End
		if d := begun(c, &now, "B"); d < x.min || d > x.max {
			t.Errorf("urgency %d: called %v after the call before", x.u, d)
		}
	}

	c, now := &Channel{}, t0
	c.Add(call("A", Patient))
	begun(c, &now, "A")
	c.Add(call("B", Patient))
	now = c.Current.End
	c.Step(now, never)
	c.Add(Transmission{Speaker: Controller, From: "GND", Text: "A, push approved", NotUntil: now.Add(3 * time.Second)})
	begun(c, &now, "GND")
	c.Add(Transmission{Speaker: PilotReadback, From: "A", Text: "push approved, A", NotUntil: c.Current.End.Add(5 * time.Second)})
	begun(c, &now, "A") // B does not get in between
	if c.Uses != 3 {
		t.Errorf("%d transmissions before the readback", c.Uses)
	}
	now = c.Current.End
	if d := begun(c, &now, "B"); d > 4*time.Second {
		t.Errorf("the next call came %v after the exchange", d)
	}
}
