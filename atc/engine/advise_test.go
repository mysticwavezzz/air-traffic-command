package engine

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mmp/vice/atc/policy"
)

// TestAdviceCanBeFollowed has a player type whatever is suggested, word for
// word, at all positions of the tower cab. Traffic has to get through, and
// asking for advice must not change anything.
func TestAdviceCanBeFollowed(t *testing.T) {
	positions := []string{"RIC_DEL", "RIC_GND", "RIC_TWR"}
	s := session(t, richmond(t), "16", func(c *Config, a *Synthetic) {
		a.Interval, a.Max, c.ErrorRate = 130*time.Second, 40, 1
		c.Player, c.Role, c.Positions, c.Mode = "p1", policy.RoleController, positions, policy.Virtual
	})
	next := time.Time{}
	unclear := 0
	for range 5400 {
		if !s.Now().Before(next) {
			before := s.Digest()
			in := s.Advise("p1")
			if s.Digest() != before {
				t.Fatal("asking for advice changed the session")
			}
			if in != nil {
				out, err := s.Do(*in)
				if err != nil {
					b, _ := json.Marshal(in)
					t.Fatalf("%s: %v", b, err)
				}
				if out.Result != nil && out.Clearance == nil {
					unclear++
					t.Logf("%s: %s", in.Text, out.Result.Reason)
				}
				next = s.Now().Add(4 * time.Second)
			}
		}
		s.Step()
	}
	m := s.Metrics()
	t.Logf("%d commands, %d unclear, %d departures, %d arrivals, %d findings", m.Commands, unclear, m.Departures, m.Arrivals, len(s.Findings))
	if unclear > 0 {
		t.Errorf("%d suggestions were not understood", unclear)
	}
	if m.Departures < 10 || m.Arrivals < 10 {
		t.Error("traffic does not get through")
	}
	for _, f := range s.Findings {
		if f.Severity >= policy.Minor {
			t.Errorf("%s %s: %s", f.At.Format("15:04:05"), f.Rule, f.Text)
		}
	}
}
