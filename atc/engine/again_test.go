package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// TestSaysItAgain checks that an AI controller answers a crew that asks to say
// again.
func TestSaysItAgain(t *testing.T) {
	asked, answered := 0, 0
	for seed := range uint64(6) {
		s := session(t, richmond(t), "2", func(c *Config, a *Synthetic) {
			c.Seed, c.ErrorRate = seed, 3
			a.Interval, a.Max = 100*time.Second, 40
		})
		s.Run(time.Hour)
		for i, x := range s.Radio {
			if x.Speaker == radio.Controller || !strings.HasPrefix(x.Text, "say again for ") || s.Now().Sub(x.Start) < time.Minute {
				continue
			}
			asked++
			for _, y := range s.Radio[i+1:] {
				if y.Speaker == radio.Controller && y.To == x.From && y.Start.Sub(x.Start) < time.Minute {
					answered++
					break
				}
			}
		}
	}
	t.Logf("%d of %d were answered", answered, asked)
	if asked < 5 || answered*10 < asked*9 {
		t.Errorf("only %d of %d crews that asked to say again were answered", answered, asked)
	}
}

// TestInstructsAfterGoAround checks that the radar controller can talk to an
// aircraft that has come back from the tower.
func TestInstructsAfterGoAround(t *testing.T) {
	s := session(t, richmond(t), "2", func(c *Config, a *Synthetic) { a.Interval, a.Max = 100*time.Second, 40 })
	var f *Flight
	until(t, s, "somebody is on final", time.Hour, func() bool {
		for _, x := range s.Flights() {
			if x.Phase == Final && x.Miles > 2 {
				f = x
			}
		}
		return f != nil
	})
	f.Phase = Enroute // what the session does when it goes around
	s.Board.Drop(f.Callsign)
	for _, o := range []order.Order{{Kind: order.Transponder, Text: "reset"}, {Kind: order.Radar, Text: "H270"}} {
		if _, err := s.Instruct(s.Board.Staff(s.radarPosition()), policy.RoleController, f.Callsign, []order.Order{o}, ""); err != nil {
			t.Errorf("%s: %v", o.Kind, err)
		}
	}
	if s.withTower(f.Callsign) {
		t.Error("the radar controller's words to it would not be understood")
	}
}
