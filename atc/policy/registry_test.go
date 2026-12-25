package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tests returns the tests of the simulation.
func tests(t *testing.T) string {
	files, err := filepath.Glob("../*/*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

// TestRegistry: what is graded is known, read, in force and seen; anything
// else is not graded and says why.
func TestRegistry(t *testing.T) {
	old, now := date(2025, 9, 15), date(2026, 12, 28)
	for _, r := range Rules {
		o, sees := r.Observability()
		if r.Enforced != (o != NotObserved) || r.Enforced && r.Status != GameRule && sees == "" {
			t.Errorf("%s: %s, but it does not say what is looked at", r.ID, o)
		}
		if ok, why := Graded(r.ID, now, Professional, "KRIC"); !ok && why == "" {
			t.Errorf("%s is not graded without a reason", r.ID)
		}
	}
	src := tests(t)
	for id, c := range checks {
		if c.test != "" && !strings.Contains(src, "func "+c.test+"(") {
			t.Errorf("%s: there is no %s", id, c.test)
		}
		if r := ByID(id); r == nil || !r.Enforced {
			t.Errorf("a check for %q, which is not enforced", id)
		}
	}
	// In 2025 the edition before was in force; in 2024 none that was read.
	r, ok, _ := ByID("combining").On(old)
	if !ok || r.Section != "2-6-5" || r.Edition[:2] != "EE" {
		t.Errorf("combining in 2025: %+v", r)
	}
	if r, ok, _ = ByID("combining").On(now); !ok || r.Section != "2-6-6" || r.Edition[:2] != "FF" {
		t.Errorf("combining in 2026: %+v", r)
	}
	if ok, why := Graded("luaw", date(2024, 6, 1), Virtual, "KRIC"); ok || why == "" {
		t.Error("somebody is graded by an edition that came later")
	}
	// The local procedures count in the virtual career, at Richmond, since
	// they took effect.
	for _, c := range []struct {
		at       time.Time
		mode     Mode
		facility string
		want     bool
	}{{now, Virtual, "KRIC", true}, {old, Virtual, "KRIC", true}, {now, Professional, "KRIC", false}, {now, Sandbox, "KRIC", false}, {now, Virtual, "KORF", false}, {date(2024, 7, 4), Virtual, "KRIC", false}} {
		if ok, why := Graded("vzdc-ric-release", c.at, c.mode, c.facility); ok != c.want {
			t.Errorf("releases at %s on %s, %s: %v (%s)", c.facility, c.at.Format(time.DateOnly), c.mode, ok, why)
		}
	}
	if a, b := At(Professional, "KRIC", old), At(Professional, "KRIC", now); len(a.Graded) < 15 || len(b.Graded) < 15 || !b.From.After(a.From) || a.Revision != RuleSet {
		t.Errorf("snapshots: %v and %v", a, b)
	}
}

// TestWakeByDate: the intervals behind a departure went by weight until
// edition CC, and by wake category since.
func TestWakeByDate(t *testing.T) {
	before, after := ByCategory.Add(-time.Second), ByCategory
	for _, c := range []struct {
		ahead, behind string
		was, is       int
	}{{"A", "F", 3, 3}, {"B", "F", 2, 2}, {"C", "D", 2, 0}, {"C", "F", 2, 2}, {"D", "D", 2, 2}, {"E", "H", 2, 0}, {"E", "I", 2, 2}, {"E", "F", 0, 0}, {"F", "I", 0, 0}, {"A", "A", 0, 0}} {
		if d := WakeIntervalAt(before, c.ahead, c.behind); d != time.Duration(c.was)*time.Minute {
			t.Errorf("%s behind %s in 2025: %s", c.behind, c.ahead, d)
		}
		if d := WakeIntervalAt(after, c.ahead, c.behind); d != time.Duration(c.is)*time.Minute {
			t.Errorf("%s behind %s from edition CC: %s", c.behind, c.ahead, d)
		}
	}
}
