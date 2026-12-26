package game

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/review"
)

// Scenario is a situation to practise. The weather is what was recorded at
// the time it begins; the traffic and the story are made up.
type Scenario struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Kind     string    `json:"kind"`           // of position
	Also     []string  `json:"also,omitempty"` // worked along with it
	Subjects []string  `json:"subjects"`       // lessons
	Story    string    `json:"story"`
	BasedOn  string    `json:"based_on,omitempty"` // the kind of event in history it teaches about
	Start    time.Time `json:"start"`
	Minutes  int       `json:"minutes"`
	Rate     int       `json:"rate,omitempty"`
	Errors   float64   `json:"errors"` // how often crews mishear, 1 is normal
	Events   []Happens `json:"events,omitempty"`
	Goals    Goals     `json:"goals"`
	// Facility is where it is, if not at home; it takes place under the rules
	// of the virtual career there.
	Facility string   `json:"facility,omitempty"`
	Plans    []string `json:"plans,omitempty"`
	Only     string   `json:"only,omitempty"`
	Quiet    bool     `json:"quiet,omitempty"`
	Calm     bool     `json:"calm,omitempty"`
	Flow     string   `json:"flow,omitempty"` // the runway configuration to begin with
}

// Happens is something the facility does during a session.
type Happens struct {
	After int    `json:"after_s"`
	Kind  string `json:"kind"` // close, reopen, fault, push_control, runways or reroute
	What  string `json:"what"` // a runway, a taxiway, or "taxiway" or "other-runway" for a suitable one; what fails; on or off
	Text  string `json:"text,omitempty"`
}

// Goals are what counts as having done it.
type Goals struct {
	Score    int      `json:"score"`
	Aircraft int      `json:"aircraft"`
	Without  []string `json:"without,omitempty"` // findings on these rules
	Shows    []Shown  `json:"shows,omitempty"`
}

// Shown is something that the log has to show the player did.
type Shown struct {
	What  string `json:"what"`          // in words
	Event string `json:"event"`         // its type
	Has   string `json:"has,omitempty"` // in its data
	Any   bool   `json:"any,omitempty"` // it need not be the player who is behind it
	Least int    `json:"least"`
}

// Lacks lists what was to be done and is not in the log.
func (x Scenario) Lacks(events []event.Event, who string) []string {
	var out []string
	for _, w := range x.Goals.Shows {
		n := 0
		for _, e := range events {
			if e.Type != w.Event || !w.Any && e.Actor != who {
				continue
			}
			if w.Has == "" || slices.ContainsFunc(slices.Collect(maps.Values(e.Data)), func(v string) bool { return strings.Contains(v, w.Has) }) {
				n++
			}
		}
		if n < w.Least {
			out = append(out, fmt.Sprintf("%s: done %d times, %d are needed", w.What, n, w.Least))
		}
	}
	return out
}

//go:embed scenarios.json
var scenarioFile []byte

// Scenarios are all of them.
var Scenarios = func() (ss []Scenario) {
	if err := json.Unmarshal(scenarioFile, &ss); err != nil {
		panic(err)
	}
	return ss
}()

// ScenarioFor returns a scenario by its ID, or nil.
func ScenarioFor(id string) *Scenario {
	if i := slices.IndexFunc(Scenarios, func(s Scenario) bool { return s.ID == id }); i >= 0 {
		return &Scenarios[i]
	}
	return nil
}

// Judge says whether the goals were reached, and if not why.
func (x Scenario) Judge(r review.Report) (bool, []string) {
	ok, why := review.Exercise{Score: x.Goals.Score, Aircraft: x.Goals.Aircraft}.Grade(r)
	for _, a := range r.Advice {
		if !a.Good && slices.Contains(x.Goals.Without, a.Rule) {
			ok, why = false, append(why, "it was to be done without this: "+a.Text)
		}
	}
	return ok, why
}

// scenario fills in a session from a scenario.
func (g *Game) scenario(u *Setup, o *ShiftOptions) error {
	x := ScenarioFor(o.Scenario)
	if o.Recipe != nil {
		x = o.Recipe
	}
	switch {
	case x == nil:
		return fmt.Errorf("no scenario %q", o.Scenario)
	case o.Kind != Practice && o.Recipe == nil:
		return errors.New("scenarios are for practice")
	}
	at := g.Env.Facility
	if x.Facility != "" {
		if at = g.Env.facility(x.Facility); at == nil {
			return fmt.Errorf("there is no facility %q", x.Facility)
		}
		u.Mode = policy.Virtual
		if at != g.Env.Facility {
			u.Facility = at.ID
		}
	} else if x.Kind == "center" {
		if len(g.Env.Sectors) == 0 {
			return errors.New("there is no center sector")
		}
		at = g.Env.Sectors[0]
	}
	o.Positions, o.TopDown, o.Role = nil, false, policy.RoleController
	for _, k := range append([]string{x.Kind}, x.Also...) {
		o.Positions = append(o.Positions, at.PositionOf(k).ID)
	}
	u.Scenario, u.Start, u.Length, u.Rate, u.ErrorRate, u.Calm = x.ID, x.Start, time.Duration(x.Minutes)*time.Minute, x.Rate, x.Errors, x.Calm
	u.Plans, u.Only, u.Quiet = x.Plans, x.Only, x.Quiet
	if o.Academy != "" {
		u.Runways = x.Flow
		// Somebody is at each of the positions below, so that they are not the
		// student's as well.
		for i, k := range below[x.Kind] {
			if p := at.PositionOf(k); p != nil && !slices.Contains(o.Positions, p.ID) {
				u.Online = append(u.Online, engine.Login{Position: p.ID, Name: virtualNames[i+3], From: x.Start.Add(-time.Hour), To: x.Start.Add(12 * time.Hour)})
			}
		}
	} else if x.Flow != "" {
		u.Events = append(u.Events, Happens{After: 1, Kind: "runways", What: x.Flow})
	}
	u.Role, u.Relief = policy.RoleController, false
	for _, h := range x.Events {
		var err error
		if h.Kind != "close" && h.Kind != "reopen" {
			u.Events = append(u.Events, h)
			continue
		}
		if h.What, err = suitable(at, h.What); err != nil {
			return err
		}
		u.Events = append(u.Events, h)
	}
	return nil
}

// suitable picks something that can be closed with the airport still working.
func suitable(f *facility.Facility, what string) (string, error) {
	switch what {
	case "taxiway":
		c := closable(f)
		if len(c) == 0 {
			return "", errors.New("no taxiway can be closed here")
		}
		return c[len(c)/2], nil
	case "other-runway":
		if len(f.Runways) < 2 {
			return "", errors.New("there is only one runway")
		}
		short := slices.MinFunc(f.Runways, func(a, b facility.Runway) int { return int(a.LengthFt - b.LengthFt) })
		return short.ID, nil
	}
	return what, nil
}

// id tells the faults of an exercise apart.
func (h Happens) id() string { return fmt.Sprintf("exercise %d", h.After) }

// happens does what is due in the facility at this second.
func (s *Shift) happens() {
	for _, h := range s.Events {
		if h.Kind == "fault" || h.After == s.Metrics().Ticks {
			s.happen(h)
		}
	}
}

func (s *Shift) happen(h Happens) {
	in := engine.Input{Who: "facility", Role: policy.RoleSupervisor, Kind: engine.DoClose, To: h.What, Text: h.Text}
	switch h.Kind {
	case "reopen":
		in.Kind = engine.DoReopen
	case "push_control":
		in.Kind, in.Outcome, in.To = engine.DoPushControl, h.What, ""
	case "runways":
		in.Kind = engine.DoRunways
	case "reroute":
		in.Kind, in.Callsign = engine.DoReroute, ""
	case "fault":
		// It waits for an aircraft that it can happen to.
		if s.Metrics().Ticks < h.After || slices.ContainsFunc(s.Inputs, func(o engine.Input) bool { return o.Kind == engine.DoFault && o.Text == h.id() }) {
			return
		}
		if in.Callsign = s.Faulty(s.Player); in.Callsign != "" {
			in.Kind, in.Text = engine.DoFault, h.id()
			_, _ = s.Do(in)
		}
		return
	}
	_, _ = s.Do(in)
}

// Drill is something the coach suggests.
type Drill struct {
	Focus    career.Focus `json:"focus"`
	Lesson   string       `json:"lesson"`
	Scenario string       `json:"scenario,omitempty"`
	Title    string       `json:"title,omitempty"`
	Kind     string       `json:"kind,omitempty"`
	Why      string       `json:"why"`
}

// Coach suggests what to practise from how the player has been doing: for
// each weak subject its lesson and the scenario about it that was done least
// and still lies within what the player has learned.
func (g *Game) Coach() []Drill {
	done := map[string]int{}
	for _, s := range g.Profile.Shifts {
		done[s.Scenario]++
	}
	out := []Drill{}
	used := map[string]bool{}
	for _, f := range g.Profile.Weak() {
		d := Drill{Focus: f, Lesson: f.Subject, Why: f.Why}
		var best *Scenario
		for i := range Scenarios {
			x := &Scenarios[i]
			if used[x.ID] || !slices.Contains(x.Subjects, f.Subject) || !g.started(x.Kind) {
				continue
			}
			if best == nil || done[x.ID] < done[best.ID] || done[x.ID] == done[best.ID] && x.Subjects[0] == f.Subject && best.Subjects[0] != f.Subject {
				best = x
			}
		}
		if best != nil {
			used[best.ID] = true
			d.Scenario, d.Title, d.Kind = best.ID, best.Title, best.Kind
		}
		if out = append(out, d); len(out) == 3 {
			break
		}
	}
	return out
}

// started reports whether the player has worked a kind of position or is
// next to learn it, so that the coach does not send them somewhere new.
func (g *Game) started(kind string) bool {
	if g.Profile.May(kind, g.World.Now).OK {
		return true
	}
	return slices.ContainsFunc(g.Profile.Shifts, func(s career.Shift) bool { return slices.Contains(s.Kinds, kind) })
}

// learned tells the coach what a report shows.
func learned(r review.Report, kinds []string) []career.Observed {
	if !r.Rated {
		return nil
	}
	by := map[string]*career.Observed{}
	at := func(id string) *career.Observed {
		if by[id] == nil {
			by[id] = &career.Observed{Subject: id, Score: -1}
		}
		return by[id]
	}
	main := map[string]string{"delivery": "clearance", "ground": "ground", "tower": "tower", "approach": "radar", "center": "enroute"}
	for _, p := range r.Parts {
		switch p.Name {
		case "communication":
			at("radio").Score = float64(p.Score)
		case "coordination":
			at("coordination").Score = float64(p.Score)
		case "safety", "service":
			for _, k := range kinds {
				if o := at(main[k]); o.Score < 0 {
					o.Score = float64(p.Score)
				} else {
					o.Score = min(o.Score, float64(p.Score))
				}
			}
		}
	}
	for _, a := range r.Advice {
		if !a.Good && a.Lesson != "" {
			at(a.Lesson).Faults += max(1, len(a.Evidence)/3)
		}
	}
	var out []career.Observed
	for _, l := range career.Lessons() {
		if o := by[l.ID]; o != nil {
			out = append(out, *o)
		}
	}
	return out
}
