// Package order defines the instructions a controller can give. Voice, text,
// the AI controllers and tests all produce these, and nothing else changes
// what an aircraft does.
package order

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Kind string

// RunwayHeading is the text of a takeoff clearance that says so.
const RunwayHeading = "runway heading"

const (
	ClearIFR        Kind = "clear_ifr"
	ClearVFR        Kind = "clear_vfr" // departs by visual rules, at or below Altitude
	ReadbackCorrect Kind = "readback_correct"
	Push            Kind = "push"
	Taxi            Kind = "taxi"      // to a runway
	TaxiPark        Kind = "taxi_park" // to parking
	HoldPosition    Kind = "hold_position"
	Continue        Kind = "continue_taxi"
	HoldShort       Kind = "hold_short"
	Cross           Kind = "cross"
	LineUp          Kind = "line_up_and_wait"
	Takeoff         Kind = "takeoff"
	CancelTakeoff   Kind = "cancel_takeoff"
	Land            Kind = "land"
	ContinueApch    Kind = "continue_approach"
	GoAround        Kind = "go_around"
	Exit            Kind = "exit"
	Contact         Kind = "contact"
	SayAgain        Kind = "say_again"
	Say             Kind = "say" // asks the crew: Text is fuel, souls, intentions, conditions or gate
	StandBy         Kind = "stand_by"
	Vehicle         Kind = "vehicle" // not to an aircraft; Text is what it may do
	Unable          Kind = "unable"
	Approve         Kind = "approve" // what the crew asked for
	Roger           Kind = "roger"
	Transponder     Kind = "transponder"     // Squawk is a code; Text is ident, altitude, standby, reset or verify altitude
	Information     Kind = "information"     // Text is the letter of the ATIS that is current; Altimeter alone gives only that
	PilotDeviation  Kind = "pilot_deviation" // tells the crew to call the facility
	Radar           Kind = "radar"           // Text holds a command for the airborne simulation
)

// Order is one instruction to one aircraft. Only the fields its kind uses
// are set.
type Order struct {
	Kind       Kind     `json:"kind"`
	Runway     string   `json:"runway,omitempty"`     // a runway end, except that a crossing may name the pair
	At         string   `json:"at,omitempty"`         // the taxiway of an intersection departure or an exit
	Via        []string `json:"via,omitempty"`        // taxiways
	HoldShort  []string `json:"hold_short,omitempty"` // runways
	Cross      []string `json:"cross,omitempty"`      // runways
	Dest       string   `json:"dest,omitempty"`       // clearance limit
	Altitude   int      `json:"altitude,omitempty"`
	Squawk     string   `json:"squawk,omitempty"`
	Frequency  string   `json:"frequency,omitempty"`
	Position   string   `json:"position,omitempty"` // the position to contact: ground, tower, ...
	Heading    int      `json:"heading,omitempty"`
	Procedure  string   `json:"procedure,omitempty"` // SID
	Tail       string   `json:"tail,omitempty"`      // where it points after a pushback
	Text       string   `json:"text,omitempty"`
	Altimeter  string   `json:"altimeter,omitempty"`
	Wind       string   `json:"wind,omitempty"`
	Traffic    string   `json:"traffic,omitempty"` // traffic information given with it
	Sequence   int      `json:"sequence,omitempty"`
	Correction bool     `json:"correction,omitempty"`
	Expect     int      `json:"expect,omitempty"` // the altitude to expect 10 minutes after departure
}

// Asks are the questions to a crew, as they are said.
var Asks = map[string]string{"fuel": "fuel remaining", "souls": "souls on board", "intentions": "intentions", "conditions": "flight conditions", "gate": "gate number", "atis": "which information you have"}

// Safety reports whether an order has to be read back: anything about a
// runway, and the items of a clearance.
func (o Order) Safety() bool {
	switch o.Kind {
	case ClearIFR, ClearVFR, HoldShort, Cross, LineUp, Takeoff, Land, Taxi, HoldPosition, GoAround, CancelTakeoff:
		return true
	case TaxiPark:
		return len(o.HoldShort) > 0 || len(o.Cross) > 0
	}
	return false
}

// Readback is whether the pilot has repeated a clearance.
type Readback string

const (
	ReadbackPending Readback = "pending"
	ReadbackOK      Readback = "correct"
	ReadbackWrong   Readback = "incorrect"
	ReadbackNone    Readback = "none" // the pilot said unable or did not answer
)

// Execution is how far the pilot has got with a clearance.
type Execution string

const (
	Issued     Execution = "issued"
	Active     Execution = "active"
	Superseded Execution = "superseded"
	Refused    Execution = "refused"
	Lost       Execution = "lost" // the transmission did not get through
)

// Clearance is what one transmission told an aircraft to do, and what came
// of it. Version counts the clearances an aircraft has accepted.
type Clearance struct {
	ID       string    `json:"id"`
	Callsign string    `json:"callsign"`
	Position string    `json:"position"`
	By       string    `json:"by"`
	Version  int       `json:"version"`
	Issued   time.Time `json:"issued"`
	Orders   []Order   `json:"orders"`
	Readback Readback  `json:"readback"`
	Exec     Execution `json:"execution"`
	Reason   string    `json:"reason,omitempty"`
	Text     string    `json:"text"`
}

var phonetic = [26]string{"alfa", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliett",
	"kilo", "lima", "mike", "november", "oscar", "papa", "quebec", "romeo", "sierra", "tango", "uniform", "victor",
	"whiskey", "x-ray", "yankee", "zulu"}

var digits = [10]string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "niner"}

// Spell gives letters and digits as they are spoken: "U4" is "uniform four".
func Spell(s string) string {
	var w []string
	for _, r := range strings.ToUpper(s) {
		switch {
		case r >= 'A' && r <= 'Z':
			w = append(w, phonetic[r-'A'])
		case r >= '0' && r <= '9':
			w = append(w, digits[r-'0'])
		case r == '.':
			w = append(w, "point")
		}
	}
	return strings.Join(w, " ")
}

// Style is how orders are put into words.
type Style int

const (
	Written Style = iota // "RUNWAY 2, TAXI VIA U, U4" for captions and strips
	Spoken               // for speech synthesis
)

func (st Style) spell(s string) string {
	if st == Spoken {
		return Spell(s)
	}
	return s
}

func (st Style) list(names []string) string {
	w := make([]string, len(names))
	for i, n := range names {
		w[i] = st.spell(n)
	}
	return strings.Join(w, ", ")
}

func (st Style) altitude(ft int) string {
	if st == Written {
		return strconv.Itoa(ft)
	}
	if ft >= 18000 {
		return "flight level " + Spell(strconv.Itoa(ft/100))
	}
	s := Spell(strconv.Itoa(ft/1000)) + " thousand"
	if ft < 1000 {
		s = ""
	}
	if h := ft % 1000 / 100; h > 0 {
		s = strings.TrimSpace(s + " " + digits[h] + " hundred")
	}
	return s
}

func (st Style) runway(r string) string {
	if st == Written {
		return "runway " + r
	}
	side := map[byte]string{'L': " left", 'R': " right", 'C': " center"}
	if s, ok := side[r[max(0, len(r)-1)]]; ok {
		return "runway " + Spell(r[:len(r)-1]) + s
	}
	if a, b, ok := strings.Cut(r, "/"); ok {
		return "runway " + Spell(a) + " " + Spell(b)
	}
	return "runway " + Spell(r)
}

func (st Style) runwayAt(o Order) string {
	s := st.runway(o.Runway)
	if o.At != "" {
		s += " at " + st.spell(o.At)
	}
	return s
}

// Phrase puts an order into the words a controller uses.
func (st Style) Phrase(o Order) string {
	var p []string
	add := func(format string, a ...any) { p = append(p, fmt.Sprintf(format, a...)) }
	route := func() {
		if len(o.Via) > 0 {
			add("via %s", st.list(o.Via))
		}
		for _, r := range o.Cross {
			add("cross %s", st.runway(r))
		}
		for _, r := range o.HoldShort {
			add("hold short of %s", st.runway(r))
		}
	}
	switch o.Kind {
	case ClearIFR:
		add("cleared to %s airport", o.Dest)
		if o.Procedure != "" {
			add("%s departure", o.Procedure)
		}
		add("then as filed")
		if o.Altitude > 0 {
			add("maintain %s", st.altitude(o.Altitude))
		}
		if o.Expect > 0 {
			add("expect %s one zero minutes after departure", st.altitude(o.Expect))
		}
		if o.Frequency != "" {
			add("departure frequency %s", st.spell(o.Frequency))
		}
		if o.Squawk != "" {
			add("squawk %s", st.spell(o.Squawk))
		}
	case ClearVFR:
		if o.Text == "only" { // the altitude by itself
			add("%s", st.altitude(o.Altitude))
			break
		}
		if o.Altitude > 0 {
			add("maintain VFR at or below %s", st.altitude(o.Altitude))
		}
		if o.Frequency != "" {
			add("departure frequency %s", st.spell(o.Frequency))
		}
		if o.Squawk != "" {
			add("squawk %s", st.spell(o.Squawk))
		}
	case ReadbackCorrect:
		add("readback correct")
	case Push:
		if add("pushback approved"); o.Tail != "" {
			add("tail %s", o.Tail)
		}
	case Taxi:
		add("%s", st.runwayAt(o))
		p = append(p, "taxi")
		if n := len(p); len(o.Via) > 0 {
			p[n-1] = "taxi via " + st.list(o.Via)
		}
		via := o.Via
		o.Via = nil
		route()
		o.Via = via
	case TaxiPark:
		if len(o.Via) > 0 {
			add("taxi to parking via %s", st.list(o.Via))
			o.Via = nil
		} else {
			add("taxi to parking")
		}
		route()
	case HoldPosition:
		add("hold position")
	case Continue:
		add("continue taxi")
	case HoldShort:
		add("hold short of %s", st.runway(o.Runway))
	case Cross:
		add("cross %s", st.runwayAt(o))
	case LineUp:
		add("%s", st.runwayAt(o))
		add("line up and wait")
	case Takeoff:
		if o.Wind != "" {
			add("wind %s", o.Wind)
		}
		add("%s", st.runwayAt(o))
		if o.Heading > 0 {
			add("fly heading %s", st.spell(fmt.Sprintf("%03d", o.Heading)))
		} else if o.Text == RunwayHeading {
			add("fly runway heading")
		}
		add("cleared for takeoff")
	case CancelTakeoff:
		add("cancel takeoff clearance")
	case Land:
		if o.Sequence > 1 {
			add("number %s", st.spell(strconv.Itoa(o.Sequence)))
		}
		if o.Wind != "" {
			add("wind %s", o.Wind)
		}
		add("%s", st.runway(o.Runway))
		add("cleared to land")
	case ContinueApch:
		add("continue")
	case GoAround:
		add("go around")
	case Exit:
		add("exit at %s", st.spell(o.At))
	case Contact:
		if o.Frequency != "" {
			add("contact %s %s", o.Position, st.spell(o.Frequency))
		} else {
			add("contact %s", o.Position)
		}
	case SayAgain:
		add("say again")
	case Say:
		add("say %s", Asks[o.Text])
	case Transponder:
		if o.Text == "reset" {
			add("reset transponder")
		}
		if o.Squawk != "" {
			add("squawk %s", o.Squawk)
		}
		switch o.Text {
		case "ident":
			add("ident")
		case "altitude":
			add("squawk altitude")
		case "standby":
			add("squawk standby")
		case "say altitude", "verify altitude":
			add("%s", o.Text)
		}
	case Information:
		if o.Text != "" {
			add("information %s is current", Spell(o.Text))
		}
		if o.Altimeter != "" {
			add("altimeter %s", o.Altimeter)
		}
		if o.Wind != "" {
			add("wind %s", o.Wind)
		}
	case StandBy:
		if o.Sequence > 0 {
			add("number %s", st.spell(strconv.Itoa(o.Sequence)))
		}
		if o.Text != "" {
			add("%s", o.Text)
		} else {
			add("stand by")
		}
		if o.Traffic != "" {
			add("%s", o.Traffic)
		}
	case Approve:
		add("approved as requested")
	case Roger:
		add("roger")
	case PilotDeviation:
		// The number is one of those set aside for fiction.
		add("possible pilot deviation, advise you contact %s at 804-555-0142", o.Position)
	case Unable:
		add("unable")
		if o.Text != "" {
			add("%s", o.Text)
		}
	case Radar:
		add("%s", o.Text)
	}
	if o.Traffic != "" {
		add("%s", o.Traffic)
	}
	return strings.Join(p, ", ")
}

// Transmission puts orders for one aircraft into words, starting with who is
// called.
func (st Style) Transmission(callsign string, orders []Order) string {
	parts := []string{callsign}
	for i, o := range orders {
		if i == 0 && o.Correction {
			parts = append(parts, "negative")
		}
		parts = append(parts, st.Phrase(o))
	}
	return strings.Join(parts, ", ")
}

// Readback puts what the pilot understood into words, ending with who says
// it.
func (st Style) Readback(callsign string, orders []Order) string {
	var parts []string
	for _, o := range orders {
		o.Wind, o.Traffic, o.Sequence = "", "", 0
		switch o.Kind {
		case ReadbackCorrect, StandBy, ContinueApch, Continue, Approve, Roger:
			parts = append(parts, "roger")
		case Contact:
			parts = append(parts, strings.TrimSpace("over to "+o.Position+" "+st.spell(o.Frequency)))
		case SayAgain:
			parts = append(parts, "saying again")
		default:
			parts = append(parts, st.Phrase(o))
		}
	}
	return strings.Join(append(slices.Compact(parts), callsign), ", ")
}
