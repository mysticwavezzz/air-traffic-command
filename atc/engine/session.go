package engine

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	callsign2 "github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/pilot"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/surveil"
)

// Phase is where a flight is in its life.
type Phase string

const (
	Preflight Phase = "preflight"
	Surface   Phase = "surface" // moving between the stand and the runway
	Departing Phase = "departing"
	Enroute   Phase = "enroute"
	Final     Phase = "final"
	Landed    Phase = "landed"
	Parked    Phase = "parked"
)

// Flight is one flight from the facility's point of view. It keeps its ID
// from the gate to the edge of the airspace, or from final to the gate.
type Flight struct {
	ID        string `json:"id"`
	Callsign  string `json:"callsign"`
	Telephony string `json:"telephony,omitempty"`
	Type      string `json:"type"`
	CWT       string `json:"cwt,omitempty"`
	SRS       int    `json:"srs"`
	Origin    string `json:"origin,omitempty"`
	Dest      string `json:"dest,omitempty"`
	Departure bool   `json:"departure"`
	Phase     Phase  `json:"phase"`

	// Tail, Leg and Area come from the world, if there is one.
	Tail string `json:"tail,omitempty"`
	Leg  string `json:"leg,omitempty"`
	Area string `json:"area,omitempty"`

	Filed Filed `json:"filed,omitzero"`
	// Amended is what was changed in its plan, Given the plan it was cleared
	// with, and Case what an exercise put into it.
	Amended []Amendment `json:"amended,omitempty"`
	Given   *fpl.Plan   `json:"given,omitempty"`
	Case    string      `json:"case,omitempty"`
	// Turn is the heading of its takeoff clearance, and Turned says that it
	// has been flown.
	Turn      int       `json:"turn,omitempty"`
	Turned    bool      `json:"turned,omitempty"`
	right     *fpl.Plan // as it was before that
	want      fpl.Plan  // what a VFR pilot asks for
	wants     string    // in words
	pdcAt     time.Time // when it reads its digital clearance
	asked     bool      // about it
	way       string    // how it got its clearance: pdc or voice
	rerouted  bool
	rerouteAt time.Time
	gone      time.Time  // when a VFR departure is no longer ours
	Runway    string     `json:"runway,omitempty"`
	Stand     string     `json:"stand,omitempty"`
	Crew      pilot.Crew `json:"crew"`

	// Version counts the clearances the crew has accepted. Nothing else
	// changes what the flight does.
	Version    int                `json:"clearance_version"`
	Clearances []*order.Clearance `json:"clearances,omitempty"`
	// Request is what the crew last asked for that nobody has answered.
	Request   pilot.Need `json:"request,omitempty"`
	RequestAt time.Time  `json:"request_at,omitzero"`
	CalledAt  time.Time  `json:"called_at,omitzero"` // the last time that it said so

	Created  time.Time `json:"created"`
	Off      time.Time `json:"off,omitzero"` // takeoff
	On       time.Time `json:"on,omitzero"`  // landing
	In       time.Time `json:"in,omitzero"`  // at the stand
	LostTill time.Time `json:"lost_until,omitzero"`
	Back     string    `json:"back,omitempty"` // why it wants to go back to the gate
	HasATIS  string    `json:"atis,omitempty"` // the letter it is known to have, from what was said
	getting  string    // the letter it is listening to
	gets     time.Time // when it has
	Returned bool      `json:"returned,omitempty"` // it has been back once
	Waits    string    `json:"waits,omitempty"`    // what keeps it from being pushed back
	// Approved is since when it may push back and has not been able to.
	Approved  time.Time `json:"push_approved,omitzero"`
	tuned     time.Time // since when it has been on its frequency
	tail      string    // where it was told to point it
	Managed   bool      `json:"managed,omitempty"`   // under a traffic management program
	Slot      time.Time `json:"slot,omitzero"`       // when it may take off, within some minutes
	GateBusy  string    `json:"gate_busy,omitempty"` // the gate that it is to have, and somebody is still at
	GateTill  time.Time `json:"gate_till,omitzero"`
	GoArounds int       `json:"go_arounds,omitempty"`

	// Miles is the distance to the runway on final, and Seconds the time.
	Miles   float64 `json:"final_nm,omitempty"`
	Seconds float64 `json:"final_s,omitempty"`

	// How ground expects an arrival on final to taxi in, to which stand, and
	// when it last thought about that.
	in   []string
	inTo string
	inAt time.Time

	// What the crew has read back and is about to do.
	dueAt time.Time
	due   []order.Order
	dueCl *order.Clearance
	// wrong is a clearance whose readback was wrong and not corrected.
	wrong   *order.Clearance
	again   *order.Clearance // what the crew asked to hear again
	wrongAt time.Time
	missed  string        // what they got wrong
	omitted bool          // they have it right, and only did not say it
	read    []order.Order // what they read back
	asks    time.Time     // when they asked what was wrong with it
	around  string        // why they last went around
	broke   time.Time     // and when
}

// Said is what the flight is called on the radio, as written in a transcript.
func (f *Flight) Said() string { return f.said() }

func (f *Flight) said() string { return CallName(f.Callsign, f.Telephony) }

// CallName is how a flight is called on the radio and written in a transcript:
// the airline's telephony, as the callsign package has it written, and the
// number. It is made from the identity and is never parsed back into one. How a voice pronounces it is the voice package's
// business, and what a recognizer may hear instead is the radio package's.
func CallName(callsign, telephony string) string {
	if telephony == "" {
		return callsign
	}
	p := callsign2.Prefix(callsign)
	return callsign2.Display(p, telephony) + " " + callsign[len(p):]
}

// World ties the flights of a session to aircraft and crews that exist
// outside of it.
// Behavior is raised whenever sessions run differently than before with the
// same inputs. A shift in progress can only go on with the one it began with.
const Behavior = 5

type World interface {
	// Tick is called at the start of every second.
	Tick(now time.Time)
	// Departure says which aircraft flies a departure, and the kind of
	// stand it uses.
	Departure(f *Flight)
	Arrival(f *Flight)
	Pushed(f *Flight, now time.Time) // out
	Took(f *Flight, now time.Time)   // off
	// Returned says that a departure is back at its gate and for how long.
	Returned(f *Flight, why string, wait time.Duration, now time.Time)
	Parked(f *Flight, now time.Time) // in
	// Diverted says that an arrival goes to another airport.
	Diverted(callsign, to, reason string, now time.Time)
}

type Config struct {
	Facility *facility.Facility
	Air      Air
	// Ramp has crews push back by themselves where no controller has a say.
	// PushControl begins the shift with ground approving every pushback.
	Ramp, PushControl bool
	World             World
	// Area says which ramp a flight parks on by its callsign, if the world
	// does not: airliners at the terminal, freight and private ones elsewhere.
	Area func(callsign string) string
	Seed uint64
	Mode policy.Mode
	// Rules is the version of the rules that the shift began with, "" if it
	// was before they had one.
	Rules string
	// ErrorRate scales how often crews mishear; 1 is normal and 0 never.
	ErrorRate float64
	// Player is who the person at the controls is; Positions are what they
	// work. AI controllers have the rest.
	Player    string
	Role      policy.Role
	Positions []string
	// Field has vehicles that need the runways now and then.
	Field bool
	// Online is who works on a simulated network, and when.
	Online []Login
	// Strangers has the pilots of a simulated network: some are new to it, and
	// a few can listen but only write back.
	Strangers bool
	// Flow is the runway configuration to begin with; "" goes by the wind.
	Flow string
	// InCharge has the player supervise the shift besides working in it.
	InCharge bool
	// Plans are the flight plans that an exercise has, by the names in
	// PlanCases, for one departure after the other.
	Plans []string
}

// Session is a shift in progress. It is not safe for concurrent use.
type Session struct {
	Cfg      Config
	F        *facility.Facility
	Air      Air
	Surf     *ground.Surface
	Board    *coord.Board
	Log      *event.Log
	Channels map[string]*radio.Channel // by position
	Radio    []radio.Transmission      // what was heard, newest last
	Findings []Finding
	Inputs   []Input
	// Deviations are the aircraft that did not do as they were cleared to.
	Deviations []*Deviation
	Start      time.Time
	// PushControl is on while ground approves every pushback.
	PushControl bool
	tugs        map[string][]time.Time // busy until, by ramp
	shortTugs   int                    // that are out of order

	flights map[string]*Flight // by callsign
	order   []string           // callsigns, sorted
	nextID  int
	filed   int // how many of Cfg.Plans have been used
	rng     *rand.Rand
	last    map[string]*lastDeparture // by runway pair
	flow    string
	second  string // see Input.Second
	// Suggested is what whoever is in charge would change, or nil.
	Suggested            *Staffing
	busySince, calmSince time.Time
	chosen               string                       // the configuration that somebody has decided on
	landing              string                       // the runways that arrivals are sent to
	stopped              releases                     // departures wait for approach after a go-around
	spaced               bool                         // the tower has asked approach for room to depart
	hooks                map[int]func(outcome string) // what answered phone calls lead to
	aiBusy               map[string]time.Time
	// promised holds the routes that AI ground has given out lately.
	promised map[string]promise
	meant    map[string]string   // the traffic that a controller who is not a person points out to a flight
	tried    []string            // the last way that plan looked at
	ways     map[string][]string // out from a ramp, by where from and to

	vehicles   []*Vehicle
	locals     []*Local
	newsOf     map[string]bool
	turned     time.Time            // when the runways in use were last changed
	fieldAfter time.Time            // no vehicle comes before that
	swept      time.Time            // when the snow was last removed
	troubled   string               // the runway that somebody landed on in an emergency
	rang       map[string]time.Time // when the player was called about a position
	metrics    Metrics
	advise     *Input               // set while a suggestion is worked out
	waits      bool                 // set while somebody transmits who listens first
	spoken     time.Duration        // set while something said into a microphone is dealt with
	ago        time.Duration        // since the key was let go
	keyed      map[string]time.Time // who holds the key down, and since when
	// Broadcasts are the versions of the ATIS so far, oldest first.
	Broadcasts []ATIS
	// Eyes is what the sensors make of the traffic. told holds the crews that
	// were told about their transponder, noted what was last recorded of each
	// track, and the others what AI controllers have asked about one and when.
	sure     float64 // of what is being instructed, if it was spoken
	Eyes     *surveil.System
	told     map[string]bool
	noted    map[int]string
	asked2   map[string]time.Time
	asks2    map[string]int
	unseen   map[string]time.Time
	cockpits map[string]*Cockpit // of aircraft in the air
	close    map[string]bool     // pairs that have lost radar separation

	// Of a center: its radar positions, crews on their way to another
	// sector's frequency, when aircraft were last offered, which have been
	// in their sector, and since when they have been outside of it.
	radars   []string
	checkins []checkin
	offered  map[string]time.Time
	inside   map[string]string // the sector each was last in while it was that one's
	astray   map[string]time.Time
}

// Finding is a rule that an instruction or a situation went against. It is an
// observation: whether anybody was at fault is decided in a review.
type Finding struct {
	policy.Finding
	At       time.Time `json:"at"`
	Event    uint64    `json:"event"`
	By       string    `json:"by,omitempty"`
	Position string    `json:"position,omitempty"`
	Callsign string    `json:"callsign,omitempty"`
}

type Metrics struct {
	Ticks        int             `json:"ticks"`
	Commands     int             `json:"commands"`
	Clarified    int             `json:"clarified"`
	Departures   int             `json:"departures"`
	Arrivals     int             `json:"arrivals"`
	GoArounds    int             `json:"go_arounds"`
	Misheard     int             `json:"misheard"`
	TickTime     []time.Duration `json:"-"`
	KeepTickTime bool            `json:"-"`
}

type lastDeparture struct {
	callsign, cwt string
	srs           policy.SRS
	roll          time.Time
	end           string
	crossed       bool
	airborne      bool
}

type promise struct {
	nodes []string
	until time.Time
}

// AI is the prefix of the names of AI controllers.
const AI = "ai:"

// New starts a session with everybody at their stands.
func New(cfg Config) (*Session, error) {
	if cfg.Role == "" {
		cfg.Role = policy.RoleController
	}
	s := &Session{Cfg: cfg, PushControl: cfg.PushControl, tugs: map[string][]time.Time{}, F: cfg.Facility, Air: cfg.Air, Log: event.NewLog(), Channels: map[string]*radio.Channel{},
		Start: cfg.Air.Now(), flights: map[string]*Flight{}, nextID: 1, rng: rand.New(rand.NewPCG(cfg.Seed, 0xa7c)),
		last: map[string]*lastDeparture{}, hooks: map[int]func(string){}, aiBusy: map[string]time.Time{},
		promised: map[string]promise{}, cockpits: map[string]*Cockpit{},
		Eyes: newEyes(cfg.Facility, cfg.Seed), told: map[string]bool{}, noted: map[int]string{}, asked2: map[string]time.Time{}, asks2: map[string]int{}, unseen: map[string]time.Time{},
		radars: cfg.Facility.Radars(), offered: map[string]time.Time{}, inside: map[string]string{}, astray: map[string]time.Time{}}
	s.Surf = ground.New(s.F, s.Start, s.surfaceNotice)

	var ps []coord.Position
	for _, p := range s.F.Positions {
		ps = append(ps, coord.Position{ID: p.ID, Kind: p.Kind, Staff: AI + p.ID})
		s.Channels[p.ID] = &radio.Channel{Name: p.ID, Types: s.Types}
	}
	s.Board = coord.New(ps, func(n coord.Notice) { s.log(n.Type, event.SourceSystem, "", n.Entity, n.Data) })
	began := map[string]string{"seed": strconv.FormatUint(cfg.Seed, 10), "mode": string(cfg.Mode), "fictional": strconv.FormatBool(s.F.Fictional)}
	if cfg.Rules != "" {
		began["rules"] = cfg.Rules
	}
	s.log("session.started", event.SourceSystem, cfg.Player, s.F.ID, began)
	for _, p := range ps {
		s.log("position.opened", event.SourceSystem, "", p.ID, map[string]string{"staff": p.Staff})
	}
	if cfg.Player != "" && len(cfg.Positions) > 0 {
		if err := s.signOn(cfg.Player, cfg.Positions); err != nil {
			return nil, err
		}
	}
	s.Air.SetLandings(s.mayLand, s.landed)
	s.Air.SetHearing(s.hears)
	s.chosen = cfg.Flow
	s.chooseFlow()
	s.takeDepartures()
	return s, nil
}

func (s *Session) signOn(who string, positions []string) error {
	if err := policy.MayCommand(s.Cfg.Role); err != nil {
		return err
	}
	var ch []coord.Change
	for _, p := range positions {
		ch = append(ch, coord.Change{Position: p, Staff: who})
	}
	if ad, err := policy.For(s.Cfg.Mode); err == nil && ad.TopDown() {
		// The positions below come along, until somebody opens them.
		rank := map[string]int{"delivery": 0, "ground": 1, "tower": 2}
		top := -1
		into := ""
		for _, p := range positions {
			q := s.F.Position(p)
			if q == nil {
				continue
			}
			if r, ok := rank[q.Kind]; ok && r > top {
				top, into = r, p
			}
		}
		for _, q := range s.F.Positions {
			if r, ok := rank[q.Kind]; ok && r < top && !slices.Contains(positions, q.ID) && !s.served(q.ID) {
				ch = append(ch, coord.Change{Position: q.ID, Into: into})
			}
		}
	}
	return s.Board.Reconfigure(ch)
}

func (s *Session) Now() time.Time { return s.Surf.Now }

func (s *Session) log(typ string, src event.Source, actor, entity string, data map[string]string, causes ...uint64) event.Event {
	return s.Log.Append(event.Event{Time: s.Now(), Type: typ, Source: src, Actor: actor, Entity: entity, Data: data, Causes: causes})
}

func (s *Session) sourceOf(who string) event.Source {
	if strings.HasPrefix(who, AI) {
		return event.SourceAI
	}
	return event.SourcePlayer
}

func (s *Session) Flight(callsign string) *Flight { return s.flights[callsign] }

// Flights returns the flights in callsign order.
func (s *Session) Flights() []*Flight {
	fs := make([]*Flight, 0, len(s.order))
	for _, c := range s.order {
		fs = append(fs, s.flights[c])
	}
	return fs
}

func (s *Session) addFlight(f *Flight) {
	f.ID = fmt.Sprintf("F%05d", s.nextID)
	s.nextID++
	f.Created, f.tuned = s.Now(), s.Now()
	if f.Crew.ID == "" { // the world does not know who flies it
		f.Crew.ID, f.Crew.Traits = "C"+f.ID[1:], pilot.NewTraits(s.rng)
	}
	f.Crew.Callsign = f.Callsign
	f.Crew.Traits = s.stranger(f.Callsign, f.Crew.Traits)
	s.flights[f.Callsign] = f
	i, _ := slices.BinarySearch(s.order, f.Callsign)
	s.order = slices.Insert(s.order, i, f.Callsign)
}

func (s *Session) removeFlight(f *Flight, why string) {
	s.log("flight.ended", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "reason": why})
	s.Board.Drop(f.Callsign)
	s.Surf.Remove(f.Callsign)
	for _, c := range s.Channels {
		c.Drop(f.Callsign)
	}
	delete(s.flights, f.Callsign)
	delete(s.promised, f.Callsign)
	s.order = slices.DeleteFunc(s.order, func(c string) bool { return c == f.Callsign })
}

// position returns the facility's position of a kind, or "".
func (s *Session) position(kind string) string {
	if p := s.F.PositionOf(kind); p != nil {
		return p.ID
	}
	return ""
}

// radarPosition is the position whose controller has the radar, or "".
func (s *Session) radarPosition() string {
	if p := s.F.Radar(); p != nil {
		return p.ID
	}
	return ""
}

// first returns the first position that exists of several kinds.
func (s *Session) first(kinds ...string) string {
	for _, k := range kinds {
		if p := s.position(k); p != "" {
			return p
		}
	}
	return ""
}

func (s *Session) kindOf(position string) string {
	if p := s.F.Position(position); p != nil {
		return p.Kind
	}
	return ""
}

// Step advances everything by one second.
func (s *Session) Step() {
	began := time.Now() // for the benchmark only; nothing depends on it
	s.Air.Step()
	s.Surf.Step(time.Second)
	s.metrics.Ticks++
	if s.Cfg.World != nil {
		s.Cfg.World.Tick(s.Now())
	}

	s.takeDepartures()
	s.track()
	s.watch()
	if s.metrics.Ticks%look == 0 {
		s.flightDecks()
	}
	s.followUp()
	for _, id := range s.Board.IDs() {
		c := s.Channels[id]
		since, down := s.keyed[s.Board.Staff(id)]
		c.Held = down && s.Now().Sub(since) < keyLimit
		if t := c.Step(s.Now(), s.chance); t != nil {
			s.heard(*t)
		}
	}
	s.rampWork()
	s.paperwork()
	s.field()
	s.pattern()
	s.crews()
	s.Board.ExpireAfter(90*time.Second, s.Now())
	s.Board.ExpireCalls(s.Now())
	s.expects()
	s.controllers()
	if s.metrics.Ticks%5 == 0 {
		s.separation()
	}
	if s.metrics.Ticks%5 == 0 {
		s.sectors()
		s.listens()
	}
	if s.metrics.Ticks%60 == 0 {
		s.spacing()
		s.releasing()
		s.staffing()
	}
	if s.metrics.Ticks%20 == 0 {
		s.network()
		s.gateWork()
	}
	if s.metrics.Ticks%60 == 30 {
		s.flowNews()
	}
	if s.metrics.Ticks%300 == 0 {
		s.chooseFlow()
	}
	if s.metrics.KeepTickTime {
		s.metrics.TickTime = append(s.metrics.TickTime, time.Since(began))
	}
}

func (s *Session) chance(p float64) bool { return s.rng.Float64() < p }

func newRand(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0xc4e)) }

// Run steps for a time.
func (s *Session) Run(d time.Duration) {
	for range int(d / time.Second) {
		s.Step()
	}
}

// chooseFlow picks the runway configuration with the most headwind.
func (s *Session) chooseFlow() {
	if len(s.F.Flows) == 0 {
		return
	}
	w := s.Air.Weather()
	best, bestWind, nowWind := s.flow, -1000.0, -1000.0
	for _, fl := range s.F.Flows {
		h := 1000.0
		for _, r := range s.open(fl.Arrivals) {
			if rw, end := s.F.Runway(r); rw != nil {
				h = min(h, headwind(rw.Ends[end].TrueHdg, w))
			}
		}
		if h == 1000 {
			continue // closed
		}
		if fl.ID == s.flow {
			nowWind = h
		}
		if h > bestWind {
			best, bestWind = fl.ID, h
		}
	}
	// Turning an airport around costs everybody time, so it takes more than a
	// knot or two.
	if s.flow != "" && nowWind > -1000 && (bestWind < nowWind+4 || nowWind > 3) {
		best = s.flow
	}
	if s.chosen != "" {
		for _, fl := range s.F.Flows {
			if fl.ID == s.chosen && len(s.open(fl.Arrivals)) > 0 {
				best = s.chosen
			}
		}
	}
	defer s.information()
	was := s.flow
	s.flow = best
	landing := ""
	for _, fl := range s.F.Flows {
		if fl.ID == best {
			rs := s.landingOrder(s.open(fl.Arrivals), w)
			if landing = strings.Join(rs, ","); landing != s.landing || was == "" {
				s.landing = landing
				s.Air.SetLanding(rs)
			}
		}
	}
	if best == was {
		return
	}
	if was != "" {
		s.turned = s.Now()
	}
	// Whoever has not been told a runway yet gets a new one.
	for _, f := range s.Flights() {
		if a := s.Surf.Get(f.Callsign); a != nil && f.Departure && (a.Phase == ground.AtStand || a.Phase == ground.Pushing || a.Phase == ground.Pushed) {
			s.toFlow(f)
		}
	}
	s.log("runway.flow", event.SourceSystem, "", s.F.ID, map[string]string{"flow": best, "metar": w.METAR})
}

// decide sets the runway configuration by hand, or leaves it to the wind
// again. Landing with much tailwind is noted (7210.3FF 10-1-6).
func (s *Session) decide(in Input) error {
	i := slices.IndexFunc(s.F.Flows, func(f facility.Flow) bool { return f.ID == in.To })
	if in.To != "" && i < 0 {
		return fmt.Errorf("no runway configuration %q", in.To)
	}
	if in.To != "" {
		rs := s.open(s.F.Flows[i].Arrivals)
		if len(rs) == 0 {
			return fmt.Errorf("the runways of %s are closed", in.To)
		}
		tail := 1000.0
		for _, r := range rs {
			rw, end := s.F.Runway(r)
			tail = min(tail, -headwind(rw.Ends[end].TrueHdg, s.Air.Weather()))
		}
		if tail > 7 {
			s.find(policy.Finding{Rule: "active-runway", Severity: policy.Advisory, Text: fmt.Sprintf("%s was chosen with %.0f knots of tailwind", in.To, tail)}, in.Who, s.first("tower"), "", 0)
		}
	}
	s.chosen = in.To
	s.chooseFlow()
	s.log("runway.decided", s.sourceOf(in.Who), in.Who, s.F.ID, map[string]string{"flow": in.To, "reason": in.Text})
	return nil
}

// combined reports whether the tower position has other functions with it.
func (s *Session) combined() bool {
	tw := s.position("tower")
	for id, p := range s.Board.Positions {
		if tw != "" && p.Into == tw && s.kindOf(id) != "tower" && s.kindOf(id) != "center" {
			return true
		}
	}
	return false
}

// open leaves out the runways that are closed.
func (s *Session) open(runways []string) []string {
	return slices.DeleteFunc(slices.Clone(runways), func(r string) bool { return s.Surf.Closed(s.pair(r)) != "" })
}

// takeDepartures creates a flight for each departure that the airborne
// simulation has filed.
func (s *Session) takeDepartures() {
	for _, d := range s.Air.Departures() {
		if o := s.flights[d.Callsign]; o != nil && (o.Departure || o.Phase != Parked) {
			continue
		}
		f := &Flight{Callsign: d.Callsign, Telephony: d.Telephony, Type: d.Type, CWT: d.CWT, SRS: d.SRS, Origin: s.F.ID, Dest: d.Dest,
			Departure: true, Phase: Preflight, Filed: d, Runway: d.Runway}
		if s.Cfg.World != nil {
			s.Cfg.World.Departure(f)
		}
		s.ramp(f)
		s.toFlow(f)
		if !s.park(f) {
			continue // no stand is free yet; it is tried again next second
		}
		s.addFlight(f)
		s.files(f)
		s.log("flight.filed", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "dest": f.Dest, "type": f.Type,
			"stand": f.Stand, "tail": f.Tail, "leg": f.Leg})
		must(s.Board.Assume(f.Callsign, s.first("delivery", "ground")))
	}
}

// toFlow gives a departure the runway in use, the one more into the wind if
// there are several, unless it has one of them already. After a turn of the
// wind it stays on the same strip if that is parallel to the best one and about
// as good: parallel runways share the departures as before.
func (s *Session) toFlow(f *Flight) {
	offered := s.Air.DepartureRunways()
	for _, fl := range s.F.Flows {
		if fl.ID != s.flow || slices.Contains(fl.Departures, f.Runway) {
			continue
		}
		w := s.Air.Weather()
		rs := s.landingOrder(s.open(fl.Departures), w)
		if i := slices.IndexFunc(rs, func(r string) bool { return s.pair(r) == s.pair(f.Runway) }); i > 0 {
			hdg := func(r string) float64 { rw, end := s.F.Runway(r); return rw.Ends[end].TrueHdg }
			// Not one that crosses the best one: that may be where they land.
			if math.Abs(facility.Turned(hdg(rs[0]), hdg(rs[i]))) < 15 && headwind(hdg(rs[i]), w) > headwind(hdg(rs[0]), w)-3 {
				own := rs[i]
				rs = slices.Insert(slices.Delete(rs, i, i+1), 0, own)
			}
		}
		for _, r := range rs {
			if slices.Contains(offered, r) && s.Air.AssignRunway(f.Callsign, r) == nil {
				f.Runway = r
				return
			}
		}
	}
}

// park puts a departure at a stand: where its aircraft already is, if it came
// in earlier, or else a free one.
func (s *Session) park(f *Flight) bool {
	if o := s.flights[f.Callsign]; o != nil {
		// A private aircraft keeps its callsign when it leaves again. It is
		// put back at the same stand.
		f.Stand = o.Stand
		s.log("flight.turnaround", event.SourceWorld, "", f.Callsign, map[string]string{"from": o.Callsign, "tail": f.Tail, "stand": o.Stand})
		s.removeFlight(o, "leaves again")
		_, err := s.Surf.Park(f.Callsign, f.Type, f.CWT, f.Stand)
		must(err)
		return true
	}
	if f.Tail != "" {
		for _, o := range s.Flights() {
			if o.Tail == f.Tail && o.Phase != Parked {
				return false // it has not arrived yet
			}
			if o.Tail == f.Tail {
				stand := o.Stand
				if s.Surf.Rename(o.Callsign, f.Callsign) != nil {
					return false
				}
				s.Eyes.Rename(o.Callsign, f.Callsign)
				f.Stand = stand
				s.log("flight.turnaround", event.SourceWorld, "", f.Callsign, map[string]string{"from": o.Callsign, "tail": f.Tail, "stand": stand})
				s.removeFlight(o, "turned around as "+f.Callsign)
				return true
			}
		}
	}
	f.Stand = s.gateFor(f)
	if f.Stand == "" {
		return false
	}
	_, err := s.Surf.Park(f.Callsign, f.Type, f.CWT, f.Stand)
	return err == nil
}

// ramp says which part of the airport a flight parks on.
func (s *Session) ramp(f *Flight) {
	if f.Area == "" && s.Cfg.Area != nil {
		f.Area = s.Cfg.Area(f.Callsign)
	}
}

// freeStand finds a stand in an area, or anywhere if it is full. When the
// whole airport is, the aircraft that has been parked longest is towed away.
func (s *Session) freeStand(typ, area string) string {
	if st := s.Surf.FreeStandFor(typ, area); st != "" {
		return st
	}
	var oldest *Flight
	for _, f := range s.Flights() {
		if f.Phase == Parked && (area == "" || f.Area == area || s.F.Node(f.Stand).Area == area) && (oldest == nil || f.In.Before(oldest.In)) {
			oldest = f
		}
	}
	if oldest != nil && s.Now().Sub(oldest.In) > 20*time.Minute {
		st := oldest.Stand
		s.removeFlight(oldest, "towed to remote parking")
		return st
	}
	return s.Surf.FreeStandFor(typ, "")
}

func must(err error) {
	if err != nil {
		panic(err) // an invariant of the engine, not something a user can cause
	}
}

// byRequest sorts flights by when they last asked for something.
func byRequest(fs []*Flight) {
	slices.SortStableFunc(fs, func(a, b *Flight) int {
		return cmp.Or(a.RequestAt.Compare(b.RequestAt), strings.Compare(a.Callsign, b.Callsign))
	})
}
