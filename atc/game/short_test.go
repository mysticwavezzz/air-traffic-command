package game

import (
	"testing"
	"time"

	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/world"
)

// away takes everybody for delivery and ground off the roster.
func away(g *Game) {
	for i, d := range g.World.Days {
		var kept []world.Duty
		for _, x := range d.Roster {
			if x.Kind != "delivery" && x.Kind != "ground" {
				kept = append(kept, x)
			}
		}
		g.World.Days[i].Roster = kept
	}
}

// TestShortStaffed: positions that the roster has nobody for are combined when
// the shift begins, also with the player's, who may split them again.
func TestShortStaffed(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	away(g)
	s, err := g.Begin(ShiftOptions{Kind: Work, Positions: []string{"RIC_GND"}, Length: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Board.Working("RIC_DEL"); got != "RIC_GND" {
		t.Errorf("delivery is worked at %q", got)
	}
	s.Autoplay(30*time.Minute, nil)
	if s.Metrics().Departures == 0 {
		t.Error("nothing moves")
	}
	if err := g.Store(); err != nil {
		t.Fatal(err)
	}
	want := s.Digest()
	h, err := Open(g.Env, g.St, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Resume(); err != nil {
		t.Fatal(err)
	}
	if h.Shift.Digest() != want {
		t.Error("it is not where it was left")
	}
	if _, err := h.End(); err != nil {
		t.Fatal(err)
	}
	away(h) // it is another shift
	s, err = h.Begin(ShiftOptions{Kind: Work, Positions: []string{"RIC_TWR"}, Length: time.Hour, Relief: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Board.Working("RIC_GND"); got != "RIC_TWR" {
		t.Errorf("ground is worked at %q", got)
	}
	_, items, err := s.TakeOver("RIC_TWR")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(items)
}
