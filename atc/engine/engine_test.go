package engine

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
)

var start = time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)

func richmond(t testing.TB) *facility.Facility {
	t.Helper()
	f, err := facility.Builtin("KRIC")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func field(t testing.TB) *facility.Facility {
	t.Helper()
	r, err := os.Open("../testdata/synthetic_facility.json")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	f, err := facility.LoadFixture(r)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func session(t testing.TB, f *facility.Facility, runway string, set func(*Config, *Synthetic)) *Session {
	t.Helper()
	air := NewSynthetic(start, 42, runway)
	c := Config{Facility: f, Air: air, Seed: 42, Mode: policy.Sandbox}
	if set != nil {
		set(&c, air)
	}
	s, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// invariants checks what must hold at every moment.
func invariants(s *Session) error {
	for _, r := range s.F.Runways {
		for _, tk := range s.Surf.Occupants(r.ID) {
			if tk.Use == ground.Takeoff || tk.Use == ground.LineUp || tk.Use == ground.Land || tk.Use == ground.Cross {
				if a := s.Surf.Get(tk.Callsign); a == nil {
					return fmt.Errorf("%s holds runway %s but is not on the field", tk.Callsign, r.ID)
				}
			}
		}
	}
	all := s.Surf.All()
	for i, a := range all {
		for _, b := range all[i+1:] {
			if s.Surf.InMovementArea(a.Callsign) && s.Surf.InMovementArea(b.Callsign) && a.P.Dist(b.P) < 40 {
				return fmt.Errorf("%s (%s) and %s (%s) are %.0f ft apart", a.Callsign, a.Phase, b.Callsign, b.Phase, a.P.Dist(b.P))
			}
		}
	}
	for _, f := range s.Flights() {
		if f.Phase != Parked && f.Phase != Enroute && s.Board.Owners[f.Callsign] == "" {
			return fmt.Errorf("nobody has %s, which is %s", f.Callsign, f.Phase)
		}
	}
	return nil
}

func dump(t testing.TB, s *Session, last int) {
	t.Helper()
	all := s.Log.All()
	for _, e := range all[max(0, len(all)-last):] {
		t.Logf("%s %-22s %-8s %-8s %v", e.Time.Format("15:04:05"), e.Type, e.Actor, e.Entity, e.Data)
	}
}

func count(s *Session, typ string) int {
	n := 0
	for _, e := range s.Log.All() {
		if e.Type == typ {
			n++
		}
	}
	return n
}

// TestAirportRunsItself has AI controllers work an hour and a half of
// traffic at Richmond.
func TestAirportRunsItself(t *testing.T) {
	for _, rwy := range []string{"2", "20", "16", "34"} {
		t.Run(rwy, func(t *testing.T) {
			s := session(t, richmond(t), rwy, func(c *Config, a *Synthetic) {
				a.Interval, a.Max, c.ErrorRate = 100*time.Second, 40, 1
			})
			for range 90 * 60 {
				s.Step()
				if err := invariants(s); err != nil {
					dump(t, s, 40)
					t.Fatalf("%s: %v", s.Now().Format("15:04:05"), err)
				}
			}
			m := s.Metrics()
			parked := count(s, "flight.arrived")
			t.Logf("%d departures, %d landings, %d parked, %d go-arounds, %d misheard, %d gridlocks, %d findings, %d errors", m.Departures, m.Arrivals,
				parked, m.GoArounds, m.Misheard, count(s, "surface.gridlock"), len(s.Findings), count(s, "error"))
			for _, f := range s.Findings {
				t.Logf("finding %s %s %s %s", f.At.Format("15:04:05"), f.Callsign, f.Rule, f.Text)
			}
			if m.Departures < 19 || m.Arrivals < 19 || parked < 19 {
				for _, a := range s.Surf.All() {
					t.Logf("%s %s at %s+%.0f aside %.0f around %q boxes %v P %.0f,%.0f blocked %q by %s since %s path %v", a.Callsign, a.Phase, a.Node(), a.Along, a.Aside, a.Around, a.Boxes, a.P.X, a.P.Y, a.Blocked, a.BlockedBy, a.BlockedSince.Format("15:04:05"), a.Path)
				}
				for _, f := range s.Flights() {
					t.Logf("%s %s owner %s request %q crew %+v", f.Callsign, f.Phase, s.Board.Owners[f.Callsign], f.Request, f.Crew.History)
				}
				dump(t, s, 60)
				t.Fatal("traffic did not move")
			}
			if _, err := event.Verify(s.Log.All()); err != nil {
				t.Error(err)
			}
			if n := count(s, "error"); n > 0 {
				for _, e := range s.Log.All() {
					if e.Type == "error" {
						t.Errorf("%v %s %v", e.Time, e.Entity, e.Data)
					}
				}
			}
		})
	}
}

// TestManySeeds looks for situations that the four runs above do not reach.
func TestManySeeds(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	f := richmond(t)
	first, _ := strconv.Atoi(os.Getenv("ATC_FIRST")) // to try others
	for i := range 48 {
		i += first
		rwy := []string{"2", "20", "16", "34"}[i%4]
		t.Run(fmt.Sprintf("%s-%d", rwy, i), func(t *testing.T) {
			t.Parallel()
			air := NewSynthetic(start, uint64(1000+i), rwy)
			air.Interval, air.Max = time.Duration(75+10*(i%5))*time.Second, 50
			s, err := New(Config{Facility: f, Air: air, Seed: uint64(i), Mode: policy.Sandbox, ErrorRate: float64(i % 4)})
			if err != nil {
				t.Fatal(err)
			}
			for range 150 * 60 {
				s.Step()
				if err := invariants(s); err != nil {
					dump(t, s, 30)
					t.Fatalf("%s: %v", s.Now().Format("15:04:05"), err)
				}
			}
			m := s.Metrics()
			if m.Departures != 25 || m.Arrivals != 25 || count(s, "error") > 0 {
				for _, a := range s.Surf.All() {
					if a.Phase != ground.AtStand {
						t.Logf("%s %s at %s+%.0f aside %.0f around %q boxes %v P %.0f,%.0f blocked %q by %s since %s path %v", a.Callsign, a.Phase, a.Node(), a.Along, a.Aside, a.Around, a.Boxes, a.P.X, a.P.Y, a.Blocked, a.BlockedBy, a.BlockedSince.Format("15:04:05"), a.Path)
					}
				}
				for _, e := range s.Log.All() {
					if e.Type == "surface.pushed_back_by_tug" || e.Type == "surface.gridlock" {
						t.Log("TUG", e.Time.Format("15:04:05"), e.Type, e.Entity, e.Data)
					}
				}
				n := 0
				for _, e := range s.Log.All() {
					if strings.Contains(fmt.Sprint(e.Data, e.Actor), "GND") {
						n++
					}
				}
				for _, e := range s.Log.All() {
					if strings.Contains(fmt.Sprint(e.Data, e.Actor), "GND") {
						if n--; n < 12 {
							t.Log("G", e.Time.Format("15:04:05"), e.Type, e.Actor, e.Entity, e.Data)
						}
					}
				}
				for _, f := range s.Flights() {
					if s.kindOf(s.Board.Owners[f.Callsign]) == "ground" {
						t.Log("F", f.Callsign, f.Request, f.Stand, f.GateBusy, f.unanswered(), f.lastTold(), f.RequestAt)
					}
				}
				t.Errorf("%d departures, %d landings, %d go-arounds, %d gridlocks, %d errors", m.Departures, m.Arrivals, m.GoArounds,
					count(s, "surface.gridlock"), count(s, "error"))
			}
			for _, e := range s.Log.All() {
				if e.Type == "clearance.refused" && e.Data["reason"] == whichWay {
					t.Errorf("%s was told to taxi without the way", e.Entity)
				}
			}
			for _, fd := range s.Findings {
				if fd.Severity >= policy.Major {
					t.Logf("%s %s %s", fd.Callsign, fd.Rule, fd.Text)
				}
			}
			t.Logf("done: %d go-arounds, %d misheard, %d findings", m.GoArounds, m.Misheard, len(s.Findings))
		})
	}
}
