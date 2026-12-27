package viceair

import (
	"fmt"
	"slices"
	"time"

	"github.com/mmp/vice/atc/facility"
	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/sim"
	"github.com/mmp/vice/traffic"
	"github.com/mmp/vice/util"
)

// flown lists who really flies where, for the departures or the arrivals that
// the scenario has routes for but no airlines. VICE's own rules find the exit or
// the flow for each; what fits none of them is left out.
func (a *Air) flown(c *Catalog) {
	if a.real == nil {
		a.real, a.own = map[bool][]Route{}, len(a.ap.Departures)
		for _, in := range []bool{false, true} {
			if in && len(c.Arrivals) > 0 || !in && len(c.Departures) > 0 {
				continue
			}
			for _, f := range a.cfg.Flown {
				if f.In != in || len(f.Types) == 0 {
					continue
				}
				r := Route{Airline: f.Airline, Other: f.Other}
				p := sim.SurfacePair{Airline: f.Airline, Other: av.ICAOAirportCode(f.Other), Types: f.Types}
				if in {
					var ok bool
					if r.Flow, r.index, ok = a.Sim.SurfaceArrival(a.airport, p); !ok {
						continue
					}
					r.Within = 25 * time.Minute
				} else {
					exit, i, ok := a.Sim.SurfaceDeparture(a.airport, p)
					if !ok {
						continue
					}
					r.Exit, r.index = string(exit), i
				}
				if r.Types = f.Types; !in {
					r.Types = slices.DeleteFunc(slices.Clone(f.Types), func(t string) bool {
						way, _ := leaves(a.Sim.State.Airports[a.airport], a.Sim.State.LaunchConfig.DepartureRates[a.airport], r.Exit, t)
						return way == ""
					})
					if len(r.Types) == 0 {
						continue
					}
				}
				for range min(max(f.Daily, 1), 12) {
					a.real[in] = append(a.real[in], r)
				}
			}
		}
		a.ap = a.Sim.State.Airports[a.airport] // it has the departures now
	}
	c.Departures, c.Arrivals = append(c.Departures, a.real[false]...), append(c.Arrivals, a.real[true]...)
}

// Recorded reads who flies to and from an airport out of VICE's records of real
// flights, over some days of the newest that there are.
func Recorded(airport string) ([]facility.Flown, error) {
	if _, _, err := tables(""); err != nil { // it loads the lists of airports and airlines
		return nil, err
	}
	fs := util.GetResourcesFS()
	is, err := traffic.FlightDataIntervals(fs)
	if err != nil || len(is) == 0 {
		return nil, fmt.Errorf("there are no records of flights: %v", err)
	}
	home := av.ICAOAirportCode(airport)
	day := is[len(is)-1][1].Add(-14 * 24 * time.Hour)
	all, err := traffic.ReadFlightDataCellsAround(fs, traffic.FlightDataCells(map[av.ICAOAirportCode]bool{home: true}), day)
	if err != nil {
		return nil, err
	}
	type pair struct {
		airline, other string
		in             bool
	}
	types, times, days := map[pair]map[string]int{}, map[pair]int{}, map[uint16]bool{}
	for _, f := range all {
		if f.Airport != home || f.Other == home {
			continue
		}
		days[f.Day] = true
		airline, number := av.SplitCallsign(f.Callsign)
		_, known := db.DB.Airlines[airline]
		_, flies := db.DB.AircraftPerformance[f.AircraftType]
		_, there := db.DB.Airports[f.Other]
		if len(airline) != 3 || number == "" || !known || !flies || !there {
			continue
		}
		k := pair{airline, string(f.Other), !f.Departure}
		if types[k] == nil {
			types[k] = map[string]int{}
		}
		types[k][f.AircraftType]++
		times[k]++
	}
	var out []facility.Flown
	for k, ts := range types {
		if times[k] < 2 {
			continue // no service, but a flight that happened to be
		}
		names := util.SortedMapKeys(ts)
		slices.SortStableFunc(names, func(a, b string) int { return ts[b] - ts[a] })
		out = append(out, facility.Flown{Airline: k.airline, Other: k.other, In: k.in, Types: names[:min(len(names), 5)], Daily: max(1, (times[k]+len(days)/2)/len(days))})
	}
	slices.SortFunc(out, func(a, b facility.Flown) int {
		x, y := fmt.Sprint(a.In, a.Airline, a.Other), fmt.Sprint(b.In, b.Airline, b.Other)
		if x < y {
			return -1
		}
		return 1
	})
	return out, nil
}
