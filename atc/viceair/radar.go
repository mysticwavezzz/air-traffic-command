package viceair

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	vmath "github.com/mmp/vice/math"
	"github.com/mmp/vice/sim"
	"github.com/mmp/vice/util"

	"github.com/mmp/vice/atc/radio"
)

// The AI radar controller. It accepts handoffs, brings arrivals to a fix on
// the final approach course in a sequence with room between them for the
// tower's departures, clears them for the approach and sends them to the
// tower; it climbs departures, puts them on course and hands them off. It
// works through the commands a person has, one transmission at a time.

// final is the straight part of an approach to a runway.
type final struct {
	runway   string
	approach string // VICE's name for it
	thr      vmath.Point2LL
	course   float64 // true
	gate     string  // the fix where aircraft join
	gateAt   float64 // miles from the threshold
}

// vector is what the controller remembers about an aircraft.
type vector struct {
	since   time.Time // when it came on the frequency
	called  bool
	expect  string // the approach it was told to expect
	alt     int
	heading int
	speed   int
	direct  bool // to the gate
	cleared bool
	course  bool // a departure that has been put on course
	last    time.Time
	want    time.Duration // how much later than it could it should land
	stack   int           // how many are ahead of it that are still being vectored
	again   bool          // it needs a new place in the order
	on      *final        // the approach it was put on
	due     time.Time     // when it could have landed as it came on the frequency
	passed  bool          // another was let past it
	around  bool          // it began again after going around
	left    bool          // it was sent to another frequency
	first   bool          // it needs to land before the others
	via     bool          // it descends on its arrival
	keep    time.Time     // until when a heading for separation stands
}

type radar struct {
	a      *Air
	free   time.Time // when the frequency is
	ai     time.Time // when the AI controller last worked
	finals map[string]*final
	land   string // the runway in use
	known  map[string]*vector
	order  []string // arrivals in landing order
	said   []Exchange
	held   map[string]*holding // arrivals that the center holds
	// delayed is by how much arrivals come later for traffic, and noted how much
	// of it has been reported.
	delayed, noted map[string]time.Duration
	let            time.Time         // when it let the last one go
	space          float64           // miles between arrivals that the tower asked for
	apart          float64           // miles planned for between aircraft
	closed         bool              // no runway can take arrivals
	ps             map[string]*path  // where everybody will be, while deciding
	mine           func(string) bool // whose turn it is; nil if one controller has all
	hears          func(callsign, commands string) string
	again          []repeat
}

// repeat is an instruction that a crew got wrong and is to be given once more.
type repeat struct {
	callsign, commands string
	at                 time.Time
}

// for reports whether an aircraft is for the controller at work now.
func (r *radar) works(callsign string) bool { return r.mine == nil || r.mine(callsign) }

// corrects says again what a crew got wrong.
func (r *radar) corrects() string {
	for i, x := range r.again {
		if r.a.Now().Before(x.at) || !r.works(x.callsign) {
			continue
		}
		r.again = slices.Delete(r.again, i, i+1)
		v := r.known[x.callsign]
		if v == nil {
			return ""
		}
		text, err := r.a.Words(x.callsign, x.commands)
		if err != nil {
			return ""
		}
		reply, _ := r.a.Radar(x.callsign, x.commands)
		text = strings.Replace(text, ", ", ", negative, ", 1)
		r.use(text, reply)
		r.said = append(r.said, Exchange{r.a.Now(), x.callsign, text, reply})
		return x.callsign + " corrected: " + x.commands
	}
	return ""
}

func (r *radar) init(a *Air) {
	*r = radar{a: a, finals: map[string]*final{}, known: map[string]*vector{}, held: map[string]*holding{}, delayed: map[string]time.Duration{}, noted: map[string]time.Duration{}, apart: margin + max(3, a.cfg.Miles)}
	for _, rw := range a.Sim.State.ArrivalRunways {
		if rw.Airport == a.airport {
			if f := r.findFinal(string(rw.Runway.Base())); f != nil {
				r.finals[f.runway] = f
			}
		}
	}
	w := a.Weather()
	wind := func(id string) float64 {
		return float64(w.WindKnots) * math.Cos((float64(w.WindDir)-r.finals[id].course)*math.Pi/180)
	}
	// The arrivals that come in before the session starts go the same way as
	// those after it, so this decides like engine.chooseFlow: with calm wind,
	// the first way that the facility lists.
	ends, most := util.SortedMapKeys(r.finals), math.Inf(-1)
	for _, fl := range a.cfg.Flows {
		of := slices.DeleteFunc(slices.Clone(fl.Arrivals), func(id string) bool { return r.finals[id] == nil })
		if len(of) == 0 {
			continue
		}
		h := math.Inf(1)
		for _, id := range of {
			h = min(h, wind(id))
		}
		if fl.ID == a.cfg.Flow {
			h = math.Inf(1)
		}
		if h > most {
			most, ends = h, of
		}
	}
	best := math.Inf(-1)
	for _, id := range ends {
		if h := wind(id); h > best {
			best, r.land = h, id
		}
	}
}

// findFinal picks an approach to a runway, an ILS if there is one, and the
// fix on it closest to ten miles out.
func (r *radar) findFinal(runway string) *final {
	var best *final
	score := math.Inf(1)
	for _, id := range util.SortedMapKeys(r.a.ap.Approaches) {
		ap := r.a.ap.Approaches[id]
		if string(ap.Runway.Base()) != runway || ap.CirclingOnly {
			continue
		}
		f := final{runway: runway, approach: id, thr: ap.Threshold, course: float64(vmath.Heading2LL(ap.Threshold, ap.OppositeThreshold))}
		for _, wps := range ap.Waypoints {
			for _, wp := range wps {
				x, y := r.place(&f, wp.Location)
				if !av.IsNamedFix(wp.Fix) || math.Abs(y) > 0.4 || x < 6 || x > 14 {
					continue
				}
				s := math.Abs(x - 10)
				if ap.Type != av.ILSApproach {
					s += 2
				}
				if s < score {
					g := f
					g.gate, g.gateAt, score, best = wp.Fix, x, s, &g
				}
			}
		}
	}
	return best
}

// place gives a position as miles out along the extended centerline and
// miles to the right of it, looking out from the threshold.
func (r *radar) place(f *final, p vmath.Point2LL) (x, y float64) {
	nm := r.a.Sim.State.NmPerLongitude
	a, b := vmath.LL2NM(f.thr, nm), vmath.LL2NM(p, nm)
	dx, dy := float64(b[0]-a[0]), float64(b[1]-a[1])
	sin, cos := math.Sincos((f.course + 180) * math.Pi / 180)
	return dx*sin + dy*cos, dx*cos - dy*sin
}

// toward gives the magnetic heading between two placed points, in tens.
func (r *radar) toward(f *final, x, y, tx, ty float64) int {
	h := f.course + 180 + math.Atan2(ty-y, tx-x)*180/math.Pi + float64(r.a.Sim.State.MagneticVariation)
	d := int(round(h, 5))
	return (d%360+360-1)%360 + 1
}

// SetLanding tells the controller which runways arrivals land on.
func (a *Air) SetLanding(runways []string) {
	a.radar.closed = len(runways) == 0
	for _, id := range runways {
		if a.radar.finals[id] != nil {
			a.radar.land = id
			return
		}
	}
}

// use keeps the frequency for what is said one after the other.
func (r *radar) use(texts ...string) {
	r.free = r.a.Now()
	for _, t := range texts {
		if t != "" {
			r.free = r.free.Add(radio.Duration(t) + time.Second)
		}
	}
}

func (r *radar) called(callsign string) {
	if v := r.known[callsign]; v != nil {
		v.called = true
	}
}

// a proposal is something to say.
type proposal struct {
	callsign string
	commands []string
	urgency  int
	plain    bool // the notes follow from the commands
	then     func(*vector)
}

func (r *radar) work() []string {
	now := r.a.Now()
	did := r.handoffs()
	r.watch()
	r.ai = now
	if now.Before(r.free) {
		return did
	}
	if what := r.corrects(); what != "" {
		return append(did, what)
	}
	r.sequence()
	best := r.choose()
	if best == nil {
		return did
	}
	cmds := strings.Join(best.commands, " ")
	text, _ := r.a.Words(best.callsign, cmds)
	notes := *r.known[best.callsign]
	heard := cmds
	if r.hears != nil && cmds != "TO" && cmds != "FC" {
		heard = r.hears(best.callsign, cmds)
	}
	reply, err := r.a.Radar(best.callsign, heard)
	if heard != cmds { // the readback gives it away
		r.again = append(r.again, repeat{best.callsign, cmds, now})
	}
	notes.last, notes.left = now, cmds == "TO" || cmds == "FC"
	if best.plain {
		notes = *r.known[best.callsign]
	}
	*r.known[best.callsign] = notes // best.then keeps them
	r.use(text, reply)
	r.said = append(r.said, Exchange{now, best.callsign, text, reply})
	r.said = r.said[max(0, len(r.said)-40):]
	what := best.callsign + " " + cmds
	if err != nil {
		what += ": " + err.Error()
	}
	best.then(r.known[best.callsign])
	return append(did, what)
}

// choose picks the most urgent thing to say.
func (r *radar) choose() *proposal {
	s, now := r.a.Sim, r.a.Now()
	var best *proposal
	r.ps = r.paths()
	defer func() { r.ps = nil }()
	for _, c := range r.conflicts(r.ps) {
		if p := r.resolve(r.ps, c); p != nil {
			return p // keeping aircraft apart comes first
		}
	}
	for _, cs := range util.SortedMapKeys(r.known) {
		v, ac := r.known[cs], s.Aircraft[av.ADSBCallsign(cs)]
		if ac == nil || !r.works(cs) { // it has just left, or somebody else has it
			continue
		}
		if v.left && now.Sub(v.last) < 30*time.Second {
			continue
		}
		if !v.called && now.Sub(v.since) < 45*time.Second {
			continue
		}
		var p *proposal
		if r.a.cfg.Enroute {
			p = r.enroute(ac, v)
		} else if ac.ArrivalAirport == r.a.airport && !ac.DepartedHere() {
			p = r.arrival(ac, v)
		} else {
			p = r.departure(ac, v)
		}
		if p != nil && (best == nil || p.urgency > best.urgency) {
			p.callsign = cs
			if p = r.checked(r.ps, p); p != nil {
				best = p
			}
		}
	}
	return best
}

func (r *radar) ours(p sim.ControlPosition) bool {
	return r.a.Sim.State.TCWControlsPosition(r.a.tcw, p)
}

// watch keeps the list of aircraft on the frequency.
func (r *radar) watch() {
	for _, cs := range util.SortedMapKeys(r.known) {
		if ac := r.a.Sim.Aircraft[av.ADSBCallsign(cs)]; ac == nil || !r.ours(ac.ControllerFrequency) {
			delete(r.known, cs)
		}
	}
	for cs, ac := range r.a.Sim.Aircraft {
		if r.known[string(cs)] == nil && ac.IsAirborne() && ac.FlightRules == av.FlightRulesIFR && r.ours(ac.ControllerFrequency) {
			// One that comes back from the tower after a go-around starts
			// afresh anyhow; its next clearance is not the one it broke off.
			r.known[string(cs)] = &vector{since: r.a.Now(), around: ac.Instructions.WentAround}
		}
	}
}

// handoffs does what needs no radio: accept what is offered and offer the
// departures that are leaving.
func (r *radar) handoffs() []string {
	s := r.a.Sim
	for _, cs := range util.SortedMapKeys(s.Aircraft) {
		ac := s.Aircraft[cs]
		fp := r.plan(ac)
		if fp == nil || !r.works(string(cs)) {
			continue
		}
		if r.offered(cs, fp) {
			if err := s.AcceptHandoff(r.a.tcw, fp.ACID); err != nil {
				return []string{string(cs) + " accept handoff: " + err.Error()}
			}
			return []string{string(cs) + " handoff accepted"}
		}
		v := r.known[string(cs)]
		if v != nil && v.course && r.ours(fp.TrackingController) && fp.HandoffController == "" && ac.Altitude() > 5500 {
			to := r.next(fp)
			if err := s.HandoffTrack(r.a.tcw, fp.ACID, sim.TCP(to)); err != nil {
				v.course = false // try again after the next instruction
				return []string{string(cs) + " hand off to " + to + ": " + err.Error()}
			}
			return []string{string(cs) + " offered to " + to}
		}
	}
	return nil
}

// leaving returns a departure that is ready for the next sector.
func (r *radar) leaving() string {
	for _, cs := range util.SortedMapKeys(r.known) {
		ac := r.a.Sim.Aircraft[av.ADSBCallsign(cs)]
		if ac == nil || !r.works(cs) {
			continue
		}
		if fp := r.plan(ac); fp != nil && r.known[cs].course && r.ours(fp.TrackingController) && fp.HandoffController == "" && ac.Altitude() > 5500 {
			return cs
		}
	}
	return ""
}

// offered reports whether an aircraft may be taken from another facility. The
// center keeps one that it holds until it has let it go.
func (r *radar) offered(cs av.ADSBCallsign, fp *sim.FlightPlan) bool {
	return fp != nil && r.held[string(cs)] == nil && fp.HandoffController != "" && r.ours(fp.HandoffController) && !r.ours(fp.TrackingController)
}

// Offered returns the aircraft that other facilities hand to this one.
func (a *Air) Offered() []string {
	var out []string
	for _, cs := range util.SortedMapKeys(a.Sim.Aircraft) {
		if a.radar.offered(cs, a.radar.plan(a.Sim.Aircraft[cs])) {
			out = append(out, string(cs))
		}
	}
	return out
}

func (a *Air) flightPlan(callsign string) (*sim.FlightPlan, error) {
	if ac := a.Sim.Aircraft[av.ADSBCallsign(callsign)]; ac != nil {
		if fp := a.radar.plan(ac); fp != nil {
			return fp, nil
		}
	}
	return nil, fmt.Errorf("%s has no flight plan", callsign)
}

// Accept takes a handoff from another facility.
func (a *Air) Accept(callsign string) error {
	fp, err := a.flightPlan(callsign)
	if err != nil {
		return err
	}
	return a.Sim.AcceptHandoff(a.tcw, fp.ACID)
}

// HandOff offers an aircraft to the sector that it goes to next.
func (a *Air) HandOff(callsign string) (string, error) {
	fp, err := a.flightPlan(callsign)
	if err != nil {
		return "", err
	}
	if !a.radar.ours(fp.TrackingController) {
		return "", fmt.Errorf("%s is not yours to hand off", callsign)
	}
	to := a.radar.next(fp)
	return to, a.Sim.HandoffTrack(a.tcw, fp.ACID, sim.TCP(to))
}

// next is the sector a departure goes to.
func (r *radar) next(fp *sim.FlightPlan) string {
	if r.a.cfg.Enroute {
		if to := r.neighbor(fp); to != "" {
			return to
		}
		if to := r.a.cfg.Next[string(fp.ArrivalAirport)]; to != "" {
			return to
		}
		return r.a.cfg.Next[""]
	}
	fa := &r.a.Sim.State.FacilityAdaptation
	if to, ok := fa.AirspaceAwarenessController("2", fp); ok {
		return to
	}
	return r.a.cfg.Next[""]
}

// sequence keeps the landing order and works out how much each arrival has
// to lose. An arrival gets its place when it comes on the frequency, by how
// soon it could land, and keeps it; one that goes around gets a new one.
func (r *radar) sequence() {
	if r.a.cfg.Enroute {
		return
	}
	f := r.finals[r.land]
	if f == nil {
		return
	}
	in := map[string]bool{}
	etas := map[string]time.Duration{}
	for cs, ac := range r.a.Sim.Aircraft {
		v := r.known[string(cs)]
		if ac.ArrivalAirport != r.a.airport || !ac.IsAirborne() || ac.FlightRules != av.FlightRulesIFR || v == nil && !ac.OnTowerFrequency() {
			continue
		}
		if v == nil && ac.Instructions.WentAround {
			continue // it gets a new place when it is back on this frequency
		}
		in[string(cs)] = true
		own := f
		if v != nil && v.on != nil {
			own = v.on
		}
		etas[string(cs)] = r.eta(own, ac, v == nil || v.direct || v.cleared)
	}
	r.order = slices.DeleteFunc(r.order, func(cs string) bool { return !in[cs] || r.known[cs] != nil && r.known[cs].again })
	for _, cs := range util.SortedMapKeys(in) {
		if v := r.known[cs]; v != nil {
			v.again = false
		}
		if slices.Contains(r.order, cs) {
			continue
		}
		due := r.a.Now().Add(etas[cs])
		if v := r.known[cs]; v != nil {
			v.due = due
		}
		at := len(r.order)
		for at > 0 {
			me := r.known[cs]
			if v := r.known[r.order[at-1]]; v == nil || v.direct || v.cleared || !v.due.After(due.Add(20*time.Second)) && (me == nil || !me.first) {
				break
			}
			at--
		}
		r.order = slices.Insert(r.order, at, cs)
	}
	for i := 1; i < len(r.order); i++ {
		// Somebody who turns out to be much quicker goes first, but nobody is
		// passed twice.
		a, b := r.known[r.order[i-1]], r.known[r.order[i]]
		if a != nil && b != nil && !a.passed && !a.direct && !a.cleared && !b.direct && !b.cleared &&
			!a.first && (b.first || etas[r.order[i]]+3*time.Minute < etas[r.order[i-1]]) {
			r.order[i-1], r.order[i] = r.order[i], r.order[i-1]
			a.passed = true
		}
	}
	var slot time.Duration
	n := 0
	for i, cs := range r.order {
		at := etas[cs]
		if i > 0 {
			nm := max(5.5, r.space, wakeMiles(r.a.Sim.Aircraft[av.ADSBCallsign(r.order[i-1])].CWT(), r.a.Sim.Aircraft[av.ADSBCallsign(cs)].CWT())+0.5)
			at = max(at, slot+time.Duration(nm/145*3600)*time.Second)
		}
		slot = at
		if v := r.known[cs]; v != nil {
			v.want = at - etas[cs]
			if !v.direct && !v.cleared {
				v.stack = n
				n++
			}
		}
	}
}

// eta estimates how long an arrival needs to the runway if nothing is in
// its way. committed means that it is on its way to the gate or past it.
func (r *radar) eta(f *final, ac *sim.Aircraft, committed bool) time.Duration {
	x, y := r.place(f, ac.Position())
	app := 145.0
	if v := float64(db.DB.AircraftPerformance[ac.AircraftType].Speed.Landing); v > 60 {
		app = min(155, v+12)
	}
	if x < f.gateAt && (committed || math.Abs(y) < 1.5) && x > -1 {
		return time.Duration(max(0, x) / app * 3600 * float64(time.Second)) // on final already
	}
	tx, ty := f.gateAt, 0.0
	lead := math.Hypot(x-tx, y)
	if x < f.gateAt+1 && !committed { // by the downwind
		tx, ty = f.gateAt+1, 4.5
		if y < 0 {
			ty = -ty
		}
		lead = math.Hypot(tx-x, max(0, 4.5-math.Abs(y))) + 5
	}
	cruise := min(205, max(120, float64(ac.GS())))
	turning := float64(turn(r.toward(f, x, y, tx, ty), int(ac.Heading()))) / 4 // seconds more than flying straight
	return time.Duration((lead/cruise*3600 + f.gateAt/(app+8)*3600 + turning) * float64(time.Second))
}

func (r *radar) arrival(ac *sim.Aircraft, v *vector) *proposal {
	f, now := r.finals[r.land], r.a.Now()
	if f == nil {
		return nil
	}
	if v.on != nil && (v.direct || v.cleared) {
		f = v.on // whatever has become of the runway in use
	}
	x, y := r.place(f, ac.Position())
	alt := float64(ac.Altitude())
	if ac.Instructions.WentAround && v.cleared && !v.around {
		*v = vector{since: v.since, called: v.called, expect: v.expect, again: true, around: true, first: v.first} // start again, once
	}
	if v.expect != f.approach && !v.cleared && !v.direct {
		a := r.level(ac, r.descendTo(f, x, v))
		return &proposal{commands: append([]string{"E" + f.approach}, r.altitude(ac, a)...), urgency: 5, then: func(v *vector) {
			v.expect, v.alt, v.last = f.approach, a, now
		}}
	}
	if v.cleared {
		if ap := ac.Nav.Approach; ap.PassedApproachFix || math.Abs(y) < 0.4 {
			if d := math.Hypot(x, y); d < f.gateAt+2 {
				return &proposal{commands: []string{"TO"}, urgency: 9, then: func(*vector) {}}
			}
		}
		return nil
	}
	toGate := math.Hypot(x-f.gateAt, y)
	if v.direct {
		if v.want > 70*time.Second && toGate > 4 || x < f.gateAt+0.5 || alt > 4600+350*toGate {
			v.direct, v.on, v.heading, v.last = false, nil, 0, time.Time{} // it does not fit
			return r.arrival(ac, v)
		}
		if spd := 170; v.want > 20*time.Second && (v.speed == 0 || v.speed > spd) && ac.IAS() > float32(spd)+5 {
			return &proposal{commands: []string{fmt.Sprintf("S%d", spd)}, urgency: 7, then: func(v *vector) { v.speed, v.last = spd, now }}
		}
		if toGate < 8 && alt < 4600 {
			return &proposal{commands: []string{"CSI" + f.approach}, urgency: 8, then: func(v *vector) { v.cleared, v.last = true, now }}
		}
		if a := r.level(ac, 3000); a < v.alt && now.Sub(v.last) > 15*time.Second {
			return &proposal{commands: r.altitude(ac, a), urgency: 6, then: func(v *vector) { v.alt, v.last = a, now }}
		}
		return nil
	}
	if now.Sub(v.last) < 12*time.Second || now.Before(v.keep) {
		return nil
	}
	var cmds []string
	urgency := 3
	set := *v
	far := toGate > 34
	switch {
	case far && v.heading == 0 && v.want < 3*time.Minute:
		// It stays on its own navigation until it is closer.
	case x > f.gateAt+1 && v.want < 25*time.Second && (toGate > 3 || math.Abs(y) < 2) && alt < 3400+300*toGate:
		cmds = append(cmds, "D"+f.gate)
		set.direct, set.on, set.heading, urgency = true, f, 0, 7
		if v.speed == 0 || v.speed > 190 && toGate < 12 {
			set.speed = 190
			cmds = append(cmds, "S190")
		}
	default:
		side := 1.0
		if y < 0 {
			side = -1
		}
		var h int
		switch {
		case x < f.gateAt+1:
			if math.Abs(y) > 3.5 && x > -4 {
				h = r.toward(f, x, y, x+8, side*max(5, math.Abs(y))) // downwind
			} else {
				h = r.toward(f, x, y, max(2, x+4), side*5.5)
			}
		case x > f.gateAt+14:
			// Zigzag either side of the direct course.
			to := math.Atan2(-y, f.gateAt-x) + side*0.9
			if math.Abs(y) > 14 {
				to = math.Atan2(-y, f.gateAt-x) - side*0.9
			}
			h = r.toward(f, x, y, x+10*math.Cos(to), y+10*math.Sin(to))
			if v.heading != 0 && now.Sub(v.last) < 50*time.Second {
				h = v.heading
			}
		default:
			h = r.toward(f, x, y, x+8, side*max(5, math.Abs(y))) // extend outbound
		}
		if v.heading == 0 || turn(h, v.heading) > 14 {
			cmds = append(cmds, fmt.Sprintf("H%03d", h))
			set.heading = h
			urgency = 6
		}
	}
	if spd := 210; v.speed == 0 && toGate < 30 && ac.IAS() > 215 {
		cmds = append(cmds, fmt.Sprintf("S%d", spd))
		set.speed = spd
	}
	if a := r.level(ac, r.descendTo(f, x, &set)); a < v.alt || v.alt == 0 && a < int(alt)-300 {
		cmds = append(cmds, r.altitude(ac, a)...)
		set.alt = a
	}
	if len(cmds) == 0 {
		return nil
	}
	set.last = now
	return &proposal{commands: cmds, urgency: urgency, then: func(v *vector) { *v = set }}
}

func turn(a, b int) int {
	d := (a - b + 540) % 360
	return max(d-180, 180-d)
}

// descendTo is the altitude an arrival may have by where it is. Those being
// vectored are stacked in landing order, and stay above the departures until
// they are on the arrival side of the airport.
func (r *radar) descendTo(f *final, x float64, v *vector) int {
	if v.direct {
		return 3000
	}
	a := 4000 + 1000*min(v.stack, 7)
	if x < 1 {
		a = max(a, 6000)
	}
	return a
}

func (r *radar) altitude(ac *sim.Aircraft, a int) []string {
	if a == 0 {
		return nil
	}
	c := "D"
	if float32(a) > ac.Altitude() {
		c = "C"
	}
	return []string{fmt.Sprintf("%s%d", c, a/100)}
}

// span is the altitudes an aircraft may be at from now on.
func span(ac *sim.Aircraft) (lo, hi float64) {
	lo = float64(ac.Altitude())
	hi = lo
	switch a := ac.Nav.Altitude; {
	case a.Assigned != nil:
		lo, hi = min(lo, float64(*a.Assigned)), max(hi, float64(*a.Assigned))
	case ac.DepartedHere():
		hi = max(hi, 5000)
	default:
		lo = min(lo, 4000) // descending on a published arrival
	}
	return lo, hi
}

// level returns the altitude closest to want that the aircraft can go to
// without passing through one that somebody near its path may use. It
// returns 0 if it should stay as it is.
func (r *radar) level(ac *sim.Aircraft, want int) int {
	alt := int(ac.Altitude())
	step := 1000
	if want > alt {
		step = -1000
	}
	for l := want; (l-alt)*step < 0; l += step {
		if r.clear(ac, l) {
			return l
		}
	}
	return max(want, int(round(float64(alt), 1000)))
}

// clear says whether an aircraft can go to a level without coming too close
// to anybody on the way.
func (r *radar) clear(ac *sim.Aircraft, level int) bool {
	ps := r.ps
	if ps == nil {
		ps = r.paths()
	}
	first, _ := r.tried(ps, string(ac.ADSBCallsign), r.altitude(ac, level)...)
	return first > ahead
}

func (r *radar) departure(ac *sim.Aircraft, v *vector) *proposal {
	now := r.a.Now()
	fp := r.plan(ac)
	if fp == nil {
		return nil
	}
	if !r.ours(fp.TrackingController) {
		return &proposal{commands: []string{"FC"}, urgency: 4, then: func(v *vector) { v.last = now }}
	}
	if !v.last.IsZero() && now.Sub(v.last) < 15*time.Second || now.Before(v.keep) {
		return nil
	}
	if !ac.DepartedHere() { // it passes through
		if !v.course && r.miles(ac) < 25 {
			v.course = true
		}
		return nil
	}
	set := *v
	var cmds []string
	if top := min(11000, ac.CruiseAltitude); v.alt < top {
		if a := r.level(ac, top); a > v.alt && a > int(ac.Altitude()) {
			cmds, set.alt = append(cmds, r.altitude(ac, a)...), a
		}
	}
	if !v.course && ac.Altitude() > 2000 {
		if fix := r.onCourse(ac); fix != "" {
			cmds = append(cmds, "D"+fix)
		}
		set.course = true
	}
	if len(cmds) == 0 {
		return nil
	}
	set.last = now
	return &proposal{commands: cmds, urgency: 4, then: func(v *vector) { *v = set }}
}

// onCourse returns the fix over which a departure leaves the airspace, if it
// still has to fly to it.
func (r *radar) onCourse(ac *sim.Aircraft) string {
	exit := string(ac.Exit.Base())
	for _, wp := range ac.Nav.Waypoints {
		if wp.Fix == exit {
			return exit
		}
	}
	return ""
}

func (r *radar) plan(ac *sim.Aircraft) *sim.FlightPlan {
	return r.a.Sim.SurfaceFlightPlan(ac.ADSBCallsign)
}

func wakeMiles(ahead, behind string) float64 {
	return float64(av.CWTApproachSeparation(ahead, behind, false))
}
