package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/pilot"
)

func TestInformation(t *testing.T) {
	wx := &Weather{METAR: "KRIC 151154Z 02008KT 10SM CLR 20/10 A3013", WindDir: 20, WindKnots: 8, Visibility: 10, Altimeter: 30.13}
	s := session(t, richmond(t), "2", func(c *Config, a *Synthetic) {
		c.Player, c.Positions = me, []string{"RIC_DEL"}
		a.Wx = wx
		a.AddDeparture("SIM101", 20*time.Second)
	})
	s.Run(time.Second)
	first := s.Information()
	if first == nil || !strings.Contains(first.Text, "altimeter 30.13") || !strings.Contains(first.Text, "landing runway") || first.Approach != "visual" {
		t.Fatalf("%+v", first)
	}
	was := *first
	s.Run(6 * time.Minute)
	if len(s.Broadcasts) != 1 {
		t.Fatalf("nothing changed, and there are %d versions", len(s.Broadcasts))
	}
	until(t, s, "the first call", 6*time.Minute, func() bool { return s.Flight("SIM101") != nil && s.Flight("SIM101").HasATIS != "" })
	f := s.Flight("SIM101")
	if f.HasATIS != was.Letter || f.Crew.ATIS != order.Spell(was.Letter) {
		t.Fatalf("the crew has %s and said %s, not %s", f.Crew.ATIS, f.HasATIS, was.Letter)
	}

	// Another observation makes another letter, and the old version stays.
	a := *wx
	a.METAR, a.CeilingFt, a.Visibility, a.Altimeter = "KRIC 151254Z 02008KT 2SM BR OVC008 20/19 A3009", 800, 2, 30.09
	s.Air.(*Synthetic).Wx = &a
	until(t, s, "a new version", 6*time.Minute, func() bool { return len(s.Broadcasts) == 2 })
	now := s.Information()
	if now.Letter[0] != 'A'+(was.Letter[0]-'A'+1)%26 || now.Why != "weather" || now.Approach != "instrument" || s.Broadcasts[0].Text != was.Text {
		t.Errorf("%+v", now)
	}
	if f.HasATIS != was.Letter || f.Crew.ATIS != order.Spell(was.Letter) {
		t.Error("the crew knows of the new one without having listened")
	}
	if o := s.informs(f); o == nil || o.Text != now.Letter {
		t.Fatal("a controller has no reason to tell it")
	}
	say(t, s, "sim one zero one information "+order.Spell(now.Letter)+" is current altimeter three zero zero niner")
	s.Run(15 * time.Second)
	if f.HasATIS != now.Letter {
		t.Errorf("told of %s: it is known to have %s; %+v", now.Letter, f.HasATIS, s.Radio[len(s.Radio)-3:])
	}
	s.Run(100 * time.Second)
	if f.Crew.ATIS != order.Spell(now.Letter) {
		t.Error("it did not listen to the new one")
	}
	say(t, s, "sim one zero one say information you have")
	s.Run(10 * time.Second)
	if last := s.Radio[len(s.Radio)-1]; !strings.Contains(last.Text, "information "+order.Spell(now.Letter)) {
		t.Errorf("%q", last.Text)
	}
}

// TestMissedCallsAndReadbacks: over many draws crews miss calls and controllers miss readbacks,
// but never one with a runway in it, and not at all without errors.
func TestMissedCallsAndReadbacks(t *testing.T) {
	s := session(t, richmond(t), "2", func(c *Config, a *Synthetic) { c.ErrorRate = 1 })
	missed, runway := 0, 0
	for i := range 2000 {
		cl := &order.Clearance{ID: order.Spell(string(rune('A'+i%26))) + strings.Repeat("x", i/26), Orders: []order.Order{{Kind: order.Contact, Frequency: "121.9"}}}
		if s.overhears(cl) {
			missed++
		}
		cl.Orders = []order.Order{{Kind: order.Taxi, Runway: "2", HoldShort: []string{"34"}}}
		if s.overhears(cl) {
			runway++
		}
	}
	if missed < 100 || missed > 320 || runway > 0 {
		t.Errorf("%d and %d of 2000 readbacks were not noticed", missed, runway)
	}
	s.Cfg.ErrorRate = 0
	c := pilot.Crew{Traits: pilot.Traits{Experience: 0.3, Pace: 1}}
	r, silent := newRand(1), 0
	for range 4000 {
		if c.Hear([]order.Order{{Kind: order.Roger}}, pilot.View{Now: s.Now(), Workload: 0.5}, func(order.Order) string { return "" }, 1, r).Missed {
			silent++
		}
	}
	if silent < 10 || silent > 100 {
		t.Errorf("%d of 4000 calls were not answered", silent)
	}
}
