package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/policy"
)

// TestTelephone rings every position from the tower: the one that was rung
// answers, no other, and it says so if somebody else was asked for.
func TestTelephone(t *testing.T) {
	names := map[string]string{"RIC_DEL": "Clearance", "RIC_GND": "Ground", "PCT_RIC": "Approach"}
	ring := func(s *Session, to string, topic coord.Topic) (*coord.Call, error) {
		out, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoRing, From: "RIC_TWR", To: to, Topic: topic, Text: "information"})
		return out.Call, err
	}
	talk := func(s *Session, c *coord.Call, text string) {
		t.Helper()
		if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoTalk, ID: c.ID, Text: text}); err != nil {
			t.Error(err)
		}
	}
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) { c.Player, c.Positions = me, []string{"RIC_TWR"} })
	for id := range names {
		if s.Board.Working(id) == "RIC_TWR" || s.Board.Staff(id) == me {
			if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoReconfigure, Changes: []coord.Change{{Position: id, Staff: AI + id}}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.Run(5 * time.Second)
	for id, name := range names {
		for other, called := range names {
			c, err := ring(s, id, coord.TopicInfo)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ring(s, id, coord.TopicInfo); err == nil {
				t.Error("the same call twice")
			}
			until(t, s, "an answer", 20*time.Second, func() bool { return c.State == coord.Talking })
			talk(s, c, called+", tower, request information")
			until(t, s, "the end", 30*time.Second, func() bool { return c.State == coord.Ended })
			last := c.Lines[len(c.Lines)-1]
			if last.Who != id || !strings.Contains(last.Text, name) || strings.Contains(last.Text, "_") {
				t.Errorf("%s was rung and %s answered: %q", id, last.Who, last.Text)
			}
			if wrong := strings.Contains(last.Text, "another line"); wrong != (id != other) {
				t.Errorf("%s was rung and %s asked for: %q", id, called, last.Text)
			}
		}
	}
	if _, err := ring(s, "RIC_TWR", coord.TopicInfo); err == nil {
		t.Error("a call to oneself")
	}
	if _, err := ring(s, "NOBODY", coord.TopicInfo); err == nil {
		t.Error("a call to nobody")
	}
	// Two at once: the second waits until the first is over.
	a, _ := ring(s, "RIC_GND", coord.TopicInfo)
	b, _ := ring(s, "RIC_GND", coord.TopicStaffing)
	until(t, s, "the first", 20*time.Second, func() bool { return a.State == coord.Talking })
	if b.State != coord.Ringing {
		t.Errorf("the second call is %s", b.State)
	}
	until(t, s, "the second", 50*time.Second, func() bool { return b.State == coord.Talking || b.State == coord.Missed })
}
