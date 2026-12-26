package facility

import "slices"

// Every line on the ground has a purpose, and the purpose says how it is
// painted. The displays draw the lines of Marks and nothing of their own, on
// the same courses and curves that the aircraft follow.
//
// The paint of a runway itself is not here: it is standard, and follows from
// the runway's length and width.

// Purpose is what a line on the ground is for.
type Purpose string

const (
	Centerline   Purpose = "centerline"   // of a taxiway: one solid yellow line
	TurnLine     Purpose = "turn"         // the curve from one centerline onto another: solid yellow
	LeadLine     Purpose = "lead"         // the curve between a runway and a taxiway: solid yellow
	Enhanced     Purpose = "enhanced"     // beside a centerline before a runway hold: dashed yellow
	Taxilane     Purpose = "taxilane"     // on an apron, along which aircraft roll: solid yellow
	StandLead    Purpose = "stand_lead"   // onto a parking stand: solid yellow
	EdgeLine     Purpose = "edge"         // the side of a taxiway, not to be crossed: two solid yellow lines
	EdgeDashed   Purpose = "edge_dashed"  // the side of a taxiway by an apron, may be crossed: dashed yellow
	HoldRunway   Purpose = "hold"         // before a runway: two solid, two dashed
	Intermediate Purpose = "intermediate" // where to hold at a junction: one dashed line across
	Closed       Purpose = "closed"       // a yellow cross
	Unpainted    Purpose = "unpainted"    // no paint: how aircraft get from one line to another
)

// Marking is one line, or a cross at a single place.
type Marking struct {
	Purpose Purpose      `json:"purpose"`
	Basis   Verification `json:"basis,omitempty"` // approved standard, photograph or neither
	Places  []LatLon     `json:"places,omitempty"`

	// Line is where it is, in field coordinates. A hold line has the runway
	// on its left.
	Line []Point `json:"-"`
}

// seen is how much of a line must have paint under it on the photograph.
const seen = .5

// Marks returns every line of the airport.
func (f *Facility) Marks() []Marking {
	return f.Memo("marks", func() any { return f.marks() }).([]Marking)
}

func (f *Facility) marks() []Marking {
	var all []Marking
	add := func(p Purpose, basis Verification, line []Point) {
		if len(line) > 0 {
			all = append(all, Marking{Purpose: p, Basis: basis, Line: line})
		}
	}
	for i := range f.Edges {
		e := &f.Edges[i]
		parking := f.Node(e.From).Kind == KindParking || f.Node(e.To).Kind == KindParking
		p, basis := Centerline, e.Basis
		switch {
		case e.Kind == EdgeRunway:
			continue
		case parking:
			p = StandLead
		case e.Kind == EdgeRamp:
			p = Taxilane
		}
		if e.Seen > 0 && !parking {
			if basis = Surveyed; e.Seen < seen {
				p = Unpainted
			}
		} else if p == Taxilane && len(f.Turns) > 0 {
			p, basis = Unpainted, Approximate // the survey found nothing to follow
		}
		// Next to a junction there may be only the curves.
		if a, b := e.Bare[0], e.Length-e.Bare[1]; b-a > 1 {
			add(p, basis, f.piece(e, a, b))
		}
	}
	for _, t := range f.Turns {
		p := TurnLine
		if a, b := f.EdgeBetween(t.From, t.At), f.EdgeBetween(t.At, t.To); a.Kind == EdgeRunway || b.Kind == EdgeRunway {
			p = LeadLine
		}
		c := f.Corner(t.From, t.At, t.To)
		add(p, Surveyed, c.Line())
	}
	for i := range f.Nodes {
		n := &f.Nodes[i]
		if n.Kind != KindHold {
			continue
		}
		for _, arc := range f.Arcs(n.ID) {
			if arc.Edge.Kind == EdgeProtected {
				add(HoldRunway, n.Basis, f.across(n.P, f.HeadingOn(n.ID, arc.To, 0)))
				continue
			}
			// The centerline is enhanced over the last 150 feet.
			for _, side := range []float64{-1, 1} {
				var l []Point
				for d := 6.0; d <= min(150, arc.Edge.Length); d += 12 {
					l = append(l, f.On(n.ID, arc.To, d).Toward(f.HeadingOn(n.ID, arc.To, d)+90*side, 1.25))
				}
				if len(l) > 1 {
					add(Enhanced, Approximate, l)
				}
			}
		}
	}
	for _, m := range f.Painted {
		var l []Point
		for _, p := range m.Places {
			l = append(l, f.Project(p[0], p[1]))
		}
		add(m.Purpose, m.Basis, l)
	}
	return all
}

// piece is the part of a line between two distances from its beginning.
func (f *Facility) piece(e *Edge, a, b float64) []Point {
	l := []Point{f.On(e.From, e.To, a)}
	d := 0.
	for i := 1; i < len(e.line); i++ {
		if d += e.line[i].Dist(e.line[i-1]); d > a+1 && d < b-1 {
			l = append(l, e.line[i])
		}
	}
	return append(l, f.On(e.From, e.To, b))
}

// across is a line over the pavement at a place, for who goes that way.
func (f *Facility) across(p Point, heading float64) []Point {
	reach := func(side float64) Point {
		d := 25.0
		for d < 110 && f.Paved(p.Toward(heading+side, d+3), 0) {
			d += 3
		}
		if d >= 110 || len(f.Pavement) == 0 {
			d = 38
		}
		return p.Toward(heading+side, d)
	}
	return []Point{reach(90), reach(-90)}
}

// Line returns the curve as places close together.
func (c *Corner) Line() []Point {
	var l []Point
	for u := 0.; u < 1.001; u += 1. / 16 {
		l = append(l, c.at(u))
	}
	return l
}

// turn is what the photograph shows of the curve between two lines.
func (f *Facility) turn(from, at, to string) *Turn {
	i := slices.IndexFunc(f.Turns, func(t Turn) bool {
		return t.At == at && (t.From == from && t.To == to || t.From == to && t.To == from)
	})
	if i < 0 {
		return nil
	}
	return &f.Turns[i]
}

// widest is the longest part of the line from n to m that a measured curve
// at n takes.
func (f *Facility) widest(n, m string) float64 {
	most := 0.
	for i := range f.Turns {
		if t := &f.Turns[i]; t.At == n && (t.From == m || t.To == m) {
			most = max(most, t.Feet)
		}
	}
	return most
}
