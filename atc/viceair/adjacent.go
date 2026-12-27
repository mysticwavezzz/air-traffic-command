package viceair

import (
	"fmt"
	"math"
	"slices"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/sim"
	"github.com/mmp/vice/util"
)

// The center next door is a controller too. It keeps the arrivals apart that
// it brings, and when approach is full, or no runway is open, it holds them
// where they are, stacked, and lets them go one after another.

const (
	fullAt  = 9 // arrivals being worked by approach when center begins to hold
	roomAt  = 6 // and when it lets one go
	release = 100 * time.Second
)

const (
	meterAt = 8               // arrivals here and held when those still to come are spaced out
	takes   = 3 * time.Minute // one arrival, when they come one after another for long
	metered = 25 * time.Minute
)

// meter has arrivals that have not come in yet come later when there is more
// traffic than the airport takes, as they would wait at a gate or be slowed
// down on the way. None is taken away. It returns what it did.
func (r *radar) meter() []string {
	now := r.a.Now()
	if now.Second() != 0 || r.a.cfg.Enroute {
		return nil
	}
	load := len(r.held)
	for _, ac := range r.a.Sim.Aircraft {
		if ac.ArrivalAirport == r.a.airport && ac.IsAirborne() && ac.FlightRules == av.FlightRulesIFR && !ac.OnTowerFrequency() && !ac.DepartedHere() {
			if v := r.known[string(ac.ADSBCallsign)]; r.held[string(ac.ADSBCallsign)] == nil && (v == nil || !v.cleared) {
				load++
			}
		}
	}
	if load < meterAt {
		return nil
	}
	var did []string
	moved := false
	next := now.Add(time.Duration(load-meterAt+1) * takes)
	in := slices.Clone(r.a.Sim.Schedule.Arrivals)
	for i := range in {
		at := in[i].SpawnTime.Time()
		if at.Before(now) || in[i].DropReason != "" {
			continue
		}
		if at.After(next) || at.After(now.Add(metered)) {
			break // there is room again
		}
		if late := next.Sub(at); late >= time.Minute {
			in[i].SpawnTime = sim.NewSimTime(next)
			moved = true
			cs := in[i].Callsign
			if r.delayed[cs] += late; r.delayed[cs]-r.noted[cs] >= 5*time.Minute { // it is not worth a word every minute
				r.noted[cs] = r.delayed[cs]
				did = append(did, fmt.Sprintf("%s comes %d minutes later, for traffic", cs, int(r.delayed[cs].Round(time.Minute).Minutes())))
			}
		}
		next = next.Add(takes)
	}
	if moved {
		r.a.Sim.Schedule.Arrivals = in
		r.a.Sim.SortScheduled()
	}
	return did
}

// holding is an arrival that the center holds.
type holding struct {
	fix   string
	level int
	since time.Time
}

func (r *radar) adjacent() []string {
	now := r.a.Now()
	if now.Second()%10 != 0 {
		return nil
	}
	var did []string
	working := 0
	for cs, v := range r.known {
		// Only arrivals: many departures at once must not keep everybody out.
		if ac := r.a.Sim.Aircraft[av.ADSBCallsign(cs)]; ac != nil && ac.ArrivalAirport == r.a.airport && !ac.DepartedHere() && !v.cleared {
			working++
		}
	}
	if r.a.cfg.Enroute {
		return r.incoming()
	}
	ps := map[string]*path{}
	var mine []string // the center's, the nearest first
	far := map[string]float64{}
	for _, cs := range util.SortedMapKeys(r.a.Sim.Aircraft) {
		ac := r.a.Sim.Aircraft[cs]
		if !ac.IsAirborne() || ac.FlightRules != av.FlightRulesIFR || ac.OnTowerFrequency() {
			continue
		}
		ps[string(cs)] = r.predict(ac)
		if r.known[string(cs)] == nil && ac.ArrivalAirport == r.a.airport && !ac.DepartedHere() {
			mine = append(mine, string(cs))
			if f := r.finals[r.land]; f != nil {
				x, y := r.place(f, ac.Position())
				far[string(cs)] = x*x + y*y
			}
		}
	}
	slices.SortStableFunc(mine, func(a, b string) int { return int(far[a] - far[b]) })
	for _, cs := range util.SortedMapKeys(r.held) {
		if !slices.Contains(mine, cs) {
			// Whoever took it over did not take over the holding.
			if ac := r.a.Sim.Aircraft[av.ADSBCallsign(cs)]; ac != nil && r.known[cs] != nil {
				r.resume(ac, r.held[cs])
			}
			delete(r.held, cs)
		}
	}

	if (r.closed || working >= fullAt) && len(mine) > 0 {
		for _, cs := range mine {
			if r.held[cs] != nil {
				continue
			}
			if h := r.hold(r.a.Sim.Aircraft[av.ADSBCallsign(cs)]); h != nil {
				r.held[cs] = h
				did = append(did, cs+" held by center at "+h.fix)
			}
		}
	} else if !r.closed && working < roomAt && len(r.held) > 0 && now.Sub(r.let) >= release {
		// The one that has waited longest goes first.
		best := ""
		for _, cs := range util.SortedMapKeys(r.held) {
			if best == "" || r.held[cs].since.Before(r.held[best].since) {
				best = cs
			}
		}
		ac := r.a.Sim.Aircraft[av.ADSBCallsign(best)]
		r.resume(ac, r.held[best])
		delete(r.held, best)
		r.let = now
		did = append(did, best+" released by center")
	}

	for i, cs := range mine {
		for _, o := range mine[:i] {
			if r.held[cs] != nil && r.held[o] != nil {
				continue
			}
			t, _ := meet(ps[cs], ps[o], 5)
			if t < 0 {
				continue
			}
			// The one that is farther out stays above or goes below.
			ac := r.a.Sim.Aircraft[av.ADSBCallsign(cs)]
			lead := int(round(float64(r.a.Sim.Aircraft[av.ADSBCallsign(o)].Altitude()), 1000))
			for _, d := range []int{1000, 2000, 3000, -1000, -2000} {
				a := lead + d
				if a < 5000 || a > ac.CruiseAltitude {
					continue
				}
				p := r.predict(ac, r.altitude(ac, a)...)
				if t2, _ := meet(p, ps[o], 5); t2 < 0 || t2 > t+60 {
					ac.AssignAltitude(a, false, r.a.Sim.State.SimTime, 0)
					ps[cs] = p
					break
				}
			}
			break
		}
	}
	return did
}

// incoming has the centers around a center sector keep apart what they are
// about to hand over: the one that comes later changes its altitude, by as
// much as it takes to be clear of everybody it would meet.
func (r *radar) incoming() []string {
	ps := map[string]*path{}
	var next []string
	for _, cs := range util.SortedMapKeys(r.a.Sim.Aircraft) {
		ac := r.a.Sim.Aircraft[cs]
		if !ac.IsAirborne() || ac.FlightRules != av.FlightRulesIFR {
			continue
		}
		ps[string(cs)] = r.predict(ac)
		if fp := r.plan(ac); fp != nil && r.known[string(cs)] == nil && !r.ours(fp.TrackingController) && !r.ours(ac.ControllerFrequency) {
			next = append(next, string(cs))
		}
	}
	clear := func(cs string, p *path) int { // seconds until it meets somebody
		soonest := math.MaxInt
		for _, o := range util.SortedMapKeys(ps) {
			if o == cs {
				continue
			}
			if t, _ := meet(p, ps[o], 7); t >= 0 {
				soonest = min(soonest, t)
			}
		}
		return soonest
	}
	var did []string
	for _, cs := range next {
		if clear(cs, ps[cs]) == math.MaxInt {
			continue
		}
		ac := r.a.Sim.Aircraft[av.ADSBCallsign(cs)]
		at, best := int(round(float64(ac.Altitude()), 1000)), clear(cs, ps[cs])
		var to int
		for _, d := range []int{0, 1000, -1000, 2000, -2000, 3000, -3000, 4000, -4000} {
			a := at + d
			if a < 11000 || a > max(ac.CruiseAltitude, at) {
				continue
			}
			if t := clear(cs, r.predict(ac, r.altitude(ac, a)...)); t > best {
				to, best = a, t
			}
		}
		if to != 0 {
			ac.AssignAltitude(to, false, r.a.Sim.State.SimTime, 0)
			ps[cs] = r.predict(ac)
			did = append(did, fmt.Sprintf("%s to %d by the center before", cs, to))
		}
	}
	return did
}

// resume sends an arrival on from its holding, to the fix after the one it
// held at: sent to that one, it might circle it without ever hitting it.
func (r *radar) resume(ac *sim.Aircraft, h *holding) {
	to, held := h.fix, false
	for _, wp := range ac.Nav.Waypoints {
		if held && av.IsNamedFix(wp.Fix) {
			to = wp.Fix
			break
		}
		held = held || wp.Fix == h.fix
	}
	ac.DirectFix(to, av.TurnClosest, r.a.Sim.State.SimTime, 0)
}

// hold has an arrival hold at the first fix on its way that it can still
// slow down for.
func (r *radar) hold(ac *sim.Aircraft) *holding {
	for _, wp := range ac.Nav.Waypoints {
		at := r.a.Sim.State.NmPerLongitude
		p, q := ac.Position(), wp.Location
		dx, dy := float64(p[0]-q[0])*float64(at), float64(p[1]-q[1])*60
		if !av.IsNamedFix(wp.Fix) || dx*dx+dy*dy < 16 {
			continue
		}
		level := int(max(11000, round(float64(ac.Altitude()), 1000)))
		for used := true; used; {
			used = false
			for _, h := range r.held {
				if h.level == level {
					level, used = level+1000, true
				}
			}
		}
		h := av.Hold{Fix: wp.Fix, InboundCourse: ac.Heading(), TurnDirection: av.TurnRight, LegMinutes: 1}
		if n := ac.HoldAtFix(wp.Fix, &h); n == nil {
			return nil
		}
		ac.AssignAltitude(level, false, r.a.Sim.State.SimTime, 0)
		return &holding{fix: wp.Fix, level: level, since: r.a.Now()}
	}
	return nil
}
