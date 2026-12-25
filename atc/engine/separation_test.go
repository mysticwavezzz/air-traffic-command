package engine

import (
	"math"
	"testing"
	"time"

	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
)

// TestSuccessiveDepartures checks what 5-8-3 a allows between two that leave
// one runway, and that it allows nothing else.
func TestSuccessiveDepartures(t *testing.T) {
	s, err := New(Config{Facility: richmond(t), Air: NewSynthetic(time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC), 1, "2"), Seed: 1, Mode: policy.Virtual})
	if err != nil {
		t.Fatal(err)
	}
	r, end := s.F.Runway("2")
	last := s.F.Node(r.Ends[1-end].Node).P
	sin, cos := math.Sincos(r.Ends[end].TrueHdg * math.Pi / 180)
	along := func(miles float64) facility.Point {
		return facility.Point{X: last.X + miles*feetPerMile*sin, Y: last.Y + miles*feetPerMile*cos}
	}
	off := s.Now().Add(-2 * time.Minute)
	for _, c := range []struct {
		name           string
		arrival, same  bool
		cwtA, cwtB     string
		turn, secondAt float64
		want           bool
	}{
		{"one turned 40 degrees", false, true, "I", "F", 40, 0.5, true},
		{"one turned 15 degrees", false, true, "I", "F", 15, 0.5, true},
		{"one turned 14 degrees", false, true, "I", "F", 14, 0.5, false},
		{"the turn comes too late", false, true, "I", "F", 40, 2.5, false},
		{"wake turbulence", false, true, "B", "F", 40, 0.5, false},
		{"another runway", false, false, "I", "F", 40, 0.5, false},
		{"one is an arrival", true, true, "I", "F", 40, 0.5, false},
	} {
		f := &Flight{Callsign: "N1", CWT: c.cwtA, Departure: !c.arrival, Runway: "2", Off: off}
		g := &Flight{Callsign: "N2", CWT: c.cwtB, Departure: true, Runway: "2", Off: off.Add(time.Minute)}
		if !c.same {
			f.Runway = "34"
		}
		s.flights = map[string]*Flight{"N1": f, "N2": g}
		a, b := Target{Callsign: "N1", Heading: 360 + 20 - c.turn}, Target{Callsign: "N2", Heading: 20}
		p, q := along(c.secondAt+1.5), along(c.secondAt)
		if got := s.successive(a, b, p, q); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
		if got := s.successive(b, a, q, p); got != c.want {
			t.Errorf("%s, the other way around: %v", c.name, got)
		}
	}
}
