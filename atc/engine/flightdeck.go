package engine

import (
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/pilot"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/util"
)

// Cockpit is the flight deck of an aircraft in the air and what its crew has
// in mind. The airborne simulation flies the aircraft; the crew watches it,
// asks for what it needs, and now and then gets something wrong.
type Cockpit struct {
	Callsign string       `json:"callsign"`
	Traits   pilot.Traits `json:"traits"`
	Deck     pilot.Deck   `json:"deck"`
	// Fuel is how many minutes the crew can still be delayed before it has
	// to say so. Only arrivals count it.
	Fuel float64 `json:"fuel_min,omitempty"`

	// Request is what the crew has asked for in the air and not been told.
	Request  pilot.Need `json:"request,omitempty"`
	AskedAt  time.Time  `json:"asked_at,omitzero"`
	Asks     int        `json:"asks,omitempty"`
	Turn     int        `json:"turn,omitempty"` // the heading it wants
	Weather  string     `json:"weather,omitempty"`
	Avoiding bool       `json:"avoiding,omitempty"`
	Declared pilot.Need `json:"declared,omitempty"` // low fuel, once said
	Trouble  string     `json:"trouble,omitempty"`  // an emergency besides fuel
	// Alternate is where the crew wants to go instead, or goes.
	Alternate string `json:"alternate,omitempty"`
	place     string // what it is called

	// Told is the altitude the controller assigned, which the crew may have
	// understood or set wrong.
	Told        int `json:"told_altitude_ft,omitempty"`
	ToldHeading int `json:"told_heading,omitempty"`
	lapse       string
	lapseAt     time.Time
	wrong       string // what was read back wrong and not corrected yet
	wrongAt     time.Time
	said, words string // the instruction it got wrong, as commands and as it was spoken
	by          string
	seen        time.Time
	level       time.Time // since when it has been level below where it wants to be
	turned      time.Time // since when it has been on a heading
	watched     bool

	Lower    int       `json:"lower,omitempty"` // the altitude it would like for a better ride
	Bumps    int       `json:"bumps,omitempty"` // how often it has asked for one
	bumpy    time.Time // since when it has been rough
	Rushed   bool      `json:"rushed,omitempty"` // it has not had the time to prepare the approach
	Prepared time.Time `json:"prepared,omitzero"`
}

// Deviation is an aircraft that does something other than it was cleared to.
type Deviation struct {
	ID       int       `json:"id"`
	Callsign string    `json:"callsign"`
	Position string    `json:"position"`
	Kind     string    `json:"kind"` // altitude, heading, taxi
	Text     string    `json:"text"`
	Pilot    bool      `json:"pilot"` // the instruction and the readback were right
	Event    uint64    `json:"event"`
	At       time.Time `json:"at"`
	Notified bool      `json:"notified"` // the crew was told to call the facility
	Account  string    `json:"account"`  // the crew's own report
}

// look is how often, in ticks, crews look at their instruments.
const look = 5

func (s *Session) stable(callsign, what string) uint32 {
	h := fnv.New32a()
	fmt.Fprint(h, s.Cfg.Seed, callsign, what)
	return h.Sum32() >> 7
}

// Cockpits returns the crews in flight, in callsign order.
func (s *Session) Cockpits() []*Cockpit {
	var cs []*Cockpit
	for _, k := range util.Keys(s.cockpits) {
		cs = append(cs, s.cockpits[k])
	}
	return cs
}

// Cockpit returns the flight deck of an aircraft in flight, or nil.
func (s *Session) Cockpit(callsign string) *Cockpit { return s.cockpits[callsign] }

// flightDecks has the crews in the air look at their instruments and out of
// the window, and say what they need to.
func (s *Session) flightDecks() {
	storms := s.Air.Storms()
	for _, t := range s.Air.Targets() {
		if !t.Airborne || t.VFR {
			continue
		}
		c := s.cockpits[t.Callsign]
		if c == nil {
			c = &Cockpit{Callsign: t.Callsign, Fuel: 55 + float64(s.stable(t.Callsign, "fuel")%50)}
			if f := s.flights[t.Callsign]; f != nil {
				c.Traits = f.Crew.Traits
			} else {
				c.Traits = s.stranger(t.Callsign, pilot.NewTraits(newRand(uint64(s.stable(t.Callsign, "crew")))))
			}
			if s.Cfg.ErrorRate > 0 && s.stable(t.Callsign, "trouble")%seldom == 0 {
				c.Trouble = troubles[int(s.stable(t.Callsign, "which"))%len(troubles)]
			}
			s.cockpits[t.Callsign] = c
		}
		c.seen = s.Now()
		d, ok := s.Air.Deck(t.Callsign)
		if !ok {
			continue
		}
		arriving := t.Dest == s.F.ID
		c.concerns(&d, arriving)
		d.Configure(arriving, t.Final, s.Air.Limits(t.Type))
		d.Intention = c.intends(d, t, arriving)
		c.Deck = d
		if arriving {
			c.Fuel -= look / 60.0
		}
		s.conforms(c, t)
		if !t.Ours && !t.OnTower {
			if arriving && d.Lateral == "HOLD" && c.Fuel < plenty && c.Alternate == "" {
				s.diverts(c, t, "center") // which knows it needs to and lets it go
			}
			continue
		}
		if arriving {
			if c.Trouble != "" {
				s.trouble(c, t)
			}
			s.fuel(c, t)
		}
		if !d.Cleared && !t.OnTower {
			s.weather(c, t, storms)
			if !arriving && t.Ours {
				s.wishes(c, t)
			}
			if t.Ours {
				s.comfort(c, t, arriving)
			}
		}
	}
	for cs, c := range s.cockpits {
		if s.Now().Sub(c.seen) > 30*time.Second {
			delete(s.cockpits, cs)
		}
	}
}

func (c *Cockpit) concerns(d *pilot.Deck, arriving bool) {
	if c.Weather != "" {
		d.Concerns = append(d.Concerns, "weather "+c.Weather)
	}
	if arriving && c.Fuel < 10 {
		d.Concerns = append(d.Concerns, "fuel")
	}
	if c.Trouble != "" {
		d.Concerns = append(d.Concerns, c.Trouble+" emergency")
	}
	if c.Request != "" {
		d.Concerns = append(d.Concerns, "waiting for an answer")
	}
}

func (c *Cockpit) intends(d pilot.Deck, t Target, arriving bool) string {
	switch {
	case c.Avoiding:
		return "go around the weather, then resume"
	case c.Trouble != "":
		return "land at " + t.Dest + " as soon as possible"
	case c.Request != "":
		return "get an answer about " + strings.ReplaceAll(string(c.Request), "_", " ")
	case t.OnTower && arriving:
		return "land on runway " + t.Runway
	case d.Cleared:
		return "fly the " + d.Approach + " approach"
	case arriving:
		return "land at " + t.Dest
	case d.AssignedHeading != 0:
		return "fly the assigned heading until sent on course"
	}
	return "climb on course to " + t.Dest
}

// airAsk has a crew call. The request counts once it has been heard.
func (s *Session) airAsk(c *Cockpit, t Target, need pilot.Need, text string) {
	pos := s.radarOf(c.Callsign)
	if t.OnTower {
		pos = s.first("tower", "approach")
	}
	ch := s.Channels[pos]
	if ch == nil || ch.Waiting(c.Callsign) {
		return
	}
	c.AskedAt = s.Now()
	c.Asks++
	name := pos
	if p := s.F.Position(pos); p != nil {
		name = p.RadioName
	}
	ch.Add(radio.Transmission{Speaker: radio.PilotRequest, From: c.Callsign, To: pos, Text: name + ", " + CallName(t.Callsign, t.Telephony) + ", " + text,
		Ref: string(need), Urgency: urgency(need), NotUntil: s.Now()})
	s.log("pilot.request", event.SourceSim, "", c.Callsign, map[string]string{"need": string(need), "text": text})
}

// wishes has a departing crew that has been level low, or on a heading, for some
// minutes ask about it. Some never do, and nobody asks while it waits for an
// answer or has just had one.
func (s *Session) wishes(c *Cockpit, t Target) {
	d, now := c.Deck, s.Now()
	if d.Vertical != "ALT" || d.Altitude < 3000 || d.Altitude > 15000 {
		c.level = now
	}
	if d.AssignedHeading == 0 || d.Altitude < 4000 {
		c.turned = now
	}
	if c.level.IsZero() {
		c.level = now
	}
	if c.turned.IsZero() {
		c.turned = now
	}
	patience := time.Duration(150+200*(1-c.Traits.Chatty)) * time.Second
	if c.Traits.Chatty < 0.35 || c.Request != "" || c.Avoiding || c.Trouble != "" || !c.AskedAt.IsZero() && now.Sub(c.AskedAt) < 5*time.Minute {
		return
	}
	switch {
	case now.Sub(c.level) > patience:
		s.airAsk(c, t, pilot.NeedHigher, "level at "+altitude(d.Altitude)+", any chance of higher?")
	case now.Sub(c.turned) > patience+time.Minute:
		s.airAsk(c, t, pilot.NeedOnCourse, "when able we'd like on course")
	}
}

// rough says whether the air is rough at an altitude, by the wind near the
// ground, the storms around and the hour: in layers of some thousand feet that
// come and go. The weather data has no turbulence, so this is an assumption.
func (s *Session) rough(t Target) bool {
	w := s.Air.Weather()
	p := 0.03 + math.Max(0, float64(max(w.Gust, w.WindKnots)-14))*0.012
	for _, st := range s.Air.Storms() {
		a, b := s.F.Project(st.Lat, st.Lon), s.F.Project(t.Lat, t.Lon)
		if a.Dist(b)/feetPerMile < st.Radius+25 {
			p += 0.15
			break
		}
	}
	layer := fmt.Sprint("rough ", int(t.Altitude/4000), s.Now().Unix()/2400)
	return float64(s.stable("air", layer)%1000)/1000 < min(p, 0.4)
}

// comfort has crews ask for smoother air, and for time when the runway was
// changed on them late.
func (s *Session) comfort(c *Cockpit, t Target, arriving bool) {
	now := s.Now()
	if c.Request != "" || c.Avoiding || c.Trouble != "" || c.Declared != "" || !c.AskedAt.IsZero() && now.Sub(c.AskedAt) < 6*time.Minute {
		return
	}
	d := c.Deck
	if arriving && !s.turned.IsZero() && s.turned.After(now.Add(-4*time.Minute)) && c.Prepared.Before(s.turned) && t.Final < 30 && t.Final > 8 {
		c.Prepared = now
		if c.Traits.Experience < 0.55 || d.Workload > 0.7 {
			c.Rushed = true
			s.airAsk(c, t, pilot.NeedTime, "we need a few more minutes to set up for the new runway")
		}
		return
	}
	if d.Vertical == "ALT" && d.Altitude > 9000 && c.Bumps < 2 && s.rough(t) {
		if c.bumpy.IsZero() {
			c.bumpy = now
		}
		if now.Sub(c.bumpy) > time.Duration(60+240*c.Traits.Patience)*time.Second {
			c.bumpy, c.Bumps = time.Time{}, c.Bumps+1
			c.Lower = (d.Altitude - 4000) / 1000 * 1000
			s.airAsk(c, t, pilot.NeedRide, "we're getting "+[]string{"light chop", "moderate chop", "a rough ride"}[int(s.stable(c.Callsign, "ride"))%3]+" at "+altitude(d.Altitude)+", any chance of lower?")
		}
	} else {
		c.bumpy = time.Time{}
	}
}

// altitude is a height as a crew says it.
func altitude(ft int) string { return strconv.Itoa((ft + 50) / 100 * 100) }

// seldom is among how many arrivals there is one emergency. It is more often
// than in life, where most controllers have a few in a year.
const seldom = 1500

var troubles = []string{"medical", "engine"}

// trouble has a crew declare an emergency when it is near enough to be helped
// here.
func (s *Session) trouble(c *Cockpit, t Target) {
	if c.Declared == pilot.NeedPriority || t.Arriving && t.Final < 5 {
		return
	}
	text := "we have a passenger with chest pain, declaring a medical emergency, request priority and paramedics at the gate"
	if c.Trouble == "engine" {
		text = "mayday, mayday, mayday, we have shut down an engine, request the longest runway and the fire trucks"
	}
	c.Declared = pilot.NeedPriority
	s.airAsk(c, t, pilot.NeedPriority, text)
	s.Air.Prioritize(c.Callsign)
}

// fuel has a crew say that it cannot take much more delay. "Minimum fuel"
// is information and asks for no priority; an emergency does.
func (s *Session) fuel(c *Cockpit, t Target) {
	if t.Arriving && t.Final < 12 {
		return
	}
	// With no runway to land on, and the fuel to go somewhere else running out,
	// it goes there. That is planned for, not an emergency.
	if c.Declared == "" && !t.OnTower && c.Fuel < plenty && (s.landing == "" && len(s.F.Flows) > 0 || c.Deck.Lateral == "HOLD") {
		if as := s.Air.Alternates(c.Callsign); len(as) > 0 {
			switch {
			case c.Alternate != "" && s.Now().Sub(c.AskedAt) > 90*time.Second && c.Fuel < 0: // it has asked
				s.airAsk(c, t, pilot.NeedNothing, "we can't wait any longer, diverting to "+as[0].Name) // 14 CFR 91.3
				s.diverts(c, t, "")
			case c.Request != pilot.NeedDivert && (c.Alternate == "" || s.Now().Sub(c.AskedAt) > 2*time.Minute):
				c.Alternate, c.place = as[0].ID, as[0].Name
				s.airAsk(c, t, pilot.NeedDivert, "we can't hold much longer, request diversion to "+as[0].Name)
			}
			return
		}
	}
	switch {
	case c.Fuel < -12 && c.Declared != pilot.NeedPriority:
		c.Declared = pilot.NeedPriority
		s.airAsk(c, t, pilot.NeedPriority, "mayday, mayday, mayday, low fuel, we need to land now")
		s.Air.Prioritize(c.Callsign)
	case c.Fuel < 0 && c.Declared == "":
		c.Declared = pilot.NeedFuel
		s.airAsk(c, t, pilot.NeedFuel, "minimum fuel")
	}
}

// plenty is how many minutes of delay a crew has left when it decides to go to
// its alternate.
const plenty = 8

// diverts sends an arrival to its alternate, or the nearest airport that will
// do. It flies there; nothing about it jumps.
func (s *Session) diverts(c *Cockpit, t Target, by string) bool {
	to := c.Alternate
	if as := s.Air.Alternates(c.Callsign); len(as) > 0 && !slices.ContainsFunc(as, func(a Alternate) bool { return a.ID == to }) {
		to = as[0].ID
	}
	if to == "" || s.Air.Divert(c.Callsign, to) != nil {
		return false
	}
	why := "no runway open"
	if s.landing != "" || len(s.F.Flows) == 0 {
		why = "too long a delay"
	}
	c.Alternate, c.Request, c.Told = to, "", 0
	s.log("flight.diverted", event.SourceSim, by, c.Callsign, map[string]string{"to": to, "instead_of": s.F.ID, "reason": why,
		"fuel_min": strconv.Itoa(int(math.Round(c.Fuel)))})
	if s.Cfg.World != nil {
		s.Cfg.World.Diverted(c.Callsign, to, why, s.Now())
	}
	return true
}

// weather has a crew look for cells ahead and ask to go around them. If
// nobody answers in time it turns by itself, as a pilot may and has to.
func (s *Session) weather(c *Cockpit, t Target, storms []Storm) {
	me := s.F.Project(t.Lat, t.Lon)
	h := (t.Heading - s.F.MagVarWest) * math.Pi / 180
	best, side := math.Inf(1), 1.0
	need := 0.0
	for _, w := range storms {
		p := s.F.Project(w.Lat, w.Lon)
		dx, dy := (p.X-me.X)/feetPerMile, (p.Y-me.Y)/feetPerMile
		on, off := dx*math.Sin(h)+dy*math.Cos(h), dx*math.Cos(h)-dy*math.Sin(h)
		if on < 0 || on > 16 || math.Abs(off) > w.Radius+1 || on >= best {
			continue
		}
		best = on
		side = -1 // the cell is to the right, so go left
		if off < 0 {
			side = 1
		}
		need = (w.Radius + 2 - math.Abs(off)) / math.Max(on, 3)
		c.Weather = fmt.Sprintf("%.0f miles ahead", on)
	}
	if math.IsInf(best, 1) {
		if c.Weather != "" && c.Avoiding && s.Now().Sub(c.AskedAt) > 40*time.Second {
			c.Avoiding = false
			s.airAsk(c, t, pilot.NeedNothing, "clear of the weather")
		}
		if !c.Avoiding {
			c.Weather = ""
			if c.Request == pilot.NeedDeviation {
				c.Request = ""
			}
		}
		return
	}
	turn := int(math.Min(40, math.Max(10, math.Round(math.Atan(need)*180/math.Pi/10)*10)))
	left := "right"
	if side < 0 {
		left = "left"
	}
	c.Turn = (int(math.Round(t.Heading/5))*5+int(side)*turn+359)%360 + 1
	since := s.Now().Sub(c.AskedAt)
	switch {
	case best < 4 && !c.Avoiding && c.Asks > 0 && since > 15*time.Second:
		// 14 CFR 91.3(b): the crew decides when there is no time to ask.
		if _, err := s.Air.Deviate(c.Callsign, c.Turn); err == nil {
			c.Avoiding, c.Request = true, ""
			s.airAsk(c, t, pilot.NeedNothing, "turning "+left+" for weather, we can't wait")
		}
	case c.AskedAt.IsZero() || c.Request == "" && !c.Avoiding && since > 2*time.Minute || c.Request == pilot.NeedDeviation && since > 45*time.Second:
		s.airAsk(c, t, pilot.NeedDeviation, fmt.Sprintf("request %d degrees %s for weather", turn, left))
	}
}

// answered has a crew in the air take an answer to what it asked. It returns
// false if the transmission was something else.
func (s *Session) airAnswer(t radio.Transmission) bool {
	c := s.cockpits[t.To]
	if len(t.Orders) == 0 {
		return false
	}
	k := t.Orders[0].Kind
	if c == nil || !isAnswer(k) || s.flights[t.To] != nil && c.Request == "" {
		return false
	}
	if t.Blocked {
		return true
	}
	name := t.To
	if x, ok := s.Air.Target(t.To); ok {
		name = CallName(x.Callsign, x.Telephony)
	}
	need, text := c.Request, "roger"
	switch {
	case need == pilot.NeedDeviation && k == order.Approve:
		if _, err := s.Air.Deviate(c.Callsign, c.Turn); err == nil {
			c.Avoiding = true
			text = "deviating, we'll call clear of weather"
		}
	case need == pilot.NeedDivert && k == order.Approve:
		if x, ok := s.Air.Target(t.To); ok && s.diverts(c, x, s.Board.Staff(t.From)) {
			text = "diverting to " + c.place + ", we'll climb to 11,000 on the way"
		}
	case need == pilot.NeedDivert && k == order.Unable:
		text = "roger, we have a few more minutes, then we have to go"
	case need == pilot.NeedDeviation && k == order.Unable:
		text = "roger, we'll need a turn soon"
	case need == pilot.NeedTime:
		c.Rushed = k != order.Approve
		text = "thanks, we'll be ready"
		if c.Rushed {
			text = "roger, we'll do our best"
		}
	case need == pilot.NeedHigher || need == pilot.NeedOnCourse || need == pilot.NeedRide:
		text = "roger, thanks"
		if k == order.StandBy {
			text = "standing by"
		} else if k == order.Unable {
			text = "no problem"
		}
	case k == order.StandBy:
		text = "standing by"
	}
	if k != order.StandBy {
		c.Request = ""
	}
	s.log("pilot.answered", event.SourceSim, "", c.Callsign, map[string]string{"need": string(need), "answer": string(k)})
	s.Channels[t.Channel].Add(radio.Transmission{Speaker: radio.PilotReadback, From: t.To, To: t.From, Text: text + ", " + name,
		NotUntil: s.Now().Add(time.Second - s.ago)})
	return true
}

func isAnswer(k order.Kind) bool {
	return k == order.Approve || k == order.Unable || k == order.StandBy || k == order.Roger
}

// answersAir has an AI radar controller answer the crews in the air.
// correctsAir suggests saying an instruction again that was read back wrong.
func (s *Session) correctsAir(pos string) bool {
	for _, c := range s.Cockpits() {
		if c.wrong == "" || c.said == "" || s.Now().Before(c.wrongAt) || s.radarOf(c.Callsign) != pos {
			continue
		}
		if t, ok := s.Air.Target(c.Callsign); !ok || !t.Ours {
			continue
		}
		s.advise.Kind, s.advise.Callsign, s.advise.Text = DoInstruct, c.Callsign, c.words
		s.advise.Orders = []order.Order{{Kind: order.Radar, Text: c.said}}
		return true
	}
	return false
}

func (s *Session) answersAir(who, pos string) bool {
	for _, c := range s.Cockpits() {
		if c.Request == "" || s.Now().Sub(c.AskedAt) < 4*time.Second {
			continue
		}
		t, ok := s.Air.Target(c.Callsign)
		if !ok || !t.Ours || s.radarOf(c.Callsign) != pos {
			continue
		}
		o := order.Order{Kind: order.Roger}
		if c.Request == pilot.NeedDeviation {
			o.Kind = order.Approve
			if !s.Air.Check(c.Callsign, fmt.Sprintf("H%03d", c.Turn)) {
				o.Kind, o.Text = order.Unable, "traffic"
			}
		}
		if c.Request == pilot.NeedDivert || c.Request == pilot.NeedTime {
			o.Kind = order.Approve
		}
		if c.Request == pilot.NeedRide {
			o.Kind, o.Text = order.Unable, "traffic"
			if cmd := "D" + strconv.Itoa(c.Lower/100); c.Lower > 0 && s.Air.Check(c.Callsign, cmd) {
				o = order.Order{Kind: order.Radar, Text: cmd}
			}
		}
		if c.Request == pilot.NeedHigher || c.Request == pilot.NeedOnCourse {
			o = s.grants(c)
		}
		text := order.Written.Transmission(CallName(t.Callsign, t.Telephony), []order.Order{o})
		if o.Kind == order.Radar {
			// The commands are not what is said.
			w, ok := s.Air.(interface {
				Words(callsign, commands string) (string, error)
			})
			if !ok {
				continue
			}
			said, err := w.Words(c.Callsign, o.Text)
			if err != nil {
				continue
			}
			text = said
		}
		if s.advise != nil {
			s.advise.Kind, s.advise.Callsign, s.advise.Orders, s.advise.Text = DoInstruct, c.Callsign, []order.Order{o}, text
			return true
		}
		if _, err := s.Instruct(who, policy.RoleController, c.Callsign, []order.Order{o}, text); err == nil {
			s.aiBusy[who] = s.Now().Add(radio.Duration(text) + 2*time.Second)
			return true
		}
	}
	return false
}

// grants is what a crew gets that asks for a higher altitude or to go on
// course: that, if nobody is in the way, and otherwise the reason.
func (s *Session) grants(c *Cockpit) order.Order {
	var try []string
	if c.Request == pilot.NeedOnCourse {
		for _, fix := range c.Deck.Route[:min(3, len(c.Deck.Route))] {
			try = append(try, "D"+fix)
		}
	} else {
		for up := 4000; up >= 2000; up -= 1000 {
			try = append(try, "C"+strconv.Itoa((c.Deck.Altitude+up+500)/1000*10))
		}
	}
	for _, cmd := range try {
		if s.Air.Check(c.Callsign, cmd) {
			return order.Order{Kind: order.Radar, Text: cmd}
		}
	}
	return order.Order{Kind: order.Unable, Text: "traffic"}
}

// slip decides how a crew gets a radar instruction wrong, if it does: by
// hearing it wrong, which its readback gives away, or by setting something
// else than it read back.
func (s *Session) slip(callsign, commands string) (heard, set, what string) {
	if s.cockpits[callsign] == nil || s.Cfg.ErrorRate == 0 {
		return commands, "", ""
	}
	return s.slips(callsign, commands, s.rng.Float64())
}

// slips is slip with the chance drawn already.
func (s *Session) slips(callsign, commands string, p float64) (heard, set, what string) {
	c := s.cockpits[callsign]
	miss := (0.003 + 0.022*(1-c.Traits.Experience)*(0.5+c.Deck.Workload)) * s.Cfg.ErrorRate
	if p >= miss*1.15 {
		return commands, "", ""
	}
	fs := strings.Fields(commands)
	for i, f := range fs {
		n, err := strconv.Atoi(f[1:])
		if err != nil {
			continue
		}
		var to, w string
		switch f[0] {
		case 'C', 'D':
			alt := n * 100
			wrong := alt + 1000
			if f[0] == 'C' && alt > int(c.Deck.Altitude)+2000 || f[0] == 'D' && alt < 3000 {
				wrong = alt - 1000
				if f[0] == 'D' {
					wrong = alt + 1000
				}
			}
			if wrong < 3000 {
				continue
			}
			to, w = fmt.Sprintf("%c%d", f[0], wrong/100), fmt.Sprintf("altitude %d for %d", wrong, alt)
		case 'H', 'L', 'R':
			wrong := (n+29)%360 + 1
			to, w = fmt.Sprintf("%c%03d", f[0], wrong), fmt.Sprintf("heading %03d for %03d", wrong, n)
		default:
			continue
		}
		if p < miss {
			fs[i] = to
			return strings.Join(fs, " "), "", w
		}
		return commands, to, w
	}
	return commands, "", ""
}

// conforms compares what a crew does with what it was told.
func (s *Session) conforms(c *Cockpit, t Target) {
	if c.lapse != "" && !s.Now().Before(c.lapseAt) {
		_, _ = s.Air.Radar(c.Callsign, c.lapse)
		c.lapse = ""
	}
	if c.wrong != "" && s.Now().Sub(c.wrongAt) > 25*time.Second {
		s.find(policy.Finding{Rule: "readback", Severity: policy.Minor, Text: "a wrong readback was not corrected: " + c.wrong},
			c.by, s.radarOf(c.Callsign), c.Callsign, 0)
		c.wrong = ""
	}
	if !t.Ours {
		c.Told = 0 // somebody else has given it another one
	}
	if c.Told == 0 || c.watched || c.Deck.AssignedAltitude == c.Told || c.Deck.AssignedAltitude == 0 {
		return
	}
	// Past the altitude that it was assigned, on the way to another.
	if off := math.Abs(t.Altitude - float64(c.Told)); off >= 300 && (t.Altitude-float64(c.Told))*float64(c.Deck.AssignedAltitude-c.Told) > 0 {
		c.watched = true
		s.deviates(c.Callsign, s.radarOf(c.Callsign), "altitude", fmt.Sprintf("assigned %d feet, observed at %.0f", c.Told, math.Round(t.Altitude/100)*100),
			c.wrong == "" && !c.misread(), c.Traits)
		if IsAI(s.Board.Staff(s.radarOf(c.Callsign))) {
			verb := "D"
			if float64(c.Told) > t.Altitude {
				verb = "C"
			}
			s.Air.Correct(c.Callsign, fmt.Sprintf("%s%d", verb, c.Told/100))
		}
	}
}

func (c *Cockpit) misread() bool { return !c.wrongAt.IsZero() }

// deviates records that an aircraft was seen to do something else than it
// was cleared to. Whose doing it was is for a review to find.
func (s *Session) deviates(callsign, pos, kind, text string, byPilot bool, tr pilot.Traits) {
	d := &Deviation{ID: len(s.Deviations) + 1, Callsign: callsign, Position: pos, Kind: kind, Text: text, Pilot: byPilot, At: s.Now()}
	d.Account = pilot.Account(kind, byPilot, tr)
	d.Event = s.log("deviation.observed", event.SourceSim, "", callsign, map[string]string{"kind": kind, "text": text, "position": pos}).Seq
	s.Deviations = append(s.Deviations, d)
}

// notifies has an AI controller tell a crew that it may have deviated, once
// there is time for it (7110.65 2-1-27).
func (s *Session) notifies(who, pos string) bool {
	for _, d := range s.Deviations {
		if d.Notified || !d.Pilot || s.Now().Sub(d.At) < 20*time.Second || s.Now().Sub(d.At) > 15*time.Minute {
			continue
		}
		at := s.Board.Owners[d.Callsign]
		if t, ok := s.Air.Target(d.Callsign); ok && t.Ours {
			at = s.radarOf(d.Callsign)
		}
		if at != pos {
			continue
		}
		o := order.Order{Kind: order.PilotDeviation, Position: s.F.Position(pos).RadioName, Text: order.Number}
		if f := s.flights[d.Callsign]; f != nil && at != s.radarOf(d.Callsign) {
			return s.tell(who, f, o)
		}
		t, _ := s.Air.Target(d.Callsign)
		text := order.Written.Transmission(CallName(t.Callsign, t.Telephony), []order.Order{o})
		if s.advise != nil {
			s.advise.Kind, s.advise.Callsign, s.advise.Orders, s.advise.Text = DoInstruct, d.Callsign, []order.Order{o}, text
			return true
		}
		_, err := s.Instruct(who, policy.RoleController, d.Callsign, []order.Order{o}, text)
		s.aiBusy[who] = s.Now().Add(radio.Duration(text) + 2*time.Second)
		return err == nil
	}
	return false
}

// notified has a crew take note that it is to call, and returns what it says.
func (s *Session) notified(t radio.Transmission, o order.Order) string {
	for _, d := range s.Deviations {
		if d.Callsign == t.To && !d.Notified {
			d.Notified = true
			s.log("deviation.notified", s.sourceOf(s.Board.Staff(t.From)), s.Board.Staff(t.From), t.To,
				map[string]string{"deviation": strconv.Itoa(d.ID), "position": t.From})
		}
	}
	if o.Text == "" {
		return "roger, ready to copy the number"
	}
	return "roger, " + o.Text + ", we'll call"
}

// unstable says why a crew would not land from where it is, or "".
func (s *Session) unstable(f *Flight) string {
	c := s.cockpits[f.Callsign]
	if c == nil || f.Miles > 2.6 || f.Miles < 1.2 {
		return ""
	}
	if c.Rushed && s.of(f.Callsign, "rushed") < 0.35 {
		c.Rushed = false
		return "unstable, not configured in time"
	}
	l := s.Air.Limits(f.Type)
	if c.Deck.Speed > l.Approach+35 && c.Deck.Speed > 100 {
		return "unstable, too fast"
	}
	if h := float64(c.Deck.Altitude) - s.F.ElevationFt; h > 318*f.Miles+700 {
		return "unstable, too high"
	}
	return ""
}

// windOut says why the wind does not let a type use a runway, or "".
func (s *Session) windOut(typ, runway string) string {
	r, end := s.F.Runway(runway)
	w := s.Air.Weather()
	if r == nil || w.WindKnots < 5 {
		return ""
	}
	l := s.Air.Limits(typ)
	h := headwind(r.Ends[end].TrueHdg, w)
	x := math.Sqrt(math.Max(0, float64(w.WindKnots*w.WindKnots)-h*h))
	if -h > float64(l.Tailwind) {
		return "the tailwind on runway " + runway + " is out of limits for us"
	}
	if x > float64(l.Crosswind) {
		return "the crosswind on runway " + runway + " is out of limits for us"
	}
	return ""
}

// inTheWay names an arrival that is too low and too close to the airport,
// and not on final, for a departure to be let go.
func (s *Session) inTheWay() string {
	if s.radarPosition() == "" {
		return ""
	}
	var mid facility.Point
	for _, r := range s.F.Runways {
		for _, e := range r.Ends {
			p := s.F.Node(e.Node).P
			mid.X += p.X / float64(2*len(s.F.Runways))
			mid.Y += p.Y / float64(2*len(s.F.Runways))
		}
	}
	for _, t := range s.Air.Targets() {
		if t.Airborne && !t.VFR && !t.OnTower && !t.Arriving && t.Dest == s.F.ID && t.Altitude < s.F.ElevationFt+3600 &&
			s.F.Project(t.Lat, t.Lon).Dist(mid) < 5.5*feetPerMile {
			return t.Callsign
		}
	}
	return ""
}

// slipTaxi has a crew that read back its route correctly take a wrong turn,
// very rarely.
func (s *Session) slipTaxi(f *Flight, o order.Order) order.Order {
	if s.Cfg.ErrorRate == 0 || len(o.Via) < 2 || s.rng.Float64() >= 0.004*(1-f.Crew.Traits.Experience)*s.Cfg.ErrorRate {
		return o
	}
	wrong := o
	wrong.Via = slices.Delete(slices.Clone(o.Via), len(o.Via)-1, len(o.Via))
	if s.feasibility(f)(wrong) != "" {
		return o
	}
	s.deviates(f.Callsign, s.Board.Owners[f.Callsign], "taxi", "cleared via "+strings.Join(o.Via, ", ")+", took another way", true, f.Crew.Traits)
	return wrong
}
