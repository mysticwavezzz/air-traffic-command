package world

import (
	"testing"
	"time"
)

func TestTurnaround(t *testing.T) {
	w := make_(t, 7, false)
	w.Net.Late = .2
	w.Advance(start.Add(4 * 24 * time.Hour))
	flown, late, early, snags := 0, 0, 0, map[string]int{}
	for _, l := range w.Legs {
		if l.Status != In {
			continue
		}
		flown++
		if l.ActOut.IsZero() || l.ActOff.Before(l.ActOut) || l.ActOn.Before(l.ActOff) || l.ActIn.Before(l.ActOn) {
			t.Fatalf("%s: out %s off %s on %s in %s", l.ID, l.ActOut, l.ActOff, l.ActOn, l.ActIn)
		}
		if l.ActOut.Sub(l.SchedOut) >= 15*time.Minute {
			late++
		}
		if l.ActOut.Before(l.SchedOut) {
			early++
		}
		if l.Snag != nil && l.Snag.Event != 0 {
			snags[l.Snag.What]++
			if w.Because(l) == "" && l.EstOut.After(l.SchedOut) {
				t.Errorf("%s left late and nobody can say why", l.ID)
			}
		}
		for _, x := range w.Turn(l) {
			if x.To.Before(x.From) || x.To.After(l.EstOut.Add(time.Duration(200)*time.Minute)) {
				t.Errorf("%s: %+v", l.ID, x)
			}
		}
	}
	t.Logf("%d flown, %d left 15 minutes late, %d early, %v", flown, late, early, snags)
	if share := float64(late) / float64(flown); share < .05 || share > .5 || early == 0 || len(snags) < 5 {
		t.Errorf("%.2f late, %d early, %d causes", share, early, len(snags))
	}
}

func TestReturnToTheGate(t *testing.T) {
	w, _, a, b := two(t)
	w.Advance(a.SchedOut.Add(-20 * time.Minute))
	if err := w.Take(a.ID); err != nil {
		t.Fatal(err)
	}
	w.LeftGate(a.ID, a.SchedOut)
	w.Advance(a.SchedOut.Add(10 * time.Minute))
	w.Returned(a.ID, "a warning light", 30*time.Minute, w.Now)
	if a.Status != Scheduled || !a.ActOut.IsZero() || w.Because(a) == "" {
		t.Fatalf("%+v", a)
	}
	w.Advance(w.Now.Add(30 * time.Minute))
	w.LeftGate(a.ID, w.Now)
	if a.Attempts != 2 {
		t.Errorf("%d attempts", a.Attempts)
	}
	w.Departed(a.ID, w.Now.Add(12*time.Minute))
	if a.ActOff.Sub(a.ActOut) != 12*time.Minute || !b.EstOut.After(b.SchedOut) && b.EstOut.Before(a.EstIn) {
		t.Errorf("out %s off %s, next %s", a.ActOut, a.ActOff, b.EstOut)
	}
	w.Advance(b.SchedOut.Add(6 * time.Hour))
	if err := w.Check(); err != nil || b.Status != In {
		t.Error(err, b.Status)
	}
}

func TestKinds(t *testing.T) {
	for _, x := range []struct {
		airline, typ string
		want         Kind
	}{{"AAL", "B738", Mainline}, {"JIA", "CRJ7", Regional}, {"UPS", "B752", Cargo}, {"EJA", "C68A", Business}, {"N", "C172", Private}, {"N", "R44", Helicopter}, {"RCH", "C17", Military}, {"ERU", "C172", School}} {
		if k := KindOf(x.airline, x.typ); k != x.want {
			t.Errorf("%s %s is %s", x.airline, x.typ, k)
		}
	}
}
