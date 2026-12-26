package engine

import (
	"slices"
	"strings"

	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/radio"
)

// A crew that is told something that cannot be meant for where it is does not
// ask for a repetition. It says where it is and asks whether it was meant.

// subject is what a transmission was about, going by its words, for when it
// was not understood or was not for the controller to give.
func subject(orders []order.Order, words string) string {
	for _, o := range orders {
		switch o.Kind {
		case order.Takeoff, order.LineUp:
			return "takeoff"
		case order.Land, order.ContinueApch, order.GoAround:
			return "landing"
		case order.Taxi, order.TaxiPark, order.Cross, order.HoldShort:
			return "taxi"
		case order.Push:
			return "push"
		case order.ClearIFR, order.ClearVFR:
			return "clearance"
		case order.Radar:
			if strings.HasPrefix(o.Text, "C") && len(o.Text) > 1 && strings.Contains("IRLV", o.Text[1:2]) && !strings.Contains(o.Text, "/") {
				return "approach"
			}
			return "flying"
		}
	}
	ws := strings.Fields(strings.ToLower(words))
	has := func(of ...string) bool {
		return slices.ContainsFunc(ws, func(w string) bool { return slices.Contains(of, w) })
	}
	switch {
	case has("takeoff") || has("line") && has("wait"):
		return "takeoff"
	case has("land", "landing", "option"):
		return "landing"
	case has("ils", "localizer", "visual", "rnav", "approach") && has("cleared", "expect", "intercept", "join"):
		return "approach"
	case has("taxi", "taxiway") || has("cross") && has("runway"):
		return "taxi"
	case has("push", "pushback"):
		return "push"
	case has("direct", "fix"):
		return "fix"
	case has("heading", "climb", "descend", "altitude", "speed", "knots", "vectors"):
		return "flying"
	}
	return ""
}

// wonders returns what a crew says to something that does not fit, or "" if
// all that it can say is that it did not get it.
func (s *Session) wonders(r radio.Result) string {
	about := subject(r.Orders, r.Rest+" "+r.Reason)
	if about == "" {
		return ""
	}
	f, a := s.flights[r.Callsign], s.Surf.Get(r.Callsign)
	if a == nil || f == nil || f.Phase == Final && a.Phase != ground.OffRunway {
		t, ok := s.Air.Target(r.Callsign)
		if !ok || !t.Airborne {
			return ""
		}
		inbound := t.Arriving || t.Dest == s.F.ID || f != nil && f.Phase == Final
		level := feetSaid(t.Altitude)
		at := "we're at " + level
		switch about {
		case "takeoff", "taxi", "push", "clearance":
			return "we're in the air at " + level + ", was that for us"
		case "landing":
			if f == nil || f.Phase != Final {
				return at + ", confirm a landing clearance for us"
			}
		case "approach":
			if !inbound {
				return at + " en route, confirm an approach for us"
			}
			return at + " inbound, say again the approach and the runway"
		case "fix":
			return "we didn't get the fix, can you spell it"
		}
		return ""
	}
	where := ""
	switch a.Phase {
	case ground.AtStand:
		where = "we're still parked"
		if about == "push" || about == "clearance" || about == "taxi" {
			return ""
		}
	case ground.Pushing, ground.Pushed:
		where = "we're still on the ramp"
	case ground.LinedUp:
		where = "we're on the runway"
	case ground.Rolling, ground.Landing:
		return ""
	default:
		where = "we're still on the ground"
	}
	switch about {
	case "takeoff":
		if a.Phase == ground.LinedUp || a.Phase == ground.HoldShort {
			return "confirm we are cleared for takeoff"
		}
		return where + ", confirm a takeoff clearance for us"
	case "landing", "approach", "flying", "fix":
		return where + ", was that for us"
	}
	return ""
}
