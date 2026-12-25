package facility

import "math"

// Sector is a piece of airspace that a center controller is responsible for.
type Sector struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Floor   float64      `json:"floor_ft"`
	Ceiling float64      `json:"ceiling_ft"`
	Outline [][2]float64 `json:"outline"` // latitude and longitude of the corners
}

func (s *Sector) sound() bool { return len(s.Outline) >= 3 && s.Ceiling > s.Floor }

// at gives a corner in miles east and north of a place.
func (s *Sector) at(i int, lat, lon float64) (x, y float64) {
	c := s.Outline[i%len(s.Outline)]
	return (c[1] - lon) * 60 * math.Cos(lat*math.Pi/180), (c[0] - lat) * 60
}

// Inside says whether a place is within the outline, at any altitude.
func (s *Sector) Inside(lat, lon float64) bool {
	in := false
	for i := range s.Outline {
		ax, ay := s.at(i, lat, lon)
		bx, by := s.at(i+1, lat, lon)
		if (ay > 0) != (by > 0) && ax-ay*(bx-ax)/(by-ay) > 0 {
			in = !in
		}
	}
	return in
}

// Contains says whether an aircraft is in the sector.
func (s *Sector) Contains(lat, lon, altitude float64) bool {
	return altitude >= s.Floor && altitude < s.Ceiling && s.Inside(lat, lon)
}

// Edge is how many miles a place is from the outline, on either side of it.
func (s *Sector) Edge(lat, lon float64) float64 {
	best := math.Inf(1)
	for i := range s.Outline {
		ax, ay := s.at(i, lat, lon)
		bx, by := s.at(i+1, lat, lon)
		dx, dy := bx-ax, by-ay
		t := 0.0
		if l := dx*dx + dy*dy; l > 0 {
			t = min(1, max(0, -(ax*dx+ay*dy)/l))
		}
		best = min(best, math.Hypot(ax+t*dx, ay+t*dy))
	}
	return best
}

// Along gives the place some miles on from another one on a true course.
func Along(lat, lon, course, miles float64) (float64, float64) {
	sin, cos := math.Sincos(course * math.Pi / 180)
	return lat + miles*cos/60, lon + miles*sin/60/math.Cos(lat*math.Pi/180)
}

// Radars lists the positions that have the radar. A center can have several,
// one for each sector.
func (f *Facility) Radars() []string {
	if !f.Airspace.Enroute {
		if p := f.Radar(); p != nil {
			return []string{p.ID}
		}
		return nil
	}
	var ps []string
	for _, p := range f.Positions {
		if p.Kind == "center" {
			ps = append(ps, p.ID)
		}
	}
	return ps
}
