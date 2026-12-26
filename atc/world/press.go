package world

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// The articles here are put together from what the world knows: which flights
// a trouble touched, what became of them, and what came before. Paragraphs
// are separated by an empty line. Nothing is said that is not counted.

func zulu(t time.Time) string { return t.UTC().Format("15:04Z") }

// until is a time, with the day if that is another one.
func (w *World) until(t time.Time) string {
	if t.Sub(w.Now) > 12*time.Hour {
		return zulu(t) + " on " + t.UTC().Format("January 2")
	}
	return zulu(t)
}

func count(n int, one string) string {
	if n == 1 {
		return "one " + one
	}
	return number(n) + " " + one + "s"
}

// short is an airport's name as people say it.
func short(name string) string {
	for _, s := range []string{" International Airport", " National Airport", " Regional Airport", " Airport"} {
		name = strings.TrimSuffix(name, s)
	}
	return name
}

// noun is a trouble as something that a verb can follow.
func noun(t *Trouble) string {
	if _, near, ok := strings.Cut(t.Text, " airspace near "); ok {
		return "the closing of airspace near " + near
	}
	return t.Text
}

// verb is the form that goes with it.
func verb(t *Trouble, one, more string) string {
	if strings.HasPrefix(t.Text, "thunderstorms") || strings.HasPrefix(t.Text, "low ceilings") {
		return more
	}
	return one
}

func list(ss []string) string {
	if n := len(ss); n > 1 {
		return strings.Join(ss[:n-1], ", ") + " and " + ss[n-1]
	}
	return strings.Join(ss, "")
}

// most returns the keys with the highest counts, at most n of them.
func most(m map[string]int, n int) []string {
	ks := slices.SortedFunc(maps.Keys(m), func(a, b string) int { return cmp.Or(m[b]-m[a], strings.Compare(a, b)) })
	return ks[:min(n, len(ks))]
}

// span is a duration in words.
func span(d time.Duration) string {
	switch h := d.Hours(); {
	case d < 90*time.Minute:
		return count(int(d.Round(5*time.Minute).Minutes()), "minute")
	case h < 36:
		return count(int(h+.5), "hour")
	default:
		return count(int(h/24+.5), "day")
	}
}

// tally is what became of the flights that a trouble touched.
type tally struct {
	legs, home, late, cancelled, diverted int
	worst                                 *Leg
	airports, airlines                    map[string]int
}

func (w *World) tally(t *Trouble, from, to time.Time) tally {
	n := tally{airports: map[string]int{}, airlines: map[string]int{}}
	for _, l := range w.Legs {
		if l.EstIn.Before(from) || l.SchedOut.After(to) || !w.touches(t, l) {
			continue
		}
		n.legs++
		n.airlines[l.Airline]++
		if l.From == w.Net.Home || l.To == w.Net.Home {
			n.home++
		}
		for _, a := range []string{l.From, l.To} {
			if w.covers(t, a) {
				n.airports[a]++
			}
		}
		switch {
		case l.Status == Cancelled:
			n.cancelled++
		case l.Diverted != "":
			n.diverted++
		case l.Delay() >= 15*time.Minute:
			if n.late++; n.worst == nil || l.Delay() > n.worst.Delay() || l.Delay() == n.worst.Delay() && l.ID < n.worst.ID {
				n.worst = l
			}
		}
	}
	return n
}

func (w *World) names(ids []string) []string {
	var out []string
	for _, id := range ids {
		out = append(out, w.Net.Airports[id].Name)
	}
	return out
}

func sentence(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func article(ps ...string) string {
	return strings.Join(slices.DeleteFunc(ps, func(p string) bool { return p == "" }), "\n\n")
}

// begins is the article about a trouble that has just begun.
func (w *World) begins(t *Trouble) string {
	n := w.tally(t, w.Now, t.To)
	home := w.Net.Airports[w.Net.Home].Name
	what := map[int]string{1: "Some delays are expected", 2: "Long delays are expected", 3: "Departures to and from the area are being held"}[t.Severity]
	if t.Airline != "" {
		what = map[int]string{1: "Some of its flights will leave late", 2: "Many of its flights will leave late", 3: "Its departures are being held"}[t.Severity]
	}
	p1 := fmt.Sprintf("%s began at %s. %s until about %s.", sentence(t.Text), zulu(w.Now), what, w.until(t.To))
	if strings.Contains(t.Text, " close") {
		p1 = fmt.Sprintf("%s as of %s. %s until about %s.", sentence(t.Text), zulu(w.Now), what, w.until(t.To))
	}
	p2 := ""
	switch {
	case n.legs == 0:
		p2 = "No flight of the simulated airlines is scheduled there in that time."
	case t.Airline != "":
		p2 = fmt.Sprintf("%s of the airline fall into that time, %s of them to or from %s. Other airlines are not affected.", sentence(count(n.legs, "flight")), number(n.home), home)
	default:
		p2 = sentence(count(n.legs, "flight")) + " are scheduled through the area in that time"
		if n.legs == 1 {
			p2 = "One flight is scheduled through the area in that time"
		}
		if as := w.names(most(n.airports, 4)); len(as) > 1 {
			p2 += ", most of them at " + list(as)
		}
		p2 += fmt.Sprintf(". The airline with the most is %s.", airlineName(most(n.airlines, 1)[0]))
		if n.home == 1 && !w.covers(t, w.Net.Home) {
			p2 += fmt.Sprintf(" One of them goes to or comes from %s.", home)
		} else if n.home > 1 && !w.covers(t, w.Net.Home) {
			p2 += fmt.Sprintf(" %s of them go to or come from %s.", sentence(number(n.home)), home)
		}
	}
	return article(p1, p2, w.background(t))
}

func number(n int) string {
	return fmt.Sprint([]any{"none", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", n}[min(n, 13)])
}

// background is what happened before that a reader would want to know. Most
// of the time there is nothing.
func (w *World) background(t *Trouble) string {
	var out []string
	if i := slices.IndexFunc(w.Troubles, func(x *Trouble) bool {
		return x != t && x.Over && x.Severity >= 2 && w.Now.Sub(x.To) < 7*24*time.Hour && (t.Airline != "" && x.Airline == t.Airline || t.Airport != "" && x.Airport == t.Airport ||
			t.Airline == "" && t.Airport == "" && x.Airline == "" && x.Kind == t.Kind && x.Radius > 0 && miles(x.Lat, x.Lon, t.Lat, t.Lon) < 150)
	}); i >= 0 {
		x := w.Troubles[i]
		out = append(out, fmt.Sprintf("It comes %s after %s, which ended on %s.", span(w.Now.Sub(x.To)), noun(x), x.To.UTC().Format("January 2")))
	}
	var also []string
	many := false
	for _, x := range w.Troubles {
		if x != t && x.Event != 0 && !x.Over && x.Severity >= 2 && len(also) < 2 {
			also = append(also, noun(x))
			if verb(x, "", "s") != "" {
				many = true
			}
		}
	}
	if len(also) > 0 {
		out = append(out, "Elsewhere, "+list(also)+" "+map[bool]string{true: "is", false: "are"}[len(also) == 1 && !many]+" also slowing traffic.")
	}
	return strings.Join(out, " ")
}

// goesOn is a report from the middle of a long trouble.
func (w *World) goesOn(t *Trouble) string {
	n := w.tally(t, t.From, w.Now)
	p1 := fmt.Sprintf("%s %s gone on for %s and %s expected to last until about %s.", sentence(noun(t)), verb(t, "has", "have"), span(w.Now.Sub(t.From)), verb(t, "is", "are"), w.until(t.To))
	p2 := fmt.Sprintf("So far %s been late by 15 minutes or more, %s been cancelled and %s been diverted, of %s in the area.",
		have(n.late, "flight"), have(n.cancelled, ""), have(n.diverted, ""), number(n.legs))
	return article(p1, p2)
}

func have(n int, what string) string {
	s := number(n)
	if what != "" {
		s = count(n, what)
		if n == 0 {
			s = "no " + what + "s"
		}
	}
	if n == 1 {
		return s + " has"
	}
	return s + " have"
}

// ends is the article about a trouble that is over, and what it did.
func (w *World) ends(t *Trouble, n tally) string {
	p1 := fmt.Sprintf("%s ended at %s after %s.", sentence(noun(t)), zulu(t.To), span(t.To.Sub(t.From)))
	p2 := fmt.Sprintf("Of %s in the area %s late by 15 minutes or more, %s cancelled and %s diverted.", count(n.legs, "flight"), were(n.late), were(n.cancelled), were(n.diverted))
	if t.Airline != "" {
		p2 = strings.Replace(p2, "in the area", "of the airline", 1)
	}
	if n.worst != nil {
		p2 += fmt.Sprintf(" The longest delay was %s, for %s from %s to %s.", span(n.worst.Delay()), n.worst.Callsign, w.Net.Airports[n.worst.From].Name, w.Net.Airports[n.worst.To].Name)
	}
	for _, p := range w.Programs {
		if p.Cause == t.Event && p.Flights > 1 {
			p2 += fmt.Sprintf(" To keep the line in the air short, %s for %s were held on the ground and given a new time.", count(p.Flights, "flight"), short(w.Net.Airports[p.Airport].Name))
		}
	}
	p3 := ""
	// What is still out of place shows in the flights that are to come.
	later := 0
	for _, l := range w.Legs {
		if l.Status == Scheduled && l.EstOut.Sub(l.SchedOut) >= 15*time.Minute && w.touches(t, l) {
			later++
		}
	}
	switch {
	case later > 1:
		p3 = fmt.Sprintf("%s that have not left yet are still expected to leave late, because their aircraft or crews are out of place.", sentence(count(later, "flight")))
	case n.late+n.cancelled > 0:
		p3 = "The flights that are still to come are expected to leave on time again."
	}
	return article(p1, p2, p3)
}

func were(n int) string {
	if n == 1 {
		return "one was"
	}
	return number(n) + " were"
}

// daily is the summary of a day.
func (w *World) daily(from time.Time, all, home Stats, worst *Trouble) string {
	p1 := fmt.Sprintf("In the last 24 hours the simulated airlines flew %d flights, %.0f%% of them on time. %s cancelled and %s diverted.",
		all.Flown, all.OnTime*100, sentence(were(all.Cancelled)), were(all.Diverted))
	if b := w.Yesterday; b > 0 {
		switch d := (all.OnTime - b) * 100; {
		case d >= 3:
			p1 += fmt.Sprintf(" That is better than the day before, when %.0f%% were on time.", b*100)
		case d <= -3:
			p1 += fmt.Sprintf(" That is worse than the day before, when %.0f%% were on time.", b*100)
		}
	}
	w.Yesterday = all.OnTime
	p2 := ""
	late, flown, lines := map[string]int{}, map[string]int{}, map[string]int{}
	good := map[string]int{}
	for _, l := range w.Legs {
		if l.Status != In || l.EstIn.Before(from) || !l.EstIn.Before(w.Now) {
			continue
		}
		flown[l.From]++
		lines[l.Airline]++
		if l.Delay() >= 15*time.Minute {
			late[l.From]++
		} else {
			good[l.Airline]++
		}
	}
	if m := most(late, 1); len(m) > 0 && late[m[0]] >= 5 {
		p2 = fmt.Sprintf("Most late flights came from %s: %d of the %d that left there.", w.Net.Airports[m[0]].Name, late[m[0]], flown[m[0]])
	}
	best, share := "", 0.0
	for _, a := range sorted(lines) {
		if s := float64(good[a]) / float64(lines[a]); a != "N" && lines[a] >= 20 && s > share {
			best, share = a, s
		}
	}
	if best != "" {
		p2 += fmt.Sprintf(" Among the larger airlines %s was the most punctual, with %.0f%% on time.", airlineName(best), share*100)
	}
	if worst != nil {
		p2 += " The most serious disruption was " + noun(worst) + "."
	}
	p3 := fmt.Sprintf("%s handled %d flights, %.0f%% of them on time.", w.Net.Airports[w.Net.Home].Name, home.Flown, home.OnTime*100)
	return article(p1, strings.TrimSpace(p2), p3)
}
