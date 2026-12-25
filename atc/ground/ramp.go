package ground

import (
	"math"
	"slices"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// Aircraft on a ramp keep clear of each other as well. The ramps are drawn
// from public photographs' general layout and not from surveyed lead-in
// lines, so this is a plain model. The junctions that stands lead to are
// reserved: one aircraft at a time pushes onto one, turns onto a stand from
// it or goes through, except that two that go opposite ways pass each other
// right side to right side. Everybody else waits before it. Somebody who has
// been stuck behind an aircraft that is standing there is marshalled around
// it if there is room.
//
// That needs room between the junctions. Where stands are drawn in one row
// with a junction for each, as at Norfolk, aircraft on the ramp take no
// account of each other.

const (
	passing   = 60.0  // feet to the right of the centerline when passing
	aroundGap = 130.0 // to one side when marshalled around somebody
	sideways  = 6.0   // feet per second
	boxRoom   = 190.0 // past a junction before it is free again
	boxStop   = 150.0 // before a junction that somebody else has
	boxLook   = 350.0 // before a junction when an aircraft asks for it
	armRoom   = 110.0 // to the side of the other ways to a junction
	tightRoom = 60.0  // the same for one that queues behind
	leadRoom  = 120.0 // to the side of the way to or from a stand
	rampGap   = 170.0 // behind somebody on the ramp
	roomSide  = 100.0 // to a parked aircraft
	stuck     = 90 * time.Second
)

// onRamp reports whether an aircraft is on a ramp and not on its stand.
func (s *Surface) onRamp(a *Aircraft) bool {
	return !s.dense && !a.External && a.Phase != AtStand && !s.inMovementArea(a)
}

// spine reports whether the i-th leg of a path is between two places on a
// ramp, and not the way to a stand.
func (s *Surface) spine(path []string, i int) bool {
	if i < 0 || i+1 >= len(path) {
		return false
	}
	return s.F.EdgeBetween(path[i], path[i+1]).Kind == facility.EdgeRamp &&
		s.F.Node(path[i]).Kind != facility.KindParking && s.F.Node(path[i+1]).Kind != facility.KindParking
}

// center is where an aircraft would be on the line it follows.
func (s *Surface) center(a *Aircraft) facility.Point {
	n := a.next()
	if n == "" || a.External {
		return a.P
	}
	p, q := s.F.Node(a.Node()).P, s.F.Node(n).P
	return p.Lerp(q, a.Along/p.Dist(q))
}

// shifted moves the i-th place of a path to the right by how far the aircraft
// is off its line, on the parts between places on a ramp.
func (s *Surface) shifted(a *Aircraft, i int) facility.Point {
	p := s.F.Node(a.Path[i]).P
	if a.Aside == 0 {
		return p
	}
	var x, y float64
	for _, j := range []int{i - 1, i} {
		if s.spine(a.Path, j) {
			sin, cos := math.Sincos((s.F.Node(a.Path[j]).P.Bearing(s.F.Node(a.Path[j+1]).P) + 90) * math.Pi / 180)
			x, y = x+sin, y+cos
		}
	}
	if n := math.Hypot(x, y); n > 0.2 {
		p.X, p.Y = p.X+a.Aside*x/n, p.Y+a.Aside*y/n
	}
	return p
}

// opposed reports whether two aircraft are to use a part of the ramp in
// opposite directions. They pass each other.
func (s *Surface) opposed(a, o *Aircraft) bool {
	if o.Phase != Taxiing || a.Phase == Pushing {
		return false
	}
	// Those that are just past the end of it are still beside each other.
	from := func(a *Aircraft) int {
		if a.Along < rampGap && a.Leg > 0 {
			return a.Leg - 1
		}
		return a.Leg
	}
	for i := from(a); i+1 < len(a.Path); i++ {
		for j := from(o); s.spine(a.Path, i) && j+1 < len(o.Path); j++ {
			if o.Path[j] == a.Path[i+1] && o.Path[j+1] == a.Path[i] {
				return true
			}
		}
	}
	return false
}

// steer has an aircraft on a ramp move over for those it passes.
func (s *Surface) steer(a *Aircraft, dt float64) {
	want := 0.0
	if a.Phase == Taxiing && s.onRamp(a) {
		for _, c := range s.order {
			if o := s.aircraft[c]; o != a && s.onRamp(o) && a.P.Dist(o.P) < 1200 && s.opposed(a, o) {
				want = passing
			}
		}
		if o := s.aircraft[a.Around]; o != nil {
			if o.Phase == Taxiing && !s.passed(o, a) {
				a.Around, a.AroundSide = "", 0 // it goes on after all
			} else if s.pathDistance(a, s.center(o), 500, rampGap) >= 0 || a.P.Dist(o.P) < 160 {
				want = a.AroundSide
			} else {
				a.Around, a.AroundSide = "", 0
			}
		}
	}
	a.Aside += max(-sideways*dt, min(sideways*dt, want-a.Aside))
}

// passed reports whether an aircraft is being marshalled around o right now;
// then o stays where it is until that is over.
func (s *Surface) passed(o, a *Aircraft) bool {
	return a != o && a.Around == o.Callsign && a.P.Dist(o.P) < 2*rampGap
}

// clearance returns how close an aircraft comes to parked ones if it leaves
// its line by side feet on the next few hundred.
func (s *Surface) clearance(a *Aircraft, side float64) float64 {
	b := *a
	b.Aside = side
	least := math.Inf(1)
	for range 40 {
		s.place(&b)
		for _, c := range s.order {
			if o := s.aircraft[c]; o != a && !o.External && c != a.BlockedBy {
				least = min(least, b.P.Dist(o.P))
			}
		}
		if b.next() == "" {
			break
		}
		if b.Along += 15; b.Along >= s.F.EdgeBetween(b.Node(), b.next()).Length {
			b.Along = 0
			b.Leg++
		}
	}
	return least
}

// goAround has an aircraft that cannot go on marshalled around the one in its
// way, on the side where there is more room, if there is enough on one.
func (s *Surface) goAround(a *Aircraft) {
	o := s.aircraft[a.BlockedBy]
	if a.Around != "" || o == nil || o.Speed > 0 || o.Phase == Pushing || !s.onRamp(o) || s.Now.Sub(a.BlockedSince) < stuck {
		return
	}
	if s.Now.Sub(a.BlockedSince) >= 2*stuck && o.Along < boxRoom &&
		(o.Phase == Pushed || o.Blocked == "traffic" && s.Now.Sub(o.BlockedSince) >= stuck) {
		// On a small ramp with one way in, one that comes and one that goes
		// can wait for each other. Then the one that comes is led past.
		if i := slices.Index(a.Path, o.Node()); i > 0 && i-1 <= a.Leg && i >= a.Leg && i+1 < len(a.Path) && s.F.Node(a.Path[i+1]).Kind == facility.KindParking {
			a.Around, a.AroundSide = o.Callsign, passing
			s.notify("surface.marshalled_around", a, "around", o.Callsign, "node", a.Node())
			return
		}
	}
	if o.Phase == Taxiing || !s.onRamp(a) {
		return
	}
	left, right := s.clearance(a, -aroundGap), s.clearance(a, aroundGap)
	if slices.ContainsFunc(s.order, func(c string) bool { b := s.aircraft[c]; return b != a && s.onRamp(b) && s.opposed(a, b) }) {
		left = 0 // others come that way
	}
	side := aroundGap
	if left > right {
		side = -aroundGap
	}
	if max(left, right) < roomSide || !s.spine(a.Path, a.Leg) || !s.spine(a.Path, a.Leg+1) {
		return
	}
	a.Around, a.AroundSide = o.Callsign, side
	s.notify("surface.marshalled_around", a, "around", o.Callsign, "node", a.Node())
}

// isBox reports whether a place is a junction on a ramp that is reserved.
func (s *Surface) isBox(n string) bool {
	return !s.dense && isJunction(s.F, n)
}

func isJunction(f *facility.Facility, n string) bool {
	if f.Node(n).Kind == facility.KindParking {
		return false
	}
	return !slices.ContainsFunc(f.Arcs(n), func(a facility.Arc) bool { return a.Edge.Kind != facility.EdgeRamp })
}

// asks reports whether an aircraft has to have the i-th place of its path to
// itself: a junction on a ramp, or the place where several ways leave the
// ramps for a taxiway, if it comes by one of them. Two that waited there side
// by side for a gap would be in each other's way.
func (s *Surface) asks(a *Aircraft, i int) bool {
	n := a.Path[i]
	if s.dense || s.isBox(n) {
		return !s.dense
	}
	if i == 0 || s.F.Node(n).Kind == facility.KindParking || s.F.EdgeBetween(a.Path[i-1], n).Kind != facility.EdgeRamp {
		return false
	}
	ways := 0
	for _, arc := range s.F.Arcs(n) {
		if arc.Edge.Kind == facility.EdgeRamp && s.F.Node(arc.To).Kind != facility.KindParking {
			ways++
		}
	}
	return ways > 1
}

// isDense reports whether junctions on the ramps are too close to each other
// for aircraft to wait between them.
func isDense(f *facility.Facility) bool {
	for _, n := range f.Nodes {
		if isJunction(f, n.ID) && slices.ContainsFunc(f.Arcs(n.ID), func(a facility.Arc) bool { return isJunction(f, a.To) && a.Edge.Length < 250 }) {
			return true
		}
	}
	return false
}

// through reports whether an aircraft goes over a junction from one part of
// the ramp to another.
func (s *Surface) through(a *Aircraft, n string) bool {
	i := slices.Index(a.Path, n)
	return i > 0 && a.Phase == Taxiing && s.spine(a.Path, i-1) && s.spine(a.Path, i)
}

// standAt returns the stand that an aircraft goes to from a junction, or that
// it came from.
func (s *Surface) standAt(a *Aircraft, n string) string {
	i := slices.Index(a.Path, n)
	for _, j := range []int{i - 1, i + 1} {
		if i >= 0 && j >= 0 && j < len(a.Path) && s.F.Node(a.Path[j]).Kind == facility.KindParking {
			return a.Path[j]
		}
	}
	return ""
}

// lead returns how far a point is from the line between a stand and its
// junction.
func (s *Surface) lead(at facility.Point, stand, n string) float64 {
	least := math.Inf(1)
	p, q := s.F.Node(stand).P, s.F.Node(n).P
	for f := 0.0; f <= 1; f += 1.0 / 32 {
		least = min(least, at.Dist(p.Lerp(q, f)))
	}
	return least
}

// leads reports whether an aircraft is ahead of another on the same line.
func (s *Surface) leads(o, a *Aircraft) bool {
	return o.Phase == Taxiing && a.Phase == Taxiing && !o.External && !a.External && o.next() != "" &&
		o.Node() == a.Node() && o.next() == a.next() && o.Along > a.Along
}

// taken returns who keeps an aircraft from having a junction, or "".
func (s *Surface) taken(a *Aircraft, n string) string {
	stand := s.standAt(a, n)
	for _, c := range s.order {
		o := s.aircraft[c]
		if o == a || o.External || c == a.Around {
			continue
		}
		if s.leads(o, a) && slices.Contains(o.Path[o.Leg:], n) {
			return c // it is ahead
		}
		if slices.Contains(o.Boxes, n) && !(s.through(a, n) && s.through(o, n) && s.opposed(a, o)) {
			return c
		}
		if stand != "" && s.onRamp(o) && !(o.Phase == Pushing && o.Along == 0) {
			room := leadRoom
			if s.leads(a, o) {
				room = tightRoom // it cannot get out of the way before a has gone
			}
			if min(s.lead(s.center(o), stand, n), s.lead(o.P, stand, n)) < room {
				return c
			}
		}
	}
	return ""
}

// reserve has an aircraft give up the junctions it has left, and ask for
// those just ahead.
func (s *Surface) reserve(a *Aircraft) {
	a.Boxes = slices.DeleteFunc(a.Boxes, func(n string) bool {
		if a.Phase == AtStand {
			return true
		}
		i := slices.Index(a.Path, n)
		if i > a.Leg && slices.ContainsFunc(s.order, func(c string) bool {
			o := s.aircraft[c]
			return s.leads(o, a) && slices.Contains(o.Path[o.Leg+1:], n)
		}) {
			return true // somebody got in front
		}
		if i > a.Leg || i == a.Leg && a.next() != "" && s.F.Node(a.next()).Kind == facility.KindParking {
			return false
		}
		room := boxRoom
		if i >= 0 && i == a.Leg && a.next() != "" {
			room = max(room, s.arm(n, a.next()))
		}
		return s.center(a).Dist(s.F.Node(n).P) > room
	})
	d := -a.Along
	for i := a.Leg; i < len(a.Path) && (d < boxLook || a.Phase == Pushing); i++ {
		if n := a.Path[i]; s.asks(a, i) && !slices.Contains(a.Boxes, n) && (d >= 0 || -d < boxRoom) {
			if s.taken(a, n) != "" {
				return
			}
			a.Boxes = append(a.Boxes, n)
		}
		if i+1 < len(a.Path) {
			d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
		}
	}
}

// arm returns how far from a junction an aircraft on the way to or from
// another place is clear of the other ways that meet there.
func (s *Surface) arm(n, other string) float64 {
	p, q := s.F.Node(n).P, s.F.Node(other).P
	stop, far := boxStop, min(400, p.Dist(q)*0.8)
	for _, arc := range s.F.Arcs(n) {
		if arc.To == other || s.F.Node(arc.To).Kind == facility.KindParking {
			continue
		}
		for stop < far && s.lead(p.Lerp(q, stop/p.Dist(q)), arc.To, n) < armRoom {
			stop += 10
		}
	}
	return min(stop, max(far, 60))
}

// boxAhead returns how far an aircraft can go before a junction it does not
// have, and who has it.
func (s *Surface) boxAhead(a *Aircraft) (float64, string) {
	d := -a.Along
	for i := a.Leg; i+1 < len(a.Path) && d < 700; i++ {
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
		if n := a.Path[i+1]; s.asks(a, i+1) && !slices.Contains(a.Boxes, n) {
			if who := s.taken(a, n); who != "" {
				// Not in the way of one that turns onto a stand or backs off it.
				stop := s.arm(n, a.Path[i])
				if st := s.standAt(s.aircraft[who], n); st != "" {
					p, q := s.F.Node(n).P, s.F.Node(a.Path[i]).P
					for far := min(400, p.Dist(q)-100); stop < far && s.lead(p.Lerp(q, stop/p.Dist(q)), st, n) < leadRoom; {
						stop += 10
					}
				}
				if slices.ContainsFunc(s.order, func(c string) bool {
					o := s.aircraft[c]
					return o != a && o.Around != "" && slices.Contains(o.Path, n)
				}) {
					stop += aroundGap // it needs more room
				}
				return max(0, d-stop), who
			}
		}
	}
	return math.Inf(1), ""
}
