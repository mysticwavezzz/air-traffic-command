package facility

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func kric(t *testing.T) *Facility {
	t.Helper()
	f, err := Builtin("KRIC")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestKRICMatchesPublishedData(t *testing.T) {
	f := kric(t)
	for _, c := range []struct {
		id       string
		len, wid float64
	}{{"2/20", 6607, 150}, {"16/34", 9003, 150}} {
		r, _ := f.Runway(c.id)
		if r == nil || r.LengthFt != c.len || r.WidthFt != c.wid {
			t.Errorf("runway %s: got %+v", c.id, r)
		}
	}
	for id, freq := range map[string]string{"RIC_TWR": "121.1", "RIC_GND": "121.9", "RIC_DEL": "127.55"} {
		if p := f.Position(id); p == nil || p.Frequency != freq {
			t.Errorf("%s: got %+v, want %s", id, p, freq)
		}
	}
	if r, end := f.Runway("02"); r == nil || end != 0 {
		t.Error("runway 02 does not resolve")
	}
	for _, s := range f.Sources {
		if s.Verification == Surveyed {
			if s.Effective == "" || s.URL == "" {
				t.Errorf("source %s has no date or address", s.ID)
			}
		} else if s.Verification != Approximate && len(s.SHA256) != 64 {
			t.Errorf("source %s has no hash", s.ID)
		}
	}
}

func TestSyntheticFixture(t *testing.T) {
	r, err := os.Open("../testdata/synthetic_facility.json")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	f, err := LoadFixture(r)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Fictional || f.EdgeBetween("HOLD_X", "RWY_X").Protects[0] != "TEST-R" {
		t.Errorf("bad fixture: %+v", f)
	}
}

// Every kind of damage to a bundle has to be caught when it is loaded.
func TestLintCatchesDamage(t *testing.T) {
	for name, c := range map[string]struct {
		damage func(*Facility)
		want   string
	}{
		"dangling edge":     {func(f *Facility) { f.Edges[0].To = "NOWHERE" }, "missing node"},
		"duplicate node":    {func(f *Facility) { f.Nodes = append(f.Nodes, f.Nodes[0]) }, "duplicate node"},
		"unreachable node":  {func(f *Facility) { f.Nodes = append(f.Nodes, Node{ID: "X", Lat: f.RefLat, Lon: f.RefLon}) }, "not connected"},
		"off the field":     {func(f *Facility) { f.Nodes[0].Lat += 1 }, "not on the field"},
		"wrong length":      {func(f *Facility) { f.Runways[0].LengthFt = 5000 }, "published as"},
		"wrong heading":     {func(f *Facility) { f.Runways[0].Ends[0].TrueHdg += 10 }, "bears"},
		"unguarded runway":  {func(f *Facility) { i := protected(f); f.Edges[i].Kind, f.Edges[i].Protects = EdgeTaxiway, nil }, "without a hold point"},
		"unknown runway":    {func(f *Facility) { f.Edges[protected(f)].Protects = []string{"9/27"} }, "unknown runway"},
		"no protection":     {func(f *Facility) { f.Edges[protected(f)].Protects = nil }, "inconsistent protection"},
		"future schema":     {func(f *Facility) { f.Schema = 9 }, "not supported"},
		"repeated position": {func(f *Facility) { f.Positions = append(f.Positions, f.Positions[0]) }, "duplicate position"},
	} {
		t.Run(name, func(t *testing.T) {
			f := kric(t)
			c.damage(f)
			b, _ := json.Marshal(f)
			if _, err := Load(strings.NewReader(string(b))); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want an error about %q", err, c.want)
			}
		})
	}
}

func protected(f *Facility) int {
	return slices.IndexFunc(f.Edges, func(e Edge) bool { return e.Kind == EdgeProtected && f.node[e.From].Kind == KindHold })
}
