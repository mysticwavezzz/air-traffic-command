// sim/surface.go
// Copyright(c) Air Traffic Command contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package sim

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/math"
	"github.com/mmp/vice/util"
	"github.com/mmp/vice/wx"
)

// SurfaceHandler works an airport's ground and runways in place of the sim's
// automatic tower. The sim still flies every aircraft: a departure stays at
// its gate until SurfaceLaunch starts its takeoff roll, and an arrival is
// handed over at the runway threshold. The sim calls the handler during
// Step, so a handler must not step the sim.
type SurfaceHandler interface {
	// ClearedToLand reports whether an arrival that has reached the runway
	// may land; it goes around otherwise.
	ClearedToLand(callsign av.ADSBCallsign, runway av.RunwayID) bool
	// Landed hands over an arrival that has touched down. The sim no longer
	// has the aircraft once it returns.
	Landed(SurfaceLanding)
}

// SurfaceLanding is an arrival at the moment it crosses the threshold.
type SurfaceLanding struct {
	Callsign     av.ADSBCallsign
	AircraftType string
	Origin       av.ICAOAirportCode
	Runway       av.RunwayID
	Position     math.Point2LL
	GroundSpeed  float32
	FlightRules  av.FlightRules
	CWT          string
}

// SurfaceDeparture is a departure that waits on the ground for the handler.
type SurfaceDeparture struct {
	Callsign        av.ADSBCallsign
	AircraftType    string
	Destination     av.ICAOAirportCode
	Runway          av.RunwayID
	SID             string
	Exit            string
	Route           string
	Squawk          av.Squawk
	InitialAltitude int
	CruiseAltitude  int
	ReadyTime       Time
	FlightRules     av.FlightRules
	CWT             string
}

var (
	ErrNoSurfaceDeparture = errors.New("no such departure is waiting on the ground")
	ErrNotReleased        = errors.New("the departure has not been released")
)

// SetSurfaceHandler gives h the airport's ground and runways, or returns them
// to the sim if h is nil. The handler is not saved with the sim.
func (s *Sim) SetSurfaceHandler(airport av.ICAOAirportCode, h SurfaceHandler) {
	if h == nil {
		delete(s.surface, airport)
		return
	}
	if s.surface == nil {
		s.surface = make(map[av.ICAOAirportCode]SurfaceHandler)
	}
	s.surface[airport] = h

	// What the automatic tower had sent to the runway goes back to waiting.
	for _, st := range util.SortedMap(s.DepartureState[airport]) {
		st.Gate = append(st.Gate, st.ReleasedIFR...)
		st.ReleasedIFR = nil
	}
}

// waitingDepartures returns the queues that hold departures which have yet to
// be launched from the runway.
func (rls *RunwayLaunchState) waitingDepartures() []*[]DepartureAircraft {
	return []*[]DepartureAircraft{&rls.Gate, &rls.Held, &rls.ReleasedIFR, &rls.ReleasedVFR}
}

// SurfaceDepartures returns the airport's departures that wait on the ground,
// by callsign.
func (s *Sim) SurfaceDepartures(airport av.ICAOAirportCode) []SurfaceDeparture {
	var deps []SurfaceDeparture
	for rwy, st := range util.SortedMap(s.DepartureState[airport]) {
		for _, q := range st.waitingDepartures() {
			for _, d := range *q {
				ac := s.Aircraft[d.ADSBCallsign]
				if ac == nil {
					continue
				}
				sd := SurfaceDeparture{
					Callsign:       ac.ADSBCallsign,
					AircraftType:   ac.AircraftType,
					Destination:    ac.ArrivalAirport,
					Runway:         rwy,
					SID:            ac.SID,
					Exit:           string(ac.Exit),
					Squawk:         ac.Squawk,
					CruiseAltitude: ac.CruiseAltitude,
					ReadyTime:      d.ReadyDepartGateTime,
					FlightRules:    ac.FlightRules,
					CWT:            ac.CWT(),
				}
				if fp := s.STARSComputer.lookupFlightPlanByACID(ACID(ac.ADSBCallsign)); fp != nil {
					sd.Route = fp.Route
				}
				if a := ac.Nav.Altitude; a.Assigned != nil {
					sd.InitialAltitude = int(*a.Assigned)
				} else if a.Cleared != nil {
					sd.InitialAltitude = int(a.Cleared.Altitude)
				}
				deps = append(deps, sd)
			}
		}
	}
	slices.SortFunc(deps, func(a, b SurfaceDeparture) int {
		return strings.Compare(string(a.Callsign), string(b.Callsign))
	})
	return deps
}

// SurfaceLaunch starts a waiting departure's takeoff roll, from start if it is
// not nil and otherwise from the runway's threshold.
func (s *Sim) SurfaceLaunch(airport av.ICAOAirportCode, callsign av.ADSBCallsign, start *math.Point2LL) error {
	ac := s.Aircraft[callsign]
	for rwy, st := range util.SortedMap(s.DepartureState[airport]) {
		for _, q := range st.waitingDepartures() {
			i := slices.IndexFunc(*q, func(d DepartureAircraft) bool { return d.ADSBCallsign == callsign })
			if i == -1 || ac == nil {
				continue
			}
			if ac.HoldForRelease && !ac.Instructions.Release.Released {
				return ErrNotReleased
			}
			if start != nil {
				ac.Nav.FlightState.Position = *start
			}
			dep := (*q)[i]
			*q = util.DeleteSliceElement(*q, i)
			s.startTakeoff(ac, dep, st, airport, rwy, s.State.SimTime)
			return nil
		}
	}
	return ErrNoSurfaceDeparture
}

// SurfaceDepartureRunways returns the runways the scenario launches
// departures from at the airport.
func (s *Sim) SurfaceDepartureRunways(airport av.ICAOAirportCode) []av.RunwayID {
	return slices.Sorted(maps.Keys(s.DepartureState[airport]))
}

// SurfaceAssignRunway moves a waiting IFR departure to another runway that
// the scenario launches from, keeping its exit and destination.
func (s *Sim) SurfaceAssignRunway(airport av.ICAOAirportCode, callsign av.ADSBCallsign, runway av.RunwayID) error {
	ac, to := s.Aircraft[callsign], s.DepartureState[airport][runway]
	if to == nil {
		return av.ErrUnknownRunway
	}
	if ac == nil || !ac.WaitingForLaunch || ac.FlightRules != av.FlightRulesIFR {
		return ErrNoSurfaceDeparture
	}
	if ac.DepartureRunway == runway {
		return nil
	}
	for _, st := range util.SortedMap(s.DepartureState[airport]) {
		for _, q := range st.waitingDepartures() {
			i := slices.IndexFunc(*q, func(d DepartureAircraft) bool { return d.ADSBCallsign == callsign })
			if i == -1 {
				continue
			}
			ap := s.State.Airports[airport]
			routes := av.ExitRoutesForAircraft(db.Lookups{}, ap.DepartureRoutes[runway], ac.AircraftType)
			exit := ac.Exit
			route, ok := routes[exit]
			if !ok {
				// The scenario may have an exit for each runway: the same fix
				// and destination, for the same airline if there is one.
				best := -1
				for i, d := range ap.Departures {
					r, ok := routes[d.Exit]
					if !ok || d.Destination != ac.ArrivalAirport || d.Exit.Base() != ac.Exit.Base() {
						continue
					}
					flies := slices.ContainsFunc(d.Airlines, func(al av.DepartureAirline) bool {
						return strings.HasPrefix(string(ac.ADSBCallsign), al.ICAO)
					})
					if best == -1 || flies {
						best, exit, route = i, d.Exit, r
					}
					if flies {
						break
					}
				}
				if best == -1 {
					return fmt.Errorf("runway %s has no route to %s", runway, ac.Exit)
				}
			}
			j := slices.IndexFunc(ap.Departures, func(d av.Departure) bool {
				return d.Exit == exit && d.Destination == ac.ArrivalAirport
			})
			if j == -1 {
				return fmt.Errorf("no departure from %s to %s over %s", airport, ac.ArrivalAirport, ac.Exit)
			}
			cruise := ac.CruiseAltitude
			if err := ac.InitializeDeparture(ap, airport, runway, &ap.Departures[j], *route, CruiseLimits{},
				s.PilotDelays, s.State.NmPerLongitude, s.State.MagneticVariation, s.wxModel, s.State.SimTime,
				s.Rand, s.lg); err != nil {
				return err
			}
			ac.CruiseAltitude = cruise // filed already
			gateDelay := (*q)[i].ReadyDepartGateTime.Sub(s.State.SimTime)
			*q = util.DeleteSliceElement(*q, i)
			to.Gate = append(to.Gate, makeDepartureAircraft(ac, s.State.SimTime, gateDelay))
			return nil
		}
	}
	return ErrNoSurfaceDeparture
}

// SurfaceGoAround has an arrival on final go around on the tower's or the
// pilot's initiative.
func (s *Sim) SurfaceGoAround(callsign av.ADSBCallsign) error {
	ac := s.Aircraft[callsign]
	if ac == nil {
		return av.ErrNoAircraftForCallsign
	}
	if ac.Nav.Approach.Assigned == nil {
		return errors.New("the aircraft is not on an approach")
	}
	s.goAround(ac)
	return nil
}

// OnTowerFrequency reports whether the aircraft has been sent to the tower.
func (ac *Aircraft) OnTowerFrequency() bool { return ac.ControllerFrequency == towerFrequency }

// handleSurfaceLanding gives an arrival that has reached runway to the
// airport's surface handler. It returns whether there is one, and whether the
// aircraft landed rather than going around.
func (s *Sim) handleSurfaceLanding(ac *Aircraft, runway av.RunwayID) (handled, landed bool) {
	h := s.surface[ac.ArrivalAirport]
	if h == nil {
		return false, false
	}
	if !h.ClearedToLand(ac.ADSBCallsign, runway) && ac.Nav.Approach.Assigned != nil {
		s.goAround(ac)
		return true, false
	}
	h.Landed(SurfaceLanding{
		Callsign: ac.ADSBCallsign, AircraftType: ac.AircraftType, Origin: ac.DepartureAirport,
		Runway: runway, Position: ac.Position(), GroundSpeed: ac.GS(),
		FlightRules: ac.FlightRules, CWT: ac.CWT(),
	})
	return true, true
}

// StartWith begins the sim, in place of Prespawn, with no traffic but what
// fs lists. The clock is where NewSim left it, PrespawnDuration before the
// selected start time. The weather then keeps to the sim's clock however fast
// it runs, so that a run can be repeated.
func (s *Sim) StartWith(fs FlightSchedule) {
	s.initDepartureState(s.State.SimTime)
	fs.ScenarioGeneratedUntil = s.State.SimTime.Add(10 * 365 * 24 * time.Hour)
	s.Schedule = fs
	s.Schedule.sortEntries()
	s.lastSimUpdateTime = time.Now()
	s.wxModel.SetWait(true)
}

// StartScenario is StartWith with the scenario's own rate-based traffic from
// now until a time, after space has moved apart the flights that would begin
// too close to each other.
func (s *Sim) StartScenario(until Time, space func(*FlightSchedule)) {
	s.Schedule = FlightSchedule{}
	s.generateScenarioDepartures(s.State.SimTime, until)
	s.generateScenarioArrivals(s.State.SimTime, until)
	s.generateScenarioOverflights(s.State.SimTime, until)
	s.Schedule.sortEntries()
	fs := s.Schedule
	space(&fs)
	s.StartWith(fs)
}

// ScheduleOverflights adds the scenario's own overflights from now until a
// time to a sim that was started with StartWith.
func (s *Sim) ScheduleOverflights(until Time) {
	s.generateScenarioOverflights(s.State.SimTime, until)
	s.Schedule.sortEntries()
}

// AddScheduled adds flights to the ones the sim is to fly.
func (s *Sim) AddScheduled(deps []ScheduledDeparture, arrs []ScheduledArrival) {
	s.Schedule.Departures = append(slices.Clone(s.Schedule.Departures), deps...)
	s.Schedule.Arrivals = append(slices.Clone(s.Schedule.Arrivals), arrs...)
	s.Schedule.sortEntries()
}

// SortScheduled puts the flights to come in order again after their times
// were changed.
func (s *Sim) SortScheduled() { s.Schedule.sortEntries() }

// StationMETAR returns the airport's report in force, or that of the nearest
// station that has one.
func (s *Sim) StationMETAR(airport av.ICAOAirportCode) (wx.METAR, bool) {
	st, ok := metarStationFor(s.WeatherStations, airport)
	if !ok {
		return wx.METAR{}, false
	}
	return s.metarAt(st)
}

// SurfaceFlightPlan returns the flight plan of an aircraft's track, or nil if
// it has none.
func (s *Sim) SurfaceFlightPlan(callsign av.ADSBCallsign) *FlightPlan {
	ac := s.Aircraft[callsign]
	if ac == nil {
		return nil
	}
	return s.aircraftFlightPlan(ac)
}
