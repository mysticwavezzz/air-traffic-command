package engine

import "testing"

// TestCallName checks that an airline the voice cannot say is called by its
// ICAO code in the phonetic alphabet, and any other airline by its telephony.
func TestCallName(t *testing.T) {
	for _, c := range []struct{ callsign, telephony, want string }{
		{"RPA3879", "brickyard", "Romeo Papa Alfa 3879"},
		{"EDV4321", "endeavor", "Echo Delta Victor 4321"},
		{"UAL123", "united", "United 123"},
		{"N345AB", "", "N345AB"},
	} {
		if got := CallName(c.callsign, c.telephony); got != c.want {
			t.Errorf("CallName(%q, %q) = %q, want %q", c.callsign, c.telephony, got, c.want)
		}
	}
}
