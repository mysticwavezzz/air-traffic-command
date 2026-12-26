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

// answered says something and returns what the crew says to it.
func answered(t *testing.T, s *Session, cs, text string) string {
	t.Helper()
	from := s.Now()
	say(t, s, text)
	for range 40 {
		s.Step()
		for i := len(s.Radio) - 1; i >= 0 && !s.Radio[i].Start.Before(from); i-- {
			if x := s.Radio[i]; x.From == cs && x.Speaker == radio.PilotReadback && !x.Blocked {
				return x.Text
			}
		}
	}
	return ""
}

// cleared has SIM101 ask for its clearance, with the player at every position
// of the tower.
func cleared(t *testing.T) (*Session, *Flight) {
	t.Helper()
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddDeparture("SIM101", 10*time.Second)
	})
	f := s.Flight("SIM101")
	until(t, s, "asks for its clearance", 5*time.Minute, asked(s, "SIM101", "clearance"))
	return s, f
}

// wrongly makes the crew's last readback a wrong one, as if it had misheard.
func wrongly(s *Session, f *Flight, what string, left bool, read []order.Order) {
	cl := f.Clearances[len(f.Clearances)-1]
	f.wrong, f.wrongAt, f.missed, f.omitted, f.read = cl, s.Now(), what, left, read
	cl.Readback = order.ReadbackWrong
}

func findings(s *Session, rule string) (n int) {
	for _, f := range s.Findings {
		if f.Rule == rule {
			n++
		}
	}
	return n
}

func contains(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(strings.ToLower(got), strings.ToLower(w)) {
			t.Errorf("%s: %q does not have %q", what, got, w)
		}
	}
}

// TestReadbackIncorrect: a crew that read something back wrong, or left it out,
// puts it right when it is told so, however that is said.
func TestReadbackIncorrect(t *testing.T) {
	const clearance = "sim 101, cleared to zebra airport, then as filed, maintain five thousand, departure frequency one two six point four, squawk four two three one"
	misread := []order.Order{{Kind: order.ClearIFR, Dest: "zebra", Altitude: 5000, Frequency: "126.4", Squawk: "4321"}}
	begin := func(what string, left bool) (*Session, *Flight) {
		s, f := cleared(t)
		contains(t, "readback", answered(t, s, "SIM101", clearance), "4231", "126.4", "5000")
		wrongly(s, f, what, left, misread)
		return s, f
	}
	t.Run("left out", func(t *testing.T) {
		s, f := begin("squawk 4231 not read back", true)
		contains(t, "after readback incorrect", answered(t, s, "SIM101", "sim 101, readback incorrect"), "4231", "126.4")
		if f.wrong != nil {
			t.Error("still wrong")
		}
	})
	t.Run("asked for the part", func(t *testing.T) {
		s, f := begin("squawk 4231 not read back", true)
		contains(t, "after you missed the squawk", answered(t, s, "SIM101", "sim 101, you missed the squawk"), "4231")
		if f.wrong != nil {
			t.Error("still wrong")
		}
	})
	t.Run("with the value", func(t *testing.T) {
		for _, x := range []string{"negative, squawk four two three one", "readback incorrect, squawk is four two three one", "negative, four two three one", "verify squawk four two three one",
			"that's incorrect, i say again, squawk four two three one"} {
			s, f := begin("squawk 4321 for 4231", false)
			got := answered(t, s, "SIM101", "sim 101, "+x)
			contains(t, x, got, "4231", "5000")
			if f.wrong != nil || f.Crew.Squawk != "4231" {
				t.Errorf("%s: squawks %s", x, f.Crew.Squawk)
			}
		}
	})
	t.Run("bare", func(t *testing.T) {
		s, f := begin("squawk 4321 for 4231", false)
		got := answered(t, s, "SIM101", "sim 101, readback incorrect")
		if strings.Contains(got, "say again the squawk") {
			// It has nobody on board who heard it right.
			contains(t, "the value alone", answered(t, s, "SIM101", "sim 101, squawk four two three one"), "4231", "5000")
		} else {
			contains(t, "after readback incorrect", got, "4231")
		}
		if f.wrong != nil {
			t.Error("still wrong")
		}
	})
	t.Run("called correct", func(t *testing.T) {
		s, _ := begin("squawk 4321 for 4231", false)
		answered(t, s, "SIM101", "sim 101, readback correct")
		if findings(s, "readback") != 1 {
			t.Error("nobody noticed that a wrong readback was called correct")
		}
	})
	t.Run("small talk does not settle it", func(t *testing.T) {
		s, f := begin("squawk 4321 for 4231", false)
		answered(t, s, "SIM101", "sim 101, stand by")
		if f.wrong == nil {
			t.Error("forgotten")
		}
	})
	t.Run("it was right", func(t *testing.T) {
		s, _ := cleared(t)
		answered(t, s, "SIM101", clearance)
		contains(t, "a right one called wrong", answered(t, s, "SIM101", "sim 101, readback incorrect"), "confirm", "4231")
		contains(t, "readback of all", answered(t, s, "SIM101", "sim 101, read back your clearance"), "4231", "126.4")
	})
}

// pushed has SIM101 pushed back and ready to taxi.
func pushed(t *testing.T) (*Session, *Flight) {
	t.Helper()
	s, f := cleared(t)
	answered(t, s, "SIM101", "sim 101, cleared to zebra airport, then as filed, maintain five thousand, squawk four two three one")
	answered(t, s, "SIM101", "sim 101, readback correct, contact ground")
	until(t, s, "asks to push", 10*time.Minute, asked(s, "SIM101", "push"))
	answered(t, s, "SIM101", "sim 101, you can push whenever you're ready")
	until(t, s, "asks to taxi", 10*time.Minute, asked(s, "SIM101", "taxi"))
	return s, f
}

// TestReadbackIncorrectTaxi: a taxi instruction that was read back without the
// hold short comes back with it, and is followed.
func TestReadbackIncorrectTaxi(t *testing.T) {
	s, f := pushed(t)
	via, _, _ := s.plan(f, mustNode(t, s, "20"))
	say(t, s, "sim 101, runway two zero, taxi via "+order.Spell(strings.Join(via, "")))
	until(t, s, "reads back", time.Minute, func() bool { return s.lastSaid("SIM101", radio.PilotReadback) != "" && f.dueCl != nil })
	got := answered(t, s, "SIM101", "sim 101, readback incorrect, hold short of runway one six")
	contains(t, "corrected", got, "runway 20", "hold short of runway 16")
	until(t, s, "taxis", time.Minute, phase(s, "SIM101", ground.Taxiing))

	// A few words that come right after must not make it forget the taxi.
	s, f = pushed(t)
	say(t, s, "sim 101, runway two zero, taxi via "+order.Spell(strings.Join(via, "")))
	until(t, s, "has read it back", time.Minute, func() bool { return f.dueCl != nil })
	say(t, s, "sim 101, readback correct")
	until(t, s, "taxis", time.Minute, phase(s, "SIM101", ground.Taxiing))
}

func mustNode(t *testing.T, s *Session, end string) string {
	n, err := s.Surf.DepartureNode(end, "")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestGiveWay: of two aircraft that taxi to the same runway, the one that is
// told to give way comes behind the other, whichever would have been first,
// and goes on by itself.
func TestGiveWay(t *testing.T) {
	for _, how := range []string{"", "give way to the sim airbus", "give way to sim one zero niner", "follow the sim airbus"} {
		s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
			c.Player, c.Positions = me, []string{"RIC_TWR"}
			a.AddDeparture("SIM101", 10*time.Second)
			for _, cs := range []string{"SIM103", "SIM105", "SIM107"} { // these only take up the gates between them
				a.AddDeparture(cs, 5*time.Hour)
			}
			a.AddDeparture("SIM109", 20*time.Second)
		})
		for _, cs := range []string{"SIM101", "SIM109"} {
			name := order.Spell(cs[3:])
			until(t, s, cs+" asks", 10*time.Minute, asked(s, cs, "clearance"))
			answered(t, s, cs, "sim "+name+", cleared to zebra airport, then as filed, maintain five thousand, squawk four two three one")
			answered(t, s, cs, "sim "+name+", readback correct, contact ground")
		}
		for _, cs := range []string{"SIM101", "SIM109"} {
			until(t, s, cs+" asks to push", 20*time.Minute, asked(s, cs, "push"))
			answered(t, s, cs, "sim "+order.Spell(cs[3:])+", push approved")
		}
		until(t, s, "both ask to taxi", 20*time.Minute, func() bool { return asked(s, "SIM101", "taxi")() && asked(s, "SIM109", "taxi")() })
		for _, cs := range []string{"SIM101", "SIM109"} {
			via, _, _ := s.plan(s.Flight(cs), mustNode(t, s, "20"))
			text := "sim " + order.Spell(cs[3:]) + ", runway two zero, taxi via " + order.Spell(strings.Join(via, ""))
			if cs == "SIM101" && how != "" {
				text += ", " + how
			}
			got := answered(t, s, cs, text)
			if cs == "SIM101" && how != "" {
				contains(t, how, got, strings.Fields(how)[0])
			}
		}
		if g := len(happened(s, "ground.gives_way")); how != "" && g == 0 {
			until(t, s, how, 30*time.Second, func() bool { return len(happened(s, "ground.gives_way")) > 0 })
		}
		first := ""
		until(t, s, how+": one gets to the runway", 20*time.Minute, func() bool {
			for _, cs := range []string{"SIM101", "SIM109"} {
				if phase(s, cs, ground.HoldShort)() {
					first = cs
				}
			}
			return first != ""
		})
		t.Logf("%q: %s is first", how, first)
		if how == "" && first != "SIM101" {
			t.Fatal("this shows nothing: SIM101 is not first by itself")
		}
		if how != "" && first != "SIM109" {
			t.Errorf("%s: %s is first", how, first)
		}
		if how != "" { // it did not stay where it was
			until(t, s, "the other one follows", 10*time.Minute, func() bool {
				a := s.Surf.Get("SIM101")
				return a.Phase == ground.HoldShort || a.Blocked == "traffic" && a.BlockedBy == "SIM109"
			})
		}
	}
	// Nobody is there to give way to.
	s, _ := pushed(t)
	contains(t, "nobody there", answered(t, s, "SIM101", "sim 101, give way to the delta 737 on your right"), "don't see")
}

// TestHoldShortOfTaxiway: a crew stops before a taxiway that is on its way, and
// goes on when it is told to continue.
func TestHoldShortOfTaxiway(t *testing.T) {
	s, f := pushed(t)
	via, _, _ := s.plan(f, mustNode(t, s, "20"))
	last := via[len(via)-1]
	answered(t, s, "SIM101", "sim 101, runway two zero, taxi via "+order.Spell(strings.Join(via, "")))
	until(t, s, "taxis", time.Minute, phase(s, "SIM101", ground.Taxiing))
	contains(t, "readback", answered(t, s, "SIM101", "sim 101, hold short of taxiway "+order.Spell(last)), "hold", "short", last)
	until(t, s, "stops", 10*time.Minute, func() bool { a := s.Surf.Get("SIM101"); return a.Speed == 0 && a.Blocked == "told" })
	answered(t, s, "SIM101", "sim 101, continue taxi")
	until(t, s, "goes on to the runway", 10*time.Minute, phase(s, "SIM101", ground.HoldShort))
}

// TestSmallTalk goes through what a crew is asked and told that is no
// clearance. Each has an answer that makes sense, and none makes it forget
// what it was waiting for.
func TestSmallTalk(t *testing.T) {
	s, f := cleared(t)
	for _, c := range [][2]string{
		{"say again", "clearance"}, {"radio check", "clear|five by five"}, {"how do you hear me", "clear|five by five"}, {"say souls on board and fuel remaining", "souls on board, "}, {"say your position", "stand 1"},
		{"are you ready to copy", "ready to copy"}, {"how long until you're ready", "ready|minutes"}, {"say aircraft type", "A320"}, {"say your destination", "zebra"}, {"say intentions", "waiting for our clearance"},
		{"good morning", "SIM 101"}, {"caution wake turbulence", "roger"}, {"advise when ready to push", "wilco|ready now"}, {"say your request", "clearance"},
		{"can you take runway two", "affirmative|unable"}, {"stand by", "standing by|roger"}, {"do you require assistance", "negative"}, {"disregard", "disregard"}, {"altimeter two niner niner two", "29.92"},
		{"expedite", "expedit|no delay"}, {"traffic is a tug on the ramp", "traffic"}, {"squawk ident", "ident"},
		{"possible pilot deviation, advise you contact richmond tower at eight zero four, five five five, zero one four two", "804-555-0142"},
	} {
		got := answered(t, s, "SIM101", "sim 101, "+c[0])
		ok := false
		for _, w := range strings.Split(c[1], "|") {
			ok = ok || strings.Contains(strings.ToLower(got), strings.ToLower(w))
		}
		if !ok {
			t.Errorf("%q is answered %q", c[0], got)
		}
		if f.Request != pilot.NeedClearance {
			t.Fatalf("after %q it no longer waits for its clearance but for %q", c[0], f.Request)
		}
	}
	// To everybody, and to one that was not made out.
	n := len(s.Radio)
	say(t, s, "all aircraft, information delta is current")
	for range 20 {
		s.Step()
	}
	for _, x := range s.Radio[n:] {
		if x.Speaker == radio.PilotReadback {
			t.Errorf("somebody answers a broadcast: %q", x.Text)
		}
	}
	s, _ = cleared(t)
	until(t, s, "has called", time.Minute, heard(s, "clearance"))
	from := s.Now()
	say(t, s, "aircraft calling, say again")
	until(t, s, "calls again", 30*time.Second, func() bool {
		for _, x := range s.Radio {
			if x.Speaker == radio.PilotRequest && x.Start.After(from) {
				return true
			}
		}
		return false
	})
}

func TestOnPhone(t *testing.T) {
	for text, want := range map[string]string{"approved": "approved", "that's approved, RIC tower": "approved", "unable, traffic on final": "denied", "not approved": "denied", "roger": "noted", "affirmative": "approved",
		"stand by": "", "hold for release": "denied", "released": "approved", "point out approved": "approved", "say again": "", "no, not right now": "denied"} {
		if got := OnPhone(text); got != want {
			t.Errorf("%q is %q, not %q", text, got, want)
		}
	}
}

// TestCallingSomebody: whoever is called waits for the caller to begin, and
// nobody can call a position that they work themselves.
func TestCallingSomebody(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, _ *Synthetic) { c.Player, c.Positions = me, []string{"RIC_TWR"} })
	in := Input{Who: me, Role: policy.RoleController, Kind: DoRing, From: "RIC_TWR", To: "PCT_RIC", Topic: coord.TopicSpacing, Text: "more room"}
	out, err := s.Do(in)
	if err != nil {
		t.Fatal(err)
	}
	until(t, s, "answers", 20*time.Second, func() bool { return out.Call.State == coord.Talking })
	for range 12 {
		s.Step()
	}
	if out.Call.State != coord.Talking {
		t.Fatal("hung up before the caller had said anything")
	}
	if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoTalk, ID: out.Call.ID, Text: "request seven miles between arrivals"}); err != nil {
		t.Fatal(err)
	}
	until(t, s, "decides", 10*time.Second, func() bool { return out.Call.State == coord.Ended && out.Call.Outcome == "approved" })
	if in.To = "RIC_GND"; s.Board.Staff("RIC_GND") == me {
		if _, err := s.Do(in); err == nil {
			t.Error("called themselves")
		}
	}
}
