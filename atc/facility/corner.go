package facility

import "math"

// Lines meet at places, but nobody turns on the spot. Around each place that
// an aircraft goes through there is a curve from one line onto the next, as
// there is on the pavement. The aircraft follow it, and the map draws it.

const (
	setback = 115.0 // feet before the place where a turn begins, if there is room
	// MaxTurn is the sharpest turn from one line onto another that is taxied.
	MaxTurn = 148.0
	// tightest is the smallest radius, in feet, that is of use to anybody.
	tightest = 34.0
)

// Corner is the curve at a place from one line onto another.
type Corner struct {
	Turn   float64 // degrees, to the right
	Set    float64 // feet before and after the place where it begins and ends
	Radius float64 // feet; what the pavement allows, for whoever needs to know
	OK     bool    // can be taxied
	Paint  bool    // it is painted there, as measured on the photograph
	pts    [4]Point
}

// Turned returns how far right one heading is of another, from -180 to 180.
func Turned(from, to float64) float64 {
	return math.Mod(to-from+900, 360) - 180
}

// Corner returns the curve from the line from-at onto the line at-to.
func (f *Facility) Corner(from, at, to string) Corner {
	k := [3]string{from, at, to}
	if c, ok := f.corners.Load(k); ok {
		return c.(Corner)
	}
	c := f.corner(from, at, to)
	f.corners.Store(k, c)
	return c
}

func (f *Facility) corner(from, at, to string) Corner {
	in, out := f.EdgeBetween(from, at), f.EdgeBetween(at, to)
	if in == nil || out == nil || from == to {
		return Corner{Turn: 180}
	}
	c := Corner{Turn: Turned(f.HeadingOn(from, at, in.Length), f.HeadingOn(at, to, 0)), Radius: math.Inf(1)}
	turn := math.Abs(c.Turn)
	shape := func(set float64) (radius float64, paved bool) {
		a, b := f.On(from, at, in.Length-set), f.On(at, to, set)
		ha, hb := f.HeadingOn(from, at, in.Length-set), f.HeadingOn(at, to, set)
		t := math.Abs(Turned(ha, hb))
		if t < 1 {
			radius = math.Inf(1)
		} else {
			radius = a.Dist(b) / 2 / math.Sin(min(t, 179)*math.Pi/360)
		}
		reach := a.Dist(b) / 3
		if t >= 1 {
			reach = min(4./3*math.Tan(t*math.Pi/720)*radius, a.Dist(b))
		}
		c.Set, c.pts = set, [4]Point{a, a.Toward(ha, reach), b.Toward(hb, -reach), b}
		for u := .15; u < .9; u += .1 {
			if !f.Paved(c.at(u), 0) {
				return radius, false
			}
		}
		return radius, true
	}
	if turn < 8 {
		c.OK = true
		shape(min(30, in.Length/2, out.Length/2))
		return c
	}
	if t := f.turn(from, at, to); t != nil {
		// Two curves on one line share it.
		room := func(e *Edge, far string) float64 { return max(e.Length/2, e.Length-f.widest(far, at)) }
		r, _ := shape(min(t.Feet, room(in, from), room(out, to)))
		c.Radius, c.OK, c.Paint = r*t.Feet/c.Set, turn <= MaxTurn, true
		c.OK = c.OK && c.Radius >= tightest
		return c
	}
	// What the pavement allows, as if the lines were long enough.
	want := setback
	if turn > 100 {
		want = min(260, 80*math.Tan(turn*math.Pi/360))
	}
	for set := want; set > 20; set *= .85 {
		if r, paved := shape(min(set, in.Length, out.Length)); paved {
			c.Radius, c.OK = r*set/c.Set, turn <= MaxTurn
			want = set
			break
		}
	}
	c.OK = c.OK && c.Radius >= tightest
	// What there is room for on these two.
	shape(min(want, in.Length/2, out.Length/2))
	return c
}

func (c *Corner) at(u float64) Point {
	v := 1 - u
	a, b, d, e := v*v*v, 3*v*v*u, 3*v*u*u, u*u*u
	return Point{a*c.pts[0].X + b*c.pts[1].X + d*c.pts[2].X + e*c.pts[3].X, a*c.pts[0].Y + b*c.pts[1].Y + d*c.pts[2].Y + e*c.pts[3].Y}
}

// Points returns the curve for drawing.
func (c *Corner) Points() [4]Point { return c.pts }

// Toward returns the point some feet from here on a true heading.
func (p Point) Toward(heading, feet float64) Point {
	sin, cos := math.Sincos(heading * math.Pi / 180)
	return Point{p.X + sin*feet, p.Y + cos*feet}
}

// Trace returns the point some feet past the leg-th place of a path, on the
// lines and the curves between them. It may be before that place or after the
// next one, and goes straight on past both ends of the path.
func (f *Facility) Trace(path []string, leg int, d float64) Point {
	if len(path) == 0 {
		return Point{}
	}
	if len(path) == 1 {
		return f.Node(path[0]).P
	}
	leg = max(0, min(leg, len(path)-1))
	if leg == len(path)-1 {
		leg--
		d += f.span(path, leg)
	}
	for d < 0 && leg > 0 {
		leg--
		d += f.span(path, leg)
	}
	n := f.span(path, leg)
	for d > n && leg+2 < len(path) {
		d -= n
		leg++
		n = f.span(path, leg)
	}
	from, to := path[leg], path[leg+1]
	switch {
	case d < 0:
		return f.Node(from).P.Toward(f.HeadingOn(from, to, 0), d)
	case d > n:
		return f.Node(to).P.Toward(f.HeadingOn(from, to, n), d-n)
	}
	if leg > 0 {
		if c := f.Corner(path[leg-1], from, to); d < c.Set {
			return c.at(.5 + d/(2*c.Set))
		}
	}
	if leg+2 < len(path) {
		if c := f.Corner(from, to, path[leg+2]); n-d < c.Set {
			return c.at(.5 - (n-d)/(2*c.Set))
		}
	}
	return f.On(from, to, d)
}

func (f *Facility) span(path []string, leg int) float64 {
	if e := f.EdgeBetween(path[leg], path[leg+1]); e != nil {
		return e.Length
	}
	return 0
}

// Remaining returns how far it is at least to a place from every other one
// from which there is a way, without taxiing along a runway. A search for a
// way goes towards the place with it, and not in every direction. crossing is
// what crossing a runway counts for, in feet.
func (f *Facility) Remaining(to string, crossing float64) map[string]float64 {
	if m, ok := f.remaining.Load(to); ok {
		return m.(map[string]float64)
	}
	// Every line can be used both ways, so this goes from the end backwards.
	m := map[string]float64{to: 0}
	type item struct {
		id string
		d  float64
	}
	todo := []item{{to, 0}}
	for len(todo) > 0 {
		b := 0
		for i := range todo {
			if todo[i].d < todo[b].d {
				b = i
			}
		}
		it := todo[b]
		todo[b] = todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if it.d > m[it.id] || it.id != to && f.node[it.id].Kind == KindParking {
			continue // nobody goes through a stand
		}
		for _, a := range f.adj[it.id] {
			if a.Edge.Kind == EdgeRunway {
				continue
			}
			d := it.d + a.Edge.Length
			if a.Edge.Kind == EdgeProtected && f.node[a.To].Kind != KindRunway && it.id != to {
				d += crossing
			}
			if old, ok := m[a.To]; !ok || d < old {
				m[a.To] = d
				todo = append(todo, item{a.To, d})
			}
		}
	}
	f.remaining.Store(to, m)
	return m
}
