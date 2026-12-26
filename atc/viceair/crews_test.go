package viceair

import (
	"strings"
	"testing"
	"time"

	vmath "github.com/mmp/vice/math"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
)

func richmond(t *testing.T, rate int, errors float64) (*engine.Session, *Air) {
	t.Helper()
	cfg := Richmond(time.Date(2025, 11, 3, 14, 0, 0, 0, time.UTC), 5)
	a, err := Open(cfg, steady(cfg, rate, 3))
	if err != nil {
		t.Fatal(err)
	}
	s, err := engine.New(engine.Config{Facility: kric(t), Air: a, Seed: 5, Mode: policy.Virtual, ErrorRate: errors})
	if err != nil {
		t.Fatal(err)
	}
	return s, a
}

// TestDiversions closes every runway for good. Arrivals hold, ask to divert
// while there is fuel to, and fly to their alternate: nobody jumps, nobody
// simply vanishes and nobody runs out of fuel over the field.
func TestDiversions(t *testing.T) {
	s, a := richmond(t, 16, 1)
	at := map[string]vmath.Point2LL{}
	step := func(n int) {
		for range n {
			s.Step()
			for cs, ac := range a.Sim.Aircraft {
				p := ac.Position()
				if q, ok := at[string(cs)]; ok && ac.IsAirborne() && vmath.NMDistance2LL(p, q) > 0.4 {
					t.Fatalf("%s jumped %.1f miles", cs, vmath.NMDistance2LL(p, q))
				}
				at[string(cs)] = p
			}
		}
	}
	step(1500)
	for _, r := range s.F.Runways {
		if _, err := s.Do(engine.Input{Who: "chief", Role: policy.RoleSupervisor, Kind: engine.DoClose, To: r.ID, Text: "ice"}); err != nil {
			t.Fatal(err)
		}
	}
	step(7000)
	to, asked, mayday := map[string]string{}, map[string]bool{}, 0
	for _, e := range s.Log.All() {
		switch e.Type {
		case "flight.diverted":
			t.Log(e.Time.Format("15:04:05"), e.Entity, e.Actor, e.Data)
			to[e.Entity] = e.Data["to"]
		case "pilot.request":
			asked[e.Entity] = asked[e.Entity] || e.Data["need"] == "diversion"
			if strings.Contains(e.Data["text"], "mayday") {
				mayday++
			}
		}
	}
	if len(to) < 3 {
		t.Fatalf("%d diverted", len(to))
	}
	away := 0
	for cs, ap := range to {
		if ap == "KRIC" {
			t.Errorf("%s diverted to where it could not land", cs)
		}
		if tg, ok := s.Air.Target(cs); !ok || !tg.Ours {
			away++
		}
	}
	t.Logf("%d diverted, %d of them after asking approach, %d on their way; %d maydays", len(to), len(asked), away, mayday)
	if away == 0 || mayday > 1 {
		t.Errorf("%d got away, %d maydays", away, mayday)
	}
}

// TestCrewsMishearAI has crews get wrong what an AI radar controller says, far
// more often than they do. It hears that and puts it right.
func TestCrewsMishearAI(t *testing.T) {
	s, _ := richmond(t, 14, 12)
	s.Run(2 * time.Hour)
	fixed, major := 0, 0
	for _, f := range s.Findings {
		if f.Severity >= policy.Major {
			major++
			t.Log(f.At.Format("15:04:05"), f.Text)
		}
	}
	wrong, ground, repeated, unheard, open := 0, 0, 0, 0, map[string]bool{}
	for _, e := range s.Log.All() {
		switch {
		case e.Type == "radio.readback_error" && e.Data["id"] == "":
			wrong++
		case e.Type == "radio.readback_error": // on the ground
			open[e.Entity] = true
			ground++
		case e.Type == "radio.readback_missed", e.Type == "clearance.issued":
			if open[e.Entity] && e.Type == "clearance.issued" {
				repeated++
			} else if open[e.Entity] {
				unheard++
			}
			delete(open, e.Entity)
		}
		if strings.Contains(e.Data["what"], " corrected: ") {
			fixed++
		}
	}
	// Those who work the field do not hear every mistake. What they hear they
	// put right.
	if t.Logf("%d on the ground: %d were told again, %d were not heard", ground, repeated, unheard); repeated < 3 || repeated < (ground-unheard)*9/10 {
		t.Error("mistakes on the ground are not made, or not put right")
	}
	m := s.Metrics()
	t.Logf("%d misheard, %d put right, %d major, %d departures, %d arrivals", wrong, fixed, major, m.Departures, m.Arrivals)
	if wrong < 3 || fixed < wrong*8/10 || major > 1 || m.Arrivals < 8 {
		t.Error("mistakes are not made, or not put right")
	}
}
