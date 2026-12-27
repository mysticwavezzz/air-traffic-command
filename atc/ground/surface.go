package ground

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// Phase is what an aircraft on the surface is doing.
type Phase string

const (
	AtStand    Phase = "at_stand"
	Pushing    Phase = "pushing"
	Pushed     Phase = "pushed"        // off the stand, waiting for a taxi clearance
	Taxiing    Phase = "taxiing"       // has a route and is following it
	HoldShort  Phase = "holding_short" // stopped at a hold point without authorization to go on
	LinedUp    Phase = "lined_up"
	Rolling    Phase = "takeoff_roll"
	Landing    Phase = "landing_roll"
	OffRunway  Phase = "clear_of_runway" // landed and exited, waiting for a taxi clearance
	Stationary Phase = "stopped"         // reached the end of a route that is not a stand or a runway
)

// Use is why an aircraft may be on a runway.
type Use string

const (
	Cross   Use = "cross"
	LineUp  Use = "line_up"
	Takeoff Use = "takeoff"
	Land    Use = "land"
	Vacate  Use = "vacate"
)

const (
	knot         = 1.68781 // feet per second
	taxiAccel    = 2.5     // ft/s^2
	taxiBrake    = 3.5
	landingBrake = 8.5
	firmly       = 1.4 // times that, when there is a reason to
	takeoffAccel = 6.5
	exitSpeed    = 18 * knot
	fastExit     = 30 * knot
	rampSpeed    = 8 * knot
	turnSpeed    = 11 * knot
	pushSpeed    = 2.5 * knot
	inTheWay     = 120.0 // of those on a taxiway, when that close to it
	followGap    = 200.0 // feet between the reference points of taxiing aircraft
	sideGap      = 90.0  // the same for one that is beside the path
	conflictTime = 60 * time.Second
)

// Aircraft is one aircraft on the surface.
type Aircraft struct {
	Callsign string   `json:"callsign"`
	Type     string   `json:"type"`
	CWT      string   `json:"cwt,omitempty"`
	Phase    Phase    `json:"phase"`
	Stand    string   `json:"stand,omitempty"`
	Tail     string   `json:"tail,omitempty"`   // where its tail is to point after the pushback, in words
	Runway   string   `json:"runway,omitempty"` // runway end it departs from or landed on
	Path     []string `json:"path,omitempty"`
	Leg      int      `json:"leg"`      // the aircraft is between Path[Leg] and Path[Leg+1]
	Along    float64  `json:"along_ft"` // feet past Path[Leg]
	Speed    float64  `json:"speed_fps"`
	Heading  float64  `json:"heading_true"`
	Held     bool     `json:"held,omitempty"` // told to hold position

	// Yield is the aircraft that it was told to wait for or to follow, and
	// HoldAt the taxiway that it was told to hold short of.
	Yield      string    `json:"yield,omitempty"`
	YieldSince time.Time `json:"yield_since,omitzero"`
	HoldAt     string    `json:"hold_at,omitempty"`
	Hurry      bool      `json:"hurry,omitempty"` // told to expedite
	Firm       bool      `json:"firm,omitempty"`  // it brakes firmly, to leave the runway before an exit that is taken

	// MaxTaxi is how fast the crew taxis, in feet per second.
	MaxTaxi float64 `json:"max_taxi_fps"`
	// Grants holds the runways the aircraft may enter, and why.
	Grants map[string]Use `json:"grants,omitempty"`
	// ExitVia is the taxiway the controller asked a landing aircraft to use.
	ExitVia string `json:"exit_via,omitempty"`
	// Toward is where a landing aircraft will park.
	Toward string `json:"toward,omitempty"`

	// Blocked is why the aircraft will have to stop: no_authorization,
	// runway_occupied or traffic. BlockedBy is the runway or the aircraft.
	Blocked      string    `json:"blocked,omitempty"`
	BlockedBy    string    `json:"blocked_by,omitempty"`
	BlockedSince time.Time `json:"blocked_since,omitzero"`
	PhaseSince   time.Time `json:"phase_since"`

	// Aside is how far right of the taxi line it is on a ramp, in feet.
	// Around is the aircraft that it is marshalled around.
	// Boxes are the junctions on a ramp that it has reserved.
	Boxes      []string `json:"boxes,omitempty"`
	Aside      float64  `json:"aside_ft,omitempty"`
	Around     string   `json:"around,omitempty"`
	AroundSide float64  `json:"around_side_ft,omitempty"`
	Out        []string `json:"out,omitempty"` // the way ground plans for it once it has been pushed back
	// In is how one that is landing is going to get from its exit to where it
	// parks. Others see it coming.
	In          []string  `json:"in,omitempty"`
	Back        float64   `json:"back,omitempty"`        // feet that a tug still pushes it back the way it came
	AroundSince time.Time `json:"around_since,omitzero"` // when that began, or was given up
	// Near is somebody whom it stops for so as not to touch them, since NearSince.
	Near      string    `json:"near,omitempty"`
	NearSince time.Time `json:"near_since,omitzero"`
	// Past is somebody whom it creeps past with a look at the wingtips.
	Past      string    `json:"past,omitempty"`
	PastSince time.Time `json:"past_since,omitzero"`
	// Tangled is since when it has been in a circle of ones that wait for each other.
	Tangled time.Time `json:",omitzero"`

	// P is where the aircraft is. While External is set, the airborne
	// simulation moves it.
	P facility.Point `json:"p,omitzero"`
	// Lag is how far its middle is behind Along on its way, Tow the way it is
	// pushed back, tail first, and Tug the heading that a tug turns it to; see
	// pose.go.
	Lag      float64          `json:"lag_ft,omitempty"`
	Tow      []facility.Point `json:"tow,omitempty"`
	Pull     bool             `json:"pull,omitempty"` // the tug takes it back to its stand and waits there
	Tug      *float64         `json:"tug,omitempty"`
	External bool             `json:"external,omitempty"`
	prev     facility.Point
	warned   bool
}

// Node returns the node the aircraft is at or last passed.
func (a *Aircraft) Node() string {
	if len(a.Path) == 0 {
		return a.Stand
	}
	return a.Path[min(a.Leg, len(a.Path)-1)]
}

// next returns the node ahead, or "".
func (a *Aircraft) next() string {
	if a.Leg+1 < len(a.Path) {
		return a.Path[a.Leg+1]
	}
	return ""
}

// Token records that an aircraft occupies a runway.
type Token struct {
	Callsign string    `json:"callsign"`
	Use      Use       `json:"use"`
	Since    time.Time `json:"since"`
}

// Notice is something that happened on the surface.
type Notice struct {
	Type     string
	Callsign string
	Data     map[string]string
}

// Surface is the state of an airport's ground.
type Surface struct {
	F      *facility.Facility
	Now    time.Time
	Notify func(Notice)

	aircraft map[string]*Aircraft
	order    []string // callsigns, sorted; every iteration uses it
	tokens   map[string][]Token
	dense    bool              // see ramp.go
	closed   map[string]string // closed runway or taxiway -> reason
}

func New(f *facility.Facility, now time.Time, notify func(Notice)) *Surface {
	if notify == nil {
		notify = func(Notice) {}
	}
	return &Surface{F: f, Now: now, Notify: notify, aircraft: map[string]*Aircraft{},
		tokens: map[string][]Token{}, closed: map[string]string{}, dense: isDense(f)}
}

func (s *Surface) notify(typ string, a *Aircraft, kv ...string) {
	d := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		d[kv[i]] = kv[i+1]
	}
	s.Notify(Notice{typ, a.Callsign, d})
}

func (s *Surface) setPhase(a *Aircraft, p Phase) {
	if a.Phase != p {
		a.Phase, a.PhaseSince = p, s.Now
		s.notify("surface."+string(p), a, "node", a.Node(), "runway", a.Runway)
	}
}

func (s *Surface) Get(callsign string) *Aircraft { return s.aircraft[callsign] }

// All returns the aircraft in callsign order.
func (s *Surface) All() []*Aircraft {
	all := make([]*Aircraft, 0, len(s.order))
	for _, c := range s.order {
		all = append(all, s.aircraft[c])
	}
	return all
}

func (s *Surface) add(a *Aircraft) error {
	if s.aircraft[a.Callsign] != nil {
		return fmt.Errorf("%w: %s", ErrDuplicate, a.Callsign)
	}
	if a.MaxTaxi == 0 {
		a.MaxTaxi = 18 * knot
	}
	a.Grants = map[string]Use{}
	s.aircraft[a.Callsign] = a
	i, _ := slices.BinarySearch(s.order, a.Callsign)
	s.order = slices.Insert(s.order, i, a.Callsign)
	return nil
}

// Restore puts back an aircraft that was saved, with its runway tokens.
func (s *Surface) Restore(a Aircraft) error {
	grants := a.Grants
	if err := s.add(&a); err != nil {
		return err
	}
	for r, u := range grants {
		a.Grants[r] = u
	}
	if !s.mend(&a) {
		s.aircraft[a.Callsign] = nil
		delete(s.aircraft, a.Callsign)
		s.order = slices.DeleteFunc(s.order, func(c string) bool { return c == a.Callsign })
		return fmt.Errorf("%w: the way of %s", ErrUnknownPlace, a.Callsign)
	}
	if a.P == (facility.Point{}) || len(a.Path) == 0 && !a.External {
		s.settle(&a) // saved before there was more than the line to follow
	}
	a.prev = a.P
	for _, r := range s.occupying(&a) {
		s.take(r, &a, a.Grants[r])
	}
	return nil
}

// mend fits a saved path to the map, which may have been corrected since:
// places that are no longer next to each other are joined the shortest way,
// and those that are gone are left out. It reports whether anything is left.
func (s *Surface) mend(a *Aircraft) bool {
	if len(a.Path) == 0 {
		return s.F.Node(a.Stand) != nil
	}
	if i := slices.IndexFunc(a.Path, func(n string) bool { return s.F.Node(n) == nil }); i >= 0 {
		var kept []string
		leg := 0
		for i, n := range a.Path {
			if s.F.Node(n) != nil {
				kept = append(kept, n)
			}
			if i == a.Leg {
				leg = max(0, len(kept)-1)
			}
		}
		if len(kept) == 0 {
			return false
		}
		a.Path, a.Leg, a.Along, a.P = kept, leg, 0, facility.Point{}
	}
	if a.Stand != "" && s.F.Node(a.Stand) == nil {
		a.Stand = ""
	}
	path, leg := a.Path[:1:1], a.Leg
	for i, n := range a.Path[1:] {
		if i == a.Leg {
			leg = len(path) - 1
		}
		if s.F.EdgeBetween(a.Path[i], n) != nil {
			path = append(path, n)
		} else if r, err := FindRoute(s.F, a.Path[i], n, Options{}); err == nil {
			path = append(path, r.Nodes[1:]...)
		} else {
			path = append(path[:len(path):len(path)], n)
			break
		}
	}
	if a.Leg >= len(a.Path)-1 {
		leg = len(path) - 1
	}
	a.Path, a.Leg = path, leg
	if n := a.next(); n == "" {
		a.Along = 0
	} else if e := s.F.EdgeBetween(a.Node(), n); e != nil {
		a.Along = max(0, min(a.Along, e.Length-1))
	}
	return true
}

// Remove takes an aircraft off the surface and releases what it holds.
func (s *Surface) Remove(callsign string) {
	if a := s.aircraft[callsign]; a != nil {
		s.releaseExcept(a, nil)
		delete(s.aircraft, callsign)
		s.order = slices.DeleteFunc(s.order, func(c string) bool { return c == callsign })
	}
}

// Rename changes an aircraft's callsign, as when it turns around as another
// flight. The aircraft itself stays where it is.
func (s *Surface) Rename(old, callsign string) error {
	a := s.aircraft[old]
	if a == nil {
		return ErrUnknown
	}
	if s.aircraft[callsign] != nil {
		return fmt.Errorf("%w: %s", ErrDuplicate, callsign)
	}
	s.Remove(old)
	a.Callsign = callsign
	return s.add(a)
}

// StandFree reports whether nobody is at a stand or on the way to it.
func (s *Surface) StandFree(stand string) bool {
	return !slices.ContainsFunc(s.All(), func(a *Aircraft) bool {
		return a.Stand == stand
	})
}

// FreeStand returns the first free stand in an area, or "".
func (s *Surface) FreeStand(area string) string { return s.FreeStandFor("", area) }

// FreeStandFor returns the first free stand in an area that an aircraft of a
// type has room on, or the first free one if none does.
func (s *Surface) FreeStandFor(typ, area string) string {
	any := ""
	for _, n := range s.F.Parking() {
		if (area == "" || n.Area == area) && s.StandFree(n.ID) {
			if typ == "" || s.Fits(n.ID, typ) {
				return n.ID
			}
			if any == "" {
				any = n.ID
			}
		}
	}
	return any
}

// Park adds an aircraft at a stand.
func (s *Surface) Park(callsign, typ, cwt, stand string) (*Aircraft, error) {
	n := s.F.Node(stand)
	if n == nil || n.Kind != facility.KindParking {
		return nil, fmt.Errorf("%w: stand %s", ErrUnknownPlace, stand)
	}
	if !s.StandFree(stand) {
		return nil, fmt.Errorf("%w: %s", ErrStandInUse, stand)
	}
	a := &Aircraft{Callsign: callsign, Type: typ, CWT: cwt, Phase: AtStand, Stand: stand, Heading: s.F.Facing(stand), P: n.P, prev: n.P, PhaseSince: s.Now}
	return a, s.add(a)
}

// Push starts the pushback of a parked aircraft onto its ramp.
func (s *Surface) Push(callsign string) error { return s.PushTo(callsign, "") }

// DepartureNode returns the node where a departure from the runway end lines
// up: the end itself, or the intersection with a taxiway.
func (s *Surface) DepartureNode(end, taxiway string) (string, error) {
	r, i := s.F.Runway(end)
	if r == nil || i < 0 {
		return "", fmt.Errorf("%w: runway %s", ErrUnknownPlace, end)
	}
	if taxiway == "" {
		return r.Ends[i].Node, nil
	}
	nodes := slices.Clone(r.Nodes)
	if i == 1 {
		slices.Reverse(nodes)
	}
	best, turn := "", 0.0
	for _, n := range nodes {
		on := s.downRunway(end, n)
		for _, arc := range s.F.Arcs(n) {
			if arc.Edge.Kind != facility.EdgeProtected || arc.Edge.Name != taxiway || on == "" {
				continue
			}
			// Where a taxiway leads onto the runway both ways there is a
			// place for each.
			if c := s.F.Corner(arc.To, n, on); best == "" || math.Abs(c.Turn) < turn-20 {
				best, turn = n, math.Abs(c.Turn)
			}
		}
	}
	if best != "" {
		return best, nil
	}
	return "", fmt.Errorf("%w: %s does not meet runway %s", ErrBadTaxiway, taxiway, end)
}

// origin returns the node an aircraft's next route starts from, and the node
// behind it.
func (a *Aircraft) origin() (from, behind string) {
	if a.next() != "" && a.Along > 0 {
		return a.next(), a.Path[a.Leg]
	}
	if a.Leg > 0 {
		return a.Node(), a.Path[a.Leg-1]
	}
	return a.Node(), ""
}

// Taxi gives an aircraft a route to a node. It keeps moving if it already
// is: the new route starts at the next node ahead.
func (s *Surface) Taxi(callsign, to string, opt Options) (Route, error) {
	a := s.aircraft[callsign]
	if a == nil {
		return Route{}, ErrUnknown
	}
	switch a.Phase {
	case Pushed, Taxiing, HoldShort, OffRunway, Stationary:
	default:
		return Route{}, fmt.Errorf("%w: %s is %s", ErrWrongPhase, callsign, a.Phase)
	}
	from, behind := a.origin()
	stuck := s.gridlocked(a) && a.Speed == 0 && a.Tug == nil
	if !stuck {
		s.orient(a, behind, &opt)
	}
	if s.closed != nil {
		inner := opt.Penalty
		opt.Penalty = func(x, y string) float64 {
			if e := s.F.EdgeBetween(x, y); e != nil && e.Name != "" && s.closed[e.Name] != "" {
				return -1
			}
			if inner != nil {
				return inner(x, y)
			}
			return 0
		}
	}
	r, err := FindRoute(s.F, from, to, opt)
	if err != nil {
		return Route{}, err
	}
	// The place behind it stays, for the curve it is on and the runway that
	// its tail may still be on.
	before := func(i int) []string {
		if i < 0 || i >= len(a.Path) || s.F.Node(a.Path[i]).Kind == facility.KindParking {
			return nil
		}
		return []string{a.Path[i]}
	}
	leg := 0
	turned := false
	if a.next() != "" && a.Along > 0 {
		b := before(a.Leg - 1)
		leg = len(b)
		turned = len(r.Nodes) > 1 && r.Nodes[1] == a.Path[a.Leg]
		a.Path = append(append(b, a.Path[a.Leg]), r.Nodes...)
	} else {
		b := before(a.Leg - 1)
		if len(b) > 0 && len(r.Nodes) > 1 && r.Nodes[1] == b[0] {
			b, turned = nil, true
		}
		leg = len(b)
		a.Path, a.Along = append(b, r.Nodes...), 0
	}
	a.Leg, a.Tow = leg, nil
	a.Held, a.Yield, a.HoldAt, a.Hurry = false, "", "", false
	clear(a.Grants)
	for _, rwy := range s.on(a) {
		a.Grants[rwy] = Vacate // it is on one already and may leave it
	}
	if n := s.F.Node(to); n.Kind == facility.KindParking {
		a.Stand, a.Runway = to, ""
	} else {
		a.Stand = ""
	}
	s.setPhase(a, Taxiing)
	s.find(a)
	if turned && stuck {
		s.turnaround(a)
	}
	return r, nil
}

// orient tells a route which way an aircraft points: nobody turns around on a
// taxiway.
func (s *Surface) orient(a *Aircraft, behind string, opt *Options) {
	if a.Phase == Pushed || behind == "" {
		opt.Nose, opt.Pointed = a.Heading, true
		return
	}
	opt.Behind = behind
}

// PlanTaxi returns the route Taxi would give, without giving it.
func (s *Surface) PlanTaxi(callsign, to string, opt Options) (Route, error) {
	a := s.aircraft[callsign]
	if a == nil {
		return Route{}, ErrUnknown
	}
	from, behind := a.origin()
	if a.Phase != AtStand && a.Phase != Pushing {
		s.orient(a, behind, &opt)
	}
	return FindRoute(s.F, from, to, opt)
}

// Opposing returns the taxiing aircraft that would meet a route head-on,
// other than the callsign it is for.
func (s *Surface) Opposing(callsign string, nodes []string) []string {
	var who []string
	for _, o := range s.All() {
		if o.Callsign == callsign || o.Phase == Pushing || o.Phase == Rolling || o.Phase == Landing {
			continue
		}
		for i := o.Leg; i+1 < len(o.Path); i++ {
			e := s.F.EdgeBetween(o.Path[i], o.Path[i+1])
			if e == nil || e.Kind == facility.EdgeRamp {
				continue
			}
			if j := slices.Index(nodes, o.Path[i+1]); j >= 0 && j+1 < len(nodes) && nodes[j+1] == o.Path[i] {
				who = append(who, o.Callsign)
				break
			}
		}
	}
	return who
}

// HoldPosition stops an aircraft where it is, or lets it go on.
func (s *Surface) HoldPosition(callsign string, hold bool) error {
	a := s.aircraft[callsign]
	if a == nil {
		return ErrUnknown
	}
	switch a.Phase {
	case Taxiing, HoldShort, Pushing, LinedUp:
		if a.Held = hold; !hold {
			a.HoldAt = ""
		}
		return nil
	}
	return ErrWrongPhase
}

// Authorize lets an aircraft use a runway. For a takeoff or a line up,
// runway is the end it departs from and it must be the end of its route; for
// a crossing it may be either the end or the pair. A closed runway can still
// be crossed.
func (s *Surface) Authorize(callsign, runway string, use Use) error {
	a := s.aircraft[callsign]
	if a == nil {
		return ErrUnknown
	}
	r, _ := s.F.Runway(runway)
	if r == nil {
		return fmt.Errorf("%w: runway %s", ErrUnknownPlace, runway)
	}
	if why := s.closed[r.ID]; why != "" && use != Cross {
		return fmt.Errorf("runway %s is closed: %s", r.ID, why)
	}
	switch use {
	case Cross:
		if !slices.Contains(Crossings(s.F, a.Path[min(a.Leg, len(a.Path)):]), r.ID) {
			return fmt.Errorf("%w: %s does not cross runway %s", ErrNotAtRunway, callsign, r.ID)
		}
	case LineUp, Takeoff:
		if a.Phase == LinedUp && use == Takeoff && a.Runway == runway {
			a.Grants[r.ID] = use
			return nil
		}
		last := ""
		if len(a.Path) > 0 {
			last = a.Path[len(a.Path)-1]
		}
		if on := RunwayAt(s.F, last); on != r || a.Runway != runway || (a.Phase != Taxiing && a.Phase != HoldShort) {
			return fmt.Errorf("%w: %s, runway %s", ErrNotAtRunway, callsign, runway)
		}
	}
	a.Grants[r.ID] = use
	return nil
}

// Revoke takes back an authorization that has not been used. It fails if the
// aircraft is on the runway already.
func (s *Surface) Revoke(callsign, runway string) error {
	a := s.aircraft[callsign]
	r, _ := s.F.Runway(runway)
	if a == nil || r == nil {
		return ErrUnknown
	}
	if a.Phase == LinedUp {
		a.Grants[r.ID] = LineUp
		return nil
	}
	if slices.Contains(s.occupying(a), r.ID) {
		return ErrWrongPhase
	}
	delete(a.Grants, r.ID)
	return nil
}

// Close takes a runway pair or a taxiway out of use; an empty reason reopens
// it.
func (s *Surface) Close(name, reason string) {
	if reason == "" {
		delete(s.closed, name)
	} else {
		s.closed[name] = reason
	}
}

func (s *Surface) Closed(name string) string { return s.closed[name] }

// Occupants returns who is on a runway.
func (s *Surface) Occupants(runway string) []Token {
	r, _ := s.F.Runway(runway)
	if r == nil {
		return nil
	}
	return slices.Clone(s.tokens[r.ID])
}

// Occupy notes that something else than an aircraft is on a runway, and Vacate
// that it has left.
func (s *Surface) Occupy(runway, name string) {
	if !slices.ContainsFunc(s.tokens[runway], func(t Token) bool { return t.Callsign == name }) {
		s.tokens[runway] = append(s.tokens[runway], Token{name, Cross, s.Now})
	}
}

func (s *Surface) Vacate(runway, name string) {
	s.tokens[runway] = slices.DeleteFunc(s.tokens[runway], func(t Token) bool { return t.Callsign == name })
}

// on lists the runways whose protected area the nose of an aircraft is in.
func (s *Surface) on(a *Aircraft) []string {
	if a.External {
		if r, _ := s.F.Runway(a.Runway); r != nil {
			return []string{r.ID}
		}
	}
	if len(a.Path) == 0 {
		return nil
	}
	if a.next() != "" && a.Along > 0 {
		if e := s.F.EdgeBetween(a.Path[a.Leg], a.next()); e != nil {
			return e.Protects
		}
		return nil
	}
	if r := RunwayAt(s.F, a.Node()); r != nil {
		return []string{r.ID}
	}
	return nil
}

// occupying lists the runways that any part of the aircraft keeps occupied:
// also those whose hold line its tail is not over yet.
func (s *Surface) occupying(a *Aircraft) []string {
	on := slices.Clone(s.on(a))
	switch a.Phase {
	case Taxiing, HoldShort, Landing:
	default:
		return on
	}
	if len(a.Path) == 0 || a.External {
		return on
	}
	tail := a.Along - a.Lag - classOf(a.Type).length/2
	for i := a.Leg - 1; i >= 0 && tail < -.5; i-- {
		e := s.F.EdgeBetween(a.Path[i], a.Path[i+1])
		if e == nil {
			break
		}
		if e.Kind == facility.EdgeProtected {
			for _, r := range e.Protects {
				if !slices.Contains(on, r) {
					on = append(on, r)
				}
			}
		}
		tail += e.Length
	}
	return on
}

// compatible reports whether two aircraft may be on a runway at once: those
// crossing may, and one may enter behind a departure that is rolling.
func (s *Surface) compatible(held Token, use Use) bool {
	if held.Use == Cross && use == Cross || use == Vacate {
		return true
	}
	if o := s.aircraft[held.Callsign]; o != nil && o.Phase == Rolling && (use == LineUp || use == Takeoff) {
		return true // it waits in position until the runway is clear; see move
	}
	return false
}

// holder returns who keeps an aircraft off a runway, or "".
func (s *Surface) holder(runway string, a *Aircraft, use Use) string {
	for _, t := range s.tokens[runway] {
		if t.Callsign != a.Callsign && !s.compatible(t, use) {
			return t.Callsign
		}
	}
	return ""
}

func (s *Surface) take(runway string, a *Aircraft, use Use) {
	i := slices.IndexFunc(s.tokens[runway], func(t Token) bool { return t.Callsign == a.Callsign })
	if i >= 0 {
		s.tokens[runway][i].Use = use
		return
	}
	s.tokens[runway] = append(s.tokens[runway], Token{a.Callsign, use, s.Now})
	s.notify("runway.occupied", a, "runway", runway, "use", string(use))
}

// releaseExcept gives up the tokens of the runways not in keep.
func (s *Surface) releaseExcept(a *Aircraft, keep []string) {
	for i := range s.F.Runways {
		r := s.F.Runways[i].ID
		if slices.Contains(keep, r) {
			continue
		}
		j := slices.IndexFunc(s.tokens[r], func(t Token) bool { return t.Callsign == a.Callsign })
		if j >= 0 {
			s.tokens[r] = slices.Delete(s.tokens[r], j, j+1)
			delete(a.Grants, r)
			s.notify("runway.released", a, "runway", r)
		}
	}
}

// mayEnter reports whether an aircraft may go from one node to the next, and
// if not, why.
func (s *Surface) mayEnter(a *Aircraft, from, to string) (reason, by string) {
	e := s.F.EdgeBetween(from, to)
	if e == nil || e.Kind != facility.EdgeProtected && e.Kind != facility.EdgeRunway {
		return "", ""
	}
	onto := RunwayAt(s.F, to)
	for _, r := range e.Protects {
		use, ok := a.Grants[r]
		if !ok && onto != nil && onto.ID != r {
			// The hold line guards a second runway that this path does not
			// go onto; the authorization for the first one covers it.
			use, ok = a.Grants[onto.ID]
			if ok && s.leadsOnto(a, to, r) {
				ok = false // it does later, with no line to wait at in between
			}
		}
		if !ok && slices.Contains(s.on(a), r) {
			use, ok = Vacate, true
		}
		if !ok {
			return "no_authorization", r
		}
		if who := s.holder(r, a, use); who != "" {
			return "runway_occupied", who
		}
	}
	return "", ""
}

// leadsOnto reports whether a way goes from a place on one runway straight on
// to another one.
func (s *Surface) leadsOnto(a *Aircraft, at, runway string) bool {
	i := slices.Index(a.Path, at)
	for i++; i > 0 && i < len(a.Path) && s.F.Node(a.Path[i]).Kind == facility.KindRunway; i++ {
		if r := RunwayAt(s.F, a.Path[i]); r != nil && r.ID == runway {
			return true
		}
	}
	return false
}

// Step advances every aircraft by dt.
func (s *Surface) Step(dt time.Duration) {
	s.Now = s.Now.Add(dt)
	if s.Now.Unix()%5 == 0 {
		s.untie()
	}
	for _, c := range slices.Clone(s.order) {
		if a := s.aircraft[c]; a != nil && !a.External {
			s.move(a, dt.Seconds())
		}
	}
}

func (s *Surface) move(a *Aircraft, dt float64) {
	a.prev = a.P
	switch a.Phase {
	case AtStand, Pushed, OffRunway, Stationary:
		return
	case Landing, Taxiing, HoldShort:
		if a.Back > 0 {
			s.backing(a, dt)
			return
		}
		if s.pivot(a, dt) {
			return
		}
		if a.next() == "" {
			s.finish(a, dt)
			return
		}
	case LinedUp:
		if r, _ := s.F.Runway(a.Runway); r != nil && a.Grants[r.ID] == Takeoff && !a.Held {
			// The crew does not roll at an aircraft it can see on the runway.
			if i := slices.IndexFunc(s.tokens[r.ID], func(t Token) bool { return t.Callsign != a.Callsign }); i >= 0 {
				s.stopped(a, "runway_occupied", s.tokens[r.ID][i].Callsign)
				return
			}
			s.setPhase(a, Rolling)
		}
		return
	case Rolling:
		s.roll(a, dt)
		return
	}
	if a.Held && a.Phase != Landing {
		a.Speed = max(0, a.Speed-taxiBrake*dt)
		if d := a.Speed * dt; d > 0 {
			s.advance(a, d, d)
		}
		return
	}

	if a.Phase == Pushing && s.pulled(a, dt) {
		return
	}
	s.creeping(a)
	s.steer(a, dt)
	s.reserve(a)
	stop, reason, by := s.stopDistance(a)
	if a.Phase == Landing && reason == "traffic" && s.otherExit(a, by) {
		stop, reason, by = s.stopDistance(a)
	}
	nose := max(0, stop)
	stop = nose + s.slack(a)
	if d, c := s.touch(a); d < stop && a.Phase != Pushing && a.Phase != Landing {
		stop, reason, by = d, "traffic", c
	}
	if reason != a.Blocked || by != a.BlockedBy {
		a.Blocked, a.BlockedBy, a.BlockedSince = reason, by, s.Now
	}

	target := s.targetSpeed(a)
	if a.Past != "" {
		target = min(target, creepSpeed)
	}
	if a.Phase == Landing {
		// Brake to make the exit, whose distance stop does not include.
		if v := math.Sqrt(2 * 0.8 * a.brakes() * max(0, stop)); reason == "traffic" && v < target {
			target = v
		}
		if a.Speed < min(target, exitSpeed) {
			a.Speed = min(target, exitSpeed, a.Speed+taxiAccel*dt) // it had to wait
		} else {
			a.Speed = max(min(a.Speed, target), a.Speed-a.brakes()*dt)
		}
	} else {
		if v := math.Sqrt(2 * taxiBrake * max(0, stop)); v < target {
			target = v
		}
		if a.Speed < target {
			a.Speed = min(target, a.Speed+classOf(a.Type).accel*dt)
		} else {
			a.Speed = max(target, a.Speed-2*taxiBrake*dt)
		}
	}
	d := a.Speed * dt
	if (a.Phase != Landing || reason == "traffic") && d >= stop-1 {
		d = max(0, stop)
		a.Speed = 0
	}
	if a.Phase == Landing && reason != "traffic" {
		nose = d // it cannot stop for anything else
	}
	s.advance(a, d, nose)
	s.releaseExcept(a, s.occupying(a))
	if d == 0 && reason != "" {
		s.stopped(a, reason, by)
	} else if a.Phase == HoldShort && d > 0 {
		s.setPhase(a, Taxiing)
	}
	if a.Phase == AtStand {
		a.Boxes, a.Around, a.Aside, a.AroundSide = nil, "", 0, 0
	}
}

// brakes is how hard an aircraft slows after landing, in ft/s².
func (a *Aircraft) brakes() float64 {
	if a.Firm {
		return landingBrake * firmly
	}
	return landingBrake
}

// targetSpeed is how fast the aircraft would go if nothing were in the way.
func (s *Surface) targetSpeed(a *Aircraft) float64 {
	if a.Phase == Pushing {
		return min(pushSpeed*1.2, classOf(a.Type).push)
	}
	if a.next() == "" {
		return 0
	}
	e := s.F.EdgeBetween(a.Path[a.Leg], a.next())
	left := e.Length - a.Along
	if a.Phase == Landing {
		// The fastest speed from which the aircraft can still slow for its
		// exit; the crew does not brake harder than it needs to.
		v := exitSpeed
		if e.Kind != facility.EdgeRunway {
			return min(v, max(s.bend(a), 6*knot))
		}
		for i := a.Leg + 1; i+1 < len(a.Path); i++ {
			n := s.F.EdgeBetween(a.Path[i], a.Path[i+1])
			if n.Kind != facility.EdgeRunway {
				break
			}
			left += n.Length
		}
		v = math.Sqrt(v*v + 2*0.8*a.brakes()*max(0, left))
		if left < 400 && a.Speed < 80*knot {
			v = min(v, max(s.bend(a), 6*knot)) // the curve off the runway begins before that place
		}
		return v
	}
	v := a.MaxTaxi
	if a.Hurry {
		v *= 1.25
	}
	if e.Kind == facility.EdgeRamp {
		v = rampSpeed
		if a.Around != "" && math.Abs(a.AroundSide-a.Aside) > 20 {
			v = sideways * 0.7 // turning out
		}
	}
	return min(v, max(s.bend(a), 4*knot))
}

// stopDistance returns how far the aircraft can go before it has to stop,
// and what stops it.
func (s *Surface) stopDistance(a *Aircraft) (dist float64, reason, by string) {
	dist = math.Inf(1)
	if a.next() == "" {
		return 0, "", ""
	}
	// The end of the route, or the first runway it may not enter.
	d := -a.Along
	const horizon = 1500
	i := a.Leg
	for ; i+1 < len(a.Path) && d < horizon; i++ {
		if i > a.Leg || a.Along == 0 {
			// Not when its nose has gone over the line already.
			if why, who := s.mayEnter(a, a.Path[i], a.Path[i+1]); why != "" {
				dist, reason, by = d, why, who
				break
			}
		}
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
	}
	if reason == "" && i+1 >= len(a.Path) {
		dist = d
	}
	if a.Phase == Pushing {
		if n := a.next(); a.Along == 0 && s.isBox(n) && !slices.Contains(a.Boxes, n) {
			return 0, "traffic", s.taken(a, n) // the tug waits
		}
		if d, who := s.behindTug(a); d < dist {
			return d, "traffic", who
		}
		return dist, reason, by
	}
	if a.Phase == Landing {
		// Somebody may still be waiting at the exit; then there is no room
		// behind them, and the runway stays occupied.
		if gap, who := s.exitTaken(a); who != "" && gap <= dist {
			return gap, "traffic", who
		}
		return dist, reason, by
	}
	if gap, who := s.traffic(a); gap < dist {
		dist, reason, by = gap, "traffic", who
	}
	if a.Phase == Taxiing {
		if gap, who := s.bodies(a); gap < dist {
			dist, reason, by = gap, "traffic", who
		}
	}
	if gap := s.shortOfTaxiway(a); gap < dist {
		dist, reason, by = gap, "told", a.HoldAt
	}
	if gap := s.waits(a); gap < dist {
		dist, reason, by = gap, "traffic", a.Yield
	}
	return dist, reason, by
}

// behindTug returns how much further a tug can push an aircraft before that
// touches another one.
func (s *Surface) behindTug(a *Aircraft) (float64, string) {
	const look = 80.0
	best, who := math.Inf(1), ""
	if len(a.Tow) < 2 {
		return best, who
	}
	all := lengthOf(a.Tow)
	done := a.Along / s.F.EdgeBetween(a.Node(), a.next()).Length * all
	from := along(a.Tow, done)
	way := along(a.Tow, max(0, done-10)).Bearing(along(a.Tow, max(10, done)))
	for _, c := range s.order {
		o := s.aircraft[c]
		if o == a || o.External || o.Phase == AtStand || o.P.Dist(a.P) > 400 {
			continue
		}
		there := outline(o.Type, o.P, o.Heading)
		last, far := apart(outline(a.Type, a.P, a.Heading), there), a.P.Dist(o.P)
		for d := 10.0; d <= min(look, all-done); d += 10 {
			q := along(a.Tow, done+d)
			p := facility.Point{X: a.P.X + q.X - from.X, Y: a.P.Y + q.Y - from.Y}
			h := a.Heading + facility.Turned(way, along(a.Tow, done+d-10).Bearing(q))
			now, f := apart(outline(a.Type, p, h), there), p.Dist(o.P)
			if (now < 8 && now < last-.1 || now < 1 && f < far) && d-10 < best {
				best, who = d-10, c
				break
			}
			last, far = now, f
		}
	}
	return best, who
}

// exitTaken returns how far a landing aircraft can go when another one waits
// where it leaves the runway.
func (s *Surface) exitTaken(a *Aircraft) (float64, string) {
	end := a.Path[len(a.Path)-1]
	for _, c := range s.order {
		if o := s.aircraft[c]; o != a && s.waitsAt(o, end) {
			if s.facesRunway(o, end) { // it does not move on: stay on the runway, where one can turn
				return max(0, s.toNode(a, len(a.Path)-2)), c
			}
			return max(0, s.toNode(a, len(a.Path)-1)-followGap), c
		}
	}
	return math.Inf(1), ""
}

// noseIn reports whether a departure is at a hold line to go onto the runway,
// or is going to be there before somebody who lands now has left it.
func (s *Surface) noseIn(o *Aircraft, hold string) bool {
	return !o.External && (o.Phase == Taxiing || o.Phase == HoldShort) && s.facesRunway(o, hold) && s.toNode(o, slices.Index(o.Path, hold)) < 2500
}

// facesRunway reports whether an aircraft is at a hold line to go onto the
// runway, and not one that has just left it.
func (s *Surface) facesRunway(o *Aircraft, hold string) bool {
	i := slices.Index(o.Path, hold)
	return i >= 0 && i >= o.Leg && i+1 < len(o.Path) && RunwayAt(s.F, o.Path[i+1]) != nil
}

// otherExit has a landing aircraft leave the runway somewhere else when
// somebody has come to its exit since it chose it: further on while it rolls,
// or, once it has stood in front of the other one for a while, by turning
// around on the runway. Otherwise the two would wait for each other for good.
func (s *Surface) otherExit(a *Aircraft, by string) bool {
	end := a.Path[len(a.Path)-1]
	o := s.aircraft[by]
	if o == nil || !s.facesRunway(o, end) && o.Speed > 0 || a.Leg > len(a.Path)-2 {
		return false
	}
	off := a.Leg == len(a.Path)-2 && a.Along > 0 // on the way off already
	back := s.facesRunway(o, end) && a.Speed == 0 && (a.Along == 0 || off) && a.BlockedBy == by && s.Now.Sub(a.BlockedSince) > 30*time.Second
	if (a.ExitVia != "" || off) && !back {
		return false // it was told to, or it is too late
	}
	r, i := s.F.Runway(a.Runway)
	gone := r.Ends[i].P.Dist(a.P)
	need := gone + (a.Speed*a.Speed-exitSpeed*exitSpeed)/(2*0.8*landingBrake*firmly)
	var best Exit
	cost := math.Inf(1)
	for _, x := range s.Exits(a.Runway) {
		if x.Hold == end || s.closed[x.Taxiway] != "" || !back && x.Dist < max(need, gone+1) ||
			slices.ContainsFunc(s.order, func(c string) bool { return c != a.Callsign && s.waitsAt(s.aircraft[c], x.Hold) }) {
			continue
		}
		c := math.Abs(x.Dist - gone)
		if a.Toward != "" {
			t, err := FindRoute(s.F, x.Hold, a.Toward, Options{Behind: x.Node})
			if err != nil {
				continue
			}
			c += t.Length + crossingPenalty*float64(len(Crossings(s.F, t.Nodes)))
		}
		if c < cost {
			best, cost = x, c
		}
	}
	if best.Node == "" {
		return false
	}
	nodes := slices.Clone(r.Nodes)
	if i == 1 {
		slices.Reverse(nodes)
	}
	k, at := slices.Index(nodes, best.Node), slices.Index(nodes, a.Path[a.Leg])
	if at < 0 || k < 0 {
		return false
	}
	a.ExitVia = ""
	s.showsWay(a, best)
	if k >= at && !off {
		a.Path = append(nodes[:k+1:k+1], best.Hold)
		a.Leg, a.Firm = at, true
		return true
	}
	path := slices.Clone(nodes[min(k, at) : max(k, at)+1])
	if k < at {
		slices.Reverse(path)
	}
	if off { // back out from where it stands
		path = append([]string{end}, path...)
		a.Along = s.F.EdgeBetween(end, a.Path[a.Leg]).Length - a.Along
	}
	a.Path, a.Leg = append(path, best.Hold), 0
	s.find(a)
	s.turnaround(a)
	s.notify("surface.turns_back", a, "taxiway", best.Taxiway, "for", by)
	return true
}

// waitsAt reports whether an aircraft that has left a runway, or is about to
// enter one, is in the way at a hold line.
func (s *Surface) waitsAt(o *Aircraft, node string) bool {
	return !o.External && o.Phase != AtStand && o.Phase != Landing && o.P.Dist(s.F.Node(node).P) < followGap/2
}

// minds reports whether an aircraft looks out for another one: everybody for
// those on taxiways, and those on a ramp for each other.
func (s *Surface) minds(a, o *Aircraft) bool {
	if o.Phase == AtStand {
		return false
	}
	if s.inMovementArea(o) {
		return true
	}
	if o.Phase == Pushing && o.Along > 0 && len(o.Tow) > 1 && !s.onRamp(a) {
		return true
	}
	if o.Phase == Pushed && !s.onRamp(a) {
		return true // it stands on or beside the taxiway
	}
	if !s.onRamp(o) || a.Around == o.Callsign || o.Phase == Pushing && o.Along == 0 || s.opposed(a, o) && o.AroundSide > -10 { // one that is led past another needs the whole width
		return false
	}
	if s.onRamp(a) {
		// Whoever turns onto a stand has the junction to itself.
		return a.next() == "" || s.F.Node(a.next()).Kind != facility.KindParking
	}
	// From a taxiway only what is on the way matters, not what waits beside it.
	i := slices.Index(a.Path, o.Node())
	if o.next() == "" {
		return i >= a.Leg
	}
	return i >= a.Leg && (o.Along < inTheWay || i+1 < len(a.Path) && a.Path[i+1] == o.next()) ||
		slices.Contains(a.Path[a.Leg:], o.next()) && s.toNode(o, o.Leg+1) < inTheWay
}

// InMovementArea reports whether an aircraft is on a taxiway or runway rather
// than on a ramp.
func (s *Surface) InMovementArea(callsign string) bool {
	a := s.aircraft[callsign]
	return a != nil && s.inMovementArea(a)
}

// inMovementArea reports whether the aircraft is on a taxiway or runway.
func (s *Surface) inMovementArea(a *Aircraft) bool {
	if a.External {
		return true
	}
	if a.next() == "" || a.Along == 0 {
		return slices.ContainsFunc(s.F.Arcs(a.Node()), func(arc facility.Arc) bool { return arc.Edge.Kind != facility.EdgeRamp }) &&
			a.Phase != AtStand && a.Phase != Pushed && a.Phase != Pushing
	}
	return s.F.EdgeBetween(a.Path[a.Leg], a.next()).Kind != facility.EdgeRamp
}

// traffic returns how far the aircraft can go before it is too close to
// another one that is ahead on its path.
func (s *Surface) traffic(a *Aircraft) (float64, string) {
	const look = 700.0
	best, who := math.Inf(1), ""
	for _, c := range s.order {
		o := s.aircraft[c]
		if o == a || a.P.Dist(o.P) > look || !s.minds(a, o) {
			continue
		}
		if c == a.Past {
			if d := s.clearFor(a, o, creepLook); d < creepLook && d < best {
				best, who = d, c
			}
			continue
		}
		at, gap := o.P, followGap
		if s.onRamp(o) {
			if gap = rampGap; s.onRamp(a) && math.Abs(o.Aside) < passing+10 { // else it is led past somebody, and where it is counts
				at = s.center(o)
			}
		}
		d := s.pathDistance(a, at, look, gap)
		if o.Phase == Pushing && o.Along > 0 && len(o.Tow) > 1 {
			// It needs all that it is going to be pushed over.
			length := lengthOf(o.Tow)
			for q := o.Along / s.F.EdgeBetween(o.Node(), o.next()).Length * length; q < length+40; q += 40 {
				if e := s.pathDistance(a, along(o.Tow, min(q, length)), look, gap); e >= 0 && (d < 0 || e < d) {
					d = e
				}
			}
		}
		if d < 0 || d >= best {
			continue
		}
		// Two that converge would each wait for the other; the one closer
		// to the point goes, and callsign order settles a tie. If they are
		// head-on, neither can pass.
		if m := s.meet(a, o); m >= 0 && !s.headOn(a, o) && !s.yields(a, o, m) {
			// It goes first, but not if the other is in the way already.
			if d = s.pathDistance(a, at, look, sideGap); d < 0 || d >= best {
				continue
			}
		}
		best, who = d, o.Callsign
	}
	for _, c := range s.order {
		o := s.aircraft[c]
		if o == a || c == a.Past || !s.inMovementArea(o) || a.P.Dist(o.P) > look || o.Speed == 0 && o.Phase != Taxiing || o.Held {
			continue
		}
		if s.headOn(a, o) || s.letsOut(o, a) {
			continue // see oneWay
		}
		if m := s.meet(a, o); m >= 0 && m-1100 < best && s.yields(a, o, m) {
			if d := m - max(followGap, s.merging(a, m)); d < best {
				best, who = d, o.Callsign
			}
		}
	}
	for _, c := range s.order {
		o := s.aircraft[c]
		if o == a || c == a.Past || o.Phase == AtStand || o.Phase == Pushing || o.Phase == Landing && o.In == nil || o.External || s.letsOut(o, a) {
			continue
		}
		if d := s.oneWay(a, o); d < best {
			best, who = d, c
		}
	}
	if i := slices.IndexFunc(s.order, func(c string) bool { return s.passed(a, s.aircraft[c]) }); i >= 0 {
		return 0, s.order[i]
	}
	if d, c := s.boxAhead(a); d < best {
		best, who = d, c
	}
	return max(0, best), who
}

// comesOut is how far from its hold line, in feet, one that leaves a runway
// needs the way to be clear.
const comesOut = 450

func (s *Surface) lengthOf(nodes []string) float64 {
	d := 0.
	for i := 0; i+1 < len(nodes); i++ {
		d += s.F.EdgeBetween(nodes[i], nodes[i+1]).Length
	}
	return d
}

// oneWay returns how far the aircraft can go before it has to wait for
// another one that comes the other way on a taxiway they both need. The one
// that gets to it first goes first. A crew sees that far by day, and hears
// the other's clearance on the frequency.
func (s *Surface) oneWay(a, o *Aircraft) float64 {
	free := math.Inf(1)
	const near = 1500.0
	d := -a.Along
	if (o.Phase == Landing || o.Phase == OffRunway) && a.Phase == Taxiing {
		// It has to get off the runway, and often there is no room for all of
		// it between that and the taxiway: it stands with its nose on it. So
		// whoever is not that far yet waits short of where it comes out.
		for i := a.Leg; i+1 < len(a.Path) && d < near; i++ {
			d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
			if j := slices.Index(o.In, a.Path[i+1]); j > 0 && s.lengthOf(o.In[:j+1]) < comesOut {
				if k := slices.Index(o.In, a.Node()); d < followGap || k >= 0 && k < j { // or it came off there itself, and is in front
					return free // it is past there before the other one comes
				}
				return max(0, d-followGap-sideGap)
			}
		}
		return free
	}
	for i := a.Leg; i+1 < len(a.Path) && d < near; i++ {
		j := indexFrom(o.Path, a.Path[i+1], o.Leg)
		e := s.F.EdgeBetween(a.Path[i], a.Path[i+1])
		if j < o.Leg || j+1 >= len(o.Path) || o.Path[j+1] != a.Path[i] || j < 0 || e.Kind == facility.EdgeRamp {
			d += e.Length // they pass each other on a ramp
			continue
		}
		if d < 0 {
			return free // it is on it already
		}
		// The other one enters where the shared stretch ends for a.
		for k := i + 1; k+1 < len(a.Path) && j > 0 && o.Path[j-1] == a.Path[k+1] &&
			s.F.EdgeBetween(a.Path[k], a.Path[k+1]).Kind != facility.EdgeRamp; k++ {
			j--
		}
		od := -1.0 // it is on it
		if j >= o.Leg && !(j == o.Leg && o.Along > 0) {
			od = s.toNode(o, j)
		}
		if o.Yield == a.Callsign && (od > 0 || o.Speed == 0 && o.Back == 0) {
			return free // it has been told to let this one by, or a tug has made room
		}
		if a.Yield == o.Callsign {
			return max(0, d-followGap)
		}
		if od > near || od > d || od == d && o.Callsign > a.Callsign {
			return free
		}
		return max(0, d-followGap)
	}
	return free
}

// headOn reports whether two aircraft are to use a taxiway in opposite
// directions.
func (s *Surface) headOn(a, o *Aircraft) bool {
	for i := a.Leg; i+1 < len(a.Path); i++ {
		if j := slices.Index(o.Path, a.Path[i+1]); j >= o.Leg && j+1 < len(o.Path) && o.Path[j+1] == a.Path[i] &&
			s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Kind != facility.EdgeRamp {
			return true
		}
	}
	return false
}

// pathDistance returns how far along its path the aircraft can go until it
// is too close to something at p, or -1 if it would not be within look feet.
// It keeps most behind what is on its path, and sideGap from what is beside
// it.
func (s *Surface) pathDistance(a *Aircraft, p facility.Point, look, most float64) float64 {
	const inc = 25.0
	lateral := math.Inf(1)
	walk := func(f func(d float64, q facility.Point) bool) {
		d, along := 0.0, a.Along
		for i := a.Leg; i+1 < len(a.Path) && d < look; i++ {
			n := s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
			for ; along < n && d < look; along, d = along+inc, d+inc {
				if f(d, s.F.On(a.Path[i], a.Path[i+1], along)) {
					return
				}
			}
			along -= n
		}
	}
	walk(func(_ float64, q facility.Point) bool { lateral = min(lateral, q.Dist(p)); return false })
	gap := most
	if lateral > sideGap/2 {
		gap = min(gap, sideGap)
	}
	dist, start := -1.0, s.center(a).Dist(p)
	walk(func(d float64, q facility.Point) bool {
		// Only what is ahead matters: the distance has to be closing.
		if g := q.Dist(p); g < gap && (g < start-1 || d == 0 && s.ahead(a, p)) {
			dist = d
			return true
		}
		return false
	})
	return dist
}

// ahead reports whether p is in front of the aircraft.
func (s *Surface) ahead(a *Aircraft, p facility.Point) bool {
	return math.Abs(math.Mod(s.center(a).Bearing(p)-a.Heading+540, 360)-180) < 60
}

// meet returns the distance to the next junction that both aircraft's paths
// go through from different taxiways, or -1.
func (s *Surface) meet(a, o *Aircraft) float64 {
	d := -a.Along
	for i := a.Leg; i+1 < len(a.Path) && d < 700; i++ {
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
		n := a.Path[i+1]
		if j := slices.Index(o.Path, n); j > o.Leg && s.toNode(o, j) < 700 {
			if o.Path[j-1] != a.Path[i] {
				return d
			}
			return -1 // already on the same taxiway
		}
	}
	return -1
}

func (s *Surface) toNode(o *Aircraft, j int) float64 {
	d := -o.Along
	for i := o.Leg; i < j; i++ {
		d += s.F.EdgeBetween(o.Path[i], o.Path[i+1]).Length
	}
	return d
}

// yields reports whether a gives way to o where their paths meet, m feet
// ahead of a.
func (s *Surface) yields(a, o *Aircraft, m float64) bool {
	if a.Yield == o.Callsign || o.Yield == a.Callsign {
		return a.Yield == o.Callsign // somebody has said who goes first
	}
	n := a.Path[a.Leg+1]
	d := -a.Along
	for i := a.Leg; i+1 < len(a.Path); i++ {
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
		if d >= m-0.5 {
			n = a.Path[i+1]
			break
		}
	}
	if x, y := slices.Contains(a.Boxes, n), slices.Contains(o.Boxes, n); x != y && s.isBox(n) {
		return y // that one has the junction
	}
	od := s.toNode(o, slices.Index(o.Path, n))
	if stop, why, _ := s.stopAtRunway(o); why != "" && stop < od {
		return false // o stops before it gets there
	}
	if stop, who := s.boxAhead(o); who == a.Callsign && stop < od {
		return false // it waits for a to get out of the ramp
	}
	if s.heldFor(o, a) {
		return false // so does the one in front of it
	}
	if !s.inMovementArea(a) && s.inMovementArea(o) && m > inTheWay && (o.Speed > 0 || od < followGap) {
		return true // whoever leaves the ramp gives way to who taxies past
	}
	if math.Abs(od-m) > 1 {
		return od < m
	}
	return cmp.Compare(o.Callsign, a.Callsign) < 0
}

// stopAtRunway is stopDistance without regard to other traffic.
func (s *Surface) stopAtRunway(a *Aircraft) (float64, string, string) {
	d := -a.Along
	for i := a.Leg; i+1 < len(a.Path) && d < 1500; i++ {
		if why, who := s.mayEnter(a, a.Path[i], a.Path[i+1]); why != "" && (i > a.Leg || a.Along == 0) {
			return d, why, who
		}
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
	}
	return d, "", ""
}

// gridlocked reports whether the aircraft and another block each other.
func (s *Surface) gridlocked(a *Aircraft) bool {
	o := s.aircraft[a.BlockedBy]
	return o != nil && o.BlockedBy == a.Callsign && s.Now.Sub(a.BlockedSince) >= conflictTime
}

func (s *Surface) stopped(a *Aircraft, reason, by string) {
	switch reason {
	case "no_authorization":
		s.setPhase(a, HoldShort)
	case "runway_occupied":
		if !a.warned {
			a.warned = true
			s.notify("runway.conflict_prevented", a, "occupied_by", by, "node", a.Node())
		}
	case "traffic":
		s.goAround(a)
		if s.gridlocked(a) && !a.warned {
			a.warned = true
			s.notify("surface.gridlock", a, "with", by, "node", a.Node())
		}
	}
}

// advance rolls the aircraft d feet, with its nose going no more than most feet
// on, passing nodes and taking runway tokens on the way.
func (s *Surface) advance(a *Aircraft, d, most float64) {
	if d > 0 {
		a.warned = false
	}
	if a.Phase != Pushing {
		d = s.follow(a, d, most)
	}
	if d < 1e-6 {
		d = 0 // rounding, see below
	}
	gone := d
	for d > 0 && a.next() != "" {
		e := s.F.EdgeBetween(a.Path[a.Leg], a.next())
		if a.Along == 0 {
			onto := RunwayAt(s.F, a.next())
			for _, r := range e.Protects {
				use, ok := a.Grants[r]
				if !ok && onto != nil {
					use, ok = a.Grants[onto.ID]
				}
				if !ok {
					use = Vacate
				}
				s.take(r, a, use)
			}
		}
		if left := e.Length - a.Along; d < left-.01 {
			a.Along += d
			d = 0
			break
		} else if d -= left; d < .01 {
			// What rounding leaves over must not take an aircraft that stops at
			// a hold line past it: it would be on the runway for the game.
			d = 0
		}
		a.Leg, a.Along = a.Leg+1, 0
		s.notify("surface.passed", a, "node", a.Node(), "taxiway", e.Name)
	}
	if a.Phase == Pushing {
		s.towed(a, gone)
		if a.next() == "" {
			s.arrived(a)
		}
		return
	}
	a.Lag += gone - d
}

// finish brings an aircraft whose nose has come to the end of its way to
// where it stops: clear of the runway it left, in line with the one it takes
// off from, or on its stand.
func (s *Surface) finish(a *Aircraft, dt float64) {
	left := a.Lag - s.lag(a)
	bent := s.bent(a)
	if bent {
		left = max(left, 10)
	}
	if left > .5 {
		c := classOf(a.Type)
		v := min(max(a.Speed, 5*knot), c.turn, s.bend(a), math.Sqrt(2*taxiBrake*left)+1)
		if a.Speed < v {
			v = min(v, a.Speed+c.accel*dt)
		}
		// Not into somebody who stands there.
		for _, o := range s.All() {
			if o == a || o.External || o.Phase == AtStand || o.Phase == Pushing && o.Along == 0 {
				continue
			}
			if o.P.Dist(a.P) < Nose(a.Type)+Nose(o.Type)+30+left && s.clearFor(a, o, left+creepStride) < left {
				a.Speed = 0
				if a.Blocked != "traffic" || a.BlockedBy != o.Callsign {
					a.Blocked, a.BlockedBy, a.BlockedSince = "traffic", o.Callsign, s.Now
				}
				return
			}
		}
		a.Blocked, a.BlockedBy = "", ""
		a.Speed = v
		s.track(a, min(v*dt, left))
		s.releaseExcept(a, s.occupying(a))
	}
	if s.settled(a) && !bent {
		s.releaseExcept(a, s.occupying(a))
		s.arrived(a)
	}
}

// bent tells if an aircraft on the runway for takeoff is not in line with it
// yet. It rolls on a little until it is.
func (s *Surface) bent(a *Aircraft) bool {
	if a.Phase == Landing || a.Phase == Pushing || s.F.Node(a.Node()).Kind != facility.KindRunway || s.lag(a)-a.Lag > 350 {
		return false
	}
	r, end := s.F.Runway(a.Runway)
	if r == nil || end < 0 || s.beyond(a) == "" {
		return false
	}
	turn := math.Abs(facility.Turned(a.Heading, r.Ends[end].TrueHdg))
	return turn > 2
}

// arrived handles the end of a path.
func (s *Surface) arrived(a *Aircraft) {
	a.Speed = 0
	switch n := s.F.Node(a.Node()); {
	case a.Phase == Pushing:
		a.Stand, a.Lag = "", 0
		s.setPhase(a, Pushed)
	case a.Phase == Landing:
		s.setPhase(a, OffRunway)
	case n.Kind == facility.KindParking:
		s.setPhase(a, AtStand)
		a.Path, a.Leg, a.Lag, a.Boxes, a.Around, a.Aside, a.AroundSide = nil, 0, 0, nil, "", 0, 0
		a.P, a.Heading = n.P, s.F.Facing(n.ID)
	case n.Kind == facility.KindRunway:
		if r, end := s.F.Runway(a.Runway); r != nil && end >= 0 {
			a.Heading = r.Ends[end].TrueHdg
		}
		s.setPhase(a, LinedUp)
	default:
		s.setPhase(a, Stationary)
	}
}

// SetRunway records the runway end a departure is going to.
func (s *Surface) SetRunway(callsign, end string) {
	if a := s.aircraft[callsign]; a != nil {
		a.Runway = end
	}
}

// roll accelerates a departure along the runway. Only facilities with no
// airborne simulation use it; elsewhere the aircraft is External by now.
func (s *Surface) roll(a *Aircraft, dt float64) {
	r, end := s.F.Runway(a.Runway)
	a.Speed += takeoffAccel * dt
	hdg := r.Ends[end].TrueHdg * math.Pi / 180
	a.P.X += math.Sin(hdg) * a.Speed * dt
	a.P.Y += math.Cos(hdg) * a.Speed * dt
	if a.Speed >= 140*knot || a.P.Dist(r.Ends[1-end].P) < a.Speed*dt {
		s.Airborne(a.Callsign)
	}
}

// Airborne takes a departure off the surface.
func (s *Surface) Airborne(callsign string) {
	if a := s.aircraft[callsign]; a != nil {
		s.notify("surface.airborne", a, "runway", a.Runway)
		s.Remove(callsign)
	}
}

// Detach lets the airborne simulation move a departure that is lined up and
// cleared for takeoff. Track then follows it.
func (s *Surface) Detach(callsign string) error {
	a := s.aircraft[callsign]
	if a == nil {
		return ErrUnknown
	}
	if a.Phase != LinedUp && a.Phase != Rolling {
		return ErrWrongPhase
	}
	a.External = true
	s.setPhase(a, Rolling)
	return nil
}

// Track sets the position of an aircraft that the airborne simulation moves.
func (s *Surface) Track(callsign string, p facility.Point, speed float64) {
	if a := s.aircraft[callsign]; a != nil && a.External {
		a.prev, a.P, a.Speed = a.P, p, speed
	}
}

// Exit describes a way off a runway.
type Exit struct {
	Node    string // on the runway
	Hold    string // clear of it
	Taxiway string
	Dist    float64 // from the landing threshold
	Sharp   float64 // feet more that it takes to slow for a turn that is not a fast one
}

// Exits lists the ways off a runway for an aircraft landing on end, nearest
// first.
func (s *Surface) Exits(end string) []Exit {
	r, i := s.F.Runway(end)
	if r == nil || i < 0 {
		return nil
	}
	nodes := slices.Clone(r.Nodes)
	if i == 1 {
		slices.Reverse(nodes)
	}
	var exits []Exit
	for i, n := range nodes[1:] {
		was := nodes[i]
		d := s.F.Node(nodes[0]).P.Dist(s.F.Node(n).P)
		for _, a := range s.F.Arcs(n) {
			if a.Edge.Kind == facility.EdgeProtected && s.F.Node(a.To).Kind == facility.KindHold {
				c := s.F.Corner(was, n, a.To)
				if math.Abs(c.Turn) > 110 && len(s.F.Pavement) > 0 {
					continue // that curve is for those who land the other way
				}
				sharp := 0.0
				if math.Abs(c.Turn) > 45 {
					sharp = 60 + c.Set
				}
				exits = append(exits, Exit{n, a.To, a.Edge.Name, d, sharp})
			}
		}
	}
	return exits
}

// Touchdown adds an arrival at the threshold of a runway end with its landing
// speed in feet per second. toward, if set, is where it will park, which
// decides the side it exits on.
func (s *Surface) Touchdown(callsign, typ, cwt, end, toward string, speed float64) (*Aircraft, error) {
	r, i := s.F.Runway(end)
	if r == nil || i < 0 {
		return nil, fmt.Errorf("%w: runway %s", ErrUnknownPlace, end)
	}
	a := &Aircraft{Callsign: callsign, Type: typ, CWT: cwt, Phase: Landing, Runway: end, Speed: speed,
		PhaseSince: s.Now, Path: []string{r.Ends[i].Node}}
	if err := s.add(a); err != nil {
		return nil, err
	}
	a.Grants[r.ID] = Land
	a.Toward = toward
	s.planExit(a, toward)
	s.settle(a)
	s.take(r.ID, a, Land)
	s.notify("surface.touchdown", a, "runway", end)
	return a, nil
}

// How many feet of taxiing it is worth not to meet somebody on the same
// taxiway, and for each foot of it that both need.
const (
	headOn     = 1200
	headOnEach = 2.5
)

// oncoming is the taxiways that others are going to use, each in the
// direction that would lead head-on into them.
func (s *Surface) oncoming(a *Aircraft) map[[2]string]bool {
	m := map[[2]string]bool{}
	for _, c := range s.order {
		o := s.aircraft[c]
		way := o.Path
		if o.Phase == Pushing || o.Phase == Pushed {
			way = o.Out
		} else if o.Phase == Taxiing || o.Phase == HoldShort {
			way = o.Path[min(o.Leg, len(o.Path)):]
		} else {
			continue
		}
		if o == a {
			continue
		}
		for i := 0; i+1 < len(way); i++ {
			if e := s.F.EdgeBetween(way[i], way[i+1]); e != nil && e.Kind != facility.EdgeRunway {
				m[[2]string{way[i+1], way[i]}] = true
			}
		}
	}
	return m
}

// planExit sets a landing aircraft's path to the exit that the controller
// asked for, if it can still make it, and otherwise to the one that gets it
// to its parking soonest.
func (s *Surface) planExit(a *Aircraft, toward string) {
	r, end := s.F.Runway(a.Runway)
	gone := r.Ends[end].P.Dist(a.P)
	if a.P == (facility.Point{}) {
		gone = 0
	}
	// Touching down takes about a thousand feet before braking starts.
	need := gone + (a.Speed*a.Speed-exitSpeed*exitSpeed)/(2*0.8*landingBrake)
	firm := gone + (need-gone)/firmly
	if gone < 1000 {
		need, firm = need+1000-gone, firm+1000-gone
	}
	exits := s.Exits(a.Runway)
	best, bestCost := exits[len(exits)-1], math.Inf(1)
	leads := false
	against := s.oncoming(a)
	for _, x := range exits {
		if s.closed[x.Taxiway] != "" {
			continue
		}
		if x.Dist < need+x.Sharp {
			// The last one that leads to its parking is better than none.
			if toward != "" && math.IsInf(bestCost, 1) && x.Dist > gone {
				if _, err := FindRoute(s.F, x.Hold, toward, Options{Behind: x.Node}); err == nil {
					best, leads = x, true
				} else if !leads {
					best = x
				}
			}
			continue
		}
		cost := x.Dist - gone
		if slices.ContainsFunc(s.order, func(c string) bool { return s.aircraft[c] != a && s.waitsAt(s.aircraft[c], x.Hold) }) {
			cost += 6000 // only if there is no other
		}
		if slices.ContainsFunc(s.order, func(c string) bool { return s.noseIn(s.aircraft[c], x.Hold) }) {
			cost += 20000 // that one does not move on
		}
		if a.ExitVia != "" && x.Taxiway == a.ExitVia { // an exit without a name is not one that was asked for
			cost = -1
		} else if toward != "" {
			t, err := FindRoute(s.F, x.Hold, toward, Options{Behind: x.Node})
			if err != nil {
				continue
			}
			// It is quicker to roll on than to taxi back or along beside the
			// runway, and better than to meet those who are on the way out.
			cost += t.Length*1.1 + crossingPenalty*float64(len(Crossings(s.F, t.Nodes)))
			met := 0.
			for i := 0; i+1 < len(t.Nodes); i++ {
				if against[[2]string{t.Nodes[i], t.Nodes[i+1]}] {
					met += s.F.EdgeBetween(t.Nodes[i], t.Nodes[i+1]).Length
				}
			}
			if met > 0 {
				cost += headOn + headOnEach*met
			}
		}
		if cost < bestCost {
			best, bestCost = x, cost
		}
	}
	taken := func(x Exit) bool {
		return slices.ContainsFunc(s.order, func(c string) bool {
			return s.aircraft[c] != a && s.noseIn(s.aircraft[c], x.Hold)
		})
	}
	if a.Firm = false; taken(best) && (a.ExitVia == "" || best.Taxiway != a.ExitVia) {
		// Rather brake firmly for one before it.
		for _, x := range slices.Backward(exits) {
			if x.Dist >= firm+x.Sharp && x.Dist < best.Dist && s.closed[x.Taxiway] == "" && !taken(x) {
				if _, err := FindRoute(s.F, x.Hold, cmp.Or(toward, x.Hold), Options{Behind: x.Node}); err == nil {
					best, a.Firm = x, true
					break
				}
			}
		}
	}
	nodes := slices.Clone(r.Nodes)
	if end == 1 {
		slices.Reverse(nodes)
	}
	k := slices.Index(nodes, best.Node)
	a.Path = append(nodes[:k+1:k+1], best.Hold)
	s.showsWay(a, best)
}

// Expected is how an aircraft that is about to land is going to taxi in, if it
// leaves the runway where it wants to now; or nil.
func (s *Surface) Expected(typ, end, toward string) []string {
	r, i := s.F.Runway(end)
	if r == nil || i < 0 || toward == "" || len(s.Exits(end)) == 0 {
		return nil
	}
	a := &Aircraft{Type: typ, Phase: Landing, Runway: end, Speed: 135 * knot, Toward: toward}
	s.planExit(a, toward)
	return a.In
}

// showsWay notes how a landing aircraft is going to taxi in.
func (s *Surface) showsWay(a *Aircraft, x Exit) {
	a.In = nil
	if a.Toward != "" {
		if t, err := FindRoute(s.F, x.Hold, a.Toward, Options{Behind: x.Node}); err == nil {
			a.In = t.Nodes
		}
	}
}

// AssignExit asks a landing aircraft to leave the runway at a taxiway. It
// fails if the aircraft can no longer make it.
func (s *Surface) AssignExit(callsign, taxiway, toward string) error {
	a := s.aircraft[callsign]
	if a == nil {
		return ErrUnknown
	}
	if a.Phase != Landing {
		return ErrWrongPhase
	}
	old, leg := slices.Clone(a.Path), a.Leg
	a.ExitVia = taxiway
	s.planExit(a, toward)
	last := s.F.EdgeBetween(a.Path[len(a.Path)-2], a.Path[len(a.Path)-1])
	if last.Name != taxiway || len(a.Path)-2 <= leg && leg > 0 && a.Path[len(a.Path)-2] != old[leg] {
		a.Path, a.Leg, a.ExitVia = old, leg, ""
		return fmt.Errorf("%w: unable %s", ErrNoRoute, taxiway)
	}
	return nil
}
