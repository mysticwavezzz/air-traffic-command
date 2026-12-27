package radio

import (
	"slices"
	"testing"

	"github.com/mmp/vice/atc/order"
)

// Taxiways of two letters are heard, written or said, and names of one letter
// as before.
func TestTaxiwaysOfTwoLetters(t *testing.T) {
	ctx := Context{Stations: []Station{{Callsign: "FFT4617", Telephony: "Frontier Flight"}}, Taxiways: []string{"SG14", "SG", "SJ", "SJ2", "SC", "N", "U", "M", "L6", "L", "F", "LA"}, Runways: []string{"9R", "27L"}}
	for said, want := range map[string][]string{
		"taxi to parking via SG14, SG, SJ, SJ2, SC, N, U, M, L6, L, F, hold short of runway 9R": {"SG14", "SG", "SJ", "SJ2", "SC", "N", "U", "M", "L6", "L", "F"},
		"taxi to parking via sierra golf one four, sierra juliet two, november, lima six":       {"SG14", "SJ2", "N", "L6"},
		"taxi to parking via lima, foxtrot":                                                     {"L", "F"},
	} {
		r := Parse("Frontier Flight 4617, "+said, ctx)
		i := slices.IndexFunc(r.Orders, func(o order.Order) bool { return len(o.Via) > 0 })
		if i < 0 || !slices.Equal(r.Orders[i].Via, want) {
			t.Errorf("%s: %+v", said, r)
		}
	}
}

// Where S, S1 and SS1 all exist, a comma or the way they lie tells which one is
// meant. A crew at Philadelphia never understood "P3, S, S1".
func TestLettersThatAreAlsoOneName(t *testing.T) {
	meet := func(a, b string) bool {
		return slices.Contains([]string{"P3S", "SP3", "SS1", "S1S", "PSS1"}, a+b)
	}
	ctx := Context{Stations: []Station{{Callsign: "DAL3749", Telephony: "Delta"}}, Taxiways: []string{"P", "P3", "S", "S1", "SS", "SS1"}, Runways: []string{"9R", "27L", "27R"}, Meet: meet}
	for said, want := range map[string][]string{
		"runway 27L, taxi via P, P3, S, S1, hold short of runway 27R":  {"P", "P3", "S", "S1"},
		"runway two seven left, taxi via papa three sierra sierra one": {"P3", "S", "S1"},
		"runway two seven left, taxi via papa sierra sierra one":       {"P", "SS1"},
		"runway 27L, taxi via P, SS1, hold short of runway 27R":        {"P", "SS1"},
	} {
		r := Parse("Delta 3749, "+said, ctx)
		i := slices.IndexFunc(r.Orders, func(o order.Order) bool { return len(o.Via) > 0 })
		if i < 0 || !slices.Equal(r.Orders[i].Via, want) {
			t.Errorf("%s: %+v", said, r)
		}
	}
}
