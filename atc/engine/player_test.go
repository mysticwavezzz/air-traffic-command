package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

const me = "player"

func say(t *testing.T, s *Session, text string) Output {
	t.Helper()
	out, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoSay, Text: text})
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	if out.Result.Status != radio.OK {
		t.Fatalf("%q: %+v", text, out.Result)
	}
	return out
}

// until steps until something is true.
func until(t *testing.T, s *Session, what string, limit time.Duration, ok func() bool) {
	t.Helper()
	for range int(limit / time.Second) {
		if ok() {
			return
		}
		s.Step()
	}
	dump(t, s, 40)
	t.Fatalf("not in %v: %s", limit, what)
}

func phase(s *Session, cs string, p ground.Phase) func() bool {
	return func() bool { a := s.Surf.Get(cs); return a != nil && a.Phase == p }
}

func asked(s *Session, cs, need string) func() bool {
	return func() bool { f := s.Flight(cs); return f != nil && string(f.Request) == need }
}

// TestPlayerWorksADeparture takes a flight from the gate into the air by
// voice alone.
func TestPlayerWorksADeparture(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddDeparture("SIM101", 10*time.Second)
	})
	if got := s.Board.Works(me); !slices.Equal(got, []string{"RIC_DEL", "RIC_GND", "RIC_TWR"}) {
		t.Fatalf("top-down cover: %v", got)
	}
	f := s.Flight("SIM101")
	until(t, s, "clearance request", 3*time.Minute, asked(s, "SIM101", "clearance"))
	say(t, s, "sim one zero one cleared to zebra via radar vectors climb and maintain five thousand departure frequency one two six point seven five squawk "+order.Spell(f.Filed.Squawk))
	until(t, s, "clearance", time.Minute, func() bool { return f.Crew.Cleared && f.dueCl == nil })
	if len(s.Findings) != 0 {
		t.Errorf("a complete clearance was faulted: %+v", s.Findings)
	}
	s.Run(12 * time.Second)
	say(t, s, "sim one zero one readback correct contact ground point niner")
	until(t, s, "push request", 3*time.Minute, asked(s, "SIM101", "push"))
	say(t, s, "sim one zero one pushback approved")
	until(t, s, "taxi request", 4*time.Minute, asked(s, "SIM101", "taxi"))
	say(t, s, "sim one zero one taxi to runway two zero")
	asks := func() bool {
		return slices.ContainsFunc(s.Radio, func(t radio.Transmission) bool { return strings.Contains(t.Text, whichWay) })
	}
	until(t, s, "the crew to ask for the way", 30*time.Second, asks)
	if a := s.Surf.Get("SIM101"); a.Phase != ground.Pushed || !asked(s, "SIM101", "taxi")() {
		t.Fatalf("it is %s and wants %q", a.Phase, f.Request)
	}
	say(t, s, "sim one zero one runway two zero taxi via alpha uniform one")
	until(t, s, "hold short of 20", 10*time.Minute, phase(s, "SIM101", ground.HoldShort))
	// The taxi clearance does not let it onto the runway.
	s.Run(2 * time.Minute)
	if len(s.Surf.Occupants("2/20")) != 0 {
		t.Fatal("entered the runway without a clearance")
	}
	say(t, s, "sim one zero one contact tower one two one point one")
	until(t, s, "ready call", 2*time.Minute, asked(s, "SIM101", "takeoff"))
	say(t, s, "sim one zero one runway two zero line up and wait")
	until(t, s, "lined up", 3*time.Minute, phase(s, "SIM101", ground.LinedUp))
	s.Run(30 * time.Second)
	if s.Surf.Get("SIM101").Phase != ground.LinedUp {
		t.Fatal("rolled without a takeoff clearance")
	}
	say(t, s, "sim one zero one wind calm runway two zero cleared for takeoff")
	until(t, s, "departure", 2*time.Minute, func() bool { return s.Metrics().Departures == 1 })
	for _, c := range f.Clearances {
		if c.Exec != order.Active && c.Exec != order.Superseded && c.Reason != whichWay {
			t.Errorf("%s is %s (%s)", c.Text, c.Exec, c.Reason)
		}
	}
}

func TestPlayerLandsAnArrival(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddArrival("SIM102", 8)
		a.AddArrival("SIM104", 14)
	})
	until(t, s, "check in", 2*time.Minute, asked(s, "SIM102", "landing"))
	say(t, s, "sim one zero two runway two zero cleared to land")
	until(t, s, "landing", 5*time.Minute, func() bool { return s.Metrics().Arrivals == 1 })
	until(t, s, "off the runway", 3*time.Minute, phase(s, "SIM102", ground.OffRunway))
	until(t, s, "quiet", time.Minute, func() bool { return s.quiet("RIC_TWR") })
	say(t, s, "sim one zero two contact ground")
	until(t, s, "taxi request", 2*time.Minute, asked(s, "SIM102", "parking"))
	// It left the runway at U3, so this is not a way to the gate.
	say(t, s, "sim one zero two taxi to parking via charlie uniform alpha two")
	until(t, s, "unable", time.Minute, func() bool { return s.Flight("SIM102").Clearances[2].Exec == order.Refused })
	s.Run(15 * time.Second)
	say(t, s, "sim one zero two taxi to parking via uniform three uniform alpha two")
	until(t, s, "parked", 10*time.Minute, func() bool { return s.Flight("SIM102").Phase == Parked })
	// Nobody cleared the second one.
	if s.Metrics().GoArounds == 0 || s.Metrics().Arrivals != 1 {
		t.Error("landed without a clearance")
	}
}

func TestMistakesAreFoundNotHidden(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddArrival("SIM102", 6)
		a.AddDeparture("SIM101", 0)
	})
	f := s.Flight("SIM101")
	f.Crew.Cleared, f.Crew.Confirmed = true, true
	s.Board.Owners["SIM101"] = "RIC_TWR"
	if err := s.Surf.Push("SIM101"); err != nil {
		t.Fatal(err)
	}
	s.Run(time.Minute)
	node, _ := s.Surf.DepartureNode("20", "")
	if _, err := s.Surf.Taxi("SIM101", node, ground.Options{}); err != nil {
		t.Fatal(err)
	}
	s.Surf.SetRunway("SIM101", "20")
	until(t, s, "SIM102 close in", 5*time.Minute, func() bool { a := s.Flight("SIM102"); return a != nil && a.Seconds > 0 && a.Seconds < 52 })
	until(t, s, "quiet", time.Minute, func() bool { return s.quiet("RIC_TWR") })
	say(t, s, "sim one zero one runway two zero cleared for takeoff")
	if !slices.ContainsFunc(s.Findings, func(f Finding) bool { return f.Rule == "same-runway-arr" && f.By == me && f.Callsign == "SIM101" }) {
		t.Errorf("no finding about the arrival: %+v", s.Findings)
	}
	// Somebody else's aircraft, and an instruction that makes no sense.
	if _, err := s.Do(Input{Who: "stranger", Role: policy.RoleController, Kind: DoInstruct, Callsign: "SIM101",
		Orders: []order.Order{{Kind: order.HoldPosition}}}); !errors.Is(err, coord.ErrNotOwner) {
		t.Errorf("a stranger's instruction: %v", err)
	}
}

func TestFixtureHoldUntilAuthorized(t *testing.T) {
	s := session(t, field(t), "RWY_X", func(c *Config, a *Synthetic) {
		c.Player, c.Positions, c.Role = me, []string{"TEST_GND", "TEST_TWR"}, policy.RoleController
		a.AddDeparture("SIM101", 0)
	})
	if err := s.Surf.Push("SIM101"); err != nil {
		t.Fatal(err)
	}
	s.Run(2 * time.Minute)
	if _, err := s.Surf.Taxi("SIM101", "RWY_X", ground.Options{}); err != nil {
		t.Fatal(err)
	}
	s.Run(10 * time.Minute)
	a := s.Surf.Get("SIM101")
	if a.Node() != "HOLD_X" || a.Along != 0 || len(s.Surf.Occupants("TEST-R")) != 0 {
		t.Fatalf("entered the protected edge: %+v", a)
	}
}

func TestFixtureAmbiguousCall(t *testing.T) {
	s := session(t, field(t), "RWY_X", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"TEST_GND", "TEST_TWR"}
		a.AddArrival("SIM101", 6)
		a.AddArrival("SIM110", 9)
	})
	s.Run(5 * time.Second)
	out, _ := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoSay, Text: "SIM one one ...", Heard: 0.4})
	if out.Result.Status != radio.Clarify || out.Clearance != nil {
		t.Fatalf("%+v", out.Result)
	}
	for _, c := range []string{"SIM101", "SIM110"} {
		if v := s.Flight(c).Version; v != 0 {
			t.Errorf("%s has clearance version %d", c, v)
		}
	}
}

func TestFixtureObserverReadOnly(t *testing.T) {
	s := session(t, field(t), "RWY_X", func(c *Config, a *Synthetic) { a.AddArrival("SIM101", 6) })
	s.Run(5 * time.Second)
	s.Flight("SIM101").Version = 1
	before := s.Board.Owners["SIM101"]
	for _, k := range []string{DoSay, DoInstruct, DoHandoff, DoReconfigure, DoRing, DoClose, DoRelief} {
		if _, err := s.Do(Input{Who: "watcher", Role: policy.RoleObserver, Kind: k, Callsign: "SIM101", Text: "SIM101 go around",
			To: "TEST_CTR", Orders: []order.Order{{Kind: order.GoAround}}}); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: %v", k, err)
		}
	}
	if s.Flight("SIM101").Version != 1 || s.Board.Owners["SIM101"] != before || len(s.Board.Calls) != 0 {
		t.Error("an observer changed something")
	}
}

func TestFixtureReplayDeterminism(t *testing.T) {
	config := func() Config {
		a := NewSynthetic(start, 42, "RWY_X")
		a.AddDeparture("SIM101", 20*time.Second)
		a.AddArrival("SIM102", 9)
		return Config{Facility: field(t), Air: a, Seed: 42, Mode: policy.Sandbox, ErrorRate: 1, Player: me, Positions: []string{"TEST_TWR"}}
	}
	s, err := New(config())
	if err != nil {
		t.Fatal(err)
	}
	var mid string
	for i := range 1800 {
		if i%200 == 199 {
			_, _ = s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoSay, Text: "SIM102 runway RWY_X cleared to land"})
			_, _ = s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoRing, From: "TEST_TWR", To: "TEST_APP", Topic: coord.TopicSpacing})
		}
		s.Step()
		if i == 899 {
			mid = s.Digest()
		}
	}
	for range 2 {
		r, err := Replay(config(), s.Inputs, 1800, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.Digest() != s.Digest() {
			t.Fatal("the replay ends in another state")
		}
	}
	// Seeking to a moment gives the state of that moment.
	r, err := Replay(config(), s.Inputs, 900, nil)
	if err != nil || r.Digest() != mid {
		t.Errorf("the replay differs in the middle: %v", err)
	}
	c := config()
	c.Seed = 43
	if r, _ := Replay(c, s.Inputs, 1800, nil); r.Digest() == s.Digest() {
		t.Error("the digest does not depend on the seed")
	}
}

func TestPlayerTowerIsAskedAboutCrossings(t *testing.T) {
	s := session(t, richmond(t), "34", func(c *Config, a *Synthetic) {
		c.Mode = policy.Professional // ground has its own controller
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddDeparture("SIM101", 0)
	})
	var call *coord.Call
	until(t, s, "a call about the crossing", 15*time.Minute, func() bool {
		for _, c := range s.Board.Calls {
			if c.State == coord.Ringing && c.Topic == coord.TopicRunway {
				call = c
			}
		}
		return call != nil
	})
	s.Run(20 * time.Second)
	if a := s.Surf.Get("SIM101"); a.Phase != ground.HoldShort || len(s.Surf.Occupants("2/20")) != 0 {
		t.Fatalf("did not wait for an answer: %+v", a)
	}
	do := func(in Input) {
		t.Helper()
		in.Who, in.Role, in.ID = me, policy.RoleController, call.ID
		if _, err := s.Do(in); err != nil {
			t.Fatal(err)
		}
	}
	do(Input{Kind: DoAnswer})
	do(Input{Kind: DoHangUp, Outcome: "approved", Text: "cross at your discretion"})
	until(t, s, "the crossing", 2*time.Minute, func() bool { return len(s.Surf.Occupants("2/20")) == 1 })
	if len(call.Lines) != 2 || !strings.Contains(call.Lines[0].Text, "SIM101") {
		t.Errorf("transcript: %+v", call.Lines)
	}
}

func TestRelief(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddArrival("SIM102", 8)
	})
	s.Run(30 * time.Second)
	out, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoRelief, From: "RIC_TWR", To: AI + "RIC_TWR"})
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(out.Relief.Items, func(b coord.BriefItem) bool { return b.Topic == "Traffic" }); i < 0 || !strings.Contains(out.Relief.Items[i].Text, "SIM102") {
		t.Errorf("the briefing leaves out traffic: %+v", out.Relief.Items)
	}
	for i := range out.Relief.Items {
		if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoAck, ID: out.Relief.ID, Item: i}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoFinishRelief, ID: out.Relief.ID}); err != nil {
		t.Fatal(err)
	}
	// The AI controller goes on with the traffic.
	until(t, s, "landing", 6*time.Minute, func() bool { return s.Metrics().Arrivals == 1 })
}
