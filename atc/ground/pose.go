package ground

import (
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// Path, Leg and Along say how far an aircraft has come on its way: that is
// where its nose is. Its body, P, follows the same line behind it, on the
// curves around the corners, and points the way it rolls. It never turns
// without rolling, and never more tightly than its nose wheel lets it: after
// a new clearance it steers back to the line from wherever it is.

const (
	step3    = 3.0  // feet between corrections of its steering
	caught   = 1.5  // feet from the line that are as good as on it
	lateral  = 4.0  // ft/s² to the side in a turn
	wheels   = 20.0 // feet to either side for the way it points
	pivoting = 4.0  // degrees a second when a tug turns it
)

// Nose is how far an aircraft reaches in front of its middle, and behind it.
func Nose(typ string) float64 { return classOf(typ).length / 2 }

// Turning is the smallest radius, in feet, of an aircraft's turns.
func Turning(typ string) float64 { return classOf(typ).radius }

// line returns the way an aircraft is on, with what follows its end: off a
// runway that is clear of the hold line, and on one it is lined up with it.
func (s *Surface) line(a *Aircraft) []string {
	if n := s.beyond(a); n != "" {
		return append(a.Path[:len(a.Path):len(a.Path)], n)
	}
	return a.Path
}

func (s *Surface) beyond(a *Aircraft) string {
	if len(a.Path) < 2 {
		return ""
	}
	from, at := a.Path[len(a.Path)-2], a.Path[len(a.Path)-1]
	switch {
	case a.Phase == Landing || a.Phase == OffRunway:
		if s.F.Node(at).Kind != facility.KindHold {
			return ""
		}
		best, turn := "", 400.0
		for _, arc := range s.F.Arcs(at) {
			if arc.To == from || arc.Edge.Kind == facility.EdgeProtected {
				continue
			}
			if c := s.F.Corner(from, at, arc.To); math.Abs(c.Turn) < turn {
				best, turn = arc.To, math.Abs(c.Turn)
			}
		}
		return best
	case s.F.Node(at).Kind == facility.KindRunway && a.Runway != "":
		return s.downRunway(a.Runway, at)
	}
	return ""
}

// downRunway returns the next place on a runway for somebody who takes off
// from a place on it.
func (s *Surface) downRunway(end, at string) string {
	r, i := s.F.Runway(end)
	if r == nil || i < 0 {
		return ""
	}
	j := slices.Index(r.Nodes, at)
	if i == 0 {
		j++
	} else {
		j--
	}
	if j < 0 || j >= len(r.Nodes) || !slices.Contains(r.Nodes, at) {
		return ""
	}
	return r.Nodes[j]
}

// lag is how far the middle of an aircraft is to be behind the place on its
// way that Along gives.
func (s *Surface) lag(a *Aircraft) float64 {
	c := classOf(a.Type)
	if a.next() != "" {
		return c.length / 2
	}
	at := a.Node()
	switch {
	case a.Phase == Pushing || a.Phase == Pushed:
		return a.Lag
	case s.F.Node(at).Kind == facility.KindParking:
		return 0
	case a.Phase == Landing:
		n := c.length/2 + 10
		if b := s.beyond(a); b != "" {
			return -n
		}
		return 0
	case s.F.Node(at).Kind == facility.KindRunway:
		if b := s.beyond(a); b != "" && a.Leg > 0 {
			k := s.F.Corner(a.Path[a.Leg-1], at, b)
			return -k.Set - 30
		}
	}
	return c.length / 2
}

// curve returns where the middle of an aircraft is to be when it is lag feet
// behind.
func (s *Surface) curve(a *Aircraft, line []string, lag float64) facility.Point {
	p := s.F.Trace(line, a.Leg, a.Along-lag)
	if a.Aside != 0 && a.next() != "" {
		b := *a
		b.Along = max(0, min(a.Along-lag, s.F.EdgeBetween(a.Node(), a.next()).Length))
		x, y := s.offLine(&b)
		p.X, p.Y = p.X+x, p.Y+y
	}
	return p
}

func (s *Surface) pointing(a *Aircraft, line []string, lag float64) float64 {
	return s.curve(a, line, lag+wheels).Bearing(s.curve(a, line, lag-wheels))
}

// settle puts an aircraft right where it is to be: when it appears, or is
// asked where it would be.
func (s *Surface) settle(a *Aircraft) {
	n := s.F.Node(a.Node())
	if a.next() == "" && n.Kind == facility.KindParking || len(a.Path) == 0 {
		a.P, a.Heading, a.Lag = n.P, s.F.Facing(n.ID), 0
		return
	}
	line := s.line(a)
	if len(line) < 2 {
		a.P = n.P
		return
	}
	a.Lag = min(s.lag(a), s.behind(a))
	a.P, a.Heading = s.curve(a, line, a.Lag), s.pointing(a, line, a.Lag)
	if a.Phase == Pushing {
		a.Heading = math.Mod(a.Heading+180, 360)
	}
}

// behind returns how much of its way is behind an aircraft.
func (s *Surface) behind(a *Aircraft) float64 {
	d := a.Along
	for i := 0; i < a.Leg && i+1 < len(a.Path); i++ {
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
	}
	return d
}

// slack is how far the body can still roll with the nose where it is.
func (s *Surface) slack(a *Aircraft) float64 {
	if a.Phase == Pushing {
		return 0
	}
	return max(0, a.Lag-s.lag(a))
}

// follow rolls an aircraft ds feet and returns how far its nose is to go on,
// but no more than most.
func (s *Surface) follow(a *Aircraft, ds, most float64) float64 {
	want := s.lag(a)
	if ds <= 0 {
		return 0
	}
	if a.Lag < want-1 {
		s.track(a, .4*ds) // its nose has to get out in front
	} else {
		s.track(a, ds)
	}
	return max(0, min(want-a.Lag, most, 1.5*ds))
}

// track rolls the body ds feet along the line.
func (s *Surface) track(a *Aircraft, ds float64) {
	lag := a.Lag
	line := s.line(a)
	most := 1 / (classOf(a.Type).radius * math.Pi / 180) // degrees a foot
	if at := s.curve(a, line, lag); at.Dist(a.P) < caught && ds > 40 {
		// Fast and on the line: that is down a runway.
		if h := s.pointing(a, line, lag-ds); math.Abs(facility.Turned(a.Heading, h)) < 3 {
			a.Lag, a.P, a.Heading = lag-ds, s.curve(a, line, lag-ds), h
			return
		}
	}
	for ds > 0 {
		d := min(ds, step3)
		ds -= d
		at := s.curve(a, line, lag-d)
		h := s.pointing(a, line, lag-d)
		if at.Dist(a.P.Toward(a.Heading, d)) < .6 && math.Abs(facility.Turned(a.Heading, h)) <= 1.2*most*d+.5 {
			lag -= d
			a.P, a.Heading = at, h
			continue
		}
		// Steer for a point on the line a little ahead, no harder than it can.
		look := max(30, classOf(a.Type).radius*.8)
		aim := s.curve(a, line, lag-look)
		off := facility.Turned(a.Heading, a.P.Bearing(aim))
		if r := a.P.Dist(aim); r > 1 {
			off = max(-most*d, min(most*d, 2*math.Sin(max(-90, min(90, off))*math.Pi/180)/r*d*180/math.Pi))
		}
		a.P = a.P.Toward(a.Heading+off/2, d)
		a.Heading = math.Mod(a.Heading+off+360, 360)
		// How far along that has brought it.
		best, least := .15*d, math.Inf(1)
		for g := .15 * d; g <= 2.5*d+3; g += .5 {
			if r := s.curve(a, line, lag-g).Dist(a.P); r < least-.01 {
				best, least = g, r
			}
		}
		lag -= best
	}
	a.Lag = lag
}

// find sets how far behind on a new way the body is.
func (s *Surface) find(a *Aircraft) {
	line := s.line(a)
	if len(line) < 2 {
		return
	}
	best, least := a.Lag, math.Inf(1)
	for lag := -200.0; lag <= 420; lag += 2 {
		if r := s.curve(a, line, lag).Dist(a.P) + 2*math.Abs(facility.Turned(a.Heading, s.pointing(a, line, lag)))/10; r < least {
			best, least = lag, r
		}
	}
	a.Lag = best
}

// settled reports whether an aircraft whose nose is at the end of its way has
// come up to where it is to be.
func (s *Surface) settled(a *Aircraft) bool { return a.Lag-s.lag(a) < 1 }

// bend is how fast an aircraft can take what is ahead of it: the curves are
// felt from as far off as it needs to slow for them.
func (s *Surface) bend(a *Aircraft) float64 {
	c := classOf(a.Type)
	line := s.line(a)
	brake := .7 * min(taxiBrake, c.brake)
	reach := min(600, a.Speed*a.Speed/2/brake+60)
	v := math.Inf(1)
	const inc = 25.0
	h := s.pointing(a, line, a.Lag)
	for d := 0.0; d < reach; d += inc {
		next := s.pointing(a, line, a.Lag-d-inc)
		if t := math.Abs(facility.Turned(h, next)); t > 3 {
			r := max(c.radius, inc/(t*math.Pi/180))
			v = min(v, math.Sqrt(lateral*r+2*brake*max(0, d-10)))
		}
		h = next
	}
	return v
}

// pulled has the tug take an aircraft forward to its stand again when the push
// cannot go on, because somebody is there who cannot go on either. It waits
// there until all that it needs is free.
func (s *Surface) pulled(a *Aircraft, dt float64) bool {
	if !a.Pull {
		o := s.aircraft[a.BlockedBy]
		if a.Along == 0 || a.Speed > 0 || a.Blocked != "traffic" || o == nil || o.Speed > 0 || s.Now.Sub(a.BlockedSince) < 20*time.Second {
			return false
		}
		a.Pull = true
		s.notify("surface.pulled_forward", a, "for", o.Callsign, "node", a.Node())
	}
	if a.Along > 0 {
		a.Along = max(0, a.Along-min(pushSpeed, classOf(a.Type).push)*dt)
		s.towed(a, 1)
		if a.Along == 0 {
			a.Boxes, a.BlockedSince = nil, s.Now
		}
		return true
	}
	if who := s.behindTail(a, a.next(), a.Tow); who != "" || s.Now.Sub(a.BlockedSince) < 20*time.Second {
		if who != "" {
			a.BlockedBy = who
		}
		return true
	}
	a.Pull, a.Blocked, a.BlockedBy, a.BlockedSince = false, "", "", s.Now
	return false
}

// towed moves an aircraft that is pushed: its tail goes first, along the way
// that the tug's crew has chosen.
func (s *Surface) towed(a *Aircraft, d float64) {
	if len(a.Tow) < 2 {
		s.settle(a)
		return
	}
	at := lengthOf(a.Tow)
	if n := a.next(); n != "" {
		at *= a.Along / s.F.EdgeBetween(a.Node(), n).Length
	}
	a.P = along(a.Tow, at)
	reach := min(wheels, classOf(a.Type).radius/2.5)
	if h := along(a.Tow, at+reach).Bearing(along(a.Tow, at-reach)); d > 0 {
		a.Heading = h
	}
}

func lengthOf(line []facility.Point) (n float64) {
	for i := range line[1:] {
		n += line[i].Dist(line[i+1])
	}
	return n
}

// along returns the point some feet along a line, which goes straight on past
// its ends.
func along(line []facility.Point, d float64) facility.Point {
	if d < 0 {
		return line[0].Toward(line[0].Bearing(line[1]), d)
	}
	for i := range line[1:] {
		n := line[i].Dist(line[i+1])
		if d <= n {
			return line[i].Lerp(line[i+1], d/max(n, .001))
		}
		d -= n
	}
	last := len(line) - 1
	return line[last].Toward(line[last-1].Bearing(line[last]), d)
}

// fits reports whether two aircraft that far apart have room for their wings.
func fits(a, b string, dist float64) bool {
	return dist >= (classOf(a).span+classOf(b).span)/2+8
}

// either reports whether two gates are for one jet at a time: so close to each
// other that not even small ones have room on both.
func either(a, b *facility.Node) bool {
	return a.Area != "ga" && b.Area != "ga" && !fits("CRJ9", "CRJ9", a.P.Dist(b.P))
}

// Fits reports whether an aircraft of a type has room on a stand beside those
// on the stands around it, and beside the building.
func (s *Surface) Fits(stand, typ string) bool {
	n := s.F.Node(stand)
	c := classOf(typ)
	if n.Span > 0 && c.span > n.Span || s.F.Built(n.P, c.span/2) && !s.F.Built(n.P, 45) {
		return false
	}
	return !slices.ContainsFunc(s.All(), func(o *Aircraft) bool {
		at := s.F.Node(o.Stand)
		return at != nil && o.Stand != stand && !fits(typ, o.Type, at.P.Dist(n.P))
	})
}

// faces is a way to push an aircraft back.
type faces struct {
	tow  []facility.Point
	nose float64 // which way it points at the end
	cost float64
}

// PushTo starts the pushback of a parked aircraft. It ends up with its nose
// towards the way to a place, or, if it was told where its tail is to point,
// the way that comes closest to that.
func (s *Surface) PushTo(callsign, toward string) error {
	a := s.aircraft[callsign]
	if a == nil {
		return ErrUnknown
	}
	if a.Phase != AtStand {
		return ErrWrongPhase
	}
	to, tow, err := s.choose(a, toward)
	if err != nil {
		return err
	}
	a.Path, a.Leg, a.Along, a.Speed, a.Lag, a.Tow = []string{a.Stand, to}, 0, 0, 0, 0, tow
	s.setPhase(a, Pushing)
	return nil
}

// choose finds the way to push an aircraft back.
func (s *Surface) choose(a *Aircraft, toward string) (to string, tow []facility.Point, err error) {
	arcs := s.F.Arcs(a.Stand)
	if len(arcs) == 0 {
		return "", nil, ErrNoRoute
	}
	to = arcs[0].To
	ways := s.ways(a, to, toward)
	blocked := ""
	for _, w := range ways {
		if w.cost > ways[0].cost+60 {
			break // better to wait
		}
		if blocked = s.behindTail(a, to, w.tow); blocked == "" {
			return to, w.tow, nil
		}
	}
	if blocked != "" {
		return "", nil, &Blocking{blocked}
	}
	if classOf(a.Type).span > 60 {
		return "", nil, ErrNoRoute
	}
	return to, nil, nil
}

// PushBlockedBy returns who is in the way of a pushback, or "" if it could
// begin now.
func (s *Surface) PushBlockedBy(callsign, tail, toward string) string {
	a := s.aircraft[callsign]
	if a == nil || a.Phase != AtStand {
		return ""
	}
	b := *a
	b.Tail = tail
	_, _, err := s.choose(&b, toward)
	var by *Blocking
	if errors.As(err, &by) {
		return by.Callsign
	}
	return ""
}

// Blocking is the error for a pushback with somebody behind it.
type Blocking struct{ Callsign string }

func (b *Blocking) Error() string { return ErrBlockedPush.Error() + ": " + b.Callsign }
func (b *Blocking) Unwrap() error { return ErrBlockedPush }

// behindTail returns who is in the way of a pushback: pushed to the same
// place, or on the pavement that the aircraft sweeps, or about to be.
func (s *Surface) behindTail(a *Aircraft, to string, tow []facility.Point) string {
	for _, o := range s.All() {
		if o == a || o.Phase == AtStand || o.External {
			continue
		}
		if o.Phase == Pushing && len(o.Path) > 1 && o.Path[1] == to {
			return o.Callsign
		}
		if s.comesTo(o, a, to) {
			return o.Callsign // it is about to go by
		}
		room := (classOf(a.Type).span+classOf(o.Type).span)/2 + 15
		if o.P.Dist(s.F.Node(to).P) > 1200 {
			continue
		}
		if d := s.toNode(o, slices.Index(o.Path, to)); o.Phase == Taxiing && slices.Index(o.Path, to) > o.Leg && !s.onRamp(o) && d < 1500 &&
			o.Speed > 0 && s.movement(to) {
			return o.Callsign // it comes along the taxiway
		}
		pts := []facility.Point{o.P}
		if o.Speed > 0 && o.Phase == Taxiing {
			for t := 5.0; t <= 25; t += 5 {
				pts = append(pts, s.curve(o, s.line(o), o.Lag-o.Speed*t))
			}
		}
		if len(o.Tow) > 1 && o.Phase == Pushing {
			pts = o.Tow
		}
		if (o.Phase == Landing || o.Phase == OffRunway) && len(o.In) > 1 {
			for d := 0.0; d <= comesOut/2; d += 25 { // where it comes off the runway
				pts = append(pts, s.F.Trace(o.In, 0, d))
			}
		}
		if o.Speed == 0 && !(o.Phase == Pushing && o.Along == 0) && s.sweeps(a, o, tow) {
			return o.Callsign
		}
		for d := 40.0; d < lengthOf(tow); d += 25 {
			p := along(tow, d)
			if slices.ContainsFunc(pts, func(q facility.Point) bool { return p.Dist(q) < room }) {
				return o.Callsign
			}
		}
	}
	return ""
}

// sweeps reports whether an aircraft that is pushed back along a way touches
// another one, with some room to spare, that stays where it is.
func (s *Surface) sweeps(a, o *Aircraft, tow []facility.Point) bool {
	there := outline(o.Type, o.P, o.Heading)
	for d := 40.0; d <= lengthOf(tow); d += 20 {
		p := along(tow, d)
		if apart(outline(a.Type, p, p.Bearing(along(tow, d-10))), there) < wingRoom {
			return true
		}
	}
	return false
}

// NoseAfter returns which way an aircraft would point after a pushback, for
// the tail direction it was told, or for the way to a place.
func (s *Surface) NoseAfter(callsign, tail, toward string) (float64, bool) {
	a := s.aircraft[callsign]
	if a == nil || len(s.F.Arcs(a.Stand)) == 0 {
		return 0, false
	}
	b := *a
	b.Tail = tail
	ws := s.ways(&b, s.F.Arcs(a.Stand)[0].To, toward)
	if len(ws) == 0 {
		return 0, false
	}
	return ws[0].nose, true
}

// ways lists how an aircraft can be pushed back so that it can go on from the
// place its stand leads to, the best way first.
func (s *Surface) ways(a *Aircraft, at, toward string) []faces {
	type leg struct{ at, toward string }
	first := s.F.Memo(leg{at, toward}, func() any {
		if toward != "" {
			if r, err := FindRoute(s.F, at, toward, Options{}); err == nil && len(r.Nodes) > 1 {
				return r.Nodes[1]
			}
		}
		return ""
	}).(string)
	type key struct {
		stand, first, tail string
		size               class
	}
	return s.F.Memo(key{a.Stand, first, strings.ToLower(a.Tail), classOf(a.Type)}, func() any { return s.draw(a, at, first) }).([]faces)
}

func (s *Surface) draw(a *Aircraft, at, first string) []faces {
	lane := s.F.Course(a.Stand, at)
	c := classOf(a.Type)
	tail := slices.IndexFunc(compass, func(c string) bool { return strings.EqualFold(c, a.Tail) })
	var all []faces
	for _, arc := range s.F.Arcs(at) {
		if s.F.Node(arc.To).Kind == facility.KindParking {
			continue
		}
		nose := s.F.HeadingOn(at, arc.To, 0)
		if arc.Edge.Kind == facility.EdgeRamp {
			nose = s.F.HeadingOn(at, arc.To, 30)
		}
		cost := 0.0
		if first != "" && arc.To != first {
			// It can still go the other way from there if the corner allows.
			cost = 400
			if out := math.Abs(facility.Turned(nose, s.F.HeadingOn(at, first, 0))); out > 100 {
				cost = 2000
			}
		}
		if tail >= 0 {
			cost += 10 * math.Abs(facility.Turned(nose, float64(tail)*45+180))
		}
		// The line onto a stand is for coming in. Out, the tug goes straight back
		// into the open lane; along that line only where there is no room to.
		lanes := [][]facility.Point{lane}
		if l := s.straightBack(lane, at, nose); l != nil {
			lanes = [][]facility.Point{l, lane}
		}
		for i, l := range lanes {
			found, n := false, lengthOf(l)
			for _, r := range []float64{max(80, c.radius*1.3), max(60, c.radius)} {
				for early := 0.0; early < n; early += 25 {
					tow, ok := s.sweep(a, l, n-early, nose, r)
					if ok {
						found = true
						all = append(all, faces{tow, nose, cost + 1.5*early + 100 - r + 150*float64(i)})
						break
					}
				}
			}
			if found {
				break
			}
		}
	}
	if len(all) == 0 || all[0].cost > 1500 {
		all = append(all, s.swings(a, at, lane, first, tail)...)
	}
	slices.SortStableFunc(all, func(x, y faces) int { return int(math.Copysign(1, x.cost-y.cost)) })
	return all
}

// straightBack returns the way straight back from a stand to the lane behind it,
// if the line onto the stand bends and that way comes out close to where the
// line does. nose is where the aircraft is to point then: it may stand behind
// the place that it goes on from, but hardly in front of it.
func (s *Surface) straightBack(lane []facility.Point, at string, nose float64) []facility.Point {
	p, h := lane[0], lane[0].Bearing(along(lane, 15))
	bent := false
	for d := 20.0; d < lengthOf(lane); d += 20 {
		if along(lane, d).Dist(p.Toward(h, d)) > 6 {
			bent = true
			break
		}
	}
	if !bent {
		return nil
	}
	end := s.F.Node(at).P
	ux, uy := math.Sin(nose*math.Pi/180), math.Cos(nose*math.Pi/180)
	var best []facility.Point
	least := math.Inf(1)
	for _, arc := range s.F.Arcs(at) {
		if s.F.Node(arc.To).Kind == facility.KindParking {
			continue
		}
		q := end
		for d := 0.0; d < min(260, arc.Edge.Length); d += 10 {
			next := s.F.On(at, arc.To, d+10)
			// Where the way back goes over this part of the lane.
			l, m := facility.Turned(h, p.Bearing(q)), facility.Turned(h, p.Bearing(next))
			if l*m <= 0 && math.Abs(l-m) < 90 && math.Abs(l) < 90 {
				x := q.Lerp(next, math.Abs(l)/max(1e-6, math.Abs(l-m)))
				on := (x.X-end.X)*ux + (x.Y-end.Y)*uy
				if off := x.Dist(end); on < 60 && off < least && x.Dist(p) > 60 {
					best, least = []facility.Point{p, x}, off
				}
			}
			q = next
		}
	}
	return best
}

// swings lists the ways to push an aircraft back whose way out is where its
// tail points: the tug takes the tail round in a half circle to one side.
func (s *Surface) swings(a *Aircraft, at string, lane []facility.Point, first string, tail int) []faces {
	c := classOf(a.Type)
	total := lengthOf(lane)
	var all []faces
	for _, arc := range s.F.Arcs(at) {
		if s.F.Node(arc.To).Kind == facility.KindParking {
			continue
		}
		nose := s.F.HeadingOn(at, arc.To, 30)
		for begin := c.length * .4; begin < total+10; begin += 20 {
			for _, side := range []float64{1, -1} {
				for _, r := range []float64{c.radius * 1.3, c.radius} {
					p := along(lane, begin)
					h := along(lane, begin-10).Bearing(p)
					turn := facility.Turned(h, nose+180)
					if turn*side < 0 {
						turn += 360 * side
					}
					if math.Abs(turn) < 60 || math.Abs(turn) > 250 {
						continue
					}
					tow := []facility.Point{lane[0]}
					for d := 10.0; d < begin; d += 10 {
						tow = append(tow, along(lane, d))
					}
					n := math.Ceil(math.Abs(turn) / 6)
					each := turn / n
					tow = append(tow, p)
					for range int(n) {
						p = p.Toward(h+each/2, math.Abs(each)*math.Pi/180*r)
						h += each
						tow = append(tow, p)
					}
					tow = append(tow, p.Toward(h, 10), p.Toward(h, 20))
					if !s.room(a, tow) {
						continue
					}
					// Better if it ends close to the line it goes out on.
					end := tow[len(tow)-1]
					off := math.Inf(1)
					for d := 0.0; d < total; d += 20 {
						off = min(off, end.Dist(along(lane, d)))
					}
					cost := 200 + off + math.Abs(turn)/2 + .3*begin
					if first != "" && arc.To != first {
						cost += 400
					}
					if tail >= 0 {
						cost += 10 * math.Abs(facility.Turned(nose, float64(tail)*45+180))
					}
					all = append(all, faces{tow, nose, cost})
				}
			}
		}
	}
	return all
}

// sweep draws a pushback: back along the lane, and then round so that the
// aircraft ends up with its nose the given way, in line with the point that
// is some feet down the lane. It reports whether there is pavement for it and
// room beside what does not move.
func (s *Surface) sweep(a *Aircraft, lane []facility.Point, upto, nose, radius float64) ([]facility.Point, bool) {
	c := classOf(a.Type)
	corner := along(lane, upto)
	back := math.Mod(nose+180, 360)
	// Where the arc begins depends on how far it has to turn, and that on
	// which way the lane runs there.
	set := 0.0
	var turn float64
	for range 4 {
		turn = facility.Turned(along(lane, upto-set-wheels).Bearing(along(lane, upto-set)), back)
		set = min(radius*math.Tan(min(math.Abs(turn), 150)*math.Pi/360), upto)
	}
	if math.Abs(turn) > 150 {
		return nil, false
	}
	begin := upto - set
	if begin < min(c.length*.45, upto/2) && math.Abs(turn) > 10 {
		return nil, false // it would turn at the gate
	}
	tow := []facility.Point{lane[0]}
	for d := 10.0; d < begin; d += 10 {
		tow = append(tow, along(lane, d))
	}
	p := along(lane, begin)
	h := along(lane, begin-10).Bearing(p)
	if begin < 1 {
		h = lane[0].Bearing(along(lane, 10))
	}
	turn = facility.Turned(h, back)
	n := max(1, math.Ceil(math.Abs(turn)/6))
	each := turn / n
	tow = append(tow, p)
	for range int(n) {
		p = p.Toward(h+each/2, math.Abs(each)*math.Pi/180*radius)
		h += each
		tow = append(tow, p)
	}
	// On until it is clear of the corner that it will go through forwards.
	for on := 0.0; on < 40 || p.Dist(corner) < c.length*.6 && on < 200; on += 10 {
		p = p.Toward(back, 10)
		tow = append(tow, p)
	}
	return tow, s.room(a, tow)
}

// room reports whether there is pavement for a pushback, and room for the
// wings beside buildings and the aircraft on other stands.
func (s *Surface) room(a *Aircraft, tow []facility.Point) bool {
	c := classOf(a.Type)
	length := lengthOf(tow)
	for d := min(60, c.length); d <= length+c.length/2; d += 15 {
		p := along(tow, d)
		if !s.F.Paved(p, 0) || d > c.length && d <= length && s.F.Built(p, c.span/2) {
			return false
		}
		if d <= length && d > c.length*.8 && slices.ContainsFunc(s.F.Parking(), func(n *facility.Node) bool {
			beside := 45.0
			if n.Area == "ga" {
				beside = 20
			}
			return n.ID != a.Stand && n.P.Dist(p) < c.span/2+beside && !either(s.F.Node(a.Stand), n)
		}) {
			return false
		}
	}
	return true
}

// pivot has a tug turn an aircraft that stands nose to nose with another.
func (s *Surface) pivot(a *Aircraft, dt float64) bool {
	if a.Tug == nil {
		return false
	}
	a.Speed = 0
	t := facility.Turned(a.Heading, *a.Tug)
	if math.Abs(t) <= pivoting*dt {
		a.Heading, a.Tug = *a.Tug, nil
		s.find(a)
		return false
	}
	a.Heading = math.Mod(a.Heading+math.Copysign(pivoting*dt, t)+360, 360)
	return true
}

// turnaround calls for that tug.
func (s *Surface) turnaround(a *Aircraft) {
	line := s.line(a)
	if len(line) < 2 {
		return
	}
	h := s.pointing(a, line, 0)
	a.Tug = &h
	s.notify("surface.turned_by_tug", a, "node", a.Node())
}

var _ = time.Second
