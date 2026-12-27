package ground

import (
	"math"
	"slices"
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
	return f.Memo(ontoKey(stand), func() any { return pushOnto(f, stand) }).(string)
}

type ontoKey string

func pushOnto(f *facility.Facility, stand string) string {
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

// Apart returns the angle between a direction in words and a heading, or 0 if
// it is not one.
func Apart(direction string, heading float64) float64 {
	i := slices.IndexFunc(compass, func(c string) bool { return strings.EqualFold(c, direction) })
	if i < 0 {
		return 0
	}
	return math.Abs(facility.Turned(float64(i)*45, heading))
}

// class is what an aircraft's size makes of its taxiing. The numbers are the
// game's estimates for groups of types, not any manufacturer's.
type class struct {
	accel, brake, turn, push float64 // ft/s², ft/s², ft/s, ft/s
	span, length             float64 // feet
	radius                   float64 // feet, of its tightest turn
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
	case is("B74", "B77", "B78", "A33", "A34", "A35", "A38", "MD11", "DC10"), typ == "C17", typ == "C5", typ == "C5M":
		return class{1.6, 2.8, 9 * knot, 2 * knot, 205, 210, 75}
	case is("B75", "B76", "A30", "A310"):
		return class{1.9, 3.1, 10 * knot, 2.2 * knot, 145, 165, 55}
	case is("B7", "A2", "A3", "MD", "DC9", "BCS"):
		return class{2.3, 3.5, 11 * knot, 2.5 * knot, 117, 128, 45}
	case is("CRJ", "E1", "E7", "E9", "DH8", "AT4", "AT7", "SF3"):
		return class{2.6, 3.7, 12 * knot, 2.7 * knot, 88, 100, 38}
	case is("C1", "P28", "SR2", "BE3", "PA", "DA", "M20"):
		return class{3.2, 4.5, 9 * knot, 3 * knot, 36, 28, 20}
	}
	return class{2.6, 3.8, 11 * knot, 2.8 * knot, 60, 62, 30}
}

// Span is about how wide an aircraft is, in feet.
func Span(typ string) float64 { return classOf(typ).span }
