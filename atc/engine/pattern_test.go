package engine

import (
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// Practice in the pattern goes on between airline traffic, and nobody is on
// the runway together.
func TestPatternAndAirlines(t *testing.T) {
	touched, around := 0, 0
	for seed := range uint64(8) {
		s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
			c.Seed, c.Field, c.Ramp = seed+1, true, true
			a.Interval, a.Max = 100*time.Second, 50
			a.Wx = &Weather{WindDir: 200, WindKnots: 7, Visibility: 10}
		})
		s.Step()
		if len(s.locals) == 0 {
			s.arrivesLocal()
		}
		for range 75 * 60 {
			s.Step()
			for _, l := range s.Locals() {
				if l.Leg != "runway" {
					continue
				}
				for _, a := range s.Surf.All() {
					if a.Runway == l.Runway && (a.Phase == ground.LinedUp || a.Phase == ground.Landing) && a.P.Dist(l.P) < 3000 {
						t.Fatalf("seed %d, %s: %s and %s are on the runway", seed, s.Now().Format("15:04:05"), a.Callsign, l.Callsign)
					}
				}
			}
		}
		touched, around = touched+len(happened(s, "pattern.touched")), around+len(happened(s, "pattern.go_around"))
		t.Logf("seed %d: %d touch and goes, %d go-arounds, %d left, %d departures, %d arrivals, %d airline go-arounds", seed, len(happened(s, "pattern.touched")), len(happened(s, "pattern.go_around")), len(happened(s, "pattern.left")), s.Metrics().Departures, s.Metrics().Arrivals, s.Metrics().GoArounds)
		for _, f := range s.Findings {
			if f.Severity == policy.Major {
				t.Errorf("seed %d: %+v", seed, f)
			}
		}
	}
	if touched < 20 || around > touched/3 {
		t.Errorf("%d touch and goes and %d go-arounds", touched, around)
	}
}

func TestPlayerWorksThePattern(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Field = true
		c.Player, c.Positions = me, []string{"RIC_TWR"}
	})
	s.Step()
	s.locals = nil
	l := s.arrivesLocal()
	l.Callsign, l.name, l.Runway = "N345AB", "N345AB", "20"
	until(t, s, "the first call", 2*time.Minute, heard(s, "inbound for touch and goes"))
	say(t, s, "november three four five alpha bravo enter left downwind runway two zero")
	until(t, s, "downwind", 12*time.Minute, func() bool { return l.Leg == "downwind" })
	until(t, s, "the call", time.Minute, heard(s, "downwind runway 20, touch and go"))
	say(t, s, "three four five alpha bravo extend downwind i'll call your base")
	s.Run(100 * time.Second)
	if l.Leg != "downwind" {
		t.Fatalf("it is on %s", l.Leg)
	}
	say(t, s, "five alpha bravo turn base runway two zero cleared touch and go")
	until(t, s, "the landing", 5*time.Minute, func() bool { return l.Leg == "runway" })
	if !slices.Equal(s.runwayState("20", "").Occupied, []string{"N345AB"}) {
		t.Error("the runway counts as free")
	}
	until(t, s, "once more", 6*time.Minute, func() bool { return l.Leg == "final" })
	until(t, s, "a go-around without a clearance", 2*time.Minute, func() bool { return len(happened(s, "pattern.go_around")) == 1 })
	if r := s.Interpret(me, "five alpha bravo taxi via alpha", 1); r.Status == radio.OK {
		t.Error("it took a taxi clearance in the air")
	}
}
