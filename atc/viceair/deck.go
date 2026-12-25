package viceair

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"strings"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/pilot"
)

// Deck reads an aircraft's flight deck from the simulation that flies it.
func (a *Air) Deck(callsign string) (pilot.Deck, bool) {
	ac := a.Sim.Aircraft[av.ADSBCallsign(callsign)]
	if ac == nil || !ac.IsAirborne() {
		return pilot.Deck{}, false
	}
	n := &ac.Nav
	d := pilot.Deck{Altitude: int(ac.Altitude()), Heading: int(ac.Heading()+359.5)%360 + 1, Speed: int(ac.IAS()),
		VerticalSpeed: int(round(float64(n.FlightState.AltitudeRate), 100)), Lateral: "LNAV", Vertical: "ALT"}
	if x := n.Altitude.Assigned; x != nil {
		d.AssignedAltitude = int(*x)
	}
	if h, ok := n.AssignedHeading(); ok {
		d.AssignedHeading, d.Lateral = int(h), "HDG"
	}
	if n.Heading.Hold != nil {
		d.Lateral = "HOLD"
	}
	if s := n.Speed.Assigned; s != nil {
		d.AssignedSpeed = int(s.IAS(ac.Altitude()).Speed().Value)
	}
	for _, wp := range n.Waypoints {
		if av.IsNamedFix(wp.Fix) && len(d.Route) < 8 {
			d.Route = append(d.Route, wp.Fix)
		}
	}
	switch {
	case d.VerticalSpeed > 200:
		d.Vertical = "CLIMB"
	case d.VerticalSpeed < -200:
		d.Vertical = "DESCENT"
	}
	if ap := n.Approach.Assigned; ap != nil {
		d.Runway, d.Approach, d.Cleared = string(ap.Runway.Base()), ap.FullName, n.Approach.Cleared
		if d.Cleared && n.Approach.PassedApproachFix {
			d.Lateral, d.Vertical = "LOC", "GLIDEPATH"
		}
	}
	return d, true
}

// Limits gives what an aircraft can do.
func (a *Air) Limits(typ string) pilot.Limits {
	return pilot.LimitsOf(typ, int(db.DB.AircraftPerformance[typ].Speed.Landing))
}

var convective = regexp.MustCompile(`(^|\s)(\+|VC)?TS[A-Z]*(\s|$)|\d{3}(CB|TCU)`)

// Storms gives the thunderstorm cells around the airport. VICE comes without
// recorded radar images, so where the cells are is made up; whether there are
// any follows from the recorded weather report.
func (a *Air) Storms() []engine.Storm {
	if a.cfg.Calm {
		return nil
	}
	m, ok := a.Sim.StationMETAR(a.airport)
	if !ok || !convective.MatchString(m.Observation()) {
		return nil
	}
	return cells(a.Now().Unix(), a.cfg.Seed, float64(a.ap.Location[1]), float64(a.ap.Location[0]))
}

// cells places storms for a time. Each lives for an hour and a half and
// drifts to the northeast.
func cells(now int64, seed uint64, lat, lon float64) []engine.Storm {
	const life, start = 5400, 1800
	var out []engine.Storm
	for n := now/start - life/start + 1; n <= now/start; n++ {
		h := fnv.New64a()
		fmt.Fprint(h, seed, n)
		r := h.Sum64()
		pick := func(lo, hi float64) float64 {
			r = r*6364136223846793005 + 1442695040888963407
			return lo + (hi-lo)*float64(r>>40)/float64(1<<24)
		}
		age := float64(now-n*start) / life
		brg, dist := pick(0, 2*math.Pi), pick(10, 34)
		x, y := dist*math.Sin(brg), dist*math.Cos(brg)
		drift := (age - 0.5) * life / 3600 * pick(12, 26)
		x, y = x+drift*0.77, y+drift*0.64
		if rad := pick(2.5, 5) * math.Sin(math.Pi*age); rad > 1 && math.Hypot(x, y) > rad+5 {
			out = append(out, engine.Storm{ID: fmt.Sprintf("W%d", n%1000), Lat: lat + y/60, Lon: lon + x/60/math.Cos(lat*math.Pi/180),
				Radius: rad, Synthetic: true})
		}
	}
	return out
}

// Check says whether an aircraft could be given commands without coming too
// close to anybody in the next minutes.
func (a *Air) Check(callsign, commands string) bool {
	if a.Sim.Aircraft[av.ADSBCallsign(callsign)] == nil {
		return false
	}
	first, _ := a.radar.tried(a.radar.paths(), callsign, strings.Fields(commands)...)
	return first > ahead
}

// Deviate turns an aircraft around weather. The AI controller leaves the
// heading alone for a while, unless somebody is in the way.
func (a *Air) Deviate(callsign string, heading int) (string, error) {
	s, err := a.Radar(callsign, fmt.Sprintf("H%03d", heading))
	if v := a.radar.known[callsign]; v != nil && err == nil {
		v.keep = a.Now().Add(90e9)
	}
	return s, err
}

// Prioritize has the AI controller land an aircraft first.
func (a *Air) Prioritize(callsign string) {
	if v := a.radar.known[callsign]; v != nil && !v.first {
		v.first, v.again = true, true
	}
}

// Space sets how far apart the arrivals are to land.
func (a *Air) Space(miles float64) { a.radar.space = miles }
