package engine

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

func headwind(hdg float64, w Weather) float64 {
	return float64(w.WindKnots) * math.Cos((float64(w.WindDir)-hdg)*math.Pi/180)
}

// feasibility returns a check of the orders of one transmission, given in
// turn: a crossing in the same breath counts for the takeoff after it.
func (s *Session) feasibility(f *Flight) func(order.Order) string {
	crossed := map[string]bool{}
	return func(o order.Order) string {
		if o.Kind == order.Cross {
			crossed[s.pair(o.Runway)] = true
		}
		return s.feasible(f, o, crossed)
	}
}

// whichWay is what a crew asks that was told where to taxi, but not how.
const whichWay = "which taxiways would you like us to use?"

// needsRoute reports whether a crew has to be told the way to a node. It does
// not if it has been told already, or if there is no taxiway in between.
func (s *Session) needsRoute(a *ground.Aircraft, callsign, to string) bool {
	if n := len(a.Path); n > 0 && a.Phase != ground.Pushed && a.Path[n-1] == to {
		return false
	}
	r, err := s.Surf.PlanTaxi(callsign, to, ground.Options{})
	return err == nil && len(ground.TaxiwaysOf(s.F, r.Nodes)) > 0
}

// feasible returns why a crew cannot do what it was told, in its own words,
// or "". It changes nothing.
func (s *Session) feasible(f *Flight, o order.Order, crossed map[string]bool) string {
	a := s.Surf.Get(f.Callsign)
	phase := ground.Phase("")
	if a != nil {
		phase = a.Phase
	}
	is := func(ps ...ground.Phase) bool { return slices.Contains(ps, phase) }
	if is(ground.AtStand) {
		switch o.Kind {
		case order.LineUp, order.Takeoff, order.Land, order.ContinueApch, order.GoAround, order.Exit, order.Cross:
			return "we're still parked"
		}
	}
	switch o.Kind {
	case order.ClearIFR:
		if !f.Departure || !is(ground.AtStand, ground.Pushing, ground.Pushed, ground.Taxiing, ground.HoldShort) {
			return "we don't need a clearance"
		}
		if f.Filed.Rules == "VFR" {
			return "we're going VFR"
		}
		if o.Dest != "" && !s.isDest(f, o.Dest) {
			return "we're filed to " + f.Dest
		}
	case order.ClearVFR:
		if !f.Departure || f.Filed.Rules != "VFR" {
			return "we're IFR, we need our clearance"
		}
	case order.ReadbackCorrect:
	case order.Push:
		if !is(ground.AtStand) {
			return "we're already off the gate"
		}
		if s.Now().Before(f.Filed.Ready) {
			return fmt.Sprintf("we need another %d minutes", 1+int(f.Filed.Ready.Sub(s.Now()).Minutes()))
		}
		if !f.Crew.Cleared {
			return "we don't have our clearance yet"
		}
		if o.Tail != "" {
			// Not every gate leaves room to turn the aircraft that way.
			if nose, ok := s.Surf.NoseAfter(f.Callsign, o.Tail, s.outTo(f)); ok && ground.Apart(o.Tail, nose+180) > 100 {
				return "the tug can't put our tail to the " + o.Tail + " from here, it can go " + ground.Compass(nose+180)
			}
		}
	case order.Taxi:
		if is(ground.AtStand, ground.Pushing) {
			return "we haven't pushed yet"
		}
		if !f.Departure || !is(ground.Pushed, ground.Taxiing, ground.HoldShort, ground.Stationary) {
			return "we can't do that right now"
		}
		if o.Runway != f.Runway && !slices.Contains(s.Air.DepartureRunways(), o.Runway) {
			return "we can't use runway " + o.Runway
		}
		n, err := s.Surf.DepartureNode(o.Runway, o.At)
		if err != nil {
			return "we can't find that intersection"
		}
		if _, err := s.Surf.PlanTaxi(f.Callsign, n, ground.Options{Via: o.Via}); err != nil {
			return "we can't get to runway " + o.Runway + " that way"
		}
		if len(o.Via) == 0 && s.needsRoute(a, f.Callsign, n) {
			return whichWay
		}
	case order.TaxiPark:
		if f.Departure && f.Back == "" || !is(ground.OffRunway, ground.Taxiing, ground.HoldShort, ground.Stationary) {
			return "we can't do that right now"
		}
		if f.Back != "" && !s.Surf.StandFree(f.Stand) && s.Surf.FreeStand("") == "" {
			return "there is no gate free"
		}
		if f.Stand == "" {
			return "we have no gate yet"
		}
		if _, err := s.Surf.PlanTaxi(f.Callsign, f.Stand, ground.Options{Via: o.Via, Penalty: s.skips(o.Skip)}); err != nil {
			return "we can't get to our gate that way"
		}
	case order.HoldPosition:
		if !is(ground.Taxiing, ground.HoldShort, ground.Pushing, ground.Pushed, ground.LinedUp, ground.AtStand) {
			return "we can't do that right now"
		}
	case order.Continue:
		if !is(ground.Taxiing, ground.HoldShort, ground.Pushing) {
			return "we have no taxi clearance"
		}
	case order.Expedite:
		if a == nil && f.Phase != Final || is(ground.AtStand) && f.Approved.IsZero() {
			return "we're still parked"
		}
	case order.GiveWay:
		if is(ground.AtStand) && strings.HasPrefix(o.Text, "follow") {
			return "we're still parked"
		}
		if a != nil && s.trafficNamed(f, o.Traffic) == nil {
			return "we don't see that traffic"
		}
	case order.HoldShort:
		if f.Phase == Final {
			return "we can't land and hold short"
		}
		if o.Runway == "" {
			if a == nil || !is(ground.Taxiing, ground.HoldShort, ground.Pushed) {
				return "we're not taxiing"
			}
			return ""
		}
		if r, _ := s.F.Runway(o.Runway); a == nil || r == nil || slices.ContainsFunc(s.Surf.Occupants(r.ID),
			func(t ground.Token) bool { return t.Callsign == f.Callsign }) {
			return "we're already on the runway"
		}
	case order.Cross:
		r, _ := s.F.Runway(o.Runway)
		if a == nil || r == nil || !is(ground.Taxiing, ground.HoldShort) ||
			!slices.Contains(ground.Crossings(s.F, a.Path[min(a.Leg, len(a.Path)):]), r.ID) {
			return "we're not crossing runway " + o.Runway
		}
	case order.LineUp, order.Takeoff:
		if is(ground.Rolling) {
			return "we're already rolling"
		}
		if o.Runway != f.Runway || !f.Departure {
			return "we're not at runway " + o.Runway
		}
		if is(ground.LinedUp) {
			if o.Kind == order.LineUp {
				return "we're already lined up"
			}
			return ""
		}
		if !is(ground.HoldShort, ground.Taxiing) {
			return "we're not ready"
		}
		if why := s.windOut(f.Type, o.Runway); why != "" {
			return why
		}
		if n, err := s.Surf.DepartureNode(o.Runway, o.At); o.At != "" && (err != nil || a.Path[len(a.Path)-1] != n) {
			return "we're not at " + o.At
		}
		for _, end := range s.toCross(a) {
			if !crossed[s.pair(end)] {
				return "we still have runway " + end + " to cross"
			}
		}
	case order.CancelTakeoff:
		if is(ground.Rolling) {
			return "we're already rolling"
		}
	case order.Land:
		if o.Text == "low approach" {
			return "we need a full stop"
		}
		if f.Phase != Final {
			return "we're not on final"
		}
		if o.Runway != f.Runway {
			return "we're set up for runway " + f.Runway
		}
	case order.ContinueApch, order.GoAround:
		if f.Phase != Final {
			return "we're not on final"
		}
	case order.Exit:
		if !is(ground.Landing, ground.OffRunway) && f.Phase != Final {
			return "we're not on the runway"
		}
	case order.Contact:
		if s.contactPosition(f, o) == "" && o.Frequency == "" {
			return "we don't have that frequency"
		}
	}
	return ""
}

// isDest reports whether a clearance limit is a flight's destination.
func (s *Session) isDest(f *Flight, said string) bool {
	plain := func(t string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, t)
	}
	words := said
	said = plain(said)
	if said == strings.ToLower(f.Dest) || len(f.Dest) > 1 && said == strings.ToLower(f.Dest[1:]) {
		return true
	}
	return len(f.Filed.DestNames) == 0 || slices.ContainsFunc(f.Filed.DestNames, func(n string) bool {
		n = plain(n)
		return n != "" && said != "" && (strings.Contains(said, n) || strings.Contains(n, said))
	}) || endsAlike(words, f.Filed.DestNames)
}

// endsAlike reports whether the last telling word of what was said is a word
// of the destination's name. A recognizer may make "John F" into "June
// Foxtrot" and still hear "Kennedy". The last word, because it is what tells
// Chicago Midway from Chicago O'Hare. A near miss on it, Dallas for Dulles,
// counts if another word of the same name was heard as it is.
func endsAlike(said string, names []string) bool {
	words := func(t string) []string {
		return strings.Fields(strings.ToLower(strings.NewReplacer("'", "", "’", "", ".", " ", "-", " ", "/", " ").Replace(t)))
	}
	telling := slices.DeleteFunc(words(said), func(w string) bool {
		return len(w) < 4 || slices.Contains([]string{"international", "intl", "regional", "county", "field", "municipal", "memorial", "airport"}, w)
	})
	if len(telling) == 0 {
		return false
	}
	last, before := telling[len(telling)-1], telling[:len(telling)-1]
	return slices.ContainsFunc(names, func(n string) bool {
		name := words(n)
		return slices.Contains(name, last) ||
			slices.ContainsFunc(before, func(w string) bool { return slices.Contains(name, w) }) &&
				slices.ContainsFunc(name, func(w string) bool {
					return len(consonants(w)) > 1 && consonants(w) == consonants(last) || closeWord(last, w)
				})
	})
}

// closeWord reports whether a word heard is a near spelling of a word of a
// name: fewer than half of the letters of the longer one are wrong. Alta is
// close to Atlanta, and Dallas to Dulles.
func closeWord(heard, word string) bool {
	if len(heard) < 4 || len(word) < 4 {
		return heard == word
	}
	return 2*levenshtein(heard, word) <= max(len(heard), len(word))
}

// levenshtein counts the letters to add, drop or change to make a into b.
func levenshtein(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// contactPosition resolves whom a crew was told to contact. A frequency
// counts for more than a name; it returns "" if nobody is there.
func (s *Session) contactPosition(f *Flight, o order.Order) string {
	if o.Frequency != "" {
		for _, p := range s.F.Positions {
			if p.Frequency == o.Frequency {
				return p.ID
			}
		}
		if f.Departure && o.Position == "departure" {
			return s.radarPosition()
		}
		return ""
	}
	k := map[string]string{"departure": "approach", "clearance": "delivery"}[o.Position]
	if k == "" {
		k = o.Position
	}
	return s.position(k)
}

// execute carries out an order that a crew accepted. The situation may have
// changed since; then the crew says so.
func (s *Session) execute(f *Flight, o order.Order, cl *order.Clearance) {
	err := s.do(f, o)
	if err == nil {
		return
	}
	cl.Exec, cl.Reason = order.Refused, err.Error()
	s.log("clearance.failed", event.SourceSim, "", f.Callsign, map[string]string{"id": cl.ID, "order": string(o.Kind), "reason": err.Error()})
	if pos := s.Board.Owners[f.Callsign]; pos != "" {
		s.Channels[pos].Add(radio.Transmission{Speaker: radio.PilotReadback, From: f.Callsign, To: pos,
			Text: "unable, " + spoken(err) + ", " + f.said(), NotUntil: s.Now()})
	}
}

// spoken is why something could not be done after all, as a crew says it.
func spoken(err error) string {
	for _, x := range []struct {
		err  error
		text string
	}{
		{ground.ErrBlockedPush, "there's traffic behind us"},
		{ground.ErrNoRoute, "we can't get there from here"},
		{ground.ErrBadTaxiway, "we don't have that taxiway on the chart"},
		{ground.ErrNotAtRunway, "we're not at that runway"},
		{ground.ErrWrongPhase, "we're not in a position to do that now"},
		{ground.ErrStandInUse, "there's somebody on our gate"},
		{ground.ErrUnknownPlace, "we can't find that on the chart"},
	} {
		if errors.Is(err, x.err) {
			return x.text
		}
	}
	return err.Error()
}

func (s *Session) do(f *Flight, o order.Order) error {
	cs := f.Callsign
	switch o.Kind {
	case order.Information:
		s.instructed(f, o)
		return nil
	case order.Push:
		// The approval stands until the ramp lets it go, which the crew has
		// said in its readback.
		f.Approved, f.tail = s.Now(), o.Tail
		s.pushes(f)
		return nil
	case order.Taxi:
		n, err := s.Surf.DepartureNode(o.Runway, o.At)
		if err != nil {
			return err
		}
		if o.Runway != f.Runway {
			if err := s.Air.AssignRunway(cs, o.Runway); err != nil {
				return err
			}
			f.Runway = o.Runway
		}
		if _, err := s.Surf.Taxi(cs, n, ground.Options{Via: o.Via}); err != nil {
			return err
		}
		s.Surf.SetRunway(cs, o.Runway)
		return s.crossings(cs, o.Cross)
	case order.TaxiPark:
		s.settlesGate(f)
		if err := s.standFor(f); err != nil {
			return err
		}
		if _, err := s.Surf.Taxi(cs, f.Stand, ground.Options{Via: o.Via, Penalty: s.skips(o.Skip)}); err != nil {
			return err
		}
		return s.crossings(cs, o.Cross)
	case order.StandBy:
		return nil
	case order.HoldPosition:
		if a := s.Surf.Get(cs); a != nil && a.Phase == ground.AtStand {
			f.Approved = time.Time{} // it stays where it is
			return nil
		}
		if a := s.Surf.Get(cs); a != nil && a.Phase == ground.LinedUp {
			_ = s.Surf.Revoke(cs, f.Runway)
			return nil
		}
		return s.Surf.HoldPosition(cs, true)
	case order.Continue:
		return s.Surf.HoldPosition(cs, false)
	case order.GiveWay:
		return s.goesBehind(f, o)
	case order.Expedite:
		s.Surf.Expedite(cs)
		return nil
	case order.HoldShort:
		if o.Runway == "" {
			if err := s.Surf.HoldShortOf(cs, o.At); err != nil {
				return fmt.Errorf("we don't come to taxiway %s", o.At)
			}
			return nil
		}
		_ = s.Surf.HoldPosition(cs, false)
		return s.Surf.Revoke(cs, o.Runway)
	case order.Cross:
		_ = s.Surf.HoldPosition(cs, false)
		return s.Surf.Authorize(cs, o.Runway, ground.Cross)
	case order.LineUp:
		return s.Surf.Authorize(cs, o.Runway, ground.LineUp)
	case order.Takeoff:
		f.Turn = o.Heading
		return s.Surf.Authorize(cs, o.Runway, ground.Takeoff)
	case order.CancelTakeoff:
		return s.Surf.Revoke(cs, f.Runway)
	case order.GoAround:
		if err := s.goAround(f, "instructed"); err != nil || o.Altitude == 0 {
			return err
		}
		_, _ = s.Air.Radar(cs, "C"+strconv.Itoa(o.Altitude/100)) // else it climbs to what is published
		return nil
	case order.Exit:
		a := s.Surf.Get(cs)
		if a == nil {
			return nil // still in the air; it is looked at again on landing
		}
		if a.Phase == ground.OffRunway || o.At == "" {
			return nil // it takes the first one that it can
		}
		return s.Surf.AssignExit(cs, o.At, f.Stand)
	case order.Contact:
		to := s.contactPosition(f, o)
		if to == "" {
			// Nobody answers there. They come back.
			f.LostTill = s.Now().Add(40 * time.Second)
			if f.wrong != nil && s.Now().Sub(f.wrongAt) < 8*time.Second {
				f.wrong = nil // it was gone before anybody could correct it
			}
			s.log("radio.wrong_frequency", event.SourceSim, "", cs, map[string]string{"frequency": o.Frequency})
			return nil
		}
		return s.transfer(f, to)
	}
	return nil
}

func (s *Session) crossings(callsign string, runways []string) error {
	for _, r := range runways {
		if err := s.Surf.Authorize(callsign, r, ground.Cross); err != nil {
			return err
		}
	}
	return nil
}

// transfer moves a flight to another position's frequency. Between the
// positions of one tower the strip goes along without being asked for, so
// the handoff is offered and accepted here if that has not been done.
func (s *Session) transfer(f *Flight, to string) error {
	from := s.Board.Owners[f.Callsign]
	if from == to {
		return nil
	}
	who := s.Board.Staff(from)
	h := s.Board.Pending(f.Callsign)
	if h != nil && h.To != to {
		if err := s.Board.Recall(who, f.Callsign); err != nil {
			return err
		}
		h = nil
	}
	if h == nil {
		var err error
		if h, err = s.Board.Offer(who, f.Callsign, to, s.Now()); err != nil {
			return err
		}
	}
	if h.State != "accepted" {
		if err := s.Board.Accept(s.Board.Staff(to), f.Callsign); err != nil {
			return err
		}
	}
	if err := s.Board.Transfer(who, f.Callsign); err != nil {
		return err
	}
	f.Request, f.tuned = "", s.Now()
	f.Crew.Settle()
	f.Crew.HoldUntil = s.Now().Add(time.Duration(2+s.rng.IntN(4)) * time.Second)
	return nil
}

func (s *Session) goAround(f *Flight, why string) error {
	if err := s.Air.GoAround(f.Callsign); err != nil {
		return err
	}
	f.Crew.Landing = false
	f.GoArounds++
	f.around, f.broke = why, s.Now()
	s.metrics.GoArounds++
	s.log("flight.go_around", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "runway": f.Runway, "reason": why})
	s.stopReleases(f)
	return nil
}

// mayLand reports whether an arrival may land: it has been cleared to, and
// the runway is clear.
func (s *Session) mayLand(callsign, runway string) bool {
	f := s.flights[callsign]
	if f == nil || !f.Crew.Landing || f.Crew.Runway != runway {
		return false
	}
	return !slices.ContainsFunc(s.Surf.Occupants(runway), func(t ground.Token) bool { return t.Callsign != callsign })
}

func (s *Session) landed(l Landing) {
	f := s.flights[l.Callsign]
	if f == nil {
		return
	}
	f.Stand = s.gateFor(f)
	a, err := s.Surf.Touchdown(f.Callsign, f.Type, f.CWT, l.Runway, f.Stand, l.SpeedKnots*1.68781)
	if err != nil {
		s.log("error", event.SourceSystem, "", f.Callsign, map[string]string{"what": "landing", "error": err.Error()})
		s.removeFlight(f, err.Error())
		return
	}
	a.Stand = f.Stand // nobody else gets it meanwhile
	s.awaitsGate(f)
	f.Phase, f.Runway, f.On, f.Miles, f.Seconds = Landed, l.Runway, s.Now(), 0, 0
	f.Request = ""
	if c := s.cockpits[f.Callsign]; c != nil && string(c.Declared) == "priority" {
		s.troubled = s.pair(l.Runway)
	}
	s.metrics.Arrivals++
	s.log("flight.landed", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "runway": l.Runway, "stand": f.Stand})
}

// surfaceNotice follows what the surface model reports.
func (s *Session) surfaceNotice(n ground.Notice) {
	if n.Type != "surface.passed" {
		s.log(n.Type, event.SourceSim, "", n.Callsign, n.Data)
	}
	f := s.flights[n.Callsign]
	if f == nil {
		return
	}
	switch n.Type {
	case "surface." + string(ground.Pushing):
		f.Phase = Surface
		if s.Cfg.World != nil && f.Departure {
			s.Cfg.World.Pushed(f, s.Now())
		}
	case "surface." + string(ground.AtStand):
		if f.Departure {
			s.backAtGate(f)
			return
		}
		f.Phase, f.In = Parked, s.Now()
		s.log("flight.arrived", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "stand": f.Stand, "tail": f.Tail, "leg": f.Leg})
		s.Board.Drop(f.Callsign)
		if s.Cfg.World != nil {
			s.Cfg.World.Parked(f, s.Now())
		}
	case "surface." + string(ground.Rolling):
		s.takeoff(f)
	case "surface.turns_back": // whoever works the runway has to know
		if pos := s.first("tower"); pos != "" {
			s.Channels[pos].Add(radio.Transmission{Speaker: radio.PilotRequest, From: f.Callsign, To: pos, Urgency: radio.Pressing,
				Text: f.said() + ", there's traffic facing us at our exit, we're turning around to get off at " + n.Data["taxiway"], NotUntil: s.Now().Add(2 * time.Second)})
		}
	case "surface.airborne":
		if s.last[s.pair(f.Runway)] != nil && s.last[s.pair(f.Runway)].callsign == f.Callsign {
			l := s.last[s.pair(f.Runway)]
			l.airborne, l.crossed = true, true
		}
		if f.Filed.Rules == "VFR" {
			f.gone = s.Now().Add(40 * time.Second)
		}
	case "runway.conflict_prevented":
		// The crew saw the runway was not clear and stayed off it. That is
		// evidence about the clearance they had.
		s.find(policy.Finding{Rule: "same-runway-arr", Severity: policy.Major,
			Text: "cleared onto a runway occupied by " + n.Data["occupied_by"]}, s.lastIssuer(f), s.Board.Owners[f.Callsign], f.Callsign, 0)
	}
}

func (s *Session) lastIssuer(f *Flight) string {
	if n := len(f.Clearances); n > 0 {
		return f.Clearances[n-1].By
	}
	return ""
}

func (s *Session) pair(end string) string {
	if r, _ := s.F.Runway(end); r != nil {
		return r.ID
	}
	return ""
}

// takeoff hands a departure to the airborne simulation at the start of its
// roll.
func (s *Session) takeoff(f *Flight) {
	a := s.Surf.Get(f.Callsign)
	lat, lon := s.F.Unproject(a.P)
	if f.Filed.Rules == "VFR" {
		s.leavesVFR(f)
		return
	}
	if ch := s.Stale(f); s.F.Local() != nil && len(ch) > 0 {
		s.find(policy.Finding{Rule: "ifr-clearance", Severity: policy.Minor, Text: "took off without having been told of a change to its flight plan: " + ch[0].Field + " " + ch[0].To}, s.lastIssuer(f), s.first("delivery", "ground"), f.Callsign, 0)
	}
	flown, err := s.Air.Launch(f.Callsign, lat, lon)
	if err != nil {
		s.log("error", event.SourceSystem, "", f.Callsign, map[string]string{"what": "takeoff", "error": err.Error()})
		s.removeFlight(f, err.Error())
		return
	}
	if flown {
		must(s.Surf.Detach(f.Callsign))
	}
	f.Phase, f.Off, f.Turned = Departing, s.Now(), false
	s.metrics.Departures++
	s.last[s.pair(f.Runway)] = &lastDeparture{callsign: f.Callsign, cwt: f.CWT, srs: policy.SRS(f.SRS), roll: s.Now(), end: f.Runway}
	s.log("flight.departed", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "runway": f.Runway, "dest": f.Dest,
		"tail": f.Tail, "leg": f.Leg})
	if s.Cfg.World != nil {
		s.Cfg.World.Took(f, s.Now())
	}
}

// track follows the aircraft that the airborne simulation flies.
func (s *Session) track() {
	seen := map[string]bool{}
	for _, t := range s.Air.Targets() {
		seen[t.Callsign] = true
		f := s.flights[t.Callsign]
		switch {
		case f != nil && f.Phase == Departing:
			s.climbOut(f, t)
		case t.Arriving && t.OnTower:
			if f == nil {
				f = &Flight{Callsign: t.Callsign, Telephony: t.Telephony, Type: t.Type, CWT: t.CWT, SRS: t.SRS, Origin: t.Origin,
					Dest: s.F.ID, Phase: Enroute}
				if s.Cfg.World != nil {
					s.Cfg.World.Arrival(f)
				}
				s.ramp(f)
				s.addFlight(f)
			}
			if f.Phase == Enroute {
				f.Phase, f.Runway = Final, t.Runway
				s.log("flight.on_final", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "runway": t.Runway,
					"origin": f.Origin, "tail": f.Tail, "leg": f.Leg})
				if tw := s.first("tower", "approach"); s.Board.Owners[f.Callsign] == "" {
					must(s.Board.Assume(f.Callsign, tw))
				}
			}
			f.Runway, f.Miles = t.Runway, t.Final
			f.Seconds = t.Final / max(60, t.Speed) * 3600
			s.shortFinal(f)
		case f != nil && f.Phase == Final:
			// It went around and is on its way back to the radar controller.
			f.Phase, f.Miles, f.Seconds, f.Request = Enroute, 0, 0, ""
			f.Crew.Landing = false
			s.Board.Drop(f.Callsign)
		}
	}
	for _, f := range s.Flights() {
		if seen[f.Callsign] {
			continue
		}
		switch f.Phase {
		case Departing, Enroute, Final:
			if s.Surf.Get(f.Callsign) == nil {
				s.removeFlight(f, "left the airspace")
			}
		}
	}
}

// shortFinal has a crew that cannot land go around while there is room to.
func (s *Session) shortFinal(f *Flight) {
	why := s.unstable(f)
	if why == "" && (f.Miles > 0.45 || s.mayLand(f.Callsign, f.Runway)) {
		return
	}
	if why != "" {
		s.log("pilot.decision", event.SourceSim, "", f.Callsign, map[string]string{"what": "go around", "why": why})
	} else if why = "no landing clearance"; f.Crew.Landing {
		why = "traffic on the runway"
	}
	if s.goAround(f, why) == nil {
		s.Channels[s.Board.Owners[f.Callsign]].Add(radio.Transmission{Speaker: radio.PilotReadback, From: f.Callsign,
			To: s.Board.Owners[f.Callsign], Text: f.said() + " is going around, " + why, NotUntil: s.Now()})
	}
}

// climbOut follows a departure from its takeoff roll until the radar
// controller has it.
func (s *Session) climbOut(f *Flight, t Target) {
	r, end := s.F.Runway(f.Runway)
	p := s.F.Project(t.Lat, t.Lon)
	s.Surf.Track(f.Callsign, p, t.Speed*1.68781)
	l := s.last[r.ID]
	start, stop := r.Ends[end].P, r.Ends[1-end].P
	past := along(start, stop, p) > start.Dist(stop) || across(start, stop, p) > 1500
	if l != nil && l.callsign == f.Callsign {
		l.airborne, l.crossed = t.Airborne, past
	}
	if s.Surf.Get(f.Callsign) != nil && t.Airborne && (past || along(start, stop, p) > 6000) {
		s.Surf.Airborne(f.Callsign)
	}
	s.turns(f, t)
	if t.Altitude > s.F.ElevationFt+700 && s.kindOf(s.Board.Owners[f.Callsign]) == "tower" {
		if to := s.radarPosition(); to != "" {
			// The airborne simulation has departures call the radar
			// controller by themselves, as at many airports.
			s.Channels[s.Board.Owners[f.Callsign]].Drop(f.Callsign)
			must(s.transfer(f, to))
		}
	}
}

// along and across give a position relative to a runway, in feet.
func along(a, b, p facility.Point) float64 {
	d := a.Dist(b)
	return ((p.X-a.X)*(b.X-a.X) + (p.Y-a.Y)*(b.Y-a.Y)) / d
}

func across(a, b, p facility.Point) float64 {
	d := a.Dist(b)
	return math.Abs((p.X-a.X)*(b.Y-a.Y)-(p.Y-a.Y)*(b.X-a.X)) / d
}

// runwayState is what a tower controller can see that matters for the use of
// a runway by one aircraft.
func (s *Session) runwayState(end, callsign string) policy.Runway {
	pair := s.pair(end)
	st := policy.Runway{ID: end, Now: s.Now()}
	for _, a := range s.Surf.All() {
		if a.Callsign == callsign {
			continue
		}
		on := slices.ContainsFunc(s.Surf.Occupants(pair), func(t ground.Token) bool { return t.Callsign == a.Callsign })
		if a.Phase == ground.Rolling && on {
			continue // it is the last departure, which has its own rule
		}
		use := a.Grants[pair]
		if on && a.Phase == ground.LinedUp || use == ground.LineUp || use == ground.Takeoff {
			st.LinedUp = append(st.LinedUp, a.Callsign)
			st.Occupied = append(st.Occupied, a.Callsign)
		} else if on || use == ground.Cross {
			st.Occupied = append(st.Occupied, a.Callsign)
		}
	}
	for _, v := range s.vehicles {
		if v.Runway == pair && v.State != "waiting" {
			st.Occupied = append(st.Occupied, v.ID)
		}
	}
	for _, l := range s.locals {
		if l.Leg == "runway" && l.Callsign != callsign && s.pair(l.Runway) == pair {
			st.Occupied = append(st.Occupied, l.Callsign)
		}
	}
	// What has just been said counts as well, although nobody moves yet.
	for _, f := range s.Flights() {
		n := len(f.Clearances)
		if f.Callsign == callsign || n == 0 || f.Clearances[n-1].Exec != order.Issued || slices.Contains(st.Occupied, f.Callsign) {
			continue
		}
		for _, o := range f.Clearances[n-1].Orders {
			if s.pair(o.Runway) != pair {
				continue
			}
			switch o.Kind {
			case order.LineUp, order.Takeoff:
				st.LinedUp = append(st.LinedUp, f.Callsign)
				st.Occupied = append(st.Occupied, f.Callsign)
			case order.Cross:
				st.Occupied = append(st.Occupied, f.Callsign)
			}
		}
	}
	for _, f := range s.Flights() {
		if f.Phase == Final && f.Callsign != callsign && s.F.Dependent(pair, s.pair(f.Runway)) {
			st.Arrivals = append(st.Arrivals, policy.Arriving{Callsign: f.Callsign, Seconds: f.Seconds,
				Cleared: f.Crew.Landing && s.pair(f.Runway) == pair})
		}
	}
	slices.SortStableFunc(st.Arrivals, func(a, b policy.Arriving) int { return int(math.Copysign(1, a.Seconds-b.Seconds)) })
	for _, rw := range s.F.Runways {
		l := s.last[rw.ID]
		if l == nil || !s.F.Dependent(pair, rw.ID) || st.Last != nil && !l.roll.After(st.Last.RollStart) {
			continue
		}
		d := policy.Departed{Callsign: l.callsign, CWT: l.cwt, SRS: l.srs, RollStart: l.roll, Airborne: l.airborne, CrossedEnd: l.crossed}
		if a := s.Surf.Get(l.callsign); a != nil {
			r, e := s.F.Runway(l.end)
			d.Distance = along(r.Ends[e].P, r.Ends[1-e].P, a.P)
		}
		st.Last = &d
	}
	return st
}

// review returns the rules an order goes against as it is given.
func (s *Session) review(f *Flight, o order.Order) []policy.Finding {
	switch o.Kind {
	case order.ClearIFR:
		var miss []string
		if o.Altitude == 0 {
			miss = append(miss, "altitude")
		} else if f.Filed.Altitude > 0 && o.Altitude != f.Filed.Altitude {
			miss = append(miss, fmt.Sprintf("altitude %d instead of %d", o.Altitude, f.Filed.Altitude))
		}
		if o.Squawk == "" {
			miss = append(miss, "beacon code")
		} else if f.Filed.Squawk != "" && o.Squawk != f.Filed.Squawk {
			miss = append(miss, "beacon code "+o.Squawk+" instead of "+f.Filed.Squawk)
		}
		if o.Frequency == "" {
			miss = append(miss, "departure frequency")
		} else if s.F.Local() != nil && !slices.Contains(s.DepartureFrequencies(f), o.Frequency) {
			miss = append(miss, "departure frequency "+o.Frequency+", which nobody has for this departure")
		}
		if o.Procedure != "" && f.Filed.Procedure != "" && o.Procedure != f.Filed.Procedure {
			miss = append(miss, "departure "+o.Procedure+" instead of "+f.Filed.Procedure)
		}
		if len(miss) > 0 {
			return []policy.Finding{{Rule: "ifr-clearance", Severity: policy.Minor, Text: "clearance items missing or wrong: " + strings.Join(miss, ", ")}}
		}
	case order.ClearVFR:
		return s.reviewVFR(f, o)
	case order.Taxi:
		if len(o.Via) == 0 {
			return []policy.Finding{{Rule: "taxi-route", Severity: policy.Minor, Text: "taxi clearance without a route"}}
		}
	case order.Takeoff:
		fs := policy.CheckTakeoff(s.runwayState(o.Runway, f.Callsign), f.CWT, policy.SRS(f.SRS))
		if s.Stopped() {
			fs = append(fs, policy.Finding{Rule: s.releaseRule(), Severity: policy.Minor, Text: "takeoff without a release after " + s.stopped.callsign + " went around"})
		}
		if !f.Slot.IsZero() && (s.waitsForSlot(f) || s.Now().After(f.Slot.Add(window))) {
			fs = append(fs, policy.Finding{Rule: "flow-time", Severity: policy.Minor, Text: "takeoff outside its departure time of " + slotText(f.Slot)})
		}
		return append(fs, s.reviewHeading(f, o)...)
	case order.LineUp:
		fs := policy.CheckLineUp(s.runwayState(o.Runway, f.Callsign), o.Traffic != "")
		if s.combined() {
			fs = append(fs, policy.Finding{Rule: "luaw-combined", Severity: policy.Minor, Text: "line up and wait while the tower position is combined with another"})
		}
		return fs
	case order.Land:
		return policy.CheckLanding(s.runwayState(o.Runway, f.Callsign), f.Seconds)
	case order.Cross:
		st := s.runwayState(o.Runway, f.Callsign)
		rolling := st.Last != nil && s.last[s.pair(o.Runway)] != nil && st.Last.Callsign == s.last[s.pair(o.Runway)].callsign && !st.Last.CrossedEnd && s.Surf.Get(st.Last.Callsign) != nil
		return policy.CheckCrossing(st, rolling)
	}
	return nil
}

// skips keeps a route from going onto the ramp at a place.
func (s *Session) skips(at string) func(string, string) float64 {
	if at == "" {
		return nil
	}
	return func(from, to string) float64 {
		if from == at && s.F.EdgeBetween(from, to).Kind == facility.EdgeRamp {
			return -1
		}
		return 0
	}
}
