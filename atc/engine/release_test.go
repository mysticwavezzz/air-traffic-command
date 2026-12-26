package engine

import (
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
)

// TestReleases: in the virtual career a go-around at Richmond stops the
// automatic releases until approach gives them back.
func TestReleases(t *testing.T) {
	begin := func(mode policy.Mode, positions ...string) *Session {
		s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
			c.Mode, c.Player, c.Positions = mode, me, positions
			a.AddArrival("SIM102", 4)
			a.AddDeparture("SIM101", 20*time.Second)
		})
		until(t, s, "final", 3*time.Minute, func() bool { f := s.Flight("SIM102"); return f != nil && f.Phase == Final && f.Miles < 3 })
		if err := s.goAround(s.Flight("SIM102"), "test"); err != nil {
			t.Fatal(err)
		}
		if len(positions) > 0 && positions[0] == "RIC_TWR" { // or it would go around again
			until(t, s, "the second approach", 3*time.Minute, asked(s, "SIM102", "landing"))
			say(t, s, "sim one zero two runway two zero cleared to land")
		}
		return s
	}
	call := func(s *Session) *coord.Call {
		for _, c := range s.Board.Calls {
			if c.Topic == coord.TopicRelease && c.State != coord.Ended && c.State != coord.Missed {
				return c
			}
		}
		return nil
	}
	takeoff := func(s *Session) bool {
		for _, f := range s.review(s.Flight("SIM101"), order.Order{Kind: order.Takeoff, Runway: "20"}) {
			if f.Rule == releaseRule {
				return true
			}
		}
		return false
	}

	// A person in the tower: approach calls once it has the aircraft.
	s := begin(policy.Virtual, "RIC_TWR")
	until(t, s, "departure", 2*time.Minute, func() bool { return s.Flight("SIM101") != nil })
	if !s.Stopped() || !takeoff(s) {
		t.Fatal("departures go on as if nothing had happened")
	}
	until(t, s, "approach's call", 6*time.Minute, func() bool { return call(s) != nil })
	c := call(s)
	for _, in := range []Input{{Kind: DoAnswer}, {Kind: DoHangUp, Outcome: "noted", Text: "roger"}} {
		in.Who, in.Role, in.ID = me, policy.RoleController, c.ID
		if _, err := s.Do(in); err != nil {
			t.Fatal(err)
		}
	}
	if s.Stopped() || takeoff(s) {
		t.Error("the releases were not given back")
	}

	// They may ask before that.
	s = begin(policy.Virtual, "RIC_TWR")
	ask := func(released bool) {
		if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoRing, From: "RIC_TWR", To: "PCT_RIC", Topic: coord.TopicRelease, Text: "request release"}); err != nil {
			t.Fatal(err)
		}
		until(t, s, "an answer", time.Minute, func() bool { return call(s) == nil })
		if s.Stopped() == released {
			t.Errorf("released: %v, not %v", !released, released)
		}
	}
	ask(false) // approach does not have the aircraft yet
	s.Board.Owners["SIM102"] = "PCT_RIC"
	ask(true)

	// A person at approach: the tower asks and waits for a yes.
	s = begin(policy.Virtual, "PCT_RIC")
	until(t, s, "the tower's call", time.Minute, func() bool { return call(s) != nil })
	c = call(s)
	for _, in := range []Input{{Kind: DoAnswer}, {Kind: DoHangUp, Outcome: "denied", Text: "unable"}} {
		in.Who, in.Role, in.ID = me, policy.RoleController, c.ID
		if _, err := s.Do(in); err != nil {
			t.Fatal(err)
		}
	}
	if !s.Stopped() {
		t.Error("a no released them")
	}
	until(t, s, "another call", 3*time.Minute, func() bool { return call(s) != nil })
	c = call(s)
	for _, in := range []Input{{Kind: DoAnswer}, {Kind: DoHangUp, Outcome: "approved", Text: "approved"}} {
		in.Who, in.Role, in.ID = me, policy.RoleController, c.ID
		if _, err := s.Do(in); err != nil {
			t.Fatal(err)
		}
	}
	if s.Stopped() {
		t.Error("a yes did not release them")
	}

	// Not in the other career, not with nobody else to ask.
	if begin(policy.Professional, "RIC_TWR").Stopped() || begin(policy.Virtual, "RIC_TWR", "PCT_RIC").Stopped() {
		t.Error("the procedure applies where it does not")
	}
	// Between AI controllers it ends by itself.
	s = begin(policy.Virtual)
	if !s.Stopped() {
		t.Error("AI controllers do not keep to it")
	}
	until(t, s, "the end of it", 5*time.Minute, func() bool { return !s.Stopped() })
}

// TestReleasesAtRaleigh: the same goes for Raleigh-Durham, by its own rule and
// since its procedures took effect.
func TestReleasesAtRaleigh(t *testing.T) {
	f, err := facility.Builtin("KRDU")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		at   time.Time
		want bool
	}{{time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC), true}, {time.Date(2025, 12, 22, 15, 0, 0, 0, time.UTC), false}} {
		air := NewSynthetic(c.at, 1, "23L")
		s, err := New(Config{Facility: f, Air: air, Mode: policy.Virtual, Seed: 1, Player: me, Role: policy.RoleController, Positions: []string{"RDU_TWR"}})
		if err != nil {
			t.Fatal(err)
		}
		s.stopReleases(&Flight{Callsign: "SIM1", Type: "B738"})
		if s.Stopped() != c.want {
			t.Errorf("%s: stopped %v", c.at.Format(time.DateOnly), s.Stopped())
		}
		if c.want && s.releaseRule() != "vzdc-rdu-release" {
			t.Error(s.releaseRule())
		}
	}
}
