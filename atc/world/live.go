package world

import (
	"fmt"
	"slices"
	"time"

	"github.com/mmp/vice/atc/event"
)

// While a session runs, it flies the legs at the home airport and tells the
// world how they went.

// Coming returns the flights on their way to the home airport that land
// before a time and that no session flies yet.
func (w *World) Coming(before time.Time) []*Leg {
	return w.legsWhere(func(l *Leg) bool {
		return l.To == w.Net.Home && l.Status == Off && l.EstOn.Before(before)
	}, func(l *Leg) time.Time { return l.EstOn })
}

// Leaving returns the flights that are to leave the home airport before a
// time and whose aircraft is there.
func (w *World) Leaving(before time.Time) []*Leg {
	return w.legsWhere(func(l *Leg) bool {
		return l.From == w.Net.Home && l.Status == Scheduled && l.EstOut.Before(before) && w.there(l)
	}, func(l *Leg) time.Time { return l.EstOut })
}

func (w *World) legsWhere(ok func(*Leg) bool, key func(*Leg) time.Time) []*Leg {
	var out []*Leg
	for _, id := range sorted(w.Legs) {
		if l := w.Legs[id]; !l.Live && ok(l) {
			out = append(out, l)
		}
	}
	slices.SortStableFunc(out, func(a, b *Leg) int { return key(a).Compare(key(b)) })
	return out
}

// there says whether the aircraft of a leg has finished what comes before.
func (w *World) there(l *Leg) bool {
	for _, id := range w.Aircraft[l.Tail].Legs {
		if id == l.ID {
			return true
		}
		if !w.Legs[id].done() {
			return false
		}
	}
	return false
}

// Take gives a leg to the session.
func (w *World) Take(id string) error {
	l := w.Legs[id]
	if l == nil || l.done() || l.Live {
		return fmt.Errorf("leg %s cannot be taken", id)
	}
	l.Live = true
	if c := w.Crews[l.Crew]; c != nil && c.Start.IsZero() {
		c.Start = l.EstOut.Add(-reporting)
	}
	if c := w.Crews[l.Crew]; c != nil {
		c.Visits++
	}
	return nil
}

// Departed is reported when a leg took off.
func (w *World) Departed(id string, at time.Time, causes ...uint64) {
	l := w.Legs[id]
	if l == nil || !l.Live {
		return
	}
	pushed := l.Status == Out
	l.Status, l.EstOff, l.Live, l.ActOff = Off, at, false, at
	if !pushed && l.EstOut.Add(5*time.Minute).After(at) {
		l.EstOut = at.Add(-5 * time.Minute)
		if i := w.before(l); i != nil && l.EstOut.Before(i.EstIn) {
			l.EstOut = i.EstIn
		}
	}
	if !pushed {
		l.ActOut = l.EstOut
	}
	l.EstOn = at.Add(w.air(l.From, l.To))
	l.EstIn = l.EstOn.Add(w.taxi(l.To, false))
	w.Aircraft[l.Tail].At = l.To
	w.log("leg.out", l.ID, map[string]string{"callsign": l.Callsign, "from": l.From, "to": l.To, "tail": l.Tail, "crew": l.Crew, "session": "true",
		"late": minutes(l.EstOut.Sub(l.SchedOut))}, append(causes, l.Why)...)
}

func (w *World) before(l *Leg) *Leg {
	var last *Leg
	for _, id := range w.Aircraft[l.Tail].Legs {
		if id == l.ID {
			return last
		}
		if w.Legs[id].Status != Cancelled {
			last = w.Legs[id]
		}
	}
	return nil
}

// Landed is reported when a leg landed.
func (w *World) Landed(id string, at time.Time) {
	if l := w.Legs[id]; l != nil && l.Live {
		l.Status, l.EstOn, l.ActOn = On, at, at
		if l.EstIn.Before(at) {
			l.EstIn = at
		}
	}
}

// Diverted is reported when a leg that a session flies goes to another airport.
// From then on the world flies it.
func (w *World) Diverted(id, to, reason string, at time.Time) {
	l := w.Legs[id]
	if l == nil || !l.Live || l.done() || l.Diverted != "" || !w.has(to) {
		return
	}
	l.Live, l.Status = false, Off
	_, cause := w.severity(l.To)
	w.goElsewhere(w.Aircraft[l.Tail], l, to, reason, cause)
}

// Parked is reported when the aircraft of a leg is at its stand.
func (w *World) Parked(id string, at time.Time) {
	l := w.Legs[id]
	if l == nil || !l.Live {
		return
	}
	a := w.Aircraft[l.Tail]
	l.Live, l.EstIn = false, at
	if l.EstOn.After(at) {
		l.EstOn = at
	}
	w.arrive(a, slices.Index(a.Legs, id))
}

// Release takes back what the session was still flying, when it ends. The
// flights go on as if somebody else had taken over.
func (w *World) Release() {
	for _, id := range sorted(w.Legs) {
		l := w.Legs[id]
		if !l.Live {
			continue
		}
		l.Live = false
		switch l.Status {
		case Scheduled:
			w.at(l, later(l.EstOut, w.Now.Add(Tick)))
		case Out:
			l.EstOff = later(l.EstOff, w.Now.Add(Tick))
			l.EstOn = later(l.EstOn, l.EstOff.Add(w.air(l.From, l.To)))
			l.EstIn = l.EstOn.Add(w.taxi(l.To, false))
		case Off:
			l.EstOn = later(l.EstOn, w.Now.Add(Tick))
			l.EstIn = l.EstOn.Add(taxiIn)
		case On:
			l.EstIn = later(l.EstIn, w.Now.Add(Tick))
		}
	}
}

// Found makes a bulletin of a closed inquiry. It names no airline, flight or
// controller, as such bulletins do.
func (w *World) Found(id, kind, cause string, serious bool) {
	e := w.log("inquiry.closed", w.Net.Home, map[string]string{"inquiry": id, "kind": kind, "cause": cause})
	what := map[string]string{"altitude": "left the altitude it was assigned", "heading": "turned to another heading than it was assigned", "taxi": "taxied another way than it was cleared"}[kind]
	why := map[string]string{"pilot": "The clearance and its readback were right. Crews are reminded to check what they set against what they read back.",
		"controller": "The readback was wrong and was not corrected. Controllers are reminded to listen to the whole readback.",
		"system":     "The cause was technical.", "undetermined": "The recording does not show what the crew had heard."}[cause]
	text := "An aircraft " + what + ". " + why
	if serious {
		text += " Separation was lost."
	}
	w.post("Safety bulletin, "+w.Net.Airports[w.Net.Home].Name, text, "local", e.Seq)
}

// Worked is reported when a session has ended. It gives the bulletin
// something to say about the home airport.
func (w *World) Worked(session, text string, data map[string]string) event.Event {
	data["session"] = session
	e := w.log("shift.worked", w.Net.Home, data)
	w.post("Around "+w.Net.Airports[w.Net.Home].Name, text, "local", e.Seq)
	return e
}

// has says whether the network flies to an airport.
func (w *World) has(airport string) bool {
	_, ok := w.Net.Airports[airport]
	return ok
}
