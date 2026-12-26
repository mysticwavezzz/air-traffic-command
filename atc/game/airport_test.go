package game

import (
	"testing"
	"time"

	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
)

// TestSecondAirport works positions at an airport that is there because of a
// file and not because of code, and says how sure its data is.
func TestSecondAirport(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	f := g.Env.facility("KORF")
	if f == nil {
		t.Fatal("Norfolk is not there")
	}
	made := false
	for _, s := range f.Sources {
		made = made || s.Verification == facility.Approximate
	}
	if !made {
		t.Error("made-up taxiways are not marked")
	}
	if _, err := g.Begin(ShiftOptions{Kind: Work, Positions: []string{"ORF_TWR"}}); err == nil {
		t.Error("a career shift at an airport without airlines")
	}
	if _, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"ORF_TWR", "RIC_GND"}}); err == nil {
		t.Error("two airports at once")
	}
	for _, x := range []struct {
		pos string
		top bool
	}{{"ORF_TWR", true}, {"ORF_APP", false}} {
		s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{x.pos}, TopDown: x.top, Length: time.Hour, Rate: 20})
		if err != nil {
			t.Fatal(err)
		}
		follow(t, s, time.Hour)
		m := s.Metrics()
		t.Logf("%s: %d departures, %d arrivals, %d go-arounds, flow %s", x.pos, m.Departures, m.Arrivals, m.GoArounds, s.Flow())
		if m.Departures < 8 || m.Arrivals < 8 {
			t.Error("traffic is not getting through")
		}
		r, err := g.End()
		if err != nil {
			t.Fatal(err)
		}
		if r.Report.Major > 0 {
			t.Errorf("%s", r.Report.Text())
		}
		if d, err := g.Debrief(r.Setup.ID); err != nil {
			t.Error(err)
		} else if err := d.Player.Verify(r.Digest); err != nil {
			t.Error(err)
		}
	}
}

// TestRaleigh works all of Raleigh-Durham for an hour, in both directions of
// its traffic: the tower with everything below, and the radar.
func TestRaleigh(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	for _, x := range []struct {
		pos string
		top bool
	}{{"RDU_TWR", true}, {"RDU_APP", false}} {
		s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{x.pos}, TopDown: x.top, Length: time.Hour, Rate: 24})
		if err != nil {
			t.Fatal(err)
		}
		follow(t, s, time.Hour)
		m := s.Metrics()
		t.Logf("%s: %d departures, %d arrivals, %d go-arounds, flow %s", x.pos, m.Departures, m.Arrivals, m.GoArounds, s.Flow())
		if m.Departures < 5 || m.Arrivals < 8 {
			t.Error("traffic is not getting through")
		}
		// How many leave in an hour is up to the schedule; that none of them
		// stands on a taxiway for long is not.
		for _, f := range s.Flights() {
			if a := s.Surf.Get(f.Callsign); a != nil && a.Blocked != "" && s.Now().Sub(a.BlockedSince) > 10*time.Minute {
				t.Errorf("%s waits since %s: %s %s", f.Callsign, a.BlockedSince.Format("15:04"), a.Blocked, a.BlockedBy)
			}
		}
		r, err := g.End()
		if err != nil {
			t.Fatal(err)
		}
		if r.Report.Major > 0 {
			t.Errorf("%s", r.Report.Text())
		}
	}
}
