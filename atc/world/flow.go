package world

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Traffic management: when an airport cannot take what is on its way, flights
// to it are kept on the ground where they are. The names are those of the
// FAA's programs (JO 7210.3, chapter 18, sections on ground stops and ground
// delay programs). How quickly somebody decides on one, how long it lasts and
// how many flights an hour it lets through are the game's guesses.

const (
	Stop    = "ground stop"      // nobody leaves for the airport
	Metered = "ground delay"     // each flight is given a time to take off
	Trail   = "arrival metering" // more room between them, which costs some a few minutes
	exempt  = 1300               // miles; those from farther away are not stopped
	ahead   = 75 * time.Minute   // before it leaves, a flight is given its time
	Window  = 5 * time.Minute    // around that time it may take off
	recover = 50 * time.Minute   // after a stop, during which those that waited are let go one by one
)

// Program is one of them.
type Program struct {
	ID      string    `json:"id"`
	Airport string    `json:"airport"`
	Kind    string    `json:"kind"`
	Reason  string    `json:"reason"`
	From    time.Time `json:"from"`
	Until   time.Time `json:"until"` // what is expected; it can change
	Rate    int       `json:"rate"`  // arrivals an hour, of those in the simulated network
	Last    time.Time `json:"last,omitzero"`
	Flights int       `json:"flights,omitempty"` // that have been given a time
	Held    []string  `json:"held,omitempty"`    // their legs
	Event   uint64    `json:"event"`
	Cause   uint64    `json:"cause,omitempty"`
	Level   int       `json:"level"`
	Over    bool      `json:"over,omitempty"`
}

// Program returns what is in force for flights to an airport, or nil.
func (w *World) Program(airport string) *Program {
	for _, p := range w.Programs {
		if !p.Over && p.Airport == airport {
			return p
		}
	}
	return nil
}

// worst is the trouble that an airport has most of.
func (w *World) worst(airport string) *Trouble {
	_, e := w.severity(airport)
	i := slices.IndexFunc(w.Troubles, func(t *Trouble) bool { return e != 0 && t.Event == e })
	if i < 0 {
		return nil
	}
	return w.Troubles[i]
}

// core are the large airports that the FAA counts as its Core 30. Flights to
// them are metered and given times when the weather is poor. To the others
// there are ground stops when nobody can land, and nothing else: they have
// neither the traffic nor the equipment for more.
var core = strings.Fields("KATL KBOS KBWI KCLT KDCA KDEN KDFW KDTW KEWR KFLL PHNL KIAD KIAH KJFK KLAS KLAX KLGA KMCO KMDW KMEM KMIA KMSP KORD KPHL KPHX KSAN KSEA KSFO KSLC KTPA")

// tight are those of them that get delay programs most, by reputation; no
// figures were looked up.
var tight = strings.Fields("KEWR KLGA KJFK KPHL KBOS KSFO KORD")

func metered(airport string) bool {
	return airport[0] != 'K' || slices.Contains(core, airport) // the test world has other names
}

// flow begins, changes and ends programs as the airports' troubles do.
func (w *World) flow() {
	if w.Quiet {
		return
	}
	for _, id := range sorted(w.Net.Airports) {
		p, t := w.Program(id), w.worst(id)
		level := 0
		if t != nil {
			switch level = t.Severity; {
			case level < 3 && (!metered(id) || w.local(id, w.Now) < 6 || w.local(id, w.Now) > 22):
				level = 0 // nor is there much to meter at night
			case level == 2 && id[0] == 'K':
				// Some airports have no room to spare; the others get by.
				often := 0.2
				if slices.Contains(tight, id) {
					often = 0.6
				}
				if w.rand("needs", t.ID, id).Float64() > often {
					level = 1
				}
			}
			// Somebody has to see that it does not work before it is changed.
			if lag := time.Duration(10+w.rand("lag", t.ID, id).IntN(25)) * time.Minute; w.Now.Sub(t.From) < lag && (p == nil || level > p.Level) {
				continue
			}
		}
		switch {
		case p == nil && level > 0:
			w.program(id, level, t)
		case p == nil:
		case level == p.Level:
			if t != nil && p.Until.Sub(w.Now) < 10*time.Minute && t.To.After(p.Until) {
				p.Until = w.guess(t)
				w.log("flow.extended", p.ID, map[string]string{"airport": id, "kind": p.Kind, "until": zulu(p.Until)}, p.Event)
				w.revise(p)
			}
		case p.Kind == Stop && level < 3:
			w.finish(p)
			if !metered(id) {
				break
			}
			// Everybody who waited wants to come at once, so they are metered.
			n := w.program(id, max(level, 2), &Trouble{Text: "recovery from the ground stop: " + p.Reason, Event: p.Cause, To: w.Now.Add(recover)})
			n.Level = -1 // for as long as it takes, whatever the weather does, unless it gets that bad again
			n.Until = w.Now.Add(recover)
			w.revise(n)
		case p.Level < 0 && level < 3 && p.Until.After(w.Now):
		default:
			w.finish(p)
			if level > 0 {
				w.revise(w.program(id, level, t))
			}
		}
	}
	w.Programs = slices.DeleteFunc(w.Programs, func(p *Program) bool { return p.Over && w.Now.Sub(p.Until) > 24*time.Hour })
}

// guess is until when somebody would say that it lasts. Forecasts are often
// wrong, so a program is extended or ended early.
func (w *World) guess(t *Trouble) time.Time {
	left := t.To.Sub(w.Now).Minutes()
	r := w.rand("forecast", t.ID, w.Now.Unix())
	d := time.Duration(math.Max(30, math.Min(240, left*(0.5+r.Float64())))) * time.Minute
	return w.Now.Add(d.Round(15 * time.Minute))
}

func (w *World) program(airport string, level int, t *Trouble) *Program {
	p := &Program{ID: fmt.Sprintf("FLOW-%s-%s", airport, w.Now.UTC().Format("0601021504")), Airport: airport, Reason: t.Text, From: w.Now, Until: w.guess(t), Cause: t.Event, Level: level}
	p.Kind, p.Rate = Trail, 24
	switch {
	case level >= 3:
		p.Kind, p.Rate = Stop, 0
	case level == 2:
		p.Kind, p.Rate = Metered, 10
	}
	p.Event = w.log("flow.began", p.ID, map[string]string{"airport": airport, "kind": p.Kind, "reason": p.Reason, "until": zulu(p.Until)}, t.Event).Seq
	w.Programs = append(w.Programs, p)
	return p
}

// finish ends a program. Those that wait because of it can go when they are
// ready.
func (w *World) finish(p *Program) {
	p.Over, p.Until = true, w.Now
	e := w.log("flow.ended", p.ID, map[string]string{"airport": p.Airport, "kind": p.Kind, "flights": fmt.Sprint(p.Flights)}, p.Event)
	defer w.held(p, e.Seq)
	for _, id := range sorted(w.Legs) {
		l := w.Legs[id]
		if l.To != p.Airport || l.Slot.IsZero() || l.Status != Scheduled && l.Status != Out {
			continue
		}
		l.Slot = time.Time{}
		if l.Status == Scheduled && l.EstOut.After(w.Now.Add(15*time.Minute)) {
			w.at(l, later(l.SchedOut, w.Now.Add(15*time.Minute)))
			l.ReadyAt = l.EstOut.Add(-3 * time.Minute)
			for i, x := range w.Aircraft[l.Tail].Legs {
				if x == id {
					w.expect(w.Aircraft[l.Tail], i)
				}
			}
		}
	}
}

// revise gives those that have a time a new one, or one to those that have none.
func (w *World) revise(p *Program) {
	for _, id := range sorted(w.Legs) {
		if l := w.Legs[id]; l.To == p.Airport && l.Status == Scheduled && !l.Slot.IsZero() {
			l.Slot = time.Time{}
			w.control(l)
		}
	}
}

// control gives a flight the time at which it may take off, if there is a
// program for where it goes. Its crew and the tower are told; that is why it
// waits at the gate, and not in line at the runway.
func (w *World) control(l *Leg) {
	p := w.Program(l.To)
	if p == nil || !l.Slot.IsZero() || l.Status != Scheduled || l.EstOut.Sub(w.Now) > ahead {
		return
	}
	r := w.rand("slot", l.ID, p.ID, p.Until.Unix())
	off := l.EstOut.Add(w.taxi(l.From, true))
	slot := off
	switch p.Kind {
	case Stop:
		if w.miles(l.From, l.To) > exempt {
			return
		}
		slot = later(off, p.Until.Add(time.Duration(5+r.IntN(25))*time.Minute))
	case Metered:
		slot = off.Add(time.Duration(r.IntN(55)) * time.Minute)
	default:
		if r.IntN(4) > 0 {
			return
		}
		slot = off.Add(time.Duration(3+r.IntN(14)) * time.Minute)
	}
	if p.Rate > 0 {
		slot = later(slot, p.Last.Add(time.Hour/time.Duration(p.Rate)))
		if slot.After(p.Last) {
			p.Last = slot
		}
	}
	slot = slot.Round(time.Minute)
	if !slices.Contains(p.Held, l.ID) {
		p.Flights++
		p.Held = append(p.Held, l.ID)
	}
	l.Slot, l.Held = slot, true
	e := w.log("flow.slot", l.ID, map[string]string{"callsign": l.Callsign, "to": l.To, "at": zulu(slot), "minutes": minutes(slot.Sub(off))}, p.Event)
	if slot.Sub(off) > 2*time.Minute {
		l.Why = e.Seq
		w.at(l, slot.Add(-w.taxi(l.From, true)))
		l.ReadyAt = l.EstOut.Add(-3 * time.Minute)
	}
}

// Missed gives a flight that could not take off in its window a new time.
func (w *World) Missed(id string) {
	l := w.Legs[id]
	if l == nil || l.Slot.IsZero() || w.Now.Before(l.Slot.Add(Window)) {
		return
	}
	was := l.Slot
	l.Slot = time.Time{}
	if w.Program(l.To) == nil {
		return
	}
	l.Slot = w.Now.Add(time.Duration(8+w.rand("again", l.ID, was.Unix()).IntN(14)) * time.Minute).Round(time.Minute)
	w.log("flow.slot", l.ID, map[string]string{"callsign": l.Callsign, "to": l.To, "at": zulu(l.Slot), "missed": zulu(was)}, l.Why)
}

// Advisory says a program in words.
func (p *Program) Advisory() string {
	if p.Kind == Stop {
		return "ground stop for " + p.Airport + " until " + p.Until.UTC().Format("1504") + ", " + p.Reason
	}
	return p.Kind + " program for " + p.Airport + ", " + p.Reason
}
