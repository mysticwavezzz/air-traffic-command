package world

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// Day is what was planned for a day, and how it went.
type Day struct {
	Start  time.Time `json:"start"`
	Factor float64   `json:"factor"` // of ordinary demand
	Notes  []string  `json:"notes,omitempty"`
	Roster []Duty    `json:"roster,omitempty"`
	FlyIn  bool      `json:"fly_in,omitempty"`
}

// fleet buys the aircraft. Enough of them come through the home airport to
// give it its traffic; as many again fly elsewhere.
func (w *World) fleet() {
	type choice struct {
		airline, typ string
		weight       int
	}
	var cs []choice
	total := 0
	for _, in := range w.Net.In {
		for _, t := range in.Types {
			if slices.ContainsFunc(w.Net.Out, func(o Link) bool { return o.Airline == in.Airline && slices.Contains(o.Types, t) }) {
				n := max(1, in.Weight*12/len(in.Types))
				cs = append(cs, choice{in.Airline, t, n})
				total += n
			}
		}
	}
	if total == 0 {
		return
	}
	r := w.rand("fleet")
	count := map[string]int{}
	n := max(2, int(math.Round(float64(w.Net.Daily)/1.95)))
	for i := range 2 * n {
		k := r.IntN(total)
		var c choice
		for _, c = range cs {
			if k -= c.weight; k < 0 {
				break
			}
		}
		count[c.airline]++
		tail := fmt.Sprintf("%s-%03d", c.airline, count[c.airline])
		if c.airline == "N" {
			tail = fmt.Sprintf("N%d", 1000+count["N"]*37%9000)
		}
		a := &Aircraft{Tail: tail, Airline: c.airline, Type: c.typ, Home: i < n}
		places := w.places(a)
		a.At = places[r.IntN(len(places))]
		if a.Home && r.IntN(5) == 0 {
			a.At = w.Net.Home
		}
		w.Aircraft[tail] = a
	}
}

// links are those an aircraft can fly.
func links(ls []Link, a *Aircraft) []Link {
	var out []Link
	for _, l := range ls {
		if l.Airline == a.Airline && slices.Contains(l.Types, a.Type) {
			out = append(out, l)
		}
	}
	return out
}

// places are the airports other than the home one that an aircraft serves.
func (w *World) places(a *Aircraft) []string {
	m := map[string]bool{}
	for _, l := range slices.Concat(links(w.Net.In, a), links(w.Net.Out, a)) {
		m[l.Other] = true
	}
	return sorted(m)
}

// day starts a new day: last week's flights are forgotten, and today's are
// planned.
func (w *World) day() {
	w.forget(w.Now.Add(-36 * time.Hour))
	d := Day{Start: w.Now, Factor: 1}
	w.calendar(&d)
	w.roster(&d)
	w.Days = append(w.Days, d)
	if len(w.Days) > 14 {
		w.Days = w.Days[1:]
	}
	w.log("day.began", "", map[string]string{"date": w.Now.Format(time.DateOnly), "demand": fmt.Sprintf("%.2f", d.Factor), "notes": strings.Join(d.Notes, "; ")})
	w.weather()
	w.national()
	w.carrier, w.numbers = nil, nil
	for _, tail := range sorted(w.Aircraft) {
		w.plan(w.Aircraft[tail], &d)
	}
	w.advance()
	w.careers()
}

func (w *World) forget(before time.Time) {
	old := map[string]bool{}
	for id, l := range w.Legs {
		if l.done() && l.EstIn.Before(before) && l.SchedIn.Before(before) {
			old[id] = true
		}
	}
	gone := func(id string) bool { return old[id] }
	for _, a := range w.Aircraft {
		a.Legs = slices.DeleteFunc(a.Legs, gone)
	}
	for id, c := range w.Crews {
		c.Legs = slices.DeleteFunc(c.Legs, gone)
		if len(c.Legs) == 0 && c.Free.Before(before.Add(-72*time.Hour)) {
			delete(w.Crews, id)
		}
	}
	for id := range old {
		delete(w.Legs, id)
	}
	w.Troubles = slices.DeleteFunc(w.Troubles, func(t *Trouble) bool { return t.Over })
}

// clock is the local time of day at an airport, by the sun.
func (w *World) clock(id string, hours float64) time.Time {
	return w.Now.Add(time.Duration((hours - 8 - math.Round(w.Net.Airports[id].Lon/15)) * float64(time.Hour)))
}

// plan makes the day's line of flying for an aircraft.
func (w *World) plan(a *Aircraft, d *Day) {
	r := w.rand("plan", a.Tail, d.Start.Unix())
	at, free := a.At, w.Now
	for _, id := range a.Legs {
		if l := w.Legs[id]; l.Status != Cancelled {
			at, free = l.To, later(free, l.EstIn)
		}
	}
	in, out := links(w.Net.In, a), links(w.Net.Out, a)
	home := (a.Home || d.FlyIn && a.Airline == "N") && len(in) > 0 && len(out) > 0
	if !home && at == w.Net.Home {
		home = true // it was diverted here, or came for a visit
	}
	f := d.Factor * 0.93
	if wd := d.Start.Weekday(); wd == time.Saturday && a.Airline != "N" {
		// On Saturdays the small jets, which carry people on business, stay on
		// the ground more than the large ones.
		if slices.Contains([]string{"E145", "CRJ2", "CRJ7", "CRJ9", "E170", "E75L", "E75S"}, a.Type) {
			f *= 0.93
		} else {
			f *= 1.05
		}
	}
	if r.Float64() > f {
		return // spare, or in maintenance
	}
	var day []*Leg
	t := later(w.clock(at, 5.5+r.ExpFloat64()*1.6), free.Add(Turnaround(a.Type)))
	end := w.clock(at, 21.5)
	for len(day) < 7 && t.Before(end) {
		var to string
		switch {
		case at == w.Net.Home:
			to = pick(r, out)
		case home && slices.ContainsFunc(in, func(l Link) bool { return l.Other == at }):
			to = w.Net.Home
		case home:
			to = pick(r, in)
		default:
			ps := w.places(a)
			to = ps[r.IntN(len(ps))]
		}
		if to == "" || to == at || w.miles(at, to) < 30 {
			t = t.Add(40 * time.Minute)
			if len(day) == 0 && t.After(w.clock(at, 12)) {
				break
			}
			if to == at {
				continue
			}
			break
		}
		if at == w.Net.Home {
			t = w.usual(r, t)
		}
		l := &Leg{ID: w.leg(), Airline: a.Airline, Tail: a.Tail, From: at, To: to, Status: Scheduled, SchedOut: t.Round(Tick)}
		l.SchedIn = l.SchedOut.Add(w.block(at, to))
		l.Callsign = w.callsign(l)
		w.at(l, l.SchedOut)
		w.Legs[l.ID] = l
		a.Legs, day = append(a.Legs, l.ID), append(day, l)
		at, t = to, l.SchedIn.Add(Turnaround(a.Type)+time.Duration(5+r.IntN(40))*time.Minute)
	}
	w.assign(a, day)
}

// usual moves a departure from the home airport within the next hour and a
// half to when flights do leave there, by the records.
func (w *World) usual(r *rand.Rand, t time.Time) time.Time {
	if len(w.Net.Hours) != 24 {
		return t
	}
	off := math.Round(w.Net.Airports[w.Net.Home].Lon / 15)
	n, best := 0, t
	for i := range 6 {
		x := t.Add(time.Duration(i) * 15 * time.Minute)
		h := (x.UTC().Hour() + int(off) + 24) % 24
		if k := w.Net.Hours[h]; k > 0 {
			if n += k; r.IntN(n) < k {
				best = x
			}
		}
	}
	return best
}

func pick(r *rand.Rand, ls []Link) string {
	n := 0
	for _, l := range ls {
		n += max(1, l.Weight)
	}
	if n == 0 {
		return ""
	}
	k := r.IntN(n)
	for _, l := range ls {
		if k -= max(1, l.Weight); k < 0 {
			return l.Other
		}
	}
	return ""
}

func (w *World) callsign(l *Leg) string {
	if l.Airline == "N" {
		return l.Tail
	}
	if w.numbers == nil {
		w.numbers = map[string]bool{}
		for _, x := range w.Legs {
			if !x.done() {
				w.numbers[x.Callsign] = true
			}
		}
	}
	r := w.rand("callsign", l.ID)
	for {
		if cs := fmt.Sprintf("%s%d", l.Airline, 100+r.IntN(5800)); !w.numbers[cs] {
			w.numbers[cs] = true
			return cs
		}
	}
}

// assign finds crews for a line of flying.
func (w *World) assign(_ *Aircraft, legs []*Leg) {
	for i := 0; i < len(legs); {
		start := legs[i].SchedOut.Add(-reporting)
		j := i + 1
		for j < len(legs) && j-i < planLegs && legs[j].SchedIn.Sub(start) <= planDuty {
			j++
		}
		c := w.crew(legs[i].Airline, legs[i].From, start)
		for _, l := range legs[i:j] {
			l.Crew = c.ID
			c.Legs = append(c.Legs, l.ID)
		}
		c.At, c.Start = legs[j-1].To, time.Time{}
		c.Free = legs[j-1].SchedIn.Add(rest)
		i = j
	}
}

// crew finds a rested crew of an airline at an airport, or one that has had
// the time to get there, or calls in a reserve.
func (w *World) crew(airline, at string, start time.Time) *Crew {
	if w.carrier == nil {
		w.carrier = map[string][]*Crew{}
		for _, id := range sorted(w.Crews) {
			c := w.Crews[id]
			w.carrier[c.Airline] = append(w.carrier[c.Airline], c)
		}
	}
	idle := func(c *Crew) (time.Time, bool) { // since when it is rested
		free := c.Free
		for _, id := range c.Legs {
			switch l := w.Legs[id]; {
			case l.Status == Cancelled:
			case !l.done():
				free = later(free, l.EstIn.Add(rest))
			default:
				free = later(free, l.EstIn.Add(time.Hour))
			}
		}
		return free, !free.After(start)
	}
	var far *Crew
	for _, c := range w.carrier[airline] {
		free, ok := idle(c)
		if !ok {
			continue
		}
		if c.At == at {
			return c
		}
		if far == nil && start.Sub(free) > 9*time.Hour {
			far = c
		}
	}
	if far != nil {
		far.At = at
		return far
	}
	c := &Crew{ID: fmt.Sprintf("CRW-%s-%04d", airline, len(w.carrier[airline])+1), Airline: airline, At: at, Free: start}
	for w.Crews[c.ID] != nil {
		c.ID += "X"
	}
	w.Crews[c.ID] = c
	w.carrier[airline] = append(w.carrier[airline], c)
	return c
}

func (w *World) flyIn(t time.Time) bool {
	return t.Weekday() == time.Saturday && (t.Day()-1)/7 == w.rand("flyin", t.Year(), int(t.Month())).IntN(4)
}

// FlyIn is the name of the made-up event that the home airport has at a time,
// or "". A day goes from three in the morning to the next, by the local clock.
func (w *World) FlyIn(at time.Time) string {
	if w.Quiet || !w.flyIn(at.Add(-8*time.Hour)) {
		return ""
	}
	return "Capital Skies Fly-In"
}

// calendar notes what is special about a day.
func (w *World) calendar(d *Day) {
	t := d.Start
	switch t.Weekday() {
	case time.Saturday:
		d.Factor = 0.8
	case time.Sunday:
		d.Factor = 0.95
	}
	if w.Quiet {
		return
	}
	thanks := time.Date(t.Year(), time.November, 1, 8, 0, 0, 0, time.UTC)
	for thanks.Weekday() != time.Thursday {
		thanks = thanks.AddDate(0, 0, 1)
	}
	thanks = thanks.AddDate(0, 0, 21)
	md := func(m time.Month, day int) time.Time { return time.Date(t.Year(), m, day, 8, 0, 0, 0, time.UTC) }
	for _, h := range []struct {
		name     string
		from, to time.Time
		factor   float64
	}{
		{"Thanksgiving Day", thanks, thanks, 0.6},
		{"Thanksgiving travel", thanks.AddDate(0, 0, -2), thanks.AddDate(0, 0, 3), 1.2},
		{"Christmas Day", md(12, 25), md(12, 25), 0.55},
		{"winter holiday travel", md(12, 19), md(12, 31), 1.18},
		{"winter holiday travel", md(1, 1), md(1, 3), 1.15},
		{"Independence Day travel", md(7, 2), md(7, 6), 1.12},
	} {
		if !t.Before(h.from) && !t.After(h.to) {
			d.Factor = h.factor
			d.Notes = append(d.Notes, h.name)
			break
		}
	}
	// How much is flown changes with the season as well. The size of it is an
	// assumption after the shape of the national monthly totals.
	if len(d.Notes) == 0 {
		d.Factor *= map[time.Month]float64{1: 0.94, 2: 0.94, 3: 1.01, 6: 1.04, 7: 1.05, 8: 1.03, 9: 0.96}[t.Month()] + map[bool]float64{true: 0, false: 1}[slices.Contains([]time.Month{1, 2, 3, 6, 7, 8, 9}, t.Month())]
	}
	// A fly-in is planned for one Saturday a month.
	if w.flyIn(t) {
		d.FlyIn = true
		d.Notes = append(d.Notes, "Capital Skies Fly-In at "+w.Net.Airports[w.Net.Home].Name)
	}
}
