package game

import (
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// TestMeasure works shifts of an hour by the computer alone and prints how
// they went: how long a second takes to work out, how full the frequencies
// are, how long pilots wait for a gap, and what became of the flights. It
// runs with ATC_MEASURE=1.
func TestMeasure(t *testing.T) {
	if os.Getenv("ATC_MEASURE") == "" {
		t.Skip("set ATC_MEASURE=1")
	}
	g, _ := start(t, policy.Sandbox)
	pct := func(ds []time.Duration, p float64) time.Duration {
		if len(ds) == 0 {
			return 0
		}
		slices.Sort(ds)
		return ds[int(p*float64(len(ds)-1))]
	}
	for _, rate := range []int{14, 30, 40} {
		var ticks, waits []time.Duration
		var dep, arr, goes, blocks, uses, stuck, longest int
		busy, most, ready, runs := map[string]time.Duration{}, 0, []time.Duration{}, 3
		for range runs {
			s, err := g.Begin(ShiftOptions{Kind: Practice, Role: policy.RoleObserver, Length: time.Hour, Rate: rate})
			if err != nil {
				t.Fatal(err)
			}
			since, was := map[*radio.Transmission]time.Time{}, map[string]time.Duration{}
			for id, c := range s.Channels {
				was[id] = c.BusyFor
			}
			m0 := *s.Metrics()
			for range 3600 {
				from := time.Now()
				s.Step()
				ticks = append(ticks, time.Since(from))
				for _, c := range s.Channels {
					longest = max(longest, len(c.Queue))
					for _, q := range c.Queue {
						if _, ok := since[q]; !ok {
							since[q] = s.Now()
							if q.NotUntil.After(s.Now()) {
								since[q] = q.NotUntil // it is still thinking
							}
						}
					}
					if c.Current != nil {
						if at, ok := since[c.Current]; ok {
							waits = append(waits, max(0, c.Current.Start.Sub(at)))
							delete(since, c.Current)
						}
					}
				}
			}
			for _, e := range s.Log.All() {
				if e.Type == "surface.takeoff_roll" || e.Type == "flight.departed" {
					if f := s.Flight(e.Entity); f != nil && !f.Filed.Ready.IsZero() {
						ready = append(ready, e.Time.Sub(f.Filed.Ready))
					}
				}
			}
			for _, a := range s.Surf.All() {
				if a.Phase != ground.AtStand && a.Blocked != "" && s.Now().Sub(a.BlockedSince) > 15*time.Minute {
					stuck++
					t.Logf("%s at %s by %s for %v", a.Callsign, a.Node(), a.BlockedBy, s.Now().Sub(a.BlockedSince))
				}
			}
			m := s.Metrics()
			dep, arr, goes = dep+m.Departures-m0.Departures, arr+m.Arrivals-m0.Arrivals, goes+m.GoArounds-m0.GoArounds
			for id, c := range s.Channels {
				busy[id] += c.BusyFor - was[id]
				uses, blocks = uses+c.Uses, blocks+c.Blocks
			}
			if err := g.Abandon(); err != nil {
				t.Fatal(err)
			}
			runtime.GC()
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			most = max(most, int(ms.HeapAlloc>>20))
		}
		t.Logf("%d flights an hour, %d hours: %d off, %d on, %d go-arounds, %d stuck for 15 minutes", rate, runs, dep, arr, goes, stuck)
		t.Logf("  a second takes %v in the middle, %v at 95%%, %v at most", pct(ticks, .5), pct(ticks, .95), pct(ticks, 1))
		t.Logf("  pilots and controllers wait %v for the frequency in the middle, %v at 95%%, %v at most; longest queue %d; %d of %d calls blocked", pct(waits, .5), pct(waits, .95), pct(waits, 1), longest, blocks, uses)
		t.Logf("  from ready to off %v in the middle, %v at 95%%; heap after a shift %d MB", pct(ready, .5), pct(ready, .95), most)
		for _, id := range slices.Sorted(func(yield func(string) bool) {
			for k := range busy {
				if !yield(k) {
					return
				}
			}
		}) {
			t.Logf("  %s in use %.0f%% of the time", id, 100*busy[id].Seconds()/float64(3600*runs))
		}
	}
}
