package ground

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// The trial of new airports finds nothing wrong with a good one, and finds
// what is wrong with a bad one.
func TestTrial(t *testing.T) {
	f, err := facility.Builtin("KRIC")
	if err != nil {
		t.Fatal(err)
	}
	st := f.Parking()[0].ID
	if ps := Reach(f, st, "CRJ9", []string{"34"}, []string{"34"}); len(ps) > 0 {
		t.Errorf("%s: %+v", st, ps)
	}
	if ps, _ := Drive(f, st, "CRJ9", "34", "34"); len(ps) > 0 && ps[0].Code == "no-route-out" {
		t.Errorf("%s: %+v", st, ps)
	}
	if ps := Reach(f, st, "CRJ9", []string{"99"}, nil); len(ps) == 0 {
		t.Error("a runway that is not there was reached")
	}
}

func TestSpanLimitsAStand(t *testing.T) {
	f, err := facility.Builtin("KRIC")
	if err != nil {
		t.Fatal(err)
	}
	n := f.Parking()[0]
	if !CanUse(f, n.ID, "CRJ9") {
		t.Skip("no room at", n.ID)
	}
	n.Span = 40
	if CanUse(f, n.ID, "CRJ9") || !CanUse(f, n.ID, "C172") {
		t.Error("a stand for a wing of 40 ft is for a C172 and not for a CRJ9")
	}
}

// An aircraft that stops at a hold line is not a hair beyond it. What rounding
// left over once was enough for it to go onto the runway without a clearance.
func TestNobodyIsAHairPastTheLine(t *testing.T) {
	for _, id := range []string{"KRIC", "KORF", "KRDU"} {
		f, err := facility.Builtin(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range f.Parking() {
			for _, r := range f.Runways {
				for _, e := range r.Ends {
					s := New(f, time.Unix(0, 0), nil)
					a, err := s.Park("AAL1", "C172", "F", p.ID)
					if err != nil || s.PushTo("AAL1", e.Node) != nil {
						continue
					}
					for n := 0; n < 600 && a.Phase != Pushed; n++ {
						s.Step(time.Second)
					}
					if _, err := s.Taxi("AAL1", e.Node, Options{}); err != nil {
						continue
					}
					for n := 0; n < 2400 && a.Phase != HoldShort; n++ {
						s.Step(time.Second)
						if len(s.Occupants(r.ID)) > 0 || a.Along > 0 && a.Along < 1e-6 {
							t.Fatalf("%s: from %s to %s it is %g ft past %s", id, p.ID, e.ID, a.Along, a.Node())
						}
					}
				}
			}
		}
	}
}

// Where a taxiway passes the end of a runway from one hold line to another, no
// place of the way is on the runway, and it takes a clearance all the same.
func TestPastTheEndOfARunway(t *testing.T) {
	b := `{"schema_version":1,"id":"KZZZ","name":"Made up","notice":"n","fictional":true,"ref_lat":37,"ref_lon":-77,"elevation_ft":0,"magnetic_variation_west":0,
"nodes":[{"id":"S","kind":"parking","lat":36.998,"lon":-77.004},{"id":"J","kind":"junction","lat":36.999,"lon":-77.004},{"id":"H1","kind":"hold","lat":36.9995,"lon":-77.004},
{"id":"H2","kind":"hold","lat":37.0005,"lon":-77.004},{"id":"K","kind":"junction","lat":37.001,"lon":-77.004},{"id":"R1","kind":"runway","lat":37,"lon":-77.002},{"id":"R2","kind":"runway","lat":37,"lon":-76.99}],
"edges":[{"from":"S","to":"J","kind":"ramp"},{"from":"J","to":"H1","kind":"taxiway","name":"N"},{"from":"H1","to":"H2","kind":"protected","name":"N","protects":["9/27"]},
{"from":"H2","to":"K","kind":"taxiway","name":"N"},{"from":"H1","to":"R1","kind":"protected","name":"N","protects":["9/27"]},{"from":"R1","to":"R2","kind":"runway","protects":["9/27"]}],
"runways":[{"id":"9/27","length_ft":3500,"width_ft":100,"ends":[{"id":"9","node":"R1","true_heading":90,"elevation_ft":0},{"id":"27","node":"R2","true_heading":270,"elevation_ft":0}],"nodes":["R1","R2"]}]}`
	f, err := facility.Load(strings.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if r := Ahead(f, "H1", "H2"); r == nil || r.ID != "9/27" || Ahead(f, "J", "H1") != nil {
		t.Fatal("what is ahead of the hold line:", r)
	}
	s := New(f, time.Unix(0, 0), nil)
	a, err := s.Park("AAL1", "C172", "F", "S")
	if err != nil {
		t.Fatal(err)
	}
	a.Phase, a.Path = Taxiing, []string{"S", "J", "H1", "H2", "K"}
	for range 300 {
		s.Step(time.Second)
	}
	if a.Phase != HoldShort || a.Node() != "H1" {
		t.Fatalf("it is %s at %s, not at the hold line", a.Phase, a.Node())
	}
	if err := s.Authorize("AAL1", "9/27", Cross); err != nil {
		t.Fatal(err)
	}
	for range 300 {
		s.Step(time.Second)
	}
	if a.Node() != "K" || len(s.Occupants("9/27")) != 0 {
		t.Errorf("it is at %s, and on the runway are %v", a.Node(), s.Occupants("9/27"))
	}
}
