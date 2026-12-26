package engine

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// Local is a small aircraft that flies the traffic pattern for practice, by
// visual rules. It works with the tower only (AIM 4-3-2 and 4-3-3; JO 7110.65
// 3-10-1 and 3-10-5). There is one at most, by day and in good weather. How
// often one comes, and the size of its pattern, are assumptions. It does not
// use the ground, and a full stop is not modelled.
type Local struct {
	Callsign string         `json:"callsign"`
	Type     string         `json:"type"`
	Runway   string         `json:"runway"` // the end it uses
	Leg      string         `json:"leg"`    // inbound, waiting, downwind, base, final, runway, upwind, crosswind, leaving
	P        facility.Point `json:"p"`
	Course   float64        `json:"course"` // true
	Altitude float64        `json:"altitude"`
	Left     int            `json:"left"` // times round that it still wants
	Cleared  bool           `json:"cleared,omitempty"`
	Extended bool           `json:"extended,omitempty"` // on the downwind until told to turn
	Asked    time.Time      `json:"asked,omitzero"`
	Asks     int            `json:"asks,omitempty"`
	Told     bool           `json:"told,omitempty"` // it has been spoken to since it asked
	Enter    bool           `json:"enter,omitempty"`
	name     string
	side     float64 // -1 for a left pattern
	turned   float64 // how much of a 360 it has flown
	circling bool
}

const (
	patternSpeed = 152.0 // feet a second, 90 knots
	patternWide  = 5500.0
	patternBase  = 5500.0 // from the threshold to where it turns base
	patternHigh  = 1000.0
)

// Locals returns those in the pattern.
func (s *Session) Locals() []*Local { return s.locals }

func (s *Session) local(callsign string) *Local {
	for _, l := range s.locals {
		if l.Callsign == callsign {
			return l
		}
	}
	return nil
}

// axis gives a runway end, the direction of landing and its length, in feet.
func (s *Session) axis(end string) (t facility.Point, ux, uy, length float64) {
	r, i := s.F.Runway(end)
	a, b := s.F.Node(r.Ends[i].Node).P, s.F.Node(r.Ends[1-i].Node).P
	length = a.Dist(b)
	return a, (b.X - a.X) / length, (b.Y - a.Y) / length, length
}

// beyond is a place beside a runway: along it from the threshold, and to a side.
func (s *Session) beyond(l *Local, along, off float64) facility.Point {
	t, ux, uy, _ := s.axis(l.Runway)
	off *= l.side
	return facility.Point{X: t.X + ux*along + uy*off, Y: t.Y + uy*along - ux*off}
}

// pattern brings somebody now and then, and flies them.
func (s *Session) pattern() {
	if !s.Cfg.Field || s.position("tower") == "" || s.landing == "" {
		return
	}
	if len(s.locals) == 0 && s.metrics.Ticks%60 == 45 {
		slot := s.Now().Unix() / 9000
		at := time.Unix(slot*9000+int64(s.stable(strconv.FormatInt(slot, 10), "pattern")%9000), 0)
		w := s.Air.Weather()
		local := s.Now().Add(-time.Duration(math.Round(-s.F.RefLon/15)) * time.Hour).UTC().Hour()
		if d := s.Now().Sub(at); d < 0 || d >= time.Minute || local < 8 || local > 17 || w.Visibility > 0 && w.Visibility < 5 ||
			w.CeilingFt > 0 && w.CeilingFt < 2500 || max(w.WindKnots, w.Gust) > 18 || s.of(strconv.FormatInt(slot, 10), "whether") > 0.5 {
			return
		}
		s.arrivesLocal()
	}
	for _, l := range slices.Clone(s.locals) {
		s.flies(l)
	}
}

func (s *Session) arrivesLocal() *Local {
	n := s.stable(s.Now().Format("150405"), "local")
	l := &Local{Callsign: fmt.Sprintf("N%d%c%c", 200+n%700, 'A'+rune(n/7%8), 'P'+rune(n/11%8)), Type: []string{"C172", "P28A", "C152"}[n%3],
		Runway: strings.Split(s.landing, ",")[0], Leg: "inbound", Left: 3 + int(n/13%4), side: -1, Altitude: s.F.ElevationFt + 1500}
	l.name = CallName(l.Callsign, "")
	l.P = s.beyond(l, 3000, 6.5*feetPerMile)
	l.Course = s.toward(l.P, s.beyond(l, 3000, 0))
	s.locals = append(s.locals, l)
	s.log("pattern.inbound", event.SourceSim, "", l.Callsign, map[string]string{"type": l.Type, "runway": l.Runway})
	return l
}

func (s *Session) toward(a, b facility.Point) float64 {
	return math.Mod(math.Atan2(b.X-a.X, b.Y-a.Y)*180/math.Pi+360, 360)
}

// goes moves it a second toward a place and reports whether it is there.
func (s *Session) goes(l *Local, to facility.Point, high float64) bool {
	d := l.P.Dist(to)
	if d > 1 {
		l.Course = s.toward(l.P, to)
	}
	step := min(d, patternSpeed)
	if d > 0 {
		l.P.X, l.P.Y = l.P.X+(to.X-l.P.X)*step/d, l.P.Y+(to.Y-l.P.Y)*step/d
	}
	l.Altitude += max(-10, min(11, s.F.ElevationFt+high-l.Altitude))
	return d <= patternSpeed
}

// turns is what the pattern is called.
func (l *Local) turns() string { return map[bool]string{true: "left", false: "right"}[l.side < 0] }

func (s *Session) flies(l *Local) {
	_, _, _, length := s.axis(l.Runway)
	next := func(leg string) { l.Leg = leg }
	call := func(text string) {
		l.Asked, l.Told, l.Asks = s.Now(), false, l.Asks+1
		s.fromLocal(l, radio.PilotRequest, s.radioName(s.position("tower"))+", "+l.name+", "+text)
	}
	silent := s.Now().Sub(l.Asked) > time.Duration(35+20*l.Asks)*time.Second && !s.Channels[s.position("tower")].Waiting(l.Callsign)
	if l.circling {
		// A turn of 360 degrees away from the runway, in two minutes.
		l.turned += 3
		l.Course = math.Mod(l.Course+360-3*l.side, 360)
		h := l.Course * math.Pi / 180
		l.P.X, l.P.Y = l.P.X+math.Sin(h)*patternSpeed, l.P.Y+math.Cos(h)*patternSpeed
		if l.turned >= 360 {
			l.circling, l.turned = false, 0
		}
		return
	}
	switch l.Leg {
	case "inbound":
		if l.Asked.IsZero() || !l.Told && silent && l.Asks < 5 {
			call(fmt.Sprintf("%s, %d miles %s, inbound for touch and goes", kindOf(l.Type), int(math.Round(l.P.Dist(s.beyond(l, 3000, 0))/feetPerMile)), s.bearing(l)))
		}
		if l.Enter {
			if s.goes(l, s.beyond(l, length+1500, patternWide), patternHigh) {
				l.Asks = 0
				next("downwind")
				l.Asked = time.Time{}
			}
			return
		}
		// Without an answer it stays outside of the airspace of the tower.
		if l.P.Dist(s.beyond(l, 3000, 0)) > 5*feetPerMile {
			s.goes(l, s.beyond(l, 3000, patternWide), patternHigh+500)
		} else {
			l.circling = true
		}
		if l.Asks >= 5 && silent {
			s.leavesPattern(l, "no answer")
		}
	case "downwind":
		if l.Asked.IsZero() {
			call(l.turns() + " downwind runway " + l.Runway + ", touch and go")
		}
		t, ux, uy, _ := s.axis(l.Runway)
		along := (l.P.X-t.X)*ux + (l.P.Y-t.Y)*uy
		if along <= -patternBase && (!l.Extended || along < -5*feetPerMile) {
			if l.Extended { // it cannot go on for ever
				l.Extended = false
				call("we're turning base, runway " + l.Runway)
			}
			next("base")
			return
		}
		s.goes(l, s.beyond(l, along-2000, patternWide), patternHigh)
	case "base":
		t, ux, uy, _ := s.axis(l.Runway)
		along := (l.P.X-t.X)*ux + (l.P.Y-t.Y)*uy
		if s.goes(l, s.beyond(l, along, 0), 600) {
			next("final")
		}
	case "final":
		d := l.P.Dist(s.beyond(l, 0, 0))
		if !l.Cleared && d < 5000 && d > 5000-patternSpeed {
			call("short final runway " + l.Runway)
		}
		if d < 1800 && (!l.Cleared || s.runwayBusy(l)) {
			why := "no landing clearance"
			if l.Cleared {
				why = "traffic on the runway"
			}
			s.overshoots(l, why)
			return
		}
		if s.goes(l, s.beyond(l, 0, 0), min(600, d/18)) {
			next("runway")
			s.Surf.Occupy(s.pair(l.Runway), l.Callsign)
			s.log("pattern.touched", event.SourceSim, "", l.Callsign, map[string]string{"runway": l.Runway})
		}
	case "runway":
		if s.goes(l, s.beyond(l, 3200, 0), 0) {
			s.Surf.Vacate(s.pair(l.Runway), l.Callsign)
			l.Cleared, l.Asks = false, 0
			l.Left--
			next("upwind")
		}
	case "upwind":
		if s.goes(l, s.beyond(l, length+2500, 0), patternHigh) {
			if l.Left <= 0 {
				next("leaving")
				s.fromLocal(l, radio.PilotRequest, l.name+", departing the pattern to the "+s.bearing(l)+", thanks for the help")
				return
			}
			next("crosswind")
		}
	case "crosswind":
		if s.goes(l, s.beyond(l, length+2500, patternWide), patternHigh) {
			l.Asked, l.Extended = time.Time{}, false
			next("downwind")
		}
	case "leaving":
		if s.goes(l, s.beyond(l, 3000, 7*feetPerMile), 1500) {
			s.leavesPattern(l, "")
		}
	}
}

func (s *Session) overshoots(l *Local, why string) {
	s.log("pattern.go_around", event.SourceSim, "", l.Callsign, map[string]string{"runway": l.Runway, "reason": why})
	s.fromLocal(l, radio.PilotReadback, "going around, "+l.name)
	l.Leg, l.Cleared, l.Asks = "upwind", false, 0
}

func (s *Session) leavesPattern(l *Local, why string) {
	s.Surf.Vacate(s.pair(l.Runway), l.Callsign)
	s.locals = slices.DeleteFunc(s.locals, func(o *Local) bool { return o == l })
	s.log("pattern.left", event.SourceSim, "", l.Callsign, map[string]string{"reason": why})
}

func kindOf(t string) string {
	return map[string]string{"C172": "Skyhawk", "P28A": "Cherokee", "C152": "Cessna 152"}[t]
}

// bearing is the side of the airport that its pattern is on.
func (s *Session) bearing(l *Local) string {
	c := s.toward(s.beyond(l, 3000, 0), s.beyond(l, 3000, 1000))
	return []string{"north", "northeast", "east", "southeast", "south", "southwest", "west", "northwest"}[int(math.Round(c/45))%8]
}

// runwayBusy reports whether anybody else is on the runway that it is to land on.
func (s *Session) runwayBusy(l *Local) bool {
	return slices.ContainsFunc(s.runwayState(l.Runway, l.Callsign).Occupied, func(c string) bool { return c != l.Callsign })
}

// lands is in how many seconds it is at the threshold if it turns as soon as it
// can, or infinity if it is not on its way there.
func (s *Session) lands(l *Local) float64 {
	d := l.P.Dist(s.beyond(l, 0, 0))
	switch l.Leg {
	case "final":
		return d / patternSpeed
	case "base":
		return (l.P.Dist(s.beyond(l, -patternBase, 0)) + patternBase) / patternSpeed
	case "downwind":
		if l.circling {
			return math.Inf(1)
		}
		t, ux, uy, _ := s.axis(l.Runway)
		along := (l.P.X-t.X)*ux + (l.P.Y-t.Y)*uy
		return (max(0, along+patternBase) + patternWide + max(patternBase, -along)) / patternSpeed
	}
	return math.Inf(1)
}

func (s *Session) fromLocal(l *Local, who radio.Speaker, text string) {
	pos := s.position("tower")
	s.Channels[pos].Add(radio.Transmission{Speaker: who, From: l.Callsign, To: pos, Text: text, Ref: "pattern", NotUntil: s.Now().Add(time.Duration(1+s.rng.IntN(3)) * time.Second)})
}

// forLocal takes what the tower said to somebody in the pattern, or returns
// nil if it was to somebody else.
func (s *Session) forLocal(who, text string) *radio.Result {
	pos := s.position("tower")
	if len(s.locals) == 0 || pos == "" || s.Board.Staff(pos) != who {
		return nil
	}
	ws := strings.Fields(strings.NewReplacer(",", " ", ".", " ", "-", " ").Replace(strings.ToLower(text)))
	letters := map[string]string{"november": "n", "alpha": "a", "alfa": "a", "bravo": "b", "charlie": "c", "delta": "d", "echo": "e", "foxtrot": "f", "golf": "g", "hotel": "h",
		"papa": "p", "quebec": "q", "romeo": "r", "sierra": "s", "tango": "t", "uniform": "u", "victor": "v", "whiskey": "w", "whisky": "w",
		"zero": "0", "one": "1", "two": "2", "three": "3", "tree": "3", "four": "4", "five": "5", "fife": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9", "niner": "9"}
	for _, l := range s.locals {
		short, got, end := strings.ToLower(l.Callsign[len(l.Callsign)-3:]), "", -1
		for i, w := range ws[:min(9, len(ws))] {
			if x, ok := letters[w]; ok {
				w = x
			}
			if got += w; strings.HasSuffix(got, short) {
				end = i + 1
				break
			}
		}
		if end < 0 {
			continue
		}
		r := &radio.Result{Callsign: l.Callsign, Status: radio.OK, Confidence: 1}
		rest := " " + strings.Join(ws[end:], " ") + " "
		has := func(ps ...string) bool {
			return slices.ContainsFunc(ps, func(p string) bool { return strings.Contains(rest, " "+p+" ") })
		}
		o := order.Order{Kind: order.Vehicle, Runway: l.Runway}
		switch {
		case has("go around"):
			o.Text = "go around"
		case has("cleared touch and go", "cleared for touch and go", "cleared for the option", "cleared the option", "cleared to land"):
			o.Text = "touch and go"
		case has("extend", "extend downwind", "extend your downwind"):
			o.Text = "extend"
		case has("360", "three sixty", "3 60", "three six zero", "3 6 0"):
			o.Text = "360"
		case has("turn base", "turn your base", "base approved", "make base"):
			o.Text = "base"
		case has("downwind", "enter", "pattern"):
			o.Text = "enter"
		case has("unable", "remain clear", "remain outside"):
			o.Text = "unable"
		case has("standby", "stand by", "roger"):
			o.Text = "roger"
		default:
			r.Status, r.Reason = radio.Clarify, "not something that "+l.Callsign+" could do"
			return r
		}
		if n := runwaySaid(rest); n != "" && n != l.Runway {
			r.Status, r.Reason = radio.Clarify, l.Callsign+" is in the pattern of runway "+l.Runway
			return r
		}
		r.Orders = []order.Order{o}
		return r
	}
	return nil
}

func (s *Session) instructLocal(who string, l *Local, o order.Order, text string) (*order.Clearance, error) {
	pos := s.position("tower")
	if s.Board.Staff(pos) != who {
		return nil, fmt.Errorf("%w: %s talks to the tower", coord.ErrNotOwner, l.Callsign)
	}
	if text == "" {
		text = l.name + ", " + map[string]string{"go around": "go around, " + l.turns() + " traffic", "touch and go": "runway " + l.Runway + ", cleared touch and go",
			"extend": "extend downwind, tower will call your base", "360": "make " + map[bool]string{true: "right", false: "left"}[l.side < 0] + " 360 for spacing",
			"base": "turn base, runway " + l.Runway + ", cleared touch and go", "enter": "enter " + l.turns() + " downwind runway " + l.Runway,
			"unable": "unable, remain clear of the airspace", "roger": "roger"}[o.Text]
	}
	ev := s.log("pattern.told", s.sourceOf(who), who, l.Callsign, map[string]string{"what": o.Text, "runway": l.Runway, "text": text, "position": pos})
	if o.Text == "touch and go" {
		for _, f := range policy.CheckLanding(s.runwayState(l.Runway, l.Callsign), min(600, s.lands(l))) {
			s.find(f, who, pos, l.Callsign, ev.Seq)
		}
	}
	cl := &order.Clearance{ID: fmt.Sprintf("K%05d", s.nextID), Callsign: l.Callsign, Position: pos, By: who, Issued: s.Now(), Orders: []order.Order{o}, Exec: order.Issued, Text: text}
	s.nextID++
	s.Channels[pos].Drop(l.Callsign)
	s.transmits(who, pos, radio.Transmission{ID: int(ev.Seq), Speaker: radio.Controller, From: pos, To: l.Callsign, Text: text, Orders: cl.Orders, Ref: cl.ID})
	return cl, nil
}

func (s *Session) toLocal(l *Local, t radio.Transmission) {
	if t.Blocked || len(t.Orders) == 0 {
		return
	}
	l.Told = true
	reply := ""
	switch t.Orders[0].Text {
	case "go around":
		if l.Leg == "final" || l.Leg == "base" {
			l.Leg, l.Cleared = "upwind", false
		}
		reply = "going around"
	case "touch and go":
		l.Cleared, l.Extended = true, false
		reply = "runway " + l.Runway + ", cleared touch and go"
	case "extend":
		if l.Leg == "downwind" {
			l.Extended = true
			reply = "extending downwind"
		} else {
			reply = "unable, we're on " + l.Leg
		}
	case "base":
		if l.Extended = false; strings.Contains(strings.ToLower(t.Text), "cleared") {
			l.Cleared = true
			reply = "turning base, runway " + l.Runway + ", cleared touch and go"
		} else {
			reply = "turning base"
		}
	case "360":
		if l.Leg == "final" || l.Leg == "runway" {
			reply = "unable, we're on short final"
		} else {
			l.circling, l.turned = true, 0
			reply = "in the turn"
		}
	case "enter":
		l.Enter = true
		reply = l.turns() + " downwind runway " + l.Runway
	case "unable":
		reply = "roger, we'll stay clear"
		if l.Leg == "inbound" {
			defer s.leavesPattern(l, "not approved")
		}
	}
	if reply != "" {
		s.fromLocal(l, radio.PilotReadback, reply+", "+l.name)
	}
}

// fits reports whether somebody in the pattern can land between the arrivals
// if it turns as soon as it can.
func (s *Session) fits(l *Local) bool {
	at := s.lands(l)
	for _, a := range s.runwayState(l.Runway, l.Callsign).Arrivals {
		if a.Seconds > at-65 && a.Seconds < at+80 {
			return false
		}
	}
	return true
}

// worksPattern is what an AI tower does about the pattern.
func (s *Session) worksPattern(who, pos string) bool {
	if s.advise != nil {
		return false
	}
	for _, l := range s.locals {
		say := func(what string) bool {
			cl, err := s.instructLocal(who, l, order.Order{Kind: order.Vehicle, Runway: l.Runway, Text: what}, "")
			if err == nil {
				s.aiBusy[who] = s.Now().Add(radio.Duration(cl.Text) + 2*time.Second)
			}
			return err == nil
		}
		asked := !l.Asked.IsZero() && !l.Told && !s.Channels[pos].Waiting(l.Callsign) && s.Now().Sub(l.Asked) > 6*time.Second
		switch {
		case l.Leg == "inbound" && asked:
			return say("enter")
		case l.Leg == "final" && s.lands(l) < 40 && s.lands(l) > 14 && l.Told && s.runwayBusy(l):
			l.Told = false // once
			return say("go around")
		case l.Leg == "downwind" && asked && !s.fits(l):
			return say("extend")
		case l.Leg == "downwind" && asked && !s.blockedFor(l):
			return say("touch and go")
		case l.Leg == "downwind" && l.Extended && s.fits(l):
			return say("base")
		case (l.Leg == "base" || l.Leg == "final") && !l.Cleared && s.fits(l) && !s.runwayBusy(l) && s.lands(l) > 15:
			return say("touch and go")
		}
	}
	return false
}

// blockedFor reports whether a vehicle has the runway for longer.
func (s *Session) blockedFor(l *Local) bool {
	return slices.ContainsFunc(s.vehicles, func(v *Vehicle) bool { return v.Runway == s.pair(l.Runway) && v.State != "waiting" })
}

// patternClose names somebody in the pattern who is about to land on a
// runway, or has just been told to.
func (s *Session) patternClose(pair string) string {
	for _, l := range s.locals {
		if s.F.Dependent(pair, s.pair(l.Runway)) && (l.Leg == "runway" || l.Cleared && s.lands(l) < 75 || s.lands(l) < 45) {
			return l.Callsign
		}
	}
	return ""
}
