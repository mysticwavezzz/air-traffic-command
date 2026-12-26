package facility

import (
	"math"
	"slices"
)

// Taxiways bend, and so do the ways to the stands. An edge that is not
// straight has the places it goes by, so that aircraft stay on the pavement.

// LatLon is a place on the field as it is stored.
type LatLon [2]float64

// smooth is how far to either side of an aircraft the line is looked at for
// its heading: about half a wheelbase, so that it turns and does not snap.
const smooth = 25.0

// Course returns the line from one place to the next one, or nil if nothing
// connects them.
func (f *Facility) Course(from, to string) []Point {
	e := f.EdgeBetween(from, to)
	if e == nil {
		return nil
	}
	line := e.line
	if e.From != from {
		line = slices.Clone(line)
		slices.Reverse(line)
	}
	return line
}

// On returns the point a distance along the line from one place to the next.
func (f *Facility) On(from, to string, d float64) Point {
	e := f.EdgeBetween(from, to)
	if e == nil {
		return f.Node(from).P
	}
	if e.From != from {
		d = e.Length - d
	}
	last := len(e.line) - 1
	for i := 0; i < last; i++ {
		if n := e.parts[i]; d <= n || i+1 == last {
			return e.line[i].Lerp(e.line[i+1], max(0, min(1, d/n)))
		} else {
			d -= n
		}
	}
	return f.Node(to).P
}

// HeadingOn returns the true heading along the line at a distance from its
// start.
func (f *Facility) HeadingOn(from, to string, d float64) float64 {
	e := f.EdgeBetween(from, to)
	if e == nil {
		return 0
	}
	d = max(0, min(e.Length, d))
	near := min(smooth, d, e.Length-d)
	a, b := d-near, d+near
	if near < 1 { // at one end of it
		a, b = max(0, min(d, e.Length-smooth)), min(e.Length, max(d, smooth))
	}
	return f.On(from, to, a).Bearing(f.On(from, to, b))
}

// Facing returns the way an aircraft on a stand points: the way it came in.
func (f *Facility) Facing(stand string) float64 {
	arcs := f.Arcs(stand)
	if len(arcs) == 0 {
		return 0
	}
	return f.HeadingOn(arcs[0].To, stand, arcs[0].Edge.Length)
}

// measure sets the line of an edge and its length.
func (f *Facility) measure(e *Edge, a, b Point) {
	e.line = []Point{a}
	for _, v := range e.Via {
		e.line = append(e.line, f.Project(v[0], v[1]))
	}
	e.line = append(e.line, b)
	e.parts = make([]float64, len(e.line)-1)
	for i := range e.parts {
		e.parts[i] = e.line[i].Dist(e.line[i+1])
	}
	e.Length = 0
	for i := range e.line[1:] {
		e.Length += e.line[i].Dist(e.line[i+1])
	}
}

// Off returns how far a point is from an edge.
func (f *Facility) Off(e *Edge, p Point) float64 { return near(p, e.line) }

// Paved reports whether a point is on the pavement, or within some feet of
// it. A field whose pavement is not drawn has it everywhere.
func (f *Facility) Paved(p Point, within float64) bool {
	if len(f.Pavement) == 0 {
		return true
	}
	for i := range f.Runways {
		r := &f.Runways[i]
		if near(p, []Point{r.Ends[0].P, r.Ends[1].P}) <= r.WidthFt/2+within {
			return true
		}
	}
	return f.inside(f.paving, p) || f.edge(f.paving, p) <= within
}

// Built reports whether a point is on a building, or nearer than some feet.
func (f *Facility) Built(p Point, within float64) bool {
	return f.inside(f.walls, p) || within > 0 && f.edge(f.walls, p) < within
}

// shape is an outline, with the box around it.
type shape struct {
	pts    []Point
	lo, hi Point
}

func (f *Facility) outline(r []LatLon) shape {
	pts := make([]Point, 0, len(r)+1)
	for _, v := range r {
		pts = append(pts, f.Project(v[0], v[1]))
	}
	s := shape{pts: append(pts, pts[0]), lo: pts[0], hi: pts[0]}
	for _, p := range pts {
		s.lo, s.hi = Point{min(s.lo.X, p.X), min(s.lo.Y, p.Y)}, Point{max(s.hi.X, p.X), max(s.hi.Y, p.Y)}
	}
	return s
}

// inside counts how often a ray crosses the outlines; islands are outlines
// too.
func (f *Facility) inside(shapes []shape, p Point) bool {
	in := false
	for _, o := range shapes {
		if p.Y < o.lo.Y || p.Y > o.hi.Y || p.X > o.hi.X {
			continue
		}
		r := o.pts
		for i := range r[1:] {
			a, b := r[i], r[i+1]
			if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(p.Y-a.Y)/(b.Y-a.Y)*(b.X-a.X) {
				in = !in
			}
		}
	}
	return in
}

func (f *Facility) edge(shapes []shape, p Point) float64 {
	least := math.Inf(1)
	for _, o := range shapes {
		if math.Hypot(max(o.lo.X-p.X, p.X-o.hi.X, 0), max(o.lo.Y-p.Y, p.Y-o.hi.Y, 0)) < least {
			least = min(least, near(p, o.pts))
		}
	}
	return least
}

// near returns how far a point is from a line.
func near(p Point, line []Point) float64 {
	least := math.Inf(1)
	for i := range line[1:] {
		a, b := line[i], line[i+1]
		n := (b.X-a.X)*(b.X-a.X) + (b.Y-a.Y)*(b.Y-a.Y)
		t := 0.0
		if n > 0 {
			t = max(0, min(1, ((p.X-a.X)*(b.X-a.X)+(p.Y-a.Y)*(b.Y-a.Y))/n))
		}
		x, y := a.X+t*(b.X-a.X)-p.X, a.Y+t*(b.Y-a.Y)-p.Y
		least = min(least, x*x+y*y)
	}
	return math.Sqrt(least)
}

// Memo returns what make says about a key, which it is asked only once: for
// what follows from the map alone and takes long to work out.
func (f *Facility) Memo(key any, make func() any) any {
	if v, ok := f.corners.Load(key); ok {
		return v
	}
	v := make()
	f.corners.Store(key, v)
	return v
}
