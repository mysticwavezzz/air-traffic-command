package radio

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mmp/vice/atc/order"
)

func brief(o order.Order) string {
	ps := []string{string(o.Kind)}
	for _, p := range []string{o.Position, o.Runway, strings.Join(o.Via, ","), o.Frequency, o.Squawk, o.Altimeter} {
		if p != "" {
			ps = append(ps, p)
		}
	}
	if o.Text != "" && o.Kind != order.StandBy {
		if o.Kind == order.Information {
			ps = append(ps[:1], append([]string{o.Text}, ps[1:]...)...)
		} else {
			ps = append(ps, o.Text)
		}
	}
	return strings.Join(ps, " ")
}

func TestDifficultCalls(t *testing.T) {
	b, err := os.ReadFile("testdata/difficult.txt")
	if err != nil {
		t.Fatal(err)
	}
	var difficult []struct{ say, want string }
	for l := range strings.Lines(string(b)) {
		if say, want, ok := strings.Cut(strings.TrimSpace(l), " | "); ok && l[0] != '#' {
			difficult = append(difficult, struct{ say, want string }{say, want})
		}
	}
	ctx := Context{Stations: []Station{{Callsign: "DAL1240", Telephony: "Delta"}, {Callsign: "EDV382", Telephony: "Endeavor"}, {Callsign: "EDV383", Telephony: "Endeavor"}, {Callsign: "SKW5120", Telephony: "Skywest"}},
		Runways: []string{"2", "20", "16", "34"}, Taxiways: []string{"A", "C", "E", "U", "U1", "V"}, Heard: 0.95}
	right, asked, wrong := 0, 0, 0
	for _, c := range difficult {
		r := Parse(c.say, ctx)
		got := "?"
		if r.Status == OK {
			var os []string
			for _, o := range r.Orders {
				os = append(os, brief(o))
			}
			got = r.Callsign + " " + strings.Join(os, "; ")
		}
		switch {
		case got == c.want:
			right++
		case got == "?":
			asked++
			t.Log(fmt.Sprintf("asked again: %q: %s", c.say, r.Reason))
		default:
			wrong++
			t.Errorf("%q\n got %s\nwant %s", c.say, got, c.want)
		}
	}
	t.Logf("%d right, %d asked again, %d wrong of %d", right, asked, wrong, len(difficult))
	for _, c := range [][2]string{ // as they were really heard
		{"Delta 1240 contact tower, 121.9 a correction, 121.1.", "contact tower 121.1"}, {"Delta 1240 says soul's on board.", "say souls"}} {
		if r := Parse(c[0], ctx); r.Status != OK || brief(r.Orders[0]) != c[1] {
			t.Errorf("%q: %+v", c[0], r)
		}
	}
	if right < 36 {
		t.Error("too many had to be repeated")
	}
}
