package world

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// What gets into the bulletin. The world has far more trouble than anybody
// wants to read about, most of it weather. An editor asks what it did to
// flights, whether it is close, and whether the same thing was in yesterday.
// Everything that is left out still happens, and is in the event log.

// told is something that has been written about.
type told struct {
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"`
	Place string    `json:"place"`
	ID    string    `json:"id"`
}

const (
	pause   = 36 * time.Hour // before the same kind of thing at the same place is news again
	columns = 2              // articles about weather in a day, unless it is near or national
)

// worth decides whether the beginning of a trouble is reported.
func (w *World) worth(t *Trouble) bool {
	place, near := t.Airport, w.covers(t, w.Net.Home)
	if place == "" {
		place = t.Text[strings.LastIndex(t.Text, " ")+1:]
	}
	weather, same := 0, false
	for _, x := range w.Told {
		if w.Now.Sub(x.At) < pause && x.Kind == t.Kind && x.Place == place {
			same = true
		}
		if w.Now.Sub(x.At) < 24*time.Hour && (x.Kind == "weather" || x.Kind == "observed") {
			weather++
		}
	}
	if !t.Major {
		n := w.tally(t, w.Now, t.To)
		switch wx := t.Kind == "weather" || t.Kind == "observed"; {
		case wx && t.Severity < 2: // it is only news if it turns out to have done harm
			return false
		case same, !near && n.legs < 12, wx && !near && weather >= columns, wx && near && weather > columns:
			return false
		}
	}
	w.Told = slices.DeleteFunc(w.Told, func(x told) bool { return w.Now.Sub(x.At) > 4*pause })
	w.Told = append(w.Told, told{w.Now, t.Kind, place, t.ID})
	return true
}

// followed reports whether readers have been told how a trouble began.
func (w *World) followed(t *Trouble) bool {
	return slices.ContainsFunc(w.Told, func(x told) bool { return x.ID == t.ID })
}

// again reports whether something of a kind was in the bulletin of late, and
// notes it if not.
func (w *World) again(kind, place string) bool {
	if slices.ContainsFunc(w.Told, func(x told) bool { return x.Kind == kind && x.Place == place && w.Now.Sub(x.At) < pause }) {
		return true
	}
	w.Told = append(w.Told, told{w.Now, kind, place, ""})
	return false
}

// held reports on a flow program that is over, if it held up enough flights
// for anybody to notice.
func (w *World) held(p *Program, seq uint64) {
	if p.Kind == Trail || p.Flights < 6 || slices.ContainsFunc(w.Troubles, func(t *Trouble) bool { return t.Event == p.Cause && w.followed(t) }) {
		return // that article tells of it
	}
	here, n, total, worst := 0, 0, time.Duration(0), (*Leg)(nil)
	for _, id := range sorted(w.Legs) {
		l := w.Legs[id]
		if !slices.Contains(p.Held, l.ID) || l.Status == Cancelled {
			continue
		}
		if l.From == w.Net.Home {
			here++
		}
		if d := l.Delay(); d > 0 {
			n, total = n+1, total+d
			if worst == nil || d > worst.Delay() {
				worst = l
			}
		}
	}
	if n < 4 || p.Airport != w.Net.Home && here == 0 && n < 10 || w.again("flow", p.Airport) || p.Airport != w.Net.Home && w.again("flow", "elsewhere") {
		return
	}
	name := w.Net.Airports[p.Airport].Name
	why := strings.TrimPrefix(p.Reason, "recovery from the ground stop: ")
	kind := map[string]string{Stop: "ground stop", Metered: "ground delay program"}[p.Kind]
	p1 := fmt.Sprintf("The %s for %s ended at %s after %s. The reason was %s.", kind, name, zulu(w.Now), span(w.Now.Sub(p.From)), why)
	p2 := fmt.Sprintf("%s were given a new departure time, and those that were late were behind by %s on average.", sentence(count(p.Flights, "flight")), span(total/time.Duration(n)))
	if here > 0 {
		p2 += fmt.Sprintf(" %s of them left or leave from %s.", sentence(number(here)), w.Net.Airports[w.Net.Home].Name)
	}
	p3 := ""
	if worst != nil {
		if next := w.next(worst); next != nil && next.EstOut.Sub(next.SchedOut) >= 15*time.Minute {
			p3 = fmt.Sprintf("It goes on from there: the aircraft of %s, which waited longest, is needed for %s to %s, and that is now expected to leave %s late.", worst.Callsign, next.Callsign, w.Net.Airports[next.To].Name, span(next.EstOut.Sub(next.SchedOut)))
		}
	}
	title := fmt.Sprintf("%s for %s held on the ground", sentence(count(n, "flight")), short(name))
	if !strings.Contains(why, short(name)) {
		title += ": " + why
	}
	w.post(title, article(p1, p2, p3), map[bool]string{true: "local", false: "national"}[p.Airport == w.Net.Home || here > 0], seq, p.Event)
}

// next is what an aircraft flies after a leg.
func (w *World) next(l *Leg) *Leg {
	a := w.Aircraft[l.Tail]
	if a == nil {
		return nil
	}
	if i := slices.Index(a.Legs, l.ID); i >= 0 && i+1 < len(a.Legs) {
		return w.Legs[a.Legs[i+1]]
	}
	return nil
}

// airlines writes about an airline that had a far worse day than the others,
// in the evening, and only then.
func (w *World) airlines() {
	if w.Now.Hour() != 23 || w.Now.Minute() != 0 {
		return
	}
	type sum struct{ flown, bad, cancelled, late int }
	by, all := map[string]*sum{}, sum{}
	for _, l := range w.Legs {
		if l.Airline == "N" || l.SchedOut.Before(w.Now.Add(-15*time.Hour)) || l.SchedOut.After(w.Now) {
			continue
		}
		s := by[l.Airline]
		if s == nil {
			s = &sum{}
			by[l.Airline] = s
		}
		for _, x := range []*sum{s, &all} {
			x.flown++
			switch {
			case l.Status == Cancelled:
				x.cancelled++
				x.bad++
			case l.Delay() >= 30*time.Minute:
				x.late++
				x.bad++
			}
		}
	}
	for _, a := range slices.Sorted(maps.Keys(by)) {
		s := by[a]
		if s.flown < 15 || s.bad < 6 || 5*s.bad*all.flown < 8*all.bad*s.flown || slices.ContainsFunc(w.Told, func(x told) bool { return x.Kind == "airline" && x.Place == a && w.Now.Sub(x.At) < 72*time.Hour }) {
			continue
		}
		w.Told = append(w.Told, told{w.Now, "airline", a, ""})
		e := w.log("airline.day", a, map[string]string{"flights": fmt.Sprint(s.flown), "late": fmt.Sprint(s.late), "cancelled": fmt.Sprint(s.cancelled)})
		p := fmt.Sprintf("Of %s that %s had planned since the morning, %s more than half an hour late and %s cancelled. That is %d percent, against %d percent for all airlines together.",
			count(s.flown, "flight"), airlineName(a), were(s.late), were(s.cancelled), 100*s.bad/s.flown, 100*all.bad/all.flown)
		q := ""
		for _, t := range w.Troubles {
			if t.Airline == a && t.Event != 0 && w.Now.Sub(t.To) < 15*time.Hour {
				q = "The airline had " + noun(t) + " in that time."
			}
		}
		if q == "" {
			q = "Its aircraft and crews fly several legs in a day, so what is late in the morning is often late in the evening as well."
		}
		w.post("A difficult day for "+airlineName(a), article(p, q), "national", e.Seq)
		return
	}
}
