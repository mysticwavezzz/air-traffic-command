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
