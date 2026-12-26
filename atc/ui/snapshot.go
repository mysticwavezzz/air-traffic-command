package ui

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/surveil"
	"github.com/mmp/vice/atc/viceair"
	"github.com/mmp/vice/atc/voice"
)

// state is what the windows show. It is rebuilt after every step.
type state struct {
	Version int    `json:"version"`        // of this contract
	Save    string `json:"save,omitempty"` // empty if none is open
	Office  int    `json:"office"`         // changes when the pages outside of the shift do
	Rate    int    `json:"rate"`
	Trouble string `json:"trouble,omitempty"`
	Voice   voiced `json:"voice"`
	Shift   *shift `json:"shift,omitempty"`
	// Lesson is a session with an instructor. In the classroom it may have no
	// shift.
	Lesson *lessonState `json:"lesson,omitempty"`
}

type shift struct {
	ID       string         `json:"id"`
	Kind     string         `json:"kind"`
	Role     string         `json:"role"`
	Facility string         `json:"facility"`
	Player   string         `json:"player"`
	Mentor   string         `json:"mentor,omitempty"`
	Now      time.Time      `json:"now"`
	Elapsed  float64        `json:"elapsed_s"`
	Length   float64        `json:"length_s"`
	Flow     string         `json:"flow"`
	Weather  engine.Weather `json:"weather"`
	Wind     string         `json:"wind"`
	// ATIS is the information on the air, and Letters what was before it,
	// newest first.
	ATIS      *engine.ATIS    `json:"atis,omitempty"`
	Letters   []letter        `json:"letters,omitempty"`
	Positions []position      `json:"positions"`
	Flights   []flight        `json:"flights"`
	Surface   []mark          `json:"surface"`
	Targets   []target        `json:"targets"`
	Unseen    []string        `json:"unseen"` // on the frequency, but which track they are nobody knows
	Runways   []runway        `json:"runways"`
	Closed    []closure       `json:"closed"`
	Radio     []caption       `json:"radio"`
	Handoffs  []coord.Handoff `json:"handoffs"`
	Offered   []string        `json:"offered"` // by other facilities
	Calls     []coord.Call    `json:"calls"`
	Reliefs   []coord.Relief  `json:"reliefs"`
	Findings  []finding       `json:"findings"`
	Storms    []engine.Storm  `json:"storms"` // cells as the radar shows them
	InCharge  bool            `json:"in_charge,omitempty"`
	Pushes    bool            `json:"push_control,omitempty"`     // ground approves every pushback
	Stopped   bool            `json:"releases_stopped,omitempty"` // departures wait for a release from approach
	// Staffing is a change of positions that whoever is in charge suggests.
	Staffing *engine.Staffing `json:"staffing,omitempty"`
	Off      int              `json:"departures"`
	On       int              `json:"arrivals"`
}

// letter is an ATIS of before.
type letter struct {
	Letter string    `json:"letter"`
	At     time.Time `json:"at"`
	Why    string    `json:"why"`
	Text   string    `json:"text"`
}

type position struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Freq  string `json:"freq,omitempty"`
	Staff string `json:"staff"`
	Who   string `json:"who"` // the staff's name
	Into  string `json:"into,omitempty"`
	Mine  bool   `json:"mine"`
	Open  bool   `json:"open"`          // the player may take it over in this shift
	Air   string `json:"air,omitempty"` // who transmits now
}

type flight struct {
	Callsign  string    `json:"cs"`
	Said      string    `json:"said"`
	Types     bool      `json:"types,omitempty"` // listens, and answers in writing
	Type      string    `json:"type"`
	CWT       string    `json:"cwt,omitempty"`
	From      string    `json:"from,omitempty"`
	To        string    `json:"to,omitempty"`
	ToName    string    `json:"to_name,omitempty"`
	Departure bool      `json:"dep"`
	Phase     string    `json:"phase"`
	Ground    string    `json:"ground,omitempty"` // its phase on the surface
	ATIS      string    `json:"atis,omitempty"`   // the letter it said it has
	Runway    string    `json:"rwy,omitempty"`
	Stand     string    `json:"stand,omitempty"`
	StandID   string    `json:"stand_id,omitempty"`
	Squawk    string    `json:"sq,omitempty"`
	Altitude  int       `json:"alt,omitempty"`
	Cruise    int       `json:"cruise,omitempty"`
	SID       string    `json:"sid,omitempty"`
	Exit      string    `json:"exit,omitempty"`
	Route     string    `json:"route,omitempty"`
	Owner     string    `json:"owner,omitempty"` // the position it belongs to
	Works     string    `json:"works,omitempty"` // the one that works that position
	Cleared   bool      `json:"cleared,omitempty"`
	Confirmed bool      `json:"confirmed,omitempty"`
	Landing   bool      `json:"landing,omitempty"`
	Wants     string    `json:"wants,omitempty"`
	WantsAt   time.Time `json:"wants_at,omitzero"`
	Ready     time.Time `json:"ready,omitzero"`
	Slot      time.Time `json:"slot,omitzero"` // when it may take off, under a flow program
	NoGate    bool      `json:"no_gate,omitempty"`
	Lost      bool      `json:"lost,omitempty"` // no radio contact
	Miles     float64   `json:"miles"`
	Seconds   float64   `json:"seconds,omitempty"`
	Taxi      []string  `json:"taxi,omitempty"`
	Awaits    string    `json:"awaits,omitempty"` // takeoff or crossing, at a hold line
	Holds     string    `json:"holds,omitempty"`  // the runway it holds short of
	Blocked   string    `json:"blocked,omitempty"`
	BlockedBy string    `json:"blocked_by,omitempty"`
	Grants    []string  `json:"grants,omitempty"`
	Told      string    `json:"told,omitempty"` // the last instruction
	ToldAt    time.Time `json:"told_at,omitzero"`
	Readback  string    `json:"readback,omitempty"`
	Pending   string    `json:"pending,omitempty"` // the position it is handed to
	Plan      *planOf   `json:"plan,omitempty"`    // before it leaves, where there are local procedures
}

// mark is an aircraft on the surface, in feet east and north of the
// airport's reference point.
type mark struct {
	Callsign string   `json:"cs"`
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	Heading  float64  `json:"hdg"`
	Speed    float64  `json:"kt"`
	Phase    string   `json:"phase"`
	Type     string   `json:"type"`
	CWT      string   `json:"cwt,omitempty"`
	Departs  bool     `json:"dep"`
	Path     []string `json:"path,omitempty"` // what is left of its route
	// Track is the number of its track, Seen whether the tower sees it, and
	// Eyes that nothing else does: its transponder is off.
	Track int      `json:"track"`
	Seen  bool     `json:"seen,omitempty"`
	Eyes  bool     `json:"eyes,omitempty"`
	Notes []string `json:"notes,omitempty"`
	Code  string   `json:"code,omitempty"`
}

type target struct {
	Callsign string  `json:"cs"`
	Type     string  `json:"type"`
	CWT      string  `json:"cwt,omitempty"`
	Said     string  `json:"said"`
	Types    bool    `json:"types,omitempty"`
	From     string  `json:"from,omitempty"`
	To       string  `json:"to,omitempty"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Alt      *int    `json:"alt"` // null if it does not report one
	Speed    int     `json:"kt"`
	Heading  int     `json:"hdg"`
	// Number, State, Notes and Code are of the track; Code is the one that is
	// received. Reported is who it says it is, if no flight plan goes with it.
	Number   int      `json:"track"`
	State    string   `json:"state"`
	Notes    []string `json:"notes,omitempty"`
	Code     string   `json:"code,omitempty"`
	Reported string   `json:"reported,omitempty"`
	Seen     bool     `json:"seen,omitempty"` // by the tower, at the height Up
	Up       *int     `json:"up,omitempty"`
	VFR      bool     `json:"vfr,omitempty"`
	Ours     bool     `json:"ours,omitempty"` // on the approach frequency
	Tower    bool     `json:"tower,omitempty"`
	Runway   string   `json:"rwy,omitempty"`
	Final    float64  `json:"final,omitempty"`
	Alert    string   `json:"alert,omitempty"` // the aircraft it is too close to
	// Sector is the radar position that has it, or that it is offered to.
	Sector string `json:"sector,omitempty"`
	viceair.Track
}

type runway struct {
	ID       string   `json:"id"`
	Occupied []string `json:"occupied"`
	Closed   string   `json:"closed,omitempty"`
	Use      []string `json:"use"` // the ends in use
}

type closure struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

type caption struct {
	ID      int       `json:"id"`
	Channel string    `json:"ch"`
	Pilot   bool      `json:"pilot"`
	Who     string    `json:"who"`
	From    string    `json:"from"`
	To      string    `json:"to"`
	Text    string    `json:"text"`
	Speech  string    `json:"speech,omitempty"` // the words, as they are to be spoken
	Voice   string    `json:"voice,omitempty"`  // whose voice it is, if not that of From
	Tone    string    `json:"tone,omitempty"`   // busy or urgent
	At      time.Time `json:"at"`
	End     time.Time `json:"end"`
	Now     bool      `json:"now,omitempty"` // still being said
	Blocked bool      `json:"blocked,omitempty"`
	Typed   bool      `json:"typed,omitempty"`   // written by a pilot who cannot talk
	Waiting bool      `json:"waiting,omitempty"` // for the frequency
}

type finding struct {
	At       time.Time `json:"at"`
	Severity string    `json:"severity"`
	Text     string    `json:"text"`
	Rule     string    `json:"rule"`
	Position string    `json:"position"`
	Mine     bool      `json:"mine"`
}

func (s *Server) snapshot() state {
	st := state{Version: APIVersion, Office: s.office, Rate: s.rate, Trouble: s.trouble, Voice: s.voice.voiced}
	if s.g == nil {
		return st
	}
	st.Save = s.g.Save.ID
	if s.g.Shift != nil {
		st.Shift = s.shift()
	}
	st.Lesson = s.lessonNow()
	return st
}

func round(x float64, places int) float64 {
	p := math.Pow10(places)
	return math.Round(x*p) / p
}

func (s *Server) shift() *shift {
	g := s.g.Shift
	w, m := g.Air.Weather(), g.Metrics()
	v := &shift{ID: g.ID, Kind: string(g.Setup.Kind), Role: string(g.Role), Facility: g.F.ID, Player: g.Player, Now: g.Now(), Elapsed: g.Elapsed().Seconds(),
		Length: g.Length.Seconds(), Stopped: g.Stopped(), Pushes: g.PushControl, Flow: g.Flow(), Weather: w, Wind: w.Spoken(g.F.MagVarWest), Off: m.Departures, On: m.Arrivals,
		Offered: g.Air.Offered(), Closed: []closure{}, Runways: []runway{}, Handoffs: []coord.Handoff{}, Calls: []coord.Call{}, Reliefs: []coord.Relief{}, Findings: []finding{}, Flights: []flight{}, Radio: []caption{}}
	if v.ATIS = g.Information(); v.ATIS != nil {
		for i := len(g.Broadcasts) - 2; i >= 0 && len(v.Letters) < 6; i-- {
			b := g.Broadcasts[i]
			v.Letters = append(v.Letters, letter{b.Letter, b.At, b.Why, b.Text})
		}
	}
	if v.Storms = g.Air.Storms(); v.Storms == nil {
		v.Storms = []engine.Storm{}
	}
	v.InCharge, v.Staffing = g.InCharge, g.Suggested
	if v.Offered == nil {
		v.Offered = []string{}
	}
	if g.Mentor != "" {
		v.Mentor = s.person(g.Mentor)
	}
	works := map[string]string{}
	for _, p := range g.F.Positions {
		b := g.Board.Positions[p.ID]
		if b == nil {
			continue
		}
		at := g.Board.Working(p.ID)
		works[p.ID] = at
		x := position{ID: p.ID, Kind: p.Kind, Name: positionName(g.F, &p), Freq: p.Frequency, Staff: g.Board.Staff(p.ID), Into: b.Into,
			Open: slices.Contains(g.Positions, p.ID)}
		x.Mine = x.Staff == g.Player
		x.Who = s.person(x.Staff)
		if c := g.Channels[p.ID]; c != nil && c.Current != nil {
			x.Air = c.Current.From
		}
		v.Positions = append(v.Positions, x)
	}
	for _, f := range g.Flights() {
		if f.Phase == engine.Enroute || f.Phase == engine.Parked && g.Now().Sub(f.In) > 5*time.Minute {
			continue
		}
		v.Flights = append(v.Flights, s.flight(f, works))
	}
	s.surface(v)
	s.targets(v)
	use := map[string][]string{}
	for _, fl := range g.F.Flows {
		if fl.ID != g.Flow() {
			continue
		}
		for _, end := range slices.Concat(fl.Arrivals, fl.Departures) {
			if r, _ := g.F.Runway(end); r != nil && !slices.Contains(use[r.ID], end) {
				use[r.ID] = append(use[r.ID], end)
			}
		}
	}
	for _, r := range g.F.Runways {
		x := runway{ID: r.ID, Occupied: []string{}, Closed: g.Surf.Closed(r.ID), Use: append([]string{}, use[r.ID]...)}
		for _, t := range g.Surf.Occupants(r.ID) {
			x.Occupied = append(x.Occupied, t.Callsign)
		}
		v.Runways = append(v.Runways, x)
	}
	for _, t := range g.F.Taxiways() {
		if why := g.Surf.Closed(t); why != "" {
			v.Closed = append(v.Closed, closure{t, why})
		}
	}
	for _, h := range g.Board.Handoffs {
		if h.State == coord.Offered || h.State == coord.Accepted {
			v.Handoffs = append(v.Handoffs, *h)
		}
	}
	for _, c := range g.Board.Calls {
		if c.State != coord.Ended || g.Now().Sub(c.Since) < time.Minute {
			v.Calls = append(v.Calls, *c)
		}
	}
	for _, r := range g.Board.Reliefs {
		if r.Done.IsZero() {
			v.Reliefs = append(v.Reliefs, *r)
		}
	}
	for _, f := range g.Findings[max(0, len(g.Findings)-30):] {
		v.Findings = append(v.Findings, finding{f.At, f.Severity.String(), f.Text, f.Rule, f.Position, f.By == g.Player})
	}
	s.captions(v)
	return v
}

// person is the name of somebody on a position.
func (s *Server) person(id string) string {
	switch {
	case id == s.g.Shift.Player:
		return "You"
	case engine.IsAI(id):
		return "Computer"
	}
	if s.g.World != nil {
		if p := s.g.World.Person(id); p != nil {
			return p.Name
		}
	}
	return id
}

func (s *Server) flight(f *engine.Flight, works map[string]string) flight {
	g := s.g.Shift
	v := flight{Callsign: f.Callsign, ATIS: f.HasATIS, ToName: shortest(f.Filed.DestNames), Said: f.Said(), Type: f.Type, CWT: f.CWT, From: f.Origin, To: f.Dest, Departure: f.Departure, Phase: string(f.Phase),
		Runway: f.Runway, StandID: f.Stand, Squawk: f.Filed.Squawk, Altitude: f.Filed.Altitude, Cruise: f.Filed.Cruise, SID: f.Filed.Procedure,
		Exit: f.Filed.Exit, Route: f.Filed.Route, Owner: g.Board.Owners[f.Callsign], Cleared: f.Crew.Cleared, Confirmed: f.Crew.Confirmed,
		Landing: f.Crew.Landing, Wants: string(f.Request), Ready: f.Filed.Ready, Slot: f.Slot, NoGate: f.GateBusy != "", Lost: g.Silent(f)}
	if k := g.Seen(f.Callsign); k != nil && f.Phase == engine.Final {
		v.Miles = round(s.toThreshold(k, f.Runway), 1)
		v.Seconds = round(v.Miles/max(60, k.Speed)*3600, 0)
	}
	v.Works = works[v.Owner]
	v.Plan = s.planOf(f)
	if v.Wants != "" {
		v.WantsAt = f.RequestAt
	}
	if n := g.F.Node(f.Stand); n != nil {
		v.Stand = n.Label
	}
	if h := g.Board.Pending(f.Callsign); h != nil {
		v.Pending = h.To
	}
	if a := g.Surf.Get(f.Callsign); a != nil {
		v.Ground, v.Blocked, v.BlockedBy = string(a.Phase), a.Blocked, a.BlockedBy
		if !s.follows(f, a, &v) {
			return v
		}
		if a.Leg < len(a.Path) && !g.Astray(f.Callsign) {
			v.Taxi = ground.TaxiwaysOf(g.F, a.Path[a.Leg:])
		}
		for r, use := range a.Grants {
			v.Grants = append(v.Grants, strings.ReplaceAll(string(use), "_", " ")+" "+r)
		}
		slices.Sort(v.Grants)
		if a.Phase == ground.HoldShort {
			v.Awaits, v.Holds = string(g.Awaits(f)), a.BlockedBy
			if v.Holds == "" && a.Leg+1 < len(a.Path) {
				if e := g.F.EdgeBetween(a.Path[a.Leg], a.Path[a.Leg+1]); e != nil && len(e.Protects) > 0 {
					v.Holds = strings.Join(e.Protects, " ")
				}
			}
		}
	}
	if n := len(f.Clearances); n > 0 {
		c := f.Clearances[n-1]
		v.Told, v.ToldAt, v.Readback = c.Text, c.Issued, string(c.Readback)
		if c.Readback == order.ReadbackOK || c.Readback == order.ReadbackWrong {
			v.Readback = "given" // whether it was right is for the controller to hear
		}
		if c.Exec == order.Refused || c.Exec == order.Lost {
			v.Readback = string(c.Exec)
		}
	}
	return v
}

// follows keeps what was last known of an aircraft on the ground that nobody
// can see any more. It returns false if there is no more to say.
func (s *Server) follows(f *engine.Flight, a *ground.Aircraft, v *flight) bool {
	if s.seen == nil {
		s.seen = map[string]string{}
	}
	if s.g.Shift.Seen(f.Callsign) != nil || a.Phase == ground.AtStand || s.seen[f.Callsign] == "" {
		s.seen[f.Callsign] = v.Ground
		return true
	}
	v.Ground, v.Blocked, v.BlockedBy = s.seen[f.Callsign], "", ""
	return false
}

// surface gives the aircraft on the ground as they are known: from what they
// broadcast, or because the tower sees them. This is a picture made for the
// game; it is no claim that the airport has such a display.
func (s *Server) surface(v *shift) {
	g := s.g.Shift
	v.Surface = []mark{}
	for _, t := range g.Eyes.Tracks() {
		a := g.Surf.Get(t.Of())
		if t.Airborne || a == nil {
			continue
		}
		p := g.F.Project(t.Lat, t.Lon)
		x := mark{Callsign: t.Callsign, Track: t.ID, X: round(p.X, 1), Y: round(p.Y, 1), Heading: round(a.Heading, 0), Speed: round(t.Speed, 0),
			Phase: string(a.Phase), Type: a.Type, CWT: a.CWT, Seen: t.InSight, Eyes: slices.Equal(t.Sources, []surveil.Source{surveil.Visual}), Notes: t.Notes, Code: t.Code}
		if x.Callsign == "" {
			x.Callsign, x.Type, x.CWT = "#"+strconv.Itoa(t.ID), "", ""
			v.Surface = append(v.Surface, x)
			continue
		}
		if f := g.Flight(t.Callsign); f != nil {
			x.Departs = f.Departure
			if a.Leg < len(a.Path) && !g.Astray(t.Callsign) {
				x.Path = a.Path[a.Leg:]
			}
		}
		v.Surface = append(v.Surface, x)
	}
	for _, c := range g.Vehicles() { // the tower sees them
		v.Surface = append(v.Surface, mark{Callsign: c.ID, X: round(c.P.X, 1), Y: round(c.P.Y, 1), Heading: round(c.Heading, 0), Phase: "vehicle", Type: c.Name, Seen: true})
	}
	slices.SortFunc(v.Surface, func(a, b mark) int { return strings.Compare(a.Callsign, b.Callsign) })
}

// targets gives the aircraft in the air as radar and the broadcasts show them.
// What is written beside one comes from the flight plan that its track is
// associated with, and from what the controllers have told it.
func (s *Server) targets(v *shift) {
	g := s.g.Shift
	var tracks map[string]viceair.Track
	if a, ok := g.Air.(*viceair.Air); ok {
		tracks = a.Tracks()
	}
	v.Targets, v.Unseen = []target{}, []string{}
	shown := map[string]bool{}
	for _, k := range g.Eyes.Tracks() {
		if !k.Airborne {
			continue
		}
		x := target{Callsign: k.Callsign, Number: k.ID, State: string(k.State), Notes: k.Notes, Code: k.Code, Lat: round(k.Lat, 5), Lon: round(k.Lon, 5),
			Speed: int(k.Speed), Heading: int(math.Round(math.Mod(k.Course+g.F.MagVarWest+360, 360))), Seen: k.InSight, Alt: k.Altitude}
		if k.InSight {
			if t, ok := g.Air.Target(k.Of()); ok {
				up := int(t.Altitude/100) * 100
				x.Up = &up
			}
		}
		if k.Code == "1200" || k.Callsign == "" {
			x.VFR = k.Code == "1200"
			x.Callsign = "#" + strconv.Itoa(k.ID)
			if k.Reported != "" {
				x.Reported = k.Reported
			}
			v.Targets = append(v.Targets, x)
			continue
		}
		t, ok := g.Air.Target(k.Callsign)
		if !ok { // a flight plan of somebody who is not in the air
			if f := g.Flight(k.Callsign); f != nil {
				x.Type, x.CWT, x.From, x.To = f.Type, f.CWT, f.Origin, f.Dest
			}
			v.Targets = append(v.Targets, x)
			continue
		}
		shown[k.Callsign] = true
		x.Type, x.CWT, x.Said, x.From, x.To = t.Type, t.CWT, engine.CallName(t.Callsign, t.Telephony), t.Origin, t.Dest
		x.Types = g.Types(t.Callsign)
		x.VFR, x.Ours, x.Tower, x.Runway, x.Track = t.VFR, t.Ours, t.OnTower, t.Runway, tracks[t.Callsign]
		if t.Runway != "" {
			x.Final = round(s.toThreshold(k, t.Runway), 1)
		}
		if c := g.Cockpit(t.Callsign); c != nil {
			// What it was told, which need not be what it does.
			if c.Told != 0 {
				x.Track.Altitude = c.Told
			}
			if c.ToldHeading != 0 && x.Track.Heading != 0 {
				x.Track.Heading = c.ToldHeading
			}
		}
		if x.Ours || x.Mine || x.Offered {
			x.Sector = g.RadarOf(t.Callsign)
		}
		v.Targets = append(v.Targets, x)
	}
	for _, t := range g.Air.Targets() {
		if t.Airborne && t.Ours && !t.VFR && !shown[t.Callsign] {
			v.Unseen = append(v.Unseen, t.Callsign) // talks here, and is on no display
		}
	}
	for _, l := range g.Locals() { // on the tower's display and in its windows
		lat, lon := g.F.Unproject(l.P)
		alt := int(l.Altitude/100) * 100
		v.Targets = append(v.Targets, target{Callsign: l.Callsign, Said: l.Callsign, Type: l.Type, Lat: round(lat, 5), Lon: round(lon, 5), Alt: &alt, Up: &alt, Speed: 90,
			Heading: int(math.Round(math.Mod(l.Course+g.F.MagVarWest+360, 360))), Code: "1200", State: "associated", VFR: true, Tower: true, Seen: true, Runway: l.Runway})
	}
	// Aircraft that are close or about to be, as far as anybody can tell.
	for i := range v.Targets {
		a := &v.Targets[i]
		for j := i + 1; j < len(v.Targets); j++ {
			b := &v.Targets[j]
			if !a.VFR && !b.VFR && !a.Tower && !b.Tower && (a.Ours || b.Ours) && tooClose(g.F, a, b) {
				a.Alert, b.Alert = b.Callsign, a.Callsign
			}
		}
	}
}

// toThreshold is how many miles a track is from the end of a runway.
func (s *Server) toThreshold(k *surveil.Track, end string) float64 {
	f := s.g.Shift.F
	r, i := f.Runway(end)
	if r == nil {
		return 0
	}
	return f.Project(k.Lat, k.Lon).Dist(f.Node(r.Ends[i].Node).P) / 6076.12
}

// positionName is what a position is called on the screens. All sectors of a
// center have one name on the radio, so theirs is that of the sector.
func positionName(f *facility.Facility, p *facility.Position) string {
	if !f.Airspace.Enroute {
		return p.RadioName
	}
	if p.Sector != nil && len(f.Positions) > 1 {
		return "Sector " + p.Sector.ID + " (" + p.Sector.Name + ")"
	}
	words := strings.Fields(strings.ToLower(f.Name))
	for i, w := range words {
		if at := strings.IndexFunc(w, func(r rune) bool { return r >= 'a' && r <= 'z' }); at >= 0 && w != "and" {
			words[i] = w[:at] + strings.ToUpper(w[at:at+1]) + w[at+1:]
		}
	}
	return strings.Join(words, " ")
}

// tooClose reports whether two aircraft are, or on their present tracks will be
// within half a minute, closer than radar separation and 900 feet.
func tooClose(f *facility.Facility, a, b *target) bool {
	if a.Alt == nil || b.Alt == nil || math.Abs(float64(*a.Alt-*b.Alt)) >= 900 {
		return false
	}
	p, q := f.Project(a.Lat, a.Lon), f.Project(b.Lat, b.Lon)
	at := func(sec float64) float64 {
		move := func(p facility.Point, t *target) facility.Point {
			h := (float64(t.Heading) - f.MagVarWest) * math.Pi / 180
			d := float64(t.Speed) * 1.68781 * sec
			return facility.Point{X: p.X + d*math.Sin(h), Y: p.Y + d*math.Cos(h)}
		}
		return move(p, a).Dist(move(q, b)) / 6076.12
	}
	return at(0) < f.Separation() || at(30) < f.Separation()
}

// captions puts what is said on the frequencies into words, newest last.
func (s *Server) captions(v *shift) {
	g := s.g.Shift
	name := map[string]string{}
	for _, p := range g.F.Positions {
		name[p.ID] = p.RadioName
	}
	who := func(id string) string {
		if n := name[id]; n != "" {
			return n
		}
		if f := g.Flight(id); f != nil {
			return f.Said()
		}
		if t, ok := g.Air.Target(id); ok {
			return engine.CallName(id, t.Telephony)
		}
		return id
	}
	// How often somebody has spoken on each frequency in the last minute.
	crowded := map[string]int{}
	for i := len(g.Radio) - 1; i >= 0 && g.Now().Sub(g.Radio[i].Start) < time.Minute; i-- {
		crowded[g.Radio[i].Channel]++
	}
	add := func(t radio.Transmission, now bool) {
		c := caption{ID: t.ID, Channel: t.Channel, Pilot: t.Speaker != radio.Controller, Who: who(t.From), From: t.From, To: t.To, Text: t.Text, Speech: t.Text,
			At: t.Start, End: t.End, Now: now, Blocked: t.Blocked, Typed: t.Typed}
		if t.Typed {
			c.Speech = ""
		}
		if a, ok := g.Air.(*viceair.Air); ok && c.Pilot {
			c.Text = a.Written(c.Text)
		}
		if t.Speaker == radio.Controller {
			name := who(t.To)
			if name == t.To { // to nobody in particular, or to nobody known
				name = ""
			}
			c.Text = radio.Shown(c.Text, name)
		}
		if c.Channel == "" {
			c.Channel = t.From
			if c.Pilot {
				c.Channel = t.To
			}
		}
		if !c.Pilot {
			c.Voice = g.Board.Staff(t.From) // a coworker sounds the same at any position
		}
		if l := strings.ToLower(t.Text); strings.Contains(l, "mayday") || strings.Contains(l, "pan-pan") || strings.Contains(l, "minimum fuel") {
			c.Tone = string(voice.Urgent)
		} else if crowded[c.Channel] >= 7 {
			c.Tone = string(voice.Busy)
		}
		v.Radio = append(v.Radio, c)
	}
	for _, t := range g.Radio[max(0, len(g.Radio)-120):] {
		add(t, false)
	}
	if a, ok := g.Air.(*viceair.Air); ok {
		if p := g.F.Radar(); p != nil && engine.IsAI(g.Board.Staff(p.ID)) {
			for _, x := range a.Exchanges() {
				if x.At.Before(g.Start()) || x.Text == "" {
					continue
				}
				said := x.At.Add(radio.Duration(x.Text))
				v.Radio = append(v.Radio, caption{Channel: p.ID, Who: p.RadioName, From: p.ID, To: x.Callsign, Text: x.Text, Speech: x.Text, At: x.At, End: said, Now: g.Now().Before(said)})
				if x.Reply != "" {
					end := said.Add(time.Second + radio.Duration(x.Reply))
					if !g.Now().Before(said) {
						v.Radio = append(v.Radio, caption{Channel: p.ID, Pilot: true, Who: who(x.Callsign), From: x.Callsign, To: p.ID, Text: a.Written(x.Reply), Speech: x.Reply, At: said, End: end, Now: g.Now().Before(end)})
					}
				}
			}
		}
	}
	slices.SortStableFunc(v.Radio, func(a, b caption) int { return a.At.Compare(b.At) })
	for _, id := range g.Board.IDs() {
		if c := g.Channels[id]; c != nil && c.Current != nil {
			add(*c.Current, true)
		}
		if c := g.Channels[id]; c != nil {
			for _, t := range c.Queue {
				if t.Speaker == radio.Controller {
					w := *t
					w.Start = g.Now()
					add(w, false)
					v.Radio[len(v.Radio)-1].Waiting = true
				}
			}
		}
	}
}

// shortest is what people call a place that has several names.
func shortest(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return slices.MinFunc(names, func(a, b string) int { return len(a) - len(b) })
}
