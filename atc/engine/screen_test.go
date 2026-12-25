package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/pilot"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// These are cases that came up when people's displays were first used.

func TestDestinationNames(t *testing.T) {
	s, f := &Session{}, &Flight{}
	f.Dest = "KORD"
	f.Filed.DestNames = []string{"Chicago O'Hare International", "Chicago O'Hare"}
	for said, ok := range map[string]bool{"chicago ohare": true, "chicago o'hare": true, "KORD": true, "ord": true, "chicago midway": false, "": false} {
		if got := s.isDest(f, said); got != ok {
			t.Errorf("%q: %v", said, got)
		}
	}
}

func TestProcedureNames(t *testing.T) {
	for _, c := range []struct {
		said, filed string
		same        bool
	}{{"KALLI7", "KALLI7", true}, {"KALLIE7", "KALLI7", true}, {"KLIE7", "KALLI7", true}, {"KALLI6", "KALLI7", false}, {"COLIN7", "KALLI7", false},
		{"RVS", "RVS", true}, {"RVR", "RVS", false}, {"", "KALLI7", false}} {
		if got := sameProcedure(c.said, c.filed); got != c.same {
			t.Errorf("%s for %s: %v", c.said, c.filed, got)
		}
	}
}

// TestProcedureIsReadBack checks that a clearance that was typed or spoken
// loses nothing, and that a wrong departure procedure is noticed.
func TestProcedureIsReadBack(t *testing.T) {
	for _, proc := range []string{"kallie seven", "lose out seven", "colin eight"} {
		s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
			c.Player, c.Positions = me, []string{"RIC_DEL"}
			a.AddDeparture("SIM101", 5*time.Second)
			a.wait[0].Procedure = "KALLI7"
		})
		until(t, s, "clearance request", 3*time.Minute, asked(s, "SIM101", "clearance"))
		f := s.Flight("SIM101")
		say(t, s, "sim one zero one cleared to zebra airport "+proc+" departure then as filed maintain five thousand departure frequency one two six point seven five squawk "+order.Spell(f.Filed.Squawk))
		until(t, s, "readback", time.Minute, func() bool { return f.Crew.Cleared })
		until(t, s, "readback said", time.Minute, func() bool {
			for _, x := range s.Radio {
				if x.From == "SIM101" && strings.Contains(x.Text, "squawk") {
					return strings.Contains(x.Text, "departure, then as filed")
				}
			}
			return false
		})
		wrong := false
		for _, fd := range s.Findings {
			wrong = wrong || strings.Contains(fd.Text, "departure COLIN8 instead of KALLI7")
		}
		if wrong != (proc == "colin eight") {
			t.Errorf("%s: %+v", proc, s.Findings)
		}
	}
}

// TestWaitForAGap checks that a transmission given with Wait does not begin
// while a pilot talks, and that one without it does and is heard by nobody.
func TestWaitForAGap(t *testing.T) {
	for _, wait := range []bool{true, false} {
		s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
			c.Player, c.Positions = me, []string{"RIC_DEL"}
			a.AddDeparture("SIM101", 5*time.Second)
			a.AddDeparture("SIM102", 5*time.Second)
		})
		until(t, s, "a pilot talking", 3*time.Minute, func() bool { return s.Channels["RIC_DEL"].Busy() })
		start := s.Now()
		if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoInstruct, Callsign: "SIM101", Wait: wait,
			Orders: []order.Order{{Kind: order.StandBy}}}); err != nil {
			t.Fatal(err)
		}
		var x *radio.Transmission
		until(t, s, "the transmission", time.Minute, func() bool {
			for i := range s.Radio {
				if s.Radio[i].Speaker == radio.Controller {
					x = &s.Radio[i]
				}
			}
			return x != nil
		})
		if x.Blocked == wait || wait && !x.Start.After(start) {
			t.Errorf("wait %v: blocked %v, began %v later", wait, x.Blocked, x.Start.Sub(start))
		}
	}
}

// TestAwaits checks what a tower display says about an aircraft at a hold
// line, before and after it is told.
func TestAwaits(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddDeparture("SIM101", 5*time.Second)
	})
	if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoReconfigure, Changes: []coord.Change{{Position: "RIC_DEL", Staff: AI + "RIC_DEL"},
		{Position: "RIC_GND", Staff: AI + "RIC_GND"}}}); err != nil {
		t.Fatal(err)
	}
	f := s.Flight("SIM101")
	until(t, s, "hold short", 20*time.Minute, func() bool { f = s.Flight("SIM101"); return f != nil && phase(s, "SIM101", ground.HoldShort)() })
	if n := s.Awaits(f); n != pilot.NeedTakeoff {
		t.Errorf("awaits %q", n)
	}
	until(t, s, "ready call", 3*time.Minute, asked(s, "SIM101", "takeoff"))
	say(t, s, "sim one zero one wind calm runway two zero cleared for takeoff")
	until(t, s, "grant", time.Minute, func() bool { return len(s.Surf.Get("SIM101").Grants) > 0 })
	if n := s.Awaits(f); n != pilot.NeedNothing {
		t.Errorf("awaits %q after its clearance", n)
	}
	// It does not call again while it gets going.
	calls := 0
	until(t, s, "takeoff", 3*time.Minute, func() bool { return s.Metrics().Departures == 1 })
	for _, x := range s.Radio {
		if x.From == "SIM101" && strings.Contains(x.Text, "ready") && x.To == "RIC_TWR" {
			calls++
		}
	}
	if calls > 1 {
		t.Errorf("it called ready %d times", calls)
	}
}

// TestDestinationHeardRoughly checks that a clearance limit is known by its
// last telling word, and that another airport in the same city is not it.
func TestDestinationHeardRoughly(t *testing.T) {
	for _, c := range []struct {
		said, name string
		same       bool
	}{{"june foxtrot kennedy", "John F. Kennedy", true}, {"atlanta", "Hartsfield Jackson Atlanta", true},
		{"reagan national", "Ronald Reagan Washington National", true},
		{"washington dallas", "Washington Dulles", true}, {"dallas", "Washington Dulles", false},
		{"hartsfield jackson alta", "Hartsfield Jackson Atlanta International", true}, {"chicago midway", "Chicago O'Hare", false}, {"chicago midway", "Chicago O'Hare", false},
		{"washington dulles", "Ronald Reagan Washington National", false}, {"dulles international", "Miami International", false}} {
		if got := endsAlike(c.said, []string{c.name}); got != c.same {
			t.Errorf("%s for %s: %v", c.said, c.name, got)
		}
	}
}
