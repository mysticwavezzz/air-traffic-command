package radio

import "testing"

// A flight number may be said, or be written by the recognizer, as an amount.
// An altitude is not one.
func TestCountedNumber(t *testing.T) {
	roster := []Station{{"ENY2900", "envoy"}, {"UPS1015", "ups"}, {"DAL2901", "delta"}, {"AAL500", "american"}}
	for said, want := range map[string]string{
		"convoy two thousand niner hundred, contact ground 121.9":   "ENY2900",
		"envoy twenty nine hundred, contact ground 121.9":           "ENY2900",
		"delta two thousand nine hundred one, contact ground 121.9": "DAL2901",
		"ups one thousand fifteen, contact ground 121.9":            "UPS1015",
		"american five hundred, contact ground 121.9":               "AAL500",
		"climb and maintain two thousand nine hundred":              "",
		"convoy two thousand eight hundred, contact ground 121.9":   "",
	} {
		r := Parse(said, Context{Stations: roster})
		if r.Status == Clarify {
			r.Callsign = ""
		}
		if r.Callsign != want {
			t.Errorf("%q: %+v, want %q", said, r, want)
		}
	}
}

// A mangled airline name with a whole flight number is understood if only one
// flight fits, and asked about if two do.
func TestMangledName(t *testing.T) {
	aay := Station{Callsign: "AAY1570", Telephony: "allegiant"}
	for _, c := range []struct {
		said   string
		roster []Station
		want   string
	}{
		{"allegan one five seven zero, contact ground", []Station{aay, {"DAL1571", "delta"}}, "AAY1570"},
		{"gibberish one five seven zero, contact ground", []Station{aay, {"DAL1571", "delta"}}, ""},
		{"gibberish one five seven zero, contact ground", []Station{aay, {"DAL22", "delta"}}, "AAY1570"},
		{"and by one zero eight zero, pushback approved", []Station{{"ENY1080", "envoy"}, {"SKW3418", "skywest"}}, "ENY1080"},
		{"and by one zero eight zero, pushback approved", []Station{{"ENY1080", "envoy"}, {"ENY1081", "envoy"}}, ""},
		{"and one zero eight zero", []Station{{"ENY1080", "envoy"}}, ""},
		{"and speed one seven zero", []Station{{"ENY170", "envoy"}}, ""},
		{"and maintain one seven zero", []Station{{"ENY170", "envoy"}}, ""},
		{"allegan one five seven, contact ground", []Station{aay}, ""},
	} {
		m := address(words(c.said), c.roster)
		if m.Confidence < 0.6 {
			m.Callsign = ""
		}
		if m.Callsign != c.want {
			t.Errorf("%q: %+v, want %q", c.said, m, c.want)
		}
	}
}

// One of two equal digits that is lost does not matter, unless somebody else
// could be meant.
func TestSwallowedDigit(t *testing.T) {
	n := func(cs string) Station { return Station{cs, "november"} }
	for _, c := range []struct {
		said   string
		roster []Station
		want   string
	}{
		{"november three six six, readback correct", []Station{n("N3666"), n("N52"), {"DAL366", "delta"}}, "N3666"},
		{"november three six six, readback correct", []Station{n("N3666"), n("N366")}, "N366"},
		{"november three six six, readback correct", []Station{n("N3666"), n("N3366")}, ""},
		{"november three six six, readback correct", []Station{n("N3666"), n("N367")}, ""},
		{"november three six five, readback correct", []Station{n("N3666")}, ""},
	} {
		r := Parse(c.said, Context{Stations: c.roster})
		if r.Status == Clarify {
			r.Callsign = ""
		}
		if r.Callsign != c.want {
			t.Errorf("%q with %v: %+v, want %q", c.said, c.roster, r, c.want)
		}
	}
}
