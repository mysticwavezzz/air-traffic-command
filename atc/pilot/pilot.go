// Package pilot models flight crews: what they know, when they call, how
// long they take and what they get wrong. A crew decides only from its View,
// which holds nothing that the crew could not see or hear.
package pilot

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/order"
)

// Traits stay with a crew.
type Traits struct {
	Experience float64 `json:"experience"` // 0 to 1
	Pace       float64 `json:"pace"`       // seconds before a typical answer
	TaxiKnots  float64 `json:"taxi_knots"`
	Chatty     float64 `json:"chatty"`
}

// NewTraits draws a crew's traits.
func NewTraits(r *rand.Rand) Traits {
	e := 0.3 + 0.7*r.Float64()
	return Traits{Experience: e, Pace: 1 + 2.5*(1-e)*r.Float64() + r.Float64(), TaxiKnots: 14 + 6*r.Float64(), Chatty: r.Float64()}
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
	// RunwayOccupied is set when they can see an aircraft on the runway they
	// are about to use.
	RunwayOccupied bool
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
)

// Crew is the state of one flight deck.
type Crew struct {
	ID       string `json:"id"`
	Callsign string `json:"callsign"`
	Traits   Traits `json:"traits"`

	Cleared   bool   `json:"cleared"`             // has a complete IFR clearance
	Confirmed bool   `json:"confirmed,omitempty"` // and has heard that the readback was right
	Runway    string `json:"runway,omitempty"`    // from the last taxi or landing clearance they understood
	Landing   bool   `json:"landing,omitempty"`   // cleared to land
	Winds     bool   `json:"winds,omitempty"`     // has asked for the wind
	Squawk    string `json:"squawk,omitempty"`
	ATIS      string `json:"atis,omitempty"` // the letter they listened to, as it is said, or "none"
	SaidATIS  string `json:"said_atis,omitempty"`

	Asked   Need      `json:"asked,omitempty"`
	AskedAt time.Time `json:"asked_at,omitzero"`
	Asks    int       `json:"asks,omitempty"`
	// HoldUntil is when a stand by, or an answer that is still being
	// followed, lets them call again.
	HoldUntil time.Time `json:"hold_until,omitzero"`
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
	s := c.Traits.Pace * (0.7 + 0.6*r.Float64()) * (1 + workload)
	return time.Duration(math.Min(s, 8) * float64(time.Second))
}

// Reply is how long the crew takes to answer a transmission. Every crew has its
// habit, from those who have the button down at once to those who take two
// seconds, and now and then one is caught with its hands full.
func (c *Crew) Reply(workload float64, r *rand.Rand) time.Duration {
	habit := 0.2 + 0.75*math.Max(c.Traits.Pace-1, 0)
	u := r.Float64()
	s := habit * (0.7 + 0.5*u + 1.3*math.Pow(u, 10)) * (1 + 0.5*workload)
	return time.Duration(math.Min(s, 4) * float64(time.Second))
}

// Request is a call the crew wants to make.
type Request struct {
	Need Need
	Text string // without the callsign, which goes first
}

// patience is how long a crew waits before it asks again.
func (c *Crew) patience() time.Duration {
	base := 75 + 60*(1-c.Traits.Chatty)
	return time.Duration(base*math.Min(4, float64(1+c.Asks/2))) * time.Second
}

// want returns what the crew needs in its present situation.
func (c *Crew) want(v View) Need {
	switch v.Phase {
	case "at_stand":
		switch {
		case !c.Cleared && (v.Ready || v.Copies):
			return NeedClearance
		case !v.Ready || v.Alone:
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
		c.Asked, c.Asks = NeedNothing, 0
		return nil
	}
	if busy || v.Now.Before(c.HoldUntil) {
		return nil
	}
	if n == c.Asked && v.Now.Sub(c.AskedAt) < c.patience() {
		return nil
	}
	if n != c.Asked {
		c.Asks = 0
	}
	first := c.Asks == 0
	c.Asked, c.AskedAt, c.Asks = n, v.Now, c.Asks+1
	if !first && (n == NeedTakeoff || n == NeedEstimate && c.Asks > 3) {
		return nil // everyone holding short is waiting; saying so again does not help
	}
	c.Winds = c.Winds || n == NeedWind
	text := c.phrase(n, v, first)
	c.remember(v.Now, "called: "+text)
	return &Request{n, text}
}

func (c *Crew) phrase(n Need, v View, first bool) string {
	atis := ""
	if c.ATIS == "none" {
		atis = " and we couldn't get the ATIS"
	} else if c.ATIS != "" && c.ATIS != c.SaidATIS {
		atis = " with information " + c.ATIS
	}
	if first && (n == NeedClearance || n == NeedPush || n == NeedTaxi) {
		c.SaidATIS = c.ATIS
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
		return "just checking on our " + map[Need]string{NeedClearance: "clearance", NeedPush: "push", NeedTaxi: "taxi",
			NeedParking: "taxi in", NeedReturn: "return to the gate", NeedProgress: "taxi"}[n]
	}
	switch n {
	case NeedClearance:
		return "at " + v.Parking + ", IFR clearance" + atis
	case NeedPush:
		if v.Onto != "" {
			return "at " + v.Parking + ", ready to push onto " + strings.ToLower(v.Onto) + atis
		}
		return "at " + v.Parking + ", ready to push" + atis
	case NeedReturn:
		return "we need to go back to the gate, we have " + v.Back
	case NeedTaxi:
		return "ready to taxi" + atis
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
		return "clear of runway " + v.Runway + ", taxi to parking"
	case NeedProgress:
		return "stopped for traffic"
	}
	return ""
}

func miles(d float64) string {
	n := int(d + 0.5)
	if n < 1 {
		n = 1
	}
	return []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "niner", "ten"}[min(n, 10)-1]
}

// Answer is what the crew makes of a transmission to it.
type Answer struct {
	Orders []order.Order // what the crew understood, and will do
	Text   string        // the readback, without the callsign
	Unable string        // why it will not
	Again  bool          // it did not catch the call
	Missed bool          // nor notice that it was for them
	Wrong  string        // what was misheard, for the record; the crew does not know
}

// errorRate is how often a crew mishears an item, which depends on how busy
// and how experienced it is.
func (c *Crew) errorRate(workload float64) float64 {
	return 0.004 + 0.03*(1-c.Traits.Experience)*(0.4+workload)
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
	c.Asked, c.Asks = NeedNothing, 0
	switch o.Kind {
	case order.ClearIFR:
		c.Cleared, c.Squawk = true, o.Squawk
	case order.ReadbackCorrect:
		c.Confirmed = true
	case order.Taxi:
		c.Runway = o.Runway
	case order.Land:
		c.Landing, c.Runway = true, o.Runway
	case order.GoAround:
		c.Landing = false
	case order.StandBy, order.ContinueApch:
		// The request stands, and they know they were heard.
		c.HoldUntil = now.Add(90 * time.Second)
	case order.HoldShort, order.HoldPosition:
		c.HoldUntil = now.Add(2 * time.Minute)
	}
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
	case order.ClearIFR:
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
