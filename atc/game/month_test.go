package game

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/atc/world"
)

// TestMonth runs the whole network around the home airport for thirty days,
// saved and read again in the middle: every flight stays accounted for, a
// late aircraft makes its next flight late, people change shifts, and the
// player is blamed for nothing while away.
func TestMonth(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	env := env(t, &clock)
	st, err := store.Open(filepath.Join(t.TempDir(), "saves.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if env.History, err = env.ShippedTraffic(); err != nil || env.History == nil || env.History.Flights < 30000 {
		t.Fatalf("the recorded traffic: %v, %v", env.History, err)
	}
	g, err := Create(env, st, Options{ID: "month", Name: "Month", Player: "Pat", Mode: policy.Virtual, Seed: 11})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(g.World.Net.Airports); n < 34 {
		t.Errorf("only %d airports", n)
	}
	began := time.Now()
	from := g.World.Now
	people := map[string]bool{}
	seen := map[string]int{}
	days, late, onward, unknown := 0, 0, 0, 0
	var last uint64
	for g.World.Now.Before(from.Add(30 * 24 * time.Hour)) {
		g.World.Advance(g.World.Now.Add(time.Hour))
		if err := g.World.Check(); err != nil {
			t.Fatalf("%s: %v", g.World.Now, err)
		}
		for _, d := range g.World.OnDuty(g.World.Now) {
			people[d.Person] = true
		}
		for _, e := range g.World.Log.Since(last) {
			seen[e.Type]++
			last = e.Seq
			if e.Type == "leg.delayed" {
				late++
				if len(e.Causes) == 0 {
					unknown++
				}
				l := g.World.Legs[e.Entity]
				if a := g.World.Aircraft[l.Tail]; a != nil {
					if i := slices.Index(a.Legs, l.ID); i > 0 {
						// The aircraft came too late for it.
						if p := g.World.Legs[a.Legs[i-1]]; p.EstIn.Add(world.Turnaround(a.Type)).After(l.SchedOut) {
							onward++
						}
					}
				}
			}
		}
		if g.World.Now.Hour() == 0 {
			if days++; days == 15 {
				if err := g.Store(); err != nil {
					t.Fatal(err)
				}
				if g, err = Open(env, st, "month"); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if len(people) < 8 || seen["day.began"] < 29 || late == 0 || onward == 0 {
		t.Errorf("%d people, %d late of which %d follow from something, %v", len(people), late, onward, seen)
	}
	if len(g.Cases) != 0 || g.World.Now.Location() != time.UTC {
		t.Errorf("%d cases, time in %s", len(g.Cases), g.World.Now.Location())
	}
	t.Logf("%d airports, %d flights arrived, %d cancelled, %d late, %d of them because their aircraft came late and %d without a cause on record, %d people on duty; %.1f s", len(g.World.Net.Airports), seen["leg.in"], seen["leg.cancelled"], late, onward, unknown, len(people), time.Since(began).Seconds())
}
