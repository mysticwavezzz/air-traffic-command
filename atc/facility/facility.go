// Package facility holds airport surface layouts: the taxi graph, runways,
// parking and control positions, with the provenance of every dataset.
package facility

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
)

// Point is a position on the field in feet east and north of its reference.
type Point struct{ X, Y float64 }

func (p Point) Sub(o Point) Point    { return Point{p.X - o.X, p.Y - o.Y} }
func (p Point) Dist(o Point) float64 { return math.Sqrt((p.X-o.X)*(p.X-o.X) + (p.Y-o.Y)*(p.Y-o.Y)) }
func (p Point) Lerp(o Point, t float64) Point {
	return Point{p.X + (o.X-p.X)*t, p.Y + (o.Y-p.Y)*t}
}

// Bearing returns the true bearing from p to o, in [0, 360).
func (p Point) Bearing(o Point) float64 {
	b := math.Atan2(o.X-p.X, o.Y-p.Y) * 180 / math.Pi
	return math.Mod(b+360, 360)
}

const (
	KindParking  = "parking"
	KindJunction = "junction"
	KindHold     = "hold"
	KindRunway   = "runway"

	EdgeRamp      = "ramp"
	EdgeTaxiway   = "taxiway"
	EdgeProtected = "protected"
	EdgeRunway    = "runway"
)

// Verification is how far a dataset has been checked.
type Verification string

const (
	Official     Verification = "official"      // taken directly from a published dataset
	ChartDerived Verification = "chart-derived" // measured from a published chart; approximate
	Surveyed     Verification = "surveyed"      // measured on an aerial photograph of known date and scale
	Approximate  Verification = "approximate"   // plausible placement, not published
	Fictional    Verification = "fictional"
)

type Source struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	URL          string       `json:"url,omitempty"`
	Effective    string       `json:"effective,omitempty"`
	SHA256       string       `json:"sha256,omitempty"`
	License      string       `json:"license"`
	Covers       string       `json:"covers"`
	Verification Verification `json:"verification"`
}

type Node struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	Lat   float64 `json:"lat,omitempty"`
	Lon   float64 `json:"lon,omitempty"`
	Label string  `json:"label,omitempty"`
	Area  string  `json:"area,omitempty"` // parking only: which ramp it is on
	// Span is the widest wing, in feet, that a stand has a way in and out for,
	// if that is less than the room on it.
	Span float64 `json:"span,omitempty"`

	// Basis is where its place is from. It follows from the kind.
	Basis Verification `json:"basis,omitempty"`

	P Point `json:"-"`
}

type Edge struct {
	From     string   `json:"from"`
	To       string   `json:"to"`
	Kind     string   `json:"kind"`
	Name     string   `json:"name,omitempty"`     // taxiway designator
	Protects []string `json:"protects,omitempty"` // runways an aircraft here is occupying

	// Via are the places it goes by, if it is not straight. See course.go.
	Via []LatLon `json:"via,omitempty"`

	// Basis is where its course is from. It follows from the kind.
	Basis Verification `json:"basis,omitempty"`

	// Seen is how much of it has paint under it on the photograph, 0 to 1,
	// and Bare how many feet at each end have none, only the curves.
	Seen float64    `json:"seen,omitempty"`
	Bare [2]float64 `json:"bare,omitzero"`

	Length float64 `json:"-"`
	line   []Point
	parts  []float64 // the lengths of its parts
}

// Turn is a curved line at a junction, as it was measured on a photograph.
type Turn struct {
	From string  `json:"from"`
	At   string  `json:"at"`
	To   string  `json:"to"`
	Feet float64 `json:"feet"` // from the junction to where it begins, and to where it ends
	Seen float64 `json:"seen"` // how much of it has paint under it, 0 to 1
}

type RunwayEnd struct {
	ID      string  `json:"id"`
	Node    string  `json:"node"`
	TrueHdg float64 `json:"true_heading"`
	Lat     float64 `json:"lat,omitempty"`
	Lon     float64 `json:"lon,omitempty"`
	ElevFt  float64 `json:"elevation_ft"`

	// P is where the runway ends. Its node is where aircraft get onto it,
	// which is a little further on at most ends.
	P Point `json:"-"`
}

type Runway struct {
	ID       string       `json:"id"`
	LengthFt float64      `json:"length_ft"`
	WidthFt  float64      `json:"width_ft"`
	Ends     [2]RunwayEnd `json:"ends"`
	Nodes    []string     `json:"nodes"` // along the centerline from Ends[0] to Ends[1]
}

type Position struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"` // delivery, ground, tower, approach, center
	RadioName string `json:"radio_name"`
	Frequency string `json:"frequency"` // MHz
	Verified  bool   `json:"frequency_verified"`
	// Sector is the airspace of a center position, if its outline is known.
	Sector *Sector `json:"sector,omitempty"`
}

// Dependency names runways whose traffic conflicts although they are
// different pavement, because they cross or because their paths do.
type Dependency struct {
	Runways []string `json:"runways"`
	Reason  string   `json:"reason"`
}

// Flow is a runway configuration chosen by wind.
type Flow struct {
	ID         string   `json:"id"`
	Departures []string `json:"departures"`
	Arrivals   []string `json:"arrivals"`
}

// Airspace says which of VICE's airspaces surrounds the facility. Everything
// that differs from one facility to another is data, so that adding one takes
// a file and no code.
type Airspace struct {
	Tracon string `json:"tracon"` // VICE's name for it, e.g. PCT
	// Scenarios are the VICE scenarios whose runways and routes are used. The
	// first gives the control positions.
	Scenarios []string `json:"scenarios"`
	Airport   string   `json:"airport"` // whose weather is used
	Tower     string   `json:"tower,omitempty"`
	Center    string   `json:"center,omitempty"` // what the next facility is called on the radio
	// Next names the sector that aircraft go to by their destination, and
	// "" any others.
	Next map[string]string `json:"next"`
	// Enroute is a sector of a center: there is no airport to work, and the
	// traffic is the scenario's own.
	Enroute     bool    `json:"enroute,omitempty"`
	Traffic     float64 `json:"traffic,omitempty"`       // scales that traffic; 1 if left out
	Miles       float64 `json:"separation_nm,omitempty"` // 3 if left out
	VFR         float64 `json:"vfr,omitempty"`           // scales the VFR traffic at airports nearby
	Overflights bool    `json:"overflights,omitempty"`
	// Alternates are airports that arrivals can divert to.
	Alternates []string `json:"alternates,omitempty"`
	// Neighbors are sectors next to this facility's that others work.
	Neighbors []Sector `json:"neighbors,omitempty"`
	// Flown is who flies where, from records of real flights, for an airport
	// where the scenarios have the routes but no airlines.
	Flown []Flown `json:"flown,omitempty"`
}

// Flown is an airline's flights between the airport and another one.
type Flown struct {
	Airline string   `json:"airline"` // ICAO code
	Other   string   `json:"other"`   // the airport at the other end
	In      bool     `json:"in,omitempty"`
	Types   []string `json:"types"`
	Daily   int      `json:"daily"` // how many there are in a day, one at least
}

// Label is the name of a taxiway at one of its places on the airport diagram.
type Label struct {
	Name string `json:"name"`
	At   LatLon `json:"at"`
}

type Facility struct {
	Airspace     Airspace     `json:"airspace,omitzero"`
	Schema       int          `json:"schema_version"`
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Fictional    bool         `json:"fictional"`
	Notice       string       `json:"notice"`
	Sources      []Source     `json:"sources"`
	RefLat       float64      `json:"ref_lat,omitempty"`
	RefLon       float64      `json:"ref_lon,omitempty"`
	ElevationFt  float64      `json:"elevation_ft"`
	MagVarWest   float64      `json:"magnetic_variation_west"`
	Nodes        []Node       `json:"nodes"`
	Edges        []Edge       `json:"edges"`
	Runways      []Runway     `json:"runways"`
	Positions    []Position   `json:"positions"`
	Dependencies []Dependency `json:"runway_dependencies,omitempty"`
	Flows        []Flow       `json:"flows,omitempty"`
	HotSpots     []HotSpot    `json:"hot_spots,omitempty"`

	// Pavement and Buildings are outlines, for drawing and for checking that
	// nobody is led over grass. An outline within another is an island.
	Pavement  [][]LatLon `json:"pavement,omitempty"`
	Buildings [][]LatLon `json:"buildings,omitempty"`
	// Labels are the names of taxiways where the FAA's airport diagram prints
	// them. Displays put them in the same places.
	Labels []Label `json:"labels,omitempty"`

	// Turns are the measured curves at the junctions and Painted the lines
	// that nobody follows. See marks.go for all of them.
	Turns   []Turn    `json:"turns,omitempty"`
	Painted []Marking `json:"painted,omitempty"`

	local         *Local
	node          map[string]*Node
	adj           map[string][]Arc
	paving, walls []shape
	corners       *sync.Map // see corner.go
	remaining     *sync.Map // see Remaining
	// NoWay is for package ground: the ways that were looked for in vain.
	NoWay *sync.Map `json:"-"`
}

type HotSpot struct {
	ID    string   `json:"id"`
	Text  string   `json:"text"`
	Nodes []string `json:"nodes"`
}

// Arc is an edge seen from one of its ends.
type Arc struct {
	To   string
	Edge *Edge
}

const (
	feetPerNM    = 6076.11549
	feetPerMeter = 3.28083990
)

// Project converts a latitude and longitude to field coordinates. The flat
// approximation is good to a few inches across an airport.
func (f *Facility) Project(lat, lon float64) Point {
	return Point{
		X: (lon - f.RefLon) * 60 * feetPerNM * math.Cos(f.RefLat*math.Pi/180),
		Y: (lat - f.RefLat) * 60 * feetPerNM,
	}
}

func (f *Facility) Unproject(p Point) (lat, lon float64) {
	return f.RefLat + p.Y/(60*feetPerNM),
		f.RefLon + p.X/(60*feetPerNM*math.Cos(f.RefLat*math.Pi/180))
}

func (f *Facility) Node(id string) *Node { return f.node[id] }
func (f *Facility) Arcs(id string) []Arc { return f.adj[id] }
func (f *Facility) EdgeBetween(a, b string) *Edge {
	for _, arc := range f.adj[a] {
		if arc.To == b {
			return arc.Edge
		}
	}
	return nil
}

// Runway returns the runway that id names, either as a pair ("2/20") or as
// one end ("20"), and the index of that end, or -1 for a pair. Leading zeros
// are ignored.
func (f *Facility) Runway(id string) (*Runway, int) {
	id = strings.TrimLeft(strings.ToUpper(strings.TrimSpace(id)), "0")
	for i := range f.Runways {
		r := &f.Runways[i]
		if r.ID == id {
			return r, -1
		}
		for e := range r.Ends {
			if r.Ends[e].ID == id {
				return r, e
			}
		}
	}
	return nil, -1
}

func (f *Facility) Position(id string) *Position {
	for i := range f.Positions {
		if f.Positions[i].ID == id {
			return &f.Positions[i]
		}
	}
	return nil
}

// Radar returns the position that has the radar, or nil.
func (f *Facility) Radar() *Position {
	if f.Airspace.Enroute {
		return f.PositionOf("center")
	}
	return f.PositionOf("approach")
}

// Separation is how many miles the radar controller keeps between aircraft.
func (f *Facility) Separation() float64 {
	if f.Airspace.Miles > 0 {
		return f.Airspace.Miles
	}
	return 3
}

// PositionOf returns the first position of the given kind.
func (f *Facility) PositionOf(kind string) *Position {
	for i := range f.Positions {
		if f.Positions[i].Kind == kind {
			return &f.Positions[i]
		}
	}
	return nil
}

// Dependent reports whether traffic on runway pairs a and b conflicts.
func (f *Facility) Dependent(a, b string) bool {
	if a == b {
		return true
	}
	return slices.ContainsFunc(f.Dependencies, func(d Dependency) bool {
		return slices.Contains(d.Runways, a) && slices.Contains(d.Runways, b)
	})
}

// Taxiways lists the designators in use, sorted.
func (f *Facility) Taxiways() []string {
	var names []string
	for _, e := range f.Edges {
		if e.Name != "" && !slices.Contains(names, e.Name) {
			names = append(names, e.Name)
		}
	}
	slices.Sort(names)
	return names
}

// Meet reports whether two taxiways have a place in common.
func (f *Facility) Meet(a, b string) bool {
	at := map[string]bool{}
	for _, e := range f.Edges {
		if e.Name == a {
			at[e.From], at[e.To] = true, true
		}
	}
	return slices.ContainsFunc(f.Edges, func(e Edge) bool { return e.Name == b && (at[e.From] || at[e.To]) })
}

func (f *Facility) Parking() []*Node {
	var ps []*Node
	for i := range f.Nodes {
		if f.Nodes[i].Kind == KindParking {
			ps = append(ps, &f.Nodes[i])
		}
	}
	return ps
}

// Load reads, indexes and checks a facility bundle.
func Load(r io.Reader) (*Facility, error) {
	var f Facility
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(&f); err != nil {
		return nil, fmt.Errorf("facility: %w", err)
	}
	if f.Schema != 1 {
		return nil, fmt.Errorf("facility %s: schema version %d is not supported", f.ID, f.Schema)
	}
	for i := range f.Nodes {
		f.Nodes[i].P = f.Project(f.Nodes[i].Lat, f.Nodes[i].Lon)
	}
	if err := f.finish(); err != nil {
		return nil, err
	}
	return &f, nil
}

func (f *Facility) finish() error {
	f.index()
	if problems := f.Lint(); len(problems) > 0 {
		return fmt.Errorf("facility %s: %s", f.ID, strings.Join(problems, "; "))
	}
	return nil
}

// basis says where the parts of the map are from: runways are where the
// published data have them, taxiways and hold points were read from the
// chart, and stands and the ways over the ramps are published nowhere.
func (f *Facility) basis() {
	of := func(runway, ramp bool) Verification {
		switch {
		case f.Fictional:
			return Fictional
		case runway:
			return Official
		case ramp:
			return Approximate
		}
		return ChartDerived
	}
	for i := range f.Nodes {
		n := &f.Nodes[i]
		n.Basis = of(n.Kind == KindRunway, n.Kind == KindParking)
	}
	for i := range f.Edges {
		e := &f.Edges[i]
		e.Basis = of(e.Kind == EdgeRunway, e.Kind == EdgeRamp)
	}
}

func (f *Facility) index() {
	f.basis()
	f.paving, f.walls, f.corners, f.remaining = nil, nil, &sync.Map{}, &sync.Map{}
	f.NoWay = &sync.Map{}
	for _, r := range f.Pavement {
		f.paving = append(f.paving, f.outline(r))
	}
	for _, r := range f.Buildings {
		f.walls = append(f.walls, f.outline(r))
	}
	f.node = make(map[string]*Node, len(f.Nodes))
	f.adj = make(map[string][]Arc)
	for i := range f.Nodes {
		f.node[f.Nodes[i].ID] = &f.Nodes[i]
	}
	for i := range f.Runways {
		for j := range f.Runways[i].Ends {
			e := &f.Runways[i].Ends[j]
			if e.Lat != 0 || e.Lon != 0 {
				e.P = f.Project(e.Lat, e.Lon)
			} else if n := f.node[e.Node]; n != nil {
				e.P = n.P
			}
		}
	}
	for i := range f.Edges {
		e := &f.Edges[i]
		a, b := f.node[e.From], f.node[e.To]
		if a == nil || b == nil {
			continue // Lint reports it
		}
		f.measure(e, a.P, b.P)
		f.adj[e.From] = append(f.adj[e.From], Arc{e.To, e})
		f.adj[e.To] = append(f.adj[e.To], Arc{e.From, e})
	}
}

// Lint returns everything wrong with the bundle: dangling references,
// duplicates, unreachable pavement, runway geometry that contradicts the
// published length or heading, and any way onto a runway that does not pass
// a hold point.
func (f *Facility) Lint() []string {
	var bad []string
	add := func(format string, a ...any) { bad = append(bad, fmt.Sprintf(format, a...)) }

	if f.Airspace.Enroute {
		if len(f.Nodes)+len(f.Edges)+len(f.Runways) > 0 || f.Radar() == nil || f.RefLat == 0 {
			add("a center sector has a center position and a reference point, and no airport")
		}
	} else if f.Radar() != nil && f.Airspace.Tracon == "" && !f.Fictional {
		add("an approach position needs an airspace")
	}
	if f.Airspace.Enroute {
		centers := 0
		for _, p := range f.Positions {
			if p.Kind == "center" {
				centers++
			}
		}
		for _, p := range f.Positions {
			if p.Sector == nil && centers > 1 {
				add("%s has no outline, so it cannot be told from the other sectors", p.ID)
			} else if p.Sector != nil && !p.Sector.sound() {
				add("the sector of %s is not an area", p.ID)
			}
		}
		for i := range f.Airspace.Neighbors {
			if !f.Airspace.Neighbors[i].sound() {
				add("sector %s is not an area", f.Airspace.Neighbors[i].ID)
			}
		}
		return bad
	}
	if len(f.Nodes) == 0 {
		return []string{"no nodes"}
	}
	seen := map[string]bool{}
	for _, n := range f.Nodes {
		if seen[n.ID] {
			add("duplicate node %s", n.ID)
		}
		seen[n.ID] = true
		if math.IsNaN(n.P.X) || math.IsNaN(n.P.Y) || math.Hypot(n.P.X, n.P.Y) > 5*feetPerNM {
			add("node %s is not on the field", n.ID)
		}
	}
	pairs := map[[2]string]bool{}
	for _, e := range f.Edges {
		if !seen[e.From] || !seen[e.To] {
			add("edge %s-%s refers to a missing node", e.From, e.To)
			continue
		}
		k := [2]string{min(e.From, e.To), max(e.From, e.To)}
		if pairs[k] || e.From == e.To {
			add("edge %s-%s is repeated or a loop", e.From, e.To)
		}
		pairs[k] = true
		if e.Length <= 0 {
			add("edge %s-%s has no length", e.From, e.To)
		}
		for _, r := range e.Protects {
			if rw, end := f.Runway(r); rw == nil || end != -1 {
				add("edge %s-%s protects unknown runway %s", e.From, e.To, r)
			}
		}
		if (e.Kind == EdgeProtected || e.Kind == EdgeRunway) == (len(e.Protects) == 0) {
			add("edge %s-%s of kind %s has inconsistent protection", e.From, e.To, e.Kind)
		}
		switch e.Kind {
		case EdgeRamp, EdgeTaxiway:
			for _, id := range []string{e.From, e.To} {
				if f.node[id].Kind == KindRunway {
					add("edge %s-%s reaches runway node %s without a hold point", e.From, e.To, id)
				}
			}
		case EdgeProtected:
			for _, id := range []string{e.From, e.To} {
				if k := f.node[id].Kind; k != KindHold && k != KindRunway {
					add("protected edge %s-%s starts at %s, which is not a hold point", e.From, e.To, id)
				}
			}
		case EdgeRunway:
		default:
			add("edge %s-%s has unknown kind %q", e.From, e.To, e.Kind)
		}
	}
	reached := map[string]bool{f.Nodes[0].ID: true}
	for queue := []string{f.Nodes[0].ID}; len(queue) > 0; queue = queue[1:] {
		for _, a := range f.adj[queue[0]] {
			if !reached[a.To] {
				reached[a.To] = true
				queue = append(queue, a.To)
			}
		}
	}
	for _, n := range f.Nodes {
		if !reached[n.ID] {
			add("node %s is not connected", n.ID)
		}
	}
	for _, r := range f.Runways {
		if len(r.Nodes) < 2 || r.Nodes[0] != r.Ends[0].Node || r.Nodes[len(r.Nodes)-1] != r.Ends[1].Node {
			add("runway %s nodes do not run from end to end", r.ID)
			continue
		}
		ok := true
		for i := 1; i < len(r.Nodes); i++ {
			if e := f.EdgeBetween(r.Nodes[i-1], r.Nodes[i]); e == nil || e.Kind != EdgeRunway {
				add("runway %s is broken between %s and %s", r.ID, r.Nodes[i-1], r.Nodes[i])
				ok = false
			}
		}
		if !ok {
			continue
		}
		length := r.Ends[0].P.Dist(r.Ends[1].P)
		if r.LengthFt > 0 && math.Abs(length-r.LengthFt) > 0.01*r.LengthFt {
			add("runway %s measures %.0f ft but is published as %.0f ft", r.ID, length, r.LengthFt)
		}
		got := r.Ends[0].P.Bearing(r.Ends[1].P)
		if d := math.Abs(math.Mod(got-r.Ends[0].TrueHdg+540, 360) - 180); d > 2 {
			add("runway %s bears %.1f true but is published as %.1f", r.Ends[0].ID, got, r.Ends[0].TrueHdg)
		}
	}
	ids := map[string]bool{}
	for _, p := range f.Positions {
		if ids[p.ID] {
			add("duplicate position %s", p.ID)
		}
		ids[p.ID] = true
	}
	return bad
}
