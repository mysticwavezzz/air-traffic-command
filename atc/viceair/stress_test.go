package viceair

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	av "github.com/mmp/vice/aviation"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/policy"
)

// TestStress is run by hand: ATC_STRESS=20 go test -run Stress.
func TestStress(t *testing.T) {
	var days, rate int
	if fmt.Sscan(os.Getenv("ATC_STRESS"), &days); days == 0 {
		t.Skip("set ATC_STRESS to a number of days")
	}
	if fmt.Sscan(os.Getenv("ATC_RATE"), &rate); rate == 0 {
		rate = 14
	}
	for d := range days {
		if o := os.Getenv("ATC_ONLY"); o != "" && o != fmt.Sprint(d) {
			continue
		}
		var part int
		if fmt.Sscan(os.Getenv("ATC_PART"), &part); part > 0 && d%4 != part-1 {
			continue
		}
		cfg := Richmond(time.Date(2025, 11, 1+d, 8+d%14, 0, 0, 0, time.UTC), uint64(d))
		a, err := Open(cfg, steady(cfg, rate, 1.6))
		if err != nil {
			t.Fatal(err)
		}
		s, err := engine.New(engine.Config{Facility: kric(t), Air: a, Seed: uint64(d), Mode: policy.Virtual})
		if err != nil {
			t.Fatal(err)
		}
		seen := uint64(0)
		trace := os.Getenv("ATC_TRACE")
		for range 2 * 3600 {
			s.Step()
			if trace != "" {
				for _, e := range s.Log.Since(seen) {
					if strings.Contains(fmt.Sprint(e.Entity, e.Data), trace) {
						fmt.Println(e.Time.Format("15:04:05"), e.Type, e.Actor, e.Entity, e.Data)
					}
					seen = e.Seq
				}
				if v := a.radar.known[trace]; v != nil && s.Now().Second()%30 == 0 {
					ac := a.Sim.Aircraft[av.ADSBCallsign(trace)]
					x, y := a.radar.place(a.radar.finals[a.radar.land], ac.Position())
					fmt.Printf("   %s x %.1f y %.1f alt %.0f gs %.0f hdg %.0f want %s stack %d direct %v cleared %v %v\n", s.Now().Format("15:04:05"), x, y,
						ac.Altitude(), ac.GS(), ac.Heading(), v.want.Round(time.Second), v.stack, v.direct, v.cleared, a.radar.order)
				}
			}
		}
		m := s.Metrics()
		w := a.Weather()
		fmt.Printf("day %d %s wind %03d@%d: dep %d arr %d ga %d findings %d waiting %d\n", d, s.Flow(), w.WindDir, w.WindKnots, m.Departures, m.Arrivals, m.GoArounds, len(s.Findings), len(a.radar.known))
		n := map[string]int{}
		for _, e := range s.Log.Since(0) {
			switch e.Type {
			case "center.flow":
				for _, w := range []string{"held", "released", "later"} {
					if strings.Contains(e.Data["what"], w) {
						n["center: "+w]++
					}
				}
			case "pilot.request":
				n["asks "+e.Data["need"]]++
			case "pilot.answered":
				n["told "+e.Data["answer"]]++
			case "pilot.decision", "deviation.observed", "deviation.notified":
				n[e.Type]++
			case "flight.go_around":
				n["go around: "+e.Data["reason"]]++
			}
		}
		fmt.Printf("   %v, %d storms\n", n, len(a.Storms()))
		for _, fd := range s.Findings {
			fmt.Printf("   %s %s %s %s: %s\n", fd.At.Format("15:04:05"), fd.Severity, fd.Rule, fd.Callsign, fd.Text)
		}
		if rate <= 14 { // what the airport can take
			if m.Arrivals < 18 || m.Departures < 15 {
				t.Errorf("day %d: only %d arrivals and %d departures; somebody is stuck", d, m.Arrivals, m.Departures)
			}
			for _, fd := range s.Findings {
				if fd.Severity >= policy.Major {
					t.Errorf("day %d: %s", d, fd.Text)
				}
			}
		}
	}
}
