package radio

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mmp/vice/atc/order"
)

// what writes an order with everything in it, for comparison.
func what(o order.Order) string {
	s := string(o.Kind)
	add := func(k, v string) {
		if v != "" {
			s += " " + k + v
		}
	}
	add("", o.Runway)
	add("@", o.At)
	add("via ", strings.Join(o.Via, ","))
	add("short ", strings.Join(o.HoldShort, ","))
	add("cross ", strings.Join(o.Cross, ","))
	if o.Altitude > 0 {
		add("alt ", fmt.Sprint(o.Altitude))
	}
	if o.Heading > 0 {
		add("hdg ", fmt.Sprint(o.Heading))
	}
	add("sq ", o.Squawk)
	add("", o.Position)
	add("", o.Frequency)
	add("tail ", o.Tail)
	add("alt ", o.Altimeter)
	add("[", o.Text)
	if o.Text != "" {
		s += "]"
	}
	add("<", o.Traffic)
	if o.Traffic != "" {
		s += ">"
	}
	if o.Sequence > 0 {
		add("#", fmt.Sprint(o.Sequence))
	}
	return s
}

// TestPhrases goes through what a controller says at a tower: the clearances
// and everything around them. A line of the file is what is said, and what is
// to be made of it.
func TestPhrases(t *testing.T) {
	b, err := os.ReadFile("testdata/phrases.txt")
	if err != nil {
		t.Fatal(err)
	}
	ctx := Context{Stations: []Station{{Callsign: "DAL1240", Telephony: "Delta"}, {Callsign: "EDV382", Telephony: "Endeavor"}, {Callsign: "SKW5120", Telephony: "Skywest"}},
		Runways: []string{"2", "20", "16", "34"}, Taxiways: []string{"A", "B", "C", "E", "U", "U1", "A3"}, Heard: 0.95}
	n, bad := 0, 0
	for l := range strings.Lines(string(b)) {
		say, want, ok := strings.Cut(strings.TrimSpace(l), " | ")
		if !ok || l[0] == '#' {
			continue
		}
		n++
		r, wide := Everybody(say, ctx)
		who := ""
		if wide {
			who = "all: "
		} else {
			r = Parse("Delta twelve forty, "+say, ctx)
		}
		var os []string
		for _, o := range r.Orders {
			os = append(os, what(o))
		}
		got := who + strings.Join(os, "; ")
		if r.Status != OK {
			got = "? " + r.Reason
		}
		got = strings.TrimSpace(got)
		if got != strings.TrimSpace(want) && !(want == "?" && r.Status == Clarify) {
			bad++
			t.Errorf("%-60s\n   got %s\n  want %s", say, got, want)
		}
	}
	t.Logf("%d of %d", n-bad, n)
}

// TestPlain: what is said about a readback, or about where the aircraft is, is
// not for the airborne simulation.
func TestPlain(t *testing.T) {
	roster := []Station{{Callsign: "JBU5029", Telephony: "JetBlue"}, {Callsign: "JBU502", Telephony: "JetBlue"}}
	for _, c := range [][2]string{
		{"JetBlue 5029, readback incorrect, climb and maintain one zero thousand", "climb"},
		{"JetBlue 5029, negative, turn right heading zero niner zero", "turn"},
		{"JetBlue 5029, four miles from the final fix, turn left heading three five zero", "turn"},
		{"JetBlue 5029, one zero miles from KAYLA, turn left heading three five zero", "turn"},
	} {
		got := strings.Fields(Plain(c[0], roster))
		if len(got) < 6 || got[0] != "JetBlue" || got[2] != c[1] && got[5] != c[1] {
			t.Errorf("%q becomes %q", c[0], got)
		}
	}
	for s, want := range map[string]int{"delta 12 climb and maintain one zero thousand": 10000, "delta 12 descend and maintain flight level two four zero": 24000, "delta 12 maintain five thousand": 0} {
		if _, got := Level(s); got != want {
			t.Errorf("%q is %d", s, got)
		}
	}
}
