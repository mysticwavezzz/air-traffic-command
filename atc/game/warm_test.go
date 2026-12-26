package game

import (
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// calls counts what pilots ask for on the player's frequencies in a time.
func calls(s *Shift, d time.Duration) int {
	from := s.Now()
	s.Run(d)
	n := 0
	for _, t := range s.Radio {
		if t.Speaker == radio.PilotRequest && t.Start.After(from) && s.Board.Staff(t.Channel) == s.Player {
			n++
		}
	}
	return n
}

// A shift starts in the middle of things, and not with everybody calling.
func TestShiftStartsWarm(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	for _, rate := range []int{20, 40} {
		began := time.Now()
		s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"RIC_GND", "RIC_DEL"}, Rate: rate, Calm: true, Length: time.Hour})
		if err != nil {
			t.Fatal(err)
		}
		took := time.Since(began)
		moving, gates := 0, 0
		for _, a := range s.Surf.All() {
			if a.Phase == ground.AtStand {
				gates++
			} else {
				moving++
			}
		}
		if s.Elapsed() != 0 || s.Metrics().Departures != 0 {
			t.Errorf("the shift began with %v and %d departures", s.Elapsed(), s.Metrics().Departures)
		}
		n := calls(s, 90*time.Second)
		t.Logf("%d an hour: %v to start, %d moving, %d at gates, %d in the air, %d calls in 90 s", rate, took.Round(time.Millisecond), moving, gates, len(s.Air.Targets()), n)
		if gates == 0 || n > 6 {
			t.Errorf("%d at gates and %d calls", gates, n)
		}
		if r := s.Digest(); true {
			u, in, ticks := s.Setup, s.Inputs, s.Metrics().Ticks
			again, err := u.begin(g.Env, nil, append([]engine.Input{}, in...), ticks)
			if err != nil {
				t.Fatal(err)
			}
			if again.Digest() != r || !again.Start().Equal(s.Start()) {
				t.Error("it does not come out the same a second time")
			}
		}
		if _, err := g.End(); err != nil {
			t.Fatal(err)
		}
	}
	s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"RIC_GND"}, Rate: 20, Calm: true, Quiet: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s.Surf.All()); n > 0 {
		t.Errorf("%d aircraft at a quiet start", n)
	}
}

// On a simulated network the positions below are the player's until somebody
// logs on, who calls first.
func TestNetworkComesAndGoes(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	online, calledFor, changed := 0, 0, 0
	for range 5 {
		s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"RIC_TWR"}, TopDown: true, Rate: 14, Calm: true, Length: 2 * time.Hour})
		if err != nil {
			t.Fatal(err)
		}
		if s.Board.Staff("RIC_TWR") != s.Player {
			t.Fatal("the player is not on the position")
		}
		for _, l := range s.Online {
			if l.Name != "" {
				online++
			}
		}
		for range 100 {
			s.Run(time.Minute)
			for _, c := range s.Board.Calls {
				if c.State == "ringing" && s.Board.Staff(c.To) == s.Player {
					_, _ = s.Act(engine.Input{Kind: engine.DoAnswer, ID: c.ID})
					if c.Topic == "staffing" {
						calledFor++
					}
					_, _ = s.Act(engine.Input{Kind: engine.DoHangUp, ID: c.ID, Outcome: "approved", Text: "approved"})
				}
			}
		}
		for _, e := range s.Log.All() {
			if (e.Type == "network.logged_on" || e.Type == "network.logged_off") && e.Time.After(s.Start()) {
				changed++
			}
		}
		if s.Board.Staff("RIC_TWR") != s.Player {
			t.Error("the player lost the position")
		}
		if _, err := g.End(); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%d logins, %d calls about positions, %d changes", online, calledFor, changed)
	if calledFor == 0 || changed == 0 {
		t.Error("nobody came or went in ten hours")
	}
}
