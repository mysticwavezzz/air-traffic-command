package engine

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

func calledBy(s *Session, cs string, after time.Time) (out []string) {
	for _, t := range s.Radio {
		if t.From == cs && t.Speaker == radio.PilotRequest && t.Start.After(after) {
			out = append(out, t.Text)
		}
	}
	return out
}

// Several crews are ready at once. Those told to stand by, or their number,
// remember it: they do not go on calling, and in the end they ask again, about
// the thing they wait for.
func TestStandByIsRemembered(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions, c.PushControl = me, []string{"RIC_GND"}, true
		for i := range 4 {
			a.AddDeparture(fmt.Sprintf("SIM%d", 101+i), time.Duration(20+15*i)*time.Second)
		}
	})
	leaveDelivery(t, s)
	for i := range 4 {
		until(t, s, "a push request", 25*time.Minute, asked(s, fmt.Sprintf("SIM%d", 101+i), "push"))
	}
	told := map[string]time.Time{}
	for i, words := range []string{"stand by", "you're number two for the push, stand by", "you're number three, expect push in five minutes"} {
		cs := fmt.Sprintf("SIM%d", 101+i)
		// Whoever talks while a pilot does is not heard.
		for told[cs].IsZero() {
			until(t, s, "a quiet moment", time.Minute, func() bool { return !s.Channels["RIC_GND"].Busy() })
			say(t, s, "sim one zero "+[]string{"one", "two", "three"}[i]+" "+words)
			s.Run(12 * time.Second)
			if !s.Flight(cs).Crew.Stood.IsZero() {
				told[cs] = s.Now()
			}
		}
	}
	s.Run(100 * time.Second)
	for cs, at := range told {
		if n := calledBy(s, cs, at); len(n) > 0 {
			t.Errorf("%s was told to wait and calls again: %q", cs, n)
		}
	}
	s.Run(18 * time.Minute)
	for cs, at := range told {
		n := calledBy(s, cs, at)
		t.Logf("%s: %q", cs, n)
		if len(n) == 0 || len(n) > 4 {
			t.Errorf("%s called %d times in 20 minutes", cs, len(n))
		}
		for _, x := range n {
			if strings.Contains(x, "information") {
				t.Errorf("%s says its ATIS letter again: %q", cs, x)
			}
		}
	}
}

// A push that was approved happens, or the crew says what keeps it; it does not
// turn into an unexplained "unable".
func TestApprovedPushHappens(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions, c.PushControl = me, []string{"RIC_GND"}, true
		for i := range 6 {
			a.AddDeparture(fmt.Sprintf("SIM%d", 101+i), time.Duration(20+5*i)*time.Second)
		}
	})
	leaveDelivery(t, s)
	n := map[string]bool{}
	for range 40 * 60 {
		s.Step()
		for i, w := range []string{"one", "two", "three", "four", "five", "six"} {
			cs := fmt.Sprintf("SIM%d", 101+i)
			if !n[cs] && asked(s, cs, "push")() && !s.Channels["RIC_GND"].Busy() {
				n[cs] = true
				say(t, s, "sim one zero "+w+" pushback approved")
			}
			if s.metrics.Ticks%20 == 0 && asked(s, cs, "taxi")() && !s.Channels["RIC_GND"].Busy() {
				say(t, s, "sim one zero "+w+" runway two zero taxi via alpha uniform one")
			}
		}
	}
	for cs := range n {
		if a := s.Surf.Get(cs); a != nil && a.Phase == ground.AtStand {
			t.Errorf("%s is still at its stand, wants %q", cs, s.Flight(cs).Request)
		}
	}
	for _, tr := range s.Radio {
		if strings.Contains(tr.Text, "unable") && !strings.Contains(tr.Text, ",") {
			t.Errorf("no reason given: %q", tr.Text)
		}
	}
	if len(n) != 6 {
		t.Errorf("%d asked", len(n))
	}
}

// leaveDelivery gives the clearances to the computer.
func leaveDelivery(t *testing.T, s *Session) {
	t.Helper()
	if _, err := s.Do(Input{Who: "facility", Role: policy.RoleSupervisor, Kind: DoReconfigure, Changes: []coord.Change{{Position: "RIC_DEL", Staff: AI + "RIC_DEL"}}}); err != nil {
		t.Fatal(err)
	}
}
