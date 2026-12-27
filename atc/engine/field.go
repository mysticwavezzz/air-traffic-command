package engine

import (
	"fmt"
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

// Vehicles that work on the runways. They are on the ground frequency and need
// a word from the controller to go onto a runway and to say when they are off
// it (JO 7110.65, 3-1-3 and 3-7-1). Why they are there follows from what goes
// on: a routine look at the runways (14 CFR 139.327 asks for one a day and
// after anything unusual), snow and ice, or an aircraft that landed in trouble.
// How long a job takes and how often there is one are the game's assumptions.
// The other vehicles of an airport stay clear of the movement area and are not
// shown.

// Vehicle is one of them.
type Vehicle struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"` // on the radio
	Job    string    `json:"job"`
	Runway string    `json:"runway"` // the pair, 2/20
	State  string    `json:"state"`  // waiting, driving, on, leaving
	Since  time.Time `json:"since"`
	Asked  time.Time `json:"asked,omitzero"`
	Asks   int       `json:"asks,omitempty"`
	Told   string    `json:"told,omitempty"` // stand by, if that is what it was last told
	Until  time.Time `json:"until,omitzero"` // when it will be done
	Found  string    `json:"found,omitempty"`
	// P is where it is, in feet, for the displays.
	P       facility.Point `json:"p"`
	Heading float64        `json:"heading"`
	from    facility.Point
	along   float64
	agreed  bool // the tower knows of it
	rang    time.Time
}

const (
	inspection = "runway inspection"
	sweeping   = "snow removal"
	checking   = "inspection after the emergency"
	carSpeed   = 44.0 // feet a second, about 26 knots, while looking at the surface
)

// Vehicles returns those that want something or are at work, in order.
func (s *Session) Vehicles() []*Vehicle { return s.vehicles }

func (s *Session) vehicle(id string) *Vehicle {
	for _, v := range s.vehicles {
		if v.ID == id {
			return v
		}
	}
	return nil
}

// fieldPosition works the vehicles: ground, or whoever has it.
func (s *Session) fieldPosition() string { return s.first("ground", "tower") }

// field sends vehicles out and moves them.
func (s *Session) field() {
	if !s.Cfg.Field || s.fieldPosition() == "" {
		return
	}
	if s.metrics.Ticks%30 == 0 && len(s.vehicles) == 0 {
		s.sendsOut()
	}
	for _, v := range slices.Clone(s.vehicles) {
		s.works(v)
	}
}

// sendsOut decides whether there is something to do on a runway.
func (s *Session) sendsOut() {
	if s.fieldAfter.After(s.Now()) || len(s.F.Runways) == 0 {
		return
	}
	in := s.inUse()
	if in == "" {
		return
	}
	w := s.Air.Weather()
	metar := " " + w.METAR + " "
	snow := false
	for _, x := range []string{" SN", " -SN", " +SN", "FZRA", "FZDZ", " PL", " BLSN"} {
		snow = snow || strings.Contains(metar, x)
	}
	switch {
	case s.troubled != "":
		s.sends("OPS1", "Operations 1", checking, s.troubled, 70*time.Second)
		s.troubled = ""
	case snow && s.Now().Sub(s.swept) > 70*time.Minute:
		if s.swept.IsZero() { // the shift before has done it at some time
			s.swept = s.Now().Add(-time.Duration(s.stable(s.F.ID, "swept")%70) * time.Minute)
			return
		}
		s.swept = s.Now()
		s.sends("SNOW1", "Snow 1", sweeping, in, 5*time.Minute)
	default:
		// One look in some three hours, at a time that nobody knows before.
		slot := s.Now().Unix() / (3 * 3600)
		at := time.Unix(slot*3*3600+int64(s.stable(strconv.FormatInt(slot, 10), "inspection")%(3*3600)), 0)
		if d := s.Now().Sub(at); d < 0 || d > time.Minute {
			return
		}
		r := s.F.Runways[int(slot)%len(s.F.Runways)].ID
		if s.Surf.Closed(r) != "" {
			return
		}
		s.sends("OPS1", "Operations 1", inspection, r, 0)
	}
}

// inUse is the runway that most land on now.
func (s *Session) inUse() string {
	if s.landing == "" {
		return ""
	}
	return s.pair(strings.Split(s.landing, ",")[0])
}

func (s *Session) sends(id, name, job, runway string, wait time.Duration) {
	r, _ := s.F.Runway(runway)
	if r == nil {
		return
	}
	a := s.F.Node(r.Ends[0].Node)
	v := &Vehicle{ID: id, Name: name, Job: job, Runway: r.ID, State: "waiting", Since: s.Now().Add(wait), P: a.P}
	s.vehicles = append(s.vehicles, v)
	v.P = s.beside(v)
	s.log("vehicle.out", event.SourceSim, "", id, map[string]string{"job": job, "runway": r.ID})
}

// beside is where a vehicle waits: off the side of the runway's first end, well
// behind the hold line.
func (s *Session) beside(v *Vehicle) facility.Point {
	r, _ := s.F.Runway(v.Runway)
	a, b := r.Ends[0].P, r.Ends[1].P
	d := a.Dist(b)
	ux, uy := (b.X-a.X)/d, (b.Y-a.Y)/d
	return facility.Point{X: a.X - uy*330 + ux*200, Y: a.Y + ux*330 + uy*200}
}

// works has one vehicle do what comes next.
func (s *Session) works(v *Vehicle) {
	r, _ := s.F.Runway(v.Runway)
	a, b := r.Ends[0].P, r.Ends[1].P
	length := a.Dist(b)
	at := func(along float64) facility.Point {
		return facility.Point{X: a.X + (b.X-a.X)*along/length, Y: a.Y + (b.Y-a.Y)*along/length}
	}
	speed := carSpeed
	if v.Job == sweeping {
		speed = 26
	}
	switch v.State {
	case "waiting":
		if s.Now().Before(v.Since) {
			return
		}
		wait := time.Duration(90+30*v.Asks) * time.Second
		if v.Told != "" {
			wait = 4 * time.Minute
		}
		c := s.Channels[s.fieldPosition()]
		if !v.Asked.IsZero() && (s.Now().Sub(v.Asked) < wait || v.Asks > 4) || c.Waiting(v.ID) {
			if v.Asks > 4 && s.Now().Sub(v.Asked) > 6*time.Minute {
				s.ends(v, "nobody had time for it")
			}
			return
		}
		if s.gapFor(v) < 40*time.Second {
			return // it can see the traffic itself, and does not ask right now
		}
		text := "at runway " + s.spokenPair(v.Runway) + ", request to proceed onto the runway for a " + v.Job
		if v.Job == checking {
			text = "request runway " + s.spokenPair(v.Runway) + " for an " + v.Job
		} else if v.Job == sweeping {
			text = "with two plows at runway " + s.spokenPair(v.Runway) + ", request the runway for snow removal"
		}
		switch {
		case v.Told != "":
			text = "still standing by for runway " + s.spokenPair(v.Runway)
		case v.Asks > 0:
			text = "still waiting for runway " + s.spokenPair(v.Runway)
		}
		v.Asked, v.Asks = s.Now(), v.Asks+1
		s.says(v, radio.PilotRequest, s.radioName(s.fieldPosition())+", "+v.Name+", "+text)
	case "driving":
		if s.Now().Sub(v.Since) < 12*time.Second {
			return
		}
		if s.gapFor(v) < 25*time.Second && len(s.Surf.Occupants(v.Runway)) == 0 {
			// Whoever drives looks up the final before going onto a runway.
			v.State, v.Since, v.Told = "waiting", s.Now().Add(40*time.Second), "traffic"
			s.says(v, radio.PilotReadback, "holding short of runway "+s.spokenPair(v.Runway)+", traffic in sight on final, "+v.Name)
			return
		}
		if len(s.Surf.Occupants(v.Runway)) > 0 || s.cleared(v.Runway) {
			// Somebody who rolls out or crosses is gone soon. One that was
			// lined up in the same moment, or cleared to, waits for the runway
			// to be free of vehicles, so it is the driver who gives way.
			if s.Now().Sub(v.Since) > 40*time.Second {
				v.State, v.Since, v.Told, v.Asked = "waiting", s.Now().Add(40*time.Second), "traffic", s.Now()
				s.says(v, radio.PilotReadback, "holding short of runway "+s.spokenPair(v.Runway)+", traffic on the runway, "+v.Name)
			}
			return
		}
		v.State, v.Since, v.along = "on", s.Now(), 0
		s.Surf.Occupy(v.Runway, v.ID)
		s.log("vehicle.entered", event.SourceSim, "", v.ID, map[string]string{"runway": v.Runway})
	case "on":
		v.along += speed
		v.P, v.Heading = at(min(v.along, length)), r.Ends[0].TrueHdg
		if v.Found == "" && v.along > length*.6 && v.along < length*.6+speed+1 && v.Job != sweeping && s.of(v.ID+v.Asked.String(), "debris") < .12 {
			v.Found, v.Until = "debris", s.Now().Add(80*time.Second)
			s.says(v, radio.PilotRequest, s.radioName(s.fieldPosition())+", "+v.Name+", we found some debris, we need another minute or two")
		}
		if v.Found != "" && s.Now().Before(v.Until) {
			v.along -= speed // it stands there and picks it up
			return
		}
		if v.along >= length {
			s.leaves(v)
		}
	case "leaving":
		if s.Now().Sub(v.Since) < 9*time.Second {
			return
		}
		s.Surf.Vacate(v.Runway, v.ID)
		text := v.Name + " is clear of runway " + s.spokenPair(v.Runway)
		switch {
		case v.along < length:
			text += ", we're not done, we'll call you again"
		case v.Found != "":
			text += ", debris removed, runway is good"
		case v.Job == sweeping:
			text += ", snow removal complete"
		default:
			text += ", inspection complete, no debris"
		}
		s.says(v, radio.PilotRequest, text)
		s.log("vehicle.clear", event.SourceSim, "", v.ID, map[string]string{"runway": v.Runway, "found": v.Found})
		if v.along < length {
			v.State, v.Since, v.Asked, v.Asks, v.Told, v.P = "waiting", s.Now().Add(3*time.Minute), time.Time{}, 0, "", s.beside(v)
			v.agreed = false
			return
		}
		s.ends(v, "")
	}
}

// cleared says whether an aircraft has been told to go onto a runway and may
// do so at any moment.
func (s *Session) cleared(pair string) bool {
	return slices.ContainsFunc(s.runwayState(s.spokenPair(pair), "").Occupied, func(id string) bool {
		return !slices.ContainsFunc(s.vehicles, func(v *Vehicle) bool { return v.ID == id })
	})
}

func (s *Session) leaves(v *Vehicle) { v.State, v.Since = "leaving", s.Now() }

func (s *Session) ends(v *Vehicle, why string) {
	s.Surf.Vacate(v.Runway, v.ID)
	s.vehicles = slices.DeleteFunc(s.vehicles, func(o *Vehicle) bool { return o == v })
	s.fieldAfter = s.Now().Add(20 * time.Minute)
	s.log("vehicle.done", event.SourceSim, "", v.ID, map[string]string{"job": v.Job, "runway": v.Runway, "reason": why})
}

// gapFor is how long it is until the next arrival is on a vehicle's runway.
func (s *Session) gapFor(v *Vehicle) time.Duration {
	gap := time.Hour
	for _, f := range s.Flights() {
		if f.Phase == Final && s.F.Dependent(v.Runway, s.pair(f.Runway)) {
			gap = min(gap, seconds(f.Seconds))
		}
	}
	if s.patternClose(v.Runway) != "" {
		gap = min(gap, 45*time.Second)
	}
	return gap
}

// needs is for how long a vehicle needs its runway.
func (s *Session) needs(v *Vehicle) time.Duration {
	r, _ := s.F.Runway(v.Runway)
	speed := carSpeed
	if v.Job == sweeping {
		speed = 26
	}
	return seconds(r.Ends[0].P.Dist(r.Ends[1].P)/speed) + 40*time.Second
}

func (s *Session) says(v *Vehicle, who radio.Speaker, text string) {
	pos := s.fieldPosition()
	s.Channels[pos].Add(radio.Transmission{Speaker: who, From: v.ID, To: pos, Text: text, Ref: "vehicle", NotUntil: s.Now().Add(time.Duration(1+s.rng.IntN(3)) * time.Second)})
}

func (s *Session) radioName(pos string) string {
	if p := s.F.Position(pos); p != nil {
		return p.RadioName
	}
	return pos
}

// spokenPair names a runway by the end in use, or else by its first.
func (s *Session) spokenPair(pair string) string {
	ends := strings.Split(pair, "/")
	for _, e := range strings.Split(s.landing, ",") {
		if slices.Contains(ends, e) {
			return e
		}
	}
	return ends[0]
}

// forVehicle takes what a controller said to a vehicle, or returns nil if it
// was not to one. Only a few things can be said to it, and what is not one of
// them has to be said again.
func (s *Session) forVehicle(who, text string) *radio.Result {
	pos := s.fieldPosition()
	if len(s.vehicles) == 0 || pos == "" || s.Board.Staff(pos) != who {
		return nil
	}
	t := " " + strings.NewReplacer(",", " ", ".", " ", "-", " ", " one ", " 1 ", " 1st ", " 1 ", " won ", " 1 ").Replace(strings.ToLower(text)+" ") + " "
	t = strings.Join(strings.Fields(t), " ")
	for _, v := range s.vehicles {
		names := []string{strings.ToLower(v.Name), strings.ToLower(v.Name[:len(v.Name)-2])}
		if v.ID == "OPS1" {
			names = append(names, "ops 1", "ops one", "operation 1", "airport 1", "ops")
		}
		i := -1
		for _, n := range names {
			if j := strings.Index(t+" ", n+" "); j >= 0 && j < 24 {
				i = j + len(n)
				break
			}
		}
		if i < 0 {
			continue
		}
		r := &radio.Result{Callsign: v.ID, Status: radio.OK, Confidence: 1}
		rest := t[min(i, len(t)):]
		has := func(ws ...string) bool {
			return slices.ContainsFunc(ws, func(w string) bool { return strings.Contains(rest, w) })
		}
		o := order.Order{Kind: order.Vehicle, Runway: v.Runway}
		switch {
		case has("exit", "clear the runway", "vacate", "get off", "leave the runway"):
			o.Text = "exit"
		case has("stand by", "standby", "hold short", "hold position", "wait"):
			o.Text = "stand by"
		case has("unable", "negative", "denied"):
			o.Text = "unable"
		case has("proceed", "approved", "enter", "go ahead", "cleared"):
			o.Text = "proceed"
			if n := runwaySaid(rest); n != "" && n != "?" && !slices.Contains(strings.Split(v.Runway, "/"), n) {
				r.Status, r.Reason = radio.Clarify, v.Name+" asked for runway "+s.spokenPair(v.Runway)
				return r
			}
		case has("roger", "thank", "copy"):
			o.Text = "roger"
		default:
			r.Status, r.Reason = radio.Clarify, "not something that "+v.Name+" could do"
			return r
		}
		r.Orders = []order.Order{o}
		return r
	}
	return nil
}

// runwaySaid finds the runway in a few words, "" if none was named.
func runwaySaid(text string) string {
	digits := map[string]string{"zero": "0", "one": "1", "two": "2", "to": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "niner": "9", "nine": "9"}
	ws := strings.Fields(text)
	i := slices.Index(ws, "runway")
	if i < 0 {
		return ""
	}
	n := ""
	for _, w := range ws[i+1:] {
		if d, ok := digits[w]; ok {
			w = d
		}
		if _, err := strconv.Atoi(w); err != nil || len(n)+len(w) > 2 {
			break
		}
		n += w
	}
	if n = strings.TrimLeft(n, "0"); n == "" {
		return "?"
	}
	return n
}

// instructVehicle transmits what a controller has for a vehicle.
func (s *Session) instructVehicle(who string, v *Vehicle, o order.Order, text string) (*order.Clearance, error) {
	pos := s.fieldPosition()
	if s.Board.Staff(pos) != who {
		return nil, fmt.Errorf("%w: %s is on the ground frequency", coord.ErrNotOwner, v.Name)
	}
	if text == "" {
		switch o.Text {
		case "proceed":
			text = v.Name + ", proceed on runway " + s.spokenPair(v.Runway) + ", report clear"
		case "stand by":
			text = v.Name + ", hold short of runway " + s.spokenPair(v.Runway) + ", stand by"
		case "exit":
			text = v.Name + ", exit runway " + s.spokenPair(v.Runway) + ", traffic on final"
		default:
			text = v.Name + ", " + o.Text
		}
	}
	ev := s.log("vehicle.told", s.sourceOf(who), who, v.ID, map[string]string{"what": o.Text, "runway": v.Runway, "text": text, "position": pos})
	if o.Text == "proceed" && v.State == "waiting" {
		tw := s.position("tower")
		if st := s.runwayState(s.spokenPair(v.Runway), ""); len(st.Occupied) > 0 || s.gapFor(v) < 90*time.Second {
			s.find(policy.Finding{Rule: "vehicle-runway", Severity: policy.Major, Text: v.Name + " was sent onto runway " + v.Runway + " with traffic on it or close to it"}, who, pos, v.ID, ev.Seq)
		} else if tw != "" && s.Board.Staff(tw) != who && !IsAI(s.Board.Staff(tw)) && !v.agreed {
			s.find(policy.Finding{Rule: "vehicle-runway", Severity: policy.Minor, Text: v.Name + " was sent onto runway " + v.Runway + " without a word to the tower"}, who, pos, v.ID, ev.Seq)
		}
	}
	cl := &order.Clearance{ID: fmt.Sprintf("K%05d", s.nextID), Callsign: v.ID, Position: pos, By: who, Issued: s.Now(), Orders: []order.Order{o}, Exec: order.Issued, Text: text}
	s.nextID++
	t := radio.Transmission{ID: int(ev.Seq), Speaker: radio.Controller, From: pos, To: v.ID, Text: text, Orders: cl.Orders, Ref: cl.ID}
	s.Channels[pos].Drop(v.ID)
	s.transmits(who, pos, t)
	return cl, nil
}

// toDriver has a vehicle take in what it was told.
func (s *Session) toDriver(v *Vehicle, t radio.Transmission) {
	if t.Blocked || len(t.Orders) == 0 {
		return
	}
	reply := ""
	switch rw := s.spokenPair(v.Runway); t.Orders[0].Text {
	case "proceed":
		if v.State != "waiting" {
			reply = "say again for " + v.Name
			break
		}
		v.State, v.Since, v.Told = "driving", s.Now(), ""
		reply = "proceed on runway " + rw + ", will report clear, " + v.Name
	case "stand by":
		if v.State == "on" || v.State == "leaving" {
			break
		}
		v.State, v.Told, v.Asked, v.Asks = "waiting", "stand by", s.Now(), 1
		reply = "holding short of runway " + rw + ", " + v.Name
	case "unable":
		reply = "roger, we'll try later, " + v.Name
		if v.State != "on" {
			defer s.ends(v, "not approved")
		}
	case "exit":
		reply = "exiting runway " + rw + ", " + v.Name
		if v.State == "on" {
			s.leaves(v)
		} else if v.State == "driving" {
			v.State, v.Told, v.Asked, v.Asks = "waiting", "stand by", s.Now(), 1
			reply = "holding short of runway " + rw + ", " + v.Name
		}
	}
	if reply != "" {
		s.says(v, radio.PilotReadback, reply)
	}
}

// answersVehicles is what an AI controller does about vehicles.
func (s *Session) answersVehicles(who, pos string) bool {
	if pos != s.fieldPosition() || s.advise != nil {
		return false
	}
	for _, v := range s.vehicles {
		say := func(what string) bool {
			cl, err := s.instructVehicle(who, v, order.Order{Kind: order.Vehicle, Runway: v.Runway, Text: what}, "")
			if err == nil {
				s.aiBusy[who] = s.Now().Add(radio.Duration(cl.Text) + 2*time.Second)
			}
			return err == nil
		}
		gap := s.gapFor(v)
		switch {
		case v.State == "on" && gap < 100*time.Second:
			return say("exit")
		case v.State != "waiting" || v.Asked.IsZero() || s.Channels[pos].Waiting(v.ID) || s.Now().Sub(v.Asked) < 4*time.Second:
		case gap > s.needs(v)+30*time.Second && len(s.runwayState(s.spokenPair(v.Runway), "").Occupied) == 0:
			tw := s.position("tower")
			if tw == "" || IsAI(s.Board.Staff(tw)) || s.Board.Staff(tw) == who || v.agreed {
				return say("proceed")
			}
			// The runway is the tower's, and a person works it.
			if s.Now().Sub(v.rang) > 3*time.Minute {
				v.rang = s.Now()
				c, err := s.Board.Ring(pos, tw, coord.TopicRunway, v.ID, fmt.Sprintf("request runway %s for %s, %s, about %d minutes", s.spokenPair(v.Runway), v.Name, v.Job, int(s.needs(v).Minutes()+.9)), s.Now())
				if err == nil {
					s.hooks[c.ID] = func(outcome string) { v.agreed = outcome == "approved" }
				}
			}
			if v.Told == "" {
				return say("stand by")
			}
		case v.Told == "":
			return say("stand by")
		}
	}
	return false
}
