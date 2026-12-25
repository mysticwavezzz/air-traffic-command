package radio

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/order"
)

var ric = Context{
	Stations: []Station{{"PDT4821", "piedmont"}, {"PDT4812", "piedmont"}, {"DAL1132", "delta"}, {"N345AB", ""}, {"AAL17", "american"}},
	Taxiways: []string{"A", "A2", "A3", "C", "E", "H", "J", "K", "L", "M", "M1", "M3", "N", "U", "U1", "U2", "U3", "U4", "V"},
	Runways:  []string{"2", "20", "16", "34"},
}

func TestParse(t *testing.T) {
	for _, c := range []struct{ say, callsign, want string }{
		{"Piedmont forty eight twenty one, runway two, taxi via Alpha, Uniform four", "PDT4821", "RUNWAY 2 TAXI VIA A U4"},
		{"PDT4821 runway 2 taxi via A U U4", "PDT4821", "runway 2 taxi via A U U4"},
		{"delta eleven thirty two pushback approved", "DAL1132", "pushback approved"},
		{"Delta 1132, runway 16 taxi via A, U1, hold short of runway 20", "DAL1132", "runway 16 taxi via A U1 hold short of runway 20"},
		{"delta one one three two cross runway two zero", "DAL1132", "cross runway 20"},
		{"Delta 1132 cross runway 2 at Charlie", "DAL1132", "cross runway 2 at C"},
		{"Delta 1132 runway 2 line up and wait, traffic landing runway 34", "DAL1132", "runway 2 line up and wait"},
		{"Delta 1132 wind one eight zero at one zero runway two cleared for takeoff", "DAL1132", "runway 2 cleared for takeoff"},
		{"Delta 1132 runway two at charlie cleared for takeoff", "DAL1132", "runway 2 at C cleared for takeoff"},
		{"November three four five alpha bravo runway three four cleared to land", "N345AB", "runway 34 cleared to land"},
		{"american seventeen number two following a boeing on two mile final runway 34 cleared to land", "AAL17", "number 2 runway 34 cleared to land"},
		{"american 17 go around", "AAL17", "go around"},
		{"american 17 turn left at echo, contact ground point niner", "AAL17", "exit at E contact ground 121.9"},
		{"american 17 turn left at echo, contact ground one two one point niner", "AAL17", "exit at E contact ground 121.9"},
		{"american 17 taxi to parking via H, L, C, cross runway 2, U, A2", "AAL17", "taxi to parking via H L C U A2 cross runway 2"},
		{"american 17 hold position", "AAL17", "hold position"},
		{"american 17 cancel takeoff clearance, hold position", "AAL17", "cancel takeoff clearance hold position"},
		{"american 17 cleared to charlotte airport, kallie seven departure, then as filed, maintain five thousand, departure frequency one two six point seven five, squawk four six two one",
			"AAL17", "cleared to charlotte airport KALLIE7 departure then as filed maintain 5000 departure frequency 126.75 squawk 4621"},
		{"american 17 readback correct", "AAL17", "readback correct"},
		{"american 17 runway 16 taxi via A correction runway 2 taxi via A, U4", "AAL17", "runway 2 taxi via A U4"},
		{"amerikan 17 hold position", "AAL17", "hold position"},
	} {
		r := Parse(c.say, ric)
		if r.Status != OK || r.Callsign != c.callsign {
			t.Errorf("%q: %+v", c.say, r)
			continue
		}
		for i := range r.Orders {
			r.Orders[i].Traffic, r.Orders[i].Wind, r.Orders[i].Correction = "", "", false
		}
		got := strings.TrimPrefix(order.Written.Transmission("", r.Orders), ", ")
		if g := strings.ReplaceAll(got, ",", ""); !strings.EqualFold(g, c.want) {
			t.Errorf("%q:\n got %q\nwant %q", c.say, g, c.want)
		}
	}
}

// Nothing uncertain or contradictory may come back as an order.
func TestParseAsksWhenUnsure(t *testing.T) {
	for _, say := range []string{
		"",
		"runway two cleared for takeoff", // nobody called
		"piedmont runway two cleared for takeoff",                  // two Piedmonts
		"piedmont forty eight cleared for takeoff",                 // two again
		"united 99 runway two cleared for takeoff",                 // not here
		"delta 1132 cleared for takeoff",                           // no runway
		"delta 1132 runway 7 cleared for takeoff",                  // no such runway
		"delta 1132 runway 2 taxi via zulu",                        // no such taxiway
		"delta 1132 runway 2 taxi via mike four",                   // nor this, though there is an M
		"delta 1132 taxi via alpha",                                // to where?
		"delta 1132 bananas",                                       // not an instruction
		"delta 1132 runway 2 line up and wait cleared for takeoff", // contradictory
		"delta 1132 taxi runway 16 via U1 cross runway 20 hold short of runway 20",
		"delta 1132 runway two", // unfinished
	} {
		if r := Parse(say, ric); r.Status != Clarify || len(r.Orders) != 0 || r.Reason == "" {
			t.Errorf("%q: %+v", say, r)
		}
	}
	low := ric
	low.Heard = 0.4
	if r := Parse("delta 1132 runway two cleared for takeoff", low); r.Status != Clarify {
		t.Errorf("acted on speech that was barely heard: %+v", r)
	}
	if r := Parse("delta 1132 runway two cleared for, disregard", ric); r.Status != Cancel || len(r.Orders) != 0 {
		t.Errorf("disregard: %+v", r)
	}
}

func TestFixtureAmbiguousCall(t *testing.T) {
	ctx := Context{Stations: []Station{{"SIM101", "sim"}, {"SIM110", "sim"}}, Heard: 0.4}
	if r := Parse("SIM one one ...", ctx); r.Status != Clarify || len(r.Orders) > 0 {
		t.Errorf("%+v", r)
	}
}

// What is spoken for an order has to be understood as the same order.
func TestPhraseologyRoundTrip(t *testing.T) {
	for _, os := range [][]order.Order{
		{{Kind: order.Taxi, Runway: "16", Via: []string{"A2", "U", "U1"}, HoldShort: []string{"20"}}},
		{{Kind: order.Taxi, Runway: "2", At: "C", Via: []string{"A", "U"}}},
		{{Kind: order.TaxiPark, Via: []string{"E", "U", "A3"}, Cross: []string{"2"}}},
		{{Kind: order.LineUp, Runway: "2", At: "U3"}},
		{{Kind: order.Takeoff, Runway: "34", Wind: "330 at 12"}},
		{{Kind: order.Land, Runway: "34", Wind: "330 at 12"}},
		{{Kind: order.Cross, Runway: "20"}}, {{Kind: order.HoldShort, Runway: "34"}},
		{{Kind: order.Exit, At: "M3"}, {Kind: order.Contact, Position: "ground", Frequency: "121.9"}},
		{{Kind: order.ClearIFR, Dest: "charlotte", Altitude: 5000, Frequency: "126.75", Squawk: "4621"}},
		{{Kind: order.ClearIFR, Dest: "charlotte", Altitude: 17500, Frequency: "126.75", Squawk: "0321"}},
		{{Kind: order.Push}}, {{Kind: order.CancelTakeoff}}, {{Kind: order.GoAround}}, {{Kind: order.HoldPosition}},
		{{Kind: order.Continue}}, {{Kind: order.ContinueApch}}, {{Kind: order.StandBy}}, {{Kind: order.SayAgain}},
	} {
		for _, st := range []order.Style{order.Written, order.Spoken} {
			said := st.Transmission("Delta 1132", os)
			r := Parse(said, ric)
			a, _ := json.Marshal(os)
			b, _ := json.Marshal(r.Orders)
			if r.Status != OK || string(a) != string(b) {
				t.Errorf("%q\n want %s\n  got %s (%s)", said, a, b, r.Reason)
			}
		}
	}
}

func TestChannel(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	never := func(float64) bool { return false }
	c := &Channel{Name: "TWR"}
	c.Add(Transmission{From: "P1", Text: "ready runway 2", Speaker: PilotRequest})
	c.Add(Transmission{From: "TWR", Text: "hold short runway 2", Speaker: Controller})
	c.Step(now, never)
	if c.Current == nil || c.Current.From != "TWR" {
		t.Fatalf("a pilot went ahead of the controller: %+v", c.Current)
	}
	var heard []string
	for range 30 {
		now = now.Add(time.Second)
		if tx := c.Step(now, never); tx != nil {
			heard = append(heard, tx.From)
		}
	}
	if strings.Join(heard, " ") != "TWR P1" {
		t.Errorf("heard %v", heard)
	}

	// Keying over somebody blocks both.
	c.Add(Transmission{From: "P1", Text: "request taxi please", Speaker: PilotRequest})
	c.Step(now, never)
	if tx := c.Key(Transmission{From: "TWR", Text: "P2 cross runway 2"}, now.Add(500*time.Millisecond)); !tx.Blocked || !c.Current.Blocked {
		t.Error("two transmissions at once were both heard")
	}
	// So can two pilots who start together.
	c = &Channel{Name: "TWR"}
	c.Add(Transmission{From: "P1", Text: "a", Speaker: PilotRequest})
	c.Add(Transmission{From: "P2", Text: "b", Speaker: PilotRequest})
	c.Step(now, func(float64) bool { return true })
	if !c.Current.Blocked || c.Blocks != 1 {
		t.Error("simultaneous calls were not blocked")
	}
}

func BenchmarkParse(b *testing.B) {
	for b.Loop() {
		Parse("american 17 taxi to parking via H, L, C, cross runway 2, U, A2", ric)
	}
}

// A recognizer that gets the airline's name wrong is no trouble as long as
// the number can only be one flight's.
func TestMisheardName(t *testing.T) {
	roster := []Station{{"AAY1570", "allegiant"}, {"RPA2452", "brickyard"}, {"DAL318", "delta"}, {"DAL319", "delta"}, {"N345AB", ""}}
	for in, want := range map[string]string{
		"legion one five seven zero, pushback approved":   "AAY1570",
		"LIFEGUARD1570, pushback approved":                "AAY1570",
		"breck air two four five two, pushback approved":  "RPA2452",
		"ely one five seven, pushback approved":           "", // a digit is missing
		"delta one five seven zero, pushback approved":    "", // another airline
		"dealt three one eight, pushback approved":        "", // or 319
		"maintain one five seven zero, pushback approved": "",
	} {
		r := Parse(in, Context{Stations: roster, Heard: 0.95})
		if got := r.Callsign; r.Status == OK && got != want || r.Status != OK && want != "" {
			t.Errorf("%q: %+v, want %q", in, r, want)
		}
	}
}

// TestProcedureNames checks that a departure procedure is read back whether
// it was said as a word or spelled in the phonetic alphabet.
func TestProcedureNames(t *testing.T) {
	ctx := Context{Stations: []Station{{"RPA3879", "brickyard"}}}
	for said, want := range map[string]string{
		"Brickyard 3879, cleared to Chicago O'Hare airport via the kali seven departure, maintain 5000, squawk 1740.":                                                         "KALI7",
		"Brickyard 3879, cleared to Chicago O'Hare airport via the lima uniform charlie yankee lima six departure, maintain 5000, squawk 1740.":                               "LUCYL6",
		"Brickyard 3879, cleared to Chicago O'Hare airport via the lima uniform charlie yankee lima six departure, maintained 5000, departure frequency 126.75, squawk 1740.": "LUCYL6",
		"Brickyard 3879, cleared to Chicago O'Hare airport via the golf romeo alfa charlie oscar departure, maintain 5000, squawk 1740.":                                      "GRACO",
	} {
		r := Parse(said, ctx)
		if r.Status != OK || len(r.Orders) == 0 || r.Orders[0].Procedure != want {
			t.Errorf("%q: %+v, want procedure %s", said, r, want)
		}
	}
}

// TestSpelledAirline checks that an airline called by its spelled ICAO code
// is understood as the airline's flight.
func TestSpelledAirline(t *testing.T) {
	ctx := Context{Stations: []Station{{"RPA3879", "brickyard"}}}
	r := Parse("Romeo Papa Alfa 3879, cleared to Chicago O'Hare airport, maintain 5000, squawk 1740.", ctx)
	if r.Callsign != "RPA3879" {
		t.Errorf("callsign %q, want RPA3879", r.Callsign)
	}
}
