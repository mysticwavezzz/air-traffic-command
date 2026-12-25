package game

import "testing"

// Airliners park at the terminal, freight and private aircraft do not.
func TestWhoParksWhere(t *testing.T) {
	for callsign, want := range map[string]string{
		"AAL123": "terminal", "EDV4967": "terminal", "FDX1404": "cargo", "UPS908": "cargo", "N1755": "ga", "N34PC": "ga", "EJA551": "ga",
	} {
		if got := area(airlineOf(callsign)); got != want {
			t.Errorf("%s parks at %q, want %q", callsign, got, want)
		}
	}
}
