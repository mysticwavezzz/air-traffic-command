package world

import (
	"strings"
	"testing"
	"time"
)

// TestPress: over a month the articles tell of what happened, say how it
// ended, and do not repeat one another.
func TestPress(t *testing.T) {
	w := make_(t, 5, false)
	w.Advance(w.Now.AddDate(0, 0, 20))
	began, over, words, seen := 0, 0, 0, map[string]bool{}
	for _, it := range w.Bulletin {
		if len(it.Sources) == 0 || !it.Simulated {
			t.Errorf("%s rests on nothing", it.Title)
		}
		if seen[it.Text] {
			t.Errorf("the same text again: %s", it.Text)
		}
		seen[it.Text] = true
		words += len(strings.Fields(it.Text))
		if strings.HasPrefix(it.Title, "Over: ") {
			over++
		} else if strings.Contains(it.Title, ": long delays") || strings.Contains(it.Title, ": traffic stopped") {
			began++
		}
		if testing.Verbose() {
			t.Logf("%s [%s] %s\n%s\n", it.At.Format(time.DateTime), it.Scope, it.Title, it.Text)
		}
	}
	if began == 0 || over == 0 || words/len(w.Bulletin) < 35 {
		t.Errorf("%d begun, %d over, %d words for each of %d", began, over, words/max(1, len(w.Bulletin)), len(w.Bulletin))
	}
}
