package viceair

import (
	"fmt"
	"slices"
	"strings"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/sim"
	"github.com/mmp/vice/util"
)

// Route is a flight that the scenarios can fly to or from the airport.
type Route struct {
	Airline string   `json:"airline"` // ICAO code
	Other   string   `json:"other"`   // the airport at the other end
	Types   []string `json:"types"`   // what the airline flies on it
	Exit    string   `json:"exit,omitempty"`
	Flow    string   `json:"flow,omitempty"`
	// Within is how long an arrival takes from where it enters until it
	// lands, more or less.
	Within time.Duration `json:"within,omitempty"`

	index int
}

// Catalog lists what can be flown. A route that the scenario makes more
// common is listed more than once.
type Catalog struct {
	Airport    string
	Departures []Route
	Arrivals   []Route
}

// Flight is a flight to be flown.
type Flight struct {
	Callsign string
	Type     string
	Route    Route
	// At is when a departure is filed, and when an arrival enters.
	At time.Time
}

type Traffic struct {
	Departures, Arrivals []Flight
}

func (a *Air) catalog() *Catalog {
	c := &Catalog{Airport: string(a.airport)}
	types := func(al av.AirlineSpecifier) []string {
		var ts []string
		for _, f := range al.Aircraft(db.Lookups{}) {
			if _, ok := db.DB.AircraftPerformance[f.ICAO]; ok {
				ts = append(ts, f.ICAO)
			}
		}
		return ts
	}
	runways := a.Sim.SurfaceDepartureRunways(a.airport)
	// It has to have a way out from one of the runways in use at least. Many
	// scenarios share the exits out between two of them, and some have an exit
	// for each runway ("BLZZR.J.33L"): the same fix by another way.
	flown := func(d av.Departure) bool {
		return len(runways) == 0 || slices.ContainsFunc(runways, func(r av.RunwayID) bool { _, ok := a.ap.DepartureRoutes[r][d.Exit]; return ok })
	}
	// Some routes are for jets or for propellers only, and a type may have no way
	// out at all from the runways in use.
	rates, can := a.Sim.State.LaunchConfig.DepartureRates[a.airport], map[string]bool{}
	leaving := func(ts []string, exit string) []string {
		var out []string
		for _, t := range ts {
			k := exit + ">" + t
			if _, ok := can[k]; !ok {
				r, _ := leaves(a.ap, rates, exit, t)
				can[k] = r != ""
			}
			if can[k] {
				out = append(out, t)
			}
		}
		return out
	}
	own := a.ap.Departures
	if a.real != nil {
		own = own[:a.own] // without those that flown has added
	}
	for i, d := range own {
		if !flown(d) {
			continue
		}
		for _, al := range d.Airlines {
			if ts := leaving(types(al.AirlineSpecifier), string(d.Exit)); len(ts) > 0 && al.ICAO != "" {
				c.Departures = append(c.Departures, Route{Airline: al.ICAO, Other: string(d.Destination), Types: ts, Exit: string(d.Exit), index: i})
			}
		}
	}
	// In some every rate is zero until somebody sets it: then all that the
	// scenario lists for the airport is flown.
	unset := true
	for _, rates := range a.Sim.State.LaunchConfig.InboundFlowRates {
		unset = unset && rates[a.cfg.Airport] <= 0
	}
	for _, group := range util.SortedMapKeys(a.Sim.State.LaunchConfig.InboundFlowRates) {
		if _, ok := a.Sim.State.LaunchConfig.InboundFlowRates[group][a.cfg.Airport]; unset && !ok {
			continue
		}
		if !unset && a.Sim.State.LaunchConfig.InboundFlowRates[group][a.cfg.Airport] <= 0 {
			continue
		}
		for i, arr := range a.Sim.State.InboundFlows[group].Arrivals {
			for _, al := range arr.Airlines[a.airport] {
				if ts := types(al.AirlineSpecifier); len(ts) > 0 && al.ICAO != "" {
					c.Arrivals = append(c.Arrivals, Route{Airline: al.ICAO, Other: string(al.Airport), Types: ts, Flow: group,
						Within: 25 * time.Minute, index: i})
				}
			}
		}
	}
	a.flown(c)
	return c
}

// leaves picks the runway for a departure and the category it counts in. Where
// the scenario shares the departures out by direction, each goes from the
// runway that has its own, and otherwise from the first that has its route.
func leaves[R ~map[string]V, V any](ap *av.Airport, rates map[av.RunwayID]R, exit, typ string) (runway av.RunwayID, category string) {
	own := ap.ExitCategory(av.ExitID(exit))
	has := false // whether runway has the route, or only some other way out
	for _, r := range util.SortedMapKeys(rates) {
		routes := av.ExitRoutesForAircraft(db.Lookups{}, ap.DepartureRoutes[r], typ)
		_, ok := routes[av.ExitID(exit)]
		if !ok && (has || len(routes) == 0 || strings.Count(exit, ".") >= 2) {
			continue
		}
		if _, mine := rates[r][own]; ok && mine && own != "" {
			return r, own
		}
		if runway == "" || ok && !has {
			runway, category, has = r, util.SortedMapKeys(rates[r])[0], ok
		}
	}
	return runway, category
}

// schedule turns traffic into VICE's schedule entries.
func (a *Air) schedule(t Traffic) (sim.FlightSchedule, error) {
	var fs sim.FlightSchedule
	flight := func(f Flight, from, to av.ICAOAirportCode) (sim.ScheduledFlight, error) {
		if _, ok := db.DB.AircraftPerformance[f.Type]; !ok {
			return sim.ScheduledFlight{}, fmt.Errorf("%s: unknown aircraft type %q", f.Callsign, f.Type)
		}
		return sim.ScheduledFlight{Callsign: strings.ToUpper(f.Callsign), AircraftType: f.Type, DepartureAirport: from, ArrivalAirport: to,
			Source: sim.TrafficSourceScenario, SpawnTime: sim.NewSimTime(f.At), Airline: av.AirlineSpecifier{ICAO: f.Route.Airline}}, nil
	}
	rates := a.Sim.State.LaunchConfig.DepartureRates[a.airport]
	for _, f := range t.Departures {
		sf, err := flight(f, a.airport, av.ICAOAirportCode(f.Route.Other))
		if err != nil {
			return fs, err
		}
		d := sim.ScheduledDeparture{ScheduledFlight: sf, DepartureIndex: f.Route.index}
		d.Runway, d.Category = leaves(a.ap, rates, f.Route.Exit, f.Type)
		if d.Runway == "" {
			return fs, fmt.Errorf("%s: no runway to depart from", f.Callsign)
		}
		fs.Departures = append(fs.Departures, d)
	}
	// The center feeds each flow with room between the aircraft.
	in := slices.Clone(t.Arrivals)
	slices.SortStableFunc(in, func(a, b Flight) int { return a.At.Compare(b.At) })
	for i := range in {
		from := a.entry(in[i].Route)
		if last := a.fed[from]; !last.IsZero() && in[i].At.Before(last.Add(feed)) && in[i].At.After(last.Add(-feed)) {
			in[i].At = last.Add(feed)
		}
		a.fed[from] = in[i].At
	}
	for _, f := range in {
		sf, err := flight(f, av.ICAOAirportCode(f.Route.Other), a.airport)
		if err != nil {
			return fs, err
		}
		fs.Arrivals = append(fs.Arrivals, sim.ScheduledArrival{ScheduledFlight: sf, Group: f.Route.Flow, Index: f.Route.index})
	}
	return fs, nil
}

// Add puts more flights on the schedule while the airspace runs.
func (a *Air) Add(t Traffic) error {
	fs, err := a.schedule(t)
	if err == nil {
		a.Sim.AddScheduled(fs.Departures, fs.Arrivals)
	}
	return err
}

// Catalog lists the flights the airspace can fly.
func (a *Air) Catalog() *Catalog { return a.catalog() }

// entry is where a flow comes in, more or less: flows that come in at the same
// place share the room there.
func (a *Air) entry(r Route) string {
	arr := a.Sim.State.InboundFlows[r.Flow].Arrivals
	if r.index < len(arr) {
		for _, wps := range arr[r.index].RoutesAndRunwayTransitions() {
			if len(wps) > 0 {
				p := wps[0].Location
				return fmt.Sprintf("%.0f/%.0f", p[0]*3, p[1]*3)
			}
		}
	}
	return r.Flow
}

// feed is the least time between two arrivals of a flow as they come in: ten
// miles in trail at 300 knots or so, and never less than five.
const feed = 100 * time.Second
