package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// told says something into the microphone and returns what the aircraft
// answers, and what it was taken for.
func told(t *testing.T, s *Session, cs, text string) (string, *radio.Result) {
	t.Helper()
	until(t, s, "quiet", 2*time.Minute, func() bool { return s.quiet("RIC_TWR") })
	from := s.Now()
	out, _ := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoSay, Text: s.Flight(cs).said() + " " + text, Wait: true, Spoken: 3, Heard: .9})
	for range 40 {
		s.Step()
		for _, x := range s.Radio {
			if x.From == cs && x.Speaker == radio.PilotReadback && !x.Start.Before(from) {
				return x.Text, out.Result
			}
		}
	}
	t.Errorf("%q: silence (%v)", text, out.Result.Reason)
	return "", out.Result
}

// TestWhatDoesNotFit tells crews what cannot be meant for where they are. They
// always answer, and never act on it.
func TestWhatDoesNotFit(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddDeparture("SIM101", 10*time.Second)
	})
	try := func(want string, texts ...string) {
		t.Helper()
		for _, x := range texts {
			before := *s.Surf.Get("SIM101")
			got, r := told(t, s, "SIM101", x)
			if !strings.Contains(got, want) {
				t.Errorf("%s, %q: %q, not %q (%v %v)", before.Phase, x, got, want, r.Status, r.Reason)
			}
			if a := s.Surf.Get("SIM101"); a.Phase != before.Phase {
				t.Errorf("%q moved it from %s to %s", x, before.Phase, a.Phase)
			}
		}
	}
	until(t, s, "a call", 5*time.Minute, func() bool { return s.Flight("SIM101") != nil && s.Flight("SIM101").Request != "" })
	try("still parked", "turn left heading two seven zero", "climb and maintain five thousand", "expedite", "follow the traffic ahead", "runway two zero cleared to land", "cleared ILS runway two approach")
	try("still parked", "cross runway two", "go around", "runway two zero cleared for takeoff")
	try("unable", "continue taxi")
	try("hold", "do not push", "you are not cleared to push", "not cleared to push, hold position")

	say(t, s, "sim one zero one cleared to zebra airport as filed, squawk one two zero one")
	f := s.Flight("SIM101")
	s.Run(4 * time.Minute) // it was told to hold, so it does not ask
	say(t, s, "sim one zero one push approved")
	until(t, s, "taxi", 9*time.Minute, asked(s, "SIM101", "taxi"))
	say(t, s, "sim one zero one runway two zero taxi via alpha uniform one")
	until(t, s, "the runway", 15*time.Minute, phase(s, "SIM101", ground.HoldShort))
	if f.Runway != "20" {
		t.Fatal(f.Runway)
	}
	try("hold", "runway two zero do not take off, hold position", "not cleared for takeoff", "i have not cleared you for takeoff", "you are not cleared to cross runway two zero", "do not line up runway two zero", "don't enter runway two zero")
	try("unable", "runway two zero cleared to land", "cross runway one six")
	try("was that for us", "turn left heading two seven zero", "climb and maintain five thousand")
	if a := s.Surf.Get("SIM101"); len(a.Grants) != 0 {
		t.Errorf("it may use %v", a.Grants)
	}
}
