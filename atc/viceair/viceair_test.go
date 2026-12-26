package viceair

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

func kric(t testing.TB) *facility.Facility {
	f, err := facility.Builtin("KRIC")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// steady is n arrivals and departures an hour picked at random.
func steady(cfg Config, n int, hours float64) func(*Catalog) Traffic {
	return func(c *Catalog) Traffic {
		var t Traffic
		r := rand.New(rand.NewPCG(cfg.Seed, 1))
		used := map[string]bool{}
		one := func(rs []Route, at time.Time) Flight {
			rt := rs[r.IntN(len(rs))]
			cs := ""
			for cs == "" || used[cs] {
				cs = fmt.Sprintf("%s%d", rt.Airline, 100+r.IntN(5000))
			}
			used[cs] = true
			return Flight{Callsign: cs, Type: rt.Types[r.IntN(len(rt.Types))], Route: rt, At: at}
		}
		gap := time.Hour / time.Duration(n)
		for at := cfg.Start.Add(-Warmup + 5*time.Minute); at.Before(cfg.Start.Add(time.Duration(hours * float64(time.Hour)))); at = at.Add(gap) {
			t.Arrivals = append(t.Arrivals, one(c.Arrivals, at.Add(time.Duration(r.Int64N(int64(gap))))))
			if at.After(cfg.Start.Add(-10 * time.Minute)) {
				t.Departures = append(t.Departures, one(c.Departures, at.Add(time.Duration(r.Int64N(int64(gap))))))
			}
		}
		return t
	}
}

func open(t testing.TB, cfg Config, rate int) *Air {
	a, err := Open(cfg, steady(cfg, rate, 1.6))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// shift starts a session at KRIC in the real airspace.
func shift(t testing.TB, cfg Config, rate int, ec engine.Config) *engine.Session {
	ec.Facility, ec.Air, ec.Mode = kric(t), open(t, cfg, rate), policy.Virtual
	s, err := engine.New(ec)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The two runway configurations are in use on these days.
var days = map[string]time.Time{
	"north": time.Date(2025, 12, 4, 15, 0, 0, 0, time.UTC),
	"south": time.Date(2025, 11, 7, 14, 0, 0, 0, time.UTC),
}

// TestRichmond runs whole shifts at KRIC with AI controllers at every
// position: the real airspace, weather, approaches, taxiways and runways.
func TestRichmond(t *testing.T) {
	for flow, day := range days {
		t.Run(flow, func(t *testing.T) {
			s := shift(t, Richmond(day, 4), 12, engine.Config{Seed: 7})
			s.Run(2 * time.Hour)
			m := s.Metrics()
			t.Logf("%s: %d departures, %d arrivals, %d go-arounds, %d findings", s.Air.Weather().METAR, m.Departures, m.Arrivals, m.GoArounds, len(s.Findings))
			if s.Flow() != flow {
				t.Errorf("flow %s, want %s", s.Flow(), flow)
			}
			// One arrival in forty goes around over many days (see TestStress); a
			// single day may have a few.
			if m.Departures < 19 || m.Arrivals < 18 || m.GoArounds > 3 {
				t.Error("traffic is not getting through")
			}
			major := 0
			for _, fd := range s.Findings {
				t.Logf("%s %s %s %s", fd.At.Format("15:04:05"), fd.Severity, fd.Rule, fd.Text)
				if fd.Severity >= policy.Major {
					major++
				}
			}
			if major > 1 {
				t.Errorf("%d major findings with AI controllers", major)
			}
		})
	}
}

// TestPlayerWorksRadar has a person at the approach position who speaks to
// aircraft, and plays the shift back.
func TestPlayerWorksRadar(t *testing.T) {
	cfg := Richmond(days["north"], 4)
	ec := engine.Config{Seed: 7, Player: "p1", Role: policy.RoleController, Positions: []string{"PCT_RIC"}}
	s := shift(t, cfg, 12, ec)
	var cs string
	for i := 0; i < 1800 && cs == ""; i++ {
		for _, o := range s.Air.Offered() {
			if _, err := s.Do(engine.Input{Who: "p1", Role: policy.RoleController, Kind: engine.DoAccept, Callsign: o}); err != nil {
				t.Fatal(err)
			}
		}
		s.Step()
		for _, tr := range s.Radio {
			if tg, _ := s.Air.Target(tr.From); tr.To == "PCT_RIC" && tg.Altitude > 8000 {
				cs = tr.From
			}
		}
	}
	if cs == "" {
		for _, tr := range s.Radio {
			t.Log(tr)
		}
		t.Fatal("no arrival called approach")
	}
	before, _ := s.Air.Target(cs)
	say := func(text string) radio.Status {
		out, err := s.Do(engine.Input{Who: "p1", Role: policy.RoleController, Kind: engine.DoSay, Text: text})
		if err != nil {
			t.Fatalf("%v %+v", err, out)
		}
		return out.Result.Status
	}
	if st := say(cs + ", descend and maintain five thousand, fly heading zero niner zero"); st != radio.OK {
		t.Fatalf("the order was not understood: %s", st)
	}
	s.Run(4 * time.Minute)
	after, ok := s.Air.Target(cs)
	if !ok || after.Heading < 85 || after.Heading > 95 || after.Altitude >= before.Altitude {
		t.Errorf("%s was at %+v, is at %+v", cs, before, after)
	}
	if st := say("mumble mumble"); st != radio.Clarify {
		t.Errorf("nonsense was taken as %s", st)
	}
	s.Run(time.Minute)

	ec.Facility, ec.Air, ec.Mode = s.F, open(t, cfg, 12), policy.Virtual
	r, err := engine.Replay(ec, s.Inputs, s.Metrics().Ticks, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Digest() != s.Digest() {
		t.Error("the replay came out differently")
	}
}

// TestOneAtATime checks that the AI approach controller and the crews wait for
// each other in heavy traffic, so that a voice can keep up with the words.
func TestOneAtATime(t *testing.T) {
	s := shift(t, Richmond(days["north"], 4), 25, engine.Config{Seed: 7})
	a, seen, until := s.Air.(*Air), time.Time{}, time.Time{}
	n := 0
	for range 2400 {
		s.Step()
		for _, x := range a.Exchanges() {
			if !x.At.After(seen) {
				continue
			}
			seen = x.At
			n++
			if x.At.Before(until) {
				t.Errorf("%s: %q begins %v before the last reply ends", x.At.Format("15:04:05"), x.Text, until.Sub(x.At))
			}
			until = x.At.Add(radio.Duration(x.Text) + time.Second + radio.Duration(x.Reply))
		}
	}
	if n < 40 {
		t.Errorf("only %d exchanges", n)
	}
}
