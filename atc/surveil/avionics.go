// Package surveil is what controllers can know of where aircraft are. The
// simulation has the true state; sensors observe it, imperfectly and at their
// own pace, and a tracker makes tracks from the observations. Controllers, their
// displays and the warnings work from tracks. The true state is for the
// simulation itself, for reviews and for instructors.
//
// The sensors are plain models: line of sight, a rate, a chance to miss. They
// are not those of any particular radar, and nothing here says that an airport
// has a surface surveillance system that it is not known to have.
package surveil

import "time"

// Mode is what a transponder is set to.
type Mode string

const (
	NoTransponder Mode = "none" // the aircraft has none
	Off           Mode = "off"
	Standby       Mode = "standby"
	On            Mode = "on"       // answers without an altitude
	Altitude      Mode = "altitude" // answers with one
)

// ADSB is the state of the broadcast of position and identity.
type ADSB string

const (
	NoADSB     ADSB = "none"
	ADSBReady  ADSB = "ready" // broadcasts while the transponder is on
	ADSBFailed ADSB = "failed"
)

// Avionics is what an aircraft carries and how it is set. Assigned is the code
// the crew was given, and Code the one it transmits.
type Avionics struct {
	Mode     Mode      `json:"mode"`
	Code     string    `json:"code,omitempty"`
	Assigned string    `json:"assigned,omitempty"`
	ADSB     ADSB      `json:"adsb"`
	Encoder  bool      `json:"encoder"` // reports altitude if set to
	Failed   bool      `json:"failed,omitempty"`
	Ident    time.Time `json:"ident_until,omitzero"`
	// Fault says what is wrong, for reviews and instructors. Resets says
	// whether switching it off and on helps.
	Fault  string `json:"fault,omitempty"`
	Resets bool   `json:"resets,omitempty"`
}

// Transmits reports whether the transponder answers at all.
func (a *Avionics) Transmits() bool { return !a.Failed && (a.Mode == On || a.Mode == Altitude) }

// Broadcasts reports whether position and identity are sent out.
func (a *Avionics) Broadcasts() bool { return a.Transmits() && a.ADSB == ADSBReady }

// Reset switches the equipment off and on, which cures some faults.
func (a *Avionics) Reset() {
	if a.Resets {
		a.Failed, a.Fault, a.Resets, a.Encoder = false, "", false, true
		if a.ADSB == ADSBFailed {
			a.ADSB = ADSBReady
		}
	}
	if a.Mode != NoTransponder {
		a.Mode = Altitude
	}
}
