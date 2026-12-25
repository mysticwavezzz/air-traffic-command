package pilot

import (
	"math"
	"strings"
)

// Deck is what a flight deck looks like at one moment: what the aircraft
// does, what the crew was told, and how the crew has set it up. The aircraft
// itself is flown by the airborne simulation or the surface model; a Deck is
// read from them and never moves anything.
type Deck struct {
	Phase string `json:"phase"`

	Altitude         int    `json:"altitude_ft"`
	AssignedAltitude int    `json:"assigned_altitude_ft,omitempty"`
	Heading          int    `json:"heading"`
	AssignedHeading  int    `json:"assigned_heading,omitempty"`
	Speed            int    `json:"ias_kt"`
	AssignedSpeed    int    `json:"assigned_speed_kt,omitempty"`
	VerticalSpeed    int    `json:"vertical_speed_fpm"`
	Runway           string `json:"runway,omitempty"`
	Approach         string `json:"approach,omitempty"`
	Cleared          bool   `json:"cleared_approach,omitempty"`
	// Route is what is left of the route in the flight management computer.
	Route []string `json:"route,omitempty"`

	Lateral   string `json:"lateral_mode"`  // GROUND, RUNWAY, HDG, LNAV, LOC, HOLD
	Vertical  string `json:"vertical_mode"` // GROUND, CLIMB, ALT, DESCENT, GLIDEPATH
	Autopilot bool   `json:"autopilot"`
	Flaps     int    `json:"flaps_deg"`
	GearDown  bool   `json:"gear_down"`

	Workload  float64  `json:"workload"`
	Intention string   `json:"intention"`
	Concerns  []string `json:"concerns,omitempty"`
}

// Limits are what an aircraft can do that matters to a controller. They are
// typical figures by class, not those of an operator's manual.
type Limits struct {
	Crosswind int `json:"crosswind_kt"`
	Tailwind  int `json:"tailwind_kt"`
	Approach  int `json:"approach_kt"`
}

var turboprops = []string{"DH8", "AT4", "AT7", "SF3", "B190", "BE20", "C208", "E120", "PC12", "BE9", "SW4"}

// LimitsOf gives the limits of a type. approach is its landing speed, or zero
// if that is not known.
func LimitsOf(typ string, approach int) Limits {
	l := Limits{Crosswind: 33, Tailwind: 10, Approach: 145}
	switch {
	case hasPrefix(typ, turboprops...):
		l = Limits{Crosswind: 28, Tailwind: 10, Approach: 120}
	case hasPrefix(typ, "C15", "C17", "C18", "PA2", "SR2", "DA4", "BE3", "M20"):
		l = Limits{Crosswind: 17, Tailwind: 5, Approach: 75}
	}
	if approach > 50 {
		l.Approach = approach + 8
	}
	return l
}

func hasPrefix(s string, of ...string) bool {
	for _, p := range of {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// Configure works out how the crew has set up the aircraft from what it is
// doing, and how busy that keeps them.
func (d *Deck) Configure(arriving bool, final float64, l Limits) {
	d.Autopilot = d.Altitude > 1500 && !(arriving && final > 0 && final < 1.5)
	d.Workload = 0.3
	switch {
	case arriving && final > 0:
		d.Phase, d.Workload = "approach", 0.6
		if final < 5 {
			d.Phase, d.Workload = "final", 0.8
		}
	case arriving && d.Altitude < 11000:
		d.Phase, d.Workload = "arrival", 0.45
	case arriving:
		d.Phase = "descent"
	case d.Altitude < 3000:
		d.Phase, d.Workload = "initial climb", 0.7
	case d.Vertical == "CLIMB":
		d.Phase, d.Workload = "climb", 0.4
	default:
		d.Phase, d.Workload = "cruise", 0.2
	}
	over := float64(d.Speed) - float64(l.Approach)
	switch {
	case !arriving && d.Altitude < 1500:
		d.Flaps = 5
	case !arriving || over > 70:
		d.Flaps = 0
	case over > 45:
		d.Flaps = 5
	case over > 20:
		d.Flaps = 15
	default:
		d.Flaps = 30
	}
	d.GearDown = arriving && final > 0 && final < 6
	d.Workload += 0.1 * float64(len(d.Concerns))
	d.Workload = math.Min(1, d.Workload)
}

// Account is what a crew reports about a deviation, in its own words. It
// says what the crew believes, which the recording may or may not support.
func Account(kind string, own bool, t Traits) string {
	if !own {
		return "We flew what we read back and nobody corrected us."
	}
	busy := "We were running a checklist when the instruction came."
	if t.Experience < 0.55 {
		busy = "The first officer is new on the type and I was watching him instead of the panel."
	}
	switch kind {
	case "altitude":
		return busy + " We read back the right altitude and set another one in the window. We corrected it when we saw it."
	case "taxi":
		return busy + " We read back the route and took the wrong turn at an intersection we do not use often."
	}
	return busy + " We read it back correctly and did something else."
}
