package ground

import (
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/atc/facility"
)

var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

type rig struct {
	*Surface
	t   *testing.T
	log []Notice
}

func newRig(t *testing.T, id string) *rig {
	t.Helper()
	var f *facility.Facility
	var err error
	if id == "TEST_FIELD" {
		r, e := os.Open("../testdata/synthetic_facility.json")
		if e != nil {
			t.Fatal(e)
		}
		defer r.Close()
		f, err = facility.LoadFixture(r)
	} else {
		f, err = facility.Builtin(id)
	}
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t}
	r.Surface = New(f, t0, func(n Notice) { r.log = append(r.log, n) })
	return r
}

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

// until steps until the condition holds, checking on every step that nobody
// jumps and that nobody shares a runway improperly.
func (r *rig) until(limit time.Duration, what string, done func() bool) {
	r.t.Helper()
	for end := r.Now.Add(limit); !done(); {
		if r.Now.After(end) {
			for _, a := range r.All() {
				r.t.Logf("%+v", *a)
			}
			r.t.Fatalf("not after %s: %s", limit, what)
		}
		r.Step(time.Second)
		for _, a := range r.All() {
			if d := a.P.Dist(a.prev); d > 300 {
				r.t.Fatalf("%s jumped %.0f ft while %s", a.Callsign, d, a.Phase)
			}
		}
		for rw, ts := range r.tokens {
			for i, x := range ts {
				for _, y := range ts[i+1:] {
					if !r.compatible(x, y.Use) && !r.compatible(y, x.Use) {
						r.t.Fatalf("%s and %s share runway %s (%s, %s)", x.Callsign, y.Callsign, rw, x.Use, y.Use)
					}
				}
			}
		}
	}
}

func (r *rig) phase(c string, p Phase) func() bool {
	return func() bool { a := r.Get(c); return a != nil && a.Phase == p }
}

func (r *rig) seen(typ, c string) bool {
	return slices.ContainsFunc(r.log, func(n Notice) bool { return n.Type == typ && n.Callsign == c })
}

// taxiOut parks an aircraft, pushes it and taxis it to a runway end.
func (r *rig) taxiOut(c, stand, end string, via ...string) {
	r.t.Helper()
	_, err := r.Park(c, "A320", "F", stand)
	r.must(err)
	n, err := r.DepartureNode(end, "")
	r.must(err)
	r.until(3*time.Minute, "room behind it", func() bool { // whoever left before may be there still
		err = r.PushTo(c, n)
		return !errors.Is(err, ErrBlockedPush)
	})
	r.must(err)
	r.until(5*time.Minute, "pushed", r.phase(c, Pushed))
	_, err = r.Taxi(c, n, Options{Via: via})
	r.must(err)
	r.SetRunway(c, end)
}

func TestHoldsShortUntilAuthorized(t *testing.T) {
	r := newRig(t, "TEST_FIELD")
	r.taxiOut("SIM101", "PARK_A", "RWY_X")
	r.until(5*time.Minute, "holding short", r.phase("SIM101", HoldShort))
	for range 600 {
		r.Step(time.Second)
	}
	if a := r.Get("SIM101"); a.Node() != "HOLD_X" || a.Along != 0 || len(r.Occupants("TEST-R")) != 0 {
		t.Fatalf("entered the runway without authorization: %+v", a)
	}
	r.must(r.Authorize("SIM101", "RWY_X", LineUp))
	r.until(time.Minute, "lined up", r.phase("SIM101", LinedUp))
	for range 60 {
		r.Step(time.Second)
	}
	if r.Get("SIM101").Phase != LinedUp || len(r.Occupants("TEST-R")) != 1 {
		t.Fatal("did not wait in position")
	}
	r.must(r.Authorize("SIM101", "RWY_X", Takeoff))
	r.until(2*time.Minute, "airborne", func() bool { return r.Get("SIM101") == nil })
	if !r.seen("surface.airborne", "SIM101") || len(r.Occupants("TEST-R")) != 0 {
		t.Error("the runway was not released")
	}
}

func TestRunwayTokenKeepsSecondAircraftOff(t *testing.T) {
	r := newRig(t, "KRIC")
	r.taxiOut("AAA1", "T1", "2")
	r.until(3*time.Minute, "ahead", func() bool { return r.InMovementArea("AAA1") })
	r.taxiOut("BBB2", "T5", "2")
	r.until(20*time.Minute, "first holding short", r.phase("AAA1", HoldShort))
	r.must(r.Authorize("AAA1", "2", LineUp))
	r.until(time.Minute, "lined up", r.phase("AAA1", LinedUp))
	r.until(20*time.Minute, "second holding short", r.phase("BBB2", HoldShort))
	r.must(r.Authorize("BBB2", "2", LineUp)) // a controller's mistake
	for range 120 {
		r.Step(time.Second)
	}
	if b := r.Get("BBB2"); b.Node() != "H_U4" || !r.seen("runway.conflict_prevented", "BBB2") {
		t.Fatalf("BBB2 went onto an occupied runway: %+v", b)
	}
	r.must(r.Authorize("AAA1", "2", Takeoff))
	r.until(3*time.Minute, "second lined up", r.phase("BBB2", LinedUp))
}

func TestRunway16NeedsCrossingOf20(t *testing.T) {
	r := newRig(t, "KRIC")
	r.taxiOut("AAA1", "T1", "16")
	r.until(20*time.Minute, "holding short", r.phase("AAA1", HoldShort))
	if n := r.Get("AAA1").Node(); n != "H_U1" {
		t.Fatalf("holding at %s", n)
	}
	r.must(r.Authorize("AAA1", "16", LineUp))
	for range 60 {
		r.Step(time.Second)
	}
	if r.Get("AAA1").Phase != HoldShort {
		t.Fatal("crossed runway 20 without a crossing clearance")
	}
	r.must(r.Authorize("AAA1", "20", Cross))
	r.until(2*time.Minute, "lined up", r.phase("AAA1", LinedUp))
	if len(r.Occupants("2/20")) != 0 || len(r.Occupants("16/34")) != 1 {
		t.Errorf("tokens: %v %v", r.Occupants("2/20"), r.Occupants("16/34"))
	}
}

func TestArrivalRollsOutExitsAndParks(t *testing.T) {
	for _, end := range []string{"2", "20", "16", "34"} {
		t.Run(end, func(t *testing.T) {
			r := newRig(t, "KRIC")
			_, err := r.Touchdown("ARR1", "B738", "F", end, "T5", 135*knot)
			r.must(err)
			if len(r.Occupants(end)) != 1 {
				t.Fatal("no runway token on landing")
			}
			r.until(3*time.Minute, "clear of the runway", r.phase("ARR1", OffRunway))
			if n := len(r.Occupants("2/20")) + len(r.Occupants("16/34")); n != 0 {
				t.Fatalf("%d tokens still held clear of the runway at %s", n, r.Get("ARR1").Node())
			}
			rt, err := r.Taxi("ARR1", "T5", Options{})
			r.must(err)
			for _, x := range Crossings(r.F, rt.Nodes) {
				r.must(r.Authorize("ARR1", x, Cross))
			}
			r.until(20*time.Minute, "parked", r.phase("ARR1", AtStand))
			if a := r.Get("ARR1"); a.Stand != "T5" || a.Callsign != "ARR1" {
				t.Errorf("parked wrong: %+v", a)
			}
		})
	}
}

func TestRequestedExit(t *testing.T) {
	r := newRig(t, "KRIC")
	_, err := r.Touchdown("ARR1", "B738", "F", "34", "T5", 135*knot)
	r.must(err)
	if err := r.AssignExit("ARR1", "M4", "T5"); err == nil {
		t.Error("accepted an exit it cannot slow down for")
	}
	r.must(r.AssignExit("ARR1", "M2", "T5"))
	r.until(3*time.Minute, "clear", r.phase("ARR1", OffRunway))
	if n := r.Get("ARR1").Node(); n != "H_M2" {
		t.Errorf("exited at %s", n)
	}
}

func TestNamedRoutes(t *testing.T) {
	f, err := facility.Builtin("KRIC")
	if err != nil {
		t.Fatal(err)
	}
	r, err := FindRoute(f, "RAMP_M", "R2_U4", Options{Via: []string{"A2", "u", "U4"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := TaxiwaysOf(f, r.Nodes); !slices.Equal(got, []string{"A2", "U", "U4"}) {
		t.Errorf("route uses %v", got)
	}
	if _, err := FindRoute(f, "RAMP_M", "R2_U4", Options{Via: []string{"M", "U4"}}); !errors.Is(err, ErrNoRoute) {
		t.Errorf("disconnected route: %v", err)
	}
	if _, err := FindRoute(f, "RAMP_M", "R2_U4", Options{Via: []string{"Z"}}); !errors.Is(err, ErrBadTaxiway) {
		t.Errorf("unknown taxiway: %v", err)
	}
	// Every stand can reach every runway end, and get back from it.
	for _, p := range f.Parking() {
		for _, rw := range f.Runways {
			for _, e := range rw.Ends {
				if _, err := FindRoute(f, p.ID, e.Node, Options{}); err != nil {
					t.Error(err)
				}
			}
		}
	}
}

// A stream of departures and arrivals has to keep moving without anyone
// sharing a runway or a stand, which until checks on every step.
func TestBusySurfaceFlows(t *testing.T) {
	r := newRig(t, "KRIC")
	for i, st := range []string{"T1", "T4", "T9", "T12", "AF1", "CG1"} {
		c := string(rune('A'+i)) + "10"
		r.taxiOut(c, st, "2")
	}
	gone := 0
	cleared := ""
	r.until(60*time.Minute, "all departed", func() bool {
		for _, a := range r.All() {
			if a.Phase == HoldShort && cleared == "" && len(r.Occupants("2")) == 0 {
				r.must(r.Authorize(a.Callsign, "2", Takeoff))
				cleared = a.Callsign
			}
		}
		if cleared != "" && r.Get(cleared) == nil {
			cleared = ""
			gone++
		}
		return gone == 6
	})
	for _, n := range r.log {
		if n.Type == "surface.gridlock" {
			t.Errorf("gridlock: %+v", n)
		}
	}
}

func TestStandsAndCallsignsAreUnique(t *testing.T) {
	r := newRig(t, "KRIC")
	_, err := r.Park("AAA1", "A320", "F", "T1")
	r.must(err)
	if _, err := r.Park("BBB1", "A320", "F", "T1"); !errors.Is(err, ErrStandInUse) {
		t.Errorf("shared stand: %v", err)
	}
	if _, err := r.Park("AAA1", "A320", "F", "T2"); !errors.Is(err, ErrDuplicate) {
		t.Errorf("shared callsign: %v", err)
	}
	r.must(r.Rename("AAA1", "AAA2"))
	if a := r.Get("AAA2"); a == nil || a.Stand != "T1" || r.Get("AAA1") != nil {
		t.Error("turnaround lost the aircraft")
	}
}

func TestClosedPavement(t *testing.T) {
	r := newRig(t, "KRIC")
	r.Close("U4", "construction")
	r.Close("2/20", "snow removal")
	_, err := r.Park("AAA1", "A320", "F", "T1")
	r.must(err)
	r.must(r.Push("AAA1"))
	r.until(5*time.Minute, "pushed", r.phase("AAA1", Pushed))
	n, _ := r.DepartureNode("2", "U3")
	rt, err := r.Taxi("AAA1", n, Options{})
	r.must(err)
	if slices.Contains(TaxiwaysOf(r.F, rt.Nodes), "U4") {
		t.Error("routed over a closed taxiway")
	}
	r.SetRunway("AAA1", "2")
	if err := r.Authorize("AAA1", "2", LineUp); err == nil {
		t.Error("authorized a closed runway")
	}
}

// A game saved before the ramps were drawn anew has paths over ways that are
// gone, and stands that were elsewhere. It goes on all the same.
func TestSavedOnAnOlderMap(t *testing.T) {
	r := newRig(t, "KRIC")
	r.must(r.Restore(Aircraft{Callsign: "OLD1", Type: "B738", Phase: Taxiing, MaxTaxi: 30,
		Path: []string{"RAMP_W", "RAMP_N", "A_V", "A_A2"}, Leg: 0, Along: 650}))
	r.must(r.Restore(Aircraft{Callsign: "OLD2", Type: "B738", Phase: AtStand, Stand: "T12", Heading: 0}))
	r.must(r.Restore(Aircraft{Callsign: "OLD3", Type: "B738", Phase: Taxiing, MaxTaxi: 30, Stand: "T7",
		Path: []string{"A_A3", "RAMP_S", "RAMP_M", "T7"}, Leg: 2, Along: 5000}))
	if h := r.Get("OLD2").Heading; h < 80 || h > 150 {
		t.Errorf("parked at T12 facing %.0f, not the concourse", h)
	}
	for range 900 {
		r.Step(time.Second)
	}
	if n := r.Get("OLD1").Node(); n != "A_A2" {
		t.Errorf("OLD1 is at %s", n)
	}
	if a := r.Get("OLD3"); a.Phase != AtStand {
		t.Errorf("OLD3 is %s", a.Phase)
	}
}

// An aircraft that waits to go onto the runway has come to the exit that one
// that is landing chose before. The one that lands goes elsewhere, or turns
// around when there is nothing further on; else both would wait for good.
func TestExitTaken(t *testing.T) {
	for _, c := range []struct {
		name  string
		since func(a *Aircraft) bool // when the other one comes
		back  bool
	}{
		{"early", func(a *Aircraft) bool { return true }, false},
		{"late", func(a *Aircraft) bool { return a.Node() == "R2_N" }, true},
		{"too late", func(a *Aircraft) bool { return a.Node() == "R2_20" && a.Along > 40 }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, "KRIC")
			_, err := r.Touchdown("ARR1", "B738", "F", "2", "GN3", 135*knot)
			r.must(err)
			a := r.Get("ARR1")
			a.Path = []string{"R2_U4", "R2_U3", "R2_E", "R2_C", "R2_U2", "R2_N", "R2_20", "H_U1"}
			r.until(3*time.Minute, "there", func() bool { return c.since(a) })
			b := &Aircraft{Callsign: "XNG2", Type: "B738", CWT: "F", Phase: HoldShort, PhaseSince: r.Now, Path: []string{"H_U1", "R2_20", "R16_U1", "H_M1"}}
			r.must(r.add(b))
			r.settle(b)
			r.until(8*time.Minute, "clear of the runway", r.phase("ARR1", OffRunway))
			if r.seen("surface.turns_back", "ARR1") != c.back || a.Node() == "H_U1" {
				t.Errorf("turned back %v, left at %s", !c.back, a.Node())
			}
		})
	}
}

// An exit without a name is not one that somebody asked for: at some airports
// it leads nowhere, and whoever took it stood there for good.
func TestExitWithoutAName(t *testing.T) {
	r := newRig(t, "KRIC")
	exits := r.Exits("2")
	last := exits[len(exits)-1]
	e := r.F.EdgeBetween(last.Node, last.Hold)
	was := e.Name
	e.Name = ""
	defer func() { e.Name = was }()
	_, err := r.Touchdown("ARR1", "B738", "F", "2", "T5", 135*knot)
	r.must(err)
	r.until(4*time.Minute, "clear of the runway", r.phase("ARR1", OffRunway))
	if n := r.Get("ARR1").Node(); n == last.Hold {
		t.Errorf("it rolled past every other exit to %s", n)
	}
}
