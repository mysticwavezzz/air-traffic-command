package engine

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/pilot"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// The AI controllers give the same orders as a person, through the same
// Instruct, over the same frequencies. They decide from what the position
// can see and do one thing at a time.

// controllers gives every position that no person works a turn.
func (s *Session) controllers() {
	var staff []string
	for _, id := range s.Board.IDs() {
		if st := s.Board.Staff(id); strings.HasPrefix(st, AI) && !slices.Contains(staff, st) {
			staff = append(staff, st)
		}
	}
	for _, what := range s.Air.Around() {
		cs, _, _ := strings.Cut(what, " ")
		s.log("center.flow", event.SourceSystem, "", cs, map[string]string{"what": what})
	}
	for _, who := range staff {
		s.desk(who)
		if s.worksRadar(who) {
			for _, what := range s.Air.Assist(s.known(s.onScope(who))) {
				s.log("radar.assist", s.sourceOf(who), who, "", map[string]string{"what": what})
			}
		}
		busy := s.Now().Before(s.aiBusy[who])
		for _, pos := range s.Board.Works(who) {
			if !s.quiet(pos) {
				continue
			}
			if s.corrects(who, pos) {
				break // a wrong readback cannot wait
			}
			if busy {
				continue
			}
			var acted bool
			switch s.job(pos) {
			case "delivery":
				acted = s.delivers(who, pos)
			case "ground":
				acted = s.answersVehicles(who, pos) || s.position("delivery") == "" && s.delivers(who, pos) || s.grounds(who, pos)
			case "tower":
				acted = s.answersVehicles(who, pos) || s.worksPattern(who, pos) || s.towers(who, pos)
			case "approach":
				acted = s.answersAir(who, pos) || s.passes(who, pos)
			}
			acted = acted || s.checksCodes(who, pos) || s.notifies(who, pos)
			if acted {
				break
			}
		}
	}
}

// job is the kind of a position, or "approach" for any that has the radar.
func (s *Session) job(pos string) string {
	if slices.Contains(s.radars, pos) {
		return "approach"
	}
	return s.kindOf(pos)
}

// quiet reports whether a controller can start talking: nobody is, and
// nobody is about to read something back.
func (s *Session) quiet(pos string) bool {
	c := s.Channels[pos]
	return c.Current == nil && !slices.ContainsFunc(c.Queue, func(t *radio.Transmission) bool { return t.Speaker != radio.PilotRequest })
}

// tell transmits orders and keeps the controller busy while it talks.
func (s *Session) tell(who string, f *Flight, orders ...order.Order) bool {
	if s.advise != nil {
		return s.advised(f, orders)
	}
	if k := orders[0].Kind; k == order.ReadbackCorrect || k == order.Push || k == order.Taxi {
		if o := s.informs(f); o != nil {
			orders = append(orders, *o)
		}
	}
	cl, err := s.Instruct(who, policy.RoleController, f.Callsign, orders, s.misspeaks(f, orders))
	if err != nil {
		s.log("error", s.sourceOf(who), who, f.Callsign, map[string]string{"what": "instruction", "error": err.Error()})
		s.aiBusy[who] = s.Now().Add(20 * time.Second)
		return true
	}
	if k := orders[0].Kind; k != order.StandBy && k != order.ContinueApch {
		f.Request = "" // it has been answered
	}
	think := time.Duration(1+s.rng.IntN(2)) * time.Second
	n := 0
	for _, pos := range s.Board.Owners {
		if s.Board.Staff(pos) == who {
			n++
		}
	}
	if n > 8 {
		think += time.Duration(min(n-8, 6)) * 250 * time.Millisecond // more to look at between calls
	}
	s.aiBusy[who] = s.Now().Add(radio.Duration(cl.Text) + think)
	return true
}

// mine lists the flights on a position's frequency that can be talked to,
// those waiting longest first.
func (s *Session) mine(pos string) []*Flight {
	var fs []*Flight
	for _, f := range s.Flights() {
		if s.Board.Owners[f.Callsign] == pos && f.dueCl == nil && !s.Now().Before(f.LostTill) {
			fs = append(fs, f)
		}
	}
	byRequest(fs)
	return fs
}

func (s *Session) contact(pos string) order.Order {
	p := s.F.Position(pos)
	k := p.Kind
	if k == "approach" {
		k = "departure"
	}
	return order.Order{Kind: order.Contact, Position: k, Frequency: p.Frequency}
}

// overhears reports whether an AI controller does not notice that something was
// read back wrong. It happens to people too, but here never with a runway in
// it: what follows is a crew on a wrong code or a wrong frequency, which
// somebody has to sort out.
func (s *Session) overhears(cl *order.Clearance) bool {
	if s.Cfg.ErrorRate == 0 || slices.ContainsFunc(cl.Orders, func(o order.Order) bool {
		return o.Runway != "" || len(o.HoldShort) > 0 || len(o.Cross) > 0 || o.Kind != order.ClearIFR && o.Kind != order.Contact
	}) {
		return false
	}
	return s.of(cl.ID, "hears back") < 0.1*s.Cfg.ErrorRate
}

// misspeaks is a transmission in which an AI controller says a frequency wrong
// and corrects itself, or "" for one like any other.
func (s *Session) misspeaks(f *Flight, orders []order.Order) string {
	o := orders[0]
	if o.Kind != order.Contact || len(orders) > 1 || len(o.Frequency) < 5 {
		return ""
	}
	text, n := order.Written.Transmission(f.said(), orders), s.of(f.Callsign+o.Frequency+strconv.Itoa(len(f.Clearances)), "says")
	switch {
	case n < 0.012*s.Cfg.ErrorRate:
		wrong := []byte(o.Frequency)
		i := len(wrong) - 1
		if wrong[i] == '.' {
			return ""
		}
		wrong[i] = '0' + (wrong[i]-'0'+1)%10
		return strings.Replace(text, o.Frequency, string(wrong)+", correction, "+o.Frequency, 1)
	case n > 0.75:
		return text + ", " + []string{"good day", "have a good flight", "so long"}[s.stable(s.Board.Owners[f.Callsign], "bye")%3]
	}
	return ""
}

// corrects repeats a clearance that was read back wrong, or that the crew
// asked to hear again.
func (s *Session) corrects(who, pos string) bool {
	for _, f := range s.Flights() {
		if f.again != nil && s.Board.Owners[f.Callsign] == pos && !s.Now().Before(f.LostTill) {
			can := s.feasibility(f)
			os := slices.DeleteFunc(slices.Clone(f.again.Orders), func(o order.Order) bool { return can(o) != "" })
			if s.advise == nil {
				f.again = nil
			}
			if len(os) > 0 {
				return s.tell(who, f, os...)
			}
		}
		if f.wrong == nil || s.Board.Owners[f.Callsign] != pos || s.Now().Before(f.LostTill) {
			continue
		}
		if s.advise == nil && s.overhears(f.wrong) {
			s.log("radio.readback_missed", s.sourceOf(who), who, f.Callsign, map[string]string{"id": f.wrong.ID, "what": f.missed})
			f.wrong = nil
			continue
		}
		os := slices.Clone(f.wrong.Orders)
		os[0].Correction = true
		if s.advise == nil {
			f.wrong = nil
		}
		// What it has already done since needs no repeating.
		can := s.feasibility(f)
		os = slices.DeleteFunc(os, func(o order.Order) bool { return can(o) != "" })
		if len(os) == 0 {
			continue
		}
		return s.tell(who, f, os...)
	}
	return false
}

func (s *Session) delivers(who, pos string) bool {
	for _, f := range s.mine(pos) {
		switch {
		case !f.Departure:
		case s.advise != nil && !f.pdcAt.IsZero(): // its text is on the way
		case s.advise != nil && f.Phase == Preflight && f.Crew.Cleared && f.Filed.Rules != "VFR" && f.Request != pilot.NeedClearance && len(s.Stale(f)) > 0 && len(s.PlanIssues(f)) == 0:
			// Its plan was changed after its clearance, and it does not know.
			dest := f.Dest
			if len(f.Filed.DestNames) > 0 {
				dest = f.Filed.DestNames[0]
			}
			ok := s.tell(who, f, order.Order{Kind: order.ClearIFR, Dest: dest, Procedure: f.Filed.Procedure, Altitude: f.Filed.Altitude, Frequency: s.DepartureFrequencies(f)[0], Squawk: f.Filed.Squawk, Expect: f.Filed.Cruise})
			s.advise.Text = strings.Replace(s.advise.Text, ", ", ", amendment to your clearance, ", 1)
			return ok
		case f.Request == pilot.NeedClearance:
			if f.right != nil && len(s.PlanIssues(f)) > 0 {
				if s.advise != nil {
					return s.advisesPlan(f, *f.right)
				}
				s.amend(f, *f.right, who, "corrected")
			}
			if f.Filed.Rules == "VFR" {
				p := f.want
				if p.Squawk = f.Filed.Squawk; p.Squawk == "" && s.advise == nil {
					p.Squawk = s.Code()
				}
				o := order.Order{Kind: order.ClearVFR, Squawk: p.Squawk}
				if !p.Pattern {
					o.Altitude, o.Frequency = 2000, s.DepartureFrequencies(f)[0]
					if l := s.F.Local(); l != nil {
						o.Altitude = l.Initial[s.PlanFacts(f).Class]
					}
					p.Initial = o.Altitude
				}
				if s.advise == nil {
					s.amend(f, p, who, "as asked for")
				} else if p.Squawk == "" || len(fpl.Diff(s.Plan(f), p)) > 0 {
					return s.advisesPlan(f, p)
				}
				return s.tell(who, f, o)
			}
			dep := ""
			if p := s.F.PositionOf("approach"); p != nil {
				dep = p.Frequency
			}
			dest := f.Dest
			if len(f.Filed.DestNames) > 0 {
				dest = f.Filed.DestNames[0]
			}
			o := order.Order{Kind: order.ClearIFR, Dest: dest, Procedure: f.Filed.Procedure,
				Altitude: f.Filed.Altitude, Frequency: dep, Squawk: f.Filed.Squawk}
			if s.F.Local() != nil && s.F.Local().Expect > 0 {
				o.Expect = f.Filed.Cruise
				// An exercise about digital clearances shows them.
				if s.advise != nil && f.Telephony != "" && s.F.Local().PDC && slices.Contains(s.Cfg.Plans, PlanPDC) {
					s.advise.Kind, s.advise.Callsign = DoDigital, f.Callsign
					return true
				}
			}
			return s.tell(who, f, o)
		case f.Crew.Cleared && !f.Crew.Confirmed:
			os := []order.Order{{Kind: order.ReadbackCorrect}}
			if s.kindOf(pos) == "delivery" {
				os = append(os, s.contact(s.position("ground")))
			}
			return s.tell(who, f, os...)
		case f.Crew.Confirmed && s.kindOf(pos) == "delivery" && s.Now().Sub(f.lastTold()) > 30*time.Second:
			return s.tell(who, f, s.contact(s.position("ground")))
		}
	}
	return false
}

// lastTold is when a flight last got a clearance.
func (f *Flight) lastTold() time.Time {
	if n := len(f.Clearances); n > 0 {
		return f.Clearances[n-1].Issued
	}
	return time.Time{}
}

// unanswered reports whether nobody has said anything to a flight since it last
// asked for something.
func (f *Flight) unanswered() bool { return f.Request != "" && f.CalledAt.After(f.lastTold()) }

// maxQueue is how many departures may be moving before the rest wait at
// their gates, where they are out of the way and burn no fuel.
const maxQueue = 7

func (s *Session) grounds(who, pos string) bool {
	moving := 0
	for _, f := range s.Flights() {
		if a := s.Surf.Get(f.Callsign); a != nil && f.Departure && a.Phase != ground.AtStand && a.Phase != ground.Rolling {
			moving++
		}
	}
	if s.Cfg.Ramp && !s.Cfg.PushControl && s.Now().Second() == 0 && (moving >= maxQueue || s.PushControl && moving <= maxQueue/2) {
		s.controlPushes(who, moving >= maxQueue)
	}
	push := 0 // how many wait to be pushed back
	for _, f := range s.mine(pos) {
		a := s.Surf.Get(f.Callsign)
		if a == nil {
			continue
		}
		if f.Departure && s.nearRunway(a, f) {
			// Nothing is left to cross; the tower takes it from here.
			if tw := s.position("tower"); tw != "" && s.Now().Sub(f.lastTold()) > 8*time.Second {
				return s.tell(who, f, s.contact(tw))
			}
			continue
		}
		if a.Phase == ground.HoldShort && a.Leg+1 < len(a.Path) {
			if s.crossing(who, pos, f, a) {
				return true
			}
			continue
		}
		if s.letsOut(who, f, a) {
			return true
		}
		if a.Phase == ground.Taxiing && len(a.Path) > 1 && (f.Request == pilot.NeedTaxi || f.Request == pilot.NeedParking) {
			continue // it has its clearance, perhaps to wait for somebody
		}
		switch f.Request {
		case pilot.NeedPush:
			push++
			full, clear := moving >= maxQueue, s.clearBehind(f)
			if !full && clear {
				return s.tell(who, f, order.Order{Kind: order.Push, Tail: s.tailFor(f)})
			}
			// It says so once, instead of leaving them to wonder.
			if s.advise == nil && f.unanswered() && s.Now().Sub(f.CalledAt) > 6*time.Second {
				o := order.Order{Kind: order.StandBy}
				if full {
					o.Sequence = push
				} else {
					o.Traffic = "traffic behind you"
				}
				return s.tell(who, f, o)
			}
		case pilot.NeedTaxi:
			node, err := s.Surf.DepartureNode(f.Runway, "")
			if err != nil {
				continue
			}
			if via, cross, behind, ok := s.planBehind(f, node); ok {
				o := order.Order{Kind: order.Taxi, Runway: f.Runway, Via: via}
				if len(cross) > 0 {
					r, _ := s.F.Runway(cross[0])
					o.HoldShort = []string{s.activeEnd(r)}
				}
				return s.tell(who, f, append([]order.Order{o}, behind...)...)
			}
		case pilot.NeedParking, pilot.NeedReturn:
			if f.GateBusy != "" && !s.pressed(f) {
				if f.unanswered() {
					return s.tell(who, f, order.Order{Kind: order.StandBy})
				}
				continue
			}
			if s.standFor(f) != nil {
				continue
			}
			if via, cross, behind, ok := s.planBehind(f, f.Stand); ok {
				o := order.Order{Kind: order.TaxiPark, Via: via}
				if len(cross) > 0 {
					r, _ := s.F.Runway(cross[0])
					o.HoldShort = []string{s.activeEnd(r)}
				}
				return s.tell(who, f, append([]order.Order{o}, behind...)...)
			}
		case pilot.NeedProgress:
			if s.untangle(who, f, a) {
				return true
			}
		}
	}
	return false
}

// patience is how long a departure waits at its gate for all who come in.
const patience = 5 * time.Minute

// clearBehind reports whether there is room behind a flight for its pushback:
// nobody stands on, is about to be on or is being pushed over the pavement
// that it needs, and nobody is on the way in where it has to get out. Where one
// arrival comes in after the other that would never be: after some time those
// still in the air have to wait for it, and then those that are far away.
func (s *Session) clearBehind(f *Flight) bool {
	if s.Surf.PushBlockedBy(f.Callsign, f.tail, s.outTo(f)) != "" {
		return false
	}
	arcs := s.F.Arcs(f.Stand)
	waited, near := s.Now().Sub(f.RequestAt), 1200.
	if waited > 2*patience {
		near = 300
	}
	return len(arcs) == 0 || s.contested(f.Callsign, way{nodes: s.wayOut(f, arcs[0].To), wait: pushTakes, keeps: true, down: waited > patience}) > near
}

// planBehind is plan for a flight that waits for its taxi clearance. If every
// way leads head-on into somebody, it goes as far as it can and gives way to
// that one there, so that it does not stand where others have to come by.
func (s *Session) planBehind(f *Flight, to string) (via, cross []string, behind []order.Order, ok bool) {
	via, cross, ok = s.plan(f, to)
	if ok || via == nil {
		return via, cross, nil, ok
	}
	d, by := s.contestedBy(f.Callsign, way{nodes: s.tried, wait: callTakes})
	waited := s.Now().Sub(f.RequestAt)
	if o := s.Surf.Get(by); o == nil {
		// Somebody about to land comes in that way. It is told which way to go
		// once it is down, and by then this one is on its way or waits for it.
		return via, cross, nil, d > 1500 || waited > 2*time.Minute
	} else if o.Yield == f.Callsign {
		return via, cross, nil, true
	}
	if o := s.Surf.Get(by); o.P.Dist(s.Surf.Get(f.Callsign).P) > 4500 {
		if d < 1000 {
			return nil, nil, nil, false
		}
		return via, cross, nil, true // it will be told when it gets there
	}
	if d < 450 && waited < 90*time.Second || waited < 20*time.Second {
		return nil, nil, nil, false
	}
	s.promised[f.Callsign] = promise{s.tried, s.Now().Add(50 * time.Second)}
	return via, cross, []order.Order{{Kind: order.GiveWay, Text: "give way", Traffic: s.pointsOut(f.Callsign, by)}}, true
}

// plan finds taxiways to a place that do not lead head-on into anybody. ok
// is false if there are none now.
func (s *Session) plan(f *Flight, to string) (via, cross []string, ok bool) {
	busy := map[string]bool{}
	var nodes []string
	for _, w := range s.others(f.Callsign) {
		r := w.nodes
		for i := range max(0, len(r)-1) {
			busy[r[i+1]+">"+r[i]] = true // against its direction
		}
	}
	far := -1. // how far the way that is kept leads before it meets somebody
	try := func(pen func(string, string) float64) bool {
		r, err := s.Surf.PlanTaxi(f.Callsign, to, ground.Options{Penalty: pen})
		if err != nil {
			return false
		}
		names := ground.TaxiwaysOf(s.F, r.Nodes)
		// The crew will only have the names of the taxiways to go by.
		if r, err = s.Surf.PlanTaxi(f.Callsign, to, ground.Options{Via: names}); err != nil {
			return false
		}
		d := s.contested(f.Callsign, way{nodes: r.Nodes, wait: callTakes})
		if d > far { // the way round may be the worse one
			far, via, nodes = d, names, r.Nodes
			cross, s.tried = ground.Crossings(s.F, r.Nodes), r.Nodes
		}
		return d > farAhead
	}
	ok = try(nil) || try(func(a, b string) float64 {
		if busy[a+">"+b] {
			return 6000
		}
		return 0
	})
	if ok {
		s.promised[f.Callsign] = promise{nodes, s.Now().Add(50 * time.Second)}
	}
	return via, cross, ok
}

// farAhead is how many feet away a taxiway has to be for aircraft coming the
// other way to be gone by the time somebody gets there.
const farAhead = 4000

// way is what is left of somebody's route: the places, how far past the first
// one they are, and how many feet of taxiing it takes before they move.
type way struct {
	callsign string
	nodes    []string
	typ      string
	along    float64
	wait     float64
	keeps    bool // it is in the way where it is until then
	down     bool // only those on the ground count, not who is about to land
}

// What a pushback and a call for taxi take, in feet of taxiing.
const (
	pushTakes = 3000
	callTakes = 600
)

// others returns what is left of the routes of all aircraft but one, those
// that have been given out and not begun, the way out for those that are being
// pushed back, and the way in for those that have landed.
func (s *Session) others(callsign string) []way {
	var rs []way
	for _, a := range s.Surf.All() {
		if a.Callsign == callsign || a.Phase == ground.AtStand {
			continue
		}
		if p, ok := s.promised[a.Callsign]; ok && s.Now().Before(p.until) {
			rs = append(rs, way{nodes: p.nodes, typ: a.Type, callsign: a.Callsign, wait: callTakes})
		} else if f := s.flights[a.Callsign]; f != nil && f.Departure && (a.Phase == ground.Pushing || a.Phase == ground.Pushed) {
			w := way{nodes: s.wayOut(f, a.Path[len(a.Path)-1]), typ: a.Type, callsign: a.Callsign, wait: callTakes}
			if a.Phase == ground.Pushing {
				w.wait = pushTakes / 2
			}
			rs = append(rs, w)
		} else if a.Phase == ground.OffRunway || a.Phase == ground.Landing {
			// One that has landed is going to its stand from where it comes off.
			w := way{nodes: a.In, typ: a.Type, callsign: a.Callsign, wait: callTakes}
			if a.Phase == ground.Landing {
				w.wait = pushTakes / 2
			}
			rs = append(rs, w)
		} else if a.Leg+1 < len(a.Path) {
			rs = append(rs, way{nodes: a.Path[a.Leg:], typ: a.Type, callsign: a.Callsign, along: a.Along})
		}
	}
	for _, f := range s.Flights() {
		if f.Phase != Final || f.Callsign == callsign || f.Seconds > comingIn || len(f.in) == 0 {
			continue
		}
		rs = append(rs, way{nodes: f.in, typ: f.Type, callsign: f.Callsign, wait: (max(0, f.Seconds) + 50) * 25})
	}
	return rs
}

// expects works out where those that are about to land are going to park. It
// is done as time goes by and never because somebody asks: what is shown to a
// player is not in the recording, and a replay would give other gates.
func (s *Session) expects() {
	for _, f := range s.Flights() {
		if f.Phase == Final && f.Seconds <= comingIn && s.Now().Sub(f.inAt) > 20*time.Second {
			f.inTo, f.in = s.likelyGate(f, s.others(f.Callsign))
			f.inAt = s.Now()
		}
	}
}

// comingIn is how many seconds before it lands ground begins to think of an
// arrival.
const comingIn = 200

func (s *Session) typeOf(callsign string) string {
	if a := s.Surf.Get(callsign); a != nil {
		return a.Type
	}
	return ""
}

// wayOut is how a departure is going to get to its runway from a place on or
// next to a ramp.
func (s *Session) wayOut(f *Flight, from string) []string { return s.usual(from, s.outTo(f)) }

// usual is the way between two places when nobody is in it.
func (s *Session) usual(from, to string) []string {
	k := from + ">" + to
	if r, ok := s.ways[k]; ok {
		return r
	}
	r, _ := ground.FindRoute(s.F, from, to, ground.Options{})
	if s.ways == nil {
		s.ways = map[string][]string{}
	}
	s.ways[k] = r.Nodes
	return r.Nodes
}

// lengthTo is how far it is along a route to the k-th place.
func (s *Session) lengthTo(nodes []string, k int) float64 {
	d := 0.
	for i := range k {
		d += s.F.EdgeBetween(nodes[i], nodes[i+1]).Length
	}
	return d
}

// contested returns how far along a route the first taxiway is that somebody
// else is going to use in the other direction at the same time, or infinity.
func (s *Session) contested(callsign string, w way) float64 {
	d, _ := s.contestedBy(callsign, w)
	return d
}

func (s *Session) contestedBy(callsign string, w way) (float64, string) {
	const room = 800 // between one leaving a taxiway and the other entering it
	first, by := math.Inf(1), ""
	a := s.Surf.Get(callsign)
	off := a != nil && a.Phase == ground.OffRunway // the others let it off the runway
	for _, o := range s.others(callsign) {
		if w.down && s.Surf.Get(o.callsign) == nil {
			continue
		}
		waits := s.waitsFor(o.callsign, callsign) || off && s.Surf.Get(o.callsign) != nil && s.Surf.Get(o.callsign).Phase == ground.Taxiing
		for i := 0; i+1 < len(w.nodes); i++ {
			j := slices.Index(o.nodes, w.nodes[i+1])
			if j < 0 || j+1 >= len(o.nodes) || o.nodes[j+1] != w.nodes[i] ||
				s.F.EdgeBetween(w.nodes[i], w.nodes[i+1]).Kind == facility.EdgeRamp && !s.Surf.Narrow(w.nodes[i], w.nodes[i+1], s.typeOf(callsign), o.typ) {
				continue
			}
			k, l := i+1, j // where w comes out of it and o goes in
			for k+1 < len(w.nodes) && l > 0 && o.nodes[l-1] == w.nodes[k+1] {
				k, l = k+1, l-1
			}
			in, out := s.lengthTo(w.nodes, i)-w.along, s.lengthTo(w.nodes, k)-w.along
			oin, oout := s.lengthTo(o.nodes, l)-o.along, s.lengthTo(o.nodes, j+1)-o.along
			if out+w.wait+room > oin+o.wait && (w.keeps || oout+o.wait+room > in+w.wait) {
				if waits && oin > 0 && (!off || oin > 200) {
					break // it lets this one by
				}
				if in = max(0, in); in < first {
					first, by = in, o.callsign
				}
				break
			}
			i = k - 1
		}
	}
	return first, by
}

// waitsFor reports whether an aircraft stands still for another one, or for
// somebody who does.
func (s *Session) waitsFor(callsign, other string) bool {
	for range 20 {
		a := s.Surf.Get(callsign)
		if a == nil {
			return false
		}
		if a.Yield == other {
			return true
		}
		if a.Blocked != "traffic" || a.Speed > 0 {
			return false
		}
		if callsign = a.BlockedBy; callsign == other {
			return true
		}
	}
	return false
}

// letsOut has ground tell an arrival to give way to somebody who is going to
// come out where it goes in, while there is still a place to wait.
func (s *Session) letsOut(who string, f *Flight, a *ground.Aircraft) bool {
	if f.Departure || a.Phase != ground.Taxiing || a.Yield != "" || s.Now().Sub(f.lastTold()) < 40*time.Second {
		return false
	}
	d, by := s.contestedBy(f.Callsign, way{nodes: a.Path[a.Leg:], along: a.Along})
	o := s.Surf.Get(by)
	if o == nil || d < 300 || d > 1800 || o.P.Dist(a.P) > 4500 || o.Yield == f.Callsign || o.Phase == ground.Taxiing && len(o.Path) > 0 && o.Leg > 1 {
		return false
	}
	if g := s.flights[by]; g == nil || !g.Departure {
		return false
	}
	return s.tell(who, f, order.Order{Kind: order.GiveWay, Text: "give way", Traffic: s.pointsOut(f.Callsign, by)})
}

// nearRunway reports whether a departure has only its own runway ahead.
func (s *Session) nearRunway(a *ground.Aircraft, f *Flight) bool {
	return s.ownHold(a) && (a.Phase == ground.HoldShort || a.Phase == ground.Taxiing && s.remaining(a) < 1500)
}

func (s *Session) remaining(a *ground.Aircraft) float64 {
	d := -a.Along
	for i := a.Leg; i+1 < len(a.Path); i++ {
		d += s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Length
	}
	return d
}

// roomBeyond reports whether an aircraft that crosses the runway ahead can
// get clear of it on the other side.
func (s *Session) roomBeyond(a *ground.Aircraft) bool {
	i := a.Leg
	for i+1 < len(a.Path) && len(s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Protects) > 0 {
		i++
	}
	far := s.F.Node(a.Path[i]).P
	for _, o := range s.Surf.All() {
		if o.Callsign != a.Callsign && o.Phase != ground.AtStand && o.P.Dist(far) < 450 {
			return false
		}
	}
	return s.contested(a.Callsign, way{nodes: a.Path[a.Leg:], typ: a.Type, callsign: a.Callsign, along: a.Along}) > 1500
}

// crossing gets an aircraft across the runway it holds short of. The runway
// is the tower's: an AI tower agrees whenever the crossing is safe, and a
// person is asked on the phone.
func (s *Session) crossing(who, pos string, f *Flight, a *ground.Aircraft) bool {
	r := ground.Ahead(s.F, a.Path[a.Leg], a.Path[a.Leg+1])
	if r == nil || a.Grants[r.ID] != "" {
		return false
	}
	end := s.activeEnd(r)
	if s.Now().Sub(f.lastTold()) < 10*time.Second || !s.roomBeyond(a) {
		return false // it would have to stop on the runway
	}
	// One hold line can protect two runways, which are then crossed together.
	ends := []string{end}
	for _, id := range s.F.EdgeBetween(a.Path[a.Leg], a.Path[a.Leg+1]).Protects {
		if o, _ := s.F.Runway(id); o != r && a.Grants[id] == "" && slices.Contains(ground.Crossings(s.F, a.Path[a.Leg:]), id) {
			ends = append(ends, s.activeEnd(o))
		}
	}
	give := func() bool {
		var os []order.Order
		at := "" // the taxiway that it stands on
		if tws := ground.TaxiwaysOf(s.F, a.Path[:a.Leg+1]); len(tws) > 0 {
			at = tws[len(tws)-1]
		}
		for _, e := range ends {
			os = append(os, order.Order{Kind: order.Cross, Runway: e, At: at})
		}
		return s.tell(who, f, os...)
	}
	safe := func() bool {
		return !slices.ContainsFunc(ends, func(e string) bool {
			return len(s.review(f, order.Order{Kind: order.Cross, Runway: e})) > 0 || len(s.runwayState(e, f.Callsign).Occupied) > 0
		})
	}
	tw := s.position("tower")
	if tw == "" || s.Board.Staff(tw) == who || strings.HasPrefix(s.Board.Staff(tw), AI) && strings.HasPrefix(who, AI) {
		return safe() && give()
	}
	for _, c := range s.Board.Calls {
		if c.Topic == coord.TopicRunway && c.Subject == f.Callsign && (c.State != coord.Ended || s.Now().Sub(c.Since) < 2*time.Minute) {
			if s.advise != nil && c.State == coord.Ended && c.Outcome == "approved" && safe() {
				return give()
			}
			return false // asked already
		}
	}
	if s.advise != nil {
		s.advise.Kind, s.advise.From, s.advise.To, s.advise.Topic, s.advise.Callsign = DoRing, pos, tw, coord.TopicRunway, f.Callsign
		s.advise.Text = "request to cross runway " + strings.Join(ends, " and ") + " with " + f.Callsign
		return true
	}
	c, err := s.Board.Ring(pos, tw, coord.TopicRunway, f.Callsign, "request to cross runway "+strings.Join(ends, " and ")+" with "+f.Callsign, s.Now())
	if err != nil {
		return false
	}
	s.hooks[c.ID] = func(outcome string) {
		if f := s.flights[c.Subject]; outcome == "approved" && f != nil && s.Surf.Get(f.Callsign) != nil {
			give()
		}
	}
	return true
}

// resolved runs what was waiting for a phone call to end.
func (s *Session) resolved(id int) {
	if h := s.hooks[id]; h != nil {
		delete(s.hooks, id)
		h(s.Board.Call(id).Outcome)
	}
	s.released(s.Board.Call(id))
}

// untangle reroutes an aircraft that has been stopped by traffic for long.
func (s *Session) untangle(who string, f *Flight, a *ground.Aircraft) bool {
	if len(a.Path) == 0 || a.Blocked != "traffic" || s.Now().Sub(f.lastTold()) < time.Minute ||
		s.Now().Sub(a.BlockedSince) < 30*time.Second || (s.Now().Unix()+int64(s.stable(f.Callsign, "untangle")))%10 != 0 {
		return false
	}
	to := a.Path[len(a.Path)-1]
	left := a.Path[min(a.Leg+1, len(a.Path)-1):]
	via, _, ok := s.plan(f, to)
	if n := len(s.tried) - len(left); !ok || n >= 0 && slices.Equal(s.tried[n:], left) {
		return s.nextEntrance(who, f, a)
	}
	if f.Departure {
		return s.tell(who, f, order.Order{Kind: order.Taxi, Runway: f.Runway, Via: via})
	}
	return s.tell(who, f, order.Order{Kind: order.TaxiPark, Via: via})
}

// nextEntrance sends an arrival that waits at the way into a ramp, for one that
// comes out there and cannot because of it, on to another way in.
func (s *Session) nextEntrance(who string, f *Flight, a *ground.Aircraft) bool {
	o := s.Surf.Get(a.BlockedBy)
	if f.Departure || o == nil || s.Now().Sub(a.BlockedSince) < 90*time.Second || !s.waitsFor(o.Callsign, f.Callsign) {
		return false
	}
	for i := a.Leg + 1; i+1 < len(a.Path); i++ {
		if s.F.EdgeBetween(a.Path[i], a.Path[i+1]).Kind != facility.EdgeRamp {
			continue
		}
		if s.F.EdgeBetween(a.Path[i-1], a.Path[i]).Kind == facility.EdgeRamp {
			return false
		}
		r, err := s.Surf.PlanTaxi(f.Callsign, f.Stand, ground.Options{Penalty: s.skips(a.Path[i])})
		if err != nil || s.contested(f.Callsign, way{nodes: r.Nodes}) < 1000 || len(ground.Crossings(s.F, r.Nodes)) > 0 {
			return false
		}
		return s.tell(who, f, order.Order{Kind: order.TaxiPark, Via: ground.TaxiwaysOf(s.F, r.Nodes), Skip: a.Path[i]})
	}
	return false
}

// Times in seconds that the tower works with.
const (
	clearToLandAt = 150
	luawMinGap    = 170 // to the next arrival
)

// gap is how long it is until the next arrival, in seconds.
func (s *Session) gap(st policy.Runway) float64 {
	if len(st.Arrivals) == 0 {
		return math.Inf(1)
	}
	if o := s.flights[st.Arrivals[0].Callsign]; o != nil && o.Runway != st.ID && s.pair(o.Runway) == s.pair(st.ID) {
		return st.Arrivals[0].Seconds - 200 // it comes the other way
	}
	return st.Arrivals[0].Seconds
}

// toRoll is how long a departure takes from being cleared for takeoff to
// being out of an arrival's way: the talking, getting to the centerline and
// the takeoff roll.
func (s *Session) toRoll(a *ground.Aircraft) float64 {
	return 30 + s.remaining(a)/18 + 55
}

// roomy is how far apart arrivals are, in miles, for one departure to go
// between every two.
const roomy = 8

// spacing has the tower ask approach for room between the arrivals when
// departures pile up behind them, and say when it is no longer needed. It is
// a phone call if there is a person at either end.
func (s *Session) spacing() {
	tw, ap := s.position("tower"), s.radarPosition()
	if tw == "" || ap == "" || !strings.HasPrefix(s.Board.Staff(tw), AI) {
		return
	}
	waiting := 0
	for _, f := range s.Flights() {
		if a := s.Surf.Get(f.Callsign); a != nil && f.Departure && a.Phase == ground.HoldShort && s.Now().Sub(a.PhaseSince) > 3*time.Minute {
			waiting++
		}
	}
	want := waiting > 0 || s.spaced && s.queued() > 1
	if want == s.spaced || !want && s.metrics.Ticks%600 != 0 {
		return
	}
	miles, text := 0.0, "normal spacing is fine again"
	if want {
		miles, text = roomy, "request "+strconv.Itoa(roomy)+" miles between arrivals, departures are waiting"
	}
	s.spaced = want
	apply := func() {
		s.Air.Space(miles)
		s.log("coordination.spacing", event.SourceAI, s.Board.Staff(tw), "", map[string]string{"from": tw, "to": ap, "text": text})
	}
	if strings.HasPrefix(s.Board.Staff(ap), AI) {
		apply() // over the landline between two AI controllers
		return
	}
	if c, err := s.Board.Ring(tw, ap, coord.TopicSpacing, "", text, s.Now()); err == nil {
		s.hooks[c.ID] = func(outcome string) {
			if outcome == "approved" {
				apply()
			}
		}
	}
}

// queued is how many departures are at or on the way to a runway.
func (s *Session) queued() int {
	n := 0
	for _, f := range s.Flights() {
		if a := s.Surf.Get(f.Callsign); a != nil && f.Departure && (a.Phase == ground.HoldShort || a.Phase == ground.Taxiing) {
			n++
		}
	}
	return n
}

// elsewhere reports whether somebody has been cleared for takeoff on a runway
// whose traffic crosses that of a departure's own or goes out close beside it,
// and has not begun to roll: the two would leave together. Once it rolls it is the last departure, and
// the rules see it.
func (s *Session) elsewhere(f *Flight) bool {
	own := s.pair(f.Runway)
	for _, o := range s.Flights() {
		p := s.pair(o.Runway)
		if o == f || !o.Departure || p == own || !s.F.Dependent(own, p) && !s.sideBySide(f.Runway, o.Runway) {
			continue
		}
		if a := s.Surf.Get(o.Callsign); a != nil && a.Phase != ground.Rolling && a.Grants[p] == ground.Takeoff {
			return true
		}
		if n := len(o.Clearances); n > 0 && o.Clearances[n-1].Exec == order.Issued &&
			slices.ContainsFunc(o.Clearances[n-1].Orders, func(x order.Order) bool { return x.Kind == order.Takeoff }) {
			return true
		}
	}
	return false
}

// sideBySide says whether departures from two runways go out in the same direction
// closer to each other than they may be on radar.
func (s *Session) sideBySide(a, b string) bool {
	r, i := s.F.Runway(a)
	o, j := s.F.Runway(b)
	return r != nil && o != nil && r != o && i >= 0 && j >= 0 &&
		math.Abs(facility.Turned(o.Ends[j].TrueHdg, r.Ends[i].TrueHdg)) < 15 &&
		across(r.Ends[i].P, r.Ends[1-i].P, o.Ends[j].P) < s.F.Separation()*feetPerMile
}

// besideAnother says whether a takeoff now would put a departure next to one
// that has just left a runway close by in the same direction. Unless they turn
// apart right after takeoff, the first has to be far enough ahead (5-8-3).
func (s *Session) besideAnother(f *Flight) bool {
	for _, l := range s.last {
		// The next one leaves the ground as long after its clearance as this
		// one did after its own, at about the same speed: three miles a minute.
		if l == nil || l.callsign == f.Callsign || !s.sideBySide(f.Runway, l.end) || s.Now().Sub(l.roll) > time.Duration(s.F.Separation()*22)*time.Second {
			continue
		}
		g := s.flights[l.callsign]
		if g == nil {
			continue
		}
		if a, b := s.TakeoffHeadings(f), s.TakeoffHeadings(g); len(a) > 0 && len(b) > 0 && a[0] != 0 && b[0] != 0 &&
			math.Abs(facility.Turned(float64(a[0]), float64(b[0]))) >= 15 {
			continue
		}
		r, end := s.F.Runway(f.Runway)
		if t, ok := s.Air.Target(l.callsign); ok && t.Airborne && math.Abs(facility.Turned(t.Heading-s.F.MagVarWest, r.Ends[end].TrueHdg)) >= 15 {
			continue // it has turned off already
		}
		return true
	}
	return false
}

func (s *Session) towers(who, pos string) bool {
	fs := s.mine(pos)
	wind := s.Air.Weather().Spoken(s.F.MagVarWest)

	// Aircraft on final come first.
	fin := slices.DeleteFunc(slices.Clone(fs), func(f *Flight) bool {
		return f.Phase != Final || s.Now().Sub(f.broke) < time.Minute // it climbs away: no word about landing
	})
	slices.SortStableFunc(fin, func(a, b *Flight) int { return int(math.Copysign(1, a.Seconds-b.Seconds)) })
	for i, f := range fin {
		st := s.runwayState(f.Runway, f.Callsign)
		if f.Seconds < 28 && len(st.Occupied) > 0 && f.Miles > 0.5 {
			return s.tell(who, f, order.Order{Kind: order.GoAround})
		}
		if !f.Crew.Landing && f.Seconds < clearToLandAt && len(policy.CheckLanding(st, f.Seconds)) == 0 {
			o := order.Order{Kind: order.Land, Runway: f.Runway, Wind: wind}
			if i > 0 && fin[i-1].Runway == f.Runway {
				o.Sequence = i + 1
			}
			return s.tell(who, f, o)
		}
		if f.Request == pilot.NeedLanding && f.Seconds > 60 && f.unanswered() {
			return s.tell(who, f, order.Order{Kind: order.ContinueApch, Runway: f.Runway})
		}
		if f.Request == pilot.NeedWind {
			return s.tell(who, f, order.Order{Kind: order.Information, Wind: wind})
		}
	}
	for _, f := range fs {
		a := s.Surf.Get(f.Callsign)
		if a == nil || a.Phase != ground.LinedUp || a.Grants[s.pair(f.Runway)] == ground.Takeoff {
			if f.Phase == Departing && s.kindOf(s.Board.Owners[f.Callsign]) == "tower" {
				if t, ok := s.Air.Target(f.Callsign); ok && t.Altitude > s.F.ElevationFt+350 && s.radarPosition() != "" {
					return s.tell(who, f, s.contact(s.radarPosition()))
				}
			}
			continue
		}
		st := s.runwayState(f.Runway, f.Callsign)
		if s.gap(st) < s.toRoll(a) || s.inTheWay() != "" || s.patternClose(s.pair(f.Runway)) != "" {
			continue
		}
		if !s.Stopped() && !s.elsewhere(f) && !s.waitsForSlot(f) && !s.besideAnother(f) && len(policy.CheckTakeoff(st, f.CWT, policy.SRS(f.SRS))) == 0 {
			return s.tell(who, f, s.withHeading(f, order.Order{Kind: order.Takeoff, Runway: f.Runway, Wind: wind}))
		}
	}
	low := s.inTheWay()
	for _, f := range fs {
		a := s.Surf.Get(f.Callsign)
		if a == nil {
			continue
		}
		if f.Request == pilot.NeedEstimate && f.unanswered() {
			n := 0
			for _, o := range fs {
				if o != f && o.Departure && o.RequestAt.Before(f.RequestAt) {
					n++
				}
			}
			return s.tell(who, f, order.Order{Kind: order.StandBy, Text: "expect " + strconv.Itoa(5+3*n) + " minutes"})
		}
		if a.Phase == ground.OffRunway && s.Now().Sub(a.PhaseSince) > 2*time.Second && s.position("ground") != "" {
			return s.tell(who, f, s.contact(s.position("ground")))
		}
		if a.Phase != ground.HoldShort || a.Leg+1 >= len(a.Path) {
			continue
		}
		r := ground.Ahead(s.F, a.Path[a.Leg], a.Path[a.Leg+1])
		if r == nil || a.Grants[r.ID] != "" {
			continue
		}
		if s.holdingFor(a) != f.Runway || !f.Departure {
			if s.crossing(who, pos, f, a) {
				return true
			}
			continue
		}
		if s.Stopped() || s.waitsForSlot(f) || s.Surf.Closed(s.pair(f.Runway)) != "" || low != "" || s.patternClose(s.pair(f.Runway)) != "" || s.windOut(f.Type, f.Runway) != "" {
			continue
		}
		at := ""
		if e, end := s.F.Runway(f.Runway); e.Ends[end].Node != a.Path[len(a.Path)-1] {
			if tws := ground.TaxiwaysOf(s.F, a.Path); len(tws) > 0 {
				at = tws[len(tws)-1]
			}
		}
		st := s.runwayState(f.Runway, f.Callsign)
		bad := policy.CheckTakeoff(st, f.CWT, policy.SRS(f.SRS))
		var os []order.Order
		for _, end := range s.toCross(a) {
			o := order.Order{Kind: order.Cross, Runway: end}
			os = append(os, o)
			bad = append(bad, s.review(f, o)...)
			for _, cs := range s.runwayState(end, f.Callsign).Occupied {
				bad = append(bad, policy.Finding{Rule: "cross-traffic", Text: cs + " is on runway " + end})
			}
		}
		if s.elsewhere(f) {
			continue
		}
		beside := s.besideAnother(f)
		if len(bad) == 0 && !beside && s.gap(st) > s.toRoll(a) {
			return s.tell(who, f, append(os, s.withHeading(f, order.Order{Kind: order.Takeoff, Runway: f.Runway, At: at, Wind: wind}))...)
		}
		if s.combined() || len(policy.CheckLineUp(st, true)) > 0 || s.gap(st) < luawMinGap || len(bad) == 0 && !beside ||
			slices.ContainsFunc(bad, func(b policy.Finding) bool { return b.Rule != "same-runway-dep" }) {
			continue
		}
		o := order.Order{Kind: order.LineUp, Runway: f.Runway, At: at}
		if len(st.Arrivals) > 0 && st.Arrivals[0].Seconds < 360 {
			if t := s.flights[st.Arrivals[0].Callsign]; t != nil {
				o.Traffic = "a " + t.Type + " on a " + strconv.Itoa(int(math.Round(t.Miles))) + " mile final"
			}
		}
		return s.tell(who, f, append(os, o)...)
	}
	return false
}

// desk has an AI controller see to handoffs and the phone, which it can do
// while listening to the frequency.
func (s *Session) desk(who string) {
	for _, h := range s.Board.Handoffs {
		if h.State == coord.Offered && s.Board.Staff(h.To) == who && s.Now().Sub(h.At) > 4*time.Second {
			_ = s.Board.Accept(who, h.Callsign)
		}
	}
	talks := slices.ContainsFunc(s.Board.Calls, func(c *coord.Call) bool {
		return c.State == coord.Talking && (s.Board.Staff(c.To) == who || s.Board.Staff(c.From) == who)
	})
	for _, c := range s.Board.Calls {
		if s.Board.Staff(c.To) != who {
			continue
		}
		wait := s.Now().Sub(c.Since)
		switch {
		case c.State == coord.Ringing && wait > 4*time.Second && !talks: // one line at a time
			talks = s.Board.Answer(c.ID, who, s.Now()) == nil
		case c.State == coord.Talking && s.Now().Sub(c.LastHeard()) > s.patience(c):
			out, text := "noted", "roger"
			if other := s.wanted(c); other != "" {
				text = "you have " + s.name(s.Board.Working(c.To)) + ", " + other + " is on another line"
				if s.Board.Resolve(c.ID, who, out, text, s.Now()) == nil {
					s.resolved(c.ID)
				}
				continue
			}
			switch c.Topic {
			case coord.TopicRunway:
				out, text = s.crossingAnswer(c)
			case coord.TopicPointOut:
				out, text = "approved", "point out approved"
			case coord.TopicSpacing:
				out, text = "approved", "approved"
			case coord.TopicRelease:
				out, text = s.releaseAnswer(c)
			}
			if s.Board.Resolve(c.ID, who, out, text+", "+s.name(s.Board.Working(c.To)), s.Now()) == nil {
				s.resolved(c.ID)
			}
		}
	}
}

// kindsCalled are the words that say which position is wanted on the phone.
var kindsCalled = map[string]string{"clearance": "delivery", "delivery": "delivery", "ground": "ground", "tower": "tower", "local": "tower", "approach": "approach", "departure": "approach", "center": "center"}

// wanted returns the name of the position that a caller asked for, if it is not
// the one that has answered: "ground, tower" on the line to clearance.
func (s *Session) wanted(c *coord.Call) string {
	for _, l := range slices.Backward(c.Lines) {
		if l.Who != c.From || IsAI(s.Board.Staff(c.From)) || l.At.Before(c.Since) {
			continue
		}
		for i, w := range strings.FieldsFunc(strings.ToLower(l.Text), func(r rune) bool { return r < 'a' || r > 'z' }) {
			kind := kindsCalled[w]
			if i > 2 {
				break
			} else if kind == "" {
				continue
			}
			for _, p := range s.F.Positions {
				if p.Kind == kind && s.Board.Working(p.ID) != s.Board.Working(c.To) && !slices.ContainsFunc(s.F.Positions, func(q facility.Position) bool {
					return q.Kind == kind && s.Board.Working(q.ID) == s.Board.Working(c.To)
				}) {
					return p.RadioName
				}
			}
			return ""
		}
		return ""
	}
	return ""
}

// patience is how long an AI controller lets the line be silent before it
// answers. A person who called needs a moment to begin talking.
func (s *Session) patience(c *coord.Call) time.Duration {
	if !IsAI(s.Board.Staff(c.From)) && len(c.Lines) < 2 {
		return 15 * time.Second
	}
	return 5 * time.Second
}

func (s *Session) crossingAnswer(c *coord.Call) (outcome, text string) {
	f := s.flights[c.Subject]
	if f == nil {
		return "noted", "roger"
	}
	if a := s.Surf.Get(f.Callsign); a != nil && a.Leg+1 < len(a.Path) {
		if r := ground.Ahead(s.F, a.Path[a.Leg], a.Path[a.Leg+1]); r != nil &&
			len(s.review(f, order.Order{Kind: order.Cross, Runway: s.activeEnd(r)})) > 0 {
			return "denied", "not now, traffic"
		}
	}
	return "approved", "approved"
}
