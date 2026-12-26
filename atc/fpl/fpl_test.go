package fpl

import (
	"slices"
	"testing"

	"github.com/mmp/vice/atc/facility"
)

func codes(is []Issue) []string {
	var cs []string
	for _, i := range is {
		cs = append(cs, i.Code)
	}
	return cs
}

// TestCheck goes through what can be wrong with a plan, and through different
// plans that are all right for the same flight.
func TestCheck(t *testing.T) {
	f, err := facility.Builtin("KRDU")
	if err != nil {
		t.Fatal(err)
	}
	if f.Local() == nil {
		t.Fatal("no local procedures")
	}
	facts := Facts{Class: "jet", Ceiling: 41000, Course: 45, Known: func(x string) bool { return x != "QXJZQ" }, Codes: []string{"2101"}, Local: f.Local()}
	good := Plan{Callsign: "AAL1", Rules: "IFR", Type: "B738", Equip: "L", From: "KRDU", To: "KPHL", Cruise: 27000, Initial: 6000, SID: "OXFRD5", Route: "CARML BBDOL PAATS4", Squawk: "2463"}
	if is := Check(good, facts); len(is) > 0 {
		t.Fatalf("a good plan: %v", is)
	}
	for _, c := range []struct {
		field, value, code string
	}{
		{"sid", "OXFRD4", "old_sid"}, {"sid", "HOOKZ5", "transition"}, {"sid", "ABCDE1", "unknown_sid"}, {"sid", "RDU1", "class"}, {"sid", "", "no_sid"},
		{"equip", "W", "rnav"}, {"cruise", "280", "direction"}, {"cruise", "43000", "ceiling"}, {"initial", "3000", "initial"},
		{"sq", "2101", "same_code"}, {"sq", "1200", "reserved_code"}, {"route", "CARML QXJZQ PAATS4", "unknown_fix"}, {"route", "CARML J75", "airway"},
	} {
		p, err := good.Set(c.field, c.value)
		if err != nil {
			t.Fatal(err)
		}
		if got := codes(Check(p, facts)); !slices.Contains(got, c.code) {
			t.Errorf("%s %q: %v, want %s", c.field, c.value, got, c.code)
		}
	}
	// Vectors to the first fix do as well as the procedure over it, and an
	// aircraft without area navigation has to have them.
	p, _ := good.Set("sid", "PACK9")
	p, _ = p.Set("equip", "W")
	if is := Check(p, facts); len(is) > 0 {
		t.Errorf("vectors: %v", is)
	}
	p, _ = good.Set("equip", "G")
	if got := codes(Check(p, facts)); len(got) > 0 {
		t.Errorf("flight level 270 without RVSM: %v", got)
	}
	p, _ = p.Set("cruise", "330")
	if got := codes(Check(p, facts)); !slices.Equal(got, []string{"rvsm"}) {
		t.Errorf("flight level 330 without RVSM: %v", got)
	}
	for _, c := range []struct {
		alt, course int
		vfr, want   bool
	}{{31000, 90, false, true}, {31000, 270, false, false}, {32000, 270, false, true}, {41000, 90, false, true}, {43000, 270, false, true}, {43000, 90, false, false}, {45000, 90, false, true},
		{44000, 270, false, false}, {4500, 270, true, true}, {4500, 90, true, false}, {5500, 90, true, true}, {2500, 90, true, true}, {31000, 182, false, true}} {
		if got := Direction(c.alt, c.course, c.vfr); got != c.want {
			t.Errorf("%d on %d: %v", c.alt, c.course, got)
		}
	}
	v := Plan{Rules: "VFR", Type: "C172", To: "KGSO", Cruise: 4500, Initial: 2000, Squawk: "4321"}
	vf := Facts{Class: "other", Course: 285, Local: f.Local()}
	if is := Check(v, vf); len(is) > 0 {
		t.Errorf("flight following: %v", is)
	}
	v.Initial, v.To = 3000, ""
	if got := codes(Check(v, vf)); !slices.Equal(got, []string{"no_destination", "initial"}) {
		t.Errorf("flight following: %v", got)
	}
	for _, c := range [][2]string{{"rules", "SFR"}, {"cruise", "high"}, {"route", "CARML; DROP"}, {"sq", "1289"}, {"equip", "Q"}, {"nothing", "x"}} {
		if _, err := good.Set(c[0], c[1]); err == nil {
			t.Errorf("%s can be %q", c[0], c[1])
		}
	}
	if Side(good, facts) != "north" {
		t.Error("OXFRD is in the north")
	}
	if d := Diff(good, p); len(d) != 2 {
		t.Errorf("%v", d)
	}
}
