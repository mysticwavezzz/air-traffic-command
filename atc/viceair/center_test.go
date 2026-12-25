package viceair

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
)

func center(t *testing.T, id string, ec engine.Config) *engine.Session {
	t.Helper()
	f, err := facility.Builtin(id)
	if err != nil {
		t.Fatal(err)
	}
	c := ConfigFor(f, time.Date(2025, 10, 6, 13, 0, 0, 0, time.UTC), 3)
	c.LogDir = t.TempDir()
	if ec.Air, err = Open(c, nil); err != nil {
		t.Fatal(err)
	}
	ec.Facility, ec.Mode = f, policy.Virtual
	s, err := engine.New(ec)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestCenter runs a center sector by itself: no airport, five miles, and
// traffic that comes in, crosses, climbs or descends, and is handed on.
func TestCenter(t *testing.T) {
	for _, id := range facility.Builtins() {
		if strings.HasPrefix(id, "ZDC") {
			t.Run(id, func(t *testing.T) { sector(t, id) })
		}
	}
}

func sector(t *testing.T, id string) {
	s := center(t, id, engine.Config{})
	seen, gone, trace := map[string]bool{}, 0, 0
	for range 3600 {
		s.Step()
		now := map[string]bool{}
		for _, tg := range s.Air.Targets() {
			if tg.Ours {
				seen[tg.Callsign], now[tg.Callsign] = true, true
			}
		}
		trace = max(trace, len(now))
	}
	now := 0
	for _, tg := range s.Air.Targets() {
		if tg.Ours {
			now++
		}
	}
	gone = len(seen) - now
	major := 0
	for _, f := range s.Findings {
		t.Log(f.At.Format("15:04:05"), f.Severity, f.Text)
		for _, e := range s.Log.All() {
			w := e.Data["what"]
			if e.Type == "radar.assist" && f.At.Sub(e.Time).Abs() < 6*time.Minute && (strings.Contains(w, f.Callsign) || strings.Contains(f.Text, strings.Fields(w)[0])) {
				t.Log("  ", e.Time.Format("15:04:05"), w)
			}
		}
		if f.Severity >= policy.Major {
			major++
		}
	}
	t.Logf("%d aircraft worked, %d handed on, at most %d at a time", len(seen), gone, trace)
	if len(seen) < 25 || gone < len(seen)/2 {
		t.Error("traffic does not get through")
	}
	if major > 1 {
		t.Errorf("%d major losses of separation", major)
	}
}

// TestPlayerWorksCenter has a person at the sector who takes a handoff, tells
// the aircraft to change altitude, and has the shift replayed.
func TestPlayerWorksCenter(t *testing.T) {
	ec := engine.Config{Player: "p1", Role: policy.RoleController, Positions: []string{"ZDC_32"}}
	s := center(t, "ZDC32", ec)
	cs := ""
	for i := 0; i < 1800 && cs == ""; i++ {
		for _, o := range s.Air.Offered() {
			if _, err := s.Do(engine.Input{Who: "p1", Role: policy.RoleController, Kind: engine.DoAccept, Callsign: o}); err != nil {
				t.Fatal(err)
			}
		}
		s.Step()
		for _, tr := range s.Radio {
			if tg, ok := s.Air.Target(tr.From); ok && tr.To == "ZDC_32" && tg.Altitude > 28000 {
				cs = tr.From
			}
		}
	}
	if cs == "" {
		t.Fatal("nobody called")
	}
	tg, _ := s.Air.Target(cs)
	if _, err := s.Do(engine.Input{Who: "p1", Role: policy.RoleController, Kind: engine.DoSay, Text: engine.CallName(cs, tg.Telephony) + ", descend and maintain flight level 260"}); err != nil {
		t.Fatal(err)
	}
	s.Run(4 * time.Minute)
	if to, _ := s.Air.Target(cs); to.Altitude > 26300 {
		for _, tr := range s.Radio {
			if tr.From == cs || tr.To == cs {
				t.Log(tr.Start.Format("15:04:05"), tr.From, tr.Text)
			}
		}
		for _, e := range s.Log.All() {
			if e.Entity == cs {
				t.Log(e.Type, e.Data)
			}
		}
		t.Errorf("%s is at %.0f", cs, to.Altitude)
	}
	r := center(t, "ZDC32", ec)
	for i, in := range s.Inputs {
		for r.Metrics().Ticks < in.Tick {
			r.Step()
		}
		if _, err := r.Do(in); err != nil {
			t.Fatal(i, err)
		}
	}
	for r.Metrics().Ticks < s.Metrics().Ticks {
		r.Step()
	}
	if r.Digest() != s.Digest() {
		t.Error("the replay differs")
	}
}
