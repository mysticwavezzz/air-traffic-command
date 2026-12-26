package world

import (
	"math"
	"time"
)

// What several aircraft at the home airport need at the same time: people,
// trucks and equipment. When many turn around at once, somebody waits. The
// numbers are the game's assumptions for an airport of this size; nothing is
// published about them. Elsewhere it is enough to know that things go wrong
// now and then.

// service is something shared.
type service struct {
	what  string // as among the risks
	share float64
	mins  float64 // that it takes for one aircraft
}

var services = []service{
	{"fuel truck late", .30, 14},
	{"baggage loading", .38, 16},
	{"cabin cleaning", .30, 10},
	{"catering", .22, 12},
}

// spared is how many of the fleet's turnarounds in an hour the ramp is staffed for.
func (w *World) spared(at time.Time) float64 {
	n := 0.0
	for _, a := range w.Aircraft {
		if a.Home {
			n++
		}
	}
	n = math.Max(4, n/4.5)
	// Some shifts are short of people, more often at night and on holidays.
	r := w.rand("ramp crew", at.Unix()/(8*3600))
	switch h := w.local(w.Net.Home, at); {
	case h < 5:
		n *= .6
	case r.IntN(5) == 0:
		n *= .72
	}
	if len(w.Days) > 0 && w.Days[len(w.Days)-1].Factor > 1.1 && r.IntN(3) == 0 {
		n *= .85
	}
	return n
}

// waits works out for what a leg has to wait because others need it too, and
// for how long, or 0.
func (w *World) waits(l *Leg) (string, int) {
	if l.From != w.Net.Home {
		return "", 0
	}
	k := KindOf(l.Airline, w.Aircraft[l.Tail].Type)
	if k != Mainline && k != Regional {
		return "", 0
	}
	before, same := 0.0, 0.0
	for _, o := range w.Legs {
		if o == l || o.From != l.From || o.Status != Scheduled {
			continue
		}
		if k := KindOf(o.Airline, w.Aircraft[o.Tail].Type); k != Mainline && k != Regional {
			continue
		}
		if d := o.EstOut.Sub(l.EstOut); d <= 0 && d > -30*time.Minute {
			before++
			if o.Airline == l.Airline {
				same++
			}
		}
	}
	crowd := before + same/2 // the same people work for the same airline
	what, most := "", 0
	r := w.rand("queue", l.ID)
	for _, s := range services {
		can := math.Max(1, w.spared(l.EstOut)*s.share*30/s.mins*.62)
		if over := crowd*(.75+.5*r.Float64()) - can; over > 0 {
			if m := int(math.Min(25, 2+over*s.mins/math.Max(1, can)*1.6)); m > most {
				what, most = s.what, m
			}
		}
	}
	return what, most
}

// deicing is how long it takes until an aircraft is deiced: its own time, and
// those of the ones ahead of it at the trucks.
func (w *World) deicing(l *Leg) int {
	const trucks = 3
	ahead := 0
	for _, o := range w.Legs {
		if o != l && o.From == l.From && o.Status == Scheduled && o.EstOut.Before(l.EstOut) && l.EstOut.Sub(o.EstOut) < 40*time.Minute {
			ahead++
		}
	}
	return 7 + w.rand("deicing", l.ID).IntN(8) + min(35, ahead*9/trucks)
}
