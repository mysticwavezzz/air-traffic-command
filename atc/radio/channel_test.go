package radio

import (
	"testing"
	"time"
)

// What is written does not take up the frequency, and does not wait for it.
func TestTyped(t *testing.T) {
	c := &Channel{Name: "G", Types: func(from string) bool { return from == "N1" }}
	now := time.Unix(0, 0)
	c.Add(Transmission{Speaker: PilotRequest, From: "DAL1", Text: "ground, Delta 1, ready to taxi with information alpha", NotUntil: now})
	c.Add(Transmission{Speaker: PilotRequest, From: "N1", Text: "ready to taxi", NotUntil: now})
	never := func(float64) bool { return false }
	c.Step(now, never)
	if c.Current == nil || c.Current.From != "DAL1" {
		t.Fatalf("on the air: %+v", c.Current)
	}
	end := c.Current.End
	for range 10 {
		now = now.Add(500 * time.Millisecond)
		if d := c.Step(now, never); d != nil {
			if d.From != "N1" || !d.Typed || c.Current == nil || c.Current.End != end || c.Current.Blocked {
				t.Fatalf("%+v while %+v", d, c.Current)
			}
			return
		}
	}
	t.Error("it was never sent")
}
