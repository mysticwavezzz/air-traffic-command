package facility

import (
	"cmp"
	"math"
	"slices"
)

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

// paintedTurn is the least paint under a curve for it to be drawn as paint: the survey's SURE.
const paintedTurn = .6

func (f *Facility) marks() []Marking {
	// A line that is not drawn up to a junction has to end on a curve. Where it
	// would end on nothing, it is drawn all the way.
	whole := map[*Edge][2]bool{}
	for range 3 {
		all := f.draw(whole)
		var kept []stretch
		for _, m := range all {
			if _, ok := lineRank[m.Purpose]; ok && len(m.Line) > 1 {
				kept = append(kept, stretch{m.Line, boxOf(m.Line)})
			}
		}
		more := false
		for i := range f.Edges {
			e := &f.Edges[i]
			for end := range 2 {
				b := f.bare(e, end)
				if b <= 0 || whole[e][end] {
					continue
				}
				d := b
				if end == 1 {
					d = e.Length - b
				}
				p := f.On(e.From, e.To, d)
				if touching(kept, p) < 2 {
					w := whole[e]
					w[end] = true
					whole[e], more = w, true
				}
			}
		}
		if !more {
			return all
		}
	}
	return f.draw(whole)
}

// trimmed takes off what is left of a line after its last meeting with another
// one, where it leads nowhere: not to a stand, an end of the map or a runway.
func (f *Facility) trimmed(all []Marking) []Marking {
	const most = 220. // feet: a longer one is no remainder
	var ends []Point
	for i := range f.Nodes {
		if n := &f.Nodes[i]; n.Kind == KindParking || len(f.Arcs(n.ID)) < 2 {
			ends = append(ends, n.P)
		}
	}
	routes := func(m Marking) bool {
		_, ok := lineRank[m.Purpose]
		return ok && m.Purpose != LeadLine && len(m.Line) > 1
	}
	kept := make([]stretch, len(all))
	for i, m := range all {
		if _, ok := lineRank[m.Purpose]; ok && len(m.Line) > 1 {
			kept[i] = stretch{m.Line, boxOf(m.Line)}
		} else {
			kept[i].box = [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		}
	}
	meets := func(i int, p Point) bool {
		return touching(kept[:i], p)+touching(kept[i+1:], p) > 0
	}
	loose := func(i int, p Point) bool {
		return !meets(i, p) && !slices.ContainsFunc(ends, func(q Point) bool { return q.Dist(p) < 12 })
	}
	// A short link between two lines was taken for one of them: they are joined.
	const link = 45.
	for i := range all {
		if !routes(all[i]) {
			continue
		}
		for range 2 {
			l := all[i].Line
			slices.Reverse(l)
			if !loose(i, l[0]) {
				continue
			}
			back := l[min(len(l)-1, max(1, len(l)/2))]
			to, d := l[0], link
			for j := range kept {
				for k := 1; j != i && k < len(kept[j].line); k++ {
					b := &kept[j].box
					if l[0].X < b[0]-link || l[0].X > b[2]+link || l[0].Y < b[1]-link || l[0].Y > b[3]+link {
						break
					}
					// Only onward: not back to a line that it comes from.
					if q := closest(l[0], kept[j].line[k-1], kept[j].line[k]); q.Dist(l[0]) < d && q.Dist(back) > l[0].Dist(back) {
						to, d = q, q.Dist(l[0])
					}
				}
			}
			if d < link {
				l = append([]Point{to}, l...)
				all[i].Line, kept[i] = l, stretch{l, boxOf(l)}
			}
		}
	}
	for i := range all {
		if !routes(all[i]) {
			continue
		}
		for range 2 {
			l := all[i].Line
			slices.Reverse(l) // each end once
			if len(l) < 2 || !loose(i, l[0]) {
				continue
			}
			l = resampled(l, 3)
			d, at := 0., 0
			for k := 1; k < len(l) && d < most; k++ {
				if d += l[k].Dist(l[k-1]); meets(i, l[k]) {
					at = k
					break
				}
			}
			switch {
			case at > 0:
				l = l[at:]
			case d < most: // it meets nothing at all
				l = nil
			}
			all[i].Line, kept[i] = l, stretch{l, boxOf(l)}
		}
	}
	return slices.DeleteFunc(all, func(m Marking) bool { return len(m.Line) == 0 || len(m.Line) < 2 && m.Purpose != Closed })
}

// touching is how many of the lines go through a place.
func touching(lines []stretch, p Point) int {
	n := 0
	for i := range lines {
		if _, d := beside(lines[i:i+1], p); d < 3 {
			n++
		}
	}
	return n
}

// draw returns the lines, those of whole up to the junctions at those ends.
func (f *Facility) draw(whole map[*Edge][2]bool) []Marking {
	var all []Marking
	add := func(p Purpose, basis Verification, line []Point) {
		// A line leads up to a runway's edge and is not drawn on the runway.
		pieces := [][]Point{line}
		if p != HoldRunway {
			pieces = f.outsideRunways(line)
		}
		for _, l := range pieces {
			if len(l) > 0 {
				all = append(all, Marking{Purpose: p, Basis: basis, Line: l})
			}
		}
	}
	for i := range f.Edges {
		e := &f.Edges[i]
		parking := f.Node(e.From).Kind == KindParking || f.Node(e.To).Kind == KindParking
		p, basis := Centerline, e.Basis
		switch {
		case e.Kind == EdgeRunway:
			continue
		case e.Kind == EdgeProtected:
			// From the hold line up to the runway's edge, where add stops it.
			if e.Seen > 0 && e.Seen < seen && f.painted(e) {
				continue // another one from the same hold line is painted, and this one is not
			}
			p = LeadLine
		case parking:
			p = StandLead
		case e.Kind == EdgeRamp:
			p = Taxilane
		}
		if e.Seen > 0 && !parking && p != LeadLine {
			// A route is one line from end to end, also where its paint is too
			// faint to be seen. How sure it is stands in the basis, not in the look.
			if basis = Surveyed; e.Seen < seen {
				basis = Approximate
			}
		} else if p == Taxilane && len(f.Turns) > 0 {
			basis = Approximate // the survey found nothing to follow
		}
		// Next to a junction there may be only the curves.
		a, b := f.bare(e, 0), e.Length-f.bare(e, 1)
		if whole[e][0] {
			a = 0
		}
		if whole[e][1] {
			b = e.Length
		}
		if b-a > 1 {
			add(p, basis, f.piece(e, a, b))
		}
	}
	turns := slices.Clone(f.Turns)
	slices.SortStableFunc(turns, func(a, b Turn) int { return cmp.Compare(b.Seen, a.Seen) })
	for _, t := range turns {
		if t.Seen < paintedTurn {
			continue // the aircraft go round this curve, but no paint lies under it
		}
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
		// One bar, square to the way over it that is seen best.
		var way *Arc
		for _, arc := range f.Arcs(n.ID) {
			if arc.Edge.Kind == EdgeProtected && (way == nil || arc.Edge.Seen > way.Edge.Seen) {
				way = &arc
			}
		}
		if way != nil {
			line := f.across(n.P, f.HeadingOn(n.ID, way.To, 0))
			// Where two lines come to one bar, each has its own place on it.
			if !slices.ContainsFunc(all, func(m Marking) bool {
				return m.Purpose == HoldRunway && near(n.P, m.Line) < 15
			}) {
				add(HoldRunway, n.Basis, line)
				continue
			}
		}
	}
	for _, m := range f.Painted {
		if m.Purpose != Closed {
			continue // sides and dashes are found only in bits; beside the centerlines they look like more lines that come and go
		}
		var l []Point
		for _, p := range m.Places {
			l = append(l, f.Project(p[0], p[1]))
		}
		add(m.Purpose, m.Basis, l)
	}
	return f.trimmed(dedupe(all))
}

// painted reports whether another line from the same hold line to a runway is painted.
func (f *Facility) painted(e *Edge) bool {
	for _, n := range []string{e.From, e.To} {
		if f.Node(n).Kind != KindHold {
			continue
		}
		for _, a := range f.Arcs(n) {
			if a.Edge != e && a.Edge.Kind == EdgeProtected && (a.Edge.Seen >= seen || a.Edge.Seen > e.Seen) {
				return true
			}
		}
	}
	return false
}

// bare is how many feet at an end of a line are not drawn, because the curves
// alone lead on from there. Where the way goes straight on, or no curve is
// drawn, the line goes up to the junction: else it would stop short of it.
func (f *Facility) bare(e *Edge, end int) float64 {
	if e.Bare[end] <= 0 {
		return 0
	}
	at, far := e.From, e.To
	if end == 1 {
		at, far = far, at
	}
	in := math.Mod(f.HeadingOn(at, far, 0)+180, 360)
	curve := false
	for _, a := range f.Arcs(at) {
		if a.Edge == e {
			continue
		}
		if math.Abs(Turned(in, f.HeadingOn(at, a.To, 0))) < 35 {
			return 0
		}
		if t := f.turn(far, at, a.To); t != nil && t.Seen >= paintedTurn {
			curve = true
		}
	}
	if !curve {
		return 0
	}
	return e.Bare[end]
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

// outsideRunways takes the parts of a line that lie on a runway's paving out of
// it, so that a line leads up to the runway's edge and stops there. What is left
// comes in pieces.
func (f *Facility) outsideRunways(line []Point) [][]Point {
	var pieces [][]Point
	var run []Point
	for _, p := range resampled(line, 3) {
		if f.onRunwayPaving(p) {
			if len(run) > 1 {
				pieces = append(pieces, run)
			}
			run = nil
			continue
		}
		run = append(run, p)
	}
	if len(run) > 1 {
		pieces = append(pieces, run)
	}
	return pieces
}

// onRunwayPaving reports whether a point lies on a runway, between its edges.
func (f *Facility) onRunwayPaving(p Point) bool {
	for i := range f.Runways {
		r := &f.Runways[i]
		if near(p, []Point{r.Ends[0].P, r.Ends[1].P}) < r.WidthFt/2 {
			return true
		}
	}
	return false
}

// resampled returns a line with its points at most step feet apart, so that
// where it lies on a runway can be told from its points.
func resampled(l []Point, step float64) []Point {
	if len(l) < 2 {
		return l
	}
	out := []Point{l[0]}
	for i := 1; i < len(l); i++ {
		a, b := l[i-1], l[i]
		n := int(math.Ceil(a.Dist(b) / step))
		for k := 1; k <= n; k++ {
			out = append(out, a.Lerp(b, float64(k)/float64(n)))
		}
	}
	return out
}

// lineRank is the order in which the lines along the pavement are kept. Where
// two of them lie on one stretch, the first is drawn and the other is not. A
// taxiway's own line comes before the curves off it.
var lineRank = map[Purpose]int{Centerline: 0, Taxilane: 1, TurnLine: 2, LeadLine: 2, StandLead: 3, Unpainted: 4}

const (
	sameLine = 1.5 // feet: two lines so close are one line
	apart    = 11. // feet: a line that nowhere gets so far from another is the same line, measured twice
	easeIn   = 70. // feet over which a line that does not quite meet another is led onto it
)

type stretch struct {
	line []Point
	box  [4]float64
}

func boxOf(l []Point) [4]float64 {
	b := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, p := range l {
		b[0], b[1] = math.Min(b[0], p.X), math.Min(b[1], p.Y)
		b[2], b[3] = math.Max(b[2], p.X), math.Max(b[3], p.Y)
	}
	return b
}

// beside returns the place on the lines already drawn that is closest to a
// point, and how far away it is, if that is less than apart.
func beside(kept []stretch, p Point) (Point, float64) {
	best, at := math.Inf(1), p
	for i := range kept {
		k := &kept[i]
		if p.X < k.box[0]-apart || p.X > k.box[2]+apart || p.Y < k.box[1]-apart || p.Y > k.box[3]+apart {
			continue
		}
		for j := 1; j < len(k.line); j++ {
			if q := closest(p, k.line[j-1], k.line[j]); q.Dist(p) < best {
				best, at = q.Dist(p), q
			}
		}
	}
	return at, best
}

func closest(p, a, b Point) Point {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.
	if n := dx*dx + dy*dy; n > 0 {
		t = math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/n))
	}
	return a.Lerp(b, t)
}

// dedupe draws each stretch of the pavement once. A curve leaves the line that
// it comes from slowly: up to where they part there is one line, and from there
// on two, which are joined. A line that never parts from those already drawn is
// the same line again and is left out.
func dedupe(all []Marking) []Marking {
	var out []Marking
	for _, m := range all {
		if _, ok := lineRank[m.Purpose]; !ok {
			out = append(out, m)
		}
	}
	var kept []stretch
	for rank := 0; rank <= 4; rank++ {
		for _, m := range all {
			if r, ok := lineRank[m.Purpose]; !ok || r != rank {
				continue
			}
			for _, l := range parted(kept, m.Line) {
				out = append(out, Marking{Purpose: m.Purpose, Basis: m.Basis, Line: l})
				kept = append(kept, stretch{l, boxOf(l)})
			}
		}
	}
	return out
}

// parted returns the parts of a line that are not along the lines drawn already.
func parted(kept []stretch, line []Point) [][]Point {
	line = resampled(line, 3)
	n := len(line)
	at, d := make([]Point, n), make([]float64, n)
	for i, p := range line {
		at[i], d[i] = beside(kept, p)
	}
	var out [][]Point
	for i := 0; i < n; {
		if d[i] < apart {
			i++
			continue
		}
		j := i // from i to j it is clear of the others
		for j+1 < n && d[j+1] >= apart {
			j++
		}
		// Back to where it left them, and on to where it comes to them.
		a, b := i, j
		for a > 0 && d[a] > sameLine && d[a-1] < d[a] {
			a--
		}
		for b+1 < n && d[b] > sameLine && d[b+1] < d[b] {
			b++
		}
		next := max(b, j) + 1
		// Two clear parts with a place between them where it only passes near are one.
		for next < n && d[b] > sameLine && b+1 < n {
			k := b + 1
			for k < n && d[k] < apart && d[k] > sameLine {
				k++
			}
			if k == n || d[k] < apart {
				break
			}
			for k+1 < n && d[k+1] >= apart {
				k++
			}
			for b = k; b+1 < n && d[b] > sameLine && d[b+1] < d[b]; {
				b++
			}
			next = b + 1
		}
		l := slices.Clone(line[a : b+1])
		lead(l, at[a], d[a])
		slices.Reverse(l)
		lead(l, at[b], d[b])
		slices.Reverse(l)
		if len(l) > 1 && length(l) >= 6 {
			out = append(out, l)
		}
		i = next
	}
	return out
}

// lead moves the beginning of a line onto the place where it meets another.
func lead(l []Point, to Point, d float64) {
	if d >= apart || len(l) == 0 {
		return
	}
	dx, dy, s := to.X-l[0].X, to.Y-l[0].Y, 0.
	reach := math.Min(easeIn, length(l))
	for i := range l {
		if i > 0 {
			s += l[i].Dist(l[i-1])
		}
		if s >= reach {
			break
		}
		k := 1 - s/reach
		k = k * k * (3 - 2*k)
		l[i] = Point{l[i].X + dx*k, l[i].Y + dy*k}
	}
}

func length(l []Point) float64 {
	s := 0.
	for i := 1; i < len(l); i++ {
		s += l[i-1].Dist(l[i])
	}
	return s
}
