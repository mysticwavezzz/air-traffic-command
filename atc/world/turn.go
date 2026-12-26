package world

import (
	"slices"
	"strings"
	"time"
)

// What happens to an aircraft at the gate between two legs. Only the times of
// the leg and what goes wrong are kept; the steps follow from them. The
// lengths are the game's own, not those of any airline.

// Kind is what an operator does, which decides how its aircraft are prepared.
type Kind string

const (
	Mainline   Kind = "mainline"
	Regional   Kind = "regional"
	Cargo      Kind = "cargo"
	Business   Kind = "business"
	Private    Kind = "private"
	School     Kind = "school"
	Helicopter Kind = "helicopter"
	Military   Kind = "military"
	Special    Kind = "special" // hospital, survey and the like
)

var operators = map[Kind][]string{
	Regional: {"EDV", "UCA", "ASQ", "GJS", "ENY", "JIA", "SKW", "PDT", "QXE", "ASH", "RPA", "AWI", "KAP", "TCF", "LOF", "CPZ"},
	Cargo:    {"FDX", "UPS", "GTI", "ABX", "ATN", "CKS", "WGN", "MTN", "WIG", "PCM", "CSQ", "AMF", "SNC", "CFS", "BXR"},
	Business: {"EJA", "LXJ", "JTL", "WUP", "XOJ", "TWY", "XSR", "VJA", "EJM", "JRE", "GAJ"},
	Military: {"RCH", "PAT", "SAM", "CNV", "VENUS", "EVAC", "REACH", "NAVY", "SPAR"},
	Special:  {"LN", "MEDEVAC", "CMD", "LFG"},
	School:   {"ERU", "UND", "LBQ"},
}

var types = map[Kind][]string{
	Helicopter: {"A109", "A139", "AS50", "AS65", "B06", "B407", "B412", "B429", "EC30", "EC35", "EC45", "H60", "R22", "R44", "S76", "UH1"},
	Business:   {"C25A", "C25B", "C25C", "C500", "C510", "C525", "C550", "C560", "C56X", "C650", "C680", "C68A", "C700", "C750", "CL30", "CL35", "CL60", "E50P", "E55P", "F2TH", "F900", "FA50", "FA7X", "GALX", "GLEX", "GLF4", "GLF5", "GLF6", "H25B", "LJ35", "LJ45", "LJ60", "LJ75", "PC12", "PC24", "BE20", "B350", "BE40"},
}

// KindOf says what kind of operator flies an aircraft, by its code and type.
func KindOf(airline, typ string) Kind {
	if slices.Contains(types[Helicopter], typ) {
		return Helicopter
	}
	for _, k := range []Kind{Regional, Cargo, Business, Military, Special, School} {
		if slices.Contains(operators[k], airline) {
			return k
		}
	}
	if airline == "N" || airline == "" {
		if slices.Contains(types[Business], typ) {
			return Business
		}
		return Private
	}
	return Mainline
}

// Snag is what goes wrong with a turnaround. Nobody knows of it before At.
type Snag struct {
	What    string    `json:"what"`
	Minutes int       `json:"minutes"`
	At      time.Time `json:"at"`
	Event   uint64    `json:"event,omitempty"` // once it is known
	Queue   bool      `json:"queue,omitempty"` // because others needed the same people or equipment
}

// Act is one step of a turnaround.
type Act struct {
	What string    `json:"what"`
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	Snag bool      `json:"snag,omitempty"` // it takes longer than it should
}

// step is where an act lies: from the arrival on if after is set, or else
// back from the time that the aircraft leaves. The numbers are shares of the
// least turnaround.
type step struct {
	what     string
	after    bool
	from, to float64
}

var (
	carrier = []step{{"deplaning", true, 0, .25}, {"unloading bags", true, .05, .35}, {"cleaning", true, .25, .45}, {"catering", true, .2, .5}, {"flight planning", false, -.8, -.4},
		{"crew preparation", false, -.7, -.25}, {"fueling", false, -.62, -.3}, {"boarding", false, -.6, -.1}, {"loading bags", false, -.5, -.12}, {"closing doors", false, -.1, -.05}}
	freight = []step{{"unloading", true, 0, .45}, {"flight planning", false, -.8, -.4}, {"fueling", false, -.6, -.3}, {"loading", false, -.55, -.1}, {"crew preparation", false, -.5, -.15}, {"closing doors", false, -.1, -.05}}
	charter = []step{{"passengers leaving", true, 0, .1}, {"cleaning", true, .1, .3}, {"fueling", false, -.9, -.6}, {"flight planning", false, -.8, -.4}, {"crew preparation", false, -.6, -.2}, {"passengers boarding", false, -.2, -.07}}
	alone   = []step{{"securing", true, 0, .1}, {"fueling", false, -.9, -.6}, {"flight planning", false, -.8, -.5}, {"preflight inspection", false, -.5, -.1}}
)

func steps(k Kind) []step {
	switch k {
	case Mainline, Regional:
		return carrier
	case Cargo:
		return freight
	case Business:
		return charter
	}
	return alone
}

// risk is something that can go wrong, how often, and for how many minutes.
type risk struct {
	what, act   string
	p           float64
	least, most int
}

var risks = map[bool][]risk{ // whether it is an airline that carries people
	true: {
		{"late passengers", "boarding", .035, 4, 15}, {"waiting for connecting passengers", "boarding", .025, 6, 20}, {"baggage loading", "loading bags", .035, 5, 18},
		{"catering", "catering", .012, 5, 15}, {"cabin cleaning", "cleaning", .012, 4, 12}, {"fuel truck late", "fueling", .025, 6, 18},
		{"maintenance", "crew preparation", .035, 15, 110}, {"crew late from another flight", "crew preparation", .02, 8, 45}, {"dispatch paperwork", "flight planning", .02, 5, 16}},
	false: {
		{"loading", "loading", .04, 5, 25}, {"passengers late", "passengers boarding", .04, 5, 40}, {"fuel truck late", "fueling", .03, 6, 18},
		{"maintenance", "preflight inspection", .035, 15, 90}, {"maintenance", "crew preparation", .035, 15, 90}, {"flight plan refiled", "flight planning", .025, 5, 15}},
}

// checkAt is how long before it leaves the preparation of a leg is drawn up.
const checkAt = 50 * time.Minute

// Turn returns the steps before a leg leaves, or none while its aircraft is
// still on the way. Those before now happened; the others are expected.
func (w *World) Turn(l *Leg) []Act {
	a := w.Aircraft[l.Tail]
	if a == nil || l.Status == Cancelled {
		return nil
	}
	need := Turnaround(a.Type)
	at := func(t time.Time, share float64) time.Time {
		return t.Add(time.Duration(share * float64(need))).Round(time.Minute)
	}
	in := w.before(l)
	var acts []Act
	for _, s := range steps(KindOf(l.Airline, a.Type)) {
		if s.after && in == nil {
			continue // it stood here overnight
		}
		base := l.EstOut
		if s.after {
			base = in.EstIn
		}
		x := Act{What: s.what, From: at(base, s.from), To: at(base, s.to)}
		if g := l.Snag; g != nil && g.Event != 0 && w.stalls(l, g.What) == s.what {
			x.Snag = true
			if s.after {
				x.To = x.To.Add(time.Duration(g.Minutes) * time.Minute)
			} else {
				x.From = x.From.Add(-time.Duration(g.Minutes) * time.Minute)
			}
		}
		acts = append(acts, x)
	}
	slices.SortStableFunc(acts, func(a, b Act) int { return a.From.Compare(b.From) })
	return acts
}

func (w *World) stalls(l *Leg, what string) string {
	k := KindOf(l.Airline, w.Aircraft[l.Tail].Type)
	for _, r := range risks[k == Mainline || k == Regional] {
		if r.what == what && slices.ContainsFunc(steps(k), func(s step) bool { return s.what == r.act }) {
			return r.act
		}
	}
	return ""
}

// Stage says in words how far a leg has got.
func (w *World) Stage(l *Leg, now time.Time) string {
	switch l.Status {
	case Cancelled:
		return "cancelled"
	case Out:
		return "taxiing out"
	case Off:
		return "in the air"
	case On:
		return "taxiing in"
	case In:
		return "arrived"
	}
	if in := w.before(l); in != nil && in.Status != In {
		return "aircraft inbound"
	}
	stage := "scheduled"
	for _, x := range w.Turn(l) {
		if !now.Before(x.From) && now.Before(x.To) {
			stage = x.What
		}
	}
	if !now.Before(l.Ready()) {
		return "ready to push"
	}
	if stage == "scheduled" && l.EstOut.Sub(now) < 90*time.Minute {
		stage = "at the gate"
	}
	return stage
}

// Ready is when the doors are closed and the crew can leave.
func (l *Leg) Ready() time.Time {
	if !l.ReadyAt.IsZero() {
		return l.ReadyAt
	}
	return l.EstOut.Add(-3 * time.Minute)
}

// prepare draws what goes wrong with a leg shortly before it leaves, and has
// it known when its time comes. It reports whether the leg leaves later.
func (w *World) prepare(l *Leg) bool {
	if w.Quiet || l.Status != Scheduled {
		return false
	}
	w.control(l)
	if !l.Checked && l.EstOut.Sub(w.Now) <= checkAt {
		l.Checked = true
		w.draw(l)
	}
	g := l.Snag
	if g == nil || g.Event != 0 || g.At.After(w.Now) {
		return false
	}
	g.Event = w.log("turn.snag", l.ID, map[string]string{"callsign": l.Callsign, "at": l.From, "what": g.What, "minutes": minutes(time.Duration(g.Minutes) * time.Minute)}, l.Why).Seq
	l.Why = g.Event
	out := later(l.EstOut, l.SchedOut).Add(time.Duration(g.Minutes) * time.Minute)
	if !l.Slot.IsZero() { // it waits at the gate anyway, and is worked on meanwhile
		out = later(l.EstOut, l.SchedOut.Add(time.Duration(g.Minutes)*time.Minute))
	}
	w.at(l, out)
	l.ReadyAt = l.EstOut.Add(-3 * time.Minute)
	return true
}

func (w *World) draw(l *Leg) {
	r := w.rand("turn", l.ID)
	k := KindOf(l.Airline, w.Aircraft[l.Tail].Type)
	scale := 1.0
	if w.Net.Late > 0 {
		scale = max(.5, min(1.6, w.Net.Late/.2))
	}
	set := func(what string, least, most int) {
		m := least + int(float64(most-least)*r.Float64()*r.Float64()) // short ones are more common
		l.Snag = &Snag{What: what, Minutes: m, At: w.Now.Add(time.Duration(r.IntN(40)) * time.Minute)}
	}
	if s, _ := w.severity(l.From); s > 0 && w.icy(l.From) && r.IntN(5) < 3 {
		m := w.deicing(l)
		l.Snag = &Snag{What: "deicing", Minutes: m, At: w.Now.Add(time.Duration(r.IntN(40)) * time.Minute)}
		return
	}
	if what, m := w.waits(l); m > 2 {
		l.Snag = &Snag{What: what, Minutes: m, At: w.Now.Add(time.Duration(5+r.IntN(35)) * time.Minute), Queue: true}
		return
	}
	p := r.Float64() / scale
	for _, x := range risks[k == Mainline || k == Regional] {
		if w.stalls(l, x.what) != x.act {
			continue
		}
		if p -= x.p; p < 0 {
			set(x.what, x.least, x.most)
			return
		}
	}
	// With everybody aboard, some leave a few minutes early.
	if r.IntN(4) == 0 && l.EstOut.Equal(l.SchedOut) {
		if in := w.before(l); in == nil || !l.SchedOut.Add(-Tick-Turnaround(w.Aircraft[l.Tail].Type)).Before(in.EstIn) {
			l.Early = time.Duration(1+r.IntN(5)) * time.Minute
			w.at(l, l.SchedOut.Add(-l.Early))
		}
	}
}

// icy says whether what troubles an airport is snow or ice.
func (w *World) icy(airport string) bool {
	for _, t := range w.Troubles {
		if t.Event != 0 && !t.Over && w.covers(t, airport) && (strings.Contains(t.Text, "snow") || strings.Contains(t.Text, "freezing") || strings.Contains(t.Text, "winter")) {
			return true
		}
	}
	return false
}

// LeftGate is reported when a leg that a session flies is pushed back.
func (w *World) LeftGate(id string, at time.Time) {
	l := w.Legs[id]
	if l == nil || !l.Live || l.Status != Scheduled {
		return
	}
	l.Status, l.Attempts = Out, l.Attempts+1
	w.at(l, at)
	l.ActOut = at
	w.log("leg.pushed", l.ID, map[string]string{"callsign": l.Callsign, "attempt": minutes(time.Duration(l.Attempts) * time.Minute), "late": minutes(at.Sub(l.SchedOut))}, l.Why)
}

// Returned is reported when a leg comes back to the gate without having
// flown. It is the same flight, which tries again.
func (w *World) Returned(id, why string, wait time.Duration, at time.Time) {
	l := w.Legs[id]
	if l == nil || !l.Live || l.Status != Out {
		return
	}
	e := w.log("leg.returned", l.ID, map[string]string{"callsign": l.Callsign, "at": l.From, "reason": why, "minutes": minutes(wait)}, l.Why)
	l.Status, l.ActOut, l.Why = Scheduled, time.Time{}, e.Seq
	w.at(l, at.Add(wait))
	l.ReadyAt = l.EstOut.Add(-3 * time.Minute)
}

// Because says in words why a leg is late, from what is behind it.
func (w *World) Because(l *Leg) string {
	seq := l.Why
	for range 12 {
		e, ok := w.Log.Get(seq)
		if !ok {
			return ""
		}
		switch e.Type {
		case "turn.snag":
			if e.Entity == l.ID {
				return e.Data["what"]
			}
			return "late inbound aircraft: " + e.Data["what"]
		case "flow.slot":
			if len(e.Causes) == 0 {
				return "traffic management"
			}
		case "flow.began":
			return e.Data["kind"] + " for " + e.Data["airport"] + ": " + e.Data["reason"]
		case "trouble.began":
			return e.Data["text"]
		case "crew.timed_out":
			return "crew out of duty time"
		case "leg.returned":
			return "returned to the gate: " + e.Data["reason"]
		case "leg.diverted":
			return "diversion"
		case "dispatch.swap":
			return "aircraft changed"
		}
		if len(e.Causes) == 0 {
			if e.Type == "leg.in" {
				return "late inbound aircraft"
			}
			return ""
		}
		seq = e.Causes[0]
	}
	return ""
}
