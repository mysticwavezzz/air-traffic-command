package viceair

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
	av "github.com/mmp/vice/aviation"
)

// TestVoiceCases goes through the thirty cases of the alpha's voice fixture.
// Each is said to approach control with the aircraft it needs on the frequency.
// One that cannot be understood, or must be refused, changes nothing at all.
func TestVoiceCases(t *testing.T) {
	f, err := os.Open("testdata/voice_cases.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type fixture struct {
		ID, Text, Expected string
		Fields             struct {
			Callsign string
			Heading  int
			Altitude int `json:"altitude_ft"`
			Speed    int `json:"speed_kt"`
			Turn     string
			Fix      string
		}
	}
	var cases []fixture
	for sc := bufio.NewScanner(f); sc.Scan(); {
		var c fixture
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		cases = append(cases, c)
	}
	if len(cases) != 30 {
		t.Fatalf("%d cases", len(cases))
	}

	day := time.Date(2025, 11, 7, 14, 0, 0, 0, time.UTC)
	cfg := Richmond(day, 4)
	a, err := Open(cfg, func(c *Catalog) Traffic {
		var tr Traffic
		for i, cs := range []string{"UAL126", "UAL128", "RPA4750", "PDT1453", "AAL101", "SWA342"} {
			tr.Arrivals = append(tr.Arrivals, Flight{Callsign: cs, Type: "B738", Route: c.Arrivals[i%len(c.Arrivals)], At: day.Add(time.Duration(i*20) * time.Second)})
		}
		return tr
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := engine.New(engine.Config{Facility: kric(t), Air: a, Mode: policy.Virtual, Player: "p1", Role: policy.RoleController, Positions: []string{"PCT_RIC"}})
	if err != nil {
		t.Fatal(err)
	}
	roster := func() (n int) {
		for _, tg := range s.Air.Targets() {
			if tg.Ours && tg.Airborne {
				n++
			}
		}
		return n
	}
	for i := 0; i < 2400 && roster() < 6; i++ {
		for _, o := range s.Air.Offered() {
			if _, err := s.Do(engine.Input{Who: "p1", Role: policy.RoleController, Kind: engine.DoAccept, Callsign: o}); err != nil {
				t.Fatal(err)
			}
		}
		s.Step()
	}
	if roster() < 6 {
		t.Fatalf("only %d on the frequency", roster())
	}
	// state is everything a transmission could change about the aircraft.
	state := func() string {
		var b strings.Builder
		for _, cs := range slices.Sorted(func(yield func(string) bool) {
			for k := range a.Sim.Aircraft {
				if !yield(string(k)) {
					return
				}
			}
		}) {
			ac := a.Sim.Aircraft[av.ADSBCallsign(cs)]
			n := ac.Nav
			j, _ := json.Marshal([]any{n.Altitude, n.Speed, n.Heading, n.Waypoints, n.DeferredNavHeading, n.Approach, ac.ControllerFrequency})
			fmt.Fprintln(&b, cs, string(j))
		}
		return b.String()
	}
	fix := ""
	for _, wp := range a.Sim.Aircraft["PDT1453"].Nav.Waypoints {
		if av.IsNamedFix(wp.Fix) {
			fix = wp.Fix
		}
	}
	if fix == "" {
		t.Fatal("no fix on the route")
	}
	say := func(text string) (radio.Result, bool) {
		before := state()
		r, _, err := s.Say("p1", policy.RoleController, text, 0.95)
		if err != nil {
			r.Status = radio.Clarify
		}
		return r, state() != before
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			text := c.Text
			switch c.ID {
			case "C19": // CASEE is on no route here, and must then be refused; the case itself is tried with a fix that is
				if r, changed := say(text); r.Status == radio.OK || changed {
					t.Errorf("a fix that is not on the route: %+v", r)
				}
				text = strings.Replace(text, "CASEE", fix, 1)
			case "C02": // it has to be above that to descend to it
				alt := &a.Sim.Aircraft["UAL126"].Nav.FlightState.Altitude
				was := *alt
				*alt = 31000
				defer func() { *alt = was }()
			case "C21", "C27": // no longer on the frequency
				ac := a.Sim.Aircraft["UAL126"]
				was := ac.ControllerFrequency
				ac.ControllerFrequency = "PCT9X"
				defer func() { ac.ControllerFrequency = was }()
			}
			r := s.Interpret("p1", text, 0.95)
			switch c.Expected {
			case "clarify", "reject":
				heard := len(s.Radio)
				r, changed := say(text)
				if r.Status == radio.OK || changed {
					t.Errorf("%q was accepted: %+v", text, r)
				}
				for range 20 {
					s.Step() // and nothing follows later
				}
				for _, tr := range s.Radio[min(heard, len(s.Radio)):] {
					if tr.Speaker == radio.PilotReadback {
						t.Errorf("%q was read back: %s", text, tr.Text)
					}
				}
				return
			}
			var want []string
			w := c.Fields
			if w.Heading > 0 {
				want = append(want, fmt.Sprintf("%s%03d", map[string]string{"": "H", "left": "L", "right": "R"}[w.Turn], w.Heading))
			}
			if w.Altitude > 0 {
				want = append(want, fmt.Sprint(w.Altitude/100))
			}
			if w.Speed > 0 {
				want = append(want, fmt.Sprintf("S%d", w.Speed))
			}
			if w.Fix != "" {
				want = append(want, "D"+fix)
			}
			if r.Status != radio.OK || r.Callsign != w.Callsign || len(r.Orders) != 1 || r.Orders[0].Kind != order.Radar {
				t.Fatalf("%q: %+v", text, r)
			}
			got := strings.Fields(r.Orders[0].Text)
			for i := range want {
				if len(got) != len(want) || !strings.HasSuffix(got[i], want[i]) {
					t.Fatalf("%q: %v, want %v", text, got, want)
				}
			}
		})
	}
}
