package ground

import (
	"math"
	"slices"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// The distances that aircraft keep on taxiways are between their middles, and
// generous. Where two have stopped for each other a crew looks at the wingtips
// instead: if the whole aircraft goes by with room to spare, it goes, slowly.
const (
	lookLonger  = 40 * time.Second // that they stand before a crew does that
	creepFor    = 3 * time.Minute
	wingRoom    = 15.0 // feet between any parts of the two
	halfBody    = 7.0  // half the width of a fuselage
	creepLook   = 500.0
	creepSpeed  = 6 * knot
	creepStride = 8.0
	nearFor     = 45 * time.Second // that one waits for the other one's wing to be gone
)

// outline is an aircraft from above: its fuselage and its wings.
func outline(typ string, at facility.Point, heading float64) [2][2]facility.Point {
	c := classOf(typ)
	return [2][2]facility.Point{
		{at.Toward(heading, c.length/2), at.Toward(heading+180, c.length/2)},
		{at.Toward(heading+90, c.span/2), at.Toward(heading-90, c.span/2)},
	}
}

// apart returns how many feet are between two aircraft at their closest.
func apart(a, b [2][2]facility.Point) float64 {
	least := math.Inf(1)
	for i, p := range a {
		for j, q := range b {
			d := between(p, q)
			if i == 0 {
				d -= halfBody
			}
			if j == 0 {
				d -= halfBody
			}
			least = min(least, d)
		}
	}
	return max(0, least)
}

// between is the distance between two straight lines.
func between(p, q [2]facility.Point) float64 {
	cross := func(a, b, c facility.Point) float64 { return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X) }
	if cross(p[0], p[1], q[0])*cross(p[0], p[1], q[1]) < 0 && cross(q[0], q[1], p[0])*cross(q[0], q[1], p[1]) < 0 {
		return 0
	}
	off := func(a, b, c facility.Point) float64 {
		dx, dy := b.X-a.X, b.Y-a.Y
		t := 0.
		if n := dx*dx + dy*dy; n > 0 {
			t = max(0, min(1, ((c.X-a.X)*dx+(c.Y-a.Y)*dy)/n))
		}
		return c.Dist(a.Lerp(b, t))
	}
	return min(off(p[0], p[1], q[0]), off(p[0], p[1], q[1]), off(q[0], q[1], p[0]), off(q[0], q[1], p[1]))
}

// clearFor returns how far an aircraft can roll on along its way, up to most
// feet, with room between it and another one that stays where it is. Being
// close already does not matter as long as it gets no closer.
func (s *Surface) clearFor(a, o *Aircraft, most float64) float64 {
	return s.roomFor(a, o, most, wingRoom)
}

func (s *Surface) roomFor(a, o *Aircraft, most, room float64) float64 {
	line := s.line(a)
	if len(line) < 2 {
		return most
	}
	there := outline(o.Type, o.P, o.Heading)
	last, from := apart(outline(a.Type, a.P, a.Heading), there), a.P.Dist(o.P)
	for d := creepStride; d <= most; d += creepStride {
		lag := a.Lag - d
		p := s.curve(a, line, lag)
		now, far := apart(outline(a.Type, p, s.pointing(a, line, lag)), there), p.Dist(o.P)
		if now < room && now < last-.1 || now < 1 && far < from {
			return d - creepStride
		}
		last, from = now, far
	}
	return most
}

// creep lets one of those that wait for each other go past the one it waits
// for, if there is room. It reports whether one does. If that has been tried a
// short while ago, it is left to the tug.
func (s *Surface) creep(all []*Aircraft) bool {
	if slices.ContainsFunc(all, func(a *Aircraft) bool { return a.Past != "" }) {
		return true
	}
	for _, a := range all {
		o := s.aircraft[a.BlockedBy]
		if a.Phase != Taxiing || a.Held || o == nil || o.Speed > 0 || s.onRamp(a) || s.onRamp(o) || !a.PastSince.IsZero() && s.Now.Sub(a.PastSince) < 4*creepFor || s.clearFor(a, o, creepLook) < creepLook {
			continue
		}
		a.Past, a.PastSince = o.Callsign, s.Now
		if a.Yield == o.Callsign {
			a.Yield = ""
		}
		s.notify("surface.creeps_past", a, "for", o.Callsign, "node", a.Node())
		return true
	}
	return false
}

// creeping keeps up who is going past whom.
func (s *Surface) creeping(a *Aircraft) {
	if a.Past == "" {
		return
	}
	o := s.aircraft[a.Past]
	if o == nil || o.Phase == AtStand || s.Now.Sub(a.PastSince) > creepFor || a.Phase != Taxiing ||
		a.P.Dist(o.P) > followGap+50 && !s.ahead(a, o.P) {
		a.Past = ""
	}
}

// Touching lists the aircraft of which some part is over a part of another one.
// Those at their stands are left out: how close stands are is not up to them.
func (s *Surface) Touching() (pairs [][2]string) {
	for i, c := range s.order {
		a := s.aircraft[c]
		if a.Phase == AtStand {
			continue
		}
		for _, d := range s.order[i+1:] {
			o := s.aircraft[d]
			if o.Phase != AtStand && a.P.Dist(o.P) < 300 && apart(outline(a.Type, a.P, a.Heading), outline(o.Type, o.P, o.Heading)) == 0 {
				pairs = append(pairs, [2]string{c, d})
			}
		}
	}
	return pairs
}

// bodies returns how far a taxiing aircraft can go before a part of it touches
// another one, whatever way that one is on.
func (s *Surface) bodies(a *Aircraft) (float64, string) {
	const look = 96.0
	best, who := math.Inf(1), ""
	for _, c := range s.order {
		o := s.aircraft[c]
		if o == a || o.External || o.Phase == AtStand || a.P.Dist(o.P) > 330 || s.onRamp(a) && s.onRamp(o) && o.Phase == Taxiing {
			continue
		}
		if d := s.roomFor(a, o, look, 4); d < look && d < best {
			best, who = d, c
		}
	}
	if who != a.Near {
		if o := s.aircraft[a.Near]; who == "" && o != nil && a.P.Dist(o.P) < 330 {
			return best, who
		}
		a.Near, a.NearSince = who, s.Now
	}
	if w := s.Now.Sub(a.NearSince); who != "" && w > nearFor && (w > 6*nearFor || s.circle(a, nearFor)) {
		return math.Inf(1), "" // the other one does not get away: the rules for the lines have it go on
	}
	return best, who
}
