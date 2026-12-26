package game

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/world"
)

// mail has the people at the facility write to the player about what matters
// to them now: the next step of the training, a shift that nobody is there
// for, a closure that begins, a colleague whose job changed. Each is said
// once, and never more than two at a time, the most important first.
func (g *Game) mail() {
	p, w := g.Profile, g.World
	if p.Mode == policy.Sandbox {
		return
	}
	left := 2
	say := func(key string, from *world.Person, text string) {
		if left == 0 || from == nil || slices.ContainsFunc(p.Inbox, func(m career.Message) bool { return m.Key == key }) {
			return
		}
		left--
		p.Tell(w.Now, from.Name, text, "")
		p.Inbox[len(p.Inbox)-1].Key = key
	}
	boss := g.supervisor("")
	worked := slices.ContainsFunc(p.Shifts, func(s career.Shift) bool { return !s.Practice })

	g.fromAcademy(say)

	// The next step, from whoever teaches it.
	if s := p.Next(); !p.Academy && s != nil && len(p.Shifts) > 0 {
		teacher := boss
		for _, k := range s.Kinds {
			if ms := w.Mentors(k); len(ms) > 0 {
				teacher = ms[0]
			}
		}
		switch {
		case s.Ready:
			text := "You have everything together for " + s.Title + ". Take the check whenever you like; it can be repeated as often as you need."
			if weak := p.Weak(); len(weak) > 0 {
				text += " If you want to practise first, I would look at this: " + strings.TrimSuffix(weak[0].Why, ".") + "."
			}
			say("ready "+s.ID, teacher, text)
		case len(s.Missing) == 1:
			say("nearly "+s.ID, teacher, "You are almost there with "+s.Title+". Only this is missing: "+missing(s.Missing[0])+".")
		}
	}

	// A shift that nobody is there for, if the player may work it.
	next := w.Now.Add(30 * time.Hour)
	for _, d := range w.Days {
		if !worked || d.Start.Before(w.Now.Add(-24*time.Hour)) || d.Start.After(next) {
			continue
		}
		for _, k := range w.Positions {
			if !p.May(k, w.Now).OK || slices.ContainsFunc(d.Roster, func(x world.Duty) bool { return x.Kind == k && x.From.After(w.Now) }) {
				continue
			}
			if !slices.ContainsFunc(d.Roster, func(x world.Duty) bool { return x.Kind != k && x.From.After(w.Now) && x.From.Before(next) }) {
				continue
			}
			say(fmt.Sprintf("short %s %d", k, d.Start.Unix()/(7*86400)), boss, fmt.Sprintf("I have nobody for %s on %s. If you feel like it, the shift is yours. If not, we combine the position, and that is fine too.", k, d.Start.UTC().Format("January 2")))
		}
	}

	// Work on the field.
	for _, x := range w.Projects {
		if x.Close == "" || !worked {
			continue
		}
		switch {
		case x.State == "active":
			say("closed "+x.ID, boss, fmt.Sprintf("Before you sit down next time: taxiway %s is closed until %s (%s). Plan the taxi routes without it.", x.Close, x.To.Format("January 2"), strings.ToLower(x.Title[:1])+x.Title[1:]))
		case x.State == "done" && slices.ContainsFunc(p.Inbox, func(m career.Message) bool { return m.Key == "closed "+x.ID }):
			say("open "+x.ID, boss, fmt.Sprintf("Taxiway %s is open again. You can use the usual routes.", x.Close))
		}
	}

	// Colleagues whom the player has worked with.
	for _, c := range w.People {
		if c.Left != "" || c.Worked < 3 {
			continue
		}
		if c.Certified > 0 && len(c.Kinds) > 1 {
			say(fmt.Sprintf("certified %s %d", c.ID, len(c.Kinds)), c, fmt.Sprintf("I passed my check on %s! We have been on duty together %d times by now, so I wanted you to hear it from me.", c.Kinds[len(c.Kinds)-1], c.Worked))
		}
	}

	// A look back, now and then.
	n, last := 0, 0
	for _, s := range p.Shifts {
		if !s.Practice {
			n++
			last = s.Score
		}
	}
	for _, m := range []int{100, 50, 25, 10} {
		if n < m {
			continue
		}
		var early, late []int
		for _, s := range p.Shifts {
			if s.Practice {
				continue
			}
			if len(early) < 5 {
				early = append(early, s.Score)
			}
			if late = append(late, s.Score); len(late) > 5 {
				late = late[1:]
			}
		}
		a, b := mean(early), mean(late)
		text := fmt.Sprintf("That was shift number %d for you here. ", n)
		switch {
		case b >= a+3:
			text += fmt.Sprintf("Your first ones came to %d points on average and the latest to %d. It shows.", a, b)
		case b <= a-3:
			text += fmt.Sprintf("Your first ones came to %d points on average, the latest to %d. If something is bothering you, take a practice session or ask one of the mentors.", a, b)
		default:
			text += fmt.Sprintf("You are steady at about %d points, the last one at %d.", b, last)
		}
		say(fmt.Sprintf("shifts %d", m), boss, text)
		break
	}
}

// fromAcademy has the training department write: about an appointment that has
// come, a session that is worth taking next, an endorsement that is about to
// end, and an event. Nobody waits for an answer, and an appointment that was
// not kept stays open.
func (g *Game) fromAcademy(say func(key string, from *world.Person, text string)) {
	p, w, r := g.Profile, g.World, g.Academy
	if !p.Academy {
		return
	}
	staff := func(name string) *world.Person { return &world.Person{Name: name} }
	for _, b := range r.Booked {
		if m := academy.The.Module(b.Module); b.State == "booked" && m != nil && !b.At.After(w.Now) {
			say(fmt.Sprintf("booked %d", b.ID), staff(b.With), "I'm here for \""+m.Title+"\" whenever you are. There is no hurry; the appointment stays open.")
		}
	}
	if s := r.ActiveSolo(w.Now); s != nil && s.Until.Sub(w.Now) < 5*24*time.Hour {
		say("solo "+s.Kind+s.Until.Format(time.DateOnly), staff(academy.Staff[4].Name), fmt.Sprintf("Your solo endorsement for %s ends on %s. Take the check before that, or a session with a mentor to extend it.", s.Kind, s.Until.Format("January 2")))
	}
	if s := r.Suggest(); s != nil && len(r.Attempts) > 0 {
		key, text := "next "+s.Module+s.Exam+string(s.Mode), "For the next time I suggest \""+s.Title+"\": "+s.Why+"."
		if strings.HasPrefix(s.Why, "from your last session") {
			key += r.Attempts[len(r.Attempts)-1].ID
		}
		say(key, staff(academy.Teacher(s.Course)), text)
	}
	for d := range 6 {
		if at := w.Now.AddDate(0, 0, d); w.FlyIn(at) != "" && len(r.Held) > 0 {
			say("event "+at.Format(time.DateOnly), staff(academy.Staff[4].Name), fmt.Sprintf("The %s is on %s. Expect many small aircraft and most positions open. Everybody with a full qualification is welcome; solo endorsements do not count at events.", w.FlyIn(at), at.Add(-8*time.Hour).Format("Monday, January 2")))
			break
		}
	}
}

func mean(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n / max(1, len(xs))
}

// missing puts what the ladder lacks in words.
func missing(s string) string {
	if id, ok := strings.CutPrefix(s, "lesson "); ok {
		return "the lesson \"" + lessonTitle(id) + "\""
	}
	return s
}
