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
// with a junction for each, as cmd/atcimport -sketch does, aircraft on the ramp take no
// account of each other.

const (
	passing   = 60.0             // feet to the right of the centerline when passing
	aroundGap = 130.0            // to one side when marshalled around somebody
	sideways  = 6.0              // feet per second
	boxRoom   = 190.0            // past a junction before it is free again
	boxStop   = 150.0            // before a junction that somebody else has
	boxLook   = 350.0            // before a junction when an aircraft asks for it
	armRoom   = 110.0            // to the side of the other ways to a junction
	tightRoom = 60.0             // the same for one that queues behind
	leadRoom  = 120.0            // to the side of the way to or from a stand
	rampGap   = 170.0            // behind somebody on the ramp
	roomSide  = 100.0            // to a parked aircraft
	noWay     = 20 * time.Second // that somebody who is led around stands still
	stuck     = 90 * time.Second
	tangled   = 4 * time.Minute // several that wait for each other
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
	return s.F.On(a.Node(), n, a.Along)
}

// beside returns which way is right of the line at the i-th place of a path,
// if a part between places on a ramp ends or begins there.
func (s *Surface) beside(a *Aircraft, i int) (x, y float64) {
	add := func(j int, end float64) {
		if s.spine(a.Path, j) {
			sin, cos := math.Sincos((s.F.HeadingOn(a.Path[j], a.Path[j+1], end) + 90) * math.Pi / 180)
			x, y = x+sin, y+cos
		}
	}
	if !isJunction(s.F, a.Path[i]) {
		return 0, 0 // on a taxiway they are in the middle of it
	}
	add(i-1, math.Inf(1))
	add(i, 0)
	if n := math.Hypot(x, y); n > 0.2 {
		return x / n, y / n
	}
	return 0, 0
}

// offLine is how far an aircraft that moves over on a ramp is from the line
// it follows. Between one part of the way and the next it changes gradually.
func (s *Surface) offLine(a *Aircraft) (x, y float64) {
	if a.Aside == 0 {
		return 0, 0
	}
	n := a.next()
	length := s.F.EdgeBetween(a.Node(), n).Length
	x0, y0 := s.beside(a, a.Leg)
	x1, y1 := s.beside(a, a.Leg+1)
	if !s.spine(a.Path, a.Leg) {
		t := a.Along / length
		return a.Aside * (x0 + (x1-x0)*t), a.Aside * (y0 + (y1-y0)*t)
	}
	y, x = math.Sincos((90 - (s.F.HeadingOn(a.Node(), n, a.Along) + 90)) * math.Pi / 180)
	const blend = 100.0
	if t := a.Along / min(blend, length/2); t < 1 {
		x, y = x0+(x-x0)*t, y0+(y-y0)*t
	} else if t := (length - a.Along) / min(blend, length/2); t < 1 {
		x, y = x1+(x-x1)*t, y1+(y-y1)*t
	}
	return a.Aside * x, a.Aside * y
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
				return s.passable(a, o, a.Path[i], a.Path[i+1])
			}
		}
	}
	return false
}

// heldFor reports whether an aircraft stands in a line behind somebody who
// waits for a.
func (s *Surface) heldFor(o, a *Aircraft) bool {
	for range len(s.order) {
		by := s.aircraft[o.BlockedBy]
		if o.Speed > 0 || o.Blocked != "traffic" || by == nil {
			return false
		}
		if by == a {
			return true
		}
		if !s.leads(by, o) {
			return false
		}
		o = by
	}
	return false
}

// merging is how far before the place that is m feet ahead an aircraft that
// leaves a ramp there comes within a wing's reach of the taxiway, or 0 if that
// is not a way out of a ramp. Some run next to the taxiway for a while.
func (s *Surface) merging(a *Aircraft, m float64) float64 {
	i := a.Leg
	d := s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length - a.Along
	for d < m-.5 && i+2 < len(a.Path) {
		i++
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
	}
	return s.closeBy(a.Path[i], a.Path[i+1], a.Type)
}

func (s *Surface) closeBy(n, m, typ string) float64 {
	e := s.F.EdgeBetween(n, m)
	if e.Kind != facility.EdgeRamp || !s.movement(m) {
		return 0
	}
	type key struct {
		n, m string
		span float64
	}
	return s.F.Memo(key{n, m, classOf(typ).span}, func() any {
		room := classOf(typ).span/2 + 60 + 15
		for back := 40.0; back < min(700, e.Length-40); back += 20 {
			if s.toTaxiway(s.F.On(n, m, e.Length-back)) > room {
				return back + classOf(typ).length/2
			}
		}
		return max(0, min(700, e.Length-40))
	}).(float64)
}

// movement reports whether a place is on a taxiway.
func (s *Surface) movement(n string) bool {
	return slices.ContainsFunc(s.F.Arcs(n), func(a facility.Arc) bool { return a.Edge.Kind == facility.EdgeTaxiway })
}

// alongside reports whether an aircraft on a taxiway is within a wing's reach of
// a way out of the ramp.
func (s *Surface) alongside(o *Aircraft, n, m, typ string) bool {
	room := (classOf(o.Type).span+classOf(typ).span)/2 + 15
	length := s.F.EdgeBetween(n, m).Length
	for d := max(0, length-600); d < length; d += 40 {
		if s.F.On(n, m, d).Dist(o.P) < room {
			return true
		}
	}
	return false
}

// comesBy reports whether an aircraft on a ramp is going to go by a place.
func (s *Surface) comesBy(a *Aircraft, who, n string) bool {
	o := s.aircraft[who]
	if o == nil || !s.onRamp(o) {
		return false
	}
	way := o.Out
	if o.Phase == Taxiing {
		way = o.Path[o.Leg+1:]
	}
	return slices.Contains(way, n)
}

// Narrow reports whether two aircraft cannot pass each other between two places
// on a ramp.
func (s *Surface) Narrow(n, m, one, other string) bool {
	return !s.passable(&Aircraft{Type: one}, &Aircraft{Type: other}, n, m)
}

// shortLane is how long a part of a ramp is, in feet, that two cannot pass
// each other on.
const shortLane = 600

// passable reports whether two aircraft can pass each other on the part of a
// ramp between n and m, which a uses from n and o from m.
func (s *Surface) passable(a, o *Aircraft, n, m string) bool {
	if s.F.EdgeBetween(n, m).Length < shortLane {
		return false // too short to get over to the side in and back
	}
	need := (classOf(a.Type).span+classOf(o.Type).span)/2 + 8
	return s.laneRoom(n, m, a.Type)+s.laneRoom(m, n, o.Type) >= need
}

// laneRoom returns how far to the right of the line from one place on a ramp
// to the next an aircraft can be and stay clear of taxiways beside it, of the
// stands and of the buildings.
func (s *Surface) laneRoom(n, m, typ string) float64 {
	c := classOf(typ)
	type lane struct {
		n, m string
		span float64
	}
	return s.F.Memo(lane{n, m, c.span}, func() any {
		length := s.F.EdgeBetween(n, m).Length
		ends := min(150, length/3)
		stands := s.F.Parking()
		for most := 130.0; most > 0; most -= 10 {
			ok := true
			for d := ends; ok && d <= length-ends; d += 40 {
				on := s.F.On(n, m, d)
				p := on.Toward(s.F.HeadingOn(n, m, d)+90, most)
				away := s.toTaxiway(p)
				ok = (away >= c.span/2+roomSide || away >= s.toTaxiway(on)-1) && !s.F.Built(p, c.span/2+15) &&
					!slices.ContainsFunc(stands, func(st *facility.Node) bool { return st.P.Dist(p) < c.span/2+75 })
			}
			if ok {
				return most
			}
		}
		return 0.0
	}).(float64)
}

// steer has an aircraft on a ramp move over for those it passes.
func (s *Surface) steer(a *Aircraft, dt float64) {
	want := 0.0
	if a.Phase == Taxiing && s.onRamp(a) {
		for _, c := range s.order {
			if o := s.aircraft[c]; o != a && s.onRamp(o) && a.P.Dist(o.P) < 1200 && s.opposed(a, o) {
				if o.Yield == a.Callsign && (o.Back > 0 || o.Speed == 0 && s.pathDistance(a, o.P, 1500, followGap) < 0) {
					continue // a tug takes that one out of its way
				}
				// Half of the room that both need each, but one that stands
				// does not move over any more.
				need := (classOf(a.Type).span+classOf(o.Type).span)/2 + 8
				theirs := s.sideRoom(o)
				if o.Speed < 3 {
					theirs = max(0, o.Aside)
				}
				want = max(want, min(max(need/2, need-theirs), s.sideRoom(a)))
			}
		}
		if o := s.aircraft[a.Around]; o != nil {
			if o.Around == a.Callsign && o.Callsign < a.Callsign || o.Phase == Taxiing && o.Speed > 0 && !s.passed(o, a) {
				a.Around, a.AroundSide = "", 0 // it goes on after all
			} else if a.Speed == 0 && (a.BlockedBy == a.Around || s.circle(a, 0)) && s.Now.Sub(a.BlockedSince) > noWay && s.Now.Sub(a.AroundSince) > noWay {
				// There is no getting past it from here, so it is not kept
				// waiting for this one any longer.
				a.Around, a.AroundSide, a.AroundSince = "", 0, s.Now
			} else if s.pathDistance(a, s.center(o), 500, rampGap) >= 0 || a.P.Dist(o.P) < 160 {
				want = a.AroundSide
			} else {
				a.Around, a.AroundSide = "", 0
			}
		}
	}
	// It moves over as it rolls, and not where it stands.
	most := min(sideways, .5*a.Speed) * dt
	a.Aside += max(-most, min(most, want-a.Aside))
}

// sideRoom is laneRoom for the part of a ramp that an aircraft is on or comes
// to next.
func (s *Surface) sideRoom(a *Aircraft) float64 {
	for i := a.Leg; i+1 < len(a.Path) && i <= a.Leg+1; i++ {
		if s.spine(a.Path, i) {
			return s.laneRoom(a.Path[i], a.Path[i+1], a.Type)
		}
	}
	return passing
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
		s.settle(&b)
		if s.spine(b.Path, b.Leg) {
			// Not into the way of those on a taxiway beside the ramp.
			if d := s.toTaxiway(b.P); d < roomSide && d < s.toTaxiway(s.center(&b)) {
				return 0
			}
		}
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

// toTaxiway returns how far a point is from the middle of the nearest taxiway.
func (s *Surface) toTaxiway(p facility.Point) float64 {
	least := math.Inf(1)
	for i := range s.F.Edges {
		if e := &s.F.Edges[i]; e.Kind == facility.EdgeTaxiway {
			least = min(least, s.F.Off(e, p))
		}
	}
	return least
}

// clearOf reports whether two aircraft that go over a junction in opposite
// directions stay clear of each other there, each to the right of its line.
// They do not if both turn left.
func (s *Surface) clearOf(a, o *Aircraft, n string) bool {
	way := func(a *Aircraft) []facility.Point {
		b := *a
		b.Aside, b.Leg = passing, slices.Index(a.Path, n)-1
		const reach, step = 250.0, 25.0
		var pts []facility.Point
		in := s.F.EdgeBetween(a.Path[b.Leg], n).Length
		for b.Along = max(0, in-reach); b.Along < in; b.Along += step {
			s.settle(&b)
			pts = append(pts, b.P)
		}
		b.Leg++
		out := s.F.EdgeBetween(n, b.next()).Length
		for b.Along = 0; b.Along < min(out, reach); b.Along += step {
			s.settle(&b)
			pts = append(pts, b.P)
		}
		return pts
	}
	theirs := way(o)
	for _, p := range way(a) {
		for _, q := range theirs {
			if p.Dist(q) < 1.5*passing {
				return false
			}
		}
	}
	return true
}

// asideFor returns how far right of its line another aircraft is for one that
// may come the other way.
func (s *Surface) asideFor(a, o *Aircraft) float64 {
	if math.Abs(facility.Turned(a.Heading, o.Heading)) > 90 {
		return -o.Aside
	}
	return o.Aside
}

// touch returns how far the body of an aircraft can roll until it is much too
// close to another one, whatever anybody has agreed on.
func (s *Surface) touch(a *Aircraft) (float64, string) {
	best, who := math.Inf(1), ""
	var line []string
	for _, c := range s.order {
		o := s.aircraft[c]
		now := a.P.Dist(o.P)
		if o == a || c == a.Past || now > 260 || o.External || o.Phase == AtStand || o.Phase == Pushing && o.Along == 0 {
			continue
		}
		if s.leads(a, o) {
			continue // that one waits
		}
		least := .42*(classOf(a.Type).length+classOf(o.Type).length)/2 + 25
		if line == nil {
			line = s.line(a)
		}
		for d := 10.0; d <= 90 && d < best; d += 10 {
			g := s.curve(a, line, a.Lag-d).Dist(o.P)
			if d <= 20 { // it may not be quite on its line
				g = min(g, a.P.Toward(a.Heading, d).Dist(o.P))
			}
			if g < least && g < now-.05*d {
				best, who = d-10, c
				break
			}
		}
	}
	return best, who
}

// goAround has an aircraft that cannot go on marshalled around the one in its
// way, on the side where there is more room, if there is enough on one.
func (s *Surface) goAround(a *Aircraft) {
	o := s.aircraft[a.BlockedBy]
	if o != nil && o.Around == a.Callsign {
		return // it is being led past this one, which stays where it is
	}
	if a.Around == "" && !a.AroundSince.IsZero() && s.Now.Sub(a.AroundSince) < 2*stuck {
		return // that was tried
	}
	if o != nil && a.Around == "" && s.onRamp(o) && s.opposed(a, o) && !s.knotted(a) {
		return // they pass each other as it is
	}
	defer func(was string) {
		if a.Around != was {
			a.AroundSince = s.Now
		}
	}(a.Around)
	if knot := s.knotted(a); knot && a.Around == "" && o != nil && s.first(a) {
		// Several wait for each other all the way round, and none of them has
		// moved for minutes. The ramp's people sort that out by hand: they
		// walk one of them past the one in its way, on the side with more
		// room, while that one stays where it is.
		aside := s.asideFor(a, o)
		right, left := s.clearance(a, aside+aroundGap), 0.0
		if !slices.ContainsFunc(s.order, func(c string) bool {
			b := s.aircraft[c]
			return b != a && b != o && b.Speed > 0 && s.onRamp(b) && s.opposed(a, b)
		}) { // nobody comes that way
			left = s.clearance(a, aside-aroundGap)
		}
		if max(left, right) < 0.9*roomSide {
			return // not until there is more room
		}
		a.Around, a.AroundSide = o.Callsign, aside+aroundGap
		if left > right {
			a.AroundSide = aside - aroundGap
		}
		s.notify("surface.marshalled_around", a, "around", o.Callsign, "node", a.Node(), "knot", "true")
		return
	}
	if a.Around != "" || o == nil || o.Speed > 0 || o.Phase == Pushing || !s.onRamp(o) || s.Now.Sub(a.BlockedSince) < stuck {
		return
	}
	if s.Now.Sub(a.BlockedSince) >= 2*stuck && o.Along < boxRoom &&
		(o.Phase == Pushed || o.Blocked == "traffic" && s.Now.Sub(o.BlockedSince) >= stuck) {
		// On a small ramp with one way in, one that comes and one that goes
		// can wait for each other. Then the one that comes is led past.
		if i := slices.Index(a.Path, o.Node()); i > 0 && i-1 <= a.Leg && i >= a.Leg && i+1 < len(a.Path) && (s.F.Node(a.Path[i+1]).Kind == facility.KindParking || s.circle(a, stuck)) {
			// Or several wait for each other all the way round.
			room := max(passing, (classOf(a.Type).span+classOf(o.Type).span)/2+8)
			a.Around, a.AroundSide = o.Callsign, room+min(0, s.asideFor(a, o))
			if s.asideFor(a, o) > 10 {
				a.AroundSide = s.asideFor(a, o) - room
			} else if s.F.Node(a.Path[i+1]).Kind != facility.KindParking && s.clearance(a, aroundGap) >= roomSide {
				a.AroundSide = aroundGap
			}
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

// knotted reports whether an aircraft has been in a circle of ones that wait for
// each other for long. How long each has waited says little: a line that moves
// up is a long wait as well, and sorts itself out.
func (s *Surface) knotted(a *Aircraft) bool {
	if !s.circle(a, 0) {
		a.Tangled = time.Time{}
		return false
	}
	if a.Tangled.IsZero() {
		a.Tangled = s.Now
	}
	return s.Now.Sub(a.Tangled) >= tangled
}

// first reports whether an aircraft is the one of its circle that is led out:
// one that can park afterwards if there is one, else the one that has the most
// room beside it, and only one of them at a time.
func (s *Surface) first(a *Aircraft) bool {
	best, most := "", math.Inf(-1)
	for o := a; ; {
		by := s.aircraft[o.BlockedBy]
		if o.Around != "" {
			return false
		}
		if s.onRamp(o) && s.onRamp(by) && by.Speed == 0 && by.Phase != Pushing {
			room := max(s.clearance(o, -passing), s.clearance(o, passing))
			if room = min(room, 1000); s.F.Node(o.Path[len(o.Path)-1]).Kind == facility.KindParking {
				room += 1000
			}
			if room > most || room == most && o.Callsign < best {
				best, most = o.Callsign, room
			}
		}
		if o = by; o == a {
			return best == a.Callsign
		}
	}
}

// circle reports whether an aircraft waits for one that waits for another, and
// so on, until somebody waits for it.
func (s *Surface) circle(a *Aircraft, least time.Duration) bool {
	o := a
	for range len(s.order) {
		if o.Blocked != "traffic" || s.Now.Sub(o.BlockedSince) < least {
			return false
		}
		if o = s.aircraft[o.BlockedBy]; o == nil || o == a {
			return o == a
		}
	}
	return false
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
	if s.F.Node(n).Kind == facility.KindParking {
		return false
	}
	if s.enters(a, i) {
		return true
	}
	if i == 0 || s.F.EdgeBetween(a.Path[i-1], n).Kind != facility.EdgeRamp {
		return false
	}
	for _, arc := range s.F.Arcs(n) {
		if arc.Edge.Kind == facility.EdgeRamp && s.F.Node(arc.To).Kind != facility.KindParking {
			return true
		}
	}
	return false
}

// enters reports whether the i-th place of a path is where it leaves the
// taxiways for a ramp.
func (s *Surface) enters(a *Aircraft, i int) bool {
	return i > 0 && !s.isBox(a.Path[i]) && s.spine(a.Path, i) && s.F.EdgeBetween(a.Path[i-1], a.Path[i]).Kind != facility.EdgeRamp
}

// isDense reports whether junctions on the ramps are too close to each other
// for aircraft to wait between them.
func isDense(f *facility.Facility) bool {
	for _, n := range f.Nodes {
		if isJunction(f, n.ID) && slices.ContainsFunc(f.Arcs(n.ID), func(a facility.Arc) bool { return isJunction(f, a.To) && a.Edge.Length < 240 }) {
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
	length := s.F.EdgeBetween(stand, n).Length
	for f := 0.0; f <= 1; f += 1.0 / 32 {
		least = min(least, at.Dist(s.F.On(stand, n, f*length)))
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
	if i := slices.Index(a.Path, n); s.enters(a, i) && s.isBox(a.Path[i+1]) && !slices.Contains(a.Boxes, a.Path[i+1]) {
		// There may be no room to wait for the junction behind it, except in
		// the way of those that come out.
		if who := s.taken(a, a.Path[i+1]); who != "" && s.F.EdgeBetween(n, a.Path[i+1]).Length-s.before(who, a.Path[i+1], n) < boxRoom+20 {
			return who
		}
	}
	if i := slices.Index(a.Path, n); s.enters(a, i) {
		// One can wait on the way in beside those that come out, but a
		// second one would keep them from getting out.
		if who := s.comesOut(a, i); who != "" && slices.ContainsFunc(s.order, func(c string) bool {
			o := s.aircraft[c]
			j := slices.Index(o.Path, n)
			return o != a && !o.External && j >= 0 && o.Phase == Taxiing && o.Leg <= j && slices.Contains(o.Boxes, n) && s.enters(o, j) && o.Path[j+1] == a.Path[i+1] ||
				o != a && !o.External && j >= 0 && o.Phase == Taxiing && o.Leg == j && o.next() == a.Path[i+1]
		}) {
			return who
		}
	}
	for _, c := range s.order {
		o := s.aircraft[c]
		if o == a || o.External || c == a.Around {
			continue
		}
		if a.Phase == Taxiing && !(o.Yield == a.Callsign && o.Speed == 0) {
			// Somebody comes the other way, or may, where there is no room
			// for two before a is off the ramp.
			gone, narrow := s.toNode(a, slices.Index(a.Path, n)), false
			for i := slices.Index(a.Path, n); s.spine(a.Path, i); i++ {
				x, y := a.Path[i], a.Path[i+1]
				pass := s.passable(a, o, x, y)
				if s.against(o, x, y) {
					if !pass {
						return c
					}
					if left := s.toNode(o, slices.Index(o.Path, x)); o.next() == x && (left < 400 || narrow && left < gone+400) || narrow && o.next() != x {
						return c // it would be at x too soon for the two to get over to the side
					}
				}
				narrow = narrow || !pass
				gone += s.F.EdgeBetween(x, y).Length
			}
		}
		if i := slices.Index(a.Path, n); a.Phase == Taxiing && o.Phase == Taxiing && s.onRamp(a) && s.inMovementArea(o) && !s.enters(a, i) &&
			o.Yield != a.Callsign && s.oneWay(a, o) < s.toNode(a, i) {
			return c // it would come out against somebody on that taxiway
		}
		if j := slices.Index(o.Path, n); a.Phase == Taxiing && j > 0 && s.inMovementArea(o) && s.onRamp(a) && o.Phase == Taxiing && !s.enters(o, j) {
			// It leaves the ramp where somebody goes by who is there already.
			if j > o.Leg && s.toNode(o, j) < followGap-20 && !(o.Speed == 0 && o.BlockedBy == a.Callsign) && !s.heldFor(o, a) || o.Leg == j && o.Along < followGap/2 {
				return c
			}
			if i := slices.Index(a.Path, n); i > 0 && s.alongside(o, a.Path[i-1], n, a.Type) {
				return c // the way out runs right next to the taxiway, and it is there
			}
		}
		if a.Phase == Pushing && s.comesTo(o, a, n) {
			return c
		}
		if s.leads(o, a) && slices.Contains(o.Path[o.Leg:], n) {
			return c // it is ahead
		}
		if slices.Contains(o.Boxes, n) && !(s.through(a, n) && s.through(o, n) && a.AroundSide > -10 && o.AroundSide > -10 && s.opposed(a, o) && s.clearOf(a, o, n)) {
			return c
		}
		if !s.isBox(n) && s.onRamp(o) && o.Node() == n && o.next() != "" && o.Along < boxStop && !slices.Contains(a.Path, o.next()) {
			return c // it has just turned off the taxiway onto another part of the ramp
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

// against reports whether an aircraft uses the part of a ramp from m to n, has
// what it needs for it, or was pushed onto m and may be about to.
func (s *Surface) against(o *Aircraft, n, m string) bool {
	if o.Phase == Pushed || o.Phase == Pushing && o.Along > 0 {
		return o.Path[len(o.Path)-1] == m
	}
	j := slices.Index(o.Path, m)
	return o.Phase == Taxiing && j >= o.Leg && j+1 < len(o.Path) && o.Path[j+1] == n && (j == o.Leg || slices.Contains(o.Boxes, m))
}

// comesTo reports whether an aircraft is on its way along a part of a ramp to
// a place that another one is pushed onto, where they could not pass.
func (s *Surface) comesTo(o, a *Aircraft, n string) bool {
	j := slices.Index(o.Path, n) - 1
	if o.Phase != Taxiing || j < o.Leg || !s.spine(o.Path, j) || s.passable(o, a, o.Path[j], n) {
		return false
	}
	for ; s.spine(o.Path, j); j-- {
		if j == o.Leg || slices.Contains(o.Boxes, o.Path[j]) {
			return true
		}
	}
	return false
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
	for i := a.Leg; i < len(a.Path) && (d < 700 || a.Phase == Pushing); i++ {
		if n := a.Path[i]; d > boxLook && a.Phase != Pushing && (!s.isBox(n) || d > s.arm(n, a.Path[i-1])+100) {
			// not yet
		} else if s.asks(a, i) && !slices.Contains(a.Boxes, n) && (d >= 0 || -d < boxRoom) {
			if s.taken(a, n) != "" {
				return
			}
			a.Boxes = append(a.Boxes, n)
			if s.enters(a, i) && s.isBox(a.Path[i+1]) && !slices.Contains(a.Boxes, a.Path[i+1]) &&
				s.F.EdgeBetween(n, a.Path[i+1]).Length-s.arm(a.Path[i+1], n) < boxRoom+leadRoom && s.taken(a, a.Path[i+1]) == "" {
				a.Boxes = append(a.Boxes, a.Path[i+1]) // it may not have room to wait there
			}
		}
		if i+1 < len(a.Path) {
			d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
		}
	}
}

// arm returns how far from a junction an aircraft on the way to or from
// another place is clear of the other ways that meet there.
func (s *Surface) arm(n, other string) float64 {
	type arm struct{ n, other string }
	return s.F.Memo(arm{n, other}, func() any { return s.armOf(n, other) }).(float64)
}

func (s *Surface) armOf(n, other string) float64 {
	stop, far := boxStop, min(700, max(s.F.EdgeBetween(n, other).Length*0.8, s.F.EdgeBetween(n, other).Length-90))
	for _, arc := range s.F.Arcs(n) {
		if arc.To == other || s.F.Node(arc.To).Kind == facility.KindParking {
			continue
		}
		for stop < far && s.lead(s.F.On(n, other, stop), arc.To, n) < armRoom {
			stop += 10
		}
	}
	return min(stop, max(far, 60))
}

// before returns how far from a junction an aircraft that comes from another
// place waits for the one that has it: not in the way of one that turns onto
// a stand or backs off it.
func (s *Surface) before(who, n, from string) float64 {
	stop := max(s.arm(n, from), s.closeBy(from, n, "B738"))
	if st := s.standAt(s.aircraft[who], n); st != "" {
		for far := min(600, s.F.EdgeBetween(n, from).Length-100); stop < far && s.lead(s.F.On(n, from, stop), st, n) < leadRoom; {
			stop += 10
		}
	}
	return stop
}

// boxAhead returns how far an aircraft can go before a junction it does not
// have, and who has it.
func (s *Surface) boxAhead(a *Aircraft) (float64, string) {
	d := -a.Along
	for i := a.Leg; i+1 < len(a.Path) && d < 700; i++ {
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
		if n := a.Path[i+1]; s.asks(a, i+1) && !slices.Contains(a.Boxes, n) {
			if who := s.taken(a, n); who != "" {
				stop := s.before(who, n, a.Path[i])
				if slices.ContainsFunc(s.order, func(c string) bool {
					o := s.aircraft[c]
					return o != a && o.Around != "" && slices.Contains(o.Path, n)
				}) {
					stop += aroundGap // it needs more room
				}
				if s.F.EdgeBetween(a.Path[i], n).Kind != facility.EdgeRamp {
					// Nor next to the way that it comes out by.
					for _, arc := range s.F.Arcs(n) {
						if arc.Edge.Kind == facility.EdgeRamp && s.comesBy(a, who, n) {
							stop = max(stop, s.closeBy(arc.To, n, a.Type)+40)
						}
					}
				}
				// Not where that one, or whoever else is on that part of the
				// ramp, has to come out.
				back := 0.
				for j := i; j > a.Leg; j-- {
					back += s.F.EdgeBetween(a.Path[j], a.Path[j+1]).Length
					if s.F.EdgeBetween(a.Path[j-1], a.Path[j]).Kind == facility.EdgeRamp || back > 500 {
						break
					}
					if (back-stop < classOf(a.Type).length+80 || s.F.EdgeBetween(a.Path[j], a.Path[j+1]).Kind != facility.EdgeRamp && s.uses(who, a.Path[j+1], a.Path[j])) && s.comesBy(a, who, a.Path[j]) {
						stop = max(stop, back+followGap)
					}
				}
				return max(0, d-stop), who
			}
		}
	}
	return math.Inf(1), ""
}

// letsOut reports whether o waits before the way onto a ramp that another
// aircraft is about to come out of. It goes by the ramp's entrance then, and
// not by who is closer to where they meet.
func (s *Surface) letsOut(o, a *Aircraft) bool {
	for i := o.Leg + 1; i+1 < len(o.Path) && i <= o.Leg+2; i++ {
		if n := o.Path[i]; slices.Contains(a.Boxes, n) && !slices.Contains(o.Boxes, n) && s.enters(o, i) {
			j := slices.Index(a.Path, n)
			// If it comes out against o, o has to be short of that taxiway still.
			return !s.enters(a, j) && !(j+1 < len(a.Path) && a.Path[j+1] == o.Path[i-1] && i-1 <= o.Leg)
		}
	}
	return false
}

// uses reports whether an aircraft is going to taxi from one place straight
// to another.
func (s *Surface) uses(callsign, from, to string) bool {
	o := s.aircraft[callsign]
	if o == nil {
		return false
	}
	j := slices.Index(o.Path, from)
	return j >= o.Leg && j+1 < len(o.Path) && o.Path[j+1] == to
}

// comesOut returns who is on a ramp and is going to leave it where another
// aircraft enters it, or "".
func (s *Surface) comesOut(a *Aircraft, i int) string {
	for _, c := range s.order {
		o := s.aircraft[c]
		if o == a || o.External || o.Phase != Taxiing && o.Phase != Pushed && !(o.Phase == Pushing && o.Along > 0) {
			continue
		}
		if o.Phase != Taxiing {
			if o.Path[len(o.Path)-1] == a.Path[i+1] {
				return c
			}
			continue
		}
		for j := o.Leg; j+1 < len(o.Path); j++ {
			if o.Path[j] == a.Path[i+1] && o.Path[j+1] == a.Path[i] {
				return c
			}
		}
	}
	return ""
}
