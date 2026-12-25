package policy

import (
	"testing"
	"time"
)

// TestSources: every rule has a publication, nothing unread is enforced, and
// the registry says when an edition does not fit the simulated date.
func TestSources(t *testing.T) {
	for _, r := range Rules {
		s := SourceOf(r)
		if s == nil {
			t.Errorf("%s: unknown source %q", r.ID, r.Source)
			continue
		}
		if r.Enforced && !r.Gradable() || r.Status == Verified && (s.Read.IsZero() || s.Status == Unverified) {
			t.Errorf("%s rests on something that was not read", r.ID)
		}
	}
	for _, s := range Sources {
		if s.Status == Unverified && s.Limits == "" {
			t.Errorf("%s does not say what is missing", s.ID)
		}
	}
	s := SourceOf(*ByID("luaw"))
	if ok, why := s.InForce(time.Date(2025, 10, 6, 0, 0, 0, 0, time.UTC)); ok || why == "" {
		t.Error("an edition applies before it took effect")
	}
	if ok, _ := s.InForce(s.Effective); !ok {
		t.Error("an edition does not apply on its first day")
	}
	if len(Applying(Professional, "KRIC")) >= len(Applying(Virtual, "KRIC")) {
		t.Error("the modes have the same sources")
	}
}
