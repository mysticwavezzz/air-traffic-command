package engine

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// Planner is an airspace that knows aircraft types and fixes. Without one,
// flight plans are checked for less.
type Planner interface {
	// TypeFacts gives a type's class (jet, turboprop or other) and ceiling.
	TypeFacts(typ string) (class string, ceiling int)
	// Course is the magnetic course to an airport, 0 if it is not known.
	Course(dest string) int
	KnownFix(fix string) bool
}

// Amendment is one change to a flight plan, and where it came from.
type Amendment struct {
	At time.Time `json:"at"`
	By string    `json:"by"` // a person, or whoever filed or sent it
	fpl.Change
	Why string `json:"why,omitempty"`
}

// Plans that can be wrong when they are filed, for training. Each says what
// is done to the plan of the next departure that it can be done to; the vfr
// ones bring an aircraft of their own.
const (
	PlanOldSID    = "old_sid"      // a revision that is no longer in force
	PlanWrongSID  = "wrong_sid"    // one that leads elsewhere
	PlanNoSID     = "no_sid"       //
	PlanDirection = "direction"    // an altitude for the other direction
	PlanNoRNAV    = "no_rnav"      // an aircraft that cannot fly the procedure
	PlanBadFix    = "bad_fix"      // a fix that does not exist
	PlanInitial   = "initial"      // the wrong initial altitude
	PlanCeiling   = "ceiling"      // higher than the type goes
	PlanNoCode    = "no_code"      // no beacon code
	PlanReroute   = "reroute"      // is changed by the center after it was cleared
	PlanFollow    = "vfr_follow"   // asks for flight following
	PlanPattern   = "vfr_pattern"  // stays in the pattern
	PlanClean     = "clean"        // nothing is wrong with it
	PlanPDC       = "pdc_question" // asks about its digital clearance by voice
)

// PlanCases lists them.
var PlanCases = []string{PlanClean, PlanOldSID, PlanWrongSID, PlanNoSID, PlanDirection, PlanNoRNAV, PlanBadFix, PlanInitial, PlanCeiling, PlanNoCode, PlanReroute, PlanPDC, PlanFollow, PlanPattern}

// Assistance other than from the player.
const (
	filedBy = "the operator"
	sentBy  = "Washington Center"
)

// Plan is a flight's plan as it stands.
func (s *Session) Plan(f *Flight) fpl.Plan {
	d := f.Filed
	p := fpl.Plan{Callsign: f.Callsign, Rules: "IFR", Type: f.Type, Equip: d.Equip, From: f.Origin, To: f.Dest, Cruise: d.Cruise, Initial: d.Altitude, SID: d.Procedure,
		Squawk: d.Squawk, Remarks: d.Remarks, Pattern: d.Pattern, Route: after(d.Route, d.Procedure)}
	if d.Rules != "" {
		p.Rules = d.Rules
	}
	if p.Equip == "" {
		p.Equip = "L"
	}
	return p
}

// after leaves the departure procedure out of a route.
func after(route, sid string) string {
	w := strings.Fields(route)
	for len(w) > 0 && (w[0] == sid || fpl.Element(w[0]) == "procedure" && len(w) > 1 && strings.TrimRight(w[0], "0123456789") == strings.TrimRight(sid, "0123456789")) {
		w = w[1:]
	}
	return strings.Join(w, " ")
}

func (s *Session) setPlan(f *Flight, p fpl.Plan) {
	d := &f.Filed
	d.Rules, d.Equip, d.Cruise, d.Altitude, d.Procedure, d.Squawk, d.Remarks, d.Pattern = p.Rules, p.Equip, p.Cruise, p.Initial, p.SID, p.Squawk, p.Remarks, p.Pattern
	d.Route = strings.TrimSpace(p.SID + " " + p.Route)
	if d.Rules == "IFR" {
		d.Rules = ""
	}
	f.Type, f.Dest = p.Type, p.To
}

// PlanFacts is what a controller can look up about a flight.
func (s *Session) PlanFacts(f *Flight) fpl.Facts {
	x := fpl.Facts{Local: s.F.Local()}
	if p, ok := s.Air.(Planner); ok {
		x.Class, x.Ceiling = p.TypeFacts(f.Type)
		x.Course = p.Course(f.Dest)
		// The fixes of the route as it came are the airborne simulation's, and
		// some of them are not in its list of the published ones.
		own := strings.Fields(f.Filed.Route)
		if f.right != nil {
			own = strings.Fields(f.right.Route)
		} else if len(f.Amended) > 0 {
			own = nil
		}
		x.Known = func(fix string) bool { return p.KnownFix(fix) || slices.Contains(own, fix) }
	}
	for _, o := range s.Flights() {
		if o != f && o.Filed.Squawk != "" {
			x.Codes = append(x.Codes, o.Filed.Squawk)
		}
	}
	return x
}

// PlanIssues lists what is wrong with a flight's plan. It is not for the
// screen of somebody who is being tested.
func (s *Session) PlanIssues(f *Flight) []fpl.Issue {
	if s.F.Local() == nil {
		return nil
	}
	return fpl.Check(s.Plan(f), s.PlanFacts(f))
}

// DepartureFrequencies are those that a flight may be given.
func (s *Session) DepartureFrequencies(f *Flight) []string {
	var fs []string
	if p := s.F.PositionOf("approach"); p != nil {
		fs = append(fs, p.Frequency)
	}
	if l := s.F.Local(); l != nil {
		fs = append(fs, l.Frequencies["combined"], l.Frequencies[fpl.Side(s.Plan(f), s.PlanFacts(f))])
	}
	return fs
}

// files puts what is wrong into a plan that was just filed, if the shift has
// anything of the kind.
func (s *Session) files(f *Flight) {
	if s.F.Local() != nil && f.Filed.Rules != "VFR" {
		// The simulation has everybody but small aircraft start at the altitude
		// of a jet.
		if x := s.PlanFacts(f); x.Class != "" && s.F.Local().Initial[x.Class] > 0 && f.Filed.Altitude > s.F.Local().Initial[x.Class] {
			p := s.Plan(f)
			p.Initial = s.F.Local().Initial[x.Class]
			s.setPlan(f, p)
		}
	}
	if len(s.Cfg.Plans) == 0 || s.F.Local() == nil || s.filed >= len(s.Cfg.Plans) || f.Filed.Rules == "VFR" {
		return
	}
	kind := s.Cfg.Plans[s.filed]
	if strings.HasPrefix(kind, "vfr") {
		return // it comes by itself
	}
	right := s.Plan(f)
	p, ok := s.spoil(f, right, kind)
	if !ok {
		return // the next one, then
	}
	s.filed++
	f.Case, f.right = kind, &right
	s.setPlan(f, p)
}

func (s *Session) spoil(f *Flight, p fpl.Plan, kind string) (fpl.Plan, bool) {
	l, x := s.F.Local(), s.PlanFacts(f)
	if len(fpl.Check(p, x)) > 0 {
		return p, false // it has something wrong already
	}
	sid := l.SID(p.SID)
	switch kind {
	case PlanOldSID:
		n := len(p.SID) - 1
		if sid == nil || p.SID[n] < '2' {
			return p, false
		}
		p.SID = p.SID[:n] + string(p.SID[n]-1)
	case PlanWrongSID:
		for i := range l.SIDs {
			o := l.SIDs[(i+int(s.stable(f.Callsign, "sid")))%len(l.SIDs)]
			if o.RNAV && o.Fits(x.Class) && !slices.Contains(o.Exits, p.First()) && (sid == nil || o.Side != sid.Side) {
				p.SID = o.ID
				return p, true
			}
		}
		return p, false
	case PlanNoSID:
		p.SID = ""
	case PlanDirection:
		if p.Cruise < 20000 || p.Cruise > 39000 || x.Course < 15 || x.Course > 345 || x.Course > 165 && x.Course < 195 {
			return p, false
		}
		p.Cruise -= 1000
	case PlanNoRNAV:
		if sid == nil || !sid.RNAV || len(fpl.Fitting(fpl.Plan{Route: p.Route, Equip: "W"}, x)) == 0 {
			return p, false
		}
		p.Equip = "W"
	case PlanBadFix:
		w := strings.Fields(p.Route)
		if len(w) < 3 || fpl.Element(w[1]) == "airway" {
			return p, false
		}
		w = slices.Insert(w, 1, []string{"QXJZQ", "ZQKXV", "XQZJK"}[s.stable(f.Callsign, "fix")%3])
		p.Route = strings.Join(w, " ")
	case PlanInitial:
		p.Initial += 4000
	case PlanCeiling:
		if x.Ceiling == 0 || x.Ceiling >= 45000 {
			return p, false
		}
		p.Cruise = x.Ceiling/2000*2000 + 2000
		for !fpl.Direction(p.Cruise, x.Course, false) || p.Cruise <= x.Ceiling {
			p.Cruise += 1000
		}
	case PlanNoCode:
		p.Squawk = ""
	}
	if kind == PlanClean || kind == PlanReroute || kind == PlanPDC {
		return p, true
	}
	return p, len(fpl.Check(p, x)) > 0
}

// Code finds a beacon code that nobody has.
func (s *Session) Code() string {
	used := map[string]bool{}
	for _, f := range s.Flights() {
		used[f.Filed.Squawk] = true
	}
	for n := 0; ; n++ {
		c := fmt.Sprintf("%04o", 02101+(int(s.stable("code", s.F.ID))+n*7)%01500)
		if !used[c] && c[2:] != "00" {
			return c
		}
	}
}

// amends changes one field of a flight plan. Whoever has the flight before it
// taxis can; a change after the clearance has to be told to the crew.
func (s *Session) amends(in Input) error {
	f := s.flights[in.Callsign]
	if f == nil || !f.Departure {
		return fmt.Errorf("there is no flight plan of %s to amend here", in.Callsign)
	}
	if err := s.Board.MayIssue(in.Who, f.Callsign); err != nil {
		return err
	}
	if k := s.kindOf(s.Board.Owners[f.Callsign]); k != "delivery" && k != "ground" {
		return fmt.Errorf("%s is no longer with clearance delivery or ground", f.Callsign)
	}
	was := s.Plan(f)
	if in.To == "sq" && strings.EqualFold(in.Text, "auto") {
		in.Text = s.Code()
	}
	p, err := was.Set(in.To, in.Text)
	if err != nil {
		return err
	}
	if in.To == "sq" && slices.Contains(s.PlanFacts(f).Codes, p.Squawk) {
		return fmt.Errorf("another flight has code %s", p.Squawk)
	}
	if fpl.Element(p.SID) != "procedure" && p.SID != "" {
		return fmt.Errorf("%q is not a departure procedure", p.SID)
	}
	s.amend(f, p, in.Who, in.Outcome)
	return nil
}

func (s *Session) amend(f *Flight, p fpl.Plan, by, why string) {
	for _, c := range fpl.Diff(s.Plan(f), p) {
		f.Amended = append(f.Amended, Amendment{At: s.Now(), By: by, Change: c, Why: why})
		s.log("plan.amended", s.sourceOf(by), by, f.Callsign, map[string]string{"field": c.Field, "from": c.From, "to": c.To, "why": why, "case": f.Case})
	}
	s.setPlan(f, p)
}

// Stale says what has changed in a plan since the crew got its clearance.
func (s *Session) Stale(f *Flight) []fpl.Change {
	if f.Given == nil {
		return nil
	}
	return slices.DeleteFunc(fpl.Diff(*f.Given, s.Plan(f)), func(c fpl.Change) bool {
		return !slices.Contains([]string{"sid", "route", "initial", "sq", "cruise", "to"}, c.Field)
	})
}

// delivered notes what a crew was cleared to, and how good it was.
func (s *Session) delivered(f *Flight, who, pos, way, text string, p fpl.Plan, cause uint64) {
	if s.F.Local() == nil {
		return
	}
	var codes []string
	for _, i := range fpl.Check(p, s.PlanFacts(f)) {
		codes = append(codes, i.Code)
		s.find(policy.Finding{Rule: i.Rule, Severity: policy.Minor, Text: "cleared with a flight plan that is wrong: " + i.Text}, who, pos, f.Callsign, cause)
	}
	expect := way == "pdc" || strings.Contains(strings.ToLower(text), "expect")
	s.log("plan.delivered", s.sourceOf(who), who, f.Callsign, map[string]string{"way": way, "case": f.Case, "issues": strings.Join(codes, ","),
		"amended": fmt.Sprint(len(f.Amended)), "again": fmt.Sprint(f.Given != nil), "expect": fmt.Sprint(expect), "rules": p.Rules, "side": fpl.Side(p, s.PlanFacts(f))}, cause)
	f.Given, f.way = &p, way
	if f.Case == PlanReroute && !f.rerouted {
		f.rerouteAt = s.Now().Add(50 * time.Second)
	}
}

// voiced is the plan with what was said in a clearance.
func (s *Session) voiced(f *Flight, o order.Order) fpl.Plan {
	p := s.Plan(f)
	if o.Procedure != "" {
		p.SID = o.Procedure
	}
	if o.Altitude > 0 {
		p.Initial = o.Altitude
	}
	if o.Squawk != "" {
		p.Squawk = o.Squawk
	}
	return p
}

// digital sends a clearance to the crew as text.
func (s *Session) digital(in Input) error {
	f := s.flights[in.Callsign]
	l := s.F.Local()
	switch {
	case l == nil || !l.PDC:
		return fmt.Errorf("%s sends no digital clearances", s.F.Name)
	case f == nil || !f.Departure:
		return fmt.Errorf("%s is not a departure", in.Callsign)
	case f.Filed.Rules == "VFR":
		return fmt.Errorf("digital clearances are for IFR flights")
	case f.Telephony == "":
		return fmt.Errorf("%s has no data link; clear it by voice", in.Callsign)
	}
	if err := s.Board.MayIssue(in.Who, f.Callsign); err != nil {
		return err
	}
	pos := s.Board.Owners[f.Callsign]
	if !s.inScope(s.kindOf(pos), order.ClearIFR) {
		return fmt.Errorf("a clearance is not for %s to give", pos)
	}
	if a := s.Surf.Get(f.Callsign); a == nil || a.Phase != ground.AtStand {
		return fmt.Errorf("%s has left its stand; clear it by voice", f.Callsign)
	}
	if f.Crew.Cleared && len(s.Stale(f)) == 0 {
		return fmt.Errorf("%s has its clearance", f.Callsign)
	}
	if f.Given != nil {
		// Two texts that differ are how crews come to fly the wrong one.
		return fmt.Errorf("%s has a clearance already; a change is given by voice", f.Callsign)
	}
	if f.Filed.Squawk == "" {
		return fmt.Errorf("it needs a beacon code first")
	}
	p := s.Plan(f)
	ev := s.log("clearance.digital", s.sourceOf(in.Who), in.Who, f.Callsign, map[string]string{"position": pos, "sid": p.SID, "altitude": itoa(p.Initial), "squawk": p.Squawk,
		"frequency": s.DepartureFrequencies(f)[0], "text": s.PDCText(f)})
	s.delivered(f, in.Who, pos, "pdc", "", p, ev.Seq)
	f.pdcAt = s.Now().Add(time.Duration(15+40*s.of(f.Callsign, "reads its clearance")) * time.Second)
	f.Crew.HoldUntil = f.pdcAt.Add(5 * time.Second)
	s.Channels[pos].Drop(f.Callsign)
	return nil
}

// PDCText is the message a crew gets.
func (s *Session) PDCText(f *Flight) string {
	p := s.Plan(f)
	fs := s.DepartureFrequencies(f)
	l := s.F.Local()
	exp := 10
	if l != nil {
		exp = l.Expect
	}
	sid := p.SID
	if sid == "" {
		sid = "RADAR VECTORS"
	}
	return fmt.Sprintf("%s %s/%s DEP %s\n%s %s\nCLIMB AND MAINTAIN %d\nEXPECT %d %d MIN AFTER DEPARTURE\nDEP FREQ %s SQUAWK %s\nCONTACT GROUND WHEN READY TO PUSH",
		p.Callsign, p.Type, p.Equip, p.From, sid, strings.TrimSpace(p.Route+" "+p.To), p.Initial, p.Cruise, exp, fs[0], p.Squawk)
}

// paperwork is what happens with plans as time goes by.
func (s *Session) paperwork() {
	if s.F.Local() == nil {
		return
	}
	for _, f := range s.Flights() {
		if !f.gone.IsZero() && s.Now().After(f.gone) {
			s.removeFlight(f, "left VFR")
			continue
		}
		if !f.Departure || f.Phase != Preflight {
			continue
		}
		if !f.pdcAt.IsZero() && !s.Now().Before(f.pdcAt) {
			f.pdcAt = time.Time{}
			pos := s.Board.Owners[f.Callsign]
			f.Crew.Cleared, f.Crew.Squawk = true, f.Filed.Squawk
			f.Crew.Settle()
			f.Request = ""
			if f.Case == PlanPDC && !f.asked && pos != "" {
				f.asked = true
				s.log("plan.question", event.SourceSim, "", f.Callsign, map[string]string{"way": "pdc"})
				s.Channels[pos].Add(radio.Transmission{Speaker: radio.PilotReadback, From: f.Callsign, To: pos, NotUntil: s.Now(),
					Text: f.said() + ", we have the digital clearance, but the squawk did not print. say our squawk?"})
				continue // it waits for the answer
			}
			f.Crew.Confirmed = true
			s.log("clearance.acknowledged", event.SourceSim, "", f.Callsign, map[string]string{"way": "pdc"})
		}
		if pos, gnd := s.Board.Owners[f.Callsign], s.position("ground"); f.way == "pdc" && f.Crew.Confirmed && gnd != "" && s.kindOf(pos) == "delivery" && !s.Now().Before(f.Filed.Ready) &&
			f.Request == "" && f.rerouteAt.IsZero() && len(s.Stale(f)) == 0 && s.metrics.Ticks%5 == 0 {
			// The text says to call ground when ready, so nobody tells it to.
			must(s.transfer(f, gnd))
			s.log("flight.switched", event.SourceSim, "", f.Callsign, map[string]string{"to": gnd})
		}
		if !f.rerouteAt.IsZero() && !s.Now().Before(f.rerouteAt) {
			f.rerouteAt = time.Time{}
			s.reroute(f)
		}
	}
	if s.filed < len(s.Cfg.Plans) && strings.HasPrefix(s.Cfg.Plans[s.filed], "vfr") && s.metrics.Ticks > 40 && s.metrics.Ticks%30 == 0 {
		if s.arrivesVFR(s.Cfg.Plans[s.filed]) {
			s.filed++
		}
	}
}

// reroute is a change by the center: another way out, joining the filed route
// later.
func (s *Session) reroute(f *Flight) {
	p, l := s.Plan(f), s.F.Local()
	w, x := strings.Fields(p.Route), s.PlanFacts(f)
	if len(w) < 2 {
		return
	}
	for i := range l.SIDs {
		o := l.SIDs[(i+int(s.stable(f.Callsign, "reroute")))%len(l.SIDs)]
		if o.ID == p.SID || !o.RNAV || !o.Fits(x.Class) || slices.Contains(o.Exits, p.First()) || !fpl.RNAV(p.Equip) {
			continue
		}
		q := p
		q.SID, q.Route = o.ID, strings.Join(append([]string{o.Exits[len(o.Exits)-1], "DCT"}, w[1:]...), " ")
		if fpl.Element(w[1]) == "airway" {
			q.Route = strings.Join(append([]string{o.Exits[len(o.Exits)-1], "DCT"}, w...), " ")
		}
		if len(fpl.Check(q, x)) > 0 {
			continue
		}
		f.rerouted = true
		s.amend(f, q, sentBy, "traffic flow")
		s.log("plan.rerouted", event.SourceSim, sentBy, f.Callsign, map[string]string{"sid": q.SID, "route": q.Route})
		return
	}
}

// Rerouted is an input of an exercise: the center changes a plan now.
func (s *Session) rerouted(callsign string) error {
	for _, f := range s.Flights() {
		if f.Departure && f.Phase == Preflight && !f.rerouted && (callsign == "" || f.Callsign == callsign) && s.F.Local() != nil {
			if s.reroute(f); f.rerouted {
				return nil
			}
		}
	}
	return fmt.Errorf("no flight could be rerouted")
}

// arrivesVFR has somebody at the ramp who wants to go by visual rules.
func (s *Session) arrivesVFR(kind string) bool {
	n := s.stable(itoa(s.filed), kind)
	cs := fmt.Sprintf("N%d%c%c", 100+n%800, 'A'+rune(n/7%8), 'P'+rune(n/11%8))
	if s.flights[cs] != nil {
		return false
	}
	typ := []string{"C172", "P28A", "SR22"}[n%3]
	f := &Flight{Callsign: cs, Type: typ, CWT: "I", SRS: 1, Origin: s.F.ID, Departure: true, Phase: Preflight, Runway: strings.Split(s.landing, ",")[0]}
	f.Filed = Filed{Callsign: cs, Type: typ, CWT: "I", Rules: "VFR", Equip: "G", SRS: 1, Ready: s.Now().Add(20 * time.Second)}
	if fl := s.flowRunways(); len(fl) > 0 {
		f.Runway = fl[len(fl)-1]
	}
	to := [][3]string{{"KGSO", "Greensboro", "4500"}, {"KILM", "Wilmington", "5500"}, {"KRWI", "Rocky Mount", "3500"}, {"KFAY", "Fayetteville", "4500"}}[n/13%4]
	f.want = fpl.Plan{Callsign: cs, Rules: "VFR", Type: typ, Equip: "G", From: s.F.ID, Pattern: kind == PlanPattern}
	if kind == PlanFollow {
		f.want.To = to[0]
		f.want.Cruise = map[string]int{"3500": 3500, "4500": 4500, "5500": 5500}[to[2]]
		f.wants = "VFR to " + to[1] + ", " + kindOr(typ) + " at " + order.Spoken.Phrase(order.Order{Kind: order.ClearVFR, Altitude: f.want.Cruise, Text: "only"}) + ", request flight following"
	} else {
		f.wants = kindOr(typ) + ", request closed traffic, we'd like to stay in the pattern"
	}
	f.Case = kind
	s.ramp(f)
	if !s.park(f) {
		return false
	}
	s.addFlight(f)
	s.log("flight.filed", event.SourceSim, "", cs, map[string]string{"flight": f.ID, "type": typ, "stand": f.Stand, "rules": "VFR"})
	must(s.Board.Assume(cs, s.first("delivery", "ground")))
	return true
}

func kindOr(t string) string {
	if k := kindOf(t); k != "" {
		return k
	}
	return map[string]string{"SR22": "Cirrus"}[t]
}

func (s *Session) flowRunways() []string {
	for _, fl := range s.F.Flows {
		if fl.ID == s.flow {
			return s.open(fl.Departures)
		}
	}
	return nil
}

// reviewVFR checks what a VFR departure is told against its plan.
func (s *Session) reviewVFR(f *Flight, o order.Order) []policy.Finding {
	var fs []policy.Finding
	add := func(rule, format string, a ...any) {
		fs = append(fs, policy.Finding{Rule: rule, Severity: policy.Minor, Text: fmt.Sprintf(format, a...)})
	}
	if o.Squawk == "" {
		add("vzdc-rdu-vfr", "no beacon code for a VFR departure")
	} else if o.Squawk != f.Filed.Squawk {
		add("vzdc-rdu-vfr", "code %s is not the one in the flight plan", o.Squawk)
	}
	if f.want.Pattern {
		return fs
	}
	class := s.PlanFacts(f).Class
	if l := s.F.Local(); l != nil && class != "" {
		if want := l.Initial[class]; o.Altitude == 0 || o.Altitude > want {
			add("vzdc-rdu-vfr", "a VFR departure is kept at or below %d", want)
		}
	}
	if !slices.Contains(s.DepartureFrequencies(f), o.Frequency) {
		add("vzdc-rdu-vfr", "no departure frequency, or not the right one")
	}
	if p := s.Plan(f); p.To != f.want.To || p.Cruise != f.want.Cruise {
		add("vzdc-rdu-vfr", "the flight plan does not have what the pilot asked for: %s at %d", f.want.To, f.want.Cruise)
	}
	return fs
}

// leaves takes a VFR departure off: it goes on by itself, since the airspace
// has no such flights.
func (s *Session) leavesVFR(f *Flight) {
	f.Phase, f.Off = Departing, s.Now()
	s.metrics.Departures++
	s.last[s.pair(f.Runway)] = &lastDeparture{callsign: f.Callsign, cwt: f.CWT, srs: policy.SRS(f.SRS), roll: s.Now(), end: f.Runway}
	s.log("flight.departed", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "runway": f.Runway, "dest": f.Dest, "rules": "VFR"})
}

// MagCourse is the magnetic course between two places given in degrees.
func MagCourse(lat1, lon1, lat2, lon2, west float64) int {
	r := math.Pi / 180
	d := (lon2 - lon1) * r
	y := math.Sin(d) * math.Cos(lat2*r)
	x := math.Cos(lat1*r)*math.Sin(lat2*r) - math.Sin(lat1*r)*math.Cos(lat2*r)*math.Cos(d)
	c := int(math.Round(math.Atan2(y, x)/r+west+720)) % 360
	if c == 0 {
		c = 360
	}
	return c
}
