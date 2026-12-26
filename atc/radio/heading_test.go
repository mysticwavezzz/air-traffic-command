package radio

import (
	"testing"

	"github.com/mmp/vice/atc/order"
)

// TestRunwayHeading is about a heading without digits.
func TestRunwayHeading(t *testing.T) {
	const s = "wind calm runway five left fly runway heading cleared for takeoff"
	if d := Doubt(s, nil); d != "" {
		t.Error(d)
	}
	r := Parse("JetBlue 637, "+s, Context{Stations: []Station{{Callsign: "JBU637", Telephony: "JetBlue"}}, Runways: []string{"5L", "23R"}})
	if len(r.Orders) != 1 || r.Orders[0].Kind != order.Takeoff || r.Orders[0].Text != order.RunwayHeading || r.Orders[0].Heading != 0 {
		t.Errorf("%+v", r)
	}
}
