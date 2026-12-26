package ground

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/mmp/vice/atc/facility"
)

var fields = []string{"KRIC", "KORF", "KRDU"}

func field(t testing.TB, id string) *facility.Facility {
	f, err := facility.Builtin(id)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// watch steps a surface and fails when an aircraft does what no aircraft
// can: turn without rolling, more tightly than it can, or jump.
type watch struct {
	t    testing.TB
	s    *Surface
	last map[string]Aircraft
	bad  int
	Off  float64 // how long anybody was off the pavement, in aircraft seconds
}

func (w *watch) step() {
	w.s.Step(time.Second)
	now := map[string]Aircraft{}
	for _, a := range w.s.All() {
		now[a.Callsign] = *a
		b, ok := w.last[a.Callsign]
		if !ok || a.External || w.bad > 8 {
			continue
		}
		moved, turned := a.P.Dist(b.P), math.Abs(facility.Turned(b.Heading, a.Heading))
		most := moved/Turning(a.Type)*180/math.Pi*1.35 + 1.5
		if a.Tug != nil || b.Tug != nil {
			most = pivoting + 2
		}
		if turned > most {
			w.bad++
			w.t.Errorf("%s %s (%s) turned %.0f degrees in %.0f ft at %v on %v leg %d %.0f lag %.0f", w.s.F.ID, a.Callsign, a.Phase, turned, moved, a.P, a.Path, a.Leg, a.Along, a.Lag)
		}
		if far := max(a.Speed, b.Speed)*1.45 + 9; moved > far {
			w.bad++
			w.t.Errorf("%s %s (%s) jumped %.0f ft at %.0f ft/s at %v on %v leg %d %.0f lag %.0f", w.s.F.ID, a.Callsign, a.Phase, moved, a.Speed, a.P, a.Path, a.Leg, a.Along, a.Lag)
		}
		// It goes where it points, or backs up when it is pushed.
		if moved > 3 && a.Tug == nil {
			way := facility.Turned(b.P.Bearing(a.P), a.Heading)
			if a.Phase == Pushing || b.Phase == Pushing {
				way = facility.Turned(way, 180)
			}
			if math.Abs(way) > 9+turned/2 {
				w.bad++
				w.t.Errorf("%s %s (%s) slid %.0f degrees sideways at %v on %v", w.s.F.ID, a.Callsign, a.Phase, way, a.P, a.Path)
			}
		}
		if moved > 0 && !w.s.F.Paved(a.P, 5) {
			w.Off++
		}
	}
	w.last = now
}

// From every stand to every runway end that departures use and back from every
// exit, for every size of aircraft that parks there.
func TestEveryWayCanBeTaxied(t *testing.T) {
	for _, id := range fields {
		t.Run(id, func(t *testing.T) {
			f := field(t, id)
			s := New(f, time.Unix(0, 0), nil)
			for _, st := range f.Parking() {
				if st.ID == "NG1" && id == "KRDU" {
					continue // the Guard's ramp has no way out but its own runway end
				}
				typ := "B738"
				if st.Area == "ga" {
					typ = "C172"
				} else if !s.Fits(st.ID, typ) || f.Built(st.P, 60) {
					typ = "CRJ9"
				}
				if _, err := s.Park("AAL1", typ, "F", st.ID); err != nil {
					t.Fatal(err)
				}
				for _, r := range f.Runways {
					for i, e := range r.Ends {
						if e.ID == "32" {
							continue // reached along the runway only
						}
						ws := s.ways(s.Get("AAL1"), f.Arcs(st.ID)[0].To, e.Node)
						if len(ws) == 0 {
							t.Errorf("%s (%s) cannot be pushed back", st.ID, typ)
							break
						}
						w := ws[0]
						at := f.Arcs(st.ID)[0].To
						if _, err := FindRoute(f, at, e.Node, Options{Nose: w.nose, Pointed: true}); err != nil {
							t.Errorf("%s to %s: %v with the nose at %.0f", st.ID, e.ID, err, w.nose)
						}
						_ = i
					}
				}
				s.Remove("AAL1")
				for _, r := range f.Runways {
					for i, e := range r.Ends {
						n := 0
						for _, x := range s.Exits(e.ID) {
							if _, err := FindRoute(f, x.Hold, st.ID, Options{Behind: x.Node}); err == nil && x.Dist > 3500 {
								n++
							}
						}
						if n == 0 && r.LengthFt > 5000 {
							t.Errorf("no exit of %s leads to %s", e.ID, st.ID)
						}
						_ = i
					}
				}
			}
		})
	}
}

// One aircraft from each stand: out to a runway, lined up; and one that lands
// and comes in to it.
func TestMotionIsPhysical(t *testing.T) {
	for _, id := range fields {
		f := field(t, id)
		for i, st := range f.Parking() {
			if st.ID == "NG1" && id == "KRDU" {
				continue
			}
			t.Run(id+"-"+st.ID, func(t *testing.T) {
				t.Parallel()
				typ := []string{"B738", "CRJ9", "A321", "E75L"}[i%4]
				if st.Area == "ga" {
					typ = "C172"
				} else if f.Built(st.P, 60) {
					typ = "CRJ9"
				}
				for j, r := range f.Runways {
					e := r.Ends[(i+j)%2]
					if r.ID == "14/32" {
						continue // no flow uses it, and it has no exit to the terminals
					}
					s := New(f, time.Unix(0, 0), nil)
					w := &watch{t: t, s: s}
					cs := fmt.Sprint("AAL", i)
					a, err := s.Park(cs, typ, "F", st.ID)
					if err != nil {
						t.Fatal(err)
					}
					if err := s.PushTo(cs, e.Node); err != nil {
						t.Fatal(err)
					}
					run := func(until Phase) {
						for n := 0; a.Phase != until; n++ {
							w.step()
							for _, x := range Crossings(f, a.Path[min(a.Leg, len(a.Path)):]) {
								s.Authorize(cs, x, Cross)
							}
							if n > 2400 {
								t.Fatalf("%s to %s: still %s at %v of %v along %.0f lag %.0f, %s %s", st.ID, e.ID, a.Phase, a.Node(), a.Path, a.Along, a.Lag, a.Blocked, a.BlockedBy)
							}
						}
					}
					run(Pushed)
					if _, err := s.Taxi(cs, e.Node, Options{}); err != nil {
						t.Fatal(err)
					}
					s.SetRunway(cs, e.ID)
					run(HoldShort)
					if ground := RunwayAt(f, a.next()); ground == nil {
						t.Fatalf("held short at %s of %v", a.Node(), a.Path)
					}
					if err := s.Authorize(cs, e.ID, LineUp); err != nil {
						t.Fatal(err)
					}
					run(LinedUp)
					if off := math.Abs(facility.Turned(a.Heading, e.TrueHdg)); off > 1.5 {
						t.Errorf("%s: lined up %.1f degrees off", e.ID, off)
					}
					s.Remove(cs)
					if a, err = s.Touchdown(cs, typ, "F", e.ID, st.ID, 220); err != nil {
						t.Fatal(err)
					}
					w.last = nil
					run(OffRunway)
					if o := s.Occupants(r.ID); len(o) > 0 {
						t.Errorf("%s: clear of the runway but %v is on it", e.ID, o)
					}
					if _, err := s.Taxi(cs, st.ID, Options{}); err != nil {
						t.Fatal(err)
					}
					run(AtStand)
					if w.Off > 20 {
						t.Errorf("%s: %.0f seconds off the pavement", e.ID, w.Off)
					}
				}
			})
		}
	}
}
