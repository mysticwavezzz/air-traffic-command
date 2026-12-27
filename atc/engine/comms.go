package engine

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	callsign2 "github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/pilot"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// scope lists the orders each kind of position gives.
var scope = map[string][]order.Kind{
	"delivery": {order.ClearIFR, order.ClearVFR, order.ReadbackCorrect},
	"ground": {order.Exit, order.Push, order.Taxi, order.TaxiPark, order.HoldPosition, order.Continue, order.HoldShort, order.Cross,
		order.ReadbackCorrect},
	"tower": {order.LineUp, order.Takeoff, order.CancelTakeoff, order.Land, order.ContinueApch, order.GoAround, order.Exit,
		order.HoldShort, order.HoldPosition, order.Cross, order.Continue, order.Taxi, order.ReadbackCorrect},
	"approach": {order.Radar, order.GoAround},
	"center":   {order.Radar},
}

// inScope reports whether a kind of position gives an order. Ground does
// clearance delivery's work at a field that has none.
func (s *Session) inScope(kind string, k order.Kind) bool {
	if kind == "ground" && s.position("delivery") == "" && (k == order.ClearIFR || k == order.ClearVFR) {
		return true
	}
	if k == order.Contact || (order.Order{Kind: k}).Aside() {
		return true
	}
	return slices.Contains(scope[kind], k)
}

// stations returns the aircraft on the frequencies somebody works.
func (s *Session) stations(who string) []radio.Station {
	var st []radio.Station
	for _, f := range s.Flights() {
		if o := s.Board.Owners[f.Callsign]; o != "" && s.Board.Staff(o) == who {
			st = append(st, radio.Station{Callsign: f.Callsign, Telephony: f.Telephony})
		}
	}
	return st
}

func (s *Session) runwayEnds() []string {
	var ends []string
	for _, r := range s.F.Runways {
		ends = append(ends, r.Ends[0].ID, r.Ends[1].ID)
	}
	return ends
}

// withTower reports whether an aircraft is with a controller of the field. One
// that went around is with nobody of them any more.
func (s *Session) withTower(callsign string) bool {
	o := s.Board.Owners[callsign]
	return s.flights[callsign] != nil && o != "" && o != s.radarPosition()
}

// sureOfIt is how certain a recognizer has to be of "readback correct", which
// is one syllable away from the opposite.
const sureOfIt = .7

// Interpret says what a transmission by somebody would be taken to mean. It
// changes nothing.
func (s *Session) Interpret(who, text string, heard float64) radio.Result {
	if r := s.forVehicle(who, text); r != nil {
		return *r
	}
	if r := s.forLocal(who, text); r != nil {
		return *r
	}
	if r, all := radio.Everybody(text, radio.Context{Taxiways: s.F.Taxiways(), Meet: s.F.Meet, Runways: s.runwayEnds()}); all {
		return r
	}
	r := radio.Parse(text, radio.Context{Stations: s.stations(who), Taxiways: s.F.Taxiways(), Meet: s.F.Meet, Runways: s.runwayEnds(), Heard: heard})
	if r.Status == radio.OK {
		s.sense(&r)
	}
	if o := r.Orders; r.Status == radio.OK && o[0].Kind == order.ReadbackCorrect && o[0].Text == "" && heard > 0 && heard < sureOfIt {
		// Half a syllable makes it the opposite.
		r.Status, r.Orders, r.Reason, r.Ask = radio.Clarify, nil, "correct or incorrect?", "confirm our readback was correct, "
	}
	if r.Status == radio.OK || !s.worksRadar(who) {
		return r
	}
	if a := s.airReply(who, text, heard); a != nil {
		return *a
	}
	if s.withTower(r.Callsign) {
		return r
	}
	if heard != 0 && heard < radio.MinConfidence {
		r.Status, r.Reason, r.Orders = radio.Clarify, "not heard clearly", nil
		return r
	}
	// Not for the surface: the airborne simulation knows radar phraseology.
	ours := s.inTheAir(who)
	text = radio.TidyFor(radio.Plain(text, ours), ours)
	if why := radio.Doubt(text, s.inTheAir(who)); why != "" {
		r.Status, r.Reason, r.Orders = radio.Clarify, why, nil
		return r
	}
	cs, cmds, unsure := s.Air.Interpret(text)
	if t, ok := s.Air.Target(cs); ok && radio.CallsAnother(text, t.Telephony) {
		unsure, r.Reason = true, "nobody by that callsign"
	}
	if !unsure && heard != 0 {
		// It is good at guessing. What a recognizer has written has to bear it out.
		t, _ := s.Air.Target(cs)
		unsure = !radio.Spoken(text, cs, t.Telephony, cmds)
	}
	if t, ok := s.Air.Target(cs); ok && !unsure && clearsApproach(cmds) && !t.Arriving && s.flights[cs] == nil && t.Dest != s.F.ID {
		// An approach for one that only passes through. None of it can have been
		// meant for it, a descent least of all.
		r.Callsign, r.Status, r.Orders, r.Reason = cs, radio.Clarify, nil, "it only passes through: cleared approach"
		return r
	}
	if unsure || cs == "" || cmds == "" {
		// It was to one of ours, and it is not a radar instruction.
		q := radio.Parse(text, radio.Context{Stations: ours, Taxiways: s.F.Taxiways(), Meet: s.F.Meet, Runways: s.runwayEnds(), Heard: heard})
		if q.Status == radio.OK && !slices.ContainsFunc(q.Orders, func(o order.Order) bool { return !toAnyone(o.Kind) }) {
			return q
		}
		x, flies := s.Air.Target(q.Callsign)
		if flies && q.Status == radio.OK && q.Orders[0].Kind == order.Contact && len(q.Skipped) == 0 && s.flights[q.Callsign] == nil {
			// The simulation does not know every name that a facility goes by.
			if o := s.toSector(who, q.Callsign, text); o != nil {
				q.Orders = []order.Order{*o}
			} else {
				q.Orders = []order.Order{{Kind: order.Radar, Text: map[bool]string{true: "TO", false: "FC"}[q.Orders[0].Position == "tower"]}}
			}
			return q
		}
		if way, to := radio.Level(text); flies && to > 0 && (way == "climb" && float64(to) < x.Altitude-200 || way == "descend" && float64(to) > x.Altitude+200) {
			r.Callsign, r.Reason = q.Callsign, fmt.Sprintf("it is at %s and cannot %s to %s", feetSaid(x.Altitude), way, feetSaid(float64(to)))
			r.Ask = fmt.Sprintf("we're at %s, say again the altitude, ", feetSaid(x.Altitude))
			r.Status, r.Orders = radio.Clarify, nil
			return r
		}
		if q.Callsign != "" && r.Callsign == "" {
			r.Callsign, r.Rest, r.Reason = q.Callsign, q.Rest, "not understood"
			if len(q.Skipped) > 0 {
				r.Reason += ": " + strings.Join(q.Skipped, " ")
			}
		}
		if q.Callsign == r.Callsign {
			r.Rest = q.Rest
		}
		if r.Reason == "" {
			r.Reason = "not understood"
		}
		r.Status, r.Orders = radio.Clarify, nil
		return r
	}
	if cmds == "FC" || cmds == "TO" {
		if o := s.toSector(who, cs, text); o != nil {
			return radio.Result{Status: radio.OK, Callsign: cs, Confidence: 1, Orders: []order.Order{*o}}
		}
	}
	return radio.Result{Status: radio.OK, Callsign: cs, Confidence: 1, Orders: []order.Order{{Kind: order.Radar, Text: cmds}}}
}

// clearsApproach reports whether commands of the airborne simulation have an
// approach clearance.
func clearsApproach(cmds string) bool {
	return slices.ContainsFunc(strings.Fields(cmds), func(c string) bool {
		return len(c) > 1 && c[0] == 'C' && strings.ContainsRune("IRLVS", rune(c[1])) && len(c) < 6 && !strings.Contains(c, "/")
	})
}

// sense settles what "continue" means to the aircraft that was called: to go on
// with the approach, or to move on after it was told to hold its position.
func (s *Session) sense(r *radio.Result) {
	a := s.Surf.Get(r.Callsign)
	for i := range r.Orders {
		if r.Orders[i].Kind != order.ContinueApch || a == nil {
			continue
		}
		if a.Speed > 0 || a.Leg+1 >= len(a.Path) {
			r.Status, r.Orders, r.Reason = radio.Clarify, nil, "continue what?"
			return
		}
		r.Orders[i] = order.Order{Kind: order.Continue}
	}
}

// airReply reads what a radar controller said as an answer to a crew in the
// air, or returns nil if it is not one.
func (s *Session) airReply(who, text string, heard float64) *radio.Result {
	r := radio.Parse(text, radio.Context{Stations: s.inTheAir(who), Heard: heard})
	if r.Status != radio.OK || len(r.Skipped) > 0 {
		return nil // the airborne simulation may know it
	}
	for _, o := range r.Orders {
		if !toAnyone(o.Kind) || o.Items() && (o.Kind == order.ReadBack || o.Kind == order.ReadbackIncorrect) ||
			o.Kind == order.Traffic || o.Kind == order.GiveWay || o.Kind == order.Expedite || o.Kind == order.Report && strings.Contains(o.Text, "sight") {
			return nil // it knows these better
		}
	}
	return &r
}

// inTheAir lists the aircraft on the radar controller's frequency.
func (s *Session) inTheAir(who string) []radio.Station {
	var st []radio.Station
	for _, t := range s.Air.Targets() {
		if t.Ours && t.Airborne && (!s.sectored() || s.Board.Staff(s.radarOf(t.Callsign)) == who) {
			st = append(st, radio.Station{Callsign: t.Callsign, Telephony: t.Telephony})
		}
	}
	return st
}

func (s *Session) worksRadar(who string) bool {
	return slices.ContainsFunc(s.radars, func(p string) bool { return s.Board.Staff(p) == who })
}

// onScope says which aircraft are for a radar controller to work, or is nil if
// there is only one.
func (s *Session) onScope(who string) func(callsign string) bool {
	if !s.sectored() {
		return nil
	}
	return func(cs string) bool { return s.Board.Staff(s.radarOf(cs)) == who }
}

// Say transmits what a controller said and has the crew act on it.
func (s *Session) Say(who string, role policy.Role, text string, heard float64) (radio.Result, *order.Clearance, error) {
	if err := policy.MayCommand(role); err != nil {
		s.log("command.rejected", s.sourceOf(who), who, "", map[string]string{"text": text, "reason": err.Error()})
		return radio.Result{Status: radio.Clarify, Reason: err.Error()}, nil, err
	}
	s.metrics.Commands++
	r := s.Interpret(who, text, heard)
	switch r.Status {
	case radio.Clarify:
		if s.spoken > 0 {
			s.query(who, r)
		}
		s.metrics.Clarified++
		data := map[string]string{"text": text, "reason": r.Reason, "confidence": strconv.FormatFloat(r.Confidence, 'f', 2, 64), "heard": strconv.FormatFloat(heard, 'f', 2, 64)}
		if s.second != "" {
			data["second"] = s.second
		}
		s.log("radio.unclear", s.sourceOf(who), who, r.Callsign, data)
		return r, nil, nil
	case radio.Cancel:
		return r, nil, nil
	}
	if r.Callsign == "" { // to all who listen
		cl := s.broadcast(who, text, r)
		return r, cl, nil
	}
	s.sure = heard
	cl, err := s.Instruct(who, role, r.Callsign, r.Orders, text)
	s.sure = 0
	if err != nil {
		r.Status, r.Reason = radio.Clarify, err.Error()
		if s.spoken > 0 {
			s.query(who, r) // it was said, and the crew heard it
		}
	}
	return r, cl, err
}

// Instruct has a controller give an aircraft orders. It checks that the
// controller may, notes what rules they go against, and transmits them. The
// crew decides what happens next, once it has heard them.
func (s *Session) Instruct(who string, role policy.Role, callsign string, orders []order.Order, text string) (*order.Clearance, error) {
	if err := policy.MayCommand(role); err != nil {
		s.log("command.rejected", s.sourceOf(who), who, callsign, map[string]string{"reason": err.Error()})
		return nil, err
	}
	if len(orders) == 0 {
		return nil, fmt.Errorf("no instruction")
	}
	if v := s.vehicle(callsign); v != nil && orders[0].Kind == order.Vehicle {
		return s.instructVehicle(who, v, orders[0], text)
	}
	if l := s.local(callsign); l != nil && orders[0].Kind == order.Vehicle {
		return s.instructLocal(who, l, orders[0], text)
	}
	f := s.flights[callsign]
	pos := s.radarOf(callsign)
	if f != nil {
		pos = s.Board.Owners[callsign]
	}
	back := f == nil || pos == "" // one that went around is with the radar controller again
	air := orders[0].Kind == order.Radar || back && (isAnswer(orders[0].Kind) || toAnyone(orders[0].Kind) || orders[0].Kind == order.Contact && s.sectored())
	if air && (back || pos == s.radarPosition()) {
		pos = s.radarOf(callsign)
		if pos == "" || s.Board.Staff(pos) != who {
			return nil, fmt.Errorf("%s does not work %s", who, pos)
		}
	} else if err := s.Board.MayIssue(who, callsign); err != nil {
		s.log("command.rejected", s.sourceOf(who), who, callsign, map[string]string{"reason": err.Error()})
		return nil, err
	}
	for _, o := range orders {
		ok := false
		for _, p := range s.Board.Works(who) {
			ok = ok || s.inScope(s.kindOf(p), o.Kind)
		}
		if !ok {
			err := fmt.Errorf("%s is not for %s to give", strings.ReplaceAll(string(o.Kind), "_", " "), pos)
			s.log("command.rejected", s.sourceOf(who), who, callsign, map[string]string{"reason": err.Error()})
			return nil, err
		}
	}

	st := order.Written
	name := callsign
	if f != nil {
		name = f.said()
		orders = s.puts(f, orders)
		s.complete(f, orders)
	}
	if text == "" {
		text = st.Transmission(name, orders)
	}
	cl := &order.Clearance{ID: fmt.Sprintf("K%05d", s.nextID), Callsign: callsign, Position: pos, By: who, Issued: s.Now(),
		Orders: orders, Readback: order.ReadbackPending, Exec: order.Issued, Text: text}
	s.nextID++
	data := map[string]string{"id": cl.ID, "position": pos, "text": text}
	if s.sure > 0 { // it was spoken: what was made of it, and how certain that was
		data["understood"], data["confidence"] = st.Transmission(name, orders), strconv.FormatFloat(s.sure, 'f', 2, 64)
	}
	ev := s.log("clearance.issued", s.sourceOf(who), who, callsign, data)
	if f != nil {
		cl.Version = f.Version
		f.Clearances = append(f.Clearances, cl)
		if n := len(f.Clearances); n > 40 {
			f.Clearances = slices.Clone(f.Clearances[n-40:])
		}
		if orders[0].Kind == order.Taxi && f.Departure && !slices.ContainsFunc(orders, func(o order.Order) bool { return o.Kind == order.Information }) {
			if o := s.informs(f); o != nil && s.Now().Sub(s.Information().At) > 2*time.Minute {
				had := "said nothing about the information it has"
				if f.HasATIS != "" {
					had = "has information " + order.Spell(f.HasATIS)
				}
				s.find(policy.Finding{Rule: "atis", Severity: policy.Info, Text: "taxied without the current information: it " + had + ", and " + order.Spell(o.Text) + " is current"}, who, pos, callsign, ev.Seq)
			}
		}
		for _, o := range orders {
			for _, fd := range s.review(f, o) {
				s.find(fd, who, pos, callsign, ev.Seq)
			}
			switch o.Kind {
			case order.ClearIFR:
				s.delivered(f, who, pos, "voice", text, s.voiced(f, o), ev.Seq)
			case order.ClearVFR:
				s.delivered(f, who, pos, "voice", text, s.Plan(f), ev.Seq)
			}
		}
	}
	if f != nil && f.wrong != nil {
		f.wrongAt = s.Now() // this may be the correction, which the crew has yet to hear
	}
	s.Channels[pos].Drop(callsign) // the crew listens instead of finishing its call
	if f != nil && f.dueCl != nil {
		// Whatever it was about to do can wait until it has heard this.
		f.dueAt = s.Now().Add(radio.Duration(text) + 2*time.Second)
	}
	s.transmits(who, pos, radio.Transmission{ID: int(ev.Seq), Speaker: radio.Controller, From: pos, To: callsign, Text: text, Orders: orders, Ref: cl.ID})
	return cl, nil
}

// transmits puts what a controller says on the air.
func (s *Session) transmits(who, pos string, t radio.Transmission) {
	if s.spoken > 0 {
		// It has been said already, in real time.
		for _, x := range s.Channels[pos].Said(t, s.spoken, s.Now()) {
			s.heard(x)
		}
	} else if c := s.Channels[pos]; (s.waits || IsAI(who)) && c.Busy() {
		c.Add(t)
	} else if k := c.Key(t, s.Now()); k.Blocked {
		s.heard(*k) // by nobody
	}
}

func seconds(x float64) time.Duration { return time.Duration(x * float64(time.Second)) }

// keyLimit is how long a key can be down, with the recognizer's time, before
// the frequency is free again whatever happened to the microphone.
const keyLimit = 45 * time.Second

// key takes the frequencies that somebody works, or gives them back. Whoever
// was talking is stepped on and has to say it again.
func (s *Session) key(who string, down bool) {
	if !down {
		delete(s.keyed, who)
		return
	}
	if s.keyed == nil {
		s.keyed = map[string]time.Time{}
	}
	s.keyed[who] = s.Now()
	for _, p := range s.Board.IDs() {
		if c := s.Channels[p]; c != nil && s.Board.Staff(p) == who {
			if t := c.SteppedOn(s.Now()); t != nil {
				s.heard(*t)
			}
		}
	}
}

// query has a crew ask when something said into the microphone was not
// understood. If it is not clear who was meant, one of those it could have
// been asks; if nobody was, nobody answers, as on a real frequency.
func (s *Session) query(who string, r radio.Result) {
	cs, ask, tail := r.Callsign, "say again for ", ""
	if len(r.Candidates) > 0 {
		cs, ask, tail = r.Candidates[0], "was that for ", "?"
	} else if r.Ask != "" {
		ask = r.Ask
	} else if side, ok := strings.CutSuffix(r.Reason, " left or right?"); ok {
		ask, tail = side+", left or right, ", "?"
	} else if w := s.wonders(r); w != "" {
		ask, tail = w+", ", "?"
	}
	f := s.flights[cs]
	if t, ok := s.Air.Target(cs); ok && f == nil && s.Board.Staff(s.radarOf(cs)) == who {
		s.Channels[s.radarOf(cs)].Add(radio.Transmission{Speaker: radio.PilotReadback, From: cs, To: s.radarOf(cs), Text: ask + CallName(cs, t.Telephony) + tail,
			NotUntil: s.Now().Add(2*time.Second - s.ago)})
		return
	}
	if f == nil || s.Board.Staff(s.Board.Owners[cs]) != who || s.Now().Before(f.LostTill) {
		return
	}
	pos := s.Board.Owners[cs]
	s.Channels[pos].Add(radio.Transmission{Speaker: radio.PilotReadback, From: cs, To: pos, Text: ask + f.said() + tail,
		NotUntil: s.Now().Add(f.Crew.Reply(0.3, s.rng) - s.ago)})
}

// complete fills in what a controller may leave out because it is obvious.
func (s *Session) complete(f *Flight, orders []order.Order) {
	for i := range orders {
		o := &orders[i]
		if o.Kind == order.Contact && o.Position == "" {
			for _, p := range s.F.Positions {
				if p.Frequency == o.Frequency {
					o.Position = p.Kind
				}
			}
		}
		if (o.Kind == order.Taxi) && len(o.Via) == 0 && o.At == "" {
			o.Text = "no route given"
		}
		if o.Kind == order.Transponder && o.Squawk != "" && f.want.Pattern && !f.Crew.Cleared {
			*o = order.Order{Kind: order.ClearVFR, Squawk: o.Squawk} // all that one in the pattern needs
		}
		if o.Kind == order.ClearIFR {
			said := o.Dest
			// The pilot reads back the airport's name, not what was heard.
			if n := f.Filed.DestNames; len(n) > 0 && o.Dest != "" && s.isDest(f, o.Dest) {
				o.Dest = n[len(n)-1]
				if strings.EqualFold(n[0], said) {
					o.Dest = n[0]
				}
			}
			if p := s.published(o.Procedure); p != "" {
				o.Procedure = p
			} else if sameProcedure(o.Procedure, f.Filed.Procedure) || s.garbledProcedure(o.Procedure, f.Filed.Procedure) {
				o.Procedure = f.Filed.Procedure
			}
		}
	}
}

// sameProcedure reports whether a departure procedure is the one that is
// filed, however a recognizer has spelled it: Kallie seven is KALLI7.
func sameProcedure(said, filed string) bool {
	const digits = "0123456789"
	a, b := strings.TrimRight(said, digits), strings.TrimRight(filed, digits)
	if len(a) < 3 || len(b) < 3 || said[len(a):] != filed[len(b):] {
		return false
	}
	return strings.EqualFold(a, b) || len(b) > 3 && strings.EqualFold(a[:3], b[:3]) ||
		len(consonants(b)) > 1 && consonants(a) == consonants(b)
}

// garbledProcedure reports whether what was heard has the number of the filed
// procedure but a name that nobody here is filed with: "lose out 6" is LUCYL6.
// It is not held against the controller.
func (s *Session) garbledProcedure(said, filed string) bool {
	const digits = "0123456789"
	stem, number := strings.TrimRight(said, digits), strings.TrimLeft(filed, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if stem == "" || number == "" || said[len(stem):] != number {
		return false
	}
	for _, f := range s.Flights() {
		if p := f.Filed.Procedure; p != filed && sameProcedure(stem+p[len(strings.TrimRight(p, digits)):], p) {
			return false // another one that there is
		}
	}
	return true
}

// published finds the procedure that was named, if the facility's are known.
func (s *Session) published(said string) string {
	l := s.F.Local()
	if l == nil || said == "" {
		return ""
	}
	digits := map[string]string{"ONE": "1", "TWO": "2", "THREE": "3", "FOUR": "4", "FIVE": "5", "SIX": "6", "SEVEN": "7", "EIGHT": "8", "NINE": "9"}
	for _, sid := range l.SIDs {
		name, n, _ := strings.Cut(sid.Name, " ")
		if said == sid.ID || sameProcedure(said, sid.ID) || sameProcedure(said, name+digits[n]) {
			return sid.ID
		}
	}
	return ""
}

// consonants is how a name sounds, roughly: a recognizer is surer of its
// consonants than of its vowels.
func consonants(name string) string {
	var out []rune
	for _, r := range strings.ToUpper(name) {
		if strings.ContainsRune("AEIOUY ", r) || len(out) > 0 && out[len(out)-1] == r {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// find records a finding. Nobody is held to a rule that was not in force on
// the day, or that nobody has read; then it is only noted.
func (s *Session) find(fd policy.Finding, who, pos, callsign string, cause uint64) {
	var causes []uint64
	if cause != 0 {
		causes = append(causes, cause)
	}
	graded, why := policy.Graded(fd.Rule, s.Now(), s.Cfg.Mode, s.F.ID)
	if !graded {
		fd.Severity = policy.Info
	}
	data := map[string]string{"rule": fd.Rule, "severity": fd.Severity.String(), "text": fd.Text, "position": pos}
	if !graded {
		data["ungraded"] = why
	}
	ev := s.log("rule.finding", event.SourceSystem, who, callsign, data, causes...)
	s.Findings = append(s.Findings, Finding{fd, s.Now(), ev.Seq, who, pos, callsign})
}

// clearance finds a clearance by its ID.
func (f *Flight) clearance(id string) *order.Clearance {
	for i := len(f.Clearances) - 1; i >= 0; i-- {
		if f.Clearances[i].ID == id {
			return f.Clearances[i]
		}
	}
	return nil
}

// heard handles a transmission that has just ended.
func (s *Session) heard(t radio.Transmission) {
	s.Radio = append(s.Radio, t)
	if n := len(s.Radio); n > 4000 {
		s.Radio = slices.Clone(s.Radio[n-3000:])
	}
	src := event.SourceSim
	if t.Speaker == radio.Controller {
		src = s.sourceOf(s.Board.Staff(t.From))
	}
	typ := "radio.transmission"
	if t.Blocked {
		typ = "radio.blocked"
	}
	s.log(typ, src, t.From, t.To, map[string]string{"channel": t.Channel, "text": t.Text, "ref": t.Ref,
		"seconds": strconv.FormatFloat(t.End.Sub(t.Start).Seconds(), 'f', 1, 64)})

	if v := s.vehicle(t.To); v != nil && t.Speaker == radio.Controller {
		s.toDriver(v, t)
		return
	}
	if l := s.local(t.To); l != nil && t.Speaker == radio.Controller {
		s.toLocal(l, t)
		return
	}
	if l := s.local(t.From); l != nil {
		if t.Blocked && !l.Told {
			l.Asked = s.Now().Add(-time.Minute)
		}
		return
	}
	if v := s.vehicle(t.From); v != nil {
		if t.Blocked && v.State == "waiting" {
			v.Asked, v.Asks = s.Now().Add(-80*time.Second), max(0, v.Asks-1) // again soon
		}
		return
	}
	if t.Speaker == radio.Controller {
		if t.To != "" { // else it was to all, see broadcast
			s.toCrew(t)
		}
		return
	}
	f := s.flights[t.From]
	if c := s.cockpits[t.From]; c != nil && t.Speaker == radio.PilotRequest {
		switch n := pilot.Need(t.Ref); n {
		case pilot.NeedDeviation, pilot.NeedFuel, pilot.NeedPriority, pilot.NeedDivert, pilot.NeedHigher, pilot.NeedOnCourse, pilot.NeedRide, pilot.NeedTime:
			if t.Blocked {
				c.AskedAt = s.Now().Add(-35 * time.Second) // again soon
			} else {
				c.Request = n
			}
			return
		}
	}
	if f == nil {
		return
	}
	if f.wrong != nil && t.Ref == f.wrong.ID {
		f.wrongAt = s.Now() // the controller can know it from here on
	}
	if t.Blocked {
		if t.Speaker == radio.PilotRequest {
			f.Crew.Unheard(s.Now().Add(time.Duration(2+s.rng.IntN(6)) * time.Second)) // they heard it, and call again
		} else if t.Tries < 3 {
			t.Tries++
			t.Blocked, t.NotUntil = false, s.Now().Add(time.Duration(1+s.rng.IntN(3))*time.Second)
			s.Channels[t.Channel].Add(t)
		}
		return
	}
	s.saidATIS(f, t)
	if t.Speaker == radio.PilotRequest {
		if !f.lastTold().After(t.Start) { // else it has been answered meanwhile
			if n := pilot.Need(t.Ref); f.Request != n {
				f.Request, f.RequestAt = n, s.Now() // asking again does not lose its place
			}
			f.CalledAt = s.Now()
		}
		return
	}
	// The end of a readback: the crew starts to do what it read back.
	if cl := f.clearance(t.Ref); cl != nil && cl == f.dueCl {
		f.dueAt = s.Now().Add(f.Crew.Delay(0, s.rng))
	}
}

// toAnyone are what any controller can say to an aircraft, wherever it is.
func toAnyone(k order.Kind) bool {
	return (order.Order{Kind: k}).Aside()
}

// souls is how many people are on board, by the size of the type.
func souls(typ string, r uint32) int {
	seats := 150
	switch {
	case typ == "":
	case strings.HasPrefix(typ, "C1"), strings.HasPrefix(typ, "P28"), strings.HasPrefix(typ, "SR2"), strings.HasPrefix(typ, "BE"):
		return 1 + int(r%3)
	case strings.HasPrefix(typ, "CRJ"), strings.HasPrefix(typ, "E1"), strings.HasPrefix(typ, "E7"), strings.HasPrefix(typ, "DH"), strings.HasPrefix(typ, "AT"):
		seats = 66
	case strings.HasPrefix(typ, "C"), strings.HasPrefix(typ, "GL"), strings.HasPrefix(typ, "LJ"), strings.HasPrefix(typ, "F"), strings.HasPrefix(typ, "H25"), strings.HasPrefix(typ, "E5"), strings.HasPrefix(typ, "GA"):
		return 3 + int(r%5)
	}
	return seats*6/10 + int(r)%(seats*4/10)
}

// toCrew has a crew take in what a controller said to it.
func (s *Session) toCrew(t radio.Transmission) {
	f := s.flights[t.To]
	if f != nil && f.asked && !t.Blocked && slices.ContainsFunc(t.Orders, func(o order.Order) bool { return o.Squawk == f.Filed.Squawk && o.Squawk != "" }) {
		f.Crew.Confirmed = true // that was all it wanted to know about its digital clearance
	}
	if s.airAnswer(t) {
		return
	}
	also, done := s.chats(&t)
	if done || f == nil && s.changes(t) {
		return
	}
	if f == nil || t.Orders[0].Kind == order.Radar {
		s.radar(t)
		return
	}
	cl := f.clearance(t.Ref)
	if t.Blocked || cl == nil || s.Board.Owners[f.Callsign] != t.Channel || s.Now().Before(f.LostTill) {
		if cl != nil {
			cl.Exec, cl.Readback, cl.Reason = order.Lost, order.ReadbackNone, "not heard"
		}
		return
	}
	if len(also) == 0 && !slices.ContainsFunc(t.Orders, func(o order.Order) bool { return o.Kind != order.Information }) {
		// Information alone takes nothing back that was said before.
		cl.Exec, cl.Readback = order.Active, order.ReadbackOK
		text := f.Crew.Readback(f.said(), t.Orders, s.rng)
		for _, o := range t.Orders {
			s.instructed(f, o)
		}
		s.Channels[t.Channel].Add(radio.Transmission{Speaker: radio.PilotReadback, From: f.Callsign, To: t.From, Ref: cl.ID, Text: text,
			NotUntil: s.Now().Add(f.Crew.Reply(0.3, s.rng) - s.ago)})
		return
	}
	v := s.view(f)
	a := f.Crew.Hear(t.Orders, v, s.feasibility(f), s.Cfg.ErrorRate, s.rng)
	was := f.Request
	f.Request, f.again = pilot.NeedNothing, nil
	reply := radio.Transmission{Speaker: radio.PilotReadback, From: f.Callsign, To: t.From, Ref: cl.ID, Orders: a.Orders,
		NotUntil: s.Now().Add(f.Crew.Reply(v.Workload, s.rng) - s.ago)}
	switch {
	case a.Missed:
		// Nobody answers. The controller notices, or does not.
		cl.Exec, cl.Readback, cl.Reason = order.Lost, order.ReadbackNone, "no answer"
		f.Request = was
		s.log("radio.no_answer", event.SourceSim, "", f.Callsign, map[string]string{"id": cl.ID})
		return
	case a.Again:
		cl.Exec, cl.Readback, cl.Reason = order.Lost, order.ReadbackNone, "the crew asked to say again"
		reply.Text = "say again for " + f.said()
		f.Request, f.again = was, cl // it has not been answered
	case a.Unable != "":
		cl.Exec, cl.Readback, cl.Reason = order.Refused, order.ReadbackNone, a.Unable
		reply.Text = "unable, " + a.Unable + ", " + f.said()
		if a.Unable == whichWay {
			reply.Text = f.said() + ", " + whichWay
			f.Request = was // it still waits to taxi
		} else if !slices.ContainsFunc(cl.Orders, func(o order.Order) bool { return !o.Aside() }) {
			f.Request = was // it was only a remark
		}
		s.log("clearance.refused", event.SourceSim, "", f.Callsign, map[string]string{"id": cl.ID, "reason": a.Unable})
	default:
		reply.Text = f.Crew.Readback(f.said(), a.Says(), s.rng)
		if a.Orders[0].Kind == order.Push {
			if ws := waitsFor[s.heldAtGate(f)]; ws != nil {
				reply.Text += ", " + ws[int(s.of(f.Callsign, "says why")*float64(len(ws)))]
			}
		}
		if !slices.ContainsFunc(a.Orders, func(o order.Order) bool {
			return !o.Aside() && o.Kind != order.ContinueApch || o.Kind == order.Unable || o.Kind == order.Approve || o.Kind == order.ReadbackCorrect
		}) {
			f.Request = was // it has been heard, and still stands
		}
		if len(also) > 0 {
			reply.Text = strings.Join(also, ", ") + ", " + reply.Text
		}
		if f.dueCl != nil && slices.ContainsFunc(a.Orders, replaces) {
			f.dueCl.Exec, f.due = order.Superseded, nil
		} else if f.dueCl != nil {
			f.dueCl.Exec = order.Active // it does both
		}
		f.Version++
		cl.Version = f.Version
		cl.Readback = order.ReadbackOK
		f.due, f.dueCl = append(slices.Clone(f.due), a.Orders...), cl
		f.dueAt = s.Now().Add(time.Minute) // until the readback has been said
		s.settles(f, t)
		if f.wrong == nil {
			f.read, f.omitted = a.Orders, a.Left
		}
		if a.Wrong != "" {
			s.metrics.Misheard++
			f.read, f.omitted = a.Orders, a.Left
			cl.Readback, f.wrong, f.wrongAt, f.missed = order.ReadbackWrong, cl, s.Now().Add(radio.Duration(cl.Text)), a.Wrong
			s.log("radio.readback_error", event.SourceSim, "", f.Callsign, map[string]string{"id": cl.ID, "what": a.Wrong})
		}
		s.log("clearance.accepted", event.SourceSim, "", f.Callsign, map[string]string{"id": cl.ID,
			"version": strconv.Itoa(f.Version), "readback": string(cl.Readback)})
	}
	s.Channels[t.Channel].Add(reply)
}

// replaces reports whether an order takes the place of what a crew has read
// back and not done yet. The others are done as well.
func replaces(o order.Order) bool {
	switch o.Kind {
	case order.Taxi, order.TaxiPark, order.HoldPosition, order.CancelTakeoff, order.GoAround, order.LineUp, order.Takeoff, order.Land, order.ClearIFR, order.ClearVFR, order.Push:
		return true
	}
	return false
}

// settles ends the matter of a wrong readback if this transmission says the
// same again, or says that it was right, which is the controller's mistake.
func (s *Session) settles(f *Flight, t radio.Transmission) {
	if f.wrong == nil {
		return
	}
	for _, o := range t.Orders {
		if o.Kind == order.ReadbackCorrect {
			s.find(policy.Finding{Rule: "readback", Severity: policy.Minor, Text: "a wrong readback was called correct: " + f.missed}, s.Board.Staff(t.From), t.From, f.Callsign, uint64(t.ID))
			f.wrong = nil
			return
		}
		if slices.ContainsFunc(f.wrong.Orders, func(w order.Order) bool { return w.Kind == o.Kind }) || replaces(o) || o.Kind == order.HoldShort {
			f.wrong = nil
			return
		}
	}
}

// radar passes radar instructions to the airborne simulation.
func (s *Session) radar(t radio.Transmission) {
	if t.Blocked || len(t.Orders) == 0 {
		return
	}
	said := t.Orders[0].Text
	heard, lapse, what := s.slip(t.To, said)
	reply, err := s.Air.Radar(t.To, heard)
	d := map[string]string{"commands": said}
	if c := s.cockpits[t.To]; c != nil && err == nil {
		c.told(said)
		c.by = s.Board.Staff(t.From)
		c.wrong, c.wrongAt, c.lapse, c.watched = "", time.Time{}, "", false // this may be the correction
		switch {
		case c.Request == pilot.NeedHigher && !strings.Contains(said, "C"):
		case c.Request == pilot.NeedTime && strings.ContainsAny(said, "HLR"):
			c.Request, c.Rushed = "", false // it gets its time
		case c.Request == pilot.NeedRide && strings.ContainsAny(said, "CD"):
			c.Request = ""
		case c.Request == pilot.NeedOnCourse || c.Request == pilot.NeedHigher || strings.ContainsAny(said, "HLR"):
			c.Request = ""
		}
		if what != "" && lapse == "" {
			s.metrics.Misheard++
			c.wrong, c.said, c.words, c.wrongAt = what, said, t.Text, s.Now().Add(4*time.Second)
			s.log("radio.readback_error", event.SourceSim, "", t.To, map[string]string{"what": what})
		} else if lapse != "" {
			c.lapse, c.lapseAt = lapse, s.Now().Add(12*time.Second)
		}
	}
	if err != nil {
		reply, d["error"] = "say again?", err.Error()
	}
	s.log("radar.command", event.SourceSim, t.From, t.To, d)
	if reply != "" {
		reply = s.spelled(t.To, reply)
		s.Channels[t.Channel].Add(radio.Transmission{Speaker: radio.PilotReadback, From: t.To, To: t.From, Text: reply,
			NotUntil: s.Now().Add(time.Second - s.ago)})
	}
}

// spelled writes the name of a flight in what the airborne simulation has its
// crew say like everywhere else.
func (s *Session) spelled(callsign, text string) string {
	x, ok := s.Air.Target(callsign)
	if !ok || x.Telephony == "" {
		return text
	}
	if i := strings.Index(strings.ToLower(text), strings.ToLower(x.Telephony)+" "); i >= 0 {
		return text[:i] + callsign2.Display(callsign2.Prefix(callsign), x.Telephony) + text[i+len(x.Telephony):]
	}
	return text
}

// told notes the altitude and the heading in a radar instruction, for the
// displays. A turn by degrees or to a fix has no heading of its own.
func (c *Cockpit) told(commands string) {
	for _, f := range strings.Fields(commands) {
		if n, err := strconv.Atoi(f[1:]); err == nil && (f[0] == 'C' || f[0] == 'D') {
			c.Told = n * 100
		} else if err == nil && strings.IndexByte("HLR", f[0]) >= 0 && n > 0 {
			c.ToldHeading = n
		} else if err != nil && strings.IndexByte("DHLR", f[0]) >= 0 {
			c.ToldHeading = 0
		}
	}
}

// followUp has crews do what they have read back, and notes readback errors
// that nobody corrected.
func (s *Session) followUp() {
	for _, f := range s.Flights() {
		if f.dueCl != nil && !s.Now().Before(f.dueAt) {
			due, cl := f.due, f.dueCl
			f.due, f.dueCl = nil, nil
			cl.Exec = order.Active
			for _, o := range due {
				if o.Kind == order.Taxi || o.Kind == order.TaxiPark {
					o = s.slipTaxi(f, o)
				}
				s.execute(f, o, cl)
			}
		}
		if f.wrong != nil && s.Now().Sub(f.wrongAt) > 25*time.Second {
			rule := "readback"
			if slices.ContainsFunc(f.wrong.Orders, func(o order.Order) bool { return o.Kind == order.HoldShort || len(o.HoldShort) > 0 }) {
				rule = "readback-hold-short"
			}
			s.find(policy.Finding{Rule: rule, Severity: policy.Minor,
				Text: "a wrong readback was not corrected: " + f.missed}, f.wrong.By, f.wrong.Position, f.Callsign, 0)
			f.wrong = nil
		}
	}
}

// view is what a flight's crew knows right now.
func (s *Session) view(f *Flight) pilot.View {
	v := pilot.View{Now: s.Now(), Position: s.kindOf(s.Board.Owners[f.Callsign]), Runway: f.Runway, Distance: f.Miles,
		Wants: f.wants, Ready: !s.Now().Before(f.Filed.Ready), Copies: !f.Filed.Clear.IsZero() && !s.Now().Before(f.Filed.Clear), Back: f.Back}
	if f.Phase == Final {
		v.Phase, v.Workload = "final", 0.7
		if w := s.Air.Weather(); w.Gust > 0 {
			l := s.Air.Limits(f.Type)
			v.Gusts = w.Gust >= l.Crosswind*7/10 && s.of(f.Callsign, "asks for the wind") < 0.4
		}
		return v
	}
	a := s.Surf.Get(f.Callsign)
	if a == nil {
		v.Phase, v.Workload = "airborne", 0.5
		return v
	}
	v.Phase = string(a.Phase)
	if n := len(a.Path); n > 0 && s.F.Node(a.Path[n-1]).Kind == facility.KindParking && a.Phase != ground.Pushed {
		v.Back = "" // it is on its way back already
	}
	v.Alone = a.Phase == ground.AtStand && s.alone(f)
	v.Approved = !f.Approved.IsZero()
	v.Onto = ""
	if !f.Slot.IsZero() {
		v.Slot = slotText(f.Slot)
	}
	if n := s.F.Node(f.GateBusy); n != nil {
		v.GateBusy, v.GateIn = strings.ToLower(n.Label), max(2, int(f.GateTill.Sub(s.Now()).Minutes()))
	}
	if a.Phase == ground.AtStand {
		v.Onto = ground.PushOnto(s.F, f.Stand)
	}
	v.Starting = a.Phase == ground.Pushed && s.Now().Sub(a.PhaseSince) < s.started(f)
	v.Workload = map[ground.Phase]float64{ground.AtStand: 0.2, ground.Taxiing: 0.4, ground.LinedUp: 0.6, ground.Rolling: 1,
		ground.Landing: 0.9}[a.Phase]
	if n := s.F.Node(f.Stand); n != nil {
		v.Parking = strings.ToLower(n.Label)
	}
	if f.Departure && a.Phase != ground.AtStand {
		v.Parking = ""
	}
	if a.Phase == ground.HoldShort && a.Blocked == "no_authorization" {
		v.AtHold = s.holdingFor(a)
		if _, ok := a.Grants[s.pair(v.AtHold)]; ok {
			v.AtHold = "" // just told to go; it has not moved yet
		}
	}
	if a.Speed == 0 {
		v.Stopped = s.Now().Sub(a.PhaseSince)
		if a.BlockedBy != "" {
			v.Stopped = s.Now().Sub(a.BlockedSince)
		}
	}
	if a.Blocked == "traffic" {
		v.Blocked = "traffic"
	}
	return v
}

// holdingFor returns the runway end or pair that an aircraft stopped at a
// hold line waits for: the end it departs from if it goes onto that runway to
// take off, and otherwise the end nearest to where it crosses.
func (s *Session) holdingFor(a *ground.Aircraft) string {
	if a.Leg+1 >= len(a.Path) {
		return ""
	}
	r := ground.Ahead(s.F, a.Path[a.Leg], a.Path[a.Leg+1])
	if r == nil {
		return ""
	}
	if s.ownHold(a) {
		return a.Runway
	}
	return s.activeEnd(r)
}

// Awaits returns what the tower has yet to tell an aircraft stopped at a hold
// line, and nothing if it stands elsewhere or has been told.
func (s *Session) Awaits(f *Flight) pilot.Need {
	a := s.Surf.Get(f.Callsign)
	if a == nil || a.Phase != ground.HoldShort {
		return pilot.NeedNothing
	}
	at := s.holdingFor(a)
	if _, ok := a.Grants[s.pair(at)]; ok || at == "" {
		return pilot.NeedNothing
	}
	if f.Departure && at == f.Runway {
		return pilot.NeedTakeoff
	}
	return pilot.NeedCrossing
}

// ownHold reports whether the next hold line on an aircraft's way protects
// the runway it departs from. At Richmond, taxiway U1 leads to runway 16
// across runway 2/20 with a single hold line for both.
func (s *Session) ownHold(a *ground.Aircraft) bool {
	own := s.pair(a.Runway)
	if own == "" {
		return false
	}
	if last := ground.RunwayAt(s.F, a.Path[len(a.Path)-1]); last == nil || last.ID != own {
		return false
	}
	started := false
	for i := a.Leg; i+1 < len(a.Path); i++ {
		e := s.F.EdgeBetween(a.Path[i], a.Path[i+1])
		if len(e.Protects) == 0 || !started && i == a.Leg && a.Along != 0 {
			if started {
				return false // clear of the first runway and not yet at its own
			}
			continue
		}
		if started && s.F.Node(a.Path[i]).Kind == facility.KindHold {
			return false // there is another place to wait
		}
		started = true
		if slices.Contains(e.Protects, own) {
			// It is not if another hold line follows, as when an aircraft
			// crosses the runway to get to its far end.
			return !slices.ContainsFunc(a.Path[i+2:], func(n string) bool {
				return s.F.Node(n).Kind == facility.KindHold
			})
		}
	}
	return false
}

// toCross lists the runways an aircraft at its own runway's hold line has to
// cross on the way and may not yet.
func (s *Session) toCross(a *ground.Aircraft) []string {
	var ends []string
	for _, id := range ground.Crossings(s.F, a.Path[a.Leg:]) {
		if a.Grants[id] == "" {
			r, _ := s.F.Runway(id)
			ends = append(ends, s.activeEnd(r))
		}
	}
	return ends
}

// activeEnd returns the end of a runway that is in use, by which it is named
// when somebody crosses it.
func (s *Session) activeEnd(r *facility.Runway) string {
	for _, fl := range s.F.Flows {
		if fl.ID == s.flow {
			for _, e := range slices.Concat(fl.Arrivals, fl.Departures) {
				if rw, _ := s.F.Runway(e); rw == r {
					return e
				}
			}
		}
	}
	return r.Ends[0].ID
}

// urgency is how long a crew can wait for a gap on the frequency.
func urgency(n pilot.Need) radio.Urgency {
	switch n {
	case pilot.NeedLanding, pilot.NeedWind:
		return radio.Pressing
	case pilot.NeedPriority, pilot.NeedFuel:
		return radio.Emergency
	}
	return radio.Patient
}

// given is what answers a request.
var given = map[pilot.Need]order.Kind{pilot.NeedClearance: order.ClearIFR, pilot.NeedPush: order.Push, pilot.NeedTaxi: order.Taxi,
	pilot.NeedParking: order.TaxiPark, pilot.NeedReturn: order.TaxiPark}

// listening is what a crew has heard on its frequency since it asked for
// something, or since it tuned in. What was blocked nobody understood.
func (s *Session) listening(f *Flight, pos string, n pilot.Need, since time.Time) pilot.Heard {
	now := s.Now()
	if since.Before(f.tuned) {
		since = f.tuned
	}
	if now.Sub(since) > 20*time.Minute {
		since = now.Add(-20 * time.Minute)
	}
	h := pilot.Heard{Quiet: now.Sub(f.tuned)}
	kind := given[n]
	asked := map[string]time.Time{} // when others asked for the same, first
	got := map[string]bool{}
	talked := 0.0
	const minute = time.Minute
	for i := len(s.Radio) - 1; i >= 0; i-- {
		t := &s.Radio[i]
		if t.End.Before(since.Add(-3*minute)) && now.Sub(t.End) > minute || t.End.Before(f.tuned) {
			break
		}
		if t.Channel != pos {
			continue
		}
		if now.Sub(t.End) < minute {
			talked += min(t.End.Sub(t.Start), minute-now.Sub(t.End)).Seconds()
		}
		h.Quiet = min(h.Quiet, now.Sub(t.End))
		if t.Blocked || t.From == f.Callsign || t.To == f.Callsign {
			continue
		}
		if t.Speaker == radio.Controller {
			h.Working = h.Working || now.Sub(t.End) < 45*time.Second
			if kind != "" && t.End.After(since) && slices.ContainsFunc(t.Orders, func(o order.Order) bool { return o.Kind == kind }) {
				got[t.To] = true
			}
		} else if t.Speaker == radio.PilotRequest && t.Ref == string(n) {
			asked[t.From] = t.End
		}
	}
	h.Load = min(1, talked/60)
	h.Served = len(got)
	for cs, at := range asked {
		if !got[cs] {
			h.Waiting++
		} else if at.After(since) {
			h.Passed++
		}
	}
	return h
}

// crews lets every crew decide whether to call.
func (s *Session) crews() {
	for _, f := range s.Flights() {
		pos := s.Board.Owners[f.Callsign]
		if pos == "" || s.Now().Before(f.LostTill) || f.dueCl != nil {
			continue
		}
		c := s.Channels[pos]
		s.tunesIn(f)
		v := s.view(f)
		v.Listen = func(n pilot.Need, since time.Time) pilot.Heard { return s.listening(f, pos, n, since) }
		q := f.Crew.Think(v, c.Waiting(f.Callsign))
		if q == nil {
			continue
		}
		name := pos
		if p := s.F.Position(pos); p != nil {
			name = p.RadioName
		}
		c.Add(radio.Transmission{Speaker: radio.PilotRequest, From: f.Callsign, To: pos, Text: name + ", " + f.said() + ", " + q.Text,
			Ref: string(q.Need), Urgency: urgency(q.Need), NotUntil: s.Now().Add(f.Crew.Delay(v.Workload, s.rng))})
	}
	for _, pc := range s.Air.Calls() {
		p := s.radarOf(pc.Callsign)
		if p != "" {
			s.Channels[p].Add(radio.Transmission{Speaker: radio.PilotRequest, From: pc.Callsign, To: p, Text: s.spelled(pc.Callsign, s.ownLetter(pc.Callsign, pc.Text)), NotUntil: s.Now()})
		}
	}
}
