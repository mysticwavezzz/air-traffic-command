package ui

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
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
		"office":   on(needGame, false, (*Server).officePage),
		"lesson":   on(needGame, false, (*Server).lesson),
		"quiz":     on(needGame, true, (*Server).quiz),
		"library":  on(needNothing, false, (*Server).library),
		"bookmark": on(needGame, true, (*Server).bookmark),
		"read":     on(needGame, true, (*Server).read),
		"away":     on(needGame, true, (*Server).away),
		"case":     on(needGame, false, (*Server).caseInfo),
		"report":   on(needGame, true, (*Server).report),
		"accept":   on(needGame, true, (*Server).acceptDecision),
		"appeal":   on(needGame, true, (*Server).appeal),
		"debrief":  on(needGame, false, (*Server).debrief),
		// Starting and ending one.
		"begin":   on(needGame, true, (*Server).begin),
		"resume":  on(needGame, true, (*Server).resume),
		"abandon": on(needGame, true, (*Server).abandon),
		"end":     on(needGame, true, (*Server).end),
		// During it.
		"rate":     on(needShift, true, (*Server).setRate),
		"act":      on(needShift, true, (*Server).act),
		"suggest":  on(needShift, false, (*Server).suggest),
		"words":    on(needShift, false, (*Server).words),
		"route":    on(needShift, false, (*Server).route),
		"facility": on(needNothing, false, (*Server).facility),
		"chart":    on(needShift, false, (*Server).charts),
		"map":      on(needShift, false, (*Server).videoMap),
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
	}
	type access struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
		Name string `json:"name"`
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
		Flights   []leg             `json:"flights"`
		Sessions  []session         `json:"sessions"`
		Cases     []caseLine        `json:"cases"`
		Bookmarks []string          `json:"bookmarks"`
	}{ID: g.Save.ID, Name: g.Save.Name, Mode: g.Save.Mode, Ladder: g.Profile.Ladder(), Next: g.Profile.Next(), Hours: g.Profile.Hours(),
		Training: g.Profile.Training, Unread: g.Profile.Unread(), Away: g.Away, Offers: []career.Offer{}, Roster: []person{}, Flights: []leg{},
		Sessions: []session{}, Cases: []caseLine{}, Bookmarks: g.Profile.Bookmarks}
	if p := g.Pending(); p != nil {
		v.Pending = &pending{p.ID, p.Kind, p.Start, p.Positions}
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
	ids, err := g.Sessions()
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		r, err := g.Session(id)
		if err != nil {
			return nil, err
		}
		v.Sessions = append(v.Sessions, session{id, r.Setup.Kind, r.Setup.Start, r.Setup.Positions, r.Report.Score, r.Report.Rated, r.Passed, r.Cases})
	}
	slices.Reverse(v.Sessions)

	w := g.World
	if w == nil {
		return v, nil
	}
	v.Now = w.Now
	for _, p := range s.env.Facility.Positions {
		if p.Kind != "center" {
			v.Access = append(v.Access, access{p.ID, p.Kind, p.RadioName, g.Profile.May(p.Kind, w.Now)})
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
		x := leg{At: l.EstOut, Callsign: l.Callsign, Other: l.To, Type: w.Aircraft[l.Tail].Type, Status: string(l.Status), Late: int(l.Delay().Minutes())}
		if l.To == w.Net.Home {
			x.At, x.Other, x.Arrives = l.EstOn, l.From, true
		} else if l.From != w.Net.Home {
			continue
		}
		if !x.At.Before(w.Now) && x.At.Before(w.Now.Add(12*time.Hour)) {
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
		Level string `json:"level"`
	}
	rs := []rule{}
	for _, r := range policy.Search(q.Query, q.Topic, policy.Status(q.Status), mode) {
		rs = append(rs, rule{r, r.Severity.String()})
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
}) (any, error) {
	if q.Rate < 0 || q.Rate > 60 {
		return nil, errors.New("between 1 and 60 flights an hour")
	}
	sh, err := s.g.Begin(game.ShiftOptions{Kind: q.Kind, Positions: q.Positions, TopDown: q.TopDown, Role: q.Role,
		Length: time.Duration(q.Minutes) * time.Minute, At: q.At, Relief: q.Relief, Rate: q.Rate, Exercise: q.Exercise, Override: q.Override, Calm: q.Calm})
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
	err := s.g.Abandon()
	s.rate = 0
	return none{}, err
}

func (s *Server) end(none) (any, error) {
	if s.g.Shift == nil {
		return nil, errors.New("no shift is going on")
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
	if q.Rate == 0 && s.rate != 0 {
		s.save()
	}
	s.rate = q.Rate
	return none{}, nil
}

// action is an engine.Input as a window may give it: who does it is not the
// window's to say.
type action struct {
	Kind     string         `json:"kind"`
	Callsign string         `json:"callsign"`
	Text     string         `json:"text"`
	Orders   []order.Order  `json:"orders"`
	To       string         `json:"to"`
	From     string         `json:"from"`
	ID       int            `json:"id"`
	Item     int            `json:"item"`
	Topic    coord.Topic    `json:"topic"`
	Outcome  string         `json:"outcome"`
	Changes  []coord.Change `json:"changes"`
}

func (s *Server) act(q action) (any, error) {
	g := s.g.Shift
	in := engine.Input{Kind: q.Kind, Callsign: q.Callsign, Text: strings.TrimSpace(q.Text), Orders: q.Orders, To: q.To, From: q.From, ID: q.ID,
		Item: q.Item, Topic: q.Topic, Outcome: q.Outcome, Changes: q.Changes, Wait: true}
	switch in.Kind {
	case engine.DoInstruct:
		// What is heard on the frequency is always what the orders say.
		var err error
		if in.Text, err = s.phrase(in.Callsign, in.Orders); err != nil {
			return nil, err
		}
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
	out, err := g.Act(in)
	if err != nil {
		return nil, err
	}
	v := map[string]any{"ok": true}
	if r := out.Result; r != nil && out.Clearance == nil {
		v["ok"], v["reason"], v["status"] = false, r.Reason, r.Status
		if r.Reason == "" {
			v["reason"] = "nothing was transmitted"
		}
	}
	if out.Clearance != nil {
		v["text"] = out.Clearance.Text
	}
	return v, nil
}

// phrase puts orders into words.
func (s *Server) phrase(callsign string, orders []order.Order) (string, error) {
	g := s.g.Shift
	if len(orders) == 0 {
		return "", errors.New("no instruction")
	}
	if orders[0].Kind == order.Radar {
		a, ok := g.Air.(*viceair.Air)
		if !ok || len(orders) != 1 {
			return "", errors.New("give radar instructions by themselves")
		}
		return a.Words(callsign, orders[0].Text)
	}
	f := g.Flight(callsign)
	if f == nil {
		return "", fmt.Errorf("no flight %s", callsign)
	}
	return order.Written.Transmission(f.Said(), orders), nil
}

func (s *Server) words(q struct {
	Callsign string        `json:"callsign"`
	Orders   []order.Order `json:"orders"`
}) (any, error) {
	t, err := s.phrase(q.Callsign, q.Orders)
	return map[string]string{"text": t}, err
}

// suggest returns what an AI controller would do now, for the window to
// carry out as it is.
func (s *Server) suggest(none) (any, error) {
	g := s.g.Shift
	in := g.Advise(g.Player)
	if in == nil {
		return map[string]any{"action": nil}, nil
	}
	a := action{Kind: in.Kind, Callsign: in.Callsign, Text: in.Text, Orders: in.Orders, To: in.To, From: in.From, ID: in.ID, Item: in.Item,
		Topic: in.Topic, Outcome: in.Outcome}
	name := a.Callsign
	if t, ok := g.Air.Target(a.Callsign); ok {
		name = engine.CallName(a.Callsign, t.Telephony)
	}
	text := in.Text
	switch in.Kind {
	case engine.DoAccept:
		text = "Accept the handoff of " + name
	case engine.DoHandoff:
		text = "Hand " + name + " off to the center"
	case engine.DoAnswer:
		text = "Answer the telephone"
	case engine.DoHangUp:
		text = "Tell the caller: " + in.Text
	case engine.DoRing:
		text = "Ring " + s.radioName(in.To) + ": " + in.Text
	}
	return map[string]any{"action": a, "text": text, "callsign": a.Callsign}, nil
}

func (s *Server) radioName(id string) string {
	if p := s.env.Facility.Position(id); p != nil {
		return p.RadioName
	}
	return id
}

// route plans a taxi route without giving it.
func (s *Server) route(q struct {
	Callsign string   `json:"callsign"`
	To       string   `json:"to"` // a runway end or a stand
	Via      []string `json:"via"`
	At       string   `json:"at"` // the taxiway of an intersection departure
}) (any, error) {
	g := s.g.Shift
	node := q.To
	if r, _ := g.F.Runway(q.To); r != nil {
		n, err := g.Surf.DepartureNode(q.To, q.At)
		if err != nil {
			return nil, err
		}
		node = n
	}
	r, err := g.Surf.PlanTaxi(q.Callsign, node, ground.Options{Via: q.Via})
	if err != nil {
		return nil, err
	}
	return map[string]any{"nodes": r.Nodes, "length_ft": r.Length, "via": ground.TaxiwaysOf(g.F, r.Nodes),
		"crosses": ground.Crossings(g.F, r.Nodes), "opposing": g.Surf.Opposing(q.Callsign, r.Nodes)}, nil
}

func (s *Server) facility(none) (any, error) {
	type node struct {
		facility.Node
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	f := s.env.Facility
	v := struct {
		*facility.Facility
		Nodes    []node   `json:"nodes"`
		Taxiways []string `json:"taxiways"`
	}{Facility: f, Taxiways: f.Taxiways()}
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
		s.chart = &c
	}
	return s.chart, nil
}

func (s *Server) videoMap(q byID) (any, error) {
	a, ok := s.g.Shift.Air.(*viceair.Air)
	if !ok {
		return nil, errors.New("there is no radar")
	}
	m := a.Map(q.ID, 70)
	if m == nil {
		return nil, errors.New("no such map")
	}
	return m, nil
}
