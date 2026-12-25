package engine

import (
	"fmt"
	"math"
	"slices"

	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
)

// feetPerMile is feet in a nautical mile.
const feetPerMile = 6076.12

// separation notes when two aircraft that the facility's radar controller
// has come closer than they may. Pairs of which the tower has one are the
// tower's to keep apart by looking.
func (s *Session) separation() {
	if s.radarPosition() == "" {
		return
	}
	var ts []Target
	var at []facility.Point
	for _, t := range s.Air.Targets() {
		if t.Airborne && t.Ours && !t.VFR && !t.OnTower {
			ts, at = append(ts, t), append(at, s.F.Project(t.Lat, t.Lon))
		}
	}
	miles := s.F.Separation()
	close := map[string]bool{}
	for i, a := range ts {
		for j := range i {
			b := ts[j]
			if math.Abs(a.Altitude-b.Altitude) >= 900 { // 1,000 with the tolerance of the readout
				continue
			}
			d := at[i].Dist(at[j]) / feetPerMile
			if d >= miles || diverging(a, b, at[i], at[j], s.F.MagVarWest) || d >= 1 && s.successive(a, b, at[i], at[j]) {
				continue
			}
			key := b.Callsign + "/" + a.Callsign
			close[key] = true
			if s.close[key] {
				continue
			}
			sev := policy.Minor
			if d < miles*5/6 && math.Abs(a.Altitude-b.Altitude) < 700 {
				sev = policy.Major
			}
			pos := s.radarOf(a.Callsign)
			s.find(policy.Finding{Rule: "radar-separation", Severity: sev,
				Text: fmt.Sprintf("%s and %s came within %.1f miles and %.0f feet", b.Callsign, a.Callsign, d, math.Abs(a.Altitude-b.Altitude))},
				s.Board.Staff(pos), pos, a.Callsign, 0)
		}
	}
	s.close = close
}

// successive says whether two aircraft have just left the same runway one
// after the other on courses at least 15 degrees apart. A mile is enough for
// them, unless there is wake turbulence to keep away from (5-8-3 a). "Just
// left" is within 2 miles of the runway for the second, which is the farthest
// that a turn counts as made immediately after departure.
func (s *Session) successive(a, b Target, p, q facility.Point) bool {
	f, g := s.flights[a.Callsign], s.flights[b.Callsign]
	if f == nil || g == nil || !f.Departure || !g.Departure || f.Off.IsZero() || g.Off.IsZero() || f.Runway == "" || f.Runway != g.Runway {
		return false
	}
	if f.Off.After(g.Off) {
		f, g, q = g, f, p
	}
	r, end := s.F.Runway(g.Runway)
	return r != nil && end >= 0 && math.Abs(math.Mod(a.Heading-b.Heading+540, 360)-180) >= 15 &&
		q.Dist(s.F.Node(r.Ends[1-end].Node).P) <= 2*feetPerMile &&
		policy.WakeIntervalAt(s.Now(), f.CWT, g.CWT) == 0
}

// diverging says whether two aircraft are getting farther apart on courses
// at least 15 degrees apart, which is separation enough.
func diverging(a, b Target, p, q facility.Point, magVarWest float64) bool {
	turn := math.Abs(math.Mod(a.Heading-b.Heading+540, 360) - 180)
	if turn < 15 {
		return false
	}
	v := func(t Target) (float64, float64) {
		h := (t.Heading - magVarWest) * math.Pi / 180
		return t.Speed * math.Sin(h), t.Speed * math.Cos(h)
	}
	ax, ay := v(a)
	bx, by := v(b)
	return (p.X-q.X)*(ax-bx)+(p.Y-q.Y)*(ay-by) > 0
}

// landingOrder gives a flow's arrival runways, the one most into the wind
// first unless there is little in it.
func (s *Session) landingOrder(runways []string, w Weather) []string {
	wind := func(id string) float64 {
		r, end := s.F.Runway(id)
		return math.Round(headwind(r.Ends[end].TrueHdg, w) / 5)
	}
	out := slices.Clone(runways)
	slices.SortStableFunc(out, func(a, b string) int { return int(wind(b) - wind(a)) })
	return out
}
