package radio

import (
	"testing"

	"github.com/mmp/vice/atc/order"
)

func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		"Cargo South 369, or 8 Runway 2":               "Cargo South 3698 Runway 2",
		"Cargo South 369\u00a0or\u00a08 Runway 2":      "Cargo South 3698 Runway 2",
		"Delta niner or 8 Runway 2":                    "Delta nine 8 Runway 2",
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

// TestDoubt: what is cut off, cannot be or is one of two is asked about, and
// what is said properly is not.
func TestDoubt(t *testing.T) {
	roster := []Station{{"UAL126", "united"}, {"UAL128", "united"}}
	for _, s := range []string{"United 126, fly heading 1", "United 126, fly heading 18", "United 126, turn right heading way", "United 126, turn left heading",
		"United 126, fly heading four hundred", "United 126, fly heading 370", "United 126, fly heading 000", "United 126, descend and maintain", "United 126 direct",
		"United 126, maintain flight level 250 or 270", "United 126 and United 128, fly heading 210", "United 126, descend and maintain 5000 [interference]"} {
		if Doubt(s, roster) == "" {
			t.Errorf("no doubt about %q", s)
		}
	}
	for _, s := range []string{"United 126, fly heading 180", "United 126, turn right heading zero niner zero, descend and maintain 5,000", "United 126, fly present heading",
		"United 126, say heading", "United 126, climb and maintain 8,000", "United 126, fly heading 210 and maintain 4000", "United 126, heading 360 vector for traffic",
		"United 126, turn left 20 degrees", "United 126, cleared ILS runway 20 approach", "United 126, maintain 170 knots until casee"} {
		if d := Doubt(s, roster); d != "" {
			t.Errorf("%q: %s", s, d)
		}
	}
	for f, ok := range map[string]bool{"121.9": true, "126.4": true, "133.72": true, "133.725": true, "121.98": false, "121.93": false, "127.55": true} {
		if channelled(f) != ok {
			t.Error(f)
		}
	}
	if !CallsAnother("Delta 101, descend and maintain 5000", "american") || CallsAnother("American 101, descend", "american") || CallsAnother("Rickyo 2875, descend", "brickyard") {
		t.Error("who was called")
	}
}

// TestNothingGraveIsLost: a clearance of which the part that matters most was
// garbled is not taken for the rest of it.
func TestNothingGraveIsLost(t *testing.T) {
	c := Context{Stations: []Station{{"RPA3150", "brickyard"}}, Taxiways: []string{"C", "E"}, Runways: []string{"16", "34", "2", "20"}, Heard: 0.95}
	r := Parse(Tidy("Brickyard 3150, Runway 16, taxi via Charlie Echo, fold short of Runway 20."), c)
	if r.Status == OK && (len(r.Orders) != 1 || len(r.Orders[0].HoldShort) != 1) {
		t.Errorf("%+v", r)
	}
	if r := Parse("Brickyard 3150, Runway 16, taxi via Charlie Echo, bowl short of runway 20", c); r.Status == OK && (len(r.Orders) != 1 || len(r.Orders[0].HoldShort) != 1) {
		t.Errorf("%+v", r)
	}
	for _, s := range []string{"Brickyard 3150, fly heading 1", "Brickyard 3150, turn right heading way"} {
		if r := Parse(Tidy(s), c); r.Status == OK {
			t.Errorf("%q: %+v", s, r)
		}
	}
}

// TestContinue: a taxi that goes on is not taken for an approach that does,
// whatever became of the word on the way.
func TestContinue(t *testing.T) {
	ctx := Context{Stations: []Station{{"DAL3317", "Delta"}, {"EDV3798", "Endeavor"}}, Runways: []string{"2", "20", "16", "34"}, Heard: 0.95}
	for s, want := range map[string]order.Kind{
		"Delta 3317, continue taxi":         order.Continue,
		"Delta 3317, continue taxing.":      order.Continue,
		"Delta 3317, continue approach":     order.ContinueApch,
		"Delta 3317, continue, number two":  order.ContinueApch,
		"Delta 3317, continue texting":      "",
		"Delta 3317, continue tax he":       "",
		"Endeavor 379 or 8, hold position.": order.HoldPosition, // niner
	} {
		r := Parse(s, ctx)
		if got := r.Status == OK; got != (want != "") || got && r.Orders[0].Kind != want {
			t.Errorf("%s: %s %v %s", s, r.Status, r.Orders, r.Reason)
		}
	}
}

func TestShown(t *testing.T) {
	for _, c := range [][3]string{
		{"Exec Chip 550, Taxi to Parking.", "Execjet 550", "Execjet 550, Taxi to Parking."},
		{"Delta 29 or 9 or 2, pushback approved.", "Delta 2992", "Delta 2992, pushback approved."},
		{"UPS4229er, reduce speed to 19 or 0.", "UPS 4229", "UPS 4229, reduce speed to 190."},
		{"American 16904, pushback approved.", "American 1694", "American 1694, pushback approved."},
		{"Roger, Delta 12", "Delta 12", "Roger, Delta 12"},
		{"turn left heading 270", "", "turn left heading 270"},
	} {
		if got := Shown(c[0], c[1]); got != c[2] {
			t.Errorf("%q is shown as %q", c[0], got)
		}
	}
}
