package ground

import (
	"math"
	"slices"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// Aircraft cannot back up by themselves. When some stand nose to nose, or wait
// for each other all the way round, and nobody can be led past anybody, a tug
// pushes one of them back the way it came until the others can go.
const (
	callTug   = 75 * time.Second // that they stand like that before it comes
	mostBack  = 3000.0           // feet
	allTheWay = 8000.0           // it is no help to be pushed back along what the other one taxies next
	thePlace  = 1500.0           // how far that is looked at when nothing else helps
	backSpeed = 4.5 * knot
)

// untie looks for aircraft that wait for each other in a circle and sends the
// tug to one of them.
func (s *Surface) untie() {
	for _, c := range s.order {
		// One that waits for somebody who has been pushed back and has no
		// way out but past it.
		x := s.aircraft[c]
		y := s.aircraft[x.BlockedBy]
		if y == nil || y.Phase != Pushed || len(y.Out) < 2 || x.Phase != Taxiing || x.Blocked != "traffic" || s.Now.Sub(x.BlockedSince) < callTug ||
			x.External || x.Back > 0 {
			continue
		}
		o := *y
		o.Path, o.Leg, o.Along = y.Out, 0, 0
		if s.pathDistance(&o, x.P, 700, followGap) < 0 {
			continue // it is not in the way
		}
		if d := s.backRoom(x, &o); !math.IsInf(d, 1) {
			s.pushBack(x, y, d)
			return
		}
	}
	for _, c := range s.order {
		a := s.aircraft[c]
		if a.External || a.Phase != Taxiing || !s.circle(a, lookLonger) {
			continue
		}
		var all []*Aircraft
		for o := a; !slices.Contains(all, o); o = s.aircraft[o.BlockedBy] {
			all = append(all, o)
		}
		if slices.ContainsFunc(all, func(o *Aircraft) bool {
			return o.Callsign < a.Callsign && o.Phase == Taxiing || o.Around != "" || o.Back > 0
		}) {
			continue // one of them speaks for all, and nobody is being moved yet
		}
		if s.creep(all) {
			return
		}
		if !s.circle(a, callTug) {
			continue
		}
		var who, for_ *Aircraft
		least := math.Inf(1)
		for _, x := range all {
			for _, y := range all {
				if y.BlockedBy != x.Callsign {
					continue
				}
				if d := s.backRoom(x, y); d < least {
					who, for_, least = x, y, d
				}
			}
		}
		if who == nil && s.circle(a, 2*callTug) {
			// Others stand close behind each of them. Then the whole queue goes
			// back together, each by as much.
			var behind []*Aircraft
			for _, x := range all {
				for _, y := range all {
					if y.BlockedBy != x.Callsign {
						continue
					}
					q := s.queue(x, all)
					if d := s.backRoom(x, y, q...); d < least && !slices.ContainsFunc(q, func(o *Aircraft) bool { return !s.canBack(o, y, d, append(q, x)) }) {
						who, for_, least, behind = x, y, d, q
					}
				}
			}
			for _, o := range behind {
				o.Path, o.Leg = s.comeFrom(o, for_)
				o.Back, o.Around, o.AroundSide, o.Boxes = least, "", o.Aside, nil
				s.notify("surface.pushed_back_by_tug", o, "for", for_.Callsign, "node", o.Node())
			}
		}
		if who == nil {
			continue
		}
		s.pushBack(who, for_, least)
		return
	}
}

func (s *Surface) pushBack(x, y *Aircraft, d float64) {
	x.Path, x.Leg = s.comeFrom(x, y)
	x.Back, x.Around, x.AroundSide, x.Boxes = d, "", x.Aside, nil
	x.Yield, x.YieldSince = y.Callsign, s.Now
	s.notify("surface.pushed_back_by_tug", x, "for", y.Callsign, "node", x.Node())
}

// queue is everybody who waits behind an aircraft, but for the ones in a circle.
func (s *Surface) queue(x *Aircraft, circle []*Aircraft) []*Aircraft {
	q := []*Aircraft{x}
	for i := 0; i < len(q); i++ {
		for _, c := range s.order {
			if o := s.aircraft[c]; o.BlockedBy == q[i].Callsign && o.Blocked == "traffic" && !slices.Contains(circle, o) && !slices.Contains(q, o) {
				q = append(q, o)
			}
		}
	}
	return q[1:]
}

// canBack reports whether an aircraft can go back so far without coming near
// anybody but the ones who go back with it.
func (s *Surface) canBack(x, y *Aircraft, d float64, with []*Aircraft) bool {
	if x.Phase != Taxiing || x.External || x.Back > 0 || x.Tug != nil {
		return false
	}
	b := *x
	b.Path, b.Leg = s.comeFrom(x, y)
	for ; d > 0; d -= 20 {
		if !s.rewind(&b, 20) || !s.free(x, &b, with) {
			return false
		}
	}
	return true
}

// tugRoom is how many feet are left to others when a tug pushes one back, with
// people at its wings.
const tugRoom = 25

// free reports whether x would have room at the place of b.
func (s *Surface) free(x, b *Aircraft, but []*Aircraft) bool {
	return !slices.ContainsFunc(s.order, func(c string) bool {
		o := s.aircraft[c]
		if o == x || slices.Contains(but, o) {
			return false
		}
		room := (classOf(x.Type).length+classOf(o.Type).length)/2 + 20
		if o.Phase == AtStand {
			room = (classOf(x.Type).span + classOf(o.Type).span) / 2
		}
		now := o.P.Dist(b.P)
		if now >= room || now >= o.P.Dist(x.P)-1 {
			return false
		}
		// That is by the length of the two. One may well stand beside its way.
		if o.Phase == AtStand {
			return true
		}
		there := outline(o.Type, o.P, o.Heading)
		gap := apart(outline(x.Type, b.P, b.Heading), there)
		return gap < tugRoom && (gap < 1 || gap < apart(outline(x.Type, x.P, x.Heading), there)-.5)
	})
}

// backRoom is how far x has to be pushed back for y to get by, or infinity if
// that does not help or somebody is behind it who does not go back with it.
func (s *Surface) backRoom(x, y *Aircraft, with ...*Aircraft) float64 {
	if y.next() == "" && len(y.In) > 1 && (y.Phase == Landing || y.Phase == OffRunway) {
		o := *y // it still has to get off the runway and on to its stand
		o.Path, o.Leg, o.Along = y.In, 0, 0
		y = &o
	}
	if x.Phase != Taxiing || x.External || x.Back > 0 || x.Tug != nil || y.next() == "" {
		return math.Inf(1)
	}
	look := allTheWay
	if len(with) > 0 || s.circle(y, 2*callTug) {
		look = thePlace // they have stood there for long: out of this place is enough
	}
	if s.circle(y, 3*callTug) && !s.onRamp(y) && !s.onRamp(x) {
		look = thePlace / 2 // or any way on at all
	}
	b := *x
	b.Path, b.Leg = s.comeFrom(x, y)
	for d := 20.0; d <= mostBack; d += 20 {
		if !s.rewind(&b, 20) {
			break
		}
		if !s.free(x, &b, with) {
			return math.Inf(1)
		}
		// The other one may be led past others, wide of its line.
		if d >= 100 && s.pathDistance(y, b.P, look, followGap+20) < 0 && !s.blocksWayOut(b.P, x.Type, y) && s.roomFor(y, &b, 400, 4) == 400 {
			return d
		}
	}
	return math.Inf(1)
}

// comeFrom returns an aircraft's path with more of what is behind it than it has
// come along: a tug can push it back past the place where it began, on over
// taxiways that go straight on from there, and out of the way of y.
func (s *Surface) comeFrom(x, y *Aircraft) (path []string, leg int) {
	come := x.Along
	for i := range x.Leg {
		e := s.F.EdgeBetween(x.Path[i], x.Path[i+1])
		if e == nil {
			return x.Path, x.Leg
		}
		come += e.Length
	}
	if len(x.Path) < 2 || come >= mostBack || s.F.Node(x.Path[0]).Kind != facility.KindJunction {
		return x.Path, x.Leg
	}
	type step struct {
		nodes []string // the farthest first
		far   float64
	}
	todo, seen := []step{{x.Path[:2:2], come}}, map[string]bool{x.Path[0]: true, x.Path[1]: true}
	best := step{far: come}
	for len(todo) > 0 {
		k := 0
		for i := range todo {
			if todo[i].far < todo[k].far {
				k = i
			}
		}
		t := todo[k]
		todo = slices.Delete(todo, k, k+1)
		if best.nodes == nil || t.far > best.far {
			best = t
		}
		if len(t.nodes) > 2 && (t.far >= mostBack || y != nil && !slices.Contains(y.Path, t.nodes[0]) && t.far > come+300) {
			best = t
			break
		}
		for _, a := range s.F.Arcs(t.nodes[0]) {
			if seen[a.To] || a.Edge.Kind == facility.EdgeProtected || a.Edge.Kind == facility.EdgeRunway || s.F.Node(a.To).Kind != facility.KindJunction {
				continue
			}
			if c := s.F.Corner(a.To, t.nodes[0], t.nodes[1]); math.Abs(c.Turn) > 60 {
				continue
			}
			seen[a.To] = true
			todo = append(todo, step{append([]string{a.To}, t.nodes...), t.far + a.Edge.Length})
		}
	}
	if len(best.nodes) < 3 {
		return x.Path, x.Leg
	}
	n := len(best.nodes) - 2
	return append(slices.Clone(best.nodes[:n]), x.Path...), x.Leg + n
}

// rewind moves an aircraft back along the way it came. It reports whether it
// could: not across a runway's hold line, nor beyond where it began.
func (s *Surface) rewind(a *Aircraft, d float64) bool {
	line := s.line(a)
	was, h := s.curve(a, line, a.Lag), s.pointing(a, line, a.Lag)
	leg, along := a.Leg, a.Along-d
	for along < 0 {
		if leg == 0 {
			return false
		}
		leg--
		e := s.F.EdgeBetween(a.Path[leg], a.Path[leg+1])
		if e == nil || e.Kind == facility.EdgeProtected || e.Kind == facility.EdgeRunway {
			return false
		}
		along += e.Length
	}
	if leg == 0 && along < a.Lag {
		return false // its tail would be where it has not been
	}
	a.Leg, a.Along = leg, along
	is := s.curve(a, line, a.Lag)
	a.P.X, a.P.Y = a.P.X+is.X-was.X, a.P.Y+is.Y-was.Y
	a.Heading = math.Mod(a.Heading+facility.Turned(h, s.pointing(a, line, a.Lag))+360, 360)
	return true
}

// behindBack is who stands in the way of an aircraft that a tug pushes back by
// so much further, or nil. The other result is where it gets to, and nil when
// it cannot go back at all.
func (s *Surface) behindBack(a *Aircraft, d float64) (*Aircraft, *Aircraft) {
	b := *a
	if !s.rewind(&b, d) {
		return nil, nil
	}
	for _, c := range s.order {
		o := s.aircraft[c]
		g := o.P.Dist(b.P)
		if o != a && o.Phase != AtStand && g < (classOf(a.Type).length+classOf(o.Type).length)/2+10 && g < o.P.Dist(a.P) {
			return o, &b
		}
	}
	return nil, &b
}

// backing moves an aircraft that a tug pushes back.
func (s *Surface) backing(a *Aircraft, dt float64) {
	a.Speed = 0
	d := min(a.Back, backSpeed*dt)
	o, b := s.behindBack(a, d)
	if o != nil && o.Back > 0 {
		if q, _ := s.behindBack(o, min(o.Back, backSpeed*dt)); q != a {
			return // the one behind goes back as well, and goes first
		}
	}
	if o == nil && b != nil {
		*a = *b
		a.Back -= d
	} else {
		a.Back = 0
	}
	if a.Back <= .1 {
		a.Back = 0
		a.Blocked, a.BlockedBy, a.BlockedSince = "", "", s.Now
		if o := s.aircraft[a.Yield]; o != nil {
			a.YieldSince, o.BlockedSince = s.Now, s.Now // it has time to go now
		}
	}
}
