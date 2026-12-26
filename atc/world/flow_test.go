package world

import (
	"testing"
	"time"
)

// Trouble far away leads to a program, the program to times, and flights that
// have one keep to it; afterwards the airport recovers.
func TestFlowPrograms(t *testing.T) {
	kinds, slots, snags, queues := map[string]int{}, 0, map[string]int{}, 0
	home := 0
	for seed := range uint64(4) {
		w := make_(t, seed+1, false)
		early := 0
		seen := map[string]bool{}
		for range 14 * 24 * 12 {
			w.Advance(w.Now.Add(Tick))
			for _, p := range w.Programs {
				if !seen[p.ID] {
					seen[p.ID] = true
					kinds[p.Kind]++
				}
				if !p.Over && p.Until.Before(w.Now.Add(-time.Hour)) { // the time after a ground stop once went on for days
					t.Errorf("%s goes on after its end, %+v", p.ID, p)
				}
			}
			for id, l := range w.Legs {
				if l.Snag != nil && l.Snag.Event != 0 && !seen[id] {
					seen[id] = true
					snags[l.Snag.What]++
					if l.Snag.Queue {
						queues++
					}
				}
				if !l.Slot.IsZero() && !seen["S"+id] {
					seen["S"+id] = true
					slots++
					if l.From == w.Net.Home {
						home++
					}
				}
				if !l.Slot.IsZero() && l.Status == Off && l.ActOff.Before(l.Slot.Add(-2*Window)) {
					early++
				}
			}
		}
		if early > 0 {
			t.Errorf("seed %d: flights took off before their time", seed)
		}
		if err := w.Check(); err != nil {
			t.Error(err)
		}
	}
	t.Logf("programs %v, %d times given, %d of them at home, snags %v, %d of them queues", kinds, slots, home, snags, queues)
	for _, k := range []string{Stop, Metered, Trail} {
		if kinds[k] == 0 {
			t.Errorf("no %s in eight weeks", k)
		}
	}
	if home == 0 || queues == 0 {
		t.Error("nothing of it is felt at home")
	}
}

// A flight that misses its time gets another one.
func TestMissedSlot(t *testing.T) {
	w := make_(t, 3, false)
	w.Advance(w.Now.Add(12 * time.Hour))
	for _, id := range sorted(w.Legs) {
		l := w.Legs[id]
		if l.Status != Scheduled || l.From != w.Net.Home {
			continue
		}
		w.program(l.To, 2, &Trouble{Text: "test", To: w.Now.Add(5 * time.Hour)})
		l.Slot = w.Now.Add(-10 * time.Minute)
		w.Missed(id)
		if !l.Slot.After(w.Now) {
			t.Errorf("the new time is %v at %v", l.Slot, w.Now)
		}
		return
	}
	t.Fatal("no departure")
}
