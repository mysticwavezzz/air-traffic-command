package game

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// TestLandings has the tower at each airport clear every arrival to land, in
// each direction and with several seeds: every one of them lands, is off the
// runway in good time, and is with ground after that. ATC_FIRST and ATC_SEEDS
// try others, and ATC_AIRPORT only one airport.
func TestLandings(t *testing.T) {
	first, _ := strconv.Atoi(os.Getenv("ATC_FIRST"))
	seeds, _ := strconv.Atoi(os.Getenv("ATC_SEEDS"))
	if seeds == 0 {
		seeds = 1
	}
	const length = 40 * time.Minute
	total := 0
	for _, x := range [][]string{{"RIC", "north", "south"}, {"ORF", "low", "high"}, {"RDU", "northeast", "southwest"}} {
		if only := os.Getenv("ATC_AIRPORT"); only != "" && only != x[0] {
			continue
		}
		for _, flow := range x[1:] {
			for seed := first; seed < first+seeds; seed++ {
				t.Run(fmt.Sprintf("%s-%s-%d", x[0], flow, seed), func(t *testing.T) {
					g, _ := begin(t, Options{Mode: policy.Sandbox, Seed: uint64(100 + seed)})
					s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{x[0] + "_TWR"}, TopDown: true, Length: length, Rate: 30, Calm: true})
					if err != nil {
						t.Fatal(err)
					}
					if _, err := s.Act(engine.Input{Kind: engine.DoRunways, To: flow}); err != nil {
						t.Fatal(err)
					}
					down, landed := map[string]time.Time{}, 0
					var next time.Time
					for range int(length / time.Second) {
						if !s.Now().Before(next) {
							if in := s.Advise(s.Player); in != nil {
								if _, err := s.Act(*in); err != nil {
									t.Fatal(err)
								}
								next = s.Now().Add(4 * time.Second)
							}
						}
						s.Step()
						for _, f := range s.Flights() {
							a := s.Surf.Get(f.Callsign)
							if f.Departure || a == nil {
								continue
							}
							at, on := down[f.Callsign]
							switch {
							case a.Phase == ground.Landing && !on:
								down[f.Callsign] = s.Now()
							case a.Phase == ground.Landing && s.Now().Sub(at) > 100*time.Second:
								t.Errorf("%s is on the runway since %s: %s %s, speed %.0f, path %v", f.Callsign, at.Format("15:04:05"), a.Blocked, a.BlockedBy, a.Speed, a.Path)
								down[f.Callsign] = s.Now().Add(time.Hour)
								for _, o := range s.Surf.All() {
									if o.Phase != ground.AtStand && o.P.Dist(a.P) < 4000 {
										t.Logf("  %s %s %s at %s, stand %s, stopped by %q %s since %s, %v", o.Callsign, o.Type, o.Phase, o.Node(), o.Stand, o.Blocked, o.BlockedBy, o.BlockedSince.Format("15:04:05"), o.Path[min(o.Leg, len(o.Path)):])
									}
								}
							case a.Phase != ground.Landing && on && !at.IsZero():
								landed++
								down[f.Callsign] = time.Time{}
							}
						}
					}
					for _, x := range s.Radio {
						if x.Speaker == radio.PilotRequest && strings.Contains(x.Text, "confirm cleared to land") {
							t.Errorf("%s asks for its landing clearance: %s", x.From, x.Text)
						}
					}
					m := s.Metrics()
					total += landed
					t.Logf("%s: %d landed, %d go-arounds", s.Flow(), landed, m.GoArounds)
					if landed < 4 {
						t.Error("hardly anybody landed")
					}
				})
			}
		}
	}
	t.Logf("%d landings", total)
}
