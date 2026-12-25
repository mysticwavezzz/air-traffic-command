package viceair

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// TestSplitSectors runs two sectors of the center that different AI
// controllers work. What crosses between them is offered, accepted, told to
// change and calls the other one; nothing changes hands in any other way.
func TestSplitSectors(t *testing.T) {
	s := center(t, "ZDC32", engine.Config{ErrorRate: 1})
	owner := map[string]string{}
	crossed := map[string]bool{}
	for range 3 * 3600 {
		s.Step()
		for cs, o := range s.Board.Owners {
			if was := owner[cs]; was != "" && was != o {
				crossed[cs] = true
			}
			owner[cs] = o
		}
	}
	if len(crossed) < 3 {
		t.Fatalf("only %d crossed between the sectors", len(crossed))
	}
	steps := map[string][]string{}
	for _, e := range s.Log.All() {
		if crossed[e.Entity] && (strings.HasPrefix(e.Type, "handoff.") || strings.HasPrefix(e.Type, "ownership.")) {
			steps[e.Entity] = append(steps[e.Entity], strings.TrimPrefix(strings.TrimPrefix(e.Type, "handoff."), "ownership."))
		}
	}
	for cs := range crossed {
		if got := strings.Join(steps[cs], " "); !strings.HasPrefix(got, "assumed offered accepted transferred") {
			t.Errorf("%s: %s", cs, got)
		}
		if !slices.ContainsFunc(s.Radio, func(x radio.Transmission) bool {
			return x.From == cs && x.Speaker == radio.PilotRequest && strings.Contains(x.Text, "Washington Center")
		}) {
			t.Errorf("%s never called the other sector", cs)
		}
	}
	n, off := 0, 0
	for _, f := range s.Findings {
		t.Log(f.At.Format("15:04:05"), f.Rule, f.Severity, f.Text)
		if f.Severity >= policy.Major {
			n++
		}
		if f.Rule == "sector-boundary" || f.Rule == "handoff-first" {
			off++
		}
	}
	t.Logf("%d crossed; %d misheard, %d deviations", len(crossed), s.Metrics().Misheard, len(s.Deviations))
	if n > 1 || off > 2 {
		t.Errorf("%d major findings, %d about boundaries", n, off)
	}
}

// TestCombineAndSplit has a person work one sector, take the one next to it in
// the middle of the shift and give it back. Nobody is without a controller for
// a moment, a wrong change changes nothing, and it can be replayed.
func TestCombineAndSplit(t *testing.T) {
	ec := engine.Config{Player: "p1", Role: policy.RoleController, Positions: []string{"ZDC_32"}, InCharge: true}
	s := center(t, "ZDC32", ec)
	do := func(in engine.Input) error {
		in.Who, in.Role = "p1", policy.RoleController
		_, err := s.Do(in)
		return err
	}
	whole := func() {
		t.Helper()
		for _, tg := range s.Air.Targets() {
			if o := s.Board.Owners[tg.Callsign]; tg.Ours && tg.Airborne && (o == "" || s.Board.Staff(o) == "") {
				t.Fatalf("%s has no controller", tg.Callsign)
			}
		}
	}
	work := func(d time.Duration) {
		for range int(d / time.Second) {
			if in := s.Advise("p1"); in != nil && s.Metrics().Ticks%6 == 0 {
				if err := do(*in); err != nil {
					t.Fatal(in, err)
				}
			}
			s.Step()
			if s.Metrics().Ticks%5 == 0 {
				whole()
			}
		}
	}
	work(25 * time.Minute)
	if n := s.SectorTraffic(); len(n) != 2 {
		t.Fatal(n)
	}
	before := s.Board.Staff("ZDC_12")
	if do(engine.Input{Kind: engine.DoReconfigure, Changes: []coord.Change{{Position: "ZDC_12", Into: "ZDC_32"}, {Position: "ZDC_32", Into: "ZDC_12"}}}) == nil {
		t.Fatal("two sectors were combined into each other")
	}
	if s.Board.Staff("ZDC_12") != before || s.Board.Staff("ZDC_32") != "p1" {
		t.Fatal("half of a wrong change was made")
	}
	// Taking it needs the briefing to be finished.
	var r *coord.Relief
	o, err := s.Do(engine.Input{Who: "p1", Role: policy.RoleController, Kind: engine.DoCombine, From: "ZDC_12", To: "ZDC_32"})
	if err != nil {
		t.Fatal(err)
	}
	r = o.Relief
	if do(engine.Input{Kind: engine.DoFinishRelief, ID: r.ID}) == nil {
		t.Fatal("taken without the briefing")
	}
	for i := range r.Items {
		if err := do(engine.Input{Kind: engine.DoAck, ID: r.ID, Item: i}); err != nil {
			t.Fatal(err)
		}
	}
	if err := do(engine.Input{Kind: engine.DoFinishRelief, ID: r.ID}); err != nil {
		t.Fatal(err)
	}
	if s.Board.Staff("ZDC_12") != "p1" || s.Board.Working("ZDC_12") != "ZDC_32" {
		t.Fatal("not combined")
	}
	work(20 * time.Minute)
	o, err = s.Do(engine.Input{Who: "p1", Role: policy.RoleController, Kind: engine.DoSplit, From: "ZDC_12"})
	if err != nil {
		t.Fatal(err)
	}
	work(2 * time.Minute) // the other controller listens to the briefing
	if s.Board.Staff("ZDC_12") != engine.AI+"ZDC_12" {
		t.Fatalf("not split: %s", s.Board.Staff("ZDC_12"))
	}
	work(10 * time.Minute)
	p := center(t, "ZDC32", ec)
	for i, in := range s.Inputs {
		for p.Metrics().Ticks < in.Tick {
			p.Step()
		}
		if _, err := p.Do(in); err != nil && in.Kind != engine.DoReconfigure && in.Kind != engine.DoFinishRelief {
			t.Fatal(i, err)
		}
	}
	for p.Metrics().Ticks < s.Metrics().Ticks {
		p.Step()
	}
	if p.Digest() != s.Digest() {
		t.Error("the replay differs")
		a, b := s.Log.All(), p.Log.All()
		for i := range min(len(a), len(b)) {
			if x, y := fmt.Sprint(a[i].Time, a[i].Type, a[i].Entity, a[i].Data), fmt.Sprint(b[i].Time, b[i].Type, b[i].Entity, b[i].Data); x != y {
				t.Logf("first at event %d:\n%s\n%s", i, x, y)
				break
			}
		}
	}
}

// TestPointOut has a person who never hands anybody over. Those they pointed
// out to the next sector first may pass through it, and stay theirs; the
// others are noted.
func TestPointOut(t *testing.T) {
	run := func(point bool) (noted []string, s *engine.Session) {
		s = center(t, "ZDC32", engine.Config{Player: "p1", Role: policy.RoleController, Positions: []string{"ZDC_32"}})
		asked := map[string]bool{}
		for range 60 * 60 {
			for cs, o := range s.Board.Owners {
				if point && o == "ZDC_32" && !asked[cs] {
					asked[cs] = true
					if _, err := s.Do(engine.Input{Who: "p1", Role: policy.RoleController, Kind: engine.DoRing, From: "ZDC_32", To: "ZDC_12",
						Topic: coord.TopicPointOut, Callsign: cs, Text: "point out"}); err != nil {
						t.Fatal(err)
					}
				}
			}
			s.Step()
		}
		for _, f := range s.Findings {
			if f.Rule == "sector-boundary" && f.By == "p1" {
				noted = append(noted, f.Text)
			}
		}
		return noted, s
	}
	without, _ := run(false)
	with, s := run(true)
	if len(without) < 2 || len(with) >= len(without) {
		t.Errorf("noted without: %v; with: %v", without, with)
	}
	for _, c := range s.Board.Calls {
		if c.Topic != coord.TopicPointOut || c.Outcome != "approved" {
			continue
		}
		for _, e := range s.Log.All() {
			if e.Type == "ownership.transferred" && e.Entity == c.Subject && e.Data["from"] == "ZDC_32" && e.Data["to"] == "ZDC_12" {
				t.Errorf("%s changed hands because of a point out", c.Subject)
			}
		}
	}
	t.Log(without, with)
}
