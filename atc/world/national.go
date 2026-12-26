package world

import (
	"fmt"
	"strings"
	"time"
)

// national makes up the rare events that the whole country notices. Like all
// trouble they are drawn at the start of a day and begin at their time.
func (w *World) national() {
	if w.Quiet {
		return
	}
	r := w.rand("national", w.Now.Unix())
	if r.IntN(5) != 0 {
		return
	}
	from := w.Now.Add(time.Duration(120+r.IntN(16*60)) * time.Minute)
	ids := sorted(w.Net.Airports)
	t := &Trouble{Major: true, From: from}
	switch r.IntN(5) {
	case 0, 1: // an airline's computers
		lines := map[string]bool{}
		for _, a := range w.Aircraft {
			lines[a.Airline] = true
		}
		al := sorted(lines)
		t.Kind, t.Airline = "airline", al[r.IntN(len(al))]
		t.Text = []string{"a dispatch system outage", "a crew scheduling system outage", "a reservation system outage"}[r.IntN(3)] + " at " + airlineName(t.Airline)
		t.Severity = 2 + r.IntN(2)
		t.To = from.Add(time.Duration(90+r.IntN(300)) * time.Minute)
	case 2: // an enroute facility
		a := w.Net.Airports[ids[r.IntN(len(ids))]]
		t.Kind, t.Lat, t.Lon, t.Radius = "equipment", a.Lat, a.Lon, float64(150+r.IntN(150))
		t.Text = "a communications outage at the enroute facility that serves " + a.Name
		t.Severity, t.To = 2+r.IntN(2), from.Add(time.Duration(45+r.IntN(150))*time.Minute)
	case 3: // airspace that is closed
		a := w.Net.Airports[ids[r.IntN(len(ids))]]
		t.Kind, t.Lat, t.Lon, t.Radius = "airspace", a.Lat, a.Lon, 40
		t.Text = []string{"a space launch closes airspace", "a large public event closes airspace", "wildfire smoke and firefighting aircraft close airspace"}[r.IntN(3)] + " near " + a.Name
		t.Severity, t.To = 2, from.Add(time.Duration(2+r.IntN(4))*time.Hour)
	default: // a storm that takes days
		a := w.Net.Airports[ids[r.IntN(len(ids))]]
		name := "a large storm system"
		switch w.Now.Month() {
		case time.December, time.January, time.February, time.March:
			name = "a winter storm"
		case time.August, time.September, time.October:
			name = "a tropical storm"
		}
		t.Kind, t.Lat, t.Lon, t.Radius = "weather", a.Lat, a.Lon, float64(250+r.IntN(200))
		t.Text = name + " around " + a.Name
		t.Severity, t.To = 2, from.Add(time.Duration(18+r.IntN(24))*time.Hour)
	}
	t.ID = fmt.Sprintf("NAT-%s", w.Now.Format("060102"))
	w.Troubles = append(w.Troubles, t)
}

// after reports what a trouble did, once it is over. A smaller one that did
// nothing worth telling is left out.
func (w *World) after(t *Trouble) {
	n := w.tally(t, t.From, t.To.Add(2*time.Hour))
	// What was not worth telling when it began is, if it did a lot of harm.
	home, harm := w.covers(t, w.Net.Home), 30
	if home {
		harm = 12
	}
	if bad := n.late + n.cancelled + n.diverted; !t.Major && (bad < 8 && !home || !w.followed(t) && bad < harm) {
		return
	}
	if !t.Major && w.again("over", t.Text) {
		return
	}
	e := w.log("event.closed", t.ID, map[string]string{"text": t.Text, "delayed": fmt.Sprint(n.late), "cancelled": fmt.Sprint(n.cancelled), "diverted": fmt.Sprint(n.diverted)}, t.Event)
	title := "Over: " + t.Text
	if a := w.Net.Airports[t.Airport]; a.Name != "" && !strings.Contains(t.Text, short(a.Name)) {
		title += " at " + short(a.Name)
	}
	w.post(title, w.ends(t, n), w.scope(t), e.Seq, t.Event)
}

func (w *World) touches(t *Trouble, l *Leg) bool {
	if t.Airline != "" {
		return t.Airline == l.Airline
	}
	return w.covers(t, l.From) || w.covers(t, l.To) || l.Diverted != "" && w.covers(t, l.Diverted)
}

// airline is how much trouble an airline is in by itself.
func (w *World) airline(code string) (int, uint64) {
	for _, t := range w.Troubles {
		if t.Airline == code && t.Event != 0 && !t.Over {
			return t.Severity, t.Event
		}
	}
	return 0, 0
}

// dispatch makes a leg ready: with trouble at the destination it is given an
// alternate, and an aircraft that will come too late for its next leg is
// exchanged for one that is there.
func (w *World) dispatch(l *Leg) {
	if l.Alternate != "" {
		return
	}
	sev, cause := w.severity(l.To)
	if sev == 0 {
		return
	}
	if l.Alternate = w.alternate(l.To); l.Alternate != "" {
		w.log("leg.alternate", l.ID, map[string]string{"callsign": l.Callsign, "to": l.To, "alternate": l.Alternate}, cause)
	}
}

// alternate is the closest airport that is in better shape.
func (w *World) alternate(to string) string {
	alt, best := "", 1e9
	for _, id := range sorted(w.Net.Airports) {
		s, _ := w.severity(id)
		if d := w.miles(id, to); id != to && id != w.Net.Home && s < 2 && d < best {
			alt, best = id, d
		}
	}
	return alt
}

// swap exchanges what is left of the day between a late aircraft and one of
// the same airline and type that waits at the same airport with time to
// spare. i is the late leg. It reports whether it did.
func (w *World) swap(a *Aircraft, i int) bool {
	if i >= len(a.Legs) || a.Home {
		return false // those that come through the home airport are parked at a stand there
	}
	l := w.Legs[a.Legs[i]]
	ready := w.Legs[a.Legs[i-1]].EstIn.Add(Turnaround(a.Type))
	if l.Status != Scheduled || l.Extra || l.Live || ready.Sub(l.SchedOut) < 45*time.Minute {
		return false
	}
	for _, tail := range sorted(w.Aircraft) {
		b := w.Aircraft[tail]
		if b == a || b.Airline != a.Airline || b.Type != a.Type || b.Home || b.At != l.From {
			continue
		}
		j := next(w, b)
		if j < 0 {
			continue
		}
		o := w.Legs[b.Legs[j]]
		// The other has to be there already, and its own flight late enough
		// for the late aircraft to make it.
		if o.Status != Scheduled || o.Live || o.Extra || o.From != l.From || o.SchedOut.Before(ready) || o.EstOut.After(o.SchedOut) ||
			j > 0 && w.last(b, j).EstIn.Add(Turnaround(b.Type)).After(w.Now) {
			continue
		}
		mine, theirs := append([]string{}, a.Legs[i:]...), append([]string{}, b.Legs[j:]...)
		a.Legs, b.Legs = append(a.Legs[:i:i], theirs...), append(b.Legs[:j:j], mine...)
		for _, id := range mine {
			w.Legs[id].Tail = b.Tail
		}
		for _, id := range theirs {
			w.Legs[id].Tail = a.Tail
		}
		if l.SchedOut.After(w.Now) {
			w.at(l, l.SchedOut)
		} else {
			w.at(l, w.Now)
		}
		e := w.log("dispatch.swap", l.ID, map[string]string{"callsign": l.Callsign, "from": a.Tail, "to": b.Tail, "at": l.From, "other": o.Callsign}, l.Why)
		l.Why = e.Seq
		w.propagate(b, j)
		w.propagate(a, i)
		return true
	}
	return false
}

// next is the index of the first leg of an aircraft that is not over, or -1.
func next(w *World, a *Aircraft) int {
	for i, id := range a.Legs {
		if !w.Legs[id].done() {
			return i
		}
	}
	return -1
}

// last is the leg flown before index i.
func (w *World) last(a *Aircraft, i int) *Leg {
	for i--; i > 0 && w.Legs[a.Legs[i]].Status == Cancelled; i-- {
	}
	return w.Legs[a.Legs[max(i, 0)]]
}
