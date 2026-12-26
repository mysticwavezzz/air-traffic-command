package engine

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/pilot"
	"github.com/mmp/vice/atc/policy"
)

// radarAir is one aircraft on the approach frequency and the weather ahead
// of it, to look at a crew by itself.
type radarAir struct {
	*Synthetic
	a      Target
	d      pilot.Deck
	storms []Storm
	turned []int
	went   string
}

func (r *radarAir) Alternates(string) []Alternate {
	return []Alternate{{ID: "KORF", Name: "norfolk", Miles: 65}}
}
func (r *radarAir) Divert(_, to string) error { r.went = to; return nil }

func (r *radarAir) Step() {
	r.Synthetic.Step()
	switch {
	case float64(r.d.AssignedAltitude) > r.a.Altitude:
		r.a.Altitude += 30
	case float64(r.d.AssignedAltitude) < r.a.Altitude:
		r.a.Altitude -= 30
	}
	r.a.Lat += r.a.Speed / 3600 / 60 // northbound
}
func (r *radarAir) Targets() []Target                 { return []Target{r.a} }
func (r *radarAir) Target(cs string) (Target, bool)   { return r.a, cs == r.a.Callsign }
func (r *radarAir) Storms() []Storm                   { return r.storms }
func (r *radarAir) Deck(cs string) (pilot.Deck, bool) { return r.d, cs == r.a.Callsign }
func (r *radarAir) Deviate(_ string, h int) (string, error) {
	r.turned = append(r.turned, h)
	return "", nil
}
func (r *radarAir) Radar(_, commands string) (string, error) {
	for _, f := range strings.Fields(commands) {
		n, err := strconv.Atoi(f[1:])
		if err != nil {
			return "", err
		}
		if f[0] == 'C' || f[0] == 'D' {
			r.d.AssignedAltitude = n * 100
		}
	}
	return "roger " + commands, nil
}

// approach has the player work radar, or the computer.
func approach(t *testing.T, seed uint64, errors float64, player bool) (*Session, *radarAir) {
	t.Helper()
	f := richmond(t)
	lat, lon := f.Unproject(facility.Point{X: 0 * feetPerMile, Y: -20 * feetPerMile})
	air := &radarAir{Synthetic: NewSynthetic(start, seed, "2"),
		a: Target{Callsign: "AAL123", Type: "B738", CWT: "F", Telephony: "american", Origin: "KATL", Dest: f.ID, Lat: lat, Lon: lon, Altitude: 8000,
			Speed: 240, Heading: f.MagVarWest, Airborne: true, Ours: true},
		d: pilot.Deck{Altitude: 8000, AssignedAltitude: 8000, Speed: 230}}
	c := Config{Facility: f, Air: air, Seed: seed, Mode: policy.Sandbox, ErrorRate: errors}
	if player {
		c.Player, c.Role, c.Positions = "player", policy.RoleController, []string{f.Radar().ID}
	}
	s, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	return s, air
}

func said(s *Session, part string) bool {
	for _, x := range s.Radio {
		if strings.Contains(x.Text, part) {
			return true
		}
	}
	return false
}

// TestStormAhead: a crew asks to go around a cell, goes when it may, and by
// itself when nobody answers in time.
func TestStormAhead(t *testing.T) {
	for _, answered := range []bool{true, false} {
		s, air := approach(t, 3, 0, true)
		lat, lon := s.F.Unproject(facility.Point{X: 0.5 * feetPerMile, Y: -8 * feetPerMile})
		air.storms = []Storm{{ID: "C1", Lat: lat, Lon: lon, Radius: 2, Synthetic: true}}
		for range 30 {
			s.Step()
		}
		c := s.Cockpit("AAL123")
		if c == nil || c.Request != pilot.NeedDeviation || !said(s, "degrees left for weather") {
			t.Fatalf("no request: %+v", c)
		}
		if answered {
			if _, _, err := s.Say("player", policy.RoleController, "American one twenty three, deviation approved", 1); err != nil {
				t.Fatal(err)
			}
		}
		for range 15 {
			s.Step()
		}
		if got := len(air.turned) > 0; got != answered {
			t.Errorf("answered %v, turned %v", answered, air.turned)
		}
		for range 180 {
			s.Step()
		}
		if len(air.turned) == 0 || air.turned[0] < 300 {
			t.Errorf("answered %v: it did not go left of the cell: %v", answered, air.turned)
		}
		if !answered && !said(s, "can't wait") {
			t.Error("it turned without a word")
		}
	}
}

// TestLowFuel: minimum fuel is said once, and an emergency declared when it
// has to be.
func TestLowFuel(t *testing.T) {
	s, _ := approach(t, 3, 0, true)
	for range 10 {
		s.Step()
	}
	s.Cockpit("AAL123").Fuel = 0.5
	for range 120 {
		s.Step()
	}
	if !said(s, "minimum fuel") || said(s, "mayday") {
		t.Error("minimum fuel is not what was said")
	}
	s.Cockpit("AAL123").Fuel = -11.5
	for range 120 {
		s.Step()
	}
	n := 0
	for _, e := range s.Log.All() {
		if e.Type == "pilot.request" && strings.Contains(e.Data["text"], "mayday") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d emergencies were declared", n)
	}
}

// TestEmergency: a crew in trouble says so once, is put first, and knows what
// it wants. Without errors in the settings nobody has any, and otherwise few.
func TestEmergency(t *testing.T) {
	for _, what := range troubles {
		s, _ := approach(t, 3, 0, true)
		for range 10 {
			s.Step()
		}
		s.Cockpit("AAL123").Trouble = what
		for range 120 {
			s.Step()
		}
		n := 0
		for _, e := range s.Log.All() {
			if e.Type == "pilot.request" && e.Data["need"] == string(pilot.NeedPriority) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: %d emergencies were declared", what, n)
		}
		if got := s.Cockpit("AAL123").Deck.Intention; !strings.Contains(got, "as soon as possible") {
			t.Errorf("%s: the crew intends to %s", what, got)
		}
	}
	s, _ := approach(t, 3, 1, true)
	n := 0
	for i := range 30000 {
		if s.stable(fmt.Sprint("AAL", i), "trouble")%seldom == 0 {
			n++
		}
	}
	if n < 5 || n > 40 {
		t.Errorf("%d of 30000 have an emergency", n)
	}
}

// TestQuestions: crews answer questions from what they know, the same each
// time.
func TestQuestions(t *testing.T) {
	s, _ := approach(t, 3, 0, true)
	for range 10 {
		s.Step()
	}
	for q, a := range map[string]string{"say fuel remaining": "of fuel", "say souls on board": "souls on board, ", "say intentions": "we intend to land", "say flight conditions": "in the clear"} {
		if r, _, err := s.Say("player", policy.RoleController, "American one twenty three, "+q, 1); err != nil || r.Reason != "" {
			t.Fatalf("%s: %+v %v", q, r, err)
		}
		for range 20 {
			s.Step()
		}
		if !said(s, a) {
			t.Errorf("%s was not answered", q)
		}
	}
}

// TestSlips: over many crews some get an altitude wrong. What was read back
// wrong and not corrected is the controller's to notice; what was read back
// right and flown wrong is a deviation of the crew.
func TestSlips(t *testing.T) {
	wrongReadback, deviations, told := 0, 0, 0
	for seed := range uint64(150) {
		s, _ := approach(t, seed, 12, true)
		for range 8 {
			s.Step()
		}
		if _, err := s.Instruct("player", policy.RoleController, "AAL123", []order.Order{{Kind: order.Radar, Text: "D50"}}, "American one twenty three, descend and maintain five thousand"); err != nil {
			t.Fatal(err)
		}
		for range 200 {
			s.Step()
		}
		wrongReadback += count(s, "radio.readback_error")
		for _, d := range s.Deviations {
			deviations++
			if d.Kind != "altitude" || !strings.Contains(d.Text, "assigned 5000") || d.Account == "" {
				t.Errorf("deviation %+v", d)
			}
			if d.Pilot == (count(s, "radio.readback_error") > 0) {
				t.Errorf("seed %d: the wrong side is blamed: %+v", seed, d)
			}
			if !d.Pilot {
				continue
			}
			told++
			if _, _, err := s.Say("player", policy.RoleController, "American one twenty three, possible pilot deviation, advise you contact Potomac approach at eight zero four, five five five, zero one four two", 1); err != nil {
				t.Fatal(err)
			}
			for range 40 {
				s.Step()
			}
			if !d.Notified || !said(s, "804-555-0142, we'll call") {
				t.Errorf("seed %d: the crew was not told", seed)
			}
		}
	}
	t.Log(fmt.Sprintf("%d wrong readbacks and %d deviations in 150 descents at twelve times the usual rate, %d told to call", wrongReadback, deviations, told))
	if wrongReadback == 0 || told == 0 {
		t.Error("nobody makes mistakes")
	}
}

// TestDivertAsks: a crew that cannot be landed asks the person on radar for its
// alternate, goes when that is approved, waits when it is refused, and goes by
// its own authority when nobody lets it and the fuel is down.
func TestDivertAsks(t *testing.T) {
	for _, answer := range []string{"diversion approved", "unable diversion", ""} {
		s, air := approach(t, 3, 0, true)
		for range 10 {
			s.Step()
		}
		for _, r := range s.F.Runways {
			if _, err := s.Do(Input{Who: "chief", Role: policy.RoleSupervisor, Kind: DoClose, To: r.ID, Text: "ice"}); err != nil {
				t.Fatal(err)
			}
		}
		c := s.Cockpit("AAL123")
		c.Fuel = plenty - 0.5
		for i := 0; i < 60 && !said(s, "request diversion to norfolk"); i++ {
			s.Step()
		}
		if !said(s, "request diversion to norfolk") || air.went != "" {
			t.Fatalf("it did not ask first; went to %q", air.went)
		}
		if answer != "" {
			if r, _, err := s.Say("player", policy.RoleController, "American one twenty three, "+answer, 1); err != nil {
				t.Fatal(answer, r, err)
			}
		}
		for range 25 {
			s.Step()
		}
		if approved := answer == "diversion approved"; (air.went == "KORF") != approved {
			t.Errorf("%q: went to %q", answer, air.went)
		}
		if answer != "diversion approved" {
			c.Fuel = -0.5
			for range 150 {
				s.Step()
			}
			if air.went != "KORF" || !said(s, "can't wait any longer") {
				t.Errorf("%q: it stayed until the fuel was gone", answer)
			}
		}
	}
}
