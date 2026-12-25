package world

import (
	"testing"
	"time"
)

// TestSeason runs the world for twenty weeks and looks at what became of it:
// the rest rules hold for everybody, careers go on, big events happen and
// dispatchers react, and it all is the same the second time.
func TestSeason(t *testing.T) {
	run := func() *World {
		w := make_(t, 3, false)
		last := map[string]Duty{}
		for range 140 {
			w.Advance(w.Now.Add(24 * time.Hour))
			if err := w.Check(); err != nil {
				t.Fatal(err)
			}
			for _, d := range w.Days[len(w.Days)-1].Roster {
				if d.Kind == "in_charge" || d.Kind == "supervisor" {
					continue
				}
				if l, ok := last[d.Person]; ok && !l.From.Equal(d.From) && d.From.Sub(l.To) < 10*time.Hour {
					t.Fatalf("%s works %v to %v and again from %v", d.Person, l.From, l.To, d.From)
				}
				last[d.Person] = d
			}
		}
		return w
	}
	w := run()
	n := map[string]int{}
	for _, e := range w.Log.All() {
		n[e.Type]++
	}
	t.Log(n)
	for _, typ := range []string{"event.closed", "dispatch.swap", "leg.alternate", "leg.diverted", "person.left", "person.joined", "person.certified", "person.promoted", "staffing.short"} {
		if n[typ] == 0 {
			t.Errorf("no %s in twenty weeks", typ)
		}
	}
	if len(w.Staff()) < 12 {
		t.Errorf("%d people are left", len(w.Staff()))
	}
	charge := 0
	for _, d := range w.Days {
		for _, x := range d.Roster {
			if x.Kind == "in_charge" {
				charge++
			}
		}
	}
	if charge == 0 {
		t.Error("nobody was in charge of a shift without a supervisor")
	}
	s := w.Stats(w.Now.Add(-24*time.Hour), w.Now, "")
	t.Logf("last day %+v", s)
	if again := run(); again.Log.Digest() != w.Log.Digest() {
		t.Error("not the same the second time")
	}
}
