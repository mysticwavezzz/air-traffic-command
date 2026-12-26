// Package pilot models flight crews: what they know, when they call, how
// long they take and what they get wrong. A crew decides only from its View,
// which holds nothing that the crew could not see or hear.
package pilot

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/order"
)

// Traits stay with a crew, from flight to flight. They change how it talks,
// how long it waits and how often it slips, and never what it is able or
// allowed to do.
type Traits struct {
	Experience float64 `json:"experience"` // 0 to 1
	Pace       float64 `json:"pace"`       // seconds before a typical answer
	TaxiKnots  float64 `json:"taxi_knots"`
	Chatty     float64 `json:"chatty"`

	Patience   float64 `json:"patience"`   // 0 to 1: how long it lets a request rest
	Aware      float64 `json:"aware"`      // how much of what others say it follows
	Procedures float64 `json:"procedures"` // how well it knows who has a say where
	Confident  float64 `json:"confident"`  // the less, the sooner it makes sure
	Familiar   float64 `json:"familiar"`   // with this airport
}

// NewTraits draws a crew's traits.
func NewTraits(r *rand.Rand) Traits {
	e := 0.3 + 0.7*r.Float64()
	t := Traits{Experience: e, Pace: 1 + 2.5*(1-e)*r.Float64() + r.Float64(), TaxiKnots: 14 + 6*r.Float64(), Chatty: r.Float64()}
	t.Patience = r.Float64()
	t.Aware = 0.25*r.Float64() + 0.75*e
	t.Procedures = 0.4*r.Float64() + 0.6*e
	t.Confident = 0.5*r.Float64() + 0.5*e
	t.Familiar = r.Float64()
	return t
}

// View is what a crew can know right now.
type View struct {
	Now      time.Time
	Phase    string // of the surface model; "final" or "airborne" in flight
	Position string // the frequency tuned: delivery, ground, tower, approach
	Runway   string // the runway they expect or were told to use
	AtHold   string // the runway they are holding short of
	Ready    bool   // the turnaround is complete
	Copies   bool   // the crew has time for its clearance, while others still board
	Alone    bool   // the ramp crew pushes it back without asking anybody
	Onto     string // the taxiway that the pushback ends on
	Starting bool   // the engines are being started
	Back     string // why they want to go back to the gate
	Stopped  time.Duration
	Blocked  string  // why they can see they are stopped, if it is traffic
	Distance float64 // miles from the runway on final
	Workload float64
	Gusts    bool // near what the aircraft can take
	Parking  string
	Wants    string // what a VFR pilot asks for before taxiing
	Approved bool   // the pushback is approved and waits for the ramp
	Slot     string // the time it was given to take off, 1534
	GateBusy string // the gate it is to have, if somebody is still there
	GateIn   int    // minutes until it expects to have one
	// Listen tells what they have heard on the frequency lately. It may be
	// nil, for a crew that has heard nothing.
	Listen func(Need, time.Time) Heard
	// RunwayOccupied is set when they can see an aircraft on the runway they
	// are about to use.
	RunwayOccupied bool
}

// Heard is what a crew has picked up on its own frequency. It holds nothing
// that was said elsewhere, before they tuned in, or while they were talking
// on another one.
type Heard struct {
	Load    float64       // share of the last minute in which somebody talked
	Quiet   time.Duration // since anybody last did
	Working bool          // the controller has been talking to others lately
	Waiting int           // others who have asked for the same and wait
	Passed  int           // others who asked for the same later and have got it
	Served  int           // others who have got the same since the crew asked
}

// Need is what a crew wants from a controller.
type Need string

const (
	NeedNothing   Need = ""
	NeedClearance Need = "clearance"
	NeedPush      Need = "push"
	NeedTaxi      Need = "taxi"
	NeedTakeoff   Need = "takeoff"
	NeedCrossing  Need = "crossing"
	NeedLanding   Need = "landing"
	NeedParking   Need = "parking"
	NeedProgress  Need = "progress" // stopped behind traffic for long
	NeedReturn    Need = "return"   // to the gate
	NeedEstimate  Need = "estimate" // how long it is going to take
	NeedWind      Need = "wind"     // on short final, in gusts

	// These come from the air.
	NeedDeviation Need = "deviation" // around weather
	NeedFuel      Need = "minimum_fuel"
	NeedPriority  Need = "priority" // an emergency
	NeedDivert    Need = "diversion"
	NeedHigher    Need = "higher"    // it has been level below its cruising altitude for long
	NeedOnCourse  Need = "on_course" // it has been on a heading for long
	NeedRide      Need = "ride"      // out of rough air
	NeedTime      Need = "time"      // to prepare for another runway
)

// Crew is the state of one flight deck.
type Crew struct {
	ID       string `json:"id"`
	Callsign string `json:"callsign"`
	Traits   Traits `json:"traits"`

	Cleared   bool    `json:"cleared"`             // has a complete IFR clearance
	Confirmed bool    `json:"confirmed,omitempty"` // and has heard that the readback was right
	Runway    string  `json:"runway,omitempty"`    // from the last taxi or landing clearance they understood
	Landing   bool    `json:"landing,omitempty"`   // cleared to land
	Winds     bool    `json:"winds,omitempty"`     // has asked for the wind
	Squawk    string  `json:"squawk,omitempty"`
	ATIS      string  `json:"atis,omitempty"` // the letter they listened to, as it is said, or "none"
	SaidATIS  string  `json:"said_atis,omitempty"`
	Fatigue   float64 `json:"fatigue,omitempty"` // 0 to 1, from the hours it has been on duty

	Asked   Need      `json:"asked,omitempty"`
	AskedAt time.Time `json:"asked_at,omitzero"`
	Asks    int       `json:"asks,omitempty"`
	Asking  time.Time `json:"asking,omitzero"` // since when they wait for a gap to begin
	// HoldUntil is when a stand by, or an answer that is still being
	// followed, lets them call again.
	HoldUntil time.Time `json:"hold_until,omitzero"`
	// Stood is when they were told to stand by for what they asked, Number
	// their place in the sequence and Expect when they can count on it, if the
	// controller said so.
	Stood     time.Time `json:"stood_by,omitzero"`
	Number    int       `json:"number,omitempty"`
	Expect    time.Time `json:"expect,omitzero"`
	GateNews  string    `json:"gate_news,omitempty"` // what its operator has just told it about its gate
	SaidSlot  bool      `json:"said_slot,omitempty"`
	Reminded  int       `json:"reminded,omitempty"` // since then
	mentioned string    // the information letter in the call that is on its way
	History   []string  `json:"history,omitempty"`
}

// remember adds to the crew's decision history, which debriefs show.
func (c *Crew) remember(now time.Time, what string) {
	c.History = append(c.History, now.UTC().Format("15:04:05")+" "+what)
	if len(c.History) > 40 {
		c.History = slices.Delete(c.History, 0, len(c.History)-40)
	}
}

// Delay is how long the crew takes to answer or act.
func (c *Crew) Delay(workload float64, r *rand.Rand) time.Duration {
	s := c.Traits.Pace * (0.7 + 0.6*r.Float64()) * (1 + workload) * (1 + 0.3*c.Fatigue)
	return time.Duration(math.Min(s, 8) * float64(time.Second))
}

// Reply is how long the crew takes to answer a transmission. Every crew has its
// habit, from those who have the button down at once to those who take two
// seconds, and now and then one is caught with its hands full.
func (c *Crew) Reply(workload float64, r *rand.Rand) time.Duration {
	habit := 0.2 + 0.75*math.Max(c.Traits.Pace-1, 0)
	u := r.Float64()
	s := habit * (0.7 + 0.5*u + 1.3*math.Pow(u, 10)) * (1 + 0.5*workload) * (1 + 0.25*c.Fatigue)
	return time.Duration(math.Min(s, 4) * float64(time.Second))
}

// Request is a call the crew wants to make.
type Request struct {
	Need Need
	Text string // without the callsign, which goes first
}

// patience is how long after its call, or after it was told to stand by, a
// crew speaks up again. That depends on what it hears meanwhile, and is never
// a fixed time: it lets a controller who is busy with others work, asks sooner
// if nobody has said anything at all, and notices who was served before it.
func (c *Crew) patience(n Need, v View, h Heard) time.Duration {
	calm := (2*c.Traits.Patience + 1 - c.Traits.Chatty) / 3
	if n == NeedLanding || n == NeedWind {
		if v.Distance < 3 {
			return 25 * time.Second // there is no time to be polite
		}
		return time.Duration(50+30*calm) * time.Second
	}
	s := 70 + 70*calm
	if !c.Stood.IsZero() {
		s = 170 + 130*calm
		if c.Number > 1 {
			s += 75 * math.Max(0, float64(c.Number-1-h.Served))
		}
		if h.Passed > 0 && c.Traits.Aware > 0.45 {
			s *= 0.6 // others who asked later have got it
		}
		if left := c.Expect.Sub(c.Stood).Seconds(); left > 0 {
			s = left + 40 + 50*calm
		}
	} else {
		switch {
		case !h.Working && h.Quiet > 20*time.Second:
			s *= 0.6 // did anybody hear it?
		case h.Waiting > 0 && c.Traits.Aware > 0.4:
			s *= 1 + 0.2*math.Min(4, float64(h.Waiting)) // it is not the only one
		}
	}
	s *= 1 + 0.6*h.Load
	s *= 1 + 0.5*math.Min(8, math.Max(0, float64(c.Asks-1)))
	return time.Duration(s) * time.Second
}

// Settle forgets what a request was told.
func (c *Crew) Settle() {
	c.Asked, c.Asks = NeedNothing, 0
	c.Stood, c.Number, c.Expect, c.Reminded = time.Time{}, 0, time.Time{}, 0
}

// Unheard is for a call that somebody else transmitted over: the crew makes
// it again, with everything in it.
func (c *Crew) Unheard(until time.Time) {
	c.Asks = max(0, c.Asks-1)
	if c.Asks == 0 {
		c.Asked = NeedNothing
	}
	if c.mentioned != "" {
		c.SaidATIS, c.mentioned = "", ""
	}
	c.HoldUntil = until
}

// want returns what the crew needs in its present situation.
func (c *Crew) want(v View) Need {
	switch v.Phase {
	case "at_stand":
		switch {
		case !c.Cleared && (v.Ready || v.Copies):
			return NeedClearance
		case !v.Ready || v.Alone || v.Approved:
			return NeedNothing
		case v.Position == "ground":
			return NeedPush
		}
	case "pushed":
		if v.Starting {
			return NeedNothing
		}
		return NeedTaxi
	case "holding_short":
		if v.AtHold == "" {
			return NeedNothing
		}
		if v.AtHold == v.Runway && c.Landing == false && v.Parking == "" {
			if v.Position == "tower" && v.Stopped > 10*time.Minute {
				return NeedEstimate
			}
			if v.Position == "tower" {
				return NeedTakeoff
			}
			return NeedNothing
		}
		if v.Stopped > 20*time.Second {
			return NeedCrossing
		}
	case "clear_of_runway":
		if v.Position == "ground" {
			return NeedParking
		}
	case "taxiing", "stopped":
		if v.Back != "" {
			return NeedReturn
		}
		if v.Blocked != "" && v.Stopped > 3*time.Minute {
			return NeedProgress
		}
	case "final":
		if v.Position == "tower" && !c.Landing {
			return NeedLanding
		}
		if v.Position == "tower" && v.Gusts && !c.Winds && v.Distance < 5 && v.Distance > 1.5 {
			return NeedWind
		}
	}
	return NeedNothing
}

// Think returns the call the crew wants to make now, or nil. busy is whether
// it already has one waiting for the frequency.
func (c *Crew) Think(v View, busy bool) *Request {
	n := c.want(v)
	if n == NeedNothing {
		if !(v.Phase == "stopped" || v.Phase == "taxiing") || c.Asked != NeedProgress {
			c.Settle() // one that rolls a few feet and stops again has not forgotten
		}
		return nil
	}
	if busy || v.Now.Before(c.HoldUntil) {
		return nil
	}
	if n != c.Asked {
		c.Settle()
	}
	var h Heard
	if v.Listen != nil {
		h = v.Listen(n, c.AskedAt)
	}
	since := c.AskedAt
	if c.Stood.After(since) {
		since = c.Stood
	}
	if n == c.Asked {
		if v.Now.Sub(since) < c.patience(n, v, h) {
			return nil
		}
		if !c.Stood.IsZero() && c.Reminded >= 3 {
			return nil // it has been heard, and knows it
		}
	} else if h.Load > 0.75 && !pressing(n) {
		// It waits for the worst to be over before it begins to ask for
		// something new, for as long as it can stand it.
		if c.Asking.IsZero() {
			c.Asking = v.Now
		}
		if v.Now.Sub(c.Asking) < time.Duration(20+40*c.Traits.Patience)*time.Second {
			return nil
		}
	}
	c.Asking = time.Time{}
	first := c.Asks == 0 && c.Stood.IsZero()
	c.Asked, c.AskedAt, c.Asks = n, v.Now, c.Asks+1
	if !c.Stood.IsZero() {
		c.Reminded++
	}
	if !first && (n == NeedTakeoff || n == NeedEstimate && c.Asks > 3) {
		return nil // everyone holding short is waiting; saying so again does not help
	}
	c.Winds = c.Winds || n == NeedWind
	text := c.phrase(n, v, first, h)
	c.remember(v.Now, "called: "+text)
	return &Request{n, text}
}

// pressing reports whether a request cannot wait for a quiet moment.
func pressing(n Need) bool {
	switch n {
	case NeedLanding, NeedWind, NeedFuel, NeedPriority, NeedTakeoff, NeedCrossing, NeedParking:
		return true
	}
	return false
}

// what is what a crew calls the thing it waits for.
var what = map[Need]string{NeedClearance: "clearance", NeedPush: "push", NeedTaxi: "taxi", NeedParking: "taxi in",
	NeedReturn: "return to the gate", NeedProgress: "taxi"}

func (c *Crew) phrase(n Need, v View, first bool, h Heard) string {
	atis := ""
	if c.ATIS != c.SaidATIS { // once is enough, whichever it is
		if c.ATIS == "none" {
			atis = ", and we couldn't get the ATIS"
		} else if c.ATIS != "" {
			atis = " with information " + c.ATIS
		}
	}
	c.mentioned = ""
	if first && (n == NeedClearance || n == NeedPush || n == NeedTaxi) {
		if atis != "" {
			c.mentioned = c.ATIS
		}
		c.SaidATIS = c.ATIS
	}
	if w := what[n]; !first && !c.Stood.IsZero() && w != "" {
		way := (len(c.Callsign) + int(c.AskedAt.Unix())/60) % 2
		switch {
		case !c.Expect.IsZero():
			return "any update on our " + w + "?"
		case c.Number > 1:
			if k := c.Number - h.Served; k > 1 {
				return "are we still number " + digit(k) + " for " + w + "?"
			}
			return "are we next for " + w + "?"
		case way == 0:
			return "still standing by for " + w
		}
		return "still with you, standing by for " + w
	}
	if !first {
		switch n {
		case NeedLanding:
			if v.Distance > 3 {
				return "runway " + v.Runway + ", " + miles(v.Distance) + " mile final"
			}
			return "short final, runway " + v.Runway + ", confirm cleared to land?"
		case NeedEstimate:
			return "still holding short of runway " + v.Runway + ", any update?"
		case NeedCrossing:
			return "still holding short of runway " + v.AtHold
		}
		// Nobody has answered. The first time they think they were not heard.
		if c.Asks == 2 && !h.Working {
			switch n {
			case NeedPush:
				return "at " + v.Parking + ", ready to push, did you get our call?"
			case NeedTaxi:
				return "ready to taxi, how do you hear?"
			case NeedClearance:
				return "at " + v.Parking + ", did you get our call for the clearance?"
			}
		}
		if c.Asks > 3 {
			return []string{"still waiting for our " + what[n], "any idea when we'll get our " + what[n] + "?", "radio check", "just checking on our " + what[n]}[c.Asks%4]
		}
		return "just checking on our " + what[n]
	}
	slot := ""
	if v.Slot != "" && !c.SaidSlot && (n == NeedPush || n == NeedTaxi) {
		slot, c.SaidSlot = ", our wheels up time is "+v.Slot, true
	}
	switch n {
	case NeedClearance:
		if v.Wants != "" {
			return "at " + v.Parking + ", " + v.Wants + atis
		}
		return "at " + v.Parking + ", IFR clearance" + atis
	case NeedPush:
		if v.Onto != "" {
			return "at " + v.Parking + ", ready to push onto taxiway " + v.Onto + slot + atis
		}
		return "at " + v.Parking + ", ready to push" + slot + atis
	case NeedReturn:
		return "we need to go back to the gate, we have " + v.Back
	case NeedTaxi:
		return "ready to taxi" + slot + atis
	case NeedTakeoff:
		return "holding short of runway " + v.Runway + ", ready"
	case NeedEstimate:
		return "any idea how long it's going to be?"
	case NeedCrossing:
		return "holding short of runway " + v.AtHold
	case NeedLanding:
		return "runway " + v.Runway + ", " + miles(v.Distance) + " mile final"
	case NeedWind:
		return "wind check"
	case NeedParking:
		if v.GateBusy != "" {
			return "clear of runway " + v.Runway + ", " + v.GateBusy + " is still occupied, can we hold here for about " + digit(v.GateIn) + " minutes?"
		}
		if c.GateNews != "" {
			news := c.GateNews
			c.GateNews = ""
			return news + "taxi to " + v.Parking
		}
		return "clear of runway " + v.Runway + ", taxi to parking"
	case NeedProgress:
		return "stopped for traffic"
	}
	return ""
}

func miles(d float64) string { return digit(int(d + 0.5)) }

func digit(n int) string {
	return []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "niner", "ten"}[max(1, min(n, 10))-1]
}

// Answer is what the crew makes of a transmission to it.
type Answer struct {
	Orders []order.Order // what the crew understood, and will do
	Text   string        // the readback, without the callsign
	Unable string        // why it will not
	Again  bool          // it did not catch the call
	Missed bool          // nor notice that it was for them
	Wrong  string        // what was misheard, for the record; the crew does not know
	Left   bool          // it was not misheard, only left out of the readback
	said   []order.Order // the readback, if something is left out of it
}

// Says is what the crew reads back.
func (a Answer) Says() []order.Order {
	if a.said != nil {
		return a.said
	}
	return a.Orders
}

// errorRate is how often a crew mishears an item, which depends on how busy
// and how experienced it is.
func (c *Crew) errorRate(workload float64) float64 {
	return 0.004 + 0.03*(1-c.Traits.Experience)*(0.4+workload)*(1+0.8*c.Fatigue)
}

// Check returns why an order cannot be followed, or "". The engine supplies
// it: whether an aircraft can do something depends on the aircraft.
type Check func(order.Order) string

// Hear has the crew take in orders addressed to it. rate scales how often it
// gets something wrong; zero makes it perfect.
func (c *Crew) Hear(orders []order.Order, v View, check Check, rate float64, r *rand.Rand) Answer {
	p := c.errorRate(v.Workload) * rate
	if len(orders) > 2 {
		p *= 1.5
	}
	if r.Float64() < p {
		if r.Float64() < 0.35 {
			c.remember(v.Now, "missed a call")
			return Answer{Missed: true}
		}
		c.remember(v.Now, "did not catch a call")
		return Answer{Again: true, Text: "say again?"}
	}
	a := Answer{}
	for _, o := range orders {
		o.Via, o.HoldShort, o.Cross = slices.Clone(o.Via), slices.Clone(o.HoldShort), slices.Clone(o.Cross)
		if r.Float64() < p {
			if w := mishear(&o, r); w != "" {
				a.Wrong = w
			}
		}
		if why := check(o); why != "" {
			if a.Wrong != "" {
				// What they think they heard makes no sense, so they ask.
				c.remember(v.Now, "queried a call")
				return Answer{Again: true, Text: "say again?", Wrong: a.Wrong}
			}
			c.remember(v.Now, "unable: "+why)
			return Answer{Unable: why, Text: "unable, " + why}
		}
		a.Orders = append(a.Orders, o)
	}
	// Crews also hear everything and do not say all of it.
	if a.Wrong == "" && r.Float64() < 1.2*p {
		if said, what := leavesOut(a.Orders, r); what != "" {
			a.said, a.Wrong, a.Left = said, what+" not read back", true
		}
	}
	for _, o := range a.Orders {
		c.follow(o, v.Now)
	}
	c.remember(v.Now, "accepted: "+order.Written.Transmission("", a.Orders)[2:])
	return a
}

// follow updates what the crew knows from an order it accepted.
func (c *Crew) follow(o order.Order, now time.Time) {
	if o.Kind == order.Information {
		c.SaidATIS = order.Spell(o.Text)
		return
	}
	switch o.Kind {
	case order.StandBy, order.ContinueApch, order.Roger:
		c.HoldUntil = now.Add(45 * time.Second)
		if o.Kind == order.ContinueApch {
			c.HoldUntil = now.Add(60 * time.Second)
		}
		if c.Asked == NeedNothing {
			return
		}
		// The request stands, and they know that they were heard.
		c.Stood, c.Number, c.Expect, c.Reminded = now, o.Sequence, time.Time{}, 0
		var n int
		if _, err := fmt.Sscanf(o.Text, "expect %d minutes", &n); err == nil && n > 0 {
			c.Expect = now.Add(time.Duration(n) * time.Minute)
		}
		return
	}
	c.Settle()
	switch o.Kind {
	case order.ClearIFR, order.ClearVFR:
		c.Cleared, c.Squawk = true, o.Squawk
	case order.ReadbackCorrect:
		c.Confirmed = true
	case order.Taxi:
		c.Runway = o.Runway
	case order.Land:
		c.Landing, c.Runway = true, o.Runway
	case order.GoAround:
		c.Landing = false
	case order.HoldShort, order.HoldPosition:
		c.HoldUntil = now.Add(2 * time.Minute)
	}
}

// leavesOut takes one item that has to be read back out of a readback.
func leavesOut(orders []order.Order, r *rand.Rand) ([]order.Order, string) {
	out := slices.Clone(orders)
	for i := range out {
		o := &out[i]
		switch o.Kind {
		case order.ClearIFR, order.ClearVFR:
			switch n := r.IntN(3); {
			case n == 0 && o.Squawk != "":
				o.Squawk = ""
				return out, "squawk " + orders[i].Squawk
			case n == 1 && o.Frequency != "":
				o.Frequency = ""
				return out, "frequency " + orders[i].Frequency
			case o.Altitude > 0:
				o.Altitude = 0
				return out, "altitude " + strconv.Itoa(orders[i].Altitude)
			}
		case order.Taxi:
			if len(o.HoldShort) > 0 {
				o.HoldShort = nil
				return out, "hold short of runway " + strings.Join(orders[i].HoldShort, ", ")
			}
			if o.Runway != "" && len(o.Via) > 0 {
				o.Runway, o.At = "", ""
				return out, "runway " + orders[i].Runway
			}
		case order.HoldShort:
			if o.Runway != "" {
				*o = order.Order{Kind: order.Roger}
				return out, "hold short of runway " + orders[i].Runway
			}
		case order.LineUp, order.Takeoff, order.Land:
			o.Runway, o.At = "", ""
			return out, "runway " + orders[i].Runway
		}
	}
	return orders, ""
}

// mishear changes one item of an order and says what, or returns "" if it has
// nothing that sounds like something else. Runway authorizations are never
// invented: a crew may miss that it was told to hold short, but it does not
// hear a clearance that nobody gave.
func mishear(o *order.Order, r *rand.Rand) string {
	swap := func(s string) string {
		if len(s) < 2 {
			return s
		}
		b := []byte(s)
		i := r.IntN(len(b) - 1)
		if b[i] == b[i+1] || b[i] == '.' || b[i+1] == '.' {
			return s
		}
		b[i], b[i+1] = b[i+1], b[i]
		return string(b)
	}
	switch o.Kind {
	case order.ClearIFR, order.ClearVFR:
		if n := swap(o.Squawk); n != o.Squawk {
			old := o.Squawk
			o.Squawk = n
			return "squawk " + n + " for " + old
		}
	case order.Contact:
		if n := swap(o.Frequency); n != o.Frequency {
			old := o.Frequency
			o.Frequency = n
			return "frequency " + n + " for " + old
		}
	case order.Taxi, order.TaxiPark:
		if len(o.HoldShort) > 0 {
			w := "hold short of runway " + strings.Join(o.HoldShort, ", ") + " not read back"
			o.HoldShort = nil
			return w
		}
		if n := len(o.Via); n > 1 && r.Float64() < 0.5 {
			w := "taxiway " + o.Via[n-1] + " not read back"
			o.Via = o.Via[:n-1]
			return w
		}
	}
	return ""
}
