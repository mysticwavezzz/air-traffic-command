package world

import (
	"strings"
	"testing"
	"time"
)

// The bulletin is not full of weather, and the same storm is not news twice.
func TestEditor(t *testing.T) {
	weather, flow, airline, total, days := 0, 0, 0, 0, 0
	for seed := range uint64(4) {
		w := make_(t, seed+20, false)
		for range 14 {
			had := map[string]int{}
			from := w.Now
			w.Advance(w.Now.Add(24 * time.Hour))
			n := 0
			for _, it := range w.Bulletin {
				if !it.At.After(from) {
					continue
				}
				total++
				had[it.Title]++
				switch {
				case strings.HasPrefix(it.Title, "Over: "):
				case strings.Contains(it.Title, "torm") || strings.Contains(it.Title, "ceilings") || strings.Contains(it.Title, "snow"):
					n++
				case strings.Contains(it.Title, "held on the ground"):
					flow++
				case strings.HasPrefix(it.Title, "A difficult day"):
					airline++
				}
				if had[it.Title] > 1 {
					t.Errorf("%q twice in a day", it.Title)
				}
			}
			weather, days = weather+n, days+1
			if n > 6 {
				t.Errorf("seed %d: %d articles about weather on one day", seed, n)
			}
		}
		if seed == 0 {
			for _, it := range w.Bulletin[max(0, len(w.Bulletin)-14):] {
				t.Logf("%s | %s", it.Title, strings.ReplaceAll(it.Text, "\n\n", " / "))
			}
		}
	}
	t.Logf("%d days: %d articles, %d begin with weather, %d about flow programs, %d about airlines", days, total, weather, flow, airline)
	if flow == 0 || airline == 0 {
		t.Error("nothing but weather and staff")
	}
}
