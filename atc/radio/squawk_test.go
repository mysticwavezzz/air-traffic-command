package radio

import "testing"

// What the recognizer made of "squawk" in clearances. Either the code is
// understood or it is asked for; a clearance is never taken without it.
func TestSquawkIsNotLost(t *testing.T) {
	roster := []Station{{"UPS4305", "ups"}, {"AAY1570", "allegiant"}}
	const start = "UPS 4305, cleared to Philadelphia International Airport, lose out 6 departure, then is filed, maintain 5000, departure frequency 126.75, "
	for said, want := range map[string]string{
		"squawk 6507": "6507", "SQAC 6507.": "6507", "SQAC6507.": "6507", "swap 6507": "6507", "squat 6507": "6507", "squad 6507": "6507", "squack 6507": "6507",
		"skwak 6507": "6507", "squawk six five zero seven": "6507", "walk 6507": "", "6507": "", "squawk 650": "",
	} {
		r := Parse(Tidy(start+said), Context{Stations: roster})
		got := ""
		if r.Status == OK && len(r.Orders) == 1 {
			got = r.Orders[0].Squawk
			if got == "" {
				t.Errorf("%q was taken without the code: %+v", said, r)
			}
		}
		if got != want {
			t.Errorf("%q: %q, want %q (%+v)", said, got, want, r)
		}
	}
	if r := Parse("UPS 4305, cleared to Philadelphia, maintain 5000, departure frequency 127.55, 0507", Context{Stations: roster}); r.Status == OK {
		t.Errorf("a code after a frequency was lost: %+v", r)
	}
	for _, s := range []string{"delta 1200, taxi via alpha", "swap 12", "skywest 3456, taxi via alpha", "contact ground 121.9"} {
		if Tidy(s) != s {
			t.Errorf("%q became %q", s, Tidy(s))
		}
	}
}

func TestPulledShort(t *testing.T) {
	for _, s := range []string{"taxi via A, pulled short of runway 20", "taxi via A, pold short of runway 20", "taxi via A, old short of runway 20"} {
		if got := Tidy(s); got != "taxi via A, hold short of runway 20" {
			t.Errorf("%q became %q", s, got)
		}
	}
}

// A takeoff clearance that was not heard well is not a clearance to a place.
func TestClearedForWhat(t *testing.T) {
	roster := []Station{{"RPA3150", "brickyard"}}
	for _, s := range []string{"Record 3150, runway 16, cleared for kickoff.", "Brickyard 3150, cleared for kickoff", "Brickyard 3150, runway 16, cleared to kick off"} {
		if r := Parse(Tidy(s), Context{Stations: roster, Runways: []string{"16", "34"}}); r.Status == OK {
			t.Errorf("%q: %+v", s, r)
		}
	}
	if r := Parse("Brickyard 3150, runway 16, cleared for takeoff", Context{Stations: roster, Runways: []string{"16", "34"}}); r.Status != OK {
		t.Errorf("%+v", r)
	}
}

// "Nine five" is heard as "nine oh five" now and then. There is no such channel.
func TestNineOhFive(t *testing.T) {
	roster := []Station{{"EDV3944", "endeavor"}}
	for said, want := range map[string]string{"124.905": "124.95", "124.95": "124.95", "124.9": "124.9", "124.905 47": ""} {
		r := Parse(Tidy("Endeavor 3944, cleared to Newark Liberty International Airport, Oscar X-Ray Foxtrot Romeo Delta 5 departure, then as filed, maintain 6000, expect flight level 31010 minutes after departure, departure frequency "+said+", squawk 4734."), Context{Stations: roster})
		got := ""
		if r.Status == OK && len(r.Orders) == 1 {
			got = r.Orders[0].Frequency
		}
		if got != want {
			t.Errorf("%q: %q, want %q (%+v)", said, got, want, r)
		}
	}
}
