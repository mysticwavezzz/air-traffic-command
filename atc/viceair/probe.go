package viceair

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	av "github.com/mmp/vice/aviation"
	vmath "github.com/mmp/vice/math"
	"github.com/mmp/vice/sim"
	"github.com/mmp/vice/util"
)

// The radar controller looks ahead: it works out where everybody will be over
// the next minutes if they do as they were told, sees who would come too
// close, and tries out what it might say before it says it. Climbs and
// descents are taken as a range between a slow and a fast one, because how
// quickly a crew follows cannot be known.

const (
	ahead   = 150 // seconds
	every   = 5
	steps   = ahead / every
	margin  = 0.6 // miles planned for on top of those that are required
	between = 950 // feet that are planned for
)

// path is where an aircraft will be, every few seconds.
type path struct {
	x, y, hdg [steps + 1]float64
	lo, hi    [steps + 1]float64
	mine      bool // the controller can talk to it
}

// predict works out an aircraft's path if it were given some commands now.
func (r *radar) predict(ac *sim.Aircraft, commands ...string) *path {
	nm := r.a.Sim.State.NmPerLongitude
	fs := &ac.Nav.FlightState
	at := vmath.LL2NM(fs.Position, nm)
	p := &path{}
	x, y := float64(at[0]), float64(at[1])
	h := float64(vmath.MagneticToTrue(fs.Heading, fs.MagneticVariation))
	gs := float64(fs.GS)

	heading, turning := math.NaN(), 0.0
	if a, ok := ac.Nav.AssignedHeading(); ok {
		heading = float64(vmath.MagneticToTrue(a, fs.MagneticVariation))
		if t := ac.Nav.Heading.Turn; t != nil && *t == av.TurnLeft {
			turning = -1
		} else if t != nil && *t == av.TurnRight {
			turning = 1
		}
	}
	var route [][2]float64
	wps := ac.Nav.Waypoints
	if d := ac.Nav.DeferredNavHeading; d != nil && len(d.Waypoints) > 0 {
		wps = d.Waypoints
	}
	for _, wp := range wps[:min(len(wps), 6)] {
		l := vmath.LL2NM(wp.Location, nm)
		route = append(route, [2]float64{float64(l[0]), float64(l[1])})
	}
	lo, hi := span(ac)
	alt := float64(fs.Altitude)
	target := math.NaN() // unknown: anything in the span
	if a := ac.Nav.Altitude.Assigned; a != nil {
		target = float64(*a)
	}
	speed := gs
	for _, c := range commands {
		n, err := strconv.Atoi(c[1:])
		switch {
		case c[0] == 'H' && err == nil:
			heading, turning = float64(vmath.MagneticToTrue(vmath.MagneticHeading(n), fs.MagneticVariation)), 0
		case (c[0] == 'C' || c[0] == 'D') && err == nil:
			target = float64(n * 100)
		case c[0] == 'S' && err == nil:
			speed = min(gs, float64(n)+15)
		case c[0] == 'D' && err != nil:
			if f := r.fix(ac, c[1:]); f != nil {
				l := vmath.LL2NM(*f, nm)
				q := [2]float64{float64(l[0]), float64(l[1])}
				rest := route
				for i, w := range route {
					if math.Hypot(w[0]-q[0], w[1]-q[1]) < 0.1 {
						rest = route[i+1:]
						break
					}
				}
				heading, route = math.NaN(), append([][2]float64{q}, rest...)
			}
		}
	}
	if !math.IsNaN(target) {
		lo, hi = min(alt, target), max(alt, target)
	}
	const (
		slowDown, fastDown = 900.0 / 60, 2400.0 / 60
		slowUp, fastUp     = 1000.0 / 60, 3600.0 / 60
	)
	holds := ac.Nav.Heading.Hold != nil && len(route) > 0
	final := ac.Nav.Approach.Cleared && ac.ArrivalAirport == r.a.airport
	for i := range p.x {
		t := float64(i * every)
		p.x[i], p.y[i], p.hdg[i] = x, y, h
		switch {
		case math.IsNaN(target):
			p.lo[i], p.hi[i] = max(lo, alt-fastDown*t), min(hi, alt+fastUp*t)
		case target < alt:
			p.lo[i], p.hi[i] = max(target, alt-fastDown*t), max(target, alt-slowDown*max(0, t-10))
		default:
			p.lo[i], p.hi[i] = min(target, alt+slowUp*max(0, t-10)), min(target, alt+fastUp*t)
		}
		if final {
			p.lo[i] = min(p.lo[i], max(0, alt-fastDown/2*t))
		}
		for range every {
			want := h
			if holds {
				if d := math.Hypot(route[0][0]-x, route[0][1]-y); d > 5 {
					want = math.Atan2(route[0][0]-x, route[0][1]-y) * 180 / math.Pi
				}
			} else if !math.IsNaN(heading) {
				want = heading
			} else {
				for len(route) > 0 && math.Hypot(route[0][0]-x, route[0][1]-y) < 0.8 {
					route = route[1:]
				}
				if len(route) > 0 {
					want = math.Atan2(route[0][0]-x, route[0][1]-y) * 180 / math.Pi
				}
			}
			d := math.Mod(want-h+540+720, 360) - 180
			if turning != 0 && math.Abs(d) > 3 && d*turning < 0 {
				d = turning * 3
			} else if math.Abs(d) <= 3 {
				turning = 0
			}
			h += min(3, max(-3, d))
			gs += min(1, max(-1, speed-gs))
			sin, cos := math.Sincos(h * math.Pi / 180)
			x, y = x+gs/3600*sin, y+gs/3600*cos
		}
	}
	return p
}

// fix finds a point that an aircraft can be sent to.
func (r *radar) fix(ac *sim.Aircraft, name string) *vmath.Point2LL {
	for _, wp := range ac.Nav.Waypoints {
		if wp.Fix == name {
			return &wp.Location
		}
	}
	if p, ok := r.a.Sim.State.Locate(name); ok {
		return &p
	}
	return nil
}

// meet returns when two paths come too close, in seconds, and how close they
// are at worst from then on. It returns -1 if they never do.
func meet(a, b *path, miles float64) (int, float64) {
	first, worst := -1, math.Inf(1)
	for i := range a.x {
		if max(a.lo[i], b.lo[i])-min(a.hi[i], b.hi[i]) >= between {
			continue
		}
		dx, dy := a.x[i]-b.x[i], a.y[i]-b.y[i]
		d := math.Hypot(dx, dy)
		if d >= miles {
			continue
		}
		if i < steps {
			// Courses that have passed each other are separation enough.
			t := math.Abs(math.Mod(a.hdg[i]-b.hdg[i]+540+720, 360) - 180)
			if t >= 15 && math.Hypot(a.x[i+1]-b.x[i+1], a.y[i+1]-b.y[i+1]) > d {
				continue
			}
		}
		if first < 0 {
			first = i * every
		}
		worst = min(worst, d)
	}
	return first, worst
}

// conflict is two aircraft that will come too close.
type conflict struct {
	a, b string
	at   int
}

// paths predicts everybody the radar controller has to keep apart.
func (r *radar) paths() map[string]*path {
	ps := map[string]*path{}
	for cs, ac := range r.a.Sim.Aircraft {
		if !ac.IsAirborne() || ac.FlightRules != av.FlightRulesIFR || ac.OnTowerFrequency() && ac.ArrivalAirport == r.a.airport {
			continue
		}
		p := r.predict(ac)
		v := r.known[string(cs)]
		p.mine = v != nil && !v.left && r.works(string(cs)) && (v.called || r.a.Now().Sub(v.since).Seconds() >= 45)
		ps[string(cs)] = p
	}
	return ps
}

// conflicts lists who will come too close, the soonest first.
func (r *radar) conflicts(ps map[string]*path) []conflict {
	ids := util.SortedMapKeys(ps)
	var cs []conflict
	for i, a := range ids {
		for _, b := range ids[:i] {
			if r.known[a] == nil && r.known[b] == nil {
				continue
			}
			if t, _ := meet(ps[a], ps[b], r.apart-0.4); t >= 0 {
				cs = append(cs, conflict{b, a, t})
			}
		}
	}
	slices.SortStableFunc(cs, func(a, b conflict) int { return a.at - b.at })
	return cs
}

// tried is how a set of commands would work out: when the first conflict
// comes, or more than the look-ahead if none does, and how close it gets.
func (r *radar) tried(ps map[string]*path, cs string, commands ...string) (int, float64) {
	p := r.predict(r.a.Sim.Aircraft[av.ADSBCallsign(cs)], commands...)
	first, worst := ahead+every, math.Inf(1)
	for _, o := range util.SortedMapKeys(ps) {
		if o == cs {
			continue
		}
		if t, d := meet(p, ps[o], r.apart); t >= 0 {
			first, worst = min(first, t), min(worst, d)
		}
	}
	return first, worst
}

// resolve finds the least that has to be said to keep two aircraft apart.
func (r *radar) resolve(ps map[string]*path, c conflict) *proposal {
	now := r.a.Now()
	type option struct {
		cs    string
		cmds  []string
		alt   int
		hdg   int
		cost  float64
		first int
		worst float64
	}
	was, _ := meet(ps[c.a], ps[c.b], r.apart)
	var best *option
	try := func(o option) {
		o.first, o.worst = r.tried(ps, o.cs, o.cmds...)
		clear := o.first > ahead
		if !clear && o.first <= was+15 && o.worst < r.apart-margin {
			return // no better than what is coming
		}
		if best == nil {
			best = &o
			return
		}
		bc := best.first > ahead
		if clear != bc {
			if clear {
				best = &o
			}
			return
		}
		if clear && o.cost < best.cost || !clear && (o.worst > best.worst+0.3 || o.worst > best.worst-0.3 && o.first > best.first) {
			best = &o
		}
	}
	for _, cs := range []string{c.a, c.b} {
		v, ac := r.known[cs], r.a.Sim.Aircraft[av.ADSBCallsign(cs)]
		if v == nil || !ps[cs].mine || v.cleared || !v.last.IsZero() && now.Sub(v.last).Seconds() < 14 && c.at > 45 {
			continue
		}
		arrival := ac.ArrivalAirport == r.a.airport && !ac.DepartedHere()
		base := 0.0
		if v.direct {
			base = 2 // it is as good as on the approach
		}
		if i := slices.Index(r.order, cs); i >= 0 && arrival {
			base -= 0.3 * float64(min(i, 5)) // rather the one that lands later
		}
		level := int(round(float64(ac.Altitude()), 1000))
		lowest, highest := 4000, 11000
		if v.direct {
			lowest = 3000
		}
		if r.a.cfg.Enroute {
			lowest, highest = 11000, 41000
		}
		var alts []int
		for d := -4000; d <= 4000; d += 1000 {
			if a := level + d; a >= lowest && a <= highest && a <= ac.CruiseAltitude && a != v.alt {
				alts = append(alts, a)
			}
		}
		costOf := func(a int) float64 {
			c := 1 + math.Abs(float64(a-level))/1500
			if r.a.cfg.Enroute {
				return c + map[bool]float64{true: 1}[(a/1000)%2 != (ac.CruiseAltitude/1000)%2]
			}
			if arrival && a > int(ac.Altitude())+300 || !arrival && a < int(ac.Altitude())-300 {
				c += 2 // the wrong way
			}
			return c
		}
		for _, a := range alts {
			try(option{cs: cs, cmds: r.altitude(ac, a), alt: a, cost: base + costOf(a)})
		}
		cur := int(round(float64(ac.Heading()), 5))
		if h, ok := ac.Nav.AssignedHeading(); ok {
			cur = int(round(float64(h), 5))
		}
		if !v.direct || c.at < 60 {
			for _, d := range []int{20, -20, 30, -30, 45, -45, 60, -60, 90, -90} {
				h := (cur+d+360+359)%360 + 1
				hc := base + 2.5 + math.Abs(float64(d))/20
				try(option{cs: cs, cmds: []string{fmt.Sprintf("H%03d", h)}, hdg: h, cost: hc})
				if c.at < 60 {
					for _, a := range alts {
						try(option{cs: cs, cmds: append([]string{fmt.Sprintf("H%03d", h)}, r.altitude(ac, a)...), hdg: h, alt: a, cost: hc + costOf(a)})
					}
				}
			}
		}
	}
	if best == nil {
		return nil
	}
	o := *best
	return &proposal{callsign: o.cs, commands: o.cmds, urgency: 20, plain: true, then: func(v *vector) {
		v.last = now
		if o.alt != 0 {
			v.alt = o.alt
		}
		if o.hdg != 0 {
			v.heading, v.direct, v.on, v.course = o.hdg, false, nil, false
			v.keep = now.Add(45 * time.Second)
		}
	}}
}

// checked lets a routine instruction pass if it leads to no conflict that is
// not coming anyway. Otherwise it leaves out what does.
func (r *radar) checked(ps map[string]*path, p *proposal) *proposal {
	have, _ := r.tried(ps, p.callsign)
	fine := func(cmds []string) bool {
		first, _ := r.tried(ps, p.callsign, cmds...)
		return first > ahead || first >= have && have <= ahead
	}
	if fine(p.commands) {
		return p
	}
	// Part of it may do.
	for i := range p.commands {
		c := p.commands[i]
		if n := c[0]; (n == 'H' || n == 'C' || n == 'D') && len(p.commands) > 1 && fine(p.commands[i:i+1]) {
			return &proposal{callsign: p.callsign, commands: []string{c}, urgency: p.urgency, plain: true, then: func(*vector) {}}
		}
	}
	return nil
}
