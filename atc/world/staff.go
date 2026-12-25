package world

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Rest between shifts, after FAA Order JO 7210.3FF 2-6-8: at least 10 hours
// after any shift, 12 around a midnight shift, and a day off after six.
const (
	offDuty  = 10 * time.Hour
	offNight = 12 * time.Hour
	inARow   = 6
)

// rested reports whether somebody may work a shift.
func (w *World) rested(p *Person, from time.Time, night bool) bool {
	need := offDuty
	if night || p.Night {
		need = offNight
	}
	return !p.Until.Add(need).After(from) && (p.Row < inARow || from.Sub(p.Until) >= 30*time.Hour)
}

// works books a shift.
func (w *World) works(p *Person, from, to time.Time, night bool) {
	if from.Sub(p.Until) >= 30*time.Hour {
		p.Row = 0
	}
	p.Row++
	p.Shifts++
	p.Until, p.Night = to, night
}

// charge says who is in charge of a shift without a supervisor: the most
// senior of those who are fully qualified (7210.3FF 2-6-2).
func (w *World) charge(d *Day, from, to time.Time) {
	var best *Person
	for _, x := range d.Roster {
		p := w.Person(x.Person)
		if !x.From.Equal(from) || p == nil {
			continue
		}
		if x.Kind == "supervisor" {
			return
		}
		if len(p.Kinds) >= min(3, len(w.Positions)) && (best == nil || p.Years > best.Years || p.Years == best.Years && p.ID < best.ID) {
			best = p
		}
	}
	if best != nil {
		d.Roster = append(d.Roster, Duty{best.ID, "in_charge", from, to})
	}
}

// Staff are the people who work here now, the most senior first.
func (w *World) Staff() []*Person {
	ps := slices.DeleteFunc(slices.Clone(w.People), func(p *Person) bool { return p.Left != "" })
	slices.SortStableFunc(ps, func(a, b *Person) int { return cmp.Or(cmp.Compare(b.Years, a.Years), strings.Compare(a.ID, b.ID)) })
	return ps
}

// careers moves people on, once in two weeks: somebody certifies on another
// position, is promoted, goes to another facility or retires, and somebody
// new comes.
func (w *World) careers() {
	days := int(dayStart(w.Now).Sub(dayStart(w.Started)).Hours() / 24)
	if w.Quiet || days == 0 || days%14 != 0 {
		return
	}
	r := w.rand("careers", w.Now.Unix())
	if days%364 == 0 {
		for _, p := range w.People {
			p.Years++
		}
	}
	staff := w.Staff()
	home := w.Net.Airports[w.Net.Home].Name

	// Whoever worked enough learns the next position.
	for _, p := range staff {
		if n := len(p.Kinds); p.Role == "controller" && n < len(w.Positions) && p.Shifts-p.Certified >= 8 {
			p.Certified = p.Shifts
			p.Kinds = append(p.Kinds, w.Positions[n])
			e := w.log("person.certified", p.ID, map[string]string{"kind": w.Positions[n]})
			w.post(p.Name+" certified", p.Name+" is now qualified on "+w.Positions[n]+" after "+fmt.Sprint(p.Shifts)+" shifts here.", "local", e.Seq)
			break
		}
	}
	// Somebody leaves.
	count := func(role string) (n int) {
		for _, p := range w.Staff() {
			if p.Role == role {
				n++
			}
		}
		return n
	}
	if len(staff) > 12 && r.IntN(2) == 0 {
		p := staff[r.IntN(len(staff))]
		where := "transferred to " + []string{"Potomac TRACON", "Washington Center", "Atlanta Tower", "Charlotte Tower", "Norfolk Tower"}[r.IntN(5)]
		if p.Years >= 24 {
			where = "retired"
		}
		p.Left = where
		e := w.log("person.left", p.ID, map[string]string{"why": where, "role": p.Role})
		text := fmt.Sprintf("%s has %s after %d years in the job.", p.Name, where, p.Years)
		w.post(p.Name+" leaves "+home, text, "local", e.Seq)
		if p.Trust >= 60 && p.Worked > 0 {
			w.Farewells = append(w.Farewells, p.ID)
		}
	}
	// Vacancies are filled from inside, by seniority.
	for _, v := range []struct {
		role, from string
		n, years   int
	}{{"supervisor", "mentor", 2, 8}, {"mentor", "controller", 3, 4}} {
		if count(v.role) >= v.n {
			continue
		}
		for _, p := range w.Staff() {
			if p.Role == v.from && p.Years >= v.years {
				p.Role = v.role
				e := w.log("person.promoted", p.ID, map[string]string{"role": v.role})
				w.post(p.Name+" is a new "+v.role, fmt.Sprintf("%s takes over as %s, chosen by seniority and qualification.", p.Name, v.role), "local", e.Seq)
				break
			}
		}
	}
	for len(w.Staff()) < 16 {
		p := w.recruit(r.IntN)
		e := w.log("person.joined", p.ID, map[string]string{"years": fmt.Sprint(p.Years)})
		w.post(p.Name+" joins "+home, fmt.Sprintf("%s begins on %s.", p.Name, strings.Join(p.Kinds, " and ")), "local", e.Seq)
	}
}

// recruit hires somebody whose name nobody had before.
func (w *World) recruit(intn func(int) int) *Person {
	used := map[string]bool{}
	for _, p := range w.People {
		used[p.Name] = true
	}
	name := ""
	for name == "" || used[name] {
		name = given[intn(len(given))] + " " + family[intn(len(family))]
	}
	p := &Person{ID: fmt.Sprintf("CTL-%02d", len(w.People)+1), Name: name, Role: "controller", Years: intn(6), Trust: 48 + intn(5), Patience: 1 + intn(5), Thorough: 1 + intn(5)}
	p.Kinds = slices.Clone(w.Positions[:min(len(w.Positions), 1+p.Years/2)])
	w.People = append(w.People, p)
	return p
}
