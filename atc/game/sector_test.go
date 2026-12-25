package game

import (
	"testing"
	"time"

	"github.com/mmp/vice/atc/policy"
)

// TestSector works one sector of the center: it takes a qualification or an
// override, it is worked by itself, and it can be saved in the middle, opened
// again and finished.
func TestSector(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	if len(g.Env.Sectors) < 4 {
		t.Fatalf("%d sectors", len(g.Env.Sectors))
	}
	if _, err := g.Begin(ShiftOptions{Kind: Work, Positions: []string{"ZDC_52"}, Length: time.Hour}); err == nil {
		t.Fatal("a beginner may work a center sector")
	}
	if _, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"RIC_TWR", "ZDC_52"}, Length: time.Hour}); err == nil {
		t.Fatal("a tower and a sector may be worked together")
	}
	if _, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"ZDC_52", "ZDC_32"}, Length: time.Hour}); err == nil {
		t.Fatal("two sectors that are not combined may be worked together")
	}
	s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"ZDC_52"}, Length: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if s.F.ID != "ZDC52" || s.Board.Staff("ZDC_52") != s.Player {
		t.Fatalf("at %s, worked by %s", s.F.ID, s.Board.Staff("ZDC_52"))
	}
	follow(t, s, 15*time.Minute)
	if err := g.Store(); err != nil {
		t.Fatal(err)
	}
	want := s.Digest()
	h, err := Open(g.Env, g.St, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Resume(); err != nil {
		t.Fatal(err)
	}
	s = h.Shift
	if s.Digest() != want {
		t.Fatal("it is not where it was left")
	}
	follow(t, s, 25*time.Minute)
	major := 0
	for _, f := range s.Findings {
		t.Log(f.At.Format("15:04:05"), f.Severity, f.Rule, f.Text)
		if f.Severity >= policy.Major {
			major++
		}
	}
	r, err := h.End()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("score %d, %d aircraft, %d major", r.Report.Score, r.Report.Aircraft, major)
	if r.Report.Aircraft < 5 || major > 0 {
		t.Error("the sector was not worked")
	}
}
