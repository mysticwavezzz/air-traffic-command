package ground

import (
	"math"
	"strings"

	"github.com/mmp/vice/atc/facility"
)

// Authority is who decides on movement at a place on an airport.
type Authority string

const (
	NonMovement    Authority = "nonmovement"     // the airport's ramp; crews and ramp workers look after themselves
	OperatorRamp   Authority = "operator_ramp"   // a freight company's, a private operator's or a military one
	RampControlled Authority = "ramp_controlled" // nonmovement, while ground approves pushbacks there
	Movement       Authority = "movement"        // taxiways: ground
	OnRunway       Authority = "runway"          // tower
	AtHold         Authority = "hold_short"
	Unknown        Authority = "unknown"
)

// besides is how close to a taxiway an aircraft that was pushed back counts
// as being on it, in feet. The line between the ramp and the movement area is
// not surveyed in the airport's data, so this stands in for it.
const besides = 200.0

// AuthorityAt says who decides on movement at a node. controlled is whether
// ground approves pushbacks everywhere.
func AuthorityAt(f *facility.Facility, id string, controlled bool) Authority {
	n := f.Node(id)
	if n == nil {
		return Unknown
	}
	switch n.Kind {
	case facility.KindRunway:
		return OnRunway
	case facility.KindHold:
		return AtHold
	case facility.KindParking:
		if controlled {
			return RampControlled
		}
		if n.Area != "" && n.Area != "terminal" {
			return OperatorRamp
		}
		return NonMovement
	}
	for _, a := range f.Arcs(id) {
		if a.Edge.Kind != facility.EdgeRamp {
			return Movement
		}
	}
	if controlled {
		return RampControlled
	}
	return NonMovement
}

// PushOnto returns the taxiway that an aircraft pushed back from a stand ends
// up on or right beside, or "" if it stays on the ramp.
func PushOnto(f *facility.Facility, stand string) string {
	arcs := f.Arcs(stand)
	if len(arcs) == 0 {
		return ""
	}
	p, best, name := f.Node(arcs[0].To).P, besides, ""
	for i := range f.Edges {
		if e := &f.Edges[i]; e.Kind == facility.EdgeTaxiway {
			if d := f.Off(e, p); d < best {
				best, name = d, e.Name
			}
		}
	}
	return name
}

var compass = []string{"north", "northeast", "east", "southeast", "south", "southwest", "west", "northwest"}

// Compass is a direction in words.
func Compass(heading float64) string {
	return compass[int(math.Mod(heading+22.5+720, 360)/45)]
}

// swing turns an aircraft that was pushed back with its tail to where it was
// told, along whichever way leads on from there comes closest.
func (s *Surface) swing(a *Aircraft) {
	i := -1
	for j, c := range compass {
		if strings.EqualFold(c, a.Tail) {
			i = j
		}
	}
	if i < 0 {
		return
	}
	nose := float64(i)*45 + 180
	best := 400.0
	for _, arc := range s.F.Arcs(a.Node()) {
		if s.F.Node(arc.To).Kind == facility.KindParking {
			continue
		}
		h := s.F.HeadingOn(a.Node(), arc.To, 0)
		if d := math.Abs(math.Mod(h-nose+900, 360) - 180); d < best {
			best, a.Heading = d, h
		}
	}
}

// class is what an aircraft's size makes of its taxiing. The numbers are the
// game's estimates for groups of types, not any manufacturer's.
type class struct {
	accel, brake, turn, push float64 // ft/s², ft/s², ft/s, ft/s
	span                     float64 // feet
}

func classOf(typ string) class {
	is := func(ps ...string) bool {
		for _, p := range ps {
			if strings.HasPrefix(typ, p) {
				return true
			}
		}
		return false
	}
	switch {
	case is("B74", "B77", "B78", "A33", "A34", "A35", "A38", "MD11", "DC10", "C17", "C5"):
		return class{1.6, 2.8, 9 * knot, 2 * knot, 205}
	case is("B75", "B76", "A30", "A31"):
		return class{1.9, 3.1, 10 * knot, 2.2 * knot, 145}
	case is("B7", "A2", "A3", "MD", "DC9", "BCS"):
		return class{2.3, 3.5, 11 * knot, 2.5 * knot, 117}
	case is("CRJ", "E1", "E7", "E9", "DH8", "AT4", "AT7", "SF3"):
		return class{2.6, 3.7, 12 * knot, 2.7 * knot, 88}
	case is("C1", "P28", "SR2", "BE3", "PA", "DA", "M20"):
		return class{3.2, 4.5, 9 * knot, 3 * knot, 36}
	}
	return class{2.6, 3.8, 11 * knot, 2.8 * knot, 60}
}

// Span is about how wide an aircraft is, in feet.
func Span(typ string) float64 { return classOf(typ).span }
