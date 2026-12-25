package review

import (
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/event"
)

// TestInquiry decides the same deviation on different recordings.
func TestInquiry(t *testing.T) {
	at := time.Date(2025, 10, 6, 13, 0, 0, 0, time.UTC)
	seen := func(note string) []Observed {
		return []Observed{{Callsign: "JIA1", Position: "APP", Kind: "altitude", Text: "assigned 4000 feet, observed at 3500", Event: 9, At: at, Account: note, Notified: true}}
	}
	mk := func(types ...string) []event.Event {
		var es []event.Event
		for i, x := range types {
			es = append(es, event.Event{Seq: uint64(i + 1), Type: x, Entity: "JIA1", Time: at.Add(-time.Minute + time.Duration(i)*time.Second), Data: map[string]string{"rule": "radar-separation"}})
		}
		return append(es, event.Event{Seq: 9, Type: "deviation.observed", Entity: "JIA1", Time: at, Data: map[string]string{"text": "x"}})
	}
	for _, c := range []struct {
		name   string
		events []event.Event
		note   string
		cause  Cause
		found  string
	}{
		{"crew", mk("clearance.issued", "pilot.deviation"), "We set the wrong altitude.", Pilot, "the aircraft did something else"},
		{"readback let through", mk("clearance.issued", "radio.readback_error"), "We flew what we read back and nobody corrected us.", Controller, "agrees with the recording"},
		{"corrected", mk("clearance.issued", "radio.readback_error", "clearance.issued"), "", Pilot, "was corrected"},
		{"blocked", mk("clearance.issued", "radio.blocked"), "", Undetermined, "blocked"},
		{"untrue report", mk("clearance.issued"), "We flew what we read back and nobody corrected us.", Pilot, "not supported"},
	} {
		q := Inquire("S1", seen(c.note), c.events, 1)[0]
		for _, e := range q.Evidence.Events {
			if e.Type == "pilot.deviation" {
				t.Errorf("%s: the inquiry knows what only the simulation can", c.name)
			}
		}
		q.Evidence.Track = []Fix{{At: at, Callsign: "JIA1", Altitude: 3500}, {At: at.Add(-30 * time.Second), Callsign: "JIA1", Altitude: 4400}}
		if err := q.Say("player", "I gave four thousand.", at); err != nil {
			t.Fatal(err)
		}
		if err := q.Conclude("sup", at); err != nil {
			t.Fatal(err)
		}
		if all := strings.Join(q.Outcome.Findings, "; "); q.Outcome.Cause != c.cause || !strings.Contains(all, c.found) || !strings.Contains(all, "3500 and 4400") {
			t.Errorf("%s: %s, %s", c.name, q.Outcome.Cause, all)
		}
		if q.Conclude("sup", at) == nil {
			t.Error("concluded twice")
		}
	}
}
