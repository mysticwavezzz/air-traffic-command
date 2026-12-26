package pilot

import (
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/mmp/vice/atc/order"
)

// Readback puts what the crew understood into its own words. Crews differ in
// how they talk, and the same crew does not always say a thing the same way,
// but whatever has to be read back (7110.65 2-4-3, AIM 4-4-7) is always in it:
// the runway, hold short instructions, clearances, codes and frequencies.
func (c *Crew) Readback(name string, orders []order.Order, r *rand.Rand) string {
	var parts []string
	bye := ""
	for _, o := range orders {
		if o.Kind == order.Information && o.Wind != "" {
			parts = append(parts, pick(r, "thanks", "copy the wind"))
			continue
		}
		if o.Kind == order.StandBy && (o.Sequence > 0 || o.Text != "") {
			switch {
			case o.Sequence > 0:
				parts = append(parts, "number "+digit(o.Sequence)+pick(r, "", ", standing by"))
			default:
				parts = append(parts, pick(r, "roger, ", "copy, ")+strings.TrimPrefix(o.Text, "expect "))
			}
			continue
		}
		traffic := o.Traffic
		o.Wind, o.Traffic, o.Sequence = "", "", 0
		switch o.Kind {
		case order.ReadbackCorrect:
			parts = append(parts, pick(r, "roger", "thanks"))
		case order.StandBy:
			parts = append(parts, pick(r, "standing by", "roger"))
		case order.ContinueApch:
			parts = append(parts, pick(r, "continuing", "roger, continue"))
		case order.Continue:
			parts = append(parts, pick(r, "continuing taxi", "continue taxi"))
		case order.HoldPosition:
			parts = append(parts, pick(r, "holding position", "hold position"))
		case order.GoAround:
			parts = append(parts, pick(r, "going around", "go around"))
			if o.Altitude > 0 {
				parts = append(parts, order.Written.Phrase(order.Order{Kind: order.GoAround, Altitude: o.Altitude})[len("go around, "):])
			}
		case order.Push:
			parts = append(parts, pick(r, "pushback approved", "push approved"))
		case order.GiveWay:
			parts = append(parts, map[bool]string{true: "follow", false: "give way to"}[o.Text == "follow"]+" the "+traffic)
		case order.Expedite:
			parts = append(parts, pick(r, "expediting", "no delay"))
		case order.Exit:
			if o.At == "" {
				parts = append(parts, pick(r, "next taxiway", "next one off")+map[bool]string{true: " on the " + o.Tail}[o.Tail != ""])
			} else {
				parts = append(parts, order.Written.Phrase(o))
			}
		case order.Unable, order.Approve, order.Roger:
			parts = append(parts, "roger")
		case order.Information:
			switch {
			case o.Text == "":
				parts = append(parts, strings.TrimPrefix(o.Altimeter, "altimeter "))
			case order.Spell(o.Text) == c.ATIS:
				parts = append(parts, pick(r, "we have ", "and we have ")+c.ATIS)
			default:
				parts = append(parts, pick(r, "we'll get ", "we'll pick up ")+order.Spell(o.Text))
			}
		case order.PilotDeviation:
			parts = append(parts, "roger, copied the number, we'll call")
		case order.SayAgain:
			parts = append(parts, "saying again")
		case order.Contact:
			to := o.Position
			if o.Frequency != "" {
				to += " " + o.Frequency
				if r.Float64() < 0.35 {
					to = o.Frequency
				}
			}
			over := pick(r, "over to ", "")
			if o.Frequency == "" {
				over = "over to " // the bare name says nothing
			}
			parts = append(parts, strings.TrimSpace(over+to))
			if r.Float64() < 0.25+0.4*c.Traits.Chatty {
				bye = pick(r, "good day", "so long", "have a good one")
			}
		default:
			parts = append(parts, order.Written.Phrase(o))
		}
	}
	text := strings.Join(slices.Compact(parts), ", ")
	// A crew that is new to this hesitates now and then, more so with a lot to
	// repeat.
	if r.Float64() < (0.08+0.04*float64(len(parts)))*(1-c.Traits.Experience) {
		if n := len(parts); n > 2 && r.Float64() < 0.4 {
			text = strings.Join(parts[:n-1], ", ") + ", and, uh, " + parts[n-1]
		} else {
			text = pick(r, "uh, ", "okay, ", "um, ") + text
		}
	}
	first := 0.15 + 0.2*c.Traits.Experience
	if len(orders) == 1 && r.Float64() < first {
		text = name + ", " + text
	} else {
		text += ", " + name
	}
	if bye != "" {
		text += ", " + bye
	}
	return text
}

func pick(r *rand.Rand, of ...string) string { return of[r.IntN(len(of))] }
