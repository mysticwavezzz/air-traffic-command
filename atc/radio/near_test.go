package radio

import "testing"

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
