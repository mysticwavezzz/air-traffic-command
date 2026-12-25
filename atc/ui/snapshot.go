package ui

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/radio"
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
}

type shift struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	Role      string          `json:"role"`
	Facility  string          `json:"facility"`
	Player    string          `json:"player"`
	Mentor    string          `json:"mentor,omitempty"`
	Now       time.Time       `json:"now"`
	Elapsed   float64         `json:"elapsed_s"`
	Length    float64         `json:"length_s"`
	Flow      string          `json:"flow"`
	Weather   engine.Weather  `json:"weather"`
	Wind      string          `json:"wind"`
	Positions []position      `json:"positions"`
	Flights   []flight        `json:"flights"`
	Surface   []mark          `json:"surface"`
	Targets   []target        `json:"targets"`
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
	Stopped   bool            `json:"releases_stopped,omitempty"` // departures wait for a release from approach
	// Staffing is a change of positions that whoever is in charge suggests.
	Staffing *engine.Staffing `json:"staffing,omitempty"`
	Off      int              `json:"departures"`
	On       int              `json:"arrivals"`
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
	Type      string    `json:"type"`
	CWT       string    `json:"cwt,omitempty"`
	From      string    `json:"from,omitempty"`
	To        string    `json:"to,omitempty"`
	ToName    string    `json:"to_name,omitempty"`
	Departure bool      `json:"dep"`
	Phase     string    `json:"phase"`
	Ground    string    `json:"ground,omitempty"` // its phase on the surface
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
	Lost      bool      `json:"lost,omitempty"` // no radio contact
	Miles     float64   `json:"miles,omitempty"`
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
}

type target struct {
	Callsign string  `json:"cs"`
	Type     string  `json:"type"`
	CWT      string  `json:"cwt,omitempty"`
	Said     string  `json:"said"`
	From     string  `json:"from,omitempty"`
	To       string  `json:"to,omitempty"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Altitude int     `json:"alt"`
	Speed    int     `json:"kt"`
	Heading  int     `json:"hdg"`
	VFR      bool    `json:"vfr,omitempty"`
	Ours     bool    `json:"ours,omitempty"` // on the approach frequency
	Tower    bool    `json:"tower,omitempty"`
	Runway   string  `json:"rwy,omitempty"`
	Final    float64 `json:"final,omitempty"`
	Alert    string  `json:"alert,omitempty"` // the aircraft it is too close to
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
		Length: g.Length.Seconds(), Stopped: g.Stopped(), Flow: g.Flow(), Weather: w, Wind: w.Spoken(g.F.MagVarWest), Off: m.Departures, On: m.Arrivals,
		Offered: g.Air.Offered(), Closed: []closure{}, Runways: []runway{}, Handoffs: []coord.Handoff{}, Calls: []coord.Call{}, Reliefs: []coord.Relief{}, Findings: []finding{}, Flights: []flight{}, Radio: []caption{}}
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
	for _, a := range g.Surf.All() {
		x := mark{Callsign: a.Callsign, X: round(a.P.X, 1), Y: round(a.P.Y, 1), Heading: round(a.Heading, 0), Speed: round(a.Speed/1.68781, 0),
			Phase: string(a.Phase), Type: a.Type, CWT: a.CWT}
		if f := g.Flight(a.Callsign); f != nil {
			x.Departs = f.Departure
		}
		if a.Leg < len(a.Path) {
			x.Path = a.Path[a.Leg:]
		}
		v.Surface = append(v.Surface, x)
	}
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
		x := runway{ID: r.ID, Occupied: []string{}, Closed: g.Surf.Closed(r.ID), Use: use[r.ID]}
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
	v := flight{Callsign: f.Callsign, ToName: shortest(f.Filed.DestNames), Said: f.Said(), Type: f.Type, CWT: f.CWT, From: f.Origin, To: f.Dest, Departure: f.Departure, Phase: string(f.Phase),
		Runway: f.Runway, StandID: f.Stand, Squawk: f.Filed.Squawk, Altitude: f.Filed.Altitude, Cruise: f.Filed.Cruise, SID: f.Filed.Procedure,
		Exit: f.Filed.Exit, Route: f.Filed.Route, Owner: g.Board.Owners[f.Callsign], Cleared: f.Crew.Cleared, Confirmed: f.Crew.Confirmed,
		Landing: f.Crew.Landing, Wants: string(f.Request), Ready: f.Filed.Ready, Lost: g.Now().Before(f.LostTill), Miles: round(f.Miles, 1),
		Seconds: round(f.Seconds, 0)}
	v.Works = works[v.Owner]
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
		if a.Leg < len(a.Path) {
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
		if c.Exec == order.Refused || c.Exec == order.Lost {
			v.Readback = string(c.Exec)
		}
	}
	return v
}

func (s *Server) targets(v *shift) {
	g := s.g.Shift
	var tracks map[string]viceair.Track
	if a, ok := g.Air.(*viceair.Air); ok {
		tracks = a.Tracks()
	}
	v.Targets = []target{}
	for _, t := range g.Air.Targets() {
		if !t.Airborne {
			continue
		}
		x := target{Callsign: t.Callsign, Type: t.Type, CWT: t.CWT, Said: engine.CallName(t.Callsign, t.Telephony), From: t.Origin, To: t.Dest,
			Lat: round(t.Lat, 5), Lon: round(t.Lon, 5), Altitude: int(t.Altitude), Speed: int(t.Speed), Heading: int(math.Round(t.Heading)),
			VFR: t.VFR, Ours: t.Ours, Tower: t.OnTower, Runway: t.Runway, Final: round(t.Final, 1), Track: tracks[t.Callsign]}
		if x.Ours || x.Mine || x.Offered {
			x.Sector = g.RadarOf(t.Callsign)
		}
		v.Targets = append(v.Targets, x)
	}
	// Aircraft that are close or about to be.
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
	if math.Abs(float64(a.Altitude-b.Altitude)) >= 900 {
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
			At: t.Start, End: t.End, Now: now, Blocked: t.Blocked}
		if a, ok := g.Air.(*viceair.Air); ok && c.Pilot {
			c.Text = a.Written(c.Text)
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
