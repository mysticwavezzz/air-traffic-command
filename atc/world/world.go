// Package world is the simulated country around the facility: airlines whose
// aircraft and crews fly from place to place, the weather and other trouble
// that delays them, the people who work the facility, and the bulletin that
// tells about it.
//
// It advances in steps of five minutes. What happens in a step depends only
// on the state before it and on the seed, not on how the steps were grouped,
// so a world that was left alone and caught up is the same as one that ran.
package world

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
)

// Tick is how long a step is.
const Tick = 5 * time.Minute

// Version is of the format a world is saved in.
const Version = 1

// Airport is a place in the network.
type Airport struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

// Link is what an airline flies between the home airport and another.
type Link struct {
	Airline string   `json:"airline"`
	Other   string   `json:"other"`
	Types   []string `json:"types"`
	Weight  int      `json:"weight"`
}

// Network is the fixed part of a world.
type Network struct {
	Home     string             `json:"home"`
	Airports map[string]Airport `json:"airports"`
	In       []Link             `json:"in"`  // to the home airport
	Out      []Link             `json:"out"` // from it
	// Daily is how many departures the home airport has on an ordinary day.
	Daily int `json:"daily"`
	// Traffic says what the schedule rests on, if it is not only made up.
	Traffic string `json:"traffic,omitempty"`
	// These are from records of flights: how many leave the home airport in
	// each local hour, which share arrives 15 minutes late or is cancelled,
	// and the median taxi times there in minutes.
	Hours     []int   `json:"hours,omitempty"`
	Late      float64 `json:"late,omitempty"`
	Cancelled float64 `json:"cancelled,omitempty"`
	TaxiOut   float64 `json:"taxi_out,omitempty"`
	TaxiIn    float64 `json:"taxi_in,omitempty"`
	// Observed gives the trouble that recorded weather makes at an airport,
	// from 0 for none to 3 for closed. ok is false where nothing is
	// recorded, and the world makes up the weather instead.
	Observed func(airport string, at time.Time) (severity int, text string, ok bool) `json:"-"`
}

// Status is how far a leg has got.
type Status string

const (
	Scheduled Status = "scheduled"
	Out       Status = "out" // off the gate
	Off       Status = "off" // in the air
	On        Status = "on"  // landed
	In        Status = "in"  // at the gate
	Cancelled Status = "cancelled"
)

// Leg is one flight of the schedule. The times that start with Est are what
// is expected until they have happened, and what happened after.
type Leg struct {
	ID       string    `json:"id"`
	Callsign string    `json:"callsign"`
	Airline  string    `json:"airline"`
	Tail     string    `json:"tail"`
	Crew     string    `json:"crew"`
	From     string    `json:"from"`
	To       string    `json:"to"`
	Status   Status    `json:"status"`
	SchedOut time.Time `json:"sched_out"`
	SchedIn  time.Time `json:"sched_in"`
	EstOut   time.Time `json:"est_out"`
	EstOff   time.Time `json:"est_off"`
	EstOn    time.Time `json:"est_on"`
	EstIn    time.Time `json:"est_in"`
	// Why is the event behind the present delay.
	Why uint64 `json:"why,omitempty"`
	// Live legs are flown by a session, which reports what happens to them.
	Live bool `json:"live,omitempty"`
	// Slot is when it may take off, if there is a program for where it goes.
	Slot time.Time `json:"slot,omitzero"`

	Held      bool          `json:"held,omitempty"`     // it has had its share of a ground delay
	Told      time.Duration `json:"told,omitempty"`     // the delay that was last announced
	Extra     bool          `json:"extra,omitempty"`    // added to bring an aircraft back
	Diverted  string        `json:"diverted,omitempty"` // where it was to go
	Alternate string        `json:"alternate,omitempty"`

	// What really happened, by the definitions of the on-time records: out is
	// when the brakes come off, in when they are set.
	ActOut time.Time `json:"act_out,omitzero"`
	ActOff time.Time `json:"act_off,omitzero"`
	ActOn  time.Time `json:"act_on,omitzero"`
	ActIn  time.Time `json:"act_in,omitzero"`

	Checked  bool          `json:"checked,omitempty"` // Snag and Early are drawn
	Snag     *Snag         `json:"snag,omitempty"`
	Early    time.Duration `json:"early,omitempty"`
	ReadyAt  time.Time     `json:"ready_at,omitzero"`
	Attempts int           `json:"attempts,omitempty"` // to get away, if a session flew it
}

// Delay is how late a leg is expected to arrive.
func (l *Leg) Delay() time.Duration { return l.EstIn.Sub(l.SchedIn) }

func (l *Leg) done() bool { return l.Status == In || l.Status == Cancelled }

// Aircraft is one airframe.
type Aircraft struct {
	Tail    string   `json:"tail"`
	Airline string   `json:"airline"`
	Type    string   `json:"type"`
	At      string   `json:"at"` // where it is, or goes next
	Legs    []string `json:"legs,omitempty"`
	Home    bool     `json:"home,omitempty"` // it comes through the home airport
	Planned int      `json:"planned,omitempty"`
}

// Crew flies legs. How long it may is an abstraction of duty rules, not the
// rules themselves.
type Crew struct {
	ID      string    `json:"id"`
	Airline string    `json:"airline"`
	At      string    `json:"at"`
	Free    time.Time `json:"free"` // rested
	Start   time.Time `json:"start,omitzero"`
	Legs    []string  `json:"legs,omitempty"`
	// Visits is how often it has flown to or from the home airport while
	// somebody worked there.
	Visits int `json:"visits,omitempty"`
}

const (
	maxDuty   = 14 * time.Hour
	planDuty  = 11 * time.Hour
	planLegs  = 5
	rest      = 10 * time.Hour
	taxiOut   = 14 * time.Minute
	taxiIn    = 7 * time.Minute
	reporting = 45 * time.Minute // before the first leg
)

// World is the whole state. It is saved as JSON.
type World struct {
	Version   int       `json:"version"`
	ID        string    `json:"id"`
	Seed      uint64    `json:"seed"`
	Now       time.Time `json:"now"`
	Started   time.Time `json:"started"`
	Net       Network   `json:"network"`
	Aircraft  map[string]*Aircraft
	Crews     map[string]*Crew
	Legs      map[string]*Leg
	Troubles  []*Trouble `json:"troubles,omitempty"`
	Programs  []*Program `json:"programs,omitempty"`
	People    []*Person  `json:"people,omitempty"`
	Projects  []*Project `json:"projects,omitempty"`
	Yesterday float64    `json:"yesterday,omitempty"` // share that was on time in the last daily summary
	Told      []told     `json:"told,omitempty"`      // what has been in the bulletin of late
	Bulletin  []*Item    `json:"bulletin,omitempty"`
	Days      []Day      `json:"days,omitempty"`
	Next      int        `json:"next"` // number of the next leg
	Log       *event.Log `json:"-"`
	Head      uint64     `json:"head"`   // of the log
	Digest    string     `json:"digest"` // of the log
	Quiet     bool       `json:"quiet,omitempty"`
	Positions []string   `json:"positions,omitempty"` // of the facility, to be staffed
	Farewells []string   `json:"farewells,omitempty"` // friends of the player who left and have not said goodbye yet
	carrier   map[string][]*Crew
	numbers   map[string]bool
}

// Config is what a new world is made from.
type Config struct {
	ID        string
	Seed      uint64
	Start     time.Time
	Net       Network
	Positions []string // kinds of position at the facility
	Taxiways  []string // that may be worked on
	// Quiet worlds have no trouble, for tests and practice.
	Quiet bool
}

// New makes a world and plans its first day.
func New(c Config) (*World, error) {
	if c.Net.Home == "" || len(c.Net.In) == 0 || len(c.Net.Out) == 0 {
		return nil, fmt.Errorf("the network has nothing to fly")
	}
	for _, l := range slices.Concat(c.Net.In, c.Net.Out) {
		if _, ok := c.Net.Airports[l.Other]; !ok || len(l.Types) == 0 {
			return nil, fmt.Errorf("link of %s to %s: unknown airport or no aircraft", l.Airline, l.Other)
		}
	}
	if _, ok := c.Net.Airports[c.Net.Home]; !ok {
		return nil, fmt.Errorf("unknown home airport %s", c.Net.Home)
	}
	if c.Net.Daily <= 0 {
		c.Net.Daily = 100
	}
	start := c.Start.UTC().Truncate(Tick)
	w := &World{Version: Version, ID: c.ID, Seed: c.Seed, Now: start, Started: start, Net: c.Net, Quiet: c.Quiet, Positions: c.Positions,
		Aircraft: map[string]*Aircraft{}, Crews: map[string]*Crew{}, Legs: map[string]*Leg{}, Next: 1, Log: event.NewLog()}
	w.log("world.created", "", map[string]string{"seed": fmt.Sprint(c.Seed)})
	w.fleet()
	w.hire()
	w.projects(c.Taxiways)
	// Begin just before the day does, so that it starts like any other.
	w.Now = dayStart(start).Add(-Tick)
	for w.Now.Before(start) || len(w.Days) == 0 {
		w.step()
	}
	return w, nil
}

// Resume connects a world that was read from a file to its log and network.
func (w *World) Resume(observed func(string, time.Time) (int, string, bool)) error {
	if w.Version != Version {
		return fmt.Errorf("the world was saved in version %d, this program reads version %d", w.Version, Version)
	}
	l, err := event.Resume(w.Head, w.Digest)
	if err != nil {
		return err
	}
	w.Log, w.Net.Observed, w.carrier = l, observed, nil
	return w.Check()
}

// Advance runs the world up to a time.
func (w *World) Advance(to time.Time) {
	for !w.Now.Add(Tick).After(to) {
		w.step()
	}
}

func (w *World) step() {
	w.Now = w.Now.Add(Tick)
	if w.Now.Equal(dayStart(w.Now)) {
		w.day()
	}
	w.trouble()
	w.flow()
	for _, tail := range sorted(w.Aircraft) {
		w.fly(w.Aircraft[tail])
	}
	w.settle()
	if w.Now.Minute() == 0 {
		w.hourly()
		w.airlines()
	}
}

// settle carries every change of plan through to the legs that follow, on the
// same aircraft or with the same crew.
func (w *World) settle() {
	tails := sorted(w.Aircraft)
	for changed, n := true, 0; changed && n < 10; n++ {
		changed = false
		for _, tail := range tails {
			a := w.Aircraft[tail]
			for i, id := range a.Legs {
				if l := w.Legs[id]; l.Status == Scheduled && !l.Live {
					was := l.EstOut
					w.expect(a, i)
					changed = changed || !l.EstOut.Equal(was)
				}
			}
		}
	}
}

// dayStart is when the day that t belongs to began: at 08:00 UTC, when
// little is flying anywhere in the country.
func dayStart(t time.Time) time.Time {
	d := t.UTC().Add(-8 * time.Hour).Truncate(24 * time.Hour)
	return d.Add(8 * time.Hour)
}

// log appends to the world's log.
func (w *World) log(typ, entity string, data map[string]string, causes ...uint64) event.Event {
	causes = slices.DeleteFunc(causes, func(c uint64) bool { return c == 0 })
	e := w.Log.Append(event.Event{Time: w.Now, Type: typ, Source: event.SourceWorld, Entity: entity, Data: data, Causes: causes})
	w.Head, w.Digest = w.Log.Next(), w.Log.Digest()
	return e
}

// rand returns random numbers for one purpose, the same ones each time.
func (w *World) rand(purpose ...any) *rand.Rand {
	h := sha256.New()
	fmt.Fprintln(h, append([]any{w.Seed}, purpose...)...)
	s := h.Sum(nil)
	return rand.New(rand.NewPCG(binary.LittleEndian.Uint64(s), binary.LittleEndian.Uint64(s[8:])))
}

// miles is the great circle distance between two airports.
func (w *World) miles(a, b string) float64 {
	p, q := w.Net.Airports[a], w.Net.Airports[b]
	return miles(p.Lat, p.Lon, q.Lat, q.Lon)
}

func miles(lat1, lon1, lat2, lon2 float64) float64 {
	const r = math.Pi / 180
	s := math.Pow(math.Sin((lat2-lat1)*r/2), 2) + math.Cos(lat1*r)*math.Cos(lat2*r)*math.Pow(math.Sin((lon2-lon1)*r/2), 2)
	return 2 * 3440.065 * math.Asin(math.Min(1, math.Sqrt(s)))
}

// air is how long the flight between two airports takes.
func (w *World) air(a, b string) time.Duration {
	d := w.miles(a, b)
	return (time.Duration(18+d/7.2) * time.Minute).Round(time.Minute) // 430 knots, and slower at both ends
}

func (w *World) block(a, b string) time.Duration {
	return w.taxi(a, true) + w.air(a, b) + w.taxi(b, false)
}

// taxi is how long it takes at an airport from the gate to the runway, or
// back.
func (w *World) taxi(airport string, out bool) time.Duration {
	d, seen := taxiIn, w.Net.TaxiIn
	if out {
		d, seen = taxiOut, w.Net.TaxiOut
	}
	if airport == w.Net.Home && seen >= 2 && seen <= 40 {
		d = time.Duration(seen * float64(time.Minute)).Round(time.Minute)
	}
	return d
}

func sorted[T any](m map[string]T) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// Check looks for what may never be: an aircraft or a crew in two places.
func (w *World) Check() error {
	for _, tail := range sorted(w.Aircraft) {
		a := w.Aircraft[tail]
		if err := w.chain("aircraft "+tail, a.Legs, a.Type); err != nil {
			return err
		}
	}
	for _, id := range sorted(w.Crews) {
		if err := w.chain("crew "+id, w.Crews[id].Legs, ""); err != nil {
			return err
		}
	}
	return nil
}

func (w *World) chain(who string, legs []string, _ string) error {
	var last *Leg
	for _, id := range legs {
		l := w.Legs[id]
		if l == nil {
			return fmt.Errorf("%s has an unknown leg %s", who, id)
		}
		if l.Status == Cancelled {
			continue
		}
		if last != nil {
			if l.EstOut.Before(last.EstIn) {
				return fmt.Errorf("%s is on %s (%s) until %s and on %s (%s) from %s", who, last.Callsign, last.Status, last.EstIn.Format(time.RFC3339), l.Callsign, l.Status, l.EstOut.Format(time.RFC3339))
			}
			if l.From != last.To && strings.HasPrefix(who, "aircraft") {
				return fmt.Errorf("%s arrives at %s but leaves from %s", who, last.To, l.From)
			}
		}
		last = l
	}
	return nil
}
