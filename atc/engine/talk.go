package engine

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/pilot"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// This is the part of talking on the radio that clears nobody to do anything:
// putting a readback right, questions, other traffic, and small talk.

// answerTime is how long a crew that has asked what was wrong takes a bare value
// for the answer.
const answerTime = 45 * time.Second

// onlyAnswers tells the orders that a crew only answers. The rest of those that are
// Aside go through its readback like any other.
func onlyAnswers(k order.Kind) bool {
	switch k {
	case order.Say, order.Transponder, order.PilotDeviation, order.SayAgain, order.RadioCheck, order.Remark, order.Traffic, order.Report, order.Disregard, order.ReadBack, order.ReadbackIncorrect:
		return true
	}
	return false
}

// chats has a crew answer whatever in a transmission needs only an answer. It
// returns true if there was nothing else in it. What is left is in t, and what
// has been said so far in the text that is returned.
func (s *Session) chats(t *radio.Transmission) (said []string, done bool) {
	f := s.flights[t.To]
	x, inAir := s.Air.Target(t.To)
	mine := func(o order.Order) bool {
		return onlyAnswers(o.Kind) || f == nil && o.Aside() && (o.Kind == order.Information || o.Kind == order.ReadbackCorrect || o.Kind == order.Expedite || o.Kind == order.GiveWay || o.Kind == order.StandBy || o.Kind == order.Roger || o.Kind == order.Unable || o.Kind == order.Approve)
	}
	if !slices.ContainsFunc(t.Orders, mine) {
		return nil, false
	}
	var cl *order.Clearance
	if f != nil {
		cl = f.clearance(t.Ref)
	}
	rest := slices.ContainsFunc(t.Orders, func(o order.Order) bool { return !mine(o) })
	if t.Blocked || f == nil && !inAir || f != nil && s.Now().Before(f.LostTill) {
		if cl != nil && !rest {
			cl.Exec, cl.Readback, cl.Reason = order.Lost, order.ReadbackNone, "not heard"
		}
		return nil, !rest
	}
	name := t.To
	if inAir {
		name = CallName(x.Callsign, x.Telephony)
	}
	if f != nil {
		name = f.said()
	}
	var left []order.Order
	whole := false // what is said has the name in it already
	for _, o := range t.Orders {
		if !mine(o) {
			left = append(left, o)
			continue
		}
		text := ""
		switch o.Kind {
		case order.Say:
			text = s.answers(t.To, o)
			s.log("pilot.answered", event.SourceSim, "", t.To, map[string]string{"need": "question", "answer": text})
		case order.Transponder:
			said = append(said, s.sets(t.To, o)...)
		case order.PilotDeviation:
			text = s.notified(*t, o)
		case order.SayAgain:
			if last := s.lastSaid(t.To); last != "" && len(t.Orders) == 1 {
				text, whole = last, true
			} else {
				text = "go ahead"
			}
		case order.ReadBack, order.ReadbackIncorrect:
			if f == nil {
				text, whole = s.readsAgainInAir(t.To, name, o)
			} else {
				text, whole = s.readsAgain(f, o)
			}
			if len(t.Orders) > 1 {
				text, whole = strings.TrimSuffix(text, ", "+name), false
			}
		case order.ReadbackCorrect:
			s.confirmsAir(t)
		case order.RadioCheck:
			text = []string{"loud and clear", "read you loud and clear", "five by five", "got you loud and clear"}[s.stable(t.To, "hears")%4]
		case order.Remark:
			text = s.remarks(t.To, o.Text, x, inAir)
		case order.Traffic:
			text = s.sees(t.To, o.Traffic)
		case order.GiveWay:
			text = "will follow the traffic"
		case order.Expedite:
			text = "expediting"
		case order.StandBy:
			text = "standing by"
		case order.Unable, order.Approve:
			text = "roger"
		case order.Report:
			text = "wilco"
			if f != nil && strings.HasPrefix(o.Text, "ready") && f.Request != "" && f.Request != pilot.NeedLanding {
				text = "we're ready now"
			}
		case order.Disregard:
			text = "roger, disregard"
			if f != nil && f.dueCl != nil {
				f.dueCl.Exec, f.due, f.dueCl = order.Superseded, nil, nil
			}
			if f != nil {
				f.wrong = nil
			}
		case order.Information:
			switch {
			case o.Altimeter != "":
				text = o.Altimeter
			case o.Text != "":
				text = "we'll get " + order.Spell(o.Text)
			case o.Wind != "":
				text = "copy the wind"
			}
		}
		if text != "" {
			said = append(said, text)
		}
	}
	if len(left) > 0 {
		t.Orders = left
		return said, false
	}
	if cl != nil {
		cl.Exec, cl.Readback = order.Active, order.ReadbackOK
	}
	if len(said) == 0 {
		return nil, true // nothing to answer: "loud and clear"
	}
	text := strings.Join(said, ", ")
	if !whole {
		text += ", " + name
	}
	when := 2 * time.Second
	if f != nil {
		when = f.Crew.Reply(0.3, s.rng)
	}
	s.Channels[t.Channel].Add(radio.Transmission{Speaker: radio.PilotReadback, From: t.To, To: t.From, Text: text, NotUntil: s.Now().Add(when - s.ago)})
	return nil, true
}

// lastSaid is what a crew said last, or last asked for. Each begins with whom
// it was to, if it was a call.
func (s *Session) lastSaid(callsign string, who ...radio.Speaker) string {
	for i := len(s.Radio) - 1; i >= 0 && s.Now().Sub(s.Radio[i].End) < 10*time.Minute; i-- {
		if t := s.Radio[i]; t.From == callsign && (len(who) == 0 || slices.Contains(who, t.Speaker)) {
			return t.Text
		}
	}
	return ""
}

// lastClearance is the latest clearance that a crew took and that can still be talked
// about, or nil.
func (s *Session) lastClearance(f *Flight) *order.Clearance {
	if f.wrong != nil {
		return f.wrong
	}
	who := s.Board.Staff(s.Board.Owners[f.Callsign])
	for i := len(f.Clearances) - 1; i >= 0; i-- {
		c := f.Clearances[i]
		if s.Now().Sub(c.Issued) > 5*time.Minute {
			break
		}
		if c.By == who && c.Exec != order.Refused && c.Exec != order.Lost && c.Readback != order.ReadbackPending &&
			slices.ContainsFunc(c.Orders, func(o order.Order) bool { return !o.Aside() }) {
			return c
		}
	}
	return nil
}

// puts makes what a controller says about a readback into the clearance as it
// is to be: "readback incorrect, squawk four two three one" is the whole of it
// again with that code. After a crew has asked what was wrong, the value alone
// does as well.
func (s *Session) puts(f *Flight, orders []order.Order) []order.Order {
	fix, rest := orders[0], orders[1:]
	cl := s.lastClearance(f)
	switch fix.Kind {
	case order.ReadbackIncorrect, order.ReadBack:
		if fix.Text == "negative" && !fix.Items() && f.Request != "" && (cl == nil || f.CalledAt.After(cl.Issued)) {
			return append([]order.Order{{Kind: order.Unable}}, rest...) // it is the answer to what the crew asked for
		}
	default:
		if cl == nil || len(rest) > 0 || s.Now().Sub(f.asks) > answerTime {
			return orders
		}
		switch {
		case fix.Kind == order.Transponder && fix.Squawk != "" && fix.Text == "":
			fix = order.Order{Kind: order.ReadbackIncorrect, Squawk: fix.Squawk}
		case fix.Kind == order.HoldShort && fix.Runway != "":
			fix = order.Order{Kind: order.ReadbackIncorrect, HoldShort: []string{fix.Runway}}
		default:
			return orders
		}
	}
	if !fix.Items() {
		return orders
	}
	var now []order.Order
	if cl != nil {
		now = slices.Clone(cl.Orders)
		for i := range now {
			fix = now[i].Amend(fix)
		}
		now = slices.DeleteFunc(now, func(o order.Order) bool { return o.Aside() })
		can := s.feasibility(f)
		now = slices.DeleteFunc(now, func(o order.Order) bool { return can(o) != "" })
	}
	// What was no part of it is an instruction of its own.
	if fix.Squawk != "" {
		now = append(now, order.Order{Kind: order.Transponder, Squawk: fix.Squawk})
	}
	if fix.Frequency != "" {
		now = append(now, order.Order{Kind: order.Contact, Frequency: fix.Frequency})
	}
	for _, r := range fix.Cross {
		now = append(now, order.Order{Kind: order.Cross, Runway: r})
	}
	for _, r := range fix.HoldShort {
		now = append(now, order.Order{Kind: order.HoldShort, Runway: r})
	}
	if len(now) == 0 {
		return orders
	}
	now[0].Correction = orders[0].Kind == order.ReadbackIncorrect
	return append(now, rest...)
}

// readsAgain has a crew on the ground read its clearance back once more. A crew
// that left something out has it, and says it now. One that heard something
// else may have somebody on the flight deck who heard it right; otherwise it
// asks.
func (s *Session) readsAgain(f *Flight, o order.Order) (text string, whole bool) {
	name := f.said()
	cl := s.lastClearance(f)
	if o.Items() { // it was no part of the clearance, or cannot be changed any more
		o.Kind = order.ReadBack
		return "roger, " + strings.TrimPrefix(order.Written.Phrase(o), "verify, ") + ", " + name, true
	}
	if cl == nil {
		return "say again for " + name, true
	}
	full := func(os []order.Order) string { return f.Crew.Readback(name, os, s.rng) }
	if f.wrong == nil {
		// It was right. The crew says what it has.
		if o.Kind == order.ReadbackIncorrect {
			return "confirm " + strings.TrimSuffix(order.Written.Readback(name, cl.Orders), ", "+name) + "? " + name, true
		}
		if p := part(cl.Orders, o.Text); p != "" {
			return p + ", " + name, true
		}
		return full(cl.Orders), true
	}
	right := f.omitted || o.Kind == order.ReadbackIncorrect && s.of(f.Callsign+cl.ID, "other pilot") < 0.5
	if !right && o.Kind == order.ReadBack {
		f.wrongAt = s.Now() // it reads the same as before
		if p := part(f.read, o.Text); p != "" {
			return p + ", " + name, true
		}
		return full(f.read), true
	}
	if !right {
		// It has nothing better, and does nothing until it is told.
		if f.dueCl != nil {
			f.dueCl.Exec, f.due, f.dueCl = order.Superseded, nil, nil
		}
		f.asks, f.wrongAt = s.Now(), s.Now()
		what, _, _ := strings.Cut(f.missed, " ")
		if what == "taxiway" {
			what = "route"
		}
		return "say again the " + what + ", " + name, true
	}
	if !f.omitted { // it does what it was told after all
		can := s.feasibility(f)
		f.due = slices.DeleteFunc(slices.Clone(cl.Orders), func(o order.Order) bool { return o.Aside() || can(o) != "" })
		f.dueCl, f.dueAt = cl, s.Now().Add(8*time.Second)
		for _, o := range cl.Orders {
			if o.Kind == order.ClearIFR || o.Kind == order.ClearVFR {
				f.Crew.Squawk = o.Squawk
			}
		}
		if len(f.due) == 0 {
			f.due, f.dueCl = nil, nil
		}
	}
	cl.Readback, f.wrong = order.ReadbackOK, nil
	s.log("radio.readback_corrected", event.SourceSim, "", f.Callsign, map[string]string{"id": cl.ID, "what": f.missed})
	return pick(s, f.Callsign, "sorry, ", "correction, ", "my mistake, ") + full(cl.Orders), true
}

func pick(s *Session, callsign string, of ...string) string {
	return of[int(s.stable(callsign, "words")%uint32(len(of)))]
}

// part is one item of what was read back.
func part(orders []order.Order, what string) string {
	var out []string
	add := func(cond bool, text string) {
		if cond {
			out = append(out, text)
		}
	}
	for _, o := range orders {
		switch what {
		case "hold short":
			for _, r := range o.HoldShort {
				out = append(out, "hold short of runway "+r)
			}
			add(o.Kind == order.HoldShort, order.Written.Phrase(o))
		case "squawk":
			add(o.Squawk != "", "squawk "+o.Squawk)
		case "frequency":
			add(o.Frequency != "", o.Frequency)
		case "runway":
			add(o.Runway != "", "runway "+o.Runway)
		case "altitude":
			add(o.Altitude > 0, "maintain "+altitude(o.Altitude))
		case "route":
			add(len(o.Via) > 0, "via "+strings.Join(o.Via, ", "))
		case "heading":
			add(o.Heading > 0, fmt.Sprintf("heading %03d", o.Heading))
		}
	}
	return strings.Join(out, ", ")
}

// readsAgainInAir is the same for a crew that a radar controller talks to.
func (s *Session) readsAgainInAir(callsign, name string, o order.Order) (string, bool) {
	c := s.cockpits[callsign]
	if c != nil && c.wrong != "" {
		if o.Kind == order.ReadbackIncorrect {
			c.wrongAt = s.Now()
			what, _, _ := strings.Cut(c.wrong, " ")
			return "say again the " + what + ", " + name, true
		}
		c.wrongAt = s.Now()
	}
	last := s.lastSaid(callsign, radio.PilotReadback)
	if last == "" {
		return "say again for " + name, true
	}
	if o.Kind == order.ReadbackIncorrect {
		return "confirm " + strings.TrimSuffix(last, ", "+name) + "? " + name, true
	}
	return last, true
}

// confirmsAir notes that a radar controller called a wrong readback right.
func (s *Session) confirmsAir(t *radio.Transmission) {
	if c := s.cockpits[t.To]; c != nil && c.wrong != "" {
		s.find(policy.Finding{Rule: "readback", Severity: policy.Minor, Text: "a wrong readback was called correct: " + c.wrong}, s.Board.Staff(t.From), t.From, t.To, uint64(t.ID))
		c.wrong = ""
	}
}

// remarks is what a crew says to something that it only takes note of.
func (s *Session) remarks(callsign, text string, x Target, inAir bool) string {
	f := s.flights[callsign]
	switch {
	case strings.HasPrefix(text, "good morning"), strings.HasPrefix(text, "good afternoon"), strings.HasPrefix(text, "good evening"):
		return strings.Join(strings.Fields(text)[:2], " ")
	case text == "short approach":
		if f != nil && f.Phase == Final {
			return "unable, we're established on the final"
		}
		return "say again"
	case text == "stop altitude squawk":
		return "stopping altitude squawk"
	case text == "final approach speed":
		if inAir && x.Airborne {
			if _, err := s.Air.Radar(callsign, "SMIN"); err == nil {
				return "slowing to final approach speed"
			}
			return "we're at our final approach speed"
		}
		return "say again"
	case text == "thanks":
		return pick(s, callsign, "thank you", "you too", "thanks", "good day")
	case text == "loud and clear":
		return ""
	case strings.HasPrefix(text, "frequency change"):
		return "roger, good day"
	case text == "start approved":
		return "start approved"
	}
	return "roger"
}

// answers is what a crew says to a question, from what it knows of its flight.
func (s *Session) answers(callsign string, o order.Order) string {
	f, c := s.flights[callsign], s.cockpits[callsign]
	x, inAir := s.Air.Target(callsign)
	inAir = inAir && x.Airborne
	typ := x.Type
	if f != nil {
		typ = f.Type
	}
	switch o.Text {
	case "fuel":
		// What is left before the reserve, and the reserve of 45 minutes.
		left := 180 + int(s.stable(callsign, "fuel")%12)*5
		if c != nil && x.Dest == s.F.ID {
			left = max(10, int(c.Fuel)+45)
		}
		if left < 60 {
			return fmt.Sprintf("%d minutes of fuel", left)
		}
		return fmt.Sprintf("%d hour%s %d minutes of fuel", left/60, map[bool]string{true: "", false: "s"}[left/60 == 1], left/5*5%60)
	case "souls":
		return fmt.Sprintf("%d souls on board", souls(typ, s.stable(callsign, "souls")))
	case "intentions":
		if c != nil && c.Deck.Intention != "" {
			plan := c.Deck.Intention
			if f != nil && len(f.Filed.DestNames) > 0 {
				plan = strings.ReplaceAll(plan, f.Dest, f.Filed.DestNames[0])
			}
			return "we intend to " + plan
		} else if f != nil && f.Request != "" && f.Request != pilot.NeedReturn {
			return "we're waiting for our " + strings.ReplaceAll(string(f.Request), "_", " ")
		}
		return "we'd like to continue as filed"
	case "conditions":
		w := s.Air.Weather()
		if c != nil && c.Weather != "" {
			return "in the clear, buildups " + c.Weather
		} else if inAir && w.CeilingFt > 0 && x.Altitude > float64(w.CeilingFt)+s.F.ElevationFt && x.Altitude < float64(w.CeilingFt)+4000 {
			return "in the clouds"
		}
		return "in the clear"
	case "atis":
		if f != nil && f.Crew.ATIS != "" && f.Crew.ATIS != "none" {
			f.Crew.SaidATIS = f.Crew.ATIS
			return "we have information " + f.Crew.ATIS
		}
		return "we don't have the ATIS yet"
	case "gate":
		if f != nil && f.Stand != "" {
			if n := s.F.Node(f.Stand); n != nil && n.Label != "" {
				return standName(n.Label)
			}
			return "we park at " + f.Stand
		}
		return "we don't have a gate yet"
	case "position":
		return s.whereabouts(f, x, inAir)
	case "copy":
		return "ready to copy"
	case "ready":
		if f != nil && f.Departure && s.Now().Before(f.Filed.Ready) && s.Surf.Get(callsign) != nil && s.Surf.Get(callsign).Phase == ground.AtStand {
			return fmt.Sprintf("we need another %d minutes", 1+int(f.Filed.Ready.Sub(s.Now()).Minutes()))
		}
		return "affirmative, we're ready"
	case "able":
		return s.able(f, typ, o)
	case "ride":
		switch {
		case !inAir:
			return "we're still on the ground"
		case s.rough(x):
			return "light chop here at " + feetSaid(x.Altitude)
		}
		return "smooth ride at " + feetSaid(x.Altitude)
	case "deviation":
		if c != nil && c.Weather != "" {
			return "affirmative, buildups " + c.Weather
		}
		return "negative, we're good on this route"
	case "destination":
		if f != nil && len(f.Filed.DestNames) > 0 {
			return f.Filed.DestNames[0]
		} else if f != nil && f.Dest != "" {
			return f.Dest
		}
		return x.Dest
	case "type":
		if strings.ContainsAny(typ[:min(1, len(typ))], "AEFHLMNRSX8") {
			return "we're an " + typ
		}
		return "we're a " + typ
	case "field":
		w := s.Air.Weather()
		switch {
		case !inAir:
			return "affirmative, runway in sight"
		case w.CeilingFt > 0 && x.Altitude > float64(w.CeilingFt)+s.F.ElevationFt, w.Visibility > 0 && f != nil && f.Phase == Final && f.Miles > w.Visibility:
			return "negative, not yet"
		case f != nil && f.Phase == Final:
			return "affirmative, runway in sight"
		}
		return "negative, not yet"
	case "callsign":
		return "this is"
	case "heading":
		return fmt.Sprintf("heading %03d", (int(math.Round(x.Heading))+359)%360+1)
	case "speed":
		if c != nil && c.Deck.Speed > 0 {
			return fmt.Sprintf("%d knots", c.Deck.Speed)
		}
		return fmt.Sprintf("%d knots", int(x.Speed/10)*10)
	case "trouble":
		if c != nil && c.Trouble != "" {
			return "affirmative, " + c.Trouble
		} else if c != nil && c.Declared != "" {
			return "affirmative, we're low on fuel"
		}
		return "negative, everything is fine"
	case "reason":
		if f != nil && f.GoArounds > 0 && f.around != "" && f.around != "instructed" {
			return f.around
		} else if f != nil && f.GoArounds > 0 {
			return "you told us to go around"
		} else if text := "we haven't gone around"; f != nil {
			return text
		}
		return "say again the question"
	case "request":
		if c != nil && c.Request != "" || f != nil && f.Request != "" {
			if last := s.lastSaid(callsign, radio.PilotRequest); last != "" {
				p := strings.SplitN(last, ", ", 3)
				return p[len(p)-1]
			}
		}
		return "no request"
	case "check altitude":
		return "checking altitude, " + feetSaid(x.Altitude)
	}
	return "say again the question"
}

// standName is what a crew calls its stand.
func standName(label string) string {
	if label == "" || label[0] >= '0' && label[0] <= '9' || len(label) < 4 {
		return "gate " + label
	}
	return label
}

// whereabouts is where a crew says it is.
func (s *Session) whereabouts(f *Flight, x Target, inAir bool) string {
	if f != nil {
		if a := s.Surf.Get(f.Callsign); a != nil {
			label := func(n string) string {
				if x := s.F.Node(n); x != nil && x.Label != "" {
					return standName(x.Label)
				}
				return "the ramp"
			}
			way := ""
			if a.Leg+1 < len(a.Path) {
				if e := s.F.EdgeBetween(a.Path[a.Leg], a.Path[a.Leg+1]); e != nil && e.Name != "" {
					way = e.Name
				}
			}
			switch a.Phase {
			case ground.AtStand:
				return "at " + label(a.Stand)
			case ground.Pushing, ground.Pushed:
				return "on the ramp, pushed back from " + label(cmpOr(f.Stand, a.Node()))
			case ground.LinedUp:
				return "lined up on runway " + f.Runway
			case ground.Rolling, ground.Landing:
				return "on runway " + f.Runway
			case ground.OffRunway:
				return "clear of runway " + f.Runway
			case ground.HoldShort:
				if r := s.holdingFor(a); r != "" {
					return "holding short of runway " + r
				}
			}
			if way != "" {
				return "on taxiway " + way
			}
			return "on the ramp"
		}
		if f.Phase == Final && f.Miles > 0 {
			return fmt.Sprintf("%d mile final runway %s", max(1, int(f.Miles+0.5)), f.Runway)
		}
	}
	if !inAir {
		return "on the ground"
	}
	p := s.F.Project(x.Lat, x.Lon)
	miles := math.Hypot(p.X, p.Y) / feetPerMile
	if miles < 1.5 {
		return "over the field at " + feetSaid(x.Altitude)
	}
	return fmt.Sprintf("%d miles %s of the field, %s", int(miles+0.5), ground.Compass(math.Atan2(p.X, p.Y)*180/math.Pi), feetSaid(x.Altitude))
}

// able says whether a crew can take what it is offered.
func (s *Session) able(f *Flight, typ string, o order.Order) string {
	rw := o.Runway
	if rw == "" && f != nil {
		rw = f.Runway
	}
	if o.Runway != "" {
		if why := s.windOut(typ, o.Runway); why != "" {
			return "unable, " + why
		}
	}
	if o.At != "" {
		if _, err := s.Surf.DepartureNode(rw, o.At); err != nil {
			return "unable, we can't find that intersection"
		}
		return "affirmative, we can take " + o.At
	}
	if o.Runway != "" {
		return "affirmative, we can take runway " + o.Runway
	}
	return "affirmative"
}

// sees is what a crew says when it is told of traffic.
func (s *Session) sees(callsign, traffic string) string {
	if s.of(callsign+traffic+s.Now().Format("1504"), "sees") < 0.7 {
		return "traffic in sight"
	}
	return "looking for the traffic"
}

// kinds of aircraft as controllers call them, and how their types begin.
type shape struct {
	names []string
	types []string
}

var shapes = []shape{
	{[]string{"regional jet", "rj", "r j", "crj", "c r j", "regional"}, []string{"CRJ", "E1", "E7", "E4", "E2", "E3"}},
	{[]string{"embraer", "ejet", "e jet", "erj"}, []string{"E1", "E7", "E4", "E2", "E3"}},
	{[]string{"737", "73", "boeing 737", "guppy", "max"}, []string{"B73", "B38", "B39", "B37", "B3"}},
	{[]string{"757"}, []string{"B75"}}, {[]string{"767"}, []string{"B76"}}, {[]string{"777", "triple seven"}, []string{"B77"}}, {[]string{"787", "dreamliner"}, []string{"B78"}}, {[]string{"717"}, []string{"B712"}},
	{[]string{"boeing"}, []string{"B7", "B3"}},
	{[]string{"airbus", "320", "a 320", "319", "321", "bus"}, []string{"A3", "A2", "BCS"}}, {[]string{"220", "a 220"}, []string{"BCS"}},
	{[]string{"dash 8", "dash", "turboprop"}, []string{"DH8", "AT4", "AT7", "BE20", "PC12", "SF34"}},
	{[]string{"citation"}, []string{"C5", "C25", "C6", "C7"}}, {[]string{"cessna", "skyhawk"}, []string{"C15", "C17", "C18", "C20", "C21"}},
	{[]string{"gulfstream"}, []string{"GL", "G2", "G1"}}, {[]string{"learjet", "lear"}, []string{"LJ"}}, {[]string{"king air", "beech"}, []string{"BE"}},
	{[]string{"cirrus"}, []string{"SR2", "SF50"}}, {[]string{"piper", "cherokee", "archer"}, []string{"P28", "PA"}}, {[]string{"falcon"}, []string{"FA"}}, {[]string{"challenger"}, []string{"CL"}},
	{[]string{"md 80", "mad dog", "md"}, []string{"MD"}},
}

// pointsOut has a controller that is not a person describe an aircraft to a
// crew, and notes which one it means.
func (s *Session) pointsOut(to, callsign string) string {
	o, a := s.flights[callsign], s.Surf.Get(callsign)
	if o == nil || a == nil {
		return "traffic"
	}
	kind := "aircraft"
	if i := slices.IndexFunc(shapes, func(k shape) bool {
		return slices.ContainsFunc(k.types, func(p string) bool { return strings.HasPrefix(a.Type, p) })
	}); i >= 0 {
		kind = shapes[i].names[0]
	}
	if s.meant == nil {
		s.meant = map[string]string{}
	}
	s.meant[to] = callsign
	where := " crossing left to right"
	if me := s.Surf.Get(to); me != nil {
		switch side := math.Mod(me.P.Bearing(a.P)-me.Heading+540, 360) - 180; {
		case math.Abs(side) < 45:
			where = " ahead"
		case side > 0:
			where = " on your right"
		default:
			where = " on your left"
		}
	}
	if a.Phase == ground.Pushing || a.Phase == ground.Pushed {
		where = " pushing back" + where
	}
	return strings.TrimSpace(o.Telephony + " " + kind + where)
}

// trafficNamed finds the aircraft on the field that a crew is told about in
// words such as "the Delta 737 on your right", or nil if it sees none that
// could be meant.
func (s *Session) trafficNamed(f *Flight, words string) *ground.Aircraft {
	me := s.Surf.Get(f.Callsign)
	if me == nil {
		return nil
	}
	t := " " + strings.ToLower(words) + " "
	has := func(w string) bool { return strings.Contains(t, " "+w+" ") }
	if a := s.Surf.Get(s.meant[f.Callsign]); a != nil && a.Phase != ground.AtStand && a.P.Dist(me.P) < 6000 {
		return a
	}
	any := has("traffic") || has("aircraft") || has("him") || has("them") || has("jet") || has("airplane") || has("plane") || has("company") || has("one") || has("that") || has("heavy")
	var best *ground.Aircraft
	most := 0.0
	for _, a := range s.Surf.All() {
		d := a.P.Dist(me.P)
		if a == me || a.Phase == ground.AtStand || a.Phase == ground.Rolling || d > 6000 {
			continue
		}
		o := s.flights[a.Callsign]
		if o == nil {
			continue
		}
		score, named, wrong := 0.0, false, false
		if tel := strings.ToLower(o.Telephony); tel != "" && (has(tel) || has(tel+"s")) || strings.Contains(t, strings.ToLower(o.said())) {
			score, named = score+4, true
		} else {
			for _, x := range s.Flights() { // another airline was named
				if tel := strings.ToLower(x.Telephony); tel != "" && has(tel) {
					wrong = true
				}
			}
		}
		for _, k := range shapes {
			if !slices.ContainsFunc(k.names, has) {
				continue
			}
			if slices.ContainsFunc(k.types, func(p string) bool { return strings.HasPrefix(a.Type, p) }) {
				score, named = score+3, true
			} else {
				wrong = true
			}
			break
		}
		if wrong && score < 4 || !named && !any {
			continue
		}
		if has("company") && o.Telephony == f.Telephony {
			score += 3
		}
		side := math.Mod(me.P.Bearing(a.P)-me.Heading+540, 360) - 180
		if (has("right") && side > 15 && side < 165) || (has("left") && side < -15 && side > -165) ||
			((has("ahead") || has("front")) && math.Abs(side) < 60) || (has("behind") && math.Abs(side) > 120) {
			score += 2
		}
		if a.Speed > 0 {
			score++
		}
		if score -= d / 3000; best == nil || score > most {
			best, most = a, score
		}
	}
	return best
}

// goesBehind has a crew give way to somebody, or follow them.
func (s *Session) goesBehind(f *Flight, o order.Order) error {
	if s.Surf.Get(f.Callsign) == nil {
		return nil // in the air, it only keeps it in sight
	}
	a := s.trafficNamed(f, o.Traffic)
	if a == nil {
		return nil
	}
	s.log("ground.gives_way", event.SourceSim, "", f.Callsign, map[string]string{"to": a.Callsign, "how": o.Text})
	if err := s.Surf.GiveWay(f.Callsign, a.Callsign); err != nil && err != ground.ErrWrongPhase {
		return err
	}
	return nil
}

// broadcast transmits to everybody who listens, or to whoever just called and
// was not made out. Nobody answers the first; the others call again.
func (s *Session) broadcast(who, text string, r radio.Result) *order.Clearance {
	works := s.Board.Works(who)
	if len(works) == 0 {
		return nil
	}
	pos, most := works[0], -1
	for _, p := range works {
		n := 0
		for _, o := range s.Board.Owners {
			if o == p {
				n++
			}
		}
		if s.Channels[p] != nil && n > most {
			pos, most = p, n
		}
	}
	cl := &order.Clearance{ID: fmt.Sprintf("K%05d", s.nextID), Position: pos, By: who, Issued: s.Now(), Orders: r.Orders, Exec: order.Issued, Readback: order.ReadbackNone, Text: text}
	s.nextID++
	ev := s.log("radio.broadcast", s.sourceOf(who), who, "", map[string]string{"position": pos, "text": text})
	s.transmits(who, pos, radio.Transmission{ID: int(ev.Seq), Speaker: radio.Controller, From: pos, Text: text, Orders: r.Orders, Ref: cl.ID})
	for _, o := range r.Orders {
		if o.Kind == order.SayAgain {
			s.whoCalled(works)
			continue
		}
		for _, f := range s.Flights() {
			if !slices.Contains(works, s.Board.Owners[f.Callsign]) {
				continue
			}
			switch o.Kind {
			case order.Information:
				s.instructed(f, o)
			case order.StandBy:
				f.Crew.HoldUntil = s.Now().Add(time.Minute)
			case order.HoldPosition:
				_ = s.do(f, o)
			}
		}
	}
	return cl
}

// whoCalled has the crew that called last, or was talked over, call again.
func (s *Session) whoCalled(works []string) {
	for i := len(s.Radio) - 1; i >= 0 && s.Now().Sub(s.Radio[i].End) < 90*time.Second; i-- {
		t := s.Radio[i]
		if t.Speaker != radio.PilotRequest || !slices.Contains(works, t.Channel) {
			continue
		}
		t.Blocked, t.NotUntil = false, s.Now().Add(2*time.Second)
		if c := s.Channels[t.Channel]; c != nil && !c.Waiting(t.From) {
			c.Add(t)
		}
		return
	}
}

// OnPhone is what somebody who was called makes of an answer: approved,
// denied or noted, or "" if the call goes on.
func OnPhone(text string) string {
	said := " " + strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return (r < 'a' || r > 'z') && r != '\'' }), " ") + " "
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(said, " "+w+" ") })
	}
	switch {
	case has("unable", "denied", "disapproved", "not approved", "negative", "can't", "cannot", "not now", "hold for release", "no"):
		return "denied"
	case has("stand by", "standby", "wait"):
		return ""
	case has("approved", "approve", "affirmative", "affirm", "released", "go ahead", "that's fine", "fine with me", "yes", "okay", "ok", "sure", "you can", "cross at your discretion", "radar contact", "traffic observed"):
		return "approved"
	case has("roger", "noted", "copy", "copied", "wilco", "thanks", "thank you", "got it"):
		return "noted"
	}
	return ""
}
