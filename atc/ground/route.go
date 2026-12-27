// Package ground moves aircraft over an airport's taxi graph. An aircraft
// enters a protected edge only with an explicit authorization for every
// runway the edge protects, and only while no conflicting aircraft holds
// that runway's occupancy token.
package ground

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/mmp/vice/atc/facility"
)

var (
	ErrNoRoute      = errors.New("no taxi route")
	ErrBadTaxiway   = errors.New("no such taxiway")
	ErrUnknown      = errors.New("aircraft is not on the surface")
	ErrNotAtRunway  = errors.New("aircraft is not holding at that runway")
	ErrWrongPhase   = errors.New("aircraft cannot do that now")
	ErrDuplicate    = errors.New("callsign is already on the surface")
	ErrStandInUse   = errors.New("stand is occupied")
	ErrBlockedPush  = errors.New("traffic behind")
	ErrUnknownPlace = errors.New("no such place on the field")
)

// Route is a path over the graph.
type Route struct {
	Nodes  []string `json:"nodes"`
	Length float64  `json:"length_ft"`
}

// Options constrain a route.
type Options struct {
	Via []string // taxiways to use, in order
	// Avoid is a node the path must not start by going to, so that an
	// aircraft is not routed back through its own tail.
	Avoid string
	// Behind is the place it comes from, or Nose, if Pointed is set, the way
	// it points. The first turn has to be one that it can make from there.
	Behind  string
	Nose    float64
	Pointed bool
	// Penalty adds feet to the cost of going from one node to the next; a
	// negative value forbids it.
	Penalty func(from, to string) float64
}

type routeKey struct {
	node string
	via  int    // how many of the named taxiways have been joined
	from string // where it came from, which says where it can turn
}

type routeItem struct {
	key   routeKey
	cost  float64 // so far
	whole float64 // and with what is left at least
	seq   int     // breaks ties the same way every run
}

type routeHeap []routeItem

func (h routeHeap) Len() int { return len(h) }
func (h routeHeap) Less(i, j int) bool {
	if h[i].whole != h[j].whole {
		return h[i].whole < h[j].whole
	}
	return h[i].seq < h[j].seq
}
func (h routeHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *routeHeap) Push(x any)   { *h = append(*h, x.(routeItem)) }
func (h *routeHeap) Pop() any {
	o := *h
	x := o[len(o)-1]
	*h = o[:len(o)-1]
	return x
}

// crossingPenalty is how many feet of taxiing a runway crossing is worth
// avoiding.
const crossingPenalty = 9000.0

// FindRoute returns the shortest path from one node to another. If via names
// taxiways, the path must use them in that order and no others; ramps and
// the runways to be crossed need not be named.
//
// It does not go by the same place twice, unless that is the only way.
func FindRoute(f *facility.Facility, from, to string, opt Options) (Route, error) {
	// That there is none takes the longest to find out, and is asked again and
	// again by those who wait for one. A penalty only makes ways longer or
	// fewer, so what cannot be done without one cannot be done with it.
	k := vain{from, to, opt.Behind, opt.Avoid, strings.Join(opt.Via, " "), opt.Nose, opt.Pointed}
	if err, ok := f.NoWay.Load(k); ok {
		return Route{}, err.(error)
	}
	r, err := findRoute(f, from, to, opt, false)
	if errors.Is(err, ErrNoRoute) {
		if r, err = findRoute(f, from, to, opt, true); errors.Is(err, ErrNoRoute) && opt.Penalty == nil {
			f.NoWay.Store(k, err)
		}
	}
	return r, err
}

type vain struct {
	from, to, behind, avoid, via string
	nose                         float64
	pointed                      bool
}

func findRoute(f *facility.Facility, from, to string, opt Options, loops bool) (Route, error) {
	via, avoid := slices.Clone(opt.Via), opt.Avoid
	if f.Node(from) == nil || f.Node(to) == nil {
		return Route{}, ErrUnknownPlace
	}
	names := f.Taxiways()
	for i, v := range via {
		via[i] = strings.ToUpper(v)
		if !slices.Contains(names, via[i]) {
			return Route{}, fmt.Errorf("%w: %s", ErrBadTaxiway, v)
		}
	}

	start := routeKey{node: from, from: opt.Behind}
	cost := map[routeKey]float64{start: 0}
	prev := map[routeKey]routeKey{}
	left := f.Remaining(to, crossingPenalty)
	if _, ok := left[from]; !ok {
		return Route{}, fmt.Errorf("%w from %s to %s", ErrNoRoute, from, to)
	}
	h := &routeHeap{{key: start}}
	seq := 0
	for h.Len() > 0 {
		it := heap.Pop(h).(routeItem)
		if it.cost > cost[it.key] {
			continue
		}
		if it.key.node == to && it.key.via >= len(via) {
			r := Route{}
			for k := it.key; ; k = prev[k] {
				r.Nodes = append(r.Nodes, k.node)
				if k == start {
					break
				}
			}
			slices.Reverse(r.Nodes)
			for i := 1; i < len(r.Nodes); i++ {
				r.Length += f.EdgeBetween(r.Nodes[i-1], r.Nodes[i]).Length
			}
			return r, nil
		}
		for _, a := range f.Arcs(it.key.node) {
			if it.key == start && a.To == avoid {
				continue
			}
			if it.key == start && opt.Pointed && len(f.Pavement) > 0 &&
				math.Abs(facility.Turned(opt.Nose, f.HeadingOn(from, a.To, 0))) > facility.MaxTurn {
				continue
			}
			sharp := 0.0
			if len(f.Pavement) > 0 && it.key.from != "" {
				k := f.Corner(it.key.from, it.key.node, a.To)
				if !k.OK {
					continue
				}
				sharp = tightCost(k)
			}
			next, c, ok := step(f, it.key, a, via, to)
			if !ok {
				continue
			}
			if opt.Penalty != nil {
				p := opt.Penalty(it.key.node, a.To)
				if p < 0 {
					continue
				}
				c += p
			}
			c += it.cost + sharp
			ahead, ok := left[a.To]
			if !ok {
				continue
			}
			if !loops && a.To != to {
				k := it.key
				for k.node != a.To && k != start {
					k = prev[k]
				}
				if k.node == a.To {
					continue
				}
			}
			if old, seen := cost[next]; !seen || c < old {
				cost[next], prev[next] = c, it.key
				seq++
				heap.Push(h, routeItem{next, c, c + ahead, seq})
			}
		}
	}
	if len(via) > 0 {
		return Route{}, fmt.Errorf("%w from %s to %s via %s", ErrNoRoute, from, to, strings.Join(via, " "))
	}
	return Route{}, fmt.Errorf("%w from %s to %s", ErrNoRoute, from, to)
}

// tightCost is what it is worth, in feet of taxiing, not to turn where the lines
// are too short for a curve that an aircraft follows well.
func tightCost(c facility.Corner) float64 {
	t := math.Abs(c.Turn)
	if t < 25 {
		return 0
	}
	return 4 * max(0, 50-c.Set/math.Tan(min(t, 170)*math.Pi/360))
}

// rampPenalty is the cost in feet of cutting across a ramp between two named
// taxiways.
const rampPenalty = 2500

// step extends a path by an arc, if the arc may be taken.
func step(f *facility.Facility, k routeKey, a facility.Arc, via []string, to string) (routeKey, float64, bool) {
	next, c := routeKey{node: a.To, via: k.via, from: k.node}, a.Edge.Length
	switch a.Edge.Kind {
	case facility.EdgeRunway:
		return next, 0, false // taxiing along a runway is a separate operation
	case facility.EdgeProtected:
		// The runway's far side is reached by a second protected edge, so
		// each crossing is counted once, on entry.
		if f.Node(k.node).Kind != facility.KindRunway && a.To != to {
			c += crossingPenalty
		}
	}
	if a.To != to && f.Node(a.To).Kind == facility.KindParking {
		return next, 0, false
	}
	if len(via) == 0 || a.Edge.Name == "" {
		if len(via) > 0 && k.via > 0 && k.via < len(via) && a.Edge.Kind == facility.EdgeRamp {
			c += rampPenalty // the named taxiways are expected to be contiguous
		}
		return next, c, true
	}
	switch {
	case k.via > 0 && a.Edge.Name == via[k.via-1]:
	case k.via < len(via) && a.Edge.Name == via[k.via]:
		next.via++
	default:
		return next, 0, false
	}
	return next, c, true
}

// TaxiwaysOf names the taxiways a route uses, in order.
func TaxiwaysOf(f *facility.Facility, nodes []string) []string {
	var names []string
	for i := 1; i < len(nodes); i++ {
		e := f.EdgeBetween(nodes[i-1], nodes[i])
		if e != nil && e.Name != "" && (len(names) == 0 || names[len(names)-1] != e.Name) {
			names = append(names, e.Name)
		}
	}
	return names
}

// Crossings lists the runways a route enters, in order, leaving out the one
// at its end if the route ends on a runway.
func Crossings(f *facility.Facility, nodes []string) []string {
	var rwys []string
	for i := 1; i < len(nodes); i++ {
		e := f.EdgeBetween(nodes[i-1], nodes[i])
		if e == nil || e.Kind != facility.EdgeProtected {
			continue
		}
		if f.Node(nodes[i]).Kind != facility.KindRunway && f.Node(nodes[i-1]).Kind != facility.KindRunway {
			// From one hold line to another past the end of a runway.
			for _, r := range e.Protects {
				if !slices.Contains(rwys, r) {
					rwys = append(rwys, r)
				}
			}
			continue
		}
		if f.Node(nodes[i]).Kind != facility.KindRunway || i == len(nodes)-1 {
			continue
		}
		if r := RunwayAt(f, nodes[i]); r != nil {
			rwys = append(rwys, r.ID)
		}
	}
	return rwys
}

// Ahead returns the runway that somebody who goes from a hold line to the next
// place needs a clearance for: the one that it is on, or the one whose end the
// way passes. It is nil if there is none.
func Ahead(f *facility.Facility, from, to string) *facility.Runway {
	if r := RunwayAt(f, to); r != nil {
		return r
	}
	if e := f.EdgeBetween(from, to); e != nil && e.Kind == facility.EdgeProtected && f.Node(from).Kind == facility.KindHold {
		r, _ := f.Runway(e.Protects[0])
		return r
	}
	return nil
}

// RunwayAt returns the runway that a node is on, or nil.
func RunwayAt(f *facility.Facility, node string) *facility.Runway {
	for i := range f.Runways {
		if slices.Contains(f.Runways[i].Nodes, node) {
			return &f.Runways[i]
		}
	}
	return nil
}
