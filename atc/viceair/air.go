// Package viceair lets the engine work an airport inside VICE's airborne
// simulation. VICE flies the aircraft, applies the weather and carries out
// radar commands; this package adds an AI radar controller and the traffic
// list, and gives the airport's surface to the engine.
package viceair

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/log"
	vmath "github.com/mmp/vice/math"
	"github.com/mmp/vice/rand"
	"github.com/mmp/vice/scenario"
	"github.com/mmp/vice/sim"
	"github.com/mmp/vice/speech/stt"
	"github.com/mmp/vice/util"
	"github.com/mmp/vice/videomaps"
	"github.com/mmp/vice/wx"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/voice"
)

// Config selects the airspace and when a session in it starts.
type Config struct {
	Tracon string // VICE's name for the facility, e.g. PCT
	// Scenarios are the VICE scenarios whose runways and routes are used.
	// The first gives the control positions.
	Scenarios []string
	Airport   string
	Start     time.Time
	Seed      uint64
	VFR       float64 // scales the VFR traffic around the airport; 0 for none
	Calm      bool    // no weather
	Overs     bool    // with the scenario's overflights
	Enroute   bool    // a center sector, with the scenario's own traffic
	Tower     string  // what the tower is called, and its frequency
	Center    string  // what the next facility is called
	Next      map[string]string
	Traffic   float64 // scales a center's traffic; 1 if zero
	Lat, Lon  float64 // the middle of the radar display; the airport if zero
	Miles     float64 // radar separation; 3 if zero
	LogDir    string
	// Sectors are the outlines of what the facility works, and Neighbors of
	// the sectors next to it, as far as they are known.
	Sectors, Neighbors []facility.Sector
	Alternates         []string // airports that arrivals can divert to
	// Flows are the ways to use the runways, and Flow the one that somebody
	// has decided on; the wind decides if it is empty.
	Flows []facility.Flow
	Flow  string
	Flown []facility.Flown // for a scenario that lists no airlines
}

// ConfigFor is the airspace of a facility.
func ConfigFor(f *facility.Facility, start time.Time, seed uint64) Config {
	s := f.Airspace
	c := Config{Tracon: s.Tracon, Scenarios: s.Scenarios, Airport: s.Airport, Start: start, Seed: seed, VFR: s.VFR, Tower: s.Tower,
		Center: s.Center, Next: s.Next, Traffic: s.Traffic, Miles: s.Miles, Overs: s.Overflights, Enroute: s.Enroute}
	c.Neighbors, c.Alternates, c.Flows, c.Flown = s.Neighbors, s.Alternates, f.Flows, s.Flown
	if s.Enroute {
		c.Lat, c.Lon = f.RefLat, f.RefLon
		for _, p := range f.Positions {
			if p.Sector != nil {
				c.Sectors = append(c.Sectors, *p.Sector)
			}
		}
	}
	return c
}

// Richmond is the configuration for KRIC.
func Richmond(start time.Time, seed uint64) Config {
	f, err := facility.Builtin("KRIC")
	if err != nil {
		panic(err) // it is part of the program
	}
	return ConfigFor(f, start, seed)
}

// Warmup is how long before the start time the airspace begins to fill.
const Warmup = sim.PrespawnDuration

var load struct {
	sync.Mutex
	tables *scenario.Tables
	lg     *log.Logger
	maps   map[string]map[string]videomaps.STARSMap
}

func tables(logDir string) (*scenario.Tables, *log.Logger, error) {
	load.Lock()
	defer load.Unlock()
	if load.tables == nil {
		lg := log.New(false, "error", logDir)
		db.InitDB()
		wx.Init()
		var e util.ErrorLogger
		files, err := only(util.GetResourcesFS())
		if err != nil {
			return nil, nil, err
		}
		t := scenario.Load(files, &e, lg)
		if e.HaveErrors() {
			return nil, nil, errors.New("the scenarios have errors: " + e.String())
		}
		load.tables, load.lg = t, lg
		say := db.DB.Say
		voice.SayName = func(name string) string { return cmp.Or(say.SIDs[name], say.STARs[name], say.Fixes[name]) }
	}
	return load.tables, load.lg, nil
}

// Air is VICE's airspace as the engine sees it.
type Air struct {
	named map[string][]place // the fixes around by name
	Sim   *sim.Sim

	cfg     Config
	airport av.ICAOAirportCode
	ap      *av.Airport
	real    map[bool][]Route // see flown
	own     int              // how many departures the scenario itself has
	tcw     sim.TCW
	lg      *log.Logger
	sub     *sim.EventsSubscription
	stt     *stt.Transcriber
	cleared func(string, string) bool
	landed  func(engine.Landing)

	radar   radar
	calls   []engine.PilotCall
	around  []string             // what other facilities did, not reported yet
	fed     map[string]time.Time // when the last arrival of a flow comes in
	written map[string]string    // how to write what a pilot said, for captions
}

// opening keeps two airspaces from being set up at the same time. What
// seeds their random numbers is global in VICE.
var opening sync.Mutex

// Open sets up the airspace with the given traffic and runs it up to the
// start time under the AI radar controller.
func Open(cfg Config, traffic func(*Catalog) Traffic) (*Air, error) {
	t, lg, err := tables(cfg.LogDir)
	if err != nil {
		return nil, err
	}
	opening.Lock()
	defer opening.Unlock()
	rand.SetMakeSeed(cfg.Seed)
	var c *sim.NewSimConfiguration
	for _, name := range cfg.Scenarios {
		o, err := t.NewSimConfigurationForScenario(cfg.Tracon, name)
		if err != nil {
			return nil, err
		}
		if c == nil { // the tables are shared, so that what is changed has to be copied
			c = o
			c.LaunchConfig.DepartureRates = maps.Clone(c.LaunchConfig.DepartureRates)
			for ap, rs := range c.LaunchConfig.DepartureRates {
				c.LaunchConfig.DepartureRates[ap] = maps.Clone(rs)
			}
			c.DepartureRunways, c.ArrivalRunways = slices.Clip(c.DepartureRunways), slices.Clip(c.ArrivalRunways)
			continue
		}
		c.DepartureRunways = append(c.DepartureRunways, o.DepartureRunways...)
		c.ArrivalRunways = append(c.ArrivalRunways, o.ArrivalRunways...)
		for _, r := range util.SortedMapKeys(o.LaunchConfig.DepartureRates[av.ICAOAirportCode(cfg.Airport)]) {
			c.LaunchConfig.DepartureRates[av.ICAOAirportCode(cfg.Airport)][r] = o.LaunchConfig.DepartureRates[av.ICAOAirportCode(cfg.Airport)][r]
		}
	}
	if c == nil {
		return nil, errors.New("no scenario")
	}
	c.StartTime = cfg.Start.UTC()
	c.LaunchConfig.VFRDepartureRateScale = float32(cfg.VFR)
	if cfg.Traffic > 0 {
		flows := map[string]map[string]float32{} // the tables are shared
		for f, rates := range c.LaunchConfig.InboundFlowRates {
			flows[f] = maps.Clone(rates)
			for k := range rates {
				flows[f][k] *= float32(cfg.Traffic)
			}
		}
		c.LaunchConfig.InboundFlowRates = flows
		c.LaunchConfig.DepartureRateScale *= float32(cfg.Traffic)
	}
	c.LaunchConfig.VFFRequestRate = 0
	c.LaunchConfig.EmergencyAircraftRate = 0
	c.LaunchConfig.GoAroundRate = 0 // the engine decides
	c.PilotErrorInterval = 0
	if !cfg.Calm {
		c.WXProvider = wx.MakeProvider("", lg)
	}
	root, err := c.ControllerConfiguration.RootPosition()
	if err != nil {
		return nil, err
	}

	s := sim.NewSim(*c, lg)
	s.Activate(lg, c.WXProvider)
	if err := s.SignOn(sim.TCW(root), s.AllScenarioPositions()); err != nil {
		return nil, err
	}
	a := &Air{Sim: s, cfg: cfg, airport: av.ICAOAirportCode(cfg.Airport), tcw: sim.TCW(root), lg: lg, sub: s.Subscribe(), stt: stt.NewTranscriber(nil), written: map[string]string{}, fed: map[string]time.Time{}}
	a.ap = s.State.Airports[a.airport]
	if a.ap == nil {
		return nil, fmt.Errorf("%s is not in the scenario", cfg.Airport)
	}
	a.radar.init(a)
	s.SetSurfaceHandler(a.airport, (*surface)(a))
	var fs sim.FlightSchedule
	if traffic != nil {
		if fs, err = a.schedule(traffic(a.catalog())); err != nil {
			return nil, err
		}
	}
	if cfg.Enroute {
		s.StartScenario(sim.NewSimTime(cfg.Start.Add(12*time.Hour)), a.space)
	} else {
		s.StartWith(fs)
	}
	if cfg.Overs {
		s.ScheduleOverflights(sim.NewSimTime(cfg.Start.Add(24 * time.Hour)))
	}
	for a.Now().Before(cfg.Start) {
		a.Step()
		a.Calls()
		a.Assist(nil)
	}
	return a, nil
}

// surface is what VICE calls for the airport's runways.
type surface Air

func (s *surface) ClearedToLand(callsign av.ADSBCallsign, runway av.RunwayID) bool {
	return s.cleared == nil || s.cleared(string(callsign), string(runway.Base()))
}

func (s *surface) Landed(l sim.SurfaceLanding) {
	if s.landed != nil {
		s.landed(engine.Landing{Callsign: string(l.Callsign), Type: l.AircraftType, CWT: l.CWT, Origin: string(l.Origin),
			Runway: string(l.Runway.Base()), SpeedKnots: float64(l.GroundSpeed)})
	}
}

func (a *Air) SetLandings(cleared func(string, string) bool, landed func(engine.Landing)) {
	a.cleared, a.landed = cleared, landed
}

func (a *Air) Now() time.Time { return a.Sim.State.SimTime.Time() }

func (a *Air) Step() {
	a.Sim.Step(time.Second)
	a.around = append(append(a.around, a.radar.adjacent()...), a.radar.meter()...)
	if a.Now().Sub(a.radar.ai) > 30*time.Second { // a person works, who may ask for a suggestion
		a.radar.watch()
		a.radar.restart()
		a.radar.sequence()
	}
}

// Around returns what other facilities did with the traffic since the last
// time.
func (a *Air) Around() []string {
	did := a.around
	a.around = nil
	return did
}

func (a *Air) Departures() []engine.Filed {
	var fs []engine.Filed
	for _, d := range a.Sim.SurfaceDepartures(a.airport) {
		if d.FlightRules != av.FlightRulesIFR {
			continue
		}
		fs = append(fs, engine.Filed{Callsign: string(d.Callsign), Type: d.AircraftType, CWT: d.CWT, Dest: string(d.Destination),
			DestNames: airportNames(d.Destination), Runway: string(d.Runway.Base()), Procedure: d.SID, Exit: d.Exit, Route: d.Route,
			Squawk: d.Squawk.String(), Telephony: telephony(d.Callsign), Altitude: d.InitialAltitude, Cruise: d.CruiseAltitude,
			SRS: srs(d.AircraftType), Ready: d.ReadyTime.Time()})
	}
	return fs
}

func srs(typ string) int { return db.DB.AircraftPerformance[typ].Category.SRS }

// telephony gives what the callsign's airline is called on the radio.
func telephony(callsign av.ADSBCallsign) string {
	cs := string(callsign)
	if i := strings.IndexAny(cs, "0123456789"); i > 0 {
		if al, ok := db.DB.Airlines[cs[:i]]; ok {
			return strings.ToLower(al.Callsign.Name)
		}
	}
	return ""
}

// Telephony gives what the airline of a callsign is called on the radio, in
// lower case, or "" for one that has no name.
func Telephony(callsign string) string { return telephony(av.ADSBCallsign(callsign)) }

// airportNames lists what a clearance may call an airport.
func airportNames(icao av.ICAOAirportCode) []string {
	ap, ok := db.DB.Airports[icao]
	if !ok {
		return nil
	}
	trim := func(name, end string) string {
		if n := len(name) - len(end); n >= 0 && strings.EqualFold(name[n:], end) {
			return name[:n]
		}
		return name
	}
	names := []string{trim(ap.Name, " airport")}
	for _, f := range strings.FieldsFunc(ap.Name, func(r rune) bool { return r == '/' || r == '-' || r == ',' }) {
		f = strings.TrimSpace(f)
		for _, s := range []string{" airport", " intl", " international", " regional"} {
			f = trim(f, s)
		}
		if f != "" && !slices.Contains(names, f) {
			names = append(names, f)
		}
	}
	return names
}

func (a *Air) Targets() []engine.Target {
	var ts []engine.Target
	for _, cs := range util.SortedMapKeys(a.Sim.Aircraft) {
		if ac := a.Sim.Aircraft[cs]; !ac.WaitingForLaunch {
			ts = append(ts, a.target(ac))
		}
	}
	return ts
}

func (a *Air) Target(callsign string) (engine.Target, bool) {
	ac := a.Sim.Aircraft[av.ADSBCallsign(callsign)]
	if ac == nil || ac.WaitingForLaunch {
		return engine.Target{}, false
	}
	return a.target(ac), true
}

func (a *Air) target(ac *sim.Aircraft) engine.Target {
	p := ac.Position()
	t := engine.Target{Callsign: string(ac.ADSBCallsign), Type: ac.AircraftType, CWT: ac.CWT(), Telephony: telephony(ac.ADSBCallsign),
		Origin: string(ac.DepartureAirport), Dest: string(ac.ArrivalAirport), Lat: float64(p[1]), Lon: float64(p[0]),
		Altitude: float64(ac.Altitude()), Speed: float64(ac.GS()), Heading: float64(ac.Heading()), Airborne: ac.IsAirborne(),
		SRS: srs(ac.AircraftType), VFR: ac.FlightRules != av.FlightRulesIFR, Ours: a.radar.known[string(ac.ADSBCallsign)] != nil}
	if t.VFR {
		t.Code = "1200"
	} else if fp := a.radar.plan(ac); fp != nil {
		t.Code = fp.AssignedSquawk.String()
	}
	if ac.OnTowerFrequency() {
		t.OnTower = true
	} else {
		t.Owner = string(ac.ControllerFrequency)
	}
	if ap := ac.Nav.Approach.Assigned; ap != nil && ac.ArrivalAirport == a.airport && ac.Nav.Approach.Cleared {
		t.Arriving, t.Runway = true, string(ap.Runway.Base())
		t.Final = float64(vmath.NMDistance2LL(p, ap.Threshold))
	}
	return t
}

func (a *Air) Launch(callsign string, lat, lon float64) (bool, error) {
	// Where the scenario has approach release each departure of a smaller
	// airport, that is done with the takeoff clearance: the towers and the
	// approach control of the game agree about releases themselves (see
	// engine/release.go).
	if ac := a.Sim.Aircraft[av.ADSBCallsign(callsign)]; ac != nil && ac.HoldForRelease {
		ac.Instructions.Release.Released = true
	}
	return true, a.Sim.SurfaceLaunch(a.airport, av.ADSBCallsign(callsign), &vmath.Point2LL{float32(lon), float32(lat)})
}

func (a *Air) DepartureRunways() []string {
	var rs []string
	for _, r := range a.Sim.SurfaceDepartureRunways(a.airport) {
		rs = append(rs, string(r.Base()))
	}
	return rs
}

func (a *Air) AssignRunway(callsign, runway string) error {
	return a.Sim.SurfaceAssignRunway(a.airport, av.ADSBCallsign(callsign), av.RunwayID(runway))
}

func (a *Air) GoAround(callsign string) error {
	return a.Sim.SurfaceGoAround(av.ADSBCallsign(callsign))
}

func (a *Air) Radar(callsign, commands string) (string, error) {
	res := a.Sim.RunAircraftControlCommands(a.tcw, av.ADSBCallsign(callsign), commands, 0, 0, "")
	a.radar.told(callsign, commands)
	for _, e := range a.sub.Get() {
		if e.Type == sim.RadioTransmissionEvent && string(e.ADSBCallsign) == callsign && res.ReadbackSpokenText != "" {
			if len(a.written) > 500 {
				clear(a.written)
			}
			a.written[res.ReadbackSpokenText] = e.WrittenText
		}
	}
	return res.ReadbackSpokenText, res.Error
}

func (a *Air) Interpret(text string) (callsign, commands string, unsure bool) {
	// A callsign may be typed the way a flight plan has it.
	if first, rest, ok := strings.Cut(strings.TrimSpace(text), " "); ok {
		id := strings.ToUpper(strings.Trim(first, ",."))
		if a.Sim.Aircraft[av.ADSBCallsign(id)] != nil {
			if t := telephony(av.ADSBCallsign(id)); t != "" {
				text = t + " " + strings.TrimLeft(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") + " " + rest
			}
		}
	}
	up := a.Sim.GetStateUpdate(a.tcw)
	st := sim.UserState{CommonState: *a.Sim.State, DerivedState: up.DerivedState}
	for _, ac := range st.OnFrequency { // made for this call
		if x := a.Sim.Aircraft[ac.ADSBCallsign]; x != nil {
			for _, id := range a.namedNear(text, x.Position()) {
				if !slices.Contains(ac.Fixes, id) {
					ac.Fixes = append(slices.Clip(ac.Fixes), id)
				}
			}
		}
	}
	out, err := a.stt.DecodeFromState(&st, a.tcw, text)
	if err != nil || stt.Inconclusive(out) {
		return "", "", true
	}
	callsign, commands, _ = strings.Cut(out, " ")
	return callsign, commands, commands == ""
}

func (a *Air) Weather() engine.Weather {
	m, ok := a.Sim.StationMETAR(a.airport)
	if a.cfg.Calm || !ok {
		return engine.Weather{METAR: "no report", Visibility: 10, Fallback: true}
	}
	w := engine.Weather{METAR: m.Raw, WindKnots: m.WindSpeed, Altimeter: math.Round(float64(m.Altimeter)*2.952998) / 100, Observed: m.Time}
	if g := wx.ParseMETARGroups(m.Raw); g.Temperature != nil && g.Dewpoint != nil {
		t, d := int(math.Round(float64(*g.Temperature))), int(math.Round(float64(*g.Dewpoint)))
		w.Temperature, w.Dewpoint = &t, &d
	}
	if m.WindDir != nil {
		w.WindDir = *m.WindDir
	}
	if m.WindGust != nil {
		w.Gust = *m.WindGust
	}
	if v, err := m.Visibility(); err == nil {
		w.Visibility = float64(v)
	}
	if c, ok := m.Ceiling(); ok {
		w.CeilingFt = c
	}
	return w
}

func (a *Air) Calls() []engine.PilotCall {
	a.sub.Get()
	if a.Now().Before(a.radar.free) {
		return nil
	}
	pt := a.Sim.NextPilotTransmission(a.tcw)
	if pt == nil || !a.Sim.TakePilotTransmission(a.tcw, *pt) {
		return nil
	}
	a.radar.use(pt.Spoken)
	a.radar.called(string(pt.ADSBCallsign))
	return []engine.PilotCall{{Callsign: string(pt.ADSBCallsign), Text: pt.Written, Position: string(a.tcw)}}
}

// Assist has the AI radar controller do one thing, if the frequency is free.
func (a *Air) Assist(mine func(callsign string) bool) []string {
	a.radar.mine = mine
	defer func() { a.radar.mine = nil }()
	return a.radar.work()
}

// SetHearing gives what a crew understands of what the AI controller says.
func (a *Air) SetHearing(hears func(callsign, commands string) string) { a.radar.hears = hears }

// Correct has the AI controller give an instruction again.
func (a *Air) Correct(callsign, commands string) {
	a.radar.again = append(a.radar.again, repeat{callsign, commands, a.Now().Add(6 * time.Second)})
}

// Leaving says whether an aircraft has been offered to the next facility.
func (a *Air) Leaving(callsign string) bool {
	fp, err := a.flightPlan(callsign)
	return err != nil || fp.HandoffController != "" || !a.radar.ours(fp.TrackingController)
}

// Alternates lists where an arrival can go instead, the nearest first. An
// airport whose weather is known to be too low for landing is left out.
func (a *Air) Alternates(callsign string) []engine.Alternate {
	ac := a.Sim.Aircraft[av.ADSBCallsign(callsign)]
	if ac == nil {
		return nil
	}
	var out []engine.Alternate
	for _, id := range a.cfg.Alternates {
		ap, ok := db.DB.Airports[av.ICAOAirportCode(id)]
		if !ok || id == a.cfg.Airport {
			continue
		}
		if m, ok := a.Sim.StationMETAR(av.ICAOAirportCode(id)); ok && !a.cfg.Calm {
			if c, low := m.Ceiling(); low && c < 600 {
				continue
			}
			if v, err := m.Visibility(); err == nil && v < 2 {
				continue
			}
		}
		out = append(out, engine.Alternate{ID: id, Name: placeName(id), Miles: float64(vmath.NMDistance2LL(ac.Position(), ap.Location))})
	}
	slices.SortStableFunc(out, func(a, b engine.Alternate) int { return cmp.Compare(a.Miles, b.Miles) })
	return out
}

// placeName is what crews call an airport: the shortest name it goes by.
func placeName(id string) string {
	best := id
	for i, n := range airportNames(av.ICAOAirportCode(id)) {
		if i == 0 || len(n) < len(best) {
			best = n
		}
	}
	return best
}

// Divert sends an arrival to another airport. It flies there like anybody else
// who leaves: it climbs, is put on course and handed to the next facility.
func (a *Air) Divert(callsign, airport string) error {
	ac := a.Sim.Aircraft[av.ADSBCallsign(callsign)]
	if ac == nil || !ac.IsAirborne() {
		return fmt.Errorf("%s is not in flight", callsign)
	}
	if _, ok := db.DB.Airports[av.ICAOAirportCode(airport)]; !ok {
		return fmt.Errorf("no airport %s", airport)
	}
	if ac.Nav.Approach.Cleared {
		ac.Nav.Approach.Cleared = false
	}
	ac.DivertToAirport(av.ICAOAirportCode(airport))
	if fp := a.radar.plan(ac); fp != nil {
		fp.ArrivalAirport = av.ICAOAirportCode(airport)
	}
	delete(a.radar.held, callsign)
	a.radar.order = slices.DeleteFunc(a.radar.order, func(cs string) bool { return cs == callsign })
	if v := a.radar.known[callsign]; v != nil {
		*v = vector{since: v.since, called: true, course: true, keep: a.Now().Add(20 * time.Second)}
	}
	ac.AssignAltitude(int(max(11000, round(float64(ac.Altitude()), 1000))), false, a.Sim.State.SimTime, 0)
	return nil
}

func round(x, to float64) float64 { return math.Round(x/to) * to }

// TypeFacts, Course and KnownFix are for checking flight plans.
func (a *Air) TypeFacts(typ string) (class string, ceiling int) {
	p, ok := db.DB.AircraftPerformance[typ]
	if !ok {
		return "", 0
	}
	class = map[string]string{"J": "jet", "T": "turboprop", "P": "other"}[p.Engine.AircraftType]
	return class, int(p.Ceiling)
}

func (a *Air) Course(dest string) int {
	from, ok := db.DB.Airports[a.airport]
	to, ok2 := db.DB.Airports[av.ICAOAirportCode(dest)]
	if !ok || !ok2 {
		return 0
	}
	west := 0.0
	if f, err := facility.Builtin(string(a.airport)); err == nil {
		west = f.MagVarWest
	}
	return engine.MagCourse(float64(from.Location[1]), float64(from.Location[0]), float64(to.Location[1]), float64(to.Location[0]), west)
}

func (a *Air) KnownFix(fix string) bool {
	_, ok := db.DB.LookupWaypoint(fix)
	return ok
}
