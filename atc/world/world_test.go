package world

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

var start = time.Date(2025, 12, 20, 12, 0, 0, 0, time.UTC)

func make_(t testing.TB, seed uint64, quiet bool) *World {
	w, err := New(Config{ID: "W1", Seed: seed, Start: start, Net: Fixture(), Quiet: quiet,
		Positions: []string{"delivery", "ground", "tower", "approach"}, Taxiways: []string{"A", "B", "C"}})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func state(t testing.TB, w *World) []byte {
	b, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTwoWeeks(t *testing.T) {
	for seed := range uint64(6) {
		w := make_(t, seed, false)
		for range 14 * 24 * 12 {
			w.Advance(w.Now.Add(Tick))
			if w.Now.Minute() == 0 {
				if err := w.Check(); err != nil {
					t.Fatalf("seed %d, %s: %v", seed, w.Now, err)
				}
			}
		}
		n := map[string]int{}
		for _, e := range w.Log.All() {
			n[e.Type]++
			for _, c := range e.Causes {
				if c >= e.Seq {
					t.Fatalf("event %d is caused by a later one", e.Seq)
				}
			}
		}
		home := w.Stats(w.Now.Add(-24*time.Hour), w.Now, "TEST")
		t.Log(seed, n, len(w.Crews), len(w.Legs), home)
		for _, typ := range []string{"leg.in", "leg.delayed", "trouble.began", "trouble.ended", "bulletin.daily", "day.began", "project.active"} {
			if n[typ] == 0 {
				t.Errorf("seed %d: no %s in two weeks", seed, typ)
			}
		}
		if home.Flown < 30 || home.Flown > 130 {
			t.Errorf("seed %d: %d flights a day at home", seed, home.Flown)
		}
		if len(w.Crews) > 400 {
			t.Errorf("%d crews for %d aircraft", len(w.Crews), len(w.Aircraft))
		}
	}
}

func TestStepsAndSavesMakeNoDifference(t *testing.T) {
	a, b := make_(t, 3, false), make_(t, 3, false)
	a.Advance(start.Add(60 * time.Hour))
	for b.Now.Before(start.Add(60 * time.Hour)) {
		b.Advance(b.Now.Add(35 * time.Minute))
		var c World
		if err := json.Unmarshal(state(t, b), &c); err != nil {
			t.Fatal(err)
		}
		if err := c.Resume(nil); err != nil {
			t.Fatal(err)
		}
		b = &c
	}
	a.Advance(b.Now)
	if a.Digest != b.Digest || !bytes.Equal(state(t, a), state(t, b)) {
		t.Error("a world that is saved and resumed goes on differently")
	}
	if c := make_(t, 4, false); c.Digest == a.Digest {
		t.Error("the seed makes no difference")
	}
}

// two makes a world with one aircraft and two legs.
func two(t *testing.T) (*World, *Aircraft, *Leg, *Leg) {
	w := make_(t, 1, true)
	w.Legs, w.Crews = map[string]*Leg{}, map[string]*Crew{}
	ac := &Aircraft{Tail: "SIM-A", Airline: "SIM", Type: "E75L", At: "ALFA"}
	w.Aircraft = map[string]*Aircraft{ac.Tail: ac}
	a := &Leg{ID: "LEG-A", Callsign: "SIM1", Airline: "SIM", Tail: "SIM-A", Crew: "C1", From: "ALFA", To: "TEST", Status: Scheduled, SchedOut: w.Now.Add(time.Hour)}
	a.SchedIn = a.SchedOut.Add(w.block(a.From, a.To))
	b := &Leg{ID: "LEG-B", Callsign: "SIM2", Airline: "SIM", Tail: "SIM-A", Crew: "C1", From: "TEST", To: "BRVO", Status: Scheduled,
		SchedOut: a.SchedIn.Add(30 * time.Minute)}
	b.SchedIn = b.SchedOut.Add(w.block(b.From, b.To))
	w.at(a, a.SchedOut)
	w.at(b, b.SchedOut)
	w.Legs[a.ID], w.Legs[b.ID] = a, b
	ac.Legs = []string{a.ID, b.ID}
	w.Crews["C1"] = &Crew{ID: "C1", Airline: "SIM", At: "ALFA", Legs: ac.Legs}
	return w, ac, a, b
}

func TestFixtureRotationDelay(t *testing.T) {
	w, _, a, b := two(t)
	if Turnaround("E75L") != 30*time.Minute {
		t.Fatal("the turnaround differs from the fixture")
	}
	w.Advance(a.SchedOut.Add(30 * time.Minute)) // it is on its way
	if err := w.Take(a.ID); err != nil {
		t.Fatal(err)
	}
	late := a.SchedIn.Add(40 * time.Minute)
	w.Advance(late)
	if b.EstOut.Before(late.Add(30 * time.Minute)) {
		t.Errorf("LEG-B is expected at %s although LEG-A is still out at %s", b.EstOut, late)
	}
	w.Landed(a.ID, late.Add(-5*time.Minute))
	w.Parked(a.ID, late)
	if want := late.Add(30 * time.Minute); b.EstOut.Before(want) || b.EstOut.After(want.Add(10*time.Minute)) {
		t.Errorf("LEG-B leaves at %s, want %s", b.EstOut, want)
	}
	if b.EstOut.Equal(b.SchedOut) {
		t.Error("the next leg was not recomputed")
	}
	if err := w.Check(); err != nil {
		t.Error(err)
	}
	e, ok := w.Log.Get(b.Why)
	if !ok || e.Type != "leg.in" || e.Entity != "LEG-A" {
		t.Errorf("the delay of LEG-B is explained by %v", e)
	}
	w.Advance(b.EstIn.Add(time.Hour))
	if b.Status != In {
		t.Errorf("LEG-B is %s", b.Status)
	}
}

func TestFixtureOfflineCap(t *testing.T) {
	w := make_(t, 5, false)
	trust := w.People[0].Trust
	from := w.Now
	s := w.CatchUp(72*time.Hour, 24*time.Hour)
	if s.Processed != 24*time.Hour || w.Now.Sub(from) != 24*time.Hour || !s.Capped {
		t.Errorf("processed %s: %+v", s.Processed, s)
	}
	if s.Text == "" || len(s.Items) == 0 || s.Stats.Flown == 0 {
		t.Errorf("the summary says nothing: %+v", s)
	}
	if w.People[0].Trust != trust {
		t.Error("an absence cost trust")
	}
	for _, e := range w.Log.All() {
		if e.Type == "relationship.changed" {
			t.Error("an absence changed a relationship")
		}
	}
	if s := w.CatchUp(-time.Hour, 0); s.Processed != 0 {
		t.Error("the clock went back")
	}
}

func TestClosedAirport(t *testing.T) {
	w, _, a, b := two(t)
	w.Troubles = []*Trouble{{ID: "T", Kind: "weather", Text: "fog", Airport: "TEST", Severity: 3, From: a.SchedOut.Add(30 * time.Minute), To: a.SchedOut.Add(5 * time.Hour)}}
	w.Advance(a.SchedOut.Add(12 * time.Hour))
	if a.Diverted != "TEST" || a.To == "TEST" {
		t.Fatalf("LEG-A went to %s", a.To)
	}
	if b.Status != In || !b.EstOut.After(b.SchedOut) {
		t.Errorf("LEG-B is %s from %s", b.Status, b.EstOut)
	}
	if err := w.Check(); err != nil {
		t.Error(err)
	}
	e, _ := w.Log.Get(b.Why)
	if len(e.Causes) == 0 {
		t.Errorf("the delay of LEG-B is not traced to the fog: %v", e)
	}
}

func TestBulletinComesFromEvents(t *testing.T) {
	w := make_(t, 2, false)
	w.Advance(start.Add(8 * 24 * time.Hour))
	if len(w.Bulletin) < 8 {
		t.Fatalf("%d items in eight days", len(w.Bulletin))
	}
	ids := map[string]bool{}
	for _, it := range w.Bulletin {
		if !it.Simulated || len(it.Sources) == 0 || ids[it.ID] {
			t.Errorf("bad item %+v", it)
		}
		ids[it.ID] = true
		for _, s := range it.Sources {
			if _, ok := w.Log.Get(s); !ok {
				t.Errorf("%s: event %d does not exist", it.ID, s)
			}
		}
	}
	w.Mark(true, w.Bulletin[0].ID)
	if !w.Bulletin[0].Read || w.Bulletin[1].Read {
		t.Error("marking an item did not work")
	}
}

func TestPeople(t *testing.T) {
	w := make_(t, 2, false)
	for _, d := range w.Days {
		seen := map[string]bool{}
		for _, x := range d.Roster {
			if x.Kind == "in_charge" {
				continue // on top of a position
			}
			if seen[x.Person] {
				t.Errorf("%s works twice on one day", x.Person)
			}
			seen[x.Person] = true
			if p := w.Person(x.Person); x.Kind != "supervisor" && !slices.Contains(p.Kinds, x.Kind) {
				t.Errorf("%s cannot work %s", p.Name, x.Kind)
			}
		}
	}
	m := w.Mentors("tower")
	if len(m) == 0 {
		t.Fatal("nobody can teach")
	}
	before := m[0].Trust
	w.Trusts(m[0].ID, 3, "a good session")
	if m[0].Trust != before+3 || m[0].LastChange == 0 {
		t.Error("trust did not change")
	}
}

func BenchmarkDay(b *testing.B) {
	w := make_(b, 1, false)
	for b.Loop() {
		w.Advance(w.Now.Add(24 * time.Hour))
	}
}
