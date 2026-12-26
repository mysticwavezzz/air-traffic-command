package world

import (
	"fmt"
	"time"
)

// Turnaround is the least time an aircraft needs between two legs.
func Turnaround(typ string) time.Duration {
	switch {
	case len(typ) == 0:
		return 30 * time.Minute
	case typ[0] == 'B' && len(typ) > 1 && typ[1] == '7' && typ != "B712" && typ[:3] != "B73":
		return 60 * time.Minute
	case typ[0] == 'B' || typ[0] == 'A':
		return 40 * time.Minute
	}
	return 30 * time.Minute
}

// fly moves an aircraft along its legs.
func (w *World) fly(a *Aircraft) {
	for i := 0; i < len(a.Legs); i++ { // a swap changes what comes next
		l := w.Legs[a.Legs[i]]
		if l.done() {
			continue
		}
		if l.Live {
			w.await(l)
			return
		}
		if l.Status == Scheduled {
			w.expect(a, i)
			w.prepare(l)
			if l.EstOut.After(w.Now) || !w.release(a, l) {
				return
			}
			l.Status, l.ActOut = Out, l.EstOut
			w.log("leg.out", l.ID, map[string]string{"callsign": l.Callsign, "from": l.From, "to": l.To, "tail": l.Tail, "crew": l.Crew}, l.Why)
		}
		if l.Status == Out && !l.EstOff.After(w.Now) {
			l.Status, l.ActOff = Off, l.EstOff
			a.At = l.To
		}
		if l.Status == Off && !l.EstOn.After(w.Now) && w.divert(a, l) {
			return
		}
		if l.Status == Off && !l.EstOn.After(w.Now) {
			l.Status, l.ActOn = On, l.EstOn
		}
		if w.Now.Minute()%15 == 0 {
			w.swap(a, i+1)
		}
		if l.Status == On && !l.EstIn.After(w.Now) {
			w.arrive(a, i)
			continue
		}
		return
	}
}

// await keeps the expected times of a leg that a session flies ahead of the
// clock. The session says what happens to it.
func (w *World) await(l *Leg) {
	switch next := w.Now.Add(Tick); l.Status {
	case Scheduled:
		w.prepare(l)
		if l.EstOut.Before(next) {
			w.at(l, next)
		}
	case Out:
		if l.EstOff.Before(next) {
			l.EstOff = next
			l.EstOn = next.Add(w.air(l.From, l.To))
			l.EstIn = l.EstOn.Add(w.taxi(l.To, false))
		}
	case Off:
		if l.EstOn.Before(next) {
			l.EstOn, l.EstIn = next, next.Add(taxiIn)
		}
	case On:
		if l.EstIn.Before(next) {
			l.EstIn = next
		}
	}
}

// arrive ends a leg at the gate and works out what it means for the next.
func (w *World) arrive(a *Aircraft, i int) {
	l := w.Legs[a.Legs[i]]
	l.Status, a.At, l.ActIn = In, l.To, l.EstIn
	e := w.log("leg.in", l.ID, map[string]string{"callsign": l.Callsign, "at": l.To, "tail": l.Tail, "late": minutes(l.Delay())}, l.Why)
	if c := w.Crews[l.Crew]; c != nil {
		c.At = l.To
	}
	if l.Delay() >= 15*time.Minute && i+1 < len(a.Legs) {
		if n := w.Legs[a.Legs[i+1]]; n.Status == Scheduled {
			n.Why = e.Seq
		}
	}
	w.propagate(a, i+1)
}

// propagate brings the expected times of the legs from index i on up to
// date with those before them.
func (w *World) propagate(a *Aircraft, i int) {
	for ; i < len(a.Legs); i++ {
		w.expect(a, i)
	}
}

// expect works out when a scheduled leg can go.
func (w *World) expect(a *Aircraft, i int) {
	l := w.Legs[a.Legs[i]]
	if l.Status != Scheduled {
		return
	}
	out, why := later(l.SchedOut.Add(-l.Early), l.EstOut), l.Why
	for j := i - 1; j >= 0; j-- {
		p := w.Legs[a.Legs[j]]
		if p.Status == Cancelled {
			continue
		}
		if t := p.EstIn.Add(Turnaround(a.Type)); t.After(out) {
			out = t
			if p.Why != 0 && why == 0 {
				why = p.Why
			}
		}
		break
	}
	if c := w.Crews[l.Crew]; c != nil {
		for _, id := range c.Legs {
			p := w.Legs[id]
			if p == l {
				break
			}
			if p.Status != Cancelled && p.EstIn.Add(20*time.Minute).After(out) {
				out = p.EstIn.Add(20 * time.Minute)
				if why == 0 {
					why = p.Why
				}
			}
		}
	}
	w.at(l, out)
	l.Why = why
	if d := l.EstOut.Sub(l.SchedOut); d >= l.Told+15*time.Minute {
		l.Told = d
		w.log("leg.delayed", l.ID, map[string]string{"callsign": l.Callsign, "from": l.From, "to": l.To, "late": minutes(d)}, l.Why)
	}
}

// at sets when a leg leaves the gate and what follows from it.
func (w *World) at(l *Leg, out time.Time) {
	l.EstOut = out
	l.EstOff = out.Add(w.taxi(l.From, true))
	l.EstOn = l.EstOff.Add(w.air(l.From, l.To))
	l.EstIn = l.EstOn.Add(w.taxi(l.To, false))
}

// release decides whether a leg that is ready may go. It makes the crew
// legal and applies ground delays.
func (w *World) release(a *Aircraft, l *Leg) bool {
	late := l.EstOut.Sub(l.SchedOut)
	if late > 5*time.Hour && !l.Extra {
		w.cancel(a, l, "delayed too long", l.Why)
		return false
	}
	if c := w.Crews[l.Crew]; c != nil && !c.Start.IsZero() && l.EstIn.Sub(c.Start) > maxDuty {
		w.relieve(l, c)
		return false
	}
	sev, cause := w.severity(l.From)
	dest, c := w.severity(l.To)
	if dest > sev {
		sev, cause = dest, c
	}
	if s, c := w.airline(l.Airline); s > sev {
		sev, cause = s, c
	}
	if w.withdrawn(l) {
		w.cancel(a, l, "operational", l.Why)
		return false
	}
	switch {
	case sev >= 3 && !(sev == dest && !l.Slot.IsZero()):
		l.Why = cause
		w.at(l, w.Now.Add(30*time.Minute))
		return false
	case sev > 0 && !l.Held:
		l.Held = true
		if d := time.Duration(w.rand("hold", l.ID).IntN(25*sev)) * time.Minute; d >= Tick {
			l.Why = cause
			w.at(l, w.Now.Add(d))
			return false
		}
	}
	w.dispatch(l)
	if c := w.Crews[l.Crew]; c != nil && c.Start.IsZero() {
		c.Start = l.EstOut.Add(-reporting)
	}
	return true
}

// withdrawn draws the few flights that an airline takes off the schedule for
// its own reasons. Weather and long delays cancel most of the others.
func (w *World) withdrawn(l *Leg) bool {
	return !w.Quiet && !l.Extra && w.Net.Cancelled > 0 && w.rand("withdrawn", l.ID).Float64() < min(.02, w.Net.Cancelled)/2
}

// relieve replaces a crew that has been on duty too long.
func (w *World) relieve(l *Leg, c *Crew) {
	n := w.crew(l.Airline, l.From, w.Now)
	moved := false
	var keep []string
	for _, id := range c.Legs {
		if x := w.Legs[id]; id == l.ID || moved && x.Status == Scheduled {
			moved = true
			x.Crew = n.ID
			n.Legs = append(n.Legs, id)
			continue
		}
		keep = append(keep, id)
	}
	c.Legs = keep
	w.off(c)
	e := w.log("crew.timed_out", c.ID, map[string]string{"leg": l.ID, "callsign": l.Callsign, "at": l.From, "relief": n.ID}, l.Why)
	l.Why = e.Seq
	w.at(l, w.Now.Add(75*time.Minute))
}

// off ends a crew's duty.
func (w *World) off(c *Crew) {
	end := w.Now
	for _, id := range c.Legs {
		if l := w.Legs[id]; l.Status != Cancelled && l.EstIn.After(end) {
			end = l.EstIn
		}
	}
	c.Free, c.Start = end.Add(rest), time.Time{}
}

// cancel takes a leg off the schedule. What the aircraft was to do next goes
// with it until it would have been back.
func (w *World) cancel(a *Aircraft, l *Leg, reason string, cause uint64) {
	e := w.log("leg.cancelled", l.ID, map[string]string{"callsign": l.Callsign, "from": l.From, "to": l.To, "reason": reason}, cause)
	l.Status = Cancelled
	past := false
	for _, id := range a.Legs {
		n := w.Legs[id]
		if n == l {
			past = true
			continue
		}
		if !past || n.done() {
			continue
		}
		if n.From == l.From {
			break
		}
		n.Status = Cancelled
		w.log("leg.cancelled", n.ID, map[string]string{"callsign": n.Callsign, "from": n.From, "to": n.To, "reason": "no aircraft"}, e.Seq)
	}
}

// divert lands a flight somewhere else if its destination has closed. A
// flight waits a while before it does, and goes on when the way is clear.
func (w *World) divert(a *Aircraft, l *Leg) bool {
	sev, cause := w.severity(l.To)
	if sev < 3 || l.Diverted != "" {
		return false
	}
	alt := l.Alternate
	if s, _ := w.severity(alt); alt == "" || s >= 2 {
		alt = w.alternate(l.To)
	}
	if alt == "" {
		return false
	}
	w.goElsewhere(a, l, alt, "", cause)
	return true
}

// goElsewhere has a flight land at another airport and go on later to where it
// should have been.
func (w *World) goElsewhere(a *Aircraft, l *Leg, alt, reason string, cause uint64) {
	best := w.miles(alt, l.To)
	d := map[string]string{"callsign": l.Callsign, "to": alt, "instead_of": l.To}
	if reason != "" {
		d["reason"] = reason
	}
	e := w.log("leg.diverted", l.ID, d, cause)
	to := l.To
	l.Diverted, l.To, l.Why, a.At = to, alt, e.Seq, alt
	l.EstOn = w.Now.Add(time.Duration(best/6) * time.Minute)
	l.EstIn = l.EstOn.Add(taxiIn)
	// It goes on to where it should have been.
	n := &Leg{ID: w.leg(), Callsign: l.Callsign, Airline: l.Airline, Tail: l.Tail, Crew: l.Crew, From: alt, To: to, Status: Scheduled, Extra: true,
		SchedOut: l.EstIn.Add(45 * time.Minute), Why: e.Seq}
	w.at(n, n.SchedOut)
	n.SchedIn = n.EstIn
	w.Legs[n.ID] = n
	a.Legs = insertAfter(a.Legs, l.ID, n.ID)
	if c := w.Crews[l.Crew]; c != nil {
		c.Legs = insertAfter(c.Legs, l.ID, n.ID)
	}
}

func insertAfter(ids []string, after, id string) []string {
	for i, x := range ids {
		if x == after {
			return append(ids[:i+1:i+1], append([]string{id}, ids[i+1:]...)...)
		}
	}
	return append(ids, id)
}

func (w *World) leg() string {
	w.Next++
	return fmt.Sprintf("LEG-%07d", w.Next-1)
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func minutes(d time.Duration) string { return fmt.Sprint(int(d.Round(time.Minute) / time.Minute)) }
