package engine

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
)

// TestRampsKeepMoving plays busy hours at Richmond and looks for aircraft that
// wait for each other in a circle and do not get out of it. ATC_SEEDS is
// how many; the few that run otherwise include one that used to end in a knot.
func TestRampsKeepMoving(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("ATC_SEEDS"))
	if n == 0 {
		n = 8
	}
	from, _ := strconv.Atoi(os.Getenv("ATC_FROM"))
	f := richmond(t)
	for i := from; i < from+n; i++ {
		rwy := []string{"2", "20", "16", "34"}[i%4]
		t.Run(fmt.Sprintf("%s-%d", rwy, i), func(t *testing.T) {
			t.Parallel()
			led, since := 0, map[string]time.Time{}
			air := NewSynthetic(start, uint64(5000+i), rwy)
			air.Interval, air.Max = time.Duration(70+5*(i%6))*time.Second, 70
			s, err := New(Config{Facility: f, Air: air, Ramp: true, PushControl: i%3 == 0, Seed: uint64(i), Mode: policy.Sandbox, ErrorRate: float64(i % 3)})
			if err != nil {
				t.Fatal(err)
			}
			for range 100 * 60 {
				s.Step()
				for _, a := range s.Surf.All() {
					if a.Blocked != "traffic" || !inCircle(s, a) {
						delete(since, a.Callsign)
					} else if since[a.Callsign].IsZero() {
						since[a.Callsign] = s.Now()
					} else if s.Now().Sub(since[a.Callsign]) > 8*time.Minute {
						for _, a := range s.Surf.All() {
							if a.Phase != ground.AtStand {
								t.Logf("%s %s at %s+%.0f aside %.0f around %q blocked %q by %s since %s boxes %v path %v", a.Callsign, a.Phase, a.Node(), a.Along, a.Aside, a.Around, a.Blocked, a.BlockedBy, a.BlockedSince.Format("15:04:05"), a.Boxes, a.Path[a.Leg:])
							}
						}
						t.Fatalf("%s: %s has been stuck since %s", s.Now().Format("15:04:05"), a.Callsign, a.BlockedSince.Format("15:04:05"))
					}
				}
			}
			for _, e := range s.Log.All() {
				if e.Type == "surface.marshalled_around" && e.Data["knot"] != "" {
					led++
					t.Logf("%s: %s was led around %s at %s", e.Time.Format("15:04:05"), e.Entity, e.Data["around"], e.Data["node"])
				}
			}
			t.Logf("%d departures, %d arrivals, %d led out of a knot", s.Metrics().Departures, s.Metrics().Arrivals, led)
		})
	}
}

func inCircle(s *Session, a *ground.Aircraft) bool {
	o := a
	for range 100 {
		if o.Blocked != "traffic" {
			return false
		}
		if o = s.Surf.Get(o.BlockedBy); o == nil || o == a {
			return o == a
		}
	}
	return false
}
