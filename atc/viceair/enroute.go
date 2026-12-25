package viceair

import (
	"fmt"
	"slices"
	"time"

	"github.com/mmp/vice/atc/facility"
	av "github.com/mmp/vice/aviation"
	vmath "github.com/mmp/vice/math"
	"github.com/mmp/vice/sim"
)

// A center sector has aircraft that cross it, climb out of it and descend
// from it. Keeping them apart is the same work as at an approach control,
// with more miles; the rest is letting them climb, starting their descents
// and passing them on.

// leaving is how close to the end of its route an aircraft is handed on.
const handOn = 45 // miles

// miles is how far an aircraft still flies here.
func (r *radar) miles(ac *sim.Aircraft) float64 {
	at, d := ac.Position(), float32(0)
	for _, wp := range ac.Nav.Waypoints {
		d += vmath.NMDistance2LL(at, wp.Location)
		at = wp.Location
	}
	return float64(d)
}

func (r *radar) enroute(ac *sim.Aircraft, v *vector) *proposal {
	now, fp := r.a.Now(), r.plan(ac)
	if fp == nil {
		return nil
	}
	if !r.ours(fp.TrackingController) {
		return &proposal{commands: []string{"FC"}, urgency: 6, then: func(v *vector) { v.last = now }}
	}
	if !v.last.IsZero() && now.Sub(v.last) < 20*time.Second || now.Before(v.keep) {
		return nil
	}
	left := r.miles(ac)
	if r.leaves(ac) {
		v.course = true // whatever else there is to do
	}
	if v.heading != 0 { // it was turned away from traffic
		for _, wp := range ac.Nav.AssignedWaypoints() {
			if !named(wp.Fix) || vmath.NMDistance2LL(ac.Position(), wp.Location) < 15 {
				continue
			}
			return &proposal{commands: []string{"D" + wp.Fix}, urgency: 5, then: func(v *vector) { v.heading, v.last = 0, now }}
		}
	}
	descends := false
	for _, wp := range ac.Nav.Waypoints {
		if ar := wp.AltitudeRestriction(); ar != nil {
			descends = true
		}
	}
	if descends && !v.via && left < 140 {
		return &proposal{commands: []string{"DVS"}, urgency: 5, then: func(v *vector) { v.via, v.last = true, now }}
	}
	if left < handOn {
		v.course = true // handoffs offers it
		return nil
	}
	if a := ac.Nav.Altitude.Assigned; !descends && !v.via && a != nil && int(*a) < ac.CruiseAltitude && int(ac.Altitude()) > int(*a)-2000 {
		if l := r.level(ac, ac.CruiseAltitude); l > int(*a) && l > int(ac.Altitude()) {
			return &proposal{commands: r.altitude(ac, l), urgency: 4, then: func(v *vector) { v.alt, v.last = l, now }}
		}
	}
	return nil
}

// leaves says whether an aircraft is about to leave the airspace of the
// facility on its way, if its outline is known.
func (r *radar) leaves(ac *sim.Aircraft) bool {
	p := r.ps[string(ac.ADSBCallsign)]
	if len(r.a.cfg.Sectors) == 0 || p == nil {
		return false
	}
	at := ac.Position()
	if !r.within(at) {
		return false // it has yet to come in, or is being handed on already
	}
	for i := range p.x {
		if r.within(vmath.NM2LL(vmath.Point2LL{float32(p.x[i]), float32(p.y[i])}, r.a.Sim.State.NmPerLongitude)) {
			continue
		}
		return true
	}
	return false
}

func (r *radar) within(p vmath.Point2LL) bool {
	return slices.ContainsFunc(r.a.cfg.Sectors, func(s facility.Sector) bool { return s.Inside(float64(p[1]), float64(p[0])) })
}

// neighbor names the sector whose airspace an aircraft gets into next, if it is
// one whose outline is known.
func (r *radar) neighbor(fp *sim.FlightPlan) string {
	for _, ac := range r.a.Sim.Aircraft {
		if len(r.a.cfg.Neighbors) == 0 || r.plan(ac) != fp {
			continue
		}
		at, h := ac.Position(), float64(vmath.MagneticToTrue(ac.Heading(), ac.Nav.FlightState.MagneticVariation))
		for d := 0.0; d < 60; d += 2 {
			lat, lon := facility.Along(float64(at[1]), float64(at[0]), h, d)
			if r.within(vmath.Point2LL{float32(lon), float32(lat)}) {
				continue
			}
			for _, n := range r.a.cfg.Neighbors {
				if n.Inside(lat, lon) && float64(ac.Altitude()) >= n.Floor {
					return n.ID
				}
			}
			return ""
		}
	}
	return ""
}

// named says whether a waypoint has a name that can be said.
func named(fix string) bool {
	if len(fix) < 3 || len(fix) > 5 {
		return false
	}
	for _, c := range fix {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}

// space has the sectors before this one deliver their aircraft with room: two
// that come in at the same place do so some time apart.
func (a *Air) space(fs *sim.FlightSchedule) {
	const room = 65 * time.Second // more than five miles
	last := map[string]sim.Time{}
	type entry struct {
		at   *sim.ScheduledFlight
		from string
	}
	var es []entry
	where := func(wps []av.Waypoint) string {
		if len(wps) == 0 {
			return ""
		}
		p := wps[0].Location
		return fmt.Sprintf("%.0f/%.0f", p[0]*3, p[1]*3)
	}
	for i := range fs.Arrivals {
		e := &fs.Arrivals[i]
		from := ""
		for _, wps := range a.Sim.State.InboundFlows[e.Group].Arrivals[e.Index].RoutesAndRunwayTransitions() {
			from = where(wps)
			break
		}
		es = append(es, entry{&e.ScheduledFlight, from})
	}
	for i := range fs.Overflights {
		e := &fs.Overflights[i]
		es = append(es, entry{&e.ScheduledFlight, where(a.Sim.State.InboundFlows[e.Group].Overflights[e.Index].Waypoints)})
	}
	slices.SortStableFunc(es, func(a, b entry) int { return a.at.SpawnTime.Compare(b.at.SpawnTime) })
	for _, e := range es {
		if l, ok := last[e.from]; ok && e.at.SpawnTime.Before(l.Add(room)) {
			e.at.SpawnTime = l.Add(room)
		}
		last[e.from] = e.at.SpawnTime
	}
}
