// Package engine runs a shift: it joins the airborne simulation, the airport
// surface, the crews, the frequencies and the controllers, and records what
// happens. Everything a person or an AI controller does goes through Do, so a
// session can be reproduced from its seed and its inputs.
package engine

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/mmp/vice/atc/pilot"
)

// Air is the airborne simulation. The engine is the only one to step it.
type Air interface {
	Now() time.Time
	Step() // one second
	// SetLandings gives the simulation what decides whether an arrival at
	// the threshold may land and takes it over when it does.
	SetLandings(cleared func(callsign, runway string) bool, landed func(Landing))
	// Departures returns the departures that wait on the ground, sorted.
	Departures() []Filed
	// Targets returns every aircraft in flight, sorted by callsign.
	Targets() []Target
	Target(callsign string) (Target, bool)
	// Launch starts a takeoff roll from a position. It returns false if the
	// surface model has to do the roll because nothing else will fly it.
	Launch(callsign string, lat, lon float64) (bool, error)
	// DepartureRunways lists the runway ends departures can be flown from.
	DepartureRunways() []string
	AssignRunway(callsign, runway string) error
	GoAround(callsign string) error
	// Radar carries out a radar controller's commands and returns the
	// pilot's reply.
	Radar(callsign, commands string) (string, error)
	// Interpret turns what a radar controller said into a callsign and
	// commands for Radar. unsure is set if it has to be said again.
	Interpret(text string) (callsign, commands string, unsure bool)
	Weather() Weather
	// Calls returns what pilots have said to radar controllers since the
	// last time.
	Calls() []PilotCall
	// SetLanding says which runway ends arrivals are to use, the preferred
	// one first.
	SetLanding(runways []string)
	// Offered returns the aircraft that other facilities hand to the radar
	// position, sorted. Accept takes one, and HandOff offers one to the
	// facility it goes to next, which it names.
	Offered() []string
	Accept(callsign string) error
	HandOff(callsign string) (to string, err error)
	// Assist works the radar for one tick, as an AI controller. mine says
	// which aircraft are that controller's; nil means all.
	Assist(mine func(callsign string) bool) []string
	// Around returns what other facilities did with the traffic since the
	// last time: whom the center holds, lets go or has come later.
	Around() []string
	// SetHearing gives what a crew understands of what the AI radar
	// controller says to it. Correct has that controller say something
	// again, because the crew does something else.
	SetHearing(hears func(callsign, commands string) string)
	Correct(callsign, commands string)
	// Leaving says whether an aircraft has been offered to the next facility.
	Leaving(callsign string) bool
	// Alternates lists airports that an arrival could go to instead, the
	// nearest first, and Divert sends it to one.
	Alternates(callsign string) []Alternate
	Divert(callsign, airport string) error
	// Deck is what a flight deck looks like, Limits what a type can do and
	// Storms the weather that crews go around.
	Deck(callsign string) (pilot.Deck, bool)
	Limits(typ string) pilot.Limits
	Storms() []Storm
	// Check says whether radar commands would keep an aircraft clear of the
	// others, Deviate turns it around weather, and Prioritize has the AI
	// controller land it first.
	Check(callsign, commands string) bool
	Deviate(callsign string, heading int) (string, error)
	Prioritize(callsign string)
	// Space asks for at least so many miles between arrivals.
	Space(miles float64)
	// Suggest says what the AI controller would do next, or nil. It changes
	// nothing.
	Suggest(mine func(callsign string) bool) *Hint
}

// Alternate is an airport to divert to.
type Alternate struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Miles float64 `json:"miles"`
}

// Storm is a thunderstorm cell. Synthetic says that its place is made up.
type Storm struct {
	ID        string  `json:"id"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	Radius    float64 `json:"radius_nm"`
	Synthetic bool    `json:"synthetic,omitempty"`
}

// Hint is a suggestion for the radar position: something to say, or a
// handoff to the next facility.
type Hint struct {
	Callsign string
	Commands string
	Text     string
	HandOff  bool
}

// Landing is an arrival crossing the threshold.
type Landing struct {
	Callsign, Type, CWT, Origin, Runway string
	SpeedKnots                          float64
}

// Filed is a departure's flight plan.
type Filed struct {
	Callsign, Type, CWT, Dest, Runway, Procedure, Exit, Route, Squawk, Telephony string
	DestNames                                                                    []string // what the destination may be called
	Altitude, Cruise                                                             int
	SRS                                                                          int
	Ready                                                                        time.Time
	Clear                                                                        time.Time // the crew asks for its clearance, or zero for when it is ready

	// These are empty for what is usual: IFR, and fully equipped.
	Rules, Equip, Remarks string
	Pattern               bool
}

// Target is an aircraft in flight.
type Target struct {
	Callsign  string  `json:"callsign"`
	Type      string  `json:"type"`
	CWT       string  `json:"cwt,omitempty"`
	Telephony string  `json:"telephony,omitempty"`
	Origin    string  `json:"origin,omitempty"`
	Dest      string  `json:"dest,omitempty"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	Altitude  float64 `json:"altitude_ft"`
	Speed     float64 `json:"ground_speed_kt"`
	Heading   float64 `json:"heading_magnetic"`
	Airborne  bool    `json:"airborne"`
	SRS       int     `json:"srs,omitempty"`
	// Arriving is set for an aircraft on final to the facility's runway
	// Runway, Final miles from the threshold.
	Arriving bool    `json:"arriving,omitempty"`
	OnTower  bool    `json:"on_tower,omitempty"`
	Runway   string  `json:"runway,omitempty"`
	Final    float64 `json:"final_nm,omitempty"`
	Owner    string  `json:"owner,omitempty"` // the radar position that has it
	Ours     bool    `json:"ours,omitempty"`  // which is one of the facility's
	VFR      bool    `json:"vfr,omitempty"`
	Code     string  `json:"code,omitempty"` // that its flight plan has
}

type Weather struct {
	METAR      string  `json:"metar"`
	WindDir    int     `json:"wind_dir_true"`
	WindKnots  int     `json:"wind_kt"`
	Gust       int     `json:"gust_kt,omitempty"`
	Visibility float64 `json:"visibility_sm,omitempty"`
	CeilingFt  int     `json:"ceiling_ft,omitempty"`
	Altimeter  float64 `json:"altimeter_in,omitempty"`
	// Celsius, if they were reported.
	Temperature *int      `json:"temperature_c,omitempty"`
	Dewpoint    *int      `json:"dewpoint_c,omitempty"`
	Observed    time.Time `json:"observed,omitzero"`
	Fallback    bool      `json:"fallback,omitempty"` // no weather data; calm and clear is assumed
}

// Spoken gives the wind as the tower says it, in magnetic degrees.
func (w Weather) Spoken(magVarWest float64) string {
	if w.WindKnots < 3 {
		return "calm"
	}
	d := int(math.Round((float64(w.WindDir)+magVarWest)/10)) * 10 % 360
	if d == 0 {
		d = 360
	}
	s := fmt.Sprintf("%03d at %d", d, w.WindKnots)
	if w.Gust > 0 {
		s += fmt.Sprintf(" gust %d", w.Gust)
	}
	return s
}

type PilotCall struct {
	Callsign, Text, Position string
}

// Synthetic is a stand-in for the airborne simulation, for fictional airports
// and tests. Arrivals fly straight in at a steady speed and departures climb
// straight out; it models nothing else.
type Synthetic struct {
	now     time.Time
	rng     *rand.Rand
	runway  string
	next    time.Time
	n       int
	wait    []Filed
	fly     []Target
	cleared func(string, string) bool
	landed  func(Landing)
	calls   []PilotCall
	space   float64  // miles between arrivals that the tower asked for
	stacked []string // arrivals that wait for that

	Lands    string        // where arrivals land, if not on the runway for departures
	Wx       *Weather      // instead of a calm, clear day
	Interval time.Duration // between new flights; zero for none
	Max      int
}

// NewSynthetic returns an empty airspace for arrivals to one runway end.
func NewSynthetic(start time.Time, seed uint64, runway string) *Synthetic {
	return &Synthetic{now: start, rng: rand.New(rand.NewPCG(seed, 7)), runway: runway, next: start}
}

func (s *Synthetic) Now() time.Time { return s.now }

func (s *Synthetic) SetLandings(c func(string, string) bool, l func(Landing)) {
	s.cleared, s.landed = c, l
}

// AddDeparture files a departure.
func (s *Synthetic) AddDeparture(callsign string, ready time.Duration) {
	s.wait = append(s.wait, Filed{Callsign: callsign, Type: "A320", CWT: "F", Dest: "KZZZ", DestNames: []string{"zebra"}, Runway: s.runway, Telephony: "sim",
		Route: "DCT", Squawk: fmt.Sprintf("4%03o", s.rng.IntN(0o777)), Altitude: 5000, Cruise: 30000, SRS: 3, Ready: s.now.Add(ready)})
}

// AddArrival puts an arrival on final.
func (s *Synthetic) AddArrival(callsign string, miles float64) {
	s.fly = append(s.fly, Target{Callsign: callsign, Type: "B738", CWT: "F", Telephony: "sim", Origin: "KYYY", Altitude: 300 * miles,
		Speed: 140, Airborne: true, SRS: 3, Arriving: true, OnTower: true, Runway: cmp.Or(s.Lands, s.runway), Final: miles})
}

func (s *Synthetic) Step() {
	s.now = s.now.Add(time.Second)
	if s.Interval > 0 && s.n < s.Max && !s.now.Before(s.next) {
		s.n++
		if c := fmt.Sprintf("SIM%d", 200+s.n); s.n%2 == 0 {
			s.stacked = append(s.stacked, c)
		} else {
			s.AddDeparture(c, time.Minute)
		}
		s.next = s.now.Add(time.Duration(float64(s.Interval) * (0.6 + 0.8*s.rng.Float64())))
	}
	if len(s.stacked) > 0 && !slices.ContainsFunc(s.fly, func(t Target) bool { return t.Arriving && t.Final > 10-max(4, s.space) }) {
		s.AddArrival(s.stacked[0], 10)
		s.stacked = s.stacked[1:]
	}
	keep := s.fly[:0:0]
	for _, t := range s.fly {
		if t.Arriving {
			t.Final -= t.Speed / 3600
			t.Altitude = 300 * t.Final
			if t.Final <= 0 {
				if s.cleared != nil && s.cleared(t.Callsign, t.Runway) {
					s.landed(Landing{t.Callsign, t.Type, t.CWT, t.Origin, t.Runway, t.Speed})
					continue
				}
				t.Final, t.Altitude = 9, 2700
			}
		}
		keep = append(keep, t)
	}
	s.fly = keep
}

func (s *Synthetic) Departures() []Filed { return s.wait }
func (s *Synthetic) Targets() []Target   { return s.fly }

func (s *Synthetic) Target(callsign string) (Target, bool) {
	for _, t := range s.fly {
		if t.Callsign == callsign {
			return t, true
		}
	}
	return Target{}, false
}

func (s *Synthetic) Launch(callsign string, _, _ float64) (bool, error) {
	for i, f := range s.wait {
		if f.Callsign == callsign {
			s.wait = append(s.wait[:i:i], s.wait[i+1:]...)
			return false, nil
		}
	}
	return false, fmt.Errorf("%s is not waiting to depart", callsign)
}

func (s *Synthetic) DepartureRunways() []string { return []string{s.runway} }

func (s *Synthetic) AssignRunway(callsign, runway string) error {
	if runway != s.runway {
		return fmt.Errorf("no departures from runway %s", runway)
	}
	return nil
}

func (s *Synthetic) GoAround(callsign string) error {
	for i := range s.fly {
		if s.fly[i].Callsign == callsign {
			s.fly[i].Final, s.fly[i].Altitude = 9, 2700
			return nil
		}
	}
	return fmt.Errorf("%s is not on final", callsign)
}

func (s *Synthetic) Radar(string, string) (string, error)    { return "", errNoRadar }
func (s *Synthetic) Interpret(string) (string, string, bool) { return "", "", true }
func (s *Synthetic) Weather() Weather {
	if s.Wx != nil {
		return *s.Wx
	}
	return Weather{METAR: "SIMULATED CALM", Visibility: 10, Fallback: true}
}
func (s *Synthetic) Calls() []PilotCall                { c := s.calls; s.calls = nil; return c }
func (s *Synthetic) Assist(func(string) bool) []string { return nil }

func (s *Synthetic) Around() []string                { return nil }
func (s *Synthetic) SetLanding([]string)             {}
func (s *Synthetic) Suggest(func(string) bool) *Hint { return nil }
func (s *Synthetic) Offered() []string               { return nil }
func (s *Synthetic) Accept(string) error             { return errNoRadar }
func (s *Synthetic) HandOff(string) (string, error)  { return "", errNoRadar }

func (s *Synthetic) Deck(callsign string) (pilot.Deck, bool) {
	t, ok := s.Target(callsign)
	if !ok {
		return pilot.Deck{}, false
	}
	return pilot.Deck{Altitude: int(t.Altitude), Heading: int(t.Heading), Speed: int(t.Speed), Runway: t.Runway, Cleared: t.Arriving,
		Lateral: "LOC", Vertical: "GLIDEPATH"}, true
}
func (s *Synthetic) Limits(typ string) pilot.Limits         { return pilot.LimitsOf(typ, 0) }
func (s *Synthetic) Storms() []Storm                        { return nil }
func (s *Synthetic) Check(string, string) bool              { return true }
func (s *Synthetic) Deviate(string, int) (string, error)    { return "", errNoRadar }
func (s *Synthetic) Prioritize(string)                      {}
func (s *Synthetic) Space(miles float64)                    { s.space = miles }
func (s *Synthetic) SetHearing(func(string, string) string) {}
func (s *Synthetic) Correct(string, string)                 {}
func (s *Synthetic) Leaving(string) bool                    { return false }
func (s *Synthetic) Alternates(string) []Alternate          { return nil }
func (s *Synthetic) Divert(string, string) error            { return errNoRadar }

var errNoRadar = errors.New("no radar here")
