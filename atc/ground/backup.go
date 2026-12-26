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
	mostBack  = 2000.0           // feet
	allTheWay = 8000.0           // it is no help to be pushed back along what the other one taxies next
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
		if a.External || a.Phase != Taxiing || !s.circle(a, callTug) {
			continue
		}
		var all []*Aircraft
		for o := a; !slices.Contains(all, o); o = s.aircraft[o.BlockedBy] {
			all = append(all, o)
		}
		if slices.ContainsFunc(all, func(o *Aircraft) bool { return o.Callsign < a.Callsign || o.Around != "" || o.Back > 0 }) {
			continue // one of them speaks for all, and nobody is being moved yet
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
		if who == nil {
			continue
		}
		s.pushBack(who, for_, least)
		return
	}
}

func (s *Surface) pushBack(x, y *Aircraft, d float64) {
	x.Back, x.Around, x.AroundSide, x.Boxes = d, "", x.Aside, nil
	x.Yield, x.YieldSince = y.Callsign, s.Now
	s.notify("surface.pushed_back_by_tug", x, "for", y.Callsign, "node", x.Node())
}

// backRoom is how far x has to be pushed back for y to get by, or infinity if
// that does not help or somebody is behind it.
func (s *Surface) backRoom(x, y *Aircraft) float64 {
	if x.Phase != Taxiing || x.External || x.Back > 0 || x.Tug != nil || y.next() == "" {
		return math.Inf(1)
	}
	b := *x
	for d := 20.0; d <= mostBack; d += 20 {
		if !s.rewind(&b, 20) {
			break
		}
		for _, c := range s.order {
			o := s.aircraft[c]
			if o == x {
				continue
			}
			room := (classOf(x.Type).length+classOf(o.Type).length)/2 + 20
			if o.Phase == AtStand {
				room = (classOf(x.Type).span + classOf(o.Type).span) / 2
			}
			if now := o.P.Dist(b.P); now < room && now < o.P.Dist(x.P)-1 {
				return math.Inf(1)
			}
		}
		if d >= 100 && s.pathDistance(y, b.P, allTheWay, followGap+20) < 0 {
			return d
		}
	}
	return math.Inf(1)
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

// backing moves an aircraft that a tug pushes back.
func (s *Surface) backing(a *Aircraft, dt float64) {
	a.Speed = 0
	d := min(a.Back, backSpeed*dt)
	b := *a
	if s.rewind(&b, d) && !slices.ContainsFunc(s.order, func(c string) bool {
		o := s.aircraft[c]
		g := o.P.Dist(b.P)
		return o != a && o.Phase != AtStand && g < (classOf(a.Type).length+classOf(o.Type).length)/2+10 && g < o.P.Dist(a.P)
	}) {
		*a = b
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
