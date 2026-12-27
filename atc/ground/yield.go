package ground

import (
	"math"
	"slices"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// yieldMax is how long a crew waits for traffic that does not come before it
// goes on. Nobody told to give way stands there for the rest of the day.
const yieldMax = 3 * time.Minute

// GiveWay has an aircraft let another one go first where their ways meet.
func (s *Surface) GiveWay(callsign, to string) error {
	a, o := s.aircraft[callsign], s.aircraft[to]
	if a == nil || o == nil || a == o {
		return ErrUnknown
	}
	switch a.Phase {
	case Taxiing, HoldShort, Pushed, Stationary, OffRunway:
	default:
		return ErrWrongPhase
	}
	if o.Yield == callsign {
		o.Yield = "" // it was the other way round until now
	}
	a.Yield, a.YieldSince = to, s.Now
	return nil
}

// HoldShortOf has an aircraft stop before a taxiway on its way. It fails if
// the aircraft does not come to it.
func (s *Surface) HoldShortOf(callsign, taxiway string) error {
	a := s.aircraft[callsign]
	if a == nil {
		return ErrUnknown
	}
	if a.Phase != Taxiing && a.Phase != HoldShort {
		return ErrWrongPhase
	}
	was := a.HoldAt
	if a.HoldAt = taxiway; math.IsInf(s.shortOfTaxiway(a), 1) {
		a.HoldAt = was
		return ErrNoRoute
	}
	return nil
}

// Expedite has an aircraft taxi faster until it gets a new route.
func (s *Surface) Expedite(callsign string) {
	if a := s.aircraft[callsign]; a != nil {
		a.Hurry = true
	}
}

// shortOfTaxiway returns how far the aircraft can go before it comes to the
// taxiway that it is to hold short of.
func (s *Surface) shortOfTaxiway(a *Aircraft) float64 {
	if a.HoldAt == "" {
		return math.Inf(1)
	}
	d := -a.Along
	for i := a.Leg; i < len(a.Path); i++ {
		on := i > 0 && s.name(a.Path[i-1], a.Path[i]) == a.HoldAt
		if i > a.Leg && !on {
			for _, arc := range s.F.Arcs(a.Path[i]) {
				if arc.Edge.Name == a.HoldAt {
					return max(0, d-sideGap)
				}
			}
		}
		if i+1 < len(a.Path) {
			d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
		}
	}
	return math.Inf(1)
}

func (s *Surface) name(from, to string) string {
	if e := s.F.EdgeBetween(from, to); e != nil {
		return e.Name
	}
	return ""
}

// waits returns how far the aircraft can go before it has to let the one pass
// that it was told to give way to or to follow. The order is done with once
// that one has gone by.
func (s *Surface) waits(a *Aircraft) float64 {
	if a.Yield == "" {
		return math.Inf(1)
	}
	o := s.aircraft[a.Yield]
	switch {
	case o == nil, o.Phase == AtStand, o.Phase == Rolling, o.Phase == LinedUp, s.Now.Sub(a.YieldSince) > yieldMax && o.Speed == 0 && (len(o.Out) == 0 || s.Now.Sub(a.YieldSince) > 2*yieldMax),
		o.Speed == 0 && o.BlockedBy == a.Callsign && s.Now.Sub(o.BlockedSince) > 20*time.Second: // it cannot get by
		a.Yield = ""
		return math.Inf(1)
	}
	d, way := -a.Along, o.Path
	out := (o.Phase == Pushing || o.Phase == Pushed) && len(o.Out) > 0
	if out {
		way = o.Out
	}
	for i := a.Leg; i+1 < len(a.Path); i++ {
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
		j := slices.Index(way, a.Path[i+1])
		if !out {
			j = indexFrom(way, a.Path[i+1], o.Leg)
		}
		if j < 0 {
			continue
		}
		if out || j > o.Leg || j == o.Leg && o.Along < sideGap {
			return max(0, min(d-followGap, s.besideWayOut(a, o)))
		}
	}
	// Their ways do not meet, or not any more. It may only not have its
	// clearance yet.
	if o.Phase == Taxiing && o.Speed > 0 || o.Phase == HoldShort || s.Now.Sub(a.YieldSince) > 45*time.Second {
		a.Yield = ""
	}
	return math.Inf(1)
}

// blocksWayOut says whether one with its middle at p is in the way of o where
// that comes off a ramp: the way out may run right next to a taxiway.
func (s *Surface) blocksWayOut(p facility.Point, typ string, o *Aircraft) bool {
	if o.Phase != Taxiing || !s.onRamp(o) {
		return false
	}
	x := &Aircraft{Type: typ, P: p}
	for i := o.Leg; i+1 < len(o.Path) && s.F.EdgeBetween(o.Path[i], o.Path[i+1]).Kind == facility.EdgeRamp; i++ {
		if s.alongside(x, o.Path[i], o.Path[i+1], o.Type) {
			return true
		}
	}
	return false
}

// besideWayOut returns how far the aircraft can go and still leave o room to
// come off its ramp.
func (s *Surface) besideWayOut(a, o *Aircraft) float64 {
	const look = 600.0
	if o.Phase != Taxiing || !s.onRamp(o) {
		return math.Inf(1)
	}
	line := s.line(a)
	for d := 0.0; d < look; d += 40 {
		if s.blocksWayOut(s.curve(a, line, a.Lag-d), a.Type, o) {
			return max(0, d-40)
		}
	}
	return math.Inf(1)
}

// indexFrom finds a place on what is left of a way. One that goes round comes to
// the same place twice.
func indexFrom(way []string, n string, leg int) int {
	if leg = max(0, leg); leg < len(way) {
		if j := slices.Index(way[leg:], n); j >= 0 {
			return j + leg
		}
	}
	return slices.Index(way, n)
}
