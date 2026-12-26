// Package game puts the parts together: a save with a world, a player's
// career, shifts and what follows from them. A user interface talks to this
// package and to the session of a shift, and to nothing below.
//
// Simulation only. Not for real-world ATC, flight planning or certification.
package game

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/llm"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/replay"
	"github.com/mmp/vice/atc/review"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/atc/viceair"
	"github.com/mmp/vice/atc/world"
)

// App is what saves are marked with.
const App = "atc 0.2-alpha.2c"

// Env is what does not belong to a save.
type Env struct {
	Facility *facility.Facility   // the airport that a career is built around
	Sectors  []*facility.Facility // of the center next door, each worked by itself
	Airports []*facility.Facility // others, for practice; the world with its airlines goes on at Facility
	LogDir   string
	LLM      *llm.Client      // nil for none
	History  *world.History   // recorded traffic for new worlds, or nil
	Clock    func() time.Time // the wall clock

	once *sync.Once
	cat  *viceair.Catalog
	err  error
}

// NewEnv sets up every facility that there is a file for.
func NewEnv(logDir string) (*Env, error) {
	f, err := facility.Builtin("KRIC")
	if err != nil {
		return nil, err
	}
	var sectors, airports []*facility.Facility
	for _, id := range facility.Builtins() {
		x, err := facility.Builtin(id)
		if err != nil {
			return nil, err
		}
		if x.Airspace.Enroute {
			sectors = append(sectors, x)
		} else if x.ID != f.ID {
			airports = append(airports, x)
		}
	}
	return &Env{Facility: f, Sectors: sectors, Airports: airports, LogDir: logDir, Clock: time.Now, once: &sync.Once{}}, nil
}

// away are the facilities other than the home airport.
func (e *Env) away() []*facility.Facility { return slices.Concat(e.Sectors, e.Airports) }

// facility returns one by its ID; "" is the home airport. It is nil if there
// is none.
func (e *Env) facility(id string) *facility.Facility {
	if id == "" || id == e.Facility.ID {
		return e.Facility
	}
	for _, f := range e.away() {
		if f.ID == id {
			return f
		}
	}
	return nil
}

// Position finds a position that can be worked, and the facility it is in.
func (e *Env) Position(id string) (*facility.Position, *facility.Facility) {
	if p := e.Facility.Position(id); p != nil && p.Kind != "center" {
		return p, e.Facility
	}
	for _, f := range e.away() {
		if p := f.Position(id); p != nil {
			return p, f
		}
	}
	return nil, nil
}

// catalog lists what can be flown.
func (e *Env) catalog() (*viceair.Catalog, error) {
	e.once.Do(func() {
		c := viceair.Richmond(DefaultStart, 1)
		c.Calm, c.LogDir = true, e.LogDir
		var a *viceair.Air
		if a, e.err = viceair.Open(c, nil); e.err == nil {
			e.cat = a.Catalog()
		}
	})
	return e.cat, e.err
}

// Airlines lists those that fly to or from the facility, with what they are
// called on the radio.
func (e *Env) Airlines() ([]callsign.Name, error) {
	c, err := e.catalog()
	if err != nil {
		return nil, err
	}
	var ns []callsign.Name
	for _, r := range slices.Concat(c.Departures, c.Arrivals) {
		t := viceair.Telephony(r.Airline + "1")
		if t != "" && !slices.ContainsFunc(ns, func(n callsign.Name) bool { return n.ICAO == r.Airline }) {
			ns = append(ns, callsign.Name{ICAO: r.Airline, Telephony: t})
		}
	}
	slices.SortFunc(ns, func(a, b callsign.Name) int { return strings.Compare(a.ICAO, b.ICAO) })
	return ns, nil
}

func (e *Env) kinds() map[string]string {
	m := map[string]string{}
	for _, p := range e.Facility.Positions {
		m[p.ID] = p.Kind
	}
	for _, f := range e.away() {
		for _, p := range f.Positions {
			m[p.ID] = p.Kind
		}
	}
	return m
}

// DefaultStart is when a world begins if nothing else is asked for. Recorded
// weather is available for the months after it.
var DefaultStart = time.Date(2025, 9, 15, 12, 0, 0, 0, time.UTC)

// Options for a new save.
type Options struct {
	ID     string
	Name   string // of the save
	Player string // what the player is called
	Mode   policy.Mode
	Start  time.Time
	Seed   uint64
	Daily  int  // departures from the home airport on an ordinary day
	Quiet  bool // no trouble in the world
	// Classic keeps the short lessons and checks of earlier versions for the
	// steps of a virtual career, instead of the academy.
	Classic bool
}

// Settings of a save.
type Settings struct {
	Cap       time.Duration `json:"cap"` // on how long the world goes on by itself
	ErrorRate float64       `json:"error_rate"`
	Seed      uint64        `json:"seed"`
	Sessions  int           `json:"sessions"` // so far
	Cases     int           `json:"cases"`
	Inquiries int           `json:"inquiries"`
	Rules     string        `json:"rules,omitempty"` // the version of the rules it was last played with
	Left      time.Time     `json:"left"`            // when it was last stored, by the wall clock
}

// live is a shift that has been saved in progress.
type live struct {
	Setup  Setup          `json:"setup"`
	Inputs []engine.Input `json:"inputs"`
	Ticks  int            `json:"ticks"`
	Digest string         `json:"digest"`
}

// Record is a session that has ended.
type Record struct {
	Setup     Setup          `json:"setup"`
	Inputs    []engine.Input `json:"inputs"`
	Ticks     int            `json:"ticks"`
	Digest    string         `json:"digest"`
	End       time.Time      `json:"end"`
	Report    review.Report  `json:"report"`
	Cases     []string       `json:"cases,omitempty"`
	Inquiries []string       `json:"inquiries,omitempty"`
	Passed    *bool          `json:"passed,omitempty"` // for a check
	Notes     []string       `json:"notes,omitempty"`
	Events    int            `json:"events"`
}

// Lasted is how long the session was, or 0 if the record does not say. The
// clock moves a second a tick, so that older records say it as well.
func (r *Record) Lasted() time.Duration {
	if !r.End.IsZero() && !r.Setup.Start.IsZero() && r.End.After(r.Setup.Start) {
		return r.End.Sub(r.Setup.Start)
	}
	return time.Duration(max(0, r.Ticks)) * time.Second
}

// Game is a save that is open. It is not safe for concurrent use.
type Game struct {
	Env       *Env
	St        *store.Store
	Save      store.Save
	Settings  Settings
	Profile   *career.Profile
	World     *world.World
	Cases     []*review.Case
	Inquiries []*review.Inquiry
	Shift     *Shift // nil if none is going on
	Academy   *academy.Record
	Lesson    *Lesson // with an instructor, or nil
	Away      *world.Summary

	pending *live
	written uint64 // the last world event that is stored
}

const player = "player" // in events; the name is only in the profile

// ErrPending means that a shift was saved in progress and waits to be
// resumed or abandoned.
var ErrPending = errors.New("a saved shift is in progress")

// Create makes a save.
func Create(e *Env, st *store.Store, o Options) (*Game, error) {
	if o.Start.IsZero() {
		o.Start = DefaultStart
	}
	if o.Daily <= 0 {
		o.Daily = 110
	}
	if o.ID == "" || o.Name == "" {
		return nil, errors.New("a save needs an ID and a name")
	}
	if o.Player == "" {
		o.Player = "Player"
	}
	c, err := e.catalog()
	if err != nil {
		return nil, err
	}
	n, err := network(c, o.Daily)
	if err != nil {
		return nil, err
	}
	n.Observed = observed(n.Home)
	if e.History != nil {
		e.History.Weigh(&n)
	}
	w, err := world.New(world.Config{ID: o.ID, Seed: o.Seed, Start: o.Start, Net: n, Positions: []string{"delivery", "ground", "tower", "approach"},
		Taxiways: closable(e.Facility), Quiet: o.Quiet || o.Mode == policy.Sandbox})
	if err != nil {
		return nil, err
	}
	p, err := career.New(player, o.Player, o.Mode, w.Now)
	if err != nil {
		return nil, err
	}
	p.Academy = o.Mode == policy.Virtual && !o.Classic
	now := e.Clock().UTC()
	g := &Game{Env: e, St: st, Save: store.Save{ID: o.ID, Name: o.Name, Mode: string(o.Mode), Created: now, Updated: now, App: App},
		Settings: Settings{Cap: world.DefaultCap, ErrorRate: 1, Seed: o.Seed, Rules: policy.RuleSet}, Profile: p, World: w, Academy: academy.NewRecord()}
	g.Academy.Free = o.Mode == policy.Sandbox
	if ms := w.Mentors("ground"); len(ms) > 0 && o.Mode != policy.Sandbox {
		first := lessonTitle("orientation")
		if p.Academy {
			first = academy.The.Modules[0].Title + ", in the academy"
		}
		p.Mentor = ms[0].ID
		p.Tell(w.Now, ms[0].Name, "Welcome. I will be with you while you learn. Start with the lesson \""+first+"\". The simulation keeps going when you are away, so take the time you need.", "")
	}
	if err := st.Create(g.Save); err != nil {
		return nil, err
	}
	return g, g.Store()
}

// Open reads a save. If it was left without a shift in progress, the world
// goes on for as long as the player was away, up to a limit.
func Open(e *Env, st *store.Store, id string) (*Game, error) {
	sv, err := st.Get(id)
	if err != nil {
		return nil, err
	}
	g := &Game{Env: e, St: st, Save: sv, Profile: &career.Profile{}, Academy: academy.NewRecord()}
	if err := st.Read(id, "settings", "", &g.Settings); err != nil {
		return nil, err
	}
	if err := st.Read(id, "profile", "", g.Profile); err != nil {
		return nil, err
	}
	if err := g.Profile.Validate(); err != nil {
		return nil, err
	}
	if g.World, err = g.readWorld("world"); err != nil {
		return nil, err
	}
	g.written = g.World.Head - 1
	if e.History != nil && g.World.Net.Hours == nil && g.World.Net.Traffic != "" {
		e.History.Profile(&g.World.Net) // a world from before it had these
	}
	if was := g.Settings.Rules; was != policy.RuleSet {
		// Shifts that were worked keep the rules they had.
		g.Settings.Rules = policy.RuleSet
		g.Profile.Tell(g.World.Now, "the training department", "The rules of the simulation have changed since you were last here (version "+policy.RuleSet+"). New shifts go by them. What you have worked is not judged again.", "")
	}
	if err := st.Verify(id, "world", g.World.Digest); err != nil {
		return nil, err
	}
	ids, err := st.Docs(id, "case")
	if err != nil {
		return nil, err
	}
	for _, c := range ids {
		k := &review.Case{}
		if err := st.Read(id, "case", c, k); err != nil {
			return nil, err
		}
		g.Cases = append(g.Cases, k)
	}
	if ids, err = st.Docs(id, "inquiry"); err != nil {
		return nil, err
	}
	for _, c := range ids {
		k := &review.Inquiry{}
		if err := st.Read(id, "inquiry", c, k); err != nil {
			return nil, err
		}
		g.Inquiries = append(g.Inquiries, k)
	}
	if err := st.Read(id, "academy", "", g.Academy); err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	g.Academy.Fix()
	g.Academy.Free = g.Profile.Mode == policy.Sandbox
	g.migrate()
	l := &live{}
	switch err := st.Read(id, "live", "", l); {
	case err == nil && l.Setup.ID != "":
		g.pending = l
		return g, nil // the world waits for the shift
	case err != nil && !errors.Is(err, store.ErrNotFound):
		return nil, err
	}
	if away := e.Clock().Sub(g.Settings.Left); away >= world.Tick {
		sum := g.World.CatchUp(away, g.Settings.Cap)
		g.Away = &sum
		g.proceed()
		return g, g.Store()
	}
	return g, nil
}

func pack(v any) ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if err := json.NewEncoder(z).Encode(v); err != nil {
		return nil, err
	}
	err := z.Close()
	return b.Bytes(), err
}

func unpack(b []byte, v any) error {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return err
	}
	return json.NewDecoder(io.LimitReader(z, 1<<30)).Decode(v)
}

func (g *Game) readWorld(id string) (*world.World, error) {
	var b []byte
	if err := g.St.Read(g.Save.ID, "world", id, &b); err != nil {
		return nil, err
	}
	w := &world.World{}
	if err := unpack(b, w); err != nil {
		return nil, fmt.Errorf("%w: world %s: %v", store.ErrCorrupt, id, err)
	}
	return w, w.Resume(observed(w.Net.Home))
}

// Store writes the save. While a shift is going on, that is all of it up to
// the start of the shift, and the shift itself.
func (g *Game) Store(extra ...store.Doc) error {
	g.Settings.Left = g.Env.Clock().UTC()
	docs := append(extra, store.Doc{Kind: "settings", Value: g.Settings}, store.Doc{Kind: "profile", Value: g.Profile}, store.Doc{Kind: "academy", Value: g.Academy}, store.Doc{Kind: "lesson", Value: g.Lesson.doc()})
	for _, c := range g.Cases {
		docs = append(docs, store.Doc{Kind: "case", ID: c.ID, Value: c})
	}
	for _, q := range g.Inquiries {
		docs = append(docs, store.Doc{Kind: "inquiry", ID: q.ID, Value: q})
	}
	b := store.Batch{App: App, Events: map[string][]event.Event{}}
	head := g.written
	switch {
	case g.Shift != nil:
		s := g.Shift
		docs = append(docs, store.Doc{Kind: "live", Value: live{s.Setup, s.Inputs, s.Metrics().Ticks, s.Digest()}})
	case g.pending != nil:
	default:
		snap, err := pack(g.World)
		if err != nil {
			return err
		}
		docs = append(docs, store.Doc{Kind: "world", ID: "world", Value: snap}, store.Doc{Kind: "live", Value: live{}})
		b.Events["world"] = g.World.Log.Since(g.written)
		head = g.World.Head - 1
	}
	b.Docs = docs
	if err := g.St.Write(g.Save.ID, b); err != nil {
		return err
	}
	g.written = head
	sv, err := g.St.Get(g.Save.ID)
	if err == nil {
		g.Save = sv
	}
	return err
}

// Pending describes the shift that waits to be resumed, or is nil.
func (g *Game) Pending() *Setup {
	if g.pending == nil {
		return nil
	}
	return &g.pending.Setup
}

// Resume goes on with a shift that was saved in progress, exactly where it
// was. If the program has changed so much that the shift runs differently,
// it returns replay.ErrDifferent, and the shift can only be abandoned.
func (g *Game) Resume() error {
	if g.pending == nil {
		return errors.New("no shift was saved in progress")
	}
	if g.pending.Setup.Behavior != engine.Behavior {
		return replay.ErrDifferent // playing it again would only take time
	}
	w, err := g.readWorld("world") // as it was when the shift began
	if err != nil {
		return err
	}
	in := g.pending.Inputs
	if in == nil {
		in = []engine.Input{}
	}
	s, err := g.pending.Setup.begin(g.Env, w, in, g.pending.Ticks)
	if err != nil {
		return err
	}
	if s.Digest() != g.pending.Digest {
		return replay.ErrDifferent
	}
	g.Shift, g.pending = s, nil
	if s.World != nil {
		g.World = s.World
	}
	if err := g.reopen(); err != nil {
		return err
	}
	return nil
}

// Abandon drops a shift, whether it is running or saved, as if it had never
// begun.
func (g *Game) Abandon() error {
	if g.Shift == nil && g.pending == nil {
		return errors.New("there is no shift")
	}
	w, err := g.readWorld("world")
	if err != nil {
		return err
	}
	if g.Lesson != nil {
		g.drop("the session was dropped")
	}
	g.Shift, g.pending, g.World = nil, nil, w
	g.Profile.Tell(w.Now, "operations", "The shift that was in progress was dropped. It counts neither for you nor against you.", "")
	return g.Store()
}

// ShiftOptions say what shift the player wants.
type ShiftOptions struct {
	Kind      Kind // Work if empty
	Positions []string
	TopDown   bool // also work everything below, where the mode has that
	Role      policy.Role
	Length    time.Duration // an hour if 0
	At        time.Time     // now if zero; the world goes on until then
	Relief    bool
	Rate      int       // for practice
	Exercise  string    // for a check
	Override  bool      // work a position without the qualification; it does not count
	Calm      bool      // for practice
	Quiet     bool      // begin with an empty airport, for practice
	InCharge  bool      // also be the controller-in-charge
	Scenario  string    // for practice; it decides the rest
	Recipe    *Scenario // a scenario that is not among those here, from the academy
	Academy   string    // see Setup
}

var below = map[string][]string{"approach": {"tower", "ground", "delivery"}, "tower": {"ground", "delivery"}, "ground": {"delivery"}}

// Begin starts a session.
func (g *Game) Begin(o ShiftOptions) (*Shift, error) {
	switch {
	case g.Shift != nil:
		return nil, ErrBusy
	case g.pending != nil:
		return nil, ErrPending
	}
	if o.Kind == "" {
		o.Kind = Work
	}
	if o.Role == "" {
		o.Role = policy.RoleController
	}
	if o.Length <= 0 {
		o.Length = time.Hour
	}
	if o.Length > 12*time.Hour {
		return nil, errors.New("a shift is at most 12 hours long")
	}
	u := Setup{Behavior: engine.Behavior, Kind: o.Kind, Mode: g.Profile.Mode, Rules: policy.RuleSet, Player: player, Role: o.Role, Length: o.Length, Relief: o.Relief, Rate: o.Rate, ErrorRate: g.Settings.ErrorRate, Calm: o.Calm && o.Kind != Work}
	if o.Kind == Exam && o.Recipe == nil {
		if err := g.exam(&u, &o); err != nil {
			return nil, err
		}
	}
	u.Academy = o.Academy
	if o.Recipe != nil {
		o.Scenario = o.Recipe.ID
	}
	if o.Scenario != "" {
		if err := g.scenario(&u, &o); err != nil {
			return nil, err
		}
	}
	if err := g.staff(&u, o); err != nil {
		return nil, err
	}
	if u.Rate <= 0 {
		u.Rate = 20
	}

	if o.InCharge {
		if err := g.charge(&u, o); err != nil {
			return nil, err
		}
	}
	if o.Kind == Work {
		if o.At.After(g.World.Now.Add(7 * 24 * time.Hour)) {
			return nil, errors.New("that is more than a week ahead")
		}
		if o.At.After(g.World.Now) {
			g.World.Advance(o.At)
		}
		if u.Facility == "" {
			u.Closures = g.World.Closures()
			u.Short = g.short(&u)
		}
	}
	g.proceed()
	if u.Start.IsZero() { // else it is a scenario, with a script of its own
		if u.Quiet = o.Quiet && o.Kind == Practice; !u.Quiet && (u.Facility == "" || !g.Env.facility(u.Facility).Airspace.Enroute) {
			u.Warm = warm
		}
		u.Start = g.World.Now.Add(u.Warm)
	}
	g.Settings.Sessions++
	u.ID = fmt.Sprintf("S%04d", g.Settings.Sessions)
	h := fnv.New64a()
	_ = binary.Write(h, binary.LittleEndian, []uint64{g.Settings.Seed, uint64(g.Settings.Sessions)})
	u.Seed = h.Sum64()
	if err := g.Store(); err != nil { // what the shift starts from
		return nil, err
	}
	if u.Online == nil {
		u.Online = g.online(&u, o)
	}
	if u.Mode == policy.Virtual && u.Kind == Work && u.Facility == "" {
		u.Strangers, u.Event = true, g.World.FlyIn(u.Start)
	}
	if u.Academy == "" && u.Online != nil && !u.Relief && o.Role != policy.RoleObserver {
		u.Positions = slices.Clone(o.Positions) // those below come along unless somebody is there
	}
	s, err := u.begin(g.Env, g.World, nil, 0)
	if err != nil {
		// The world may have been changed already.
		if w, e := g.readWorld("world"); e == nil {
			g.World = w
		}
		return nil, err
	}
	g.Shift = s
	return s, nil
}

// warm is for how long the airport has been running when a shift starts. It is
// long enough for those who were at their gates to be on the runway, so that
// what the player finds is the work of whoever was there before.
const warm = 14 * time.Minute

// online draws who is logged on to a simulated network around a shift: more in
// the evening and at weekends, and more often higher positions than lower ones,
// since these come with everything below. The shares are the game's guesses.
func (g *Game) online(u *Setup, o ShiftOptions) []engine.Login {
	if u.Mode != policy.Virtual || u.Kind == Exam || u.Scenario != "" || u.Facility != "" || !o.TopDown && u.Role == policy.RoleController {
		return nil
	}
	r := rand.New(rand.NewPCG(u.Seed, 0x0e71))
	names := slices.Clone(virtualNames)
	r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	like := map[string]float64{"tower": 0.6, "ground": 0.45, "delivery": 0.3}
	if g.World.FlyIn(u.Start) != "" { // more come for an event
		like = map[string]float64{"tower": 0.9, "ground": 0.85, "delivery": 0.7}
	}
	var ls []engine.Login
	for _, p := range g.Env.Facility.Positions {
		l := like[p.Kind]
		if l == 0 || slices.Contains(o.Positions, p.ID) {
			continue
		}
		for at := u.Start.Add(-u.Warm - time.Duration(r.IntN(90))*time.Minute); at.Before(u.Start.Add(u.Length)); {
			local := (at.UTC().Hour() + 19) % 24 // about the time in the east of the country
			like := l
			if local >= 18 && local < 23 {
				like *= 1.5
			} else if local < 8 {
				like *= 0.3
			}
			stay := time.Duration(45+r.IntN(90)) * time.Minute
			if r.Float64() < like {
				ls = append(ls, engine.Login{Position: p.ID, Name: names[len(ls)%len(names)], From: at, To: at.Add(stay)})
			}
			at = at.Add(stay + time.Duration(10+r.IntN(40))*time.Minute)
		}
	}
	if len(ls) == 0 { // nobody else comes, which is something to know as well
		ls = append(ls, engine.Login{})
	}
	return ls
}

// virtualNames are made up.
var virtualNames = strings.Fields("Robin Sasha Alex Jamie Taylor Jordan Riley Sam Charlie Drew Frankie Kai Max Nico Remy Toni")

// short combines the positions that the roster has nobody for with the next
// one up. One that the player works, or is not qualified to have combined with
// theirs, is not among them: somebody is called in for it.
func (g *Game) short(u *Setup) []coord.Change {
	f := g.Env.Facility
	there := map[string]bool{}
	for _, d := range g.World.OnDuty(g.World.Now) {
		there[d.Kind] = true
	}
	var out []coord.Change
	mine := func(p *facility.Position) bool { return p != nil && slices.Contains(u.Positions, p.ID) }
	into := f.PositionOf("tower")
	for _, kind := range []string{"ground", "delivery"} {
		p := f.PositionOf(kind)
		if p == nil || into == nil {
			continue
		}
		if a := g.Profile.May(kind, g.World.Now); there[kind] || mine(p) || mine(into) && !a.OK {
			into = p
			continue
		}
		out = append(out, coord.Change{Position: p.ID, Into: into.ID})
	}
	return out
}

// charge checks that the player may be in charge: there has to be nobody else
// for it, and in a career it takes the qualification.
func (g *Game) charge(u *Setup, o ShiftOptions) error {
	if len(u.Positions) == 0 || u.Role != policy.RoleController || u.Facility != "" {
		return errors.New("a controller-in-charge works a position at the airport")
	}
	at := g.World.Now
	if o.At.After(at) {
		at = o.At
	}
	if a := g.Profile.May("in_charge", at); !a.OK && !o.Override {
		return fmt.Errorf("%w: %s", career.ErrLocked, a.Why)
	}
	if o.Kind == Work && slices.ContainsFunc(g.World.OnDuty(at), func(d world.Duty) bool { return d.Kind == "supervisor" }) {
		return errors.New("a supervisor is on duty, who is in charge")
	}
	u.InCharge = true
	return nil
}

// exam fills in a check: for the next qualification, or for training.
func (g *Game) exam(u *Setup, o *ShiftOptions) error {
	if o.Exercise == "" {
		if s := g.Profile.Next(); s != nil {
			o.Exercise = s.Check
		}
	}
	x := review.ExerciseFor(o.Exercise)
	if x == nil {
		return fmt.Errorf("no exercise %q", o.Exercise)
	}
	training := slices.ContainsFunc(g.Profile.Training, func(t career.Training) bool { return t.Done.IsZero() && t.Check == x.ID })
	if s := g.Profile.Next(); !training && (s == nil || s.Check != x.ID || !s.Ready) {
		miss := "it is not the next step"
		if s != nil && s.Check == x.ID {
			miss = "missing " + strings.Join(s.Missing, ", ")
		}
		return fmt.Errorf("%w: %s", career.ErrLocked, miss)
	} else if !training {
		u.Qual = s.ID
	}
	u.Exercise, u.Length, u.Rate, u.Relief, u.Role = x.ID, x.Length, x.Traffic, false, policy.RoleController
	at := g.Env.Facility
	if x.Kind == "center" {
		at = g.Env.Sectors[0]
	}
	o.Positions, o.TopDown = []string{at.PositionOf(x.Kind).ID}, false
	// Weather that stops the traffic would make the exercise pointless.
	sev, _, _ := g.World.Net.Observed(g.World.Net.Home, g.World.Now)
	u.Calm = sev >= 2
	return nil
}

// staff checks that the player may work the positions in the role.
func (g *Game) staff(u *Setup, o ShiftOptions) error {
	if o.Role == policy.RoleObserver {
		if len(o.Positions) > 0 {
			return errors.New("observers do not work positions")
		}
		return nil
	}
	if o.Role == policy.RoleSupervisor {
		if a := g.Profile.May("supervisor", g.World.Now); !a.OK && !o.Override {
			return fmt.Errorf("%w: %s", career.ErrLocked, a.Why)
		}
		if len(o.Positions) > 0 {
			return errors.New("supervisors do not work positions themselves")
		}
		u.Override = o.Override
		return nil
	}
	if len(o.Positions) == 0 {
		return errors.New("which position?")
	}
	ad, err := policy.For(g.Profile.Mode)
	if err != nil {
		return err
	}
	if o.TopDown && !ad.TopDown() {
		return errors.New("in this career every position is worked by itself")
	}
	for _, id := range o.Positions {
		p, at := g.Env.Position(id)
		if p == nil {
			return fmt.Errorf("%q is not a position that can be worked", id)
		}
		home := at == g.Env.Facility
		if u.Facility != "" && (home || u.Facility != at.ID) || !home && u.Facility == "" && len(u.Positions) > 0 {
			return errors.New("positions of two facilities cannot be worked together")
		}
		if !home && !at.Airspace.Enroute && o.Kind != Practice && o.Academy == "" {
			return fmt.Errorf("%s is there for practice; the career is at %s", at.ID, g.Env.Facility.ID)
		}
		if !home {
			u.Facility = at.ID
		}
		ids := []string{id}
		if o.TopDown {
			for _, k := range below[p.Kind] {
				if q := at.PositionOf(k); q != nil {
					ids = append(ids, q.ID)
				}
			}
		}
		for _, id := range ids {
			if slices.Contains(u.Positions, id) {
				continue
			}
			q, _ := g.Env.Position(id)
			k := q.Kind
			a := g.Profile.May(k, g.World.Now)
			_, solo := g.Profile.Solo[k]
			switch {
			case o.Kind == Practice || o.Kind == Exam: // open to all
			case solo && a.Training && g.World.FlyIn(latest(o.At, g.World.Now)) != "" && !o.Override:
				return fmt.Errorf("%w: a solo endorsement does not count at an event, and today is the %s", career.ErrLocked, g.World.FlyIn(latest(o.At, g.World.Now)))
			case a.OK && a.Training && o.Role == policy.RoleInstructor || !a.OK && !o.Override:
				why := a.Why
				if a.OK {
					why = "instructors need the qualification themselves"
				}
				return fmt.Errorf("%w: %s", career.ErrLocked, why)
			case !a.OK:
				u.Override = true
			case a.Training:
				u.Trainee = true
				if ms := g.World.Mentors(k); len(ms) > 0 {
					u.Mentor = ms[0].ID
				}
			}
			u.Positions = append(u.Positions, id)
		}
	}
	return nil
}

// End finishes the shift: positions are handed over, the work is assessed,
// and the career, the world and the reviews take note.
func (g *Game) End() (*Record, error) {
	s := g.Shift
	if s == nil {
		return nil, errors.New("there is no shift")
	}
	if err := s.SignOff(); err != nil {
		return nil, err
	}
	events := s.Log.All()
	kinds := g.Env.kinds()
	r := &Record{Setup: s.Setup, Inputs: s.Inputs, Ticks: s.Metrics().Ticks, Digest: s.Digest(), End: s.Now(), Report: review.Assess(events, player), Events: len(events)}
	if s.Rules != "" {
		r.Report.Rules = policy.At(s.Mode, s.F.ID, s.Start())
		r.Report.Rules.Revision = s.Rules
	}
	dur, pos, ks := worked(events, player, kinds)
	entry := career.Shift{Session: s.ID, Kinds: ks, Positions: pos, From: s.Start(), To: s.Now(), Worked: dur, Score: r.Report.Score, Practice: s.Kind != Work,
		Override: s.Override, Aircraft: r.Report.Aircraft, Mentor: s.Mentor, Scenario: s.Scenario}

	if s.World != nil {
		s.World.Advance(s.Now())
		s.World.Release()
		m := s.Metrics()
		text := fmt.Sprintf("%d simulated flights left and %d arrived in the shift that ended at %s.", m.Departures, m.Arrivals, s.Now().UTC().Format("15:04Z"))
		if m.GoArounds > 0 {
			text += fmt.Sprintf(" %d went around.", m.GoArounds)
		}
		s.World.Worked(s.ID, text, map[string]string{"departures": fmt.Sprint(m.Departures), "arrivals": fmt.Sprint(m.Arrivals), "go_arounds": fmt.Sprint(m.GoArounds)})
	}
	if len(pos) > 0 {
		g.Profile.Log(entry)
		g.Profile.Learn(s.ID, learned(r.Report, ks))
		// What keeps coming up is said as such, with what to do about it.
		for i := range r.Report.Advice {
			a := &r.Report.Advice[i]
			if a.Good || a.Lesson == "" {
				continue
			}
			if sk := g.Profile.Skills[a.Lesson]; sk != nil && len(sk.Last) >= 3 && sk.Faults >= 1.5 {
				a.Text = strings.TrimSuffix(a.Text, ".") + fmt.Sprintf(". This subject has come up in %d of your recent shifts; a practice shift with less traffic is a good place for it.", len(sk.Last))
			}
		}
	}
	switch {
	case s.Academy != "": // the academy judges it by itself
	case s.Kind == Exam:
		x := review.ExerciseFor(s.Exercise)
		ok, notes := x.Grade(r.Report)
		if s.Elapsed() < x.Length {
			ok, notes = false, append(notes, "it was ended early")
		}
		r.Passed, r.Notes = &ok, notes
		c := career.Check{ID: x.ID, Session: s.ID, At: g.World.Now, Score: r.Report.Score, Passed: ok, Notes: notes}
		if s.Qual != "" {
			if err := g.Profile.Checked(s.Qual, c); err != nil {
				return nil, err
			}
		} else {
			g.Profile.Retrained(c)
		}
	case s.Scenario != "":
		ok, notes := ScenarioFor(s.Scenario).Judge(r.Report)
		if l := ScenarioFor(s.Scenario).Lacks(events, s.Player); len(l) > 0 {
			ok, notes = false, append(notes, l...)
		}
		if !s.Over() {
			ok, notes = false, append(notes, "it was ended early")
		}
		r.Passed, r.Notes = &ok, notes
	case s.Kind == Work && len(pos) > 0 && s.Mode != policy.Sandbox && !s.Override:
		g.inquire(r, s, events)
		g.opened(r, s, events, kinds)
		for _, p := range g.World.People { // who was there gets to know the player
			if slices.ContainsFunc(g.World.Days, func(d world.Day) bool {
				return slices.ContainsFunc(d.Roster, func(x world.Duty) bool { return x.Person == p.ID && x.From.Before(r.End) && x.To.After(s.Start()) })
			}) || p.ID == s.Mentor {
				p.Worked++
			}
		}
		g.feedback(s, r)
	}
	if len(r.Cases) == 0 && s.Kind == Work {
		g.proceed()
	}

	tape, err := s.Tape.Pack()
	if err != nil {
		return nil, err
	}
	docs := []store.Doc{{Kind: "session", ID: s.ID, Value: r}, {Kind: "tape", ID: s.ID, Value: tape}}
	if s.Kind == Work {
		var b []byte // the world as it was at the start, for the replay
		if err := g.St.Read(g.Save.ID, "world", "world", &b); err != nil {
			return nil, err
		}
		docs = append(docs, store.Doc{Kind: "start", ID: s.ID, Value: b})
	}
	if err := g.St.Write(g.Save.ID, store.Batch{App: App, Docs: docs, Events: map[string][]event.Event{s.ID: events}}); err != nil {
		return nil, err
	}
	g.Shift = nil
	return r, g.Store()
}

// feedback is what the mentor or a supervisor says about a shift.
func (g *Game) feedback(s *Shift, r *Record) {
	who := g.World.Person(s.Mentor)
	if who == nil {
		who = g.supervisor("")
	}
	if who == nil || !r.Report.Rated {
		return
	}
	var good, better []string
	for _, a := range r.Report.Advice {
		if a.Good {
			good = append(good, a.Text)
		} else {
			better = append(better, a.Text)
		}
	}
	text := fmt.Sprintf("About your shift %s, %d points.", s.ID, r.Report.Score)
	if len(good) > 0 {
		text += " " + strings.Join(good[:min(2, len(good))], " ")
	}
	if len(better) > 0 {
		text += " Next time, look at this: " + strings.TrimSuffix(better[0], ".") + "."
	} else {
		text += " Keep doing it like that."
	}
	t := g.Env.LLM.Reword(context.Background(), "a colleague's friendly feedback", text, append(good, better...))
	g.Profile.Tell(s.Now(), who.Name, t.Text, s.ID)
	by := 1
	if r.Report.Major > 0 {
		by = 0 // that is for the review, not for the relationship
	} else if r.Report.Score >= 85 {
		by = 2
	}
	if by > 0 {
		g.World.Trusts(who.ID, by, "worked together in "+s.ID)
	}
}

// supervisor finds one, but not a certain one: who is on duty, or anybody.
func (g *Game) supervisor(not string) *world.Person {
	for _, d := range g.World.OnDuty(g.World.Now) {
		if d.Kind == "supervisor" && d.Person != not && g.World.Person(d.Person).Left == "" {
			return g.World.Person(d.Person)
		}
	}
	for _, p := range g.World.People {
		if p.Role == "supervisor" && p.Left == "" && p.ID != not {
			return p
		}
	}
	return nil
}

// Session reads the record of a session that has ended.
func (g *Game) Session(id string) (*Record, error) {
	r := &Record{}
	return r, g.St.Read(g.Save.ID, "session", id, r)
}

// Sessions lists them.
func (g *Game) Sessions() ([]string, error) { return g.St.Docs(g.Save.ID, "session") }

// Debrief is what there is to look at after a session.
type Debrief struct {
	*Record
	Tape     *replay.Recording
	Events   []event.Event
	Timeline []replay.Moment
	Player   *replay.Player // for the exact state at any moment
}

// Debrief opens a session for review.
func (g *Game) Debrief(id string) (*Debrief, error) {
	r, err := g.Session(id)
	if err != nil {
		return nil, err
	}
	d := &Debrief{Record: r}
	var b []byte
	if err := g.St.Read(g.Save.ID, "tape", id, &b); err != nil {
		return nil, err
	}
	if d.Tape, err = replay.Unpack(b); err != nil {
		return nil, err
	}
	if d.Events, err = g.St.Events(g.Save.ID, store.Query{Stream: id}); err != nil {
		return nil, err
	}
	d.Timeline = replay.Timeline(d.Tape.Start, d.Events, "")
	if len(d.Tape.Frames) > 0 { // what was before the shift is nobody's business
		first := d.Tape.Frames[0].Tick
		d.Timeline = slices.DeleteFunc(d.Timeline, func(m replay.Moment) bool { return m.Tick < first })
	}
	d.Player = &replay.Player{Inputs: r.Inputs, Ticks: r.Ticks, Make: func() (engine.Config, error) {
		var w *world.World
		if r.Setup.Kind == Work {
			var b []byte
			if err := g.St.Read(g.Save.ID, "start", id, &b); err != nil {
				return engine.Config{}, err
			}
			w = &world.World{}
			if err := unpack(b, w); err != nil {
				return engine.Config{}, err
			}
			if err := w.Resume(observed(w.Net.Home)); err != nil {
				return engine.Config{}, err
			}
		}
		ec, _, err := r.Setup.configure(g.Env, w)
		return ec, err
	}}
	return d, nil
}

// Offers suggests shifts.
func (g *Game) Offers() []career.Offer {
	duty := func(kind string, at time.Time) bool {
		return !slices.ContainsFunc(g.World.OnDuty(at), func(d world.Duty) bool { return d.Kind == kind })
	}
	flights := func(from, to time.Time) int {
		n := 0
		for _, l := range g.World.Legs {
			if l.Status == world.Cancelled {
				continue
			}
			if l.From == g.World.Net.Home && !l.EstOut.Before(from) && l.EstOut.Before(to) || l.To == g.World.Net.Home && !l.EstOn.Before(from) && l.EstOn.Before(to) {
				n++
			}
		}
		return n
	}
	return g.Profile.Suggest(career.Outlook{Now: g.World.Now, Flights: flights, Empty: duty}, g.Settings.Seed)
}

// Leave lets the world go on as if the player had been away for a while.
func (g *Game) Leave(d time.Duration) (*world.Summary, error) {
	if g.Shift != nil {
		return nil, ErrBusy
	}
	if g.pending != nil {
		return nil, ErrPending
	}
	s := g.World.CatchUp(d, g.Settings.Cap)
	g.proceed()
	return &s, g.Store()
}
