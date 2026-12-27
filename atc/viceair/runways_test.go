package viceair

import (
	"testing"

	av "github.com/mmp/vice/aviation"
)

// Atlanta's scenario has a runway for each direction. All of the departures
// were put on the first one, and the other lay idle.
func TestDeparturesShareTheRunways(t *testing.T) {
	routes := map[av.ExitID]av.ExitRoutes{"NORTE": {{}}, "SOUTH": {{}}, "PLAIN": {{}}}
	ap := &av.Airport{ExitCategories: map[av.ExitID]string{"NORTE": "North", "SOUTH": "South"},
		DepartureRoutes: map[av.RunwayID]map[av.ExitID]av.ExitRoutes{"26L": routes, "27R": routes}}
	rates := map[av.RunwayID]map[string]float32{"26L": {"North": 15, "West": 15}, "27R": {"East": 15, "South": 15}}
	for _, c := range []struct{ exit, runway, category string }{
		{"NORTE", "26L", "North"}, {"SOUTH", "27R", "South"}, {"PLAIN", "26L", "North"},
	} {
		if r, cat := leaves(ap, rates, c.exit, "B738"); string(r) != c.runway || cat != c.category {
			t.Errorf("over %s from %s as %q, not from %s as %q", c.exit, r, cat, c.runway, c.category)
		}
	}
	// Where nothing is shared out, the first runway takes them all.
	plain := map[av.RunwayID]map[string]float32{"26L": {"": 15}, "27R": {"": 15}}
	if r, _ := leaves(ap, plain, "SOUTH", "B738"); r != "26L" {
		t.Errorf("from %s", r)
	}
}

// Pittsburgh's scenarios have some exits for one runway and the others for the
// other, all in one category. Everything was sent to the first runway, which
// had no way to half of them, and none of it was made.
func TestDeparturesGoWhereTheirRouteIs(t *testing.T) {
	ap := &av.Airport{ExitCategories: map[av.ExitID]string{"NORTE": "ALL", "SOUTH": "ALL"},
		DepartureRoutes: map[av.RunwayID]map[av.ExitID]av.ExitRoutes{"10C": {"NORTE": {{}}}, "14": {"SOUTH": {{}}}}}
	for _, category := range []string{"ALL", ""} {
		rates := map[av.RunwayID]map[string]float32{"10C": {category: 12}, "14": {category: 12}}
		for exit, runway := range map[string]string{"NORTE": "10C", "SOUTH": "14"} {
			if r, _ := leaves(ap, rates, exit, "B738"); string(r) != runway {
				t.Errorf("over %s from %s, not from %s", exit, r, runway)
			}
		}
	}
}
