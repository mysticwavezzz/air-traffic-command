package facility

import (
	"math"
	"testing"
)

// each runs a test at every airport with a digitized diagram.
func each(t *testing.T, test func(*testing.T, *Facility)) {
	for _, id := range []string{"KRIC", "KORF", "KRDU"} {
		t.Run(id, func(t *testing.T) {
			f, err := Builtin(id)
			if err != nil {
				t.Fatal(err)
			}
			test(t, f)
		})
	}
}

// Nobody taxies over grass or through a building: every line is on
// the pavement of the FAA's diagrams, well clear of its edge.
func TestLinesStayOnPavement(t *testing.T) {
	each(t, func(t *testing.T, f *Facility) {
		if len(f.Pavement) == 0 || len(f.Buildings) == 0 {
			t.Fatal("no outlines")
		}
		const margin = 12 // half the track of a large aircraft
		for _, e := range f.Edges {
			if e.Kind == EdgeRunway {
				continue
			}
			for d := 0.0; d <= e.Length; d += 10 {
				p := f.On(e.From, e.To, d)
				if !f.Paved(p, 0) {
					t.Errorf("%s %s-%s leaves the pavement after %.0f of %.0f ft", e.Name, e.From, e.To, d, e.Length)
					break
				}
				if !f.Paved(p, -margin) && f.edge(f.Pavement, p) < margin {
					t.Errorf("%s %s-%s is %.0f ft from the edge after %.0f ft", e.Name, e.From, e.To, f.edge(f.Pavement, p), d)
					break
				}
				if f.Built(p, margin) {
					t.Errorf("%s %s-%s goes through a building after %.0f ft", e.Name, e.From, e.To, d)
					break
				}
			}
		}
		for _, e := range f.Edges {
			for d := 60.0; e.Kind != EdgeRunway && d+60 <= e.Length; d += 10 {
				before, after := f.HeadingOn(e.From, e.To, d-30), f.HeadingOn(e.From, e.To, d+30)
				if turn := math.Abs(math.Mod(after-before+540, 360) - 180); turn > 86 { // a radius of 40 ft
					t.Errorf("%s %s-%s folds by %.0f degrees after %.0f ft", e.Name, e.From, e.To, turn, d)
					break
				}
			}
		}
		grass := map[string]Point{"KRIC": f.Project(37.508, -77.325), "KORF": f.Project(36.8965, -76.1956), "KRDU": f.Project(35.8783, -78.7962)}[f.ID]
		if f.Paved(grass, 0) {
			t.Error("the grass between the runways is paved")
		}
	})
}

// At a gate the nose points at the building, a jet bridge's length away, and
// neighbors have room for their wings.
func TestStandsFaceTheBuilding(t *testing.T) {
	each(t, func(t *testing.T, f *Facility) {
		stands := f.Parking()
		for i, n := range stands {
			sin, cos := math.Sincos(f.Facing(n.ID) * math.Pi / 180)
			ahead := func(d float64) Point { return Point{n.P.X + d*sin, n.P.Y + d*cos} }
			if n.Area == "terminal" {
				if f.Built(ahead(55), 5) {
					t.Errorf("%s: the nose is in the building", n.ID)
				}
				// Many park at an angle, with a long bridge to the door.
				seen := false
				for off := -45.0; off <= 45; off += 15 {
					sin, cos := math.Sincos((f.Facing(n.ID) + off) * math.Pi / 180)
					for d := 70.0; d <= 230; d += 20 {
						seen = seen || f.Built(Point{n.P.X + d*sin, n.P.Y + d*cos}, 0)
					}
				}
				if !seen {
					t.Errorf("%s does not face the building (%.0f degrees)", n.ID, f.Facing(n.ID))
				}
				if f.Built(n.P, 45) /* a regional jet's; see ground.Fits */ {
					t.Errorf("%s: a wing is in the building", n.ID)
				}
				// It comes in straight and does not swing its tail at the gate.
				in := f.Arcs(n.ID)[0]
				if turn := math.Abs(math.Mod(f.HeadingOn(in.To, n.ID, in.Edge.Length-40)-f.Facing(n.ID)+540, 360) - 180); turn > 12 {
					t.Errorf("%s: still turning by %.0f degrees at the stand", n.ID, turn)
				}
			}
			least := 98.0 // two regional jets; ground.Fits keeps wider ones apart
			if n.Area == "ga" {
				least = 75
			}
			for _, o := range stands[:i] {
				if d := n.P.Dist(o.P); d < least {
					t.Errorf("%s and %s are %.0f ft apart", n.ID, o.ID, d)
				}
			}
		}
	})
}

// Two taxiways are two lines: aircraft on one do not run into those on the
// other, except near where they meet.
func TestTaxiwaysKeepApart(t *testing.T) {
	each(t, func(t *testing.T, f *Facility) {
		for i := range f.Edges {
			a := &f.Edges[i]
			if a.Kind == EdgeRunway || a.Kind == EdgeRamp {
				continue
			}
			for j := range f.Edges {
				b := &f.Edges[j]
				if a.Kind == EdgeProtected && b.Kind == EdgeProtected {
					continue // curves onto a runway in both directions
				}
				if i == j || b.Kind == EdgeRunway || b.Kind == EdgeRamp {
					continue
				}
				for d := 0.0; d <= a.Length; d += 20 {
					p := f.On(a.From, a.To, d)
					away := math.Inf(1)
					for _, n := range []string{a.From, a.To} {
						if n == b.From || n == b.To {
							away = min(away, p.Dist(f.Node(n).P))
						}
						// Or where the next line does, at a crossing drawn with several.
						for _, arc := range f.Arcs(n) {
							if q := f.Node(arc.To); (q.ID == b.From || q.ID == b.To) && arc.Edge.Length < 220 {
								away = min(away, p.Dist(f.Node(n).P), p.Dist(q.P))
							}
						}
					}
					if off := near(p, b.line); away > 200 && off < 60 {
						t.Errorf("%s %s-%s and %s %s-%s are %.0f ft apart, %.0f ft from where they meet", a.Name, a.From, a.To, b.Name, b.From, b.To, off, away)
						break
					}
				}
			}
		}
	})
}

// Nobody holds short with the nose on the runway.
func TestHoldsAreClearOfRunways(t *testing.T) {
	each(t, func(t *testing.T, f *Facility) {
		for _, n := range f.Nodes {
			if n.Kind != KindHold {
				continue
			}
			for _, r := range f.Runways {
				if d := near(n.P, []Point{r.Ends[0].P, r.Ends[1].P}); d < 175 {
					t.Errorf("%s is %.0f ft from the middle of runway %s", n.ID, d, r.ID)
				}
			}
		}
	})
}
