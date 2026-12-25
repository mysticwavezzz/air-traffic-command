package world

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Person is a made-up colleague at the facility.
type Person struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Role       string    `json:"role"` // controller, mentor or supervisor
	Years      int       `json:"years"`
	Kinds      []string  `json:"kinds"`       // of position they can work
	Trust      int       `json:"trust"`       // in the player, 0 to 100
	Patience   int       `json:"patience"`    // 1 to 5
	Thorough   int       `json:"thorough"`    // 1 to 5
	Worked     int       `json:"worked_with"` // shifts together
	LastChange uint64    `json:"last_change,omitempty"`
	Left       string    `json:"left,omitempty"`      // where to; they do not work here any more
	Shifts     int       `json:"shifts,omitempty"`    // worked here
	Certified  int       `json:"certified,omitempty"` // Shifts when they last learned a position
	Until      time.Time `json:"until,omitzero"`      // the end of their last shift
	Night      bool      `json:"night,omitempty"`     // which was a midnight shift
	Row        int       `json:"row,omitempty"`       // shifts without a day off
}

// Duty is somebody's shift on a position.
type Duty struct {
	Person string    `json:"person"`
	Kind   string    `json:"kind"`
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
}

var given = strings.Fields("Avery Blair Casey Devon Ellis Finley Greer Harper Indigo Jules Kerry Lane Morgan Noel Oakley Perry Quinn Reese Sage Tatum")
var family = strings.Fields("Aldermoor Brightwater Coldharbor Dunmarsh Eastvale Fernhollow Graymoor Hartswell Ironwood Juniperhill Kestrelby Longmere Millbrook Northgate Oakhurst Pinecrest Quarrystone Ravensford Stillwater Thornfield")

// hire fills the facility.
func (w *World) hire() {
	r := w.rand("people")
	g, f := r.Perm(len(given)), r.Perm(len(family))
	for i := range 16 {
		p := &Person{ID: fmt.Sprintf("CTL-%02d", i+1), Name: given[g[i]] + " " + family[f[i]], Role: "controller", Years: 1 + r.IntN(18),
			Trust: 45 + r.IntN(11), Patience: 1 + r.IntN(5), Thorough: 1 + r.IntN(5)}
		switch {
		case i < 2:
			p.Role, p.Years = "supervisor", 12+r.IntN(12)
		case i < 5:
			p.Role, p.Years = "mentor", 7+r.IntN(10)
		}
		n := min(len(w.Positions), 1+p.Years/2)
		p.Kinds = slices.Clone(w.Positions[:n])
		w.People = append(w.People, p)
	}
}

// shifts are the three of a day, in local solar hours.
var shifts = []struct {
	name     string
	from, to float64
}{{"morning", 6, 14}, {"evening", 14, 22}, {"night", 22, 30}}

// roster puts people on positions for a day. When too many are away, a
// position stays empty and is combined with another.
func (w *World) roster(d *Day) {
	r := w.rand("roster", d.Start.Unix())
	busy := map[string]bool{}
	for _, s := range shifts {
		from, to := w.clock(w.Net.Home, s.from), w.clock(w.Net.Home, s.to)
		var short []string
		for i := len(w.Positions) - 1; i >= 0; i-- {
			kind := w.Positions[i]
			if s.name == "night" && i%2 == 0 {
				continue // combined at night
			}
			found := false
			for _, k := range r.Perm(len(w.People)) {
				p := w.People[k]
				if busy[p.ID] || p.Left != "" || p.Role == "supervisor" || !slices.Contains(p.Kinds, kind) || !w.rested(p, from, s.name == "night") {
					continue
				}
				if busy[p.ID] = true; !w.Quiet && r.IntN(12) == 0 {
					continue // called in sick
				}
				w.works(p, from, to, s.name == "night")
				d.Roster = append(d.Roster, Duty{p.ID, kind, from, to})
				found = true
				break
			}
			if !found {
				short = append(short, kind)
			}
		}
		if len(short) > 0 {
			e := w.log("staffing.short", w.Net.Home, map[string]string{"shift": s.name, "positions": strings.Join(short, ",")})
			w.post("Staffing: nobody for "+strings.Join(short, " and ")+" on the "+s.name+" shift",
				article(fmt.Sprintf("Nobody is left who may work %s from %s to %s: those who are qualified are on duty already, resting between shifts, or called in sick.", list(short), zulu(from), zulu(to)),
					"The positions are combined with others until somebody can take them. Volunteers are welcome."), "local", e.Seq)
		}
	}
	for i, p := range w.People {
		if p.Role == "supervisor" && p.Left == "" {
			s := shifts[(i+int(d.Start.Unix()/86400))%2]
			d.Roster = append(d.Roster, Duty{p.ID, "supervisor", w.clock(w.Net.Home, s.from), w.clock(w.Net.Home, s.to)})
		}
	}
	for _, s := range shifts {
		w.charge(d, w.clock(w.Net.Home, s.from), w.clock(w.Net.Home, s.to))
	}
}

// OnDuty returns who is on the roster at a time.
func (w *World) OnDuty(at time.Time) []Duty {
	var out []Duty
	for _, d := range w.Days {
		for _, x := range d.Roster {
			if !at.Before(x.From) && at.Before(x.To) {
				out = append(out, x)
			}
		}
	}
	return out
}

func (w *World) Person(id string) *Person {
	for _, p := range w.People {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// Trusts changes what somebody thinks of the player because of something
// that happened between them.
func (w *World) Trusts(id string, by int, reason string, causes ...uint64) {
	p := w.Person(id)
	if p == nil {
		return
	}
	p.Trust = min(100, max(0, p.Trust+by))
	p.LastChange = w.log("relationship.changed", id, map[string]string{"by": fmt.Sprintf("%+d", by), "trust": fmt.Sprint(p.Trust), "reason": reason}, causes...).Seq
}

// Mentors returns those who can teach a kind of position, the best fit first.
func (w *World) Mentors(kind string) []*Person {
	var ms []*Person
	for _, p := range w.People {
		if p.Role == "mentor" && p.Left == "" && slices.Contains(p.Kinds, kind) {
			ms = append(ms, p)
		}
	}
	fit := func(p *Person) int { return p.Trust + 6*p.Patience + 6*p.Thorough }
	slices.SortStableFunc(ms, func(a, b *Person) int { return fit(b) - fit(a) })
	return ms
}

// Project changes the facility for a while.
type Project struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Close string    `json:"close,omitempty"` // the taxiway that is closed
	From  time.Time `json:"from"`
	To    time.Time `json:"to"`
	State string    `json:"state"` // planned, active or done
	Event uint64    `json:"event,omitempty"`
}

func (w *World) projects(taxiways []string) {
	r := w.rand("projects")
	at := dayStart(w.Started).AddDate(0, 0, 3+r.IntN(4))
	add := func(title, what string, days int) {
		w.Projects = append(w.Projects, &Project{ID: fmt.Sprintf("PRJ-%02d", len(w.Projects)+1), Title: title, Close: what, From: at, To: at.AddDate(0, 0, days), State: "planned"})
		at = at.AddDate(0, 0, days+4+r.IntN(8))
	}
	if w.Quiet {
		return
	}
	for i, k := range r.Perm(len(taxiways)) {
		if i == 2 {
			break
		}
		add("Taxiway "+taxiways[k]+" pavement repair", taxiways[k], 3+r.IntN(6))
	}
	add("Surface display modernization", "", 10)
}

// advance moves projects on at the start of a day. Whoever runs a session
// applies closures only between shifts.
func (w *World) advance() {
	for _, p := range w.Projects {
		state := p.State
		switch {
		case !w.Now.Before(p.To):
			state = "done"
		case !w.Now.Before(p.From):
			state = "active"
		}
		if state == p.State {
			if p.State == "planned" && p.From.Sub(w.Now) == 48*time.Hour {
				e := w.log("project.announced", p.ID, map[string]string{"title": p.Title, "from": p.From.Format(time.DateOnly), "to": p.To.Format(time.DateOnly)})
				body := "Work is planned from " + p.From.Format("January 2") + " to " + p.To.Format("January 2") + ", " + span(p.To.Sub(p.From)) + "."
				if p.Close != "" {
					body = article(body, "Taxiway "+p.Close+" will be closed for all of that time. Ground control has to route aircraft around it, and the shifts in those days begin with it closed.")
				} else {
					body = article(body, "No taxiway or runway is closed for it.")
				}
				w.post("Coming up: "+p.Title, body, "local", e.Seq)
			}
			continue
		}
		p.State = state
		e := w.log("project."+state, p.ID, map[string]string{"title": p.Title, "closes": p.Close}, p.Event)
		p.Event = e.Seq
		body := map[string]string{"active": "Work has begun.", "done": "Work is complete and everything is open again."}[state]
		if state == "active" && p.Close != "" {
			body = article(body+" Taxiway "+p.Close+" is closed until "+p.To.Format("January 2")+".", "Until then ground control takes aircraft around it, which makes some taxi routes longer.")
		}
		w.post(p.Title, body, "local", e.Seq)
	}
}

// Closures returns what is closed at the facility now, with the reason.
func (w *World) Closures() map[string]string {
	m := map[string]string{}
	for _, p := range w.Projects {
		if p.State == "active" && p.Close != "" {
			m[p.Close] = p.Title
		}
	}
	return m
}
