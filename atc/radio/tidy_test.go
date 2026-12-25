package radio

import "testing"

func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		"November 39 or 78, cross runway 2":            "November 3978, cross runway 2",
		"Contact Ground 121.9er.":                      "Contact Ground 121.9.",
		"United 4-9 or 2-5. Wind 3-1-0 at 1-4":         "United 4925. Wind 310 at 14",
		"turn right heading 1900, maintain":            "turn right heading 190, maintain",
		"maintain 1900 knots":                          "maintain 190 knots",
		"Runway 16, taxi buyer Echo A hold short":      "Runway 16, taxi via Echo A hold short",
		"taxi by a victor, uniform one":                "taxi via victor, uniform one",
		"maintain flight level 250 or 270":             "maintain flight level 250 or 270", // two different altitudes
		"fly heading 290":                              "fly heading 290",
		"Never 4553, Crossrunway 16":                   "Never 4553, Cross runway 16",
		"flight level two five zero or two seven zero": "flight level two five zero or two seven zero",
		"nine or nine":                                 "nine nine",
	} {
		if got := Tidy(in); got != want {
			t.Errorf("%q became %q, not %q", in, got, want)
		}
	}
}

func TestNinerInFlightNumber(t *testing.T) {
	ctx := Context{Stations: []Station{{"ENY4931", "envoy"}, {"ENY1612", "envoy"}, {"EDV1950", "endeavor"}, {"EDV2896", "endeavor"}}, Runways: []string{"2", "20", "16", "34"}}
	for say, want := range map[string]string{
		"Envoy 49031, cross runway 34":                  "ENY4931",
		"Endeavour 19050, pushback approved":            "EDV1950",
		"Endeavour 28906 Runway 16 cleared for takeoff": "EDV2896",
	} {
		if r := Parse(say, ctx); r.Status != OK || r.Callsign != want {
			t.Errorf("%q: %+v", say, r)
		}
	}
	// A route that was not heard is asked about, not left out.
	ctx.Taxiways = []string{"A", "C", "E"}
	if r := Parse("Envoy 1612, runway 16, taxi mire echo, hold short of runway 2", ctx); r.Status == OK {
		t.Errorf("a lost route was accepted: %+v", r)
	}
}

func TestSpoken(t *testing.T) {
	for _, c := range []struct {
		say, cs, tel, cmds string
		want               bool
	}{
		{"United 126, fly heading 120", "UAL126", "united", "H120", true},
		{"United 126, fly heading 12", "UAL126", "united", "H120", false},
		{"United one two six, descend and maintain four thousand", "UAL126", "united", "D40", true},
		{"United 126, descend and maintain 4,000", "UAL126", "united", "D40", true},
		{"United 126, descend and maintain flight level 250", "UAL126", "united", "D250", true},
		{"United 126, maintain two hundred fifty knots", "UAL126", "united", "S250", true},
		{"and by four nine if you want, cross run by two", "EDV4689", "endeavor", "CBAIRR/A20", false},
		{"Endeavor 4689, climb and maintain one one thousand five hundred", "EDV4689", "endeavor", "C115", true},
	} {
		if got := Spoken(c.say, c.cs, c.tel, c.cmds); got != c.want {
			t.Errorf("%q as %s %s: %v", c.say, c.cs, c.cmds, got)
		}
	}
}
