package facility

import (
	"encoding/json"
	"fmt"
	"io"
)

// fixtureJSON is the format of the synthetic test airport supplied with the
// project brief, which uses metric local coordinates.
type fixtureJSON struct {
	Schema     int    `json:"schema_version"`
	Fixture    bool   `json:"fixture_only"`
	ID         string `json:"id"`
	Desc       string `json:"description"`
	Coordinate string `json:"coordinate_space"`
	Nodes      []struct {
		ID   string
		X, Y float64
		Kind string
	}
	Edges []struct {
		From, To, Kind, Runway string
		Bidirectional          bool
	}
	Runways []struct {
		ID      string
		Entries []string `json:"entry_ids"`
	}
	Positions []struct{ ID, Kind string }
}

// LoadFixture reads the supplied synthetic airport. The result is always
// marked fictional.
func LoadFixture(r io.Reader) (*Facility, error) {
	var in fixtureJSON
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return nil, fmt.Errorf("fixture: %w", err)
	}
	if !in.Fixture || in.Coordinate != "local_meters" {
		return nil, fmt.Errorf("fixture %s: not a synthetic local-meters airport", in.ID)
	}
	f := &Facility{
		Schema: 1, ID: in.ID, Name: in.ID, Fictional: true, Notice: in.Desc,
		Sources: []Source{{ID: "fixture", Title: "Synthetic test airport", License: "project",
			Covers: "all", Verification: Fictional}},
	}
	for _, n := range in.Nodes {
		kind := n.Kind
		if kind == "runway_entry" || kind == "runway_exit" {
			kind = KindRunway
		}
		f.Nodes = append(f.Nodes, Node{ID: n.ID, Kind: kind, Label: n.ID,
			P: Point{n.X * feetPerMeter, n.Y * feetPerMeter}})
	}
	f.index()
	for _, rw := range in.Runways {
		if len(rw.Entries) != 2 {
			return nil, fmt.Errorf("fixture runway %s: want two entries", rw.ID)
		}
		a, b := f.node[rw.Entries[0]], f.node[rw.Entries[1]]
		if a == nil || b == nil {
			return nil, fmt.Errorf("fixture runway %s: missing entry", rw.ID)
		}
		// The fixture names no runway ends, so name them for their entries.
		f.Runways = append(f.Runways, Runway{
			ID: rw.ID, LengthFt: a.P.Dist(b.P), WidthFt: 150,
			Ends: [2]RunwayEnd{
				{ID: a.ID, Node: a.ID, TrueHdg: a.P.Bearing(b.P)},
				{ID: b.ID, Node: b.ID, TrueHdg: b.P.Bearing(a.P)}},
			Nodes: rw.Entries,
		})
	}
	for _, e := range in.Edges {
		if !e.Bidirectional {
			return nil, fmt.Errorf("fixture edge %s-%s: one-way edges are not supported", e.From, e.To)
		}
		edge := Edge{From: e.From, To: e.To, Kind: e.Kind}
		if e.Runway != "" {
			edge.Protects = []string{e.Runway}
		}
		if e.Kind == EdgeTaxiway {
			edge.Name = map[string]string{"TAXI_J": "J", "TAXI_K": "K"}[e.From]
			if edge.Name == "" {
				edge.Name = map[string]string{"TAXI_J": "J", "TAXI_K": "K"}[e.To]
			}
		}
		f.Edges = append(f.Edges, edge)
	}
	for _, p := range in.Positions {
		f.Positions = append(f.Positions, Position{ID: p.ID, Kind: p.Kind, RadioName: p.ID})
	}
	return f, f.finish()
}
