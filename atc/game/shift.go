package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/replay"
	"github.com/mmp/vice/atc/viceair"
	"github.com/mmp/vice/atc/world"
)

// Kind of session.
type Kind string

const (
	Work     Kind = "shift"    // in the world
	Practice Kind = "practice" // made-up traffic, outside of the world
	Exam     Kind = "check"    // practice that is graded for a qualification or training
)

// Setup is everything a session is made from, besides the world. Together
// with the inputs it reproduces the session.
type Setup struct {
	ID       string        `json:"id"`
	Kind     Kind          `json:"kind"`
	Start    time.Time     `json:"start"`
	Length   time.Duration `json:"length"` // planned; a shift may end before or after
	Seed     uint64        `json:"seed"`
	Mode     policy.Mode   `json:"mode"`
	Behavior int           `json:"behavior,omitempty"` // engine.Behavior when it began
	Rules    string        `json:"rules,omitempty"`    // the version of the rules it began with
	Player   string        `json:"player"`
	Role     policy.Role   `json:"role"`
	// Facility is a center sector, or "" for the home airport.
	Facility  string   `json:"facility,omitempty"`
	Positions []string `json:"positions,omitempty"`
	// Relief has the player take over with a briefing. Otherwise they are on
	// position from the first second.
	Relief    bool    `json:"relief,omitempty"`
	Rate      int     `json:"rate,omitempty"` // of practice traffic
	ErrorRate float64 `json:"error_rate"`
	Calm      bool    `json:"calm,omitempty"`
	// Warm is for how long the airport has been running with others at every
	// position when the shift starts, and Quiet has it empty instead. Start is
	// the start of the shift, not of that.
	Warm   time.Duration  `json:"warm,omitempty"`
	Quiet  bool           `json:"quiet,omitempty"`
	Online []engine.Login `json:"online,omitempty"` // who is there on a simulated network
	// Strangers are its pilots, and Event is what goes on there.
	Strangers bool   `json:"strangers,omitempty"`
	Event     string `json:"event,omitempty"`

	Exercise string            `json:"exercise,omitempty"`
	Qual     string            `json:"qualification,omitempty"` // that a check is for
	Mentor   string            `json:"mentor,omitempty"`
	Trainee  bool              `json:"trainee,omitempty"`
	InCharge bool              `json:"in_charge,omitempty"`
	Override bool              `json:"override,omitempty"`
	Closures map[string]string `json:"closures,omitempty"`
	Short    []coord.Change    `json:"short,omitempty"` // positions that nobody is there for
	Scenario string            `json:"scenario,omitempty"`
	Events   []Happens         `json:"events,omitempty"`
	Plans    []string          `json:"plans,omitempty"`   // flight plans with something wrong; see engine.PlanCases
	Only     string            `json:"only,omitempty"`    // departures or arrivals
	Runways  string            `json:"runways,omitempty"` // the runways to begin with
	Academy  string            `json:"academy,omitempty"` // the attempt at a lesson of the academy that it is for
}

// configure builds a session's airspace. w is changed by the session.
func (u Setup) configure(e *Env, w *world.World) (engine.Config, *bridge, error) {
	f := e.facility(u.Facility)
	if f == nil {
		return engine.Config{}, nil, fmt.Errorf("there is no facility %q", u.Facility)
	}
	from := u.Start.Add(-u.Warm)
	cfg := viceair.ConfigFor(f, from, u.Seed)
	cfg.Calm, cfg.LogDir, cfg.Flow = u.Calm, e.LogDir, u.Runways
	ec := engine.Config{Facility: f, Seed: u.Seed, Mode: u.Mode, Rules: u.Rules, ErrorRate: u.ErrorRate, Player: u.Player, Role: u.Role, InCharge: u.InCharge,
		Ramp: true, PushControl: u.Kind != Work, Online: u.Online, Strangers: u.Strangers, Field: u.Kind != Exam && u.Scenario == "", Plans: u.Plans, Flow: u.Runways,
		Area: func(callsign string) string { return area(airlineOf(callsign)) }}
	if !u.Relief && u.Warm == 0 {
		ec.Positions = u.Positions
	}
	if cfg.Enroute { // its traffic is the scenario's, not the world's
		air, err := viceair.Open(cfg, nil)
		ec.Air = air
		return ec, nil, err
	}
	var b *bridge
	air, err := viceair.Open(cfg, func(c *viceair.Catalog) viceair.Traffic {
		if u.Kind != Work {
			t := steady(c, from, u.Warm+u.Length+10*time.Minute, u.Rate, u.Seed, u.Quiet, u.Kind == Exam || u.Scenario != "")
			switch u.Only {
			case "departures":
				t.Arrivals = nil
			case "arrivals":
				t.Departures = nil
			}
			return t
		}
		b = &bridge{w: w, cat: c, legs: map[string]string{}, entry: map[string]time.Time{}, skipped: map[string]bool{}, flights: map[string]*engine.Flight{}}
		return b.traffic(from, from.Add(-viceair.Warmup+time.Second))
	})
	if err != nil {
		return ec, nil, err
	}
	ec.Air = air
	if b != nil {
		b.air = air
		ec.World = b
	}
	return ec, b, nil
}

// Shift is a session that is going on.
type Shift struct {
	Setup
	*engine.Session
	Tape   replay.Recording
	World  *world.World // nil in practice
	bridge *bridge
	env    *Env
}

// begin starts a session, or brings one back to where it was.
func (u Setup) begin(e *Env, w *world.World, inputs []engine.Input, ticks int) (*Shift, error) {
	if u.Kind != Work {
		w = nil
	}
	ec, b, err := u.configure(e, w)
	if err != nil {
		return nil, err
	}
	s, err := engine.New(ec)
	if err != nil {
		return nil, err
	}
	sh := &Shift{Setup: u, Session: s, World: w, bridge: b, env: e}
	if u.Warm == 0 {
		sh.Tape.Record(s)
	}
	if inputs == nil { // new
		var names []string
		for tw := range u.Closures {
			names = append(names, tw)
		}
		slices.Sort(names)
		for _, tw := range names {
			if _, err := s.Do(engine.Input{Who: "facility", Role: policy.RoleSupervisor, Kind: engine.DoClose, To: tw, Text: u.Closures[tw]}); err != nil {
				return nil, err
			}
		}
		if len(u.Short) > 0 {
			if _, err := s.Do(engine.Input{Who: "facility", Role: policy.RoleSupervisor, Kind: engine.DoReconfigure, Changes: u.Short}); err != nil {
				return nil, err
			}
		}
		if u.Warm > 0 {
			// Whoever had the positions until now works for a while. Nobody
			// sees that; it is how what goes on at the start came about.
			for range int(u.Warm / time.Second) {
				sh.Session.Step()
			}
			to := strings.Join(u.Positions, ",")
			if u.Relief {
				to = "" // after a briefing
			}
			role := u.Role
			if role == policy.RoleObserver { // who does nothing, and this is not something they do
				role = policy.RoleController
			}
			if _, err := s.Do(engine.Input{Who: u.Player, Role: role, Kind: engine.DoSignOn, To: to}); err != nil {
				return nil, err
			}
			sh.Tape.Record(s)
		}
		return sh, nil
	}
	for i := 0; ; {
		for ; i < len(inputs) && inputs[i].Tick <= s.Metrics().Ticks; i++ {
			_, _ = s.Do(inputs[i])
		}
		if s.Metrics().Ticks >= ticks {
			return sh, nil
		}
		sh.Session.Step() // what happened by itself is among the inputs
		if s.Metrics().Ticks > int(u.Warm/time.Second) {
			sh.Tape.Record(s)
		}
	}
}

// Step goes on by a second.
func (s *Shift) Step() {
	s.Session.Step()
	s.happens()
	s.Tape.Record(s.Session)
}

// Run goes on for a time.
func (s *Shift) Run(d time.Duration) {
	for range int(d / time.Second) {
		s.Step()
	}
}

// Act does something as the player.
func (s *Shift) Act(in engine.Input) (engine.Output, error) {
	in.Who, in.Role = s.Player, s.Role
	return s.Do(in)
}

// Elapsed is how long the session has been going on.
func (s *Shift) Elapsed() time.Duration { return s.Now().Sub(s.Start()) }

// Start is when the session began.
func (s *Shift) Start() time.Time { return s.Session.Start }

// Over reports whether the planned time is up. Nothing stops then.
func (s *Shift) Over() bool { return s.Length > 0 && s.Elapsed() >= s.Length }

// TakeOver begins the relief of a position by the player and returns the
// number of the relief and how many items its briefing has.
func (s *Shift) TakeOver(position string) (id int, items []string, err error) {
	if !slices.Contains(s.Positions, position) {
		return 0, nil, fmt.Errorf("this shift is not for %s", position)
	}
	out, err := s.Act(engine.Input{Kind: engine.DoRelief, From: position, To: s.Player})
	if err != nil {
		return 0, nil, err
	}
	for _, it := range out.Relief.Items {
		items = append(items, it.Topic+": "+it.Text)
	}
	return out.Relief.ID, items, nil
}

// SignOff hands the player's positions to AI controllers, each with a
// briefing.
func (s *Shift) SignOff() error {
	for _, pos := range s.Board.IDs() {
		if s.Board.Staff(pos) != s.Player || s.Board.Positions[pos].Into != "" {
			continue
		}
		out, err := s.Act(engine.Input{Kind: engine.DoRelief, From: pos, To: engine.AI + pos})
		if err != nil {
			return err
		}
		for i := range out.Relief.Items {
			if _, err := s.Act(engine.Input{Kind: engine.DoAck, ID: out.Relief.ID, Item: i}); err != nil {
				return err
			}
		}
		if _, err := s.Act(engine.Input{Kind: engine.DoFinishRelief, ID: out.Relief.ID}); err != nil {
			return err
		}
	}
	return nil
}

// worked is how long somebody was on any position, and which kinds.
func worked(events []event.Event, who string, kinds map[string]string) (time.Duration, []string, []string) {
	on := map[string]bool{}
	var total time.Duration
	var since time.Time
	var pos, ks []string
	set := func(p string, is bool, at time.Time) {
		was := len(on) > 0
		if is {
			on[p] = true
			if !slices.Contains(pos, p) {
				pos = append(pos, p)
				if !slices.Contains(ks, kinds[p]) {
					ks = append(ks, kinds[p])
				}
			}
		} else {
			delete(on, p)
		}
		switch now := len(on) > 0; {
		case now && !was:
			since = at
		case was && !now:
			total += at.Sub(since)
		}
	}
	for _, e := range events {
		switch e.Type {
		case "position.opened":
			set(e.Entity, e.Data["staff"] == who, e.Time)
		case "position.combined":
			set(e.Entity, on[e.Data["into"]], e.Time)
		case "relief.complete":
			set(e.Entity, e.Data["on"] == who, e.Time)
		}
	}
	if len(on) > 0 {
		total += events[len(events)-1].Time.Sub(since)
	}
	return total, pos, ks
}

// ErrBusy means that a shift is going on.
var ErrBusy = errors.New("a shift is in progress")

// Status describes a shift in a line.
func (s *Shift) Status() string {
	m := s.Metrics()
	return fmt.Sprintf("%s %sZ, %s, runways %s, %d departures and %d arrivals so far", s.ID, s.Now().UTC().Format("Jan 2 15:04:05"),
		strings.Join(s.Positions, "+"), s.Flow(), m.Departures, m.Arrivals)
}

// Autoplay has the player do what is suggested for a time, typed out in
// words like anything they would say. It is for tests and demonstrations.
// done, if not nil, hears of everything that was done.
func (s *Shift) Autoplay(d time.Duration, done func(*engine.Input, error)) {
	var next time.Time
	for range int(d / time.Second) {
		if !s.Now().Before(next) {
			if in := s.Advise(s.Player); in != nil {
				out, err := s.Act(*in)
				if err == nil && out.Result != nil && out.Clearance == nil {
					err = errors.New("not understood: " + out.Result.Reason)
				}
				if done != nil {
					done(in, err)
				}
				next = s.Now().Add(4 * time.Second)
			}
		}
		s.Step()
	}
}
