package ui

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/replay"
	"github.com/mmp/vice/atc/review"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/atc/viceair"
	"github.com/mmp/vice/atc/world"
)

type none struct{}

type byID struct {
	ID string `json:"id"`
}

// verbs are what a window can ask for.
var verbs map[string]verb

func init() {
	verbs = map[string]verb{
		// Saves.
		"saves":  on(needNothing, false, (*Server).saves),
		"create": on(needNothing, true, (*Server).create),
		"open":   on(needNothing, true, (*Server).open),
		"close":  on(needGame, true, (*Server).closeSave),
		// Outside of a shift.
		"office":    on(needGame, false, (*Server).officePage),
		"lesson":    on(needGame, false, (*Server).lesson),
		"quiz":      on(needGame, true, (*Server).quiz),
		"library":   on(needNothing, false, (*Server).library),
		"bookmark":  on(needGame, true, (*Server).bookmark),
		"read":      on(needGame, true, (*Server).read),
		"away":      on(needGame, true, (*Server).away),
		"case":      on(needGame, false, (*Server).caseInfo),
		"inquiry":   on(needGame, false, (*Server).inquiry),
		"state":     on(needGame, true, (*Server).state),
		"scenarios": on(needNothing, false, (*Server).scenarios),
		"report":    on(needGame, true, (*Server).report),
		"accept":    on(needGame, true, (*Server).acceptDecision),
		"appeal":    on(needGame, true, (*Server).appeal),
		"debrief":   on(needGame, false, (*Server).debrief),
		// Starting and ending one.
		"begin":   on(needGame, true, (*Server).begin),
		"resume":  on(needGame, true, (*Server).resume),
		"abandon": on(needGame, true, (*Server).abandon),
		"end":     on(needGame, true, (*Server).end),
		// During it.
		"rate":        on(needShift, true, (*Server).setRate),
		"act":         on(needShift, true, (*Server).act),
		"facility":    on(needNothing, false, (*Server).facility),
		"chart":       on(needShift, false, (*Server).charts),
		"map":         on(needShift, false, (*Server).videoMap),
		"path":        on(needShift, false, (*Server).path),
		"prefs":       on(needNothing, false, (*Server).prefs),
		"prefer":      on(needNothing, true, (*Server).prefer),
		"speech":      on(needNothing, false, (*Server).speechModels),
		"get_speech":  on(needNothing, true, (*Server).getSpeech),
		"stop_speech": on(needNothing, true, (*Server).stopSpeech),
		"cockpits":    on(needShift, false, (*Server).cockpits),
		"metrics":     on(needShift, false, (*Server).metrics),
		"sources":     on(needNothing, false, (*Server).sources),
		// The academy.
		"academy":        on(needGame, false, (*Server).academyPage),
		"academy_module": on(needGame, false, (*Server).academyModule),
		"academy_export": on(needGame, false, (*Server).academyExport),
		"attempt":        on(needGame, false, (*Server).attempt),
		"discuss":        on(needGame, false, (*Server).discuss),
		"rule_card":      on(needGame, false, (*Server).ruleCard),
		"teach":          on(needGame, true, (*Server).teach),
		"check":          on(needGame, true, (*Server).checkRide),
		"paper":          on(needGame, true, (*Server).paper),
		"hand_in":        on(needGame, true, (*Server).handIn),
		"module_quiz":    on(needGame, true, (*Server).moduleQuiz),
		"endorse":        on(needGame, true, (*Server).endorse),
		"book":           on(needGame, true, (*Server).book),
		"keep_note":      on(needGame, true, (*Server).keepNote),
		"forget":         on(needGame, true, (*Server).forget),
		"instructor":     on(needLesson, true, (*Server).instructor),
		"charts":         on(needNothing, false, (*Server).chartList),
		"procedures":     on(needShift, false, (*Server).procedures),
	}
}

func (s *Server) saves(none) (any, error) {
	ss, err := s.st.List()
	if ss == nil {
		ss = []store.Save{}
	}
	return ss, err
}

var notID = regexp.MustCompile(`[^a-z0-9]+`)

func (s *Server) create(q struct {
	Name string `json:"name"`
	Mode string `json:"mode"`
	Seed uint64 `json:"seed"`
}) (any, error) {
	if s.g != nil {
		return nil, errors.New("close the save that is open first")
	}
	name := strings.TrimSpace(q.Name)
	if name == "" || len(name) > 60 {
		return nil, errors.New("give the save a name of up to 60 characters")
	}
	base := strings.Trim(notID.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "save"
	}
	ss, err := s.st.List()
	if err != nil {
		return nil, err
	}
	id := base
	for n := 2; slices.ContainsFunc(ss, func(v store.Save) bool { return v.ID == id }); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	if q.Seed == 0 {
		q.Seed = uint64(time.Now().UnixNano())
	}
	g, err := game.Create(s.env, s.st, game.Options{ID: id, Name: name, Mode: policy.Mode(q.Mode), Seed: q.Seed})
	if err != nil {
		return nil, err
	}
	s.g, s.rate, s.trouble = g, 0, ""
	return none{}, nil
}

func (s *Server) open(q byID) (any, error) {
	if s.g != nil {
		return nil, errors.New("close the save that is open first")
	}
	g, err := game.Open(s.env, s.st, q.ID)
	if err != nil {
		return nil, err
	}
	s.g, s.rate, s.trouble = g, 0, ""
	return map[string]any{"away": g.Away}, nil
}

func (s *Server) closeSave(none) (any, error) {
	if err := s.g.Store(); err != nil {
		return nil, err
	}
	s.g, s.rate, s.trouble, s.chart = nil, 0, "", nil
	return none{}, nil
}

// officePage gathers what the pages outside of a shift show.
func (s *Server) officePage(none) (any, error) {
	g := s.g
	type pending struct {
		ID        string    `json:"id"`
		Kind      game.Kind `json:"kind"`
		Start     time.Time `json:"start"`
		Positions []string  `json:"positions"`
		Hours     float64   `json:"hours"` // as planned
	}
	type person struct {
		Name  string    `json:"name"`
		Role  string    `json:"role"`
		Kind  string    `json:"kind"`
		Years int       `json:"years"`
		Trust int       `json:"trust"`
		To    time.Time `json:"to"`
	}
	type leg struct {
		At       time.Time `json:"at"`
		Callsign string    `json:"cs"`
		Arrives  bool      `json:"arrives"`
		Other    string    `json:"other"`
		Type     string    `json:"type"`
		Status   string    `json:"status"`
		Late     int       `json:"late_min"`
		// Stage is how far it is in words, Because why it is late, and Kind
		// what sort of operator flies it.
		Stage   string      `json:"stage"`
		Because string      `json:"because,omitempty"`
		Kind    world.Kind  `json:"kind"`
		Tail    string      `json:"tail"`
		Sched   time.Time   `json:"sched"` // out or in
		Out     time.Time   `json:"out,omitzero"`
		Off     time.Time   `json:"off,omitzero"`
		On      time.Time   `json:"on,omitzero"`
		In      time.Time   `json:"in,omitzero"`
		Tries   int         `json:"tries,omitempty"` // to get away
		Turn    []world.Act `json:"turn,omitempty"`
	}
	type session struct {
		ID        string    `json:"id"`
		Kind      game.Kind `json:"kind"`
		Start     time.Time `json:"start"`
		Positions []string  `json:"positions"`
		Score     int       `json:"score"`
		Rated     bool      `json:"rated"`
		Passed    *bool     `json:"passed,omitempty"`
		Cases     []string  `json:"cases,omitempty"`
		// How long it was, in seconds of the simulated clock, and how much of
		// that the player held a position. Not there if the record of an old
		// save does not say.
		Seconds float64 `json:"seconds,omitempty"`
		Worked  float64 `json:"worked,omitempty"`
	}
	type access struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
		Name string `json:"name"`
		// Facility is where the position is; only those of one can be worked
		// together.
		Facility string `json:"facility"`
		career.Access
	}
	type lesson struct {
		ID      string  `json:"id"`
		Title   string  `json:"title"`
		Minutes int     `json:"minutes"`
		Best    float64 `json:"best"`
		Tries   int     `json:"tries"`
		Passed  bool    `json:"passed"`
	}
	type caseLine struct {
		ID    string       `json:"id"`
		State review.State `json:"state"`
		Rule  string       `json:"rule"`
		Text  string       `json:"text"`
		At    time.Time    `json:"at"`
	}
	type inquiryLine struct {
		ID       string       `json:"id"`
		State    review.State `json:"state"`
		Callsign string       `json:"cs"`
		Text     string       `json:"text"`
		At       time.Time    `json:"at"`
	}
	v := struct {
		ID        string            `json:"id"`
		Name      string            `json:"name"`
		Mode      string            `json:"mode"`
		Now       time.Time         `json:"now"`
		Pending   *pending          `json:"pending,omitempty"`
		Away      *world.Summary    `json:"away,omitempty"`
		Ladder    []career.Step     `json:"ladder"`
		Next      *career.Step      `json:"next,omitempty"`
		Hours     float64           `json:"hours"`
		Training  []career.Training `json:"training"`
		Lessons   []lesson          `json:"lessons"`
		Access    []access          `json:"access"`
		Offers    []career.Offer    `json:"offers"`
		Inbox     []career.Message  `json:"inbox"`
		Unread    int               `json:"unread"`
		Bulletin  []*world.Item     `json:"bulletin"`
		Roster    []person          `json:"roster"`
		Traffic   string            `json:"traffic"` // what the schedule rests on
		Flights   []leg             `json:"flights"`
		Sessions  []session         `json:"sessions"`
		Cases     []caseLine        `json:"cases"`
		Bookmarks []string          `json:"bookmarks"`
		Coach     []game.Drill      `json:"coach"`
		Inquiries []inquiryLine     `json:"inquiries"`
	}{ID: g.Save.ID, Name: g.Save.Name, Mode: g.Save.Mode, Ladder: g.Profile.Ladder(), Next: g.Profile.Next(), Hours: g.Profile.Hours(),
		Training: g.Profile.Training, Unread: g.Profile.Unread(), Away: g.Away, Offers: []career.Offer{}, Roster: []person{}, Flights: []leg{},
		Traffic:  cmp.Or(g.World.Net.Traffic, world.SyntheticTraffic),
		Sessions: []session{}, Cases: []caseLine{}, Bookmarks: g.Profile.Bookmarks, Coach: []game.Drill{}, Inquiries: []inquiryLine{}}
	if p := g.Pending(); p != nil {
		v.Pending = &pending{p.ID, p.Kind, p.Start, p.Positions, p.Length.Hours()}
	}
	for _, l := range career.Lessons() {
		x := lesson{ID: l.ID, Title: l.Title, Minutes: l.Minutes}
		if st := g.Profile.Studies[l.ID]; st != nil {
			x.Best, x.Tries, x.Passed = st.Best, st.Tries, !st.Passed.IsZero()
		}
		v.Lessons = append(v.Lessons, x)
	}
	box := g.Profile.Inbox
	v.Inbox = slices.Clone(box[max(0, len(box)-60):])
	slices.Reverse(v.Inbox)
	for _, k := range g.Cases {
		v.Cases = append(v.Cases, caseLine{k.ID, k.State, k.Rule, k.Text, k.Opened})
	}
	slices.Reverse(v.Cases)
	for _, q := range g.Inquiries {
		v.Inquiries = append(v.Inquiries, inquiryLine{q.ID, q.State, q.Callsign, q.Text, q.Opened})
	}
	slices.Reverse(v.Inquiries)
	ids, err := g.Sessions()
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		r, err := g.Session(id)
		if err != nil {
			return nil, err
		}
		x := session{id, r.Setup.Kind, r.Setup.Start, r.Setup.Positions, r.Report.Score, r.Report.Rated, r.Passed, r.Cases, r.Lasted().Seconds(), 0}
		if i := slices.IndexFunc(g.Profile.Shifts, func(e career.Shift) bool { return e.Session == id }); i >= 0 {
			x.Worked = g.Profile.Shifts[i].Worked.Seconds()
		}
		v.Sessions = append(v.Sessions, x)
	}
	slices.Reverse(v.Sessions)

	w := g.World
	if w == nil {
		return v, nil
	}
	v.Now = w.Now
	v.Coach = g.Coach()
	for _, p := range s.env.Facility.Positions {
		if p.Kind != "center" {
			v.Access = append(v.Access, access{p.ID, p.Kind, p.RadioName, s.env.Facility.Name, g.Profile.May(p.Kind, w.Now)})
		}
	}
	for _, f := range slices.Concat(s.env.Sectors, s.env.Airports) {
		for _, p := range f.Positions {
			if p.Kind == "center" && !f.Airspace.Enroute {
				continue
			}
			v.Access = append(v.Access, access{p.ID, p.Kind, positionName(f, &p), f.Name, g.Profile.May(p.Kind, w.Now)})
		}
	}
	if g.Shift == nil && v.Pending == nil {
		v.Offers = append(v.Offers, g.Offers()...)
	}
	v.Bulletin = slices.Clone(w.Bulletin[max(0, len(w.Bulletin)-60):])
	slices.Reverse(v.Bulletin)
	for _, d := range w.OnDuty(w.Now) {
		if p := w.Person(d.Person); p != nil {
			v.Roster = append(v.Roster, person{p.Name, p.Role, d.Kind, p.Years, p.Trust, d.To})
		}
	}
	for _, l := range w.Legs {
		x := leg{At: l.EstOut, Callsign: l.Callsign, Other: l.To, Type: w.Aircraft[l.Tail].Type, Status: string(l.Status), Late: int(l.Delay().Minutes()),
			Stage: w.Stage(l, w.Now), Because: w.Because(l), Kind: world.KindOf(l.Airline, w.Aircraft[l.Tail].Type), Tail: l.Tail, Sched: l.SchedOut,
			Out: l.ActOut, Off: l.ActOff, On: l.ActOn, In: l.ActIn, Tries: l.Attempts}
		if l.To == w.Net.Home {
			x.At, x.Other, x.Arrives, x.Sched = l.EstIn, l.From, true, l.SchedIn
		} else if l.From != w.Net.Home {
			continue
		} else if l.EstOut.Sub(w.Now) < 3*time.Hour {
			x.Turn = w.Turn(l)
		}
		if !x.At.Before(w.Now.Add(-40*time.Minute)) && x.At.Before(w.Now.Add(12*time.Hour)) {
			v.Flights = append(v.Flights, x)
		}
	}
	slices.SortFunc(v.Flights, func(a, b leg) int {
		if c := a.At.Compare(b.At); c != 0 {
			return c
		}
		return strings.Compare(a.Callsign, b.Callsign)
	})
	v.Flights = v.Flights[:min(len(v.Flights), 80)]
	return v, nil
}

func (s *Server) lesson(q byID) (any, error) {
	l := career.FindLesson(q.ID)
	if l == nil {
		return nil, errors.New("no such lesson")
	}
	// The answers stay here until the test is handed in.
	type question struct {
		Text    string   `json:"text"`
		Options []string `json:"options"`
	}
	type rule struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	v := struct {
		ID     string     `json:"id"`
		Title  string     `json:"title"`
		Body   []string   `json:"body"`
		Limits string     `json:"limits,omitempty"`
		Rules  []rule     `json:"rules"`
		Quiz   []question `json:"quiz"`
	}{ID: l.ID, Title: l.Title, Body: l.Body, Limits: l.Limits, Rules: []rule{}}
	for _, id := range l.Rules {
		if r := policy.ByID(id); r != nil {
			v.Rules = append(v.Rules, rule{id, r.Title})
		}
	}
	for _, x := range l.Quiz {
		v.Quiz = append(v.Quiz, question{x.Text, x.Options})
	}
	return v, nil
}

func (s *Server) now() time.Time {
	if s.g.World != nil {
		return s.g.World.Now
	}
	return game.DefaultStart
}

func (s *Server) quiz(q struct {
	Lesson  string `json:"lesson"`
	Answers []int  `json:"answers"`
}) (any, error) {
	a, err := s.g.Profile.Answer(q.Lesson, q.Answers, s.now())
	if err != nil {
		return nil, err
	}
	return a, s.keep()
}

// keep stores a change made outside of a shift. During one it is stored
// with the shift.
func (s *Server) keep() error {
	if s.g.Shift != nil {
		return nil
	}
	return s.g.Store()
}

func (s *Server) library(q struct {
	Query  string `json:"query"`
	Topic  string `json:"topic"`
	Status string `json:"status"`
}) (any, error) {
	var mode policy.Mode
	if s.g != nil {
		mode = policy.Mode(s.g.Save.Mode)
	}
	type rule struct {
		policy.Rule
		Level  string               `json:"level"`
		Seen   policy.Observability `json:"observability"`
		Sees   string               `json:"sees,omitempty"`
		Graded bool                 `json:"graded"` // on the date in the simulation
		Why    string               `json:"why,omitempty"`
	}
	now := game.DefaultStart
	if s.g != nil {
		now = s.now()
	}
	at := "KRIC"
	if s.g != nil && s.g.Shift != nil {
		at = s.g.Shift.F.ID
	}
	rs := []rule{}
	for _, r := range policy.Search(q.Query, q.Topic, policy.Status(q.Status), mode) {
		x := rule{Level: r.Severity.String()}
		x.Rule, _, _ = r.On(now)
		x.Seen, x.Sees = r.Observability()
		x.Graded, x.Why = policy.Graded(r.ID, now, mode, at)
		rs = append(rs, x)
	}
	return rs, nil
}

func (s *Server) bookmark(q struct {
	Rule string `json:"rule"`
	On   bool   `json:"on"`
}) (any, error) {
	if err := s.g.Profile.Bookmark(q.Rule, q.On); err != nil {
		return nil, err
	}
	return none{}, s.keep()
}

func (s *Server) read(q struct {
	Messages []int    `json:"messages"`
	Items    []string `json:"items"`
}) (any, error) {
	for _, id := range q.Messages {
		s.g.Profile.MarkRead(id)
	}
	if s.g.World != nil && s.g.Shift == nil {
		s.g.World.Mark(true, q.Items...)
	}
	return none{}, s.keep()
}

func (s *Server) away(q struct {
	Hours float64 `json:"hours"`
}) (any, error) {
	if !(q.Hours > 0 && q.Hours <= 72) {
		return nil, errors.New("between a few minutes and 72 hours")
	}
	return s.g.Leave(time.Duration(q.Hours * float64(time.Hour)))
}

func (s *Server) caseInfo(q byID) (any, error) {
	k := s.g.Case(q.ID)
	if k == nil {
		return nil, errors.New("no such review")
	}
	return k, nil
}

func (s *Server) inquiry(q byID) (any, error) {
	k := s.g.Inquiry(q.ID)
	if k == nil {
		return nil, errors.New("no such inquiry")
	}
	return k, nil
}

func (s *Server) state(q struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}) (any, error) {
	k, err := s.g.State(q.ID, q.Text)
	if err != nil {
		return nil, err
	}
	return k, s.keep()
}

// sources lists the publications that the rules are from, and how they stand
// to the date in the simulation.
func (s *Server) sources(q struct {
	Mode     policy.Mode `json:"mode"`
	Facility string      `json:"facility"`
}) (any, error) {
	type line struct {
		policy.Source
		InForce bool   `json:"in_force"`
		Why     string `json:"why,omitempty"`
	}
	now := game.DefaultStart
	if s.g != nil {
		now = s.now()
	}
	out := []line{}
	for _, x := range policy.Applying(q.Mode, q.Facility) {
		ok, why := x.InForce(now)
		out = append(out, line{x, ok, why})
	}
	return out, nil
}

func (s *Server) scenarios(none) (any, error) { return game.Scenarios, nil }

func (s *Server) report(q struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Factors []string `json:"factors"`
}) (any, error) {
	k, err := s.g.Submit(q.ID, q.Text, q.Factors...)
	if err != nil {
		return nil, err
	}
	return k, s.keep()
}

func (s *Server) acceptDecision(q byID) (any, error) {
	k, err := s.g.Accept(q.ID)
	if err != nil {
		return nil, err
	}
	return k, s.keep()
}

func (s *Server) appeal(q struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}) (any, error) {
	k, err := s.g.Appeal(q.ID, q.Text)
	if err != nil {
		return nil, err
	}
	return k, s.keep()
}

func (s *Server) debrief(q byID) (any, error) {
	d, err := s.g.Debrief(q.ID)
	if err != nil {
		return nil, err
	}
	return struct {
		*game.Record
		Inputs   none              `json:"inputs"`
		Tape     *replay.Recording `json:"tape"`
		Timeline []replay.Moment   `json:"timeline"`
		Text     string            `json:"text"`
	}{Record: d.Record, Tape: d.Tape, Timeline: d.Timeline, Text: d.Report.Text()}, nil
}

func (s *Server) begin(q struct {
	Kind      game.Kind   `json:"kind"`
	Positions []string    `json:"positions"`
	TopDown   bool        `json:"top_down"`
	Role      policy.Role `json:"role"`
	Minutes   int         `json:"minutes"`
	At        time.Time   `json:"at"`
	Relief    bool        `json:"relief"`
	Rate      int         `json:"rate"`
	Exercise  string      `json:"exercise"`
	Override  bool        `json:"override"`
	Calm      bool        `json:"calm"`
	Quiet     bool        `json:"quiet"`
	Scenario  string      `json:"scenario"`
	InCharge  bool        `json:"in_charge"`
}) (any, error) {
	if q.Rate < 0 || q.Rate > 60 {
		return nil, errors.New("between 1 and 60 flights an hour")
	}
	sh, err := s.g.Begin(game.ShiftOptions{Kind: q.Kind, Positions: q.Positions, TopDown: q.TopDown, Role: q.Role,
		Length: time.Duration(q.Minutes) * time.Minute, At: q.At, Relief: q.Relief, Rate: q.Rate, Exercise: q.Exercise, Override: q.Override, Calm: q.Calm, Quiet: q.Quiet, Scenario: q.Scenario, InCharge: q.InCharge})
	if err != nil {
		return nil, err
	}
	if !q.TopDown && q.Kind != game.Exam {
		// On a network the positions below come along. Whoever does not want
		// them leaves them to the computer.
		var ch []coord.Change
		for _, p := range sh.F.Positions {
			if b := sh.Board.Positions[p.ID]; b != nil && b.Into != "" && sh.Board.Staff(p.ID) == sh.Player {
				ch = append(ch, coord.Change{Position: p.ID, Staff: engine.AI + p.ID})
			}
		}
		if len(ch) > 0 {
			if _, err := sh.Act(engine.Input{Kind: engine.DoReconfigure, Changes: ch}); err != nil {
				return nil, err
			}
		}
	}
	s.started()
	return map[string]any{"id": sh.ID, "positions": sh.Positions}, nil
}

// started has a shift wait until the player is ready.
func (s *Server) started() {
	s.rate, s.saved, s.trouble, s.chart = 0, time.Now(), "", nil
}

func (s *Server) resume(none) (any, error) {
	if err := s.g.Resume(); err != nil {
		return nil, err
	}
	s.started()
	return map[string]any{"id": s.g.Shift.ID, "positions": s.g.Shift.Positions}, nil
}

func (s *Server) abandon(none) (any, error) {
	if s.g.Lesson != nil {
		return s.done(s.g.Conclude("broken off"))
	}
	err := s.g.Abandon()
	s.rate = 0
	return none{}, err
}

func (s *Server) end(none) (any, error) {
	if s.g.Shift == nil {
		return nil, errors.New("no shift is going on")
	}
	if s.g.Lesson != nil {
		return s.done(s.g.Conclude("ended by the student"))
	}
	r, err := s.g.End()
	if err != nil {
		return nil, err
	}
	s.rate, s.trouble = 0, ""
	return map[string]any{"id": r.Setup.ID}, nil
}

func (s *Server) setRate(q struct {
	Rate int `json:"rate"`
}) (any, error) {
	if !slices.Contains(Rates, q.Rate) {
		return nil, badRequest{fmt.Errorf("not one of %v", Rates)}
	}
	if l := s.g.Lesson; l != nil && q.Rate > 0 {
		if l.Mode == academy.Classroom {
			return nil, errors.New("the clock stands still in the classroom")
		}
		l.Session.Paused = false
	}
	if q.Rate == 0 && s.rate != 0 {
		s.save()
	}
	s.rate = q.Rate
	return none{}, nil
}

// buttons are what a controller does by hand: at the radar scope, the
// telephone's keys and the supervisor's desk. Everything else is said.
var buttons = []string{engine.DoHandoff, engine.DoAccept, engine.DoReject, engine.DoRecall, engine.DoReconfigure, engine.DoRing,
	engine.DoAnswer, engine.DoHold, engine.DoUnhold, engine.DoRelief, engine.DoAck, engine.DoFinishRelief, engine.DoClose, engine.DoReopen, engine.DoIdentify, engine.DoPushControl, engine.DoRunways, engine.DoAmend, engine.DoDigital}

// action is an engine.Input as a window may give it: who does it is not the
// window's to say.
type action struct {
	Kind     string         `json:"kind"`
	Callsign string         `json:"callsign"`
	Text     string         `json:"text"`
	Outcome  string         `json:"outcome"`
	To       string         `json:"to"`
	From     string         `json:"from"`
	ID       int            `json:"id"`
	Item     int            `json:"item"`
	Topic    coord.Topic    `json:"topic"`
	Changes  []coord.Change `json:"changes"`
}

func (s *Server) act(q action) (any, error) {
	g := s.g.Shift
	if !slices.Contains(buttons, q.Kind) {
		return nil, badRequest{errSpoken}
	}
	if err := s.g.Lesson.Blocked(); err != nil {
		return nil, err
	}
	in := engine.Input{Kind: q.Kind, Callsign: q.Callsign, Text: strings.TrimSpace(q.Text), To: q.To, From: q.From, ID: q.ID,
		Item: q.Item, Topic: q.Topic, Outcome: q.Outcome, Changes: q.Changes}
	switch in.Kind {
	case engine.DoRelief:
		if in.To == "" {
			in.To = g.Player
		}
	case engine.DoReconfigure:
		for i := range in.Changes {
			if c := &in.Changes[i]; c.Staff == "me" {
				c.Staff = g.Player
			} else if c.Staff == "computer" {
				c.Staff = engine.AI + c.Position
			}
		}
	}
	if _, err := g.Act(in); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

func (s *Server) facility(none) (any, error) {
	type node struct {
		facility.Node
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	f := s.env.Facility
	if s.g != nil && s.g.Shift != nil {
		f = s.g.Shift.F
	}
	type xy = [2]float64
	at := func(p facility.Point) xy { return xy{round(p.X, 1), round(p.Y, 1)} }
	type edge struct {
		facility.Edge
		Via  []xy `json:"via,omitempty"` // left out: the line has it
		Line []xy `json:"line"`
	}
	type mark struct {
		Purpose facility.Purpose      `json:"purpose"`
		Basis   facility.Verification `json:"basis"`
		Line    []xy                  `json:"line"`
	}
	type label struct {
		Name string  `json:"name"`
		X    float64 `json:"x"`
		Y    float64 `json:"y"`
	}
	outlines := func(shapes [][]facility.LatLon, least float64) [][]xy {
		all := [][]xy{}
		for _, s := range shapes {
			var r []xy
			for _, v := range s {
				r = append(r, at(f.Project(v[0], v[1])))
			}
			twice := 0.
			for i, p := range r {
				q := r[(i+1)%len(r)]
				twice += p[0]*q[1] - q[0]*p[1]
			}
			if math.Abs(twice)/2 < least {
				continue
			}
			all = append(all, r)
		}
		return all
	}
	v := struct {
		*facility.Facility
		Nodes     []node   `json:"nodes"`
		Edges     []edge   `json:"edges"`
		Pavement  [][]xy   `json:"pavement"`
		Buildings [][]xy   `json:"buildings"`
		Taxiways  []string `json:"taxiways"`
		Marks     []mark   `json:"marks"`
		Labels    []label  `json:"labels"` // where the airport diagram has the names of taxiways
	}{Facility: f, Labels: []label{}, Marks: []mark{}, Nodes: []node{}, Edges: []edge{}, Pavement: outlines(f.Pavement, 0),
		// Sheds are no more than dots on a display, and say nothing to anybody.
		Buildings: outlines(f.Buildings, 5000), Taxiways: append([]string{}, f.Taxiways()...)}
	for _, e := range f.Edges {
		line := []xy{}
		for _, p := range f.Course(e.From, e.To) {
			line = append(line, at(p))
		}
		v.Edges = append(v.Edges, edge{Edge: e, Line: line})
	}
	for _, m := range f.Marks() {
		if m.Purpose == facility.StandLead {
			continue // it guides aircraft onto a stand; on a display there are too many to be of use
		}
		var line []xy
		for _, p := range m.Line {
			line = append(line, at(p))
		}
		v.Marks = append(v.Marks, mark{m.Purpose, m.Basis, line})
	}
	for _, l := range f.Labels {
		p := at(f.Project(l.At[0], l.At[1]))
		v.Labels = append(v.Labels, label{l.Name, p[0], p[1]})
	}
	for _, n := range f.Nodes {
		v.Nodes = append(v.Nodes, node{n, round(n.P.X, 1), round(n.P.Y, 1)})
	}
	return v, nil
}

type chart = viceair.Chart

func (s *Server) charts(none) (any, error) {
	if s.chart == nil {
		a, ok := s.g.Shift.Air.(*viceair.Air)
		if !ok {
			return nil, errors.New("there is no radar")
		}
		c := a.Chart()
		for _, p := range s.g.Shift.F.Positions {
			if p.Sector != nil {
				c.Sectors = append(c.Sectors, viceair.Outline{Sector: *p.Sector, Position: p.ID})
			}
		}
		for _, n := range s.g.Shift.F.Airspace.Neighbors {
			c.Sectors = append(c.Sectors, viceair.Outline{Sector: n})
		}
		s.chart = &c
	}
	return s.chart, nil
}

// path is the way an aircraft in flight is going to take.
func (s *Server) path(q byID) (any, error) {
	a, ok := s.g.Shift.Air.(*viceair.Air)
	if !ok {
		return nil, errors.New("there is no radar")
	}
	return a.Path(q.ID), nil
}

func (s *Server) videoMap(q byID) (any, error) {
	a, ok := s.g.Shift.Air.(*viceair.Air)
	if !ok {
		return nil, errors.New("there is no radar")
	}
	reach := 70.0
	if s.g.Shift.F.Airspace.Enroute {
		reach = 200
	}
	m := a.Map(q.ID, reach)
	if m == nil {
		return nil, errors.New("no such map")
	}
	return m, nil
}
