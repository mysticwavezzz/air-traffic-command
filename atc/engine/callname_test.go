package engine

import (
	"testing"

	"github.com/mmp/vice/atc/radio"
)

// TestCallName checks that a flight is called by its airline's telephony
// whatever a voice makes of the name, and that every way of calling it leads
// back to the same identity.
func TestCallName(t *testing.T) {
	for _, c := range []struct{ callsign, telephony, want, spelled string }{
		{"RPA3879", "brickyard", "Brickyard 3879", "Romeo Papa Alfa 3879"},
		{"EDV4321", "endeavor", "Endeavor 4321", "Echo Delta Victor 4321"},
		{"UAL123", "united", "United 123", "Uniform Alfa Lima 123"},
		// The first word of a sentence is capitalized, and X-ray has a hyphen.
		{"XOJ512", "exojet", "Exojet 512", "X-ray Oscar Juliett 512"},
		{"MXY3078", "moxy", "Moxy 3078", "Mike X-ray Yankee 3078"},
		{"JIA5120", "blue streak", "Blue Streak 5120", "JIA5120"},
		{"N345AB", "", "N345AB", "November 345 Alfa Bravo"},
	} {
		got := CallName(c.callsign, c.telephony)
		if got != c.want {
			t.Errorf("CallName(%q, %q) = %q, want %q", c.callsign, c.telephony, got, c.want)
		}
		roster := []radio.Station{{Callsign: c.callsign, Telephony: c.telephony}, {Callsign: "DAL9", Telephony: "delta"}}
		for _, said := range []string{got, c.spelled} {
			if r := radio.Parse(said+", go around", radio.Context{Stations: roster}); r.Status != radio.OK || r.Callsign != c.callsign {
				t.Errorf("%q was taken for %+v", said, r)
			}
		}
	}
}
