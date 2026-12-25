package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mmp/vice/atc/surveil"
)

// TestDisplaysKnowNoMoreThanTheSensors takes an aircraft's transponder away in
// different ways and checks that what the page gets never says what only the
// simulation can know.
func TestDisplaysKnowNoMoreThanTheSensors(t *testing.T) {
	w := open(t)
	w.begin(`"PCT_RIC"`)
	var x target
	for i := 0; x.Callsign == ""; i++ {
		if i > 100 {
			t.Fatal("nobody comes")
		}
		for _, q := range w.state(10).Targets {
			if q.Ours && q.Alt != nil && *q.Alt > 5000 && !q.VFR {
				x = q
			}
		}
	}
	g := w.s.g.Shift
	v := g.Eyes.Avionics[x.Callsign]
	find := func(id int) *target {
		for _, q := range w.state(0).Targets {
			if q.Number == id {
				return &q
			}
		}
		return nil
	}
	v.Encoder = false
	w.state(12)
	if q := find(x.Number); q == nil || q.Alt != nil || q.Alert != "" {
		t.Errorf("without altitude reporting: %+v", q)
	}
	v.Encoder = true
	v.Code = "4242"
	w.state(12)
	if q := find(x.Number); q == nil || q.Callsign != x.Callsign || q.Code != "4242" || !strings.Contains(strings.Join(q.Notes, " "), "wrong_code") {
		t.Errorf("a wrong code: %+v", q)
	}
	// Gone from the display altogether; then it comes back with the wrong
	// code, and nothing may say who it is but what it says itself.
	v.Mode, v.ADSB = surveil.Off, surveil.NoADSB
	g.Eyes.Site.Lat += 6 // out of the radar's sight
	for range 9 {
		w.state(5)
	}
	if q := find(x.Number); q != nil {
		t.Errorf("still displayed: %+v", q)
	}
	b, _ := json.Marshal(w.state(0).Targets)
	if strings.Contains(string(b), `"cs":"`+x.Callsign) {
		t.Error("the page is told about an aircraft that no sensor sees")
	}
	missing := false
	for _, cs := range w.state(0).Unseen {
		missing = missing || cs == x.Callsign
	}
	if !missing {
		t.Error("nobody says that it has no track")
	}
	g.Eyes.Site.Lat -= 6
	v.Mode = surveil.Altitude
	w.state(15)
	q := find(x.Number)
	if q == nil || q.Callsign == x.Callsign || q.Type != "" || q.Said != "" || q.Track.Squawk != "" {
		t.Fatalf("back with a code that is nobody's: %+v", q)
	}
	w.do("act", `{"kind":"identify","id":`+jsonInt(q.Number)+`,"callsign":"`+x.Callsign+`"}`)
	if q := find(x.Number); q == nil || q.Callsign != x.Callsign {
		t.Errorf("after it was identified: %+v", q)
	}
}

func jsonInt(n int) string { b, _ := json.Marshal(n); return string(b) }
