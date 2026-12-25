package facility

import (
	"math"
	"testing"
)

func TestSectorGeometry(t *testing.T) {
	s := Sector{Floor: 10000, Ceiling: 20000, Outline: [][2]float64{{37, -78}, {38, -78}, {38, -77}, {37, -77}}}
	if !s.Contains(37.5, -77.5, 15000) || s.Contains(37.5, -77.5, 9000) || s.Contains(37.5, -77.5, 20000) || s.Contains(37.5, -76.9, 15000) || s.Contains(38.1, -77.5, 15000) {
		t.Error("in and out are mixed up")
	}
	if d := s.Edge(37.9, -77.5); math.Abs(d-6) > 0.1 {
		t.Errorf("%.2f miles from the edge, not 6", d)
	}
	if la, lo := Along(37.5, -77.5, 90, 10); math.Abs(la-37.5) > 1e-9 || lo < -77.3 || lo > -77.28 {
		t.Errorf("%f %f", la, lo)
	}
}

// TestCenterSectors: the sectors contain the navaids they are named after, and
// no place is in two sectors of the same center.
func TestCenterSectors(t *testing.T) {
	named := map[string][2]float64{"32": {38.0126, -78.1531}, "12": {38.336, -77.353}, "52": {37.21, -80.41}, "37": {38.22, -80.09}}
	for _, id := range Builtins() {
		f, err := Builtin(id)
		if err != nil {
			t.Fatal(err)
		}
		all := f.Airspace.Neighbors
		for _, p := range f.Positions {
			if p.Sector != nil {
				all = append(all, *p.Sector)
			}
		}
		for i, s := range all {
			if at, ok := named[s.ID]; !ok || !s.Inside(at[0], at[1]) {
				t.Errorf("%s: %s is not where its name is", id, s.ID)
			}
			for lat := 35.0; lat < 40; lat += 0.05 {
				for lon := -82.0; lon < -75; lon += 0.05 {
					for _, o := range all[:i] {
						if s.Inside(lat, lon) && o.Inside(lat, lon) && s.Edge(lat, lon) > 2.5 && o.Edge(lat, lon) > 2.5 {
							t.Fatalf("%s: %.2f %.2f is in both %s and %s", id, lat, lon, s.ID, o.ID)
						}
					}
				}
			}
		}
	}
}
