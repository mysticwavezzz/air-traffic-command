package review

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/policy"
)

// Other causes than those of whoever was on position. They are told apart
// from the evidence, and none of them is held against the controller.
const (
	Recognition  Cause = "recognition"         // the words were not understood as they were said
	Computer     Cause = "computer_controller" // a simulated controller's instruction
	Unobservable Cause = "unobservable"        // nobody could have seen it
)

// unsure is how certain the recognizer has to be for an instruction to count
// as the controller's own words beyond doubt.
const unsure = 0.75

// Known is what the people involved could know at the time, as opposed to what
// was so: what the display showed, what was understood of what was said, who
// had the aircraft, what was said on the telephone, and by which text of the
// rule it is judged.
type Known struct {
	Rule    string   `json:"rule,omitempty"`
	Display []string `json:"display,omitempty"`
	Heard   []string `json:"heard,omitempty"`
	Owners  []string `json:"owners,omitempty"`
	Phone   []string `json:"phone,omitempty"`
	// Unseen are aircraft that the display did not show, or not where they
	// were, in the last half minute before the event.
	Unseen []string `json:"unseen,omitempty"`
}

// knew gathers it for the finding or deviation f. about tells which entries
// concern the aircraft involved.
func knew(events []event.Event, f event.Event, who string, about func(event.Event) bool) (Known, []string) {
	var k Known
	var doubts []string
	if r := policy.ByID(f.Data["rule"]); r != nil {
		on, _, _ := r.On(f.Time)
		k.Rule = r.Title
		if on.Edition != "" {
			k.Rule += ": " + on.Source + ", " + on.Edition
			if on.Section != "" {
				k.Rule += ", paragraph " + on.Section
			}
		}
	}
	at := func(e event.Event) string { return e.Time.UTC().Format("15:04:05") + " " }
	dark := map[string]string{}
	lastHeard := map[string]event.Event{}
	lastWord := map[string]event.Event{}
	for _, e := range events {
		if e.Time.After(f.Time) {
			break
		}
		if e.Type == "surveillance.track" && about(e) {
			delete(dark, e.Entity)
			if s := e.Data["state"]; s == "lost" || s == "coasting" || s == "primary" {
				dark[e.Entity] = s
			}
		}
		if e.Time.Before(f.Time.Add(-4 * time.Minute)) {
			continue
		}
		switch {
		case e.Type == "surveillance.track" && about(e):
			line := at(e) + e.Entity + ": " + map[string]string{"associated": "shown with its data", "unassociated": "shown without a name", "primary": "only an echo is left",
				"coasting": "not seen; the track is a guess", "lost": "no longer shown"}[e.Data["state"]]
			if n := e.Data["notes"]; n != "" {
				line += " (" + strings.ReplaceAll(n, "_", " ") + ")"
			}
			k.Display = append(k.Display, line)
		case e.Type == "radio.unclear" && e.Actor == who:
			k.Heard = append(k.Heard, at(e)+"not understood: \""+e.Data["text"]+"\"")
		case e.Type == "clearance.issued" && about(e):
			lastWord[e.Entity] = e
			if e.Data["understood"] != "" && e.Actor == who {
				lastHeard[e.Entity] = e
				k.Heard = append(k.Heard, fmt.Sprintf("%s\"%s\" was taken for \"%s\" (certain to %s)", at(e), e.Data["text"], e.Data["understood"], e.Data["confidence"]))
			}
		case (e.Type == "ownership.transferred" || e.Type == "handoff.accepted" || e.Type == "handoff.offered") && about(e):
			k.Owners = append(k.Owners, at(e)+e.Entity+" "+strings.ReplaceAll(e.Type[strings.IndexByte(e.Type, '.')+1:], "_", " ")+" to "+e.Data["to"])
		case strings.HasPrefix(e.Type, "phone.") && (e.Data["subject"] == "" || about(event.Event{Entity: e.Data["subject"]})):
			line := at(e) + e.Data["from"] + " and " + e.Data["to"] + ": " + strings.TrimPrefix(e.Type, "phone.")
			if o := e.Data["outcome"]; o != "" {
				line += ", " + o
			}
			k.Phone = append(k.Phone, line)
		}
	}
	for cs, s := range dark {
		if cs != "" {
			k.Unseen = append(k.Unseen, cs)
			doubts = append(doubts, "the display did not show "+cs+" properly ("+s+")")
		}
	}
	slices.Sort(k.Unseen)
	slices.Sort(doubts)
	if e, ok := lastHeard[f.Entity]; ok {
		if c, err := strconv.ParseFloat(e.Data["confidence"], 64); err == nil && c < unsure {
			doubts = append(doubts, "the recognizer was not certain of the last instruction")
		}
	}
	// The other aircraft was moved by a simulated controller, and this one
	// was not told anything.
	if _, mine := lastWord[f.Entity]; !mine || strings.HasPrefix(lastWord[f.Entity].Actor, "ai:") {
		for cs, e := range lastWord {
			if strings.HasPrefix(e.Actor, "ai:") && f.Time.Sub(e.Time) < 2*time.Minute {
				doubts = append(doubts, "the last instruction to "+cs+" came from "+e.Actor[3:])
			}
		}
	}
	return k, doubts
}
