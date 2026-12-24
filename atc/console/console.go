// Package console works a game with typed commands. It is for testing and
// for looking into saves, and shows how a user interface uses the game
// package; it is not meant to be the way to play.
package console

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/store"
)

// Console is a person at the keyboard.
type Console struct {
	Env *game.Env
	St  *store.Store
	Out io.Writer
	G   *game.Game

	seen  uint64
	heard int
}

type command struct {
	name, args, help string
	shift            bool // only during a shift
	game             bool // only with a save open
	run              func(c *Console, a []string, rest string) error
}

var errUsage = errors.New("usage")

var commands []command

func init() {
	commands = []command{
		{"help", "", "list the commands", false, false, (*Console).help},
		{"saves", "", "list the saves", false, false, (*Console).saves},
		{"new", "ID MODE [SEED] [NAME...]", "make a save; the mode is virtual, professional or sandbox", false, false, (*Console).new},
		{"open", "ID", "open a save", false, false, (*Console).open},
		{"library", "[WORDS...]", "search the procedure library", false, false, (*Console).library},
		{"rule", "ID", "show a procedure", false, false, (*Console).rule},
		{"lessons", "", "list the lessons", false, false, (*Console).lessons},
		{"lesson", "ID", "show a lesson and its quiz", false, false, (*Console).lesson},
		{"status", "", "say where things stand", false, true, (*Console).status},
		{"quiz", "LESSON ANSWER...", "answer a quiz with the numbers of the options", false, true, (*Console).quiz},
		{"career", "", "show qualifications, hours and training", false, true, (*Console).career},
		{"offers", "", "suggest shifts", false, true, (*Console).offers},
		{"roster", "", "show who is on duty", false, true, (*Console).roster},
		{"news", "[N]", "show the bulletin", false, true, (*Console).news},
		{"inbox", "[N]", "show messages", false, true, (*Console).inbox},
		{"board", "[N]", "show the next flights at the airport", false, true, (*Console).board},
		{"away", "HOURS", "let the world go on", false, true, (*Console).away},
		{"bookmark", "RULE", "bookmark a procedure", false, true, (*Console).bookmark},
		{"shift", "POSITION[+POSITION] [MINUTES] [relief] [topdown] [override] [instructor|supervisor|observer]", "start a shift", false, true, (*Console).shift},
		{"practice", "POSITION[+POSITION] [MINUTES] [RATE]", "practice with made-up traffic", false, true, (*Console).practice},
		{"check", "[EXERCISE]", "do a practical check", false, true, (*Console).check},
		{"resume", "", "go on with a saved shift", false, true, func(c *Console, _ []string, _ string) error { return c.G.Resume() }},
		{"abandon", "", "drop the shift", false, true, func(c *Console, _ []string, _ string) error { return c.G.Abandon() }},
		{"sessions", "", "list the sessions that have ended", false, true, (*Console).sessions},
		{"debrief", "SESSION [CALLSIGN]", "show the assessment and the timeline", false, true, (*Console).debrief},
		{"seek", "SESSION SECOND", "show a moment of a session", false, true, (*Console).seek},
		{"verify", "SESSION", "play a session again and compare", false, true, (*Console).verify},
		{"cases", "", "list the reviews", false, true, (*Console).cases},
		{"case", "ID", "show a review", false, true, (*Console).caseInfo},
		{"report", "CASE [factor=X] TEXT", "give your view of an event", false, true, (*Console).report},
		{"accept-decision", "CASE", "agree with a decision", false, true, (*Console).acceptDecision},
		{"appeal", "CASE TEXT", "ask for a second review", false, true, (*Console).appeal},
		{"save", "", "store the game, also during a shift", false, true, func(c *Console, _ []string, _ string) error { return c.G.Store() }},

		{"wait", "[SECONDS]", "let time pass", true, true, (*Console).wait},
		{"strips", "", "list the flights", true, true, (*Console).strips},
		{"positions", "", "list the positions", true, true, (*Console).positions},
		{"say", "TEXT", "transmit; a line that is no command is transmitted as well", true, true, (*Console).say},
		{"advise", "", "suggest something to do", true, true, (*Console).advise},
		{"auto", "SECONDS", "do what is suggested for a while", true, true, (*Console).auto},
		{"handoff", "CALLSIGN POSITION", "offer a handoff", true, true, act(engine.DoHandoff, 2)},
		{"accept", "CALLSIGN", "accept a handoff", true, true, act(engine.DoAccept, 1)},
		{"reject", "CALLSIGN [REASON]", "reject a handoff", true, true, act(engine.DoReject, 1)},
		{"recall", "CALLSIGN", "take back a handoff", true, true, act(engine.DoRecall, 1)},
		{"calls", "", "list telephone calls", true, true, (*Console).calls},
		{"ring", "FROM TO TOPIC [CALLSIGN] TEXT", "call another position", true, true, (*Console).ring},
		{"answer", "CALL", "answer the telephone", true, true, actID(engine.DoAnswer)},
		{"hold", "CALL", "put a call on hold", true, true, actID(engine.DoHold)},
		{"unhold", "CALL", "take it off hold", true, true, actID(engine.DoUnhold)},
		{"talk", "CALL TEXT", "say something on the telephone", true, true, actID(engine.DoTalk)},
		{"hangup", "CALL approved|denied|noted [TEXT]", "end a call", true, true, (*Console).hangup},
		{"relief", "POSITION", "take over a position and hear the briefing", true, true, (*Console).relief},
		{"ack", "RELIEF ITEM", "acknowledge an item of the briefing", true, true, (*Console).ack},
		{"have", "RELIEF", "\"I have it\": finish the relief", true, true, actID(engine.DoFinishRelief)},
		{"combine", "POSITION INTO", "combine positions", true, true, (*Console).combine},
		{"split", "POSITION [STAFF]", "open a position again", true, true, (*Console).split},
		{"close", "RUNWAY|TAXIWAY REASON", "close a runway or taxiway", true, true, actTo(engine.DoClose)},
		{"reopen", "RUNWAY|TAXIWAY", "open it again", true, true, actTo(engine.DoReopen)},
		{"end", "", "sign off and end the shift", true, true, (*Console).end},
	}
}

func (c *Console) printf(f string, a ...any) { fmt.Fprintf(c.Out, f, a...) }

// Run reads commands until quit or the end of the input.
func (c *Console) Run(in io.Reader) error {
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "quit" {
			return nil
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := c.Do(line); err != nil {
			c.printf("! %v\n", err)
		}
	}
	return sc.Err()
}

// Do carries out one line.
func (c *Console) Do(line string) error {
	name, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	i := slices.IndexFunc(commands, func(k command) bool { return k.name == name })
	if i < 0 {
		if c.G != nil && c.G.Shift != nil {
			return c.say(nil, line)
		}
		return fmt.Errorf("unknown command %q; try help", name)
	}
	k := commands[i]
	switch {
	case k.game && c.G == nil:
		return errors.New("no save is open")
	case k.shift && c.G.Shift == nil:
		return errors.New("no shift is going on")
	}
	err := k.run(c, strings.Fields(rest), rest)
	if errors.Is(err, errUsage) {
		return fmt.Errorf("usage: %s %s", k.name, k.args)
	}
	return err
}

func (c *Console) help(_ []string, _ string) error {
	for _, k := range commands {
		c.printf("%-60s %s\n", k.name+" "+k.args, k.help)
	}
	return nil
}

func (c *Console) saves(_ []string, _ string) error {
	ss, err := c.St.List()
	for _, s := range ss {
		c.printf("%-12s %-13s %-20s %s\n", s.ID, s.Mode, s.Name, s.Updated.Format(time.DateTime))
	}
	return err
}

func (c *Console) new(a []string, _ string) error {
	if len(a) < 2 {
		return errUsage
	}
	o := game.Options{ID: a[0], Name: a[0], Mode: policy.Mode(a[1]), Seed: uint64(time.Now().UnixNano())}
	if len(a) > 2 {
		n, err := strconv.ParseUint(a[2], 10, 64)
		if err != nil {
			return errUsage
		}
		o.Seed = n
	}
	if len(a) > 3 {
		o.Name = strings.Join(a[3:], " ")
	}
	g, err := game.Create(c.Env, c.St, o)
	if err != nil {
		return err
	}
	c.G = g
	return c.status(nil, "")
}

func (c *Console) open(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	g, err := game.Open(c.Env, c.St, a[0])
	if err != nil {
		return err
	}
	c.G, c.seen, c.heard = g, 0, 0
	if g.Away != nil {
		c.printf("%s\n", g.Away.Text)
	}
	return c.status(nil, "")
}

func (c *Console) status(_ []string, _ string) error {
	g := c.G
	c.printf("%s (%s), world time %s, %d unread messages\n", g.Save.Name, g.Save.Mode, g.World.Now.Format("Mon Jan 2 2006 15:04Z"), g.Profile.Unread())
	if p := g.Pending(); p != nil {
		c.printf("shift %s was saved in progress: resume or abandon\n", p.ID)
	}
	if g.Shift != nil {
		c.printf("%s\n", g.Shift.Status())
	} else if s := g.Profile.Next(); s != nil {
		c.printf("next: %s", s.Title)
		if s.Ready {
			c.printf(", ready for the check %s\n", s.Check)
		} else {
			c.printf(", missing %s\n", strings.Join(s.Missing, ", "))
		}
	}
	return nil
}

func (c *Console) library(_ []string, rest string) error {
	for _, r := range policy.Search(rest, "", "", "") {
		c.printf("%-20s [%s] %s (%s %s)\n", r.ID, r.Status, r.Title, r.Source, r.Section)
	}
	return nil
}

func (c *Console) rule(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	r := policy.ByID(a[0])
	if r == nil {
		return errors.New("no such procedure")
	}
	c.printf("%s\n%s\nSource: %s %s, %s [%s]\n%s\n", r.Title, r.Summary, r.Source, r.Section, r.Edition, r.Status, r.URL)
	return nil
}

func (c *Console) lessons(_ []string, _ string) error {
	for _, l := range career.Lessons() {
		mark := " "
		if c.G != nil {
			if s := c.G.Profile.Studies[l.ID]; s != nil && !s.Passed.IsZero() {
				mark = "x"
			}
		}
		c.printf("[%s] %-14s %s (%d min)\n", mark, l.ID, l.Title, l.Minutes)
	}
	return nil
}

func (c *Console) lesson(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	l := career.FindLesson(a[0])
	if l == nil {
		return errors.New("no such lesson")
	}
	c.printf("%s\n\n%s\n\n", l.Title, strings.Join(l.Body, "\n\n"))
	if l.Limits != "" {
		c.printf("In this simulation: %s\n\n", l.Limits)
	}
	for i, q := range l.Quiz {
		c.printf("%d. %s\n", i+1, q.Text)
		for k, o := range q.Options {
			c.printf("   %d) %s\n", k+1, o)
		}
	}
	return nil
}

func (c *Console) quiz(a []string, _ string) error {
	if len(a) < 2 {
		return errUsage
	}
	var as []int
	for _, x := range a[1:] {
		n, err := strconv.Atoi(x)
		if err != nil {
			return errUsage
		}
		as = append(as, n-1)
	}
	r, err := c.G.Profile.Answer(a[0], as, c.G.World.Now)
	if err != nil {
		return err
	}
	for i, ok := range r.Right {
		c.printf("%d. %s %s\n", i+1, map[bool]string{true: "right.", false: "wrong."}[ok], r.Why[i])
	}
	c.printf("%.0f%%, %s\n", r.Share*100, map[bool]string{true: "passed", false: "not passed; try again at any time"}[r.Passed])
	return nil
}

func (c *Console) career(_ []string, _ string) error {
	p := c.G.Profile
	for _, s := range p.Ladder() {
		switch {
		case s.Held:
			c.printf("[x] %s\n", s.Title)
		case s.Ready:
			c.printf("[ ] %s: ready for the check %s\n", s.Title, s.Check)
		default:
			c.printf("[ ] %s: missing %s\n", s.Title, strings.Join(s.Missing, ", "))
		}
	}
	c.printf("%.1f hours on position in %d sessions\n", p.Hours(), len(p.Shifts))
	for _, t := range p.Training {
		c.printf("training from %s: lessons %v, check %q, done %v\n", t.Case, t.Lessons, t.Check, !t.Done.IsZero())
	}
	return nil
}

func (c *Console) offers(_ []string, _ string) error {
	os := c.G.Offers()
	if len(os) == 0 {
		c.printf("no shift yet: you may not work any position; see career, lessons and practice\n")
	}
	for _, o := range os {
		c.printf("%s for %.1f h at %s: %d flights, %s\n", o.From.Format("Jan 2 15:04Z"), o.Hours, o.Kind, o.Traffic, o.Why)
	}
	return nil
}

func (c *Console) roster(_ []string, _ string) error {
	for _, d := range c.G.World.OnDuty(c.G.World.Now) {
		if p := c.G.World.Person(d.Person); p != nil {
			c.printf("%-11s %s (%s, %d years, trust %d) until %s\n", d.Kind, p.Name, p.Role, p.Years, p.Trust, d.To.Format("15:04Z"))
		}
	}
	return nil
}

func count(a []string, def int) int {
	if len(a) > 0 {
		if n, err := strconv.Atoi(a[0]); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func (c *Console) news(a []string, _ string) error {
	b := c.G.World.Bulletin
	for _, it := range b[max(0, len(b)-count(a, 8)):] {
		c.printf("%s [%s, simulated] %s\n    %s (events %v)\n", it.At.Format("Jan 2 15:04Z"), it.Scope, it.Title, it.Text, it.Sources)
		c.G.World.Mark(true, it.ID)
	}
	return nil
}

func (c *Console) inbox(a []string, _ string) error {
	b := c.G.Profile.Inbox
	for _, m := range b[max(0, len(b)-count(a, 8)):] {
		c.printf("%s from %s: %s\n", m.At.Format("Jan 2 15:04Z"), m.From, m.Text)
		c.G.Profile.MarkRead(m.ID)
	}
	return nil
}

func (c *Console) board(a []string, _ string) error {
	w := c.G.World
	type row struct {
		at   time.Time
		text string
	}
	var rows []row
	for _, l := range w.Legs {
		at, dir := l.EstOut, "to   "+l.To
		if l.To == w.Net.Home {
			at, dir = l.EstOn, "from "+l.From
		} else if l.From != w.Net.Home {
			continue
		}
		if at.Before(w.Now) || at.After(w.Now.Add(24*time.Hour)) {
			continue
		}
		late := ""
		if d := l.EstOut.Sub(l.SchedOut); d >= 5*time.Minute {
			late = fmt.Sprintf(", %d min late", int(d.Minutes()))
		}
		rows = append(rows, row{at, fmt.Sprintf("%s %-8s %s %s %s%s", at.Format("15:04Z"), l.Callsign, dir, w.Aircraft[l.Tail].Type, l.Status, late)})
	}
	slices.SortFunc(rows, func(a, b row) int {
		return strings.Compare(a.at.Format(time.RFC3339)+a.text, b.at.Format(time.RFC3339)+b.text)
	})
	for _, r := range rows[:min(len(rows), count(a, 12))] {
		c.printf("%s\n", r.text)
	}
	return nil
}

func (c *Console) away(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	h, err := strconv.ParseFloat(a[0], 64)
	if err != nil {
		return errUsage
	}
	s, err := c.G.Leave(time.Duration(h * float64(time.Hour)))
	if err == nil {
		c.printf("%s\n", s.Text)
	}
	return err
}

func (c *Console) bookmark(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	return c.G.Profile.Bookmark(a[0], !slices.Contains(c.G.Profile.Bookmarks, a[0]))
}

func (c *Console) began(s *game.Shift, err error) error {
	if err != nil {
		return err
	}
	c.seen, c.heard = 0, 0
	c.printf("%s\n", s.Status())
	if s.Trainee {
		if p := c.G.World.Person(s.Mentor); p != nil {
			c.printf("you work as a trainee; %s is with you\n", p.Name)
		}
	}
	return nil
}

func (c *Console) options(a []string) game.ShiftOptions {
	o := game.ShiftOptions{Length: time.Hour}
	if len(a) > 0 && a[0] != "-" {
		o.Positions = strings.Split(a[0], "+")
	}
	numbers := 0
	for _, x := range a[min(1, len(a)):] {
		switch x {
		case "relief":
			o.Relief = true
		case "topdown":
			o.TopDown = true
		case "override":
			o.Override = true
		case "instructor", "supervisor", "observer":
			o.Role = policy.Role(x)
		default:
			if n, err := strconv.Atoi(x); err == nil {
				if numbers++; numbers == 1 {
					o.Length = time.Duration(n) * time.Minute
				} else {
					o.Rate = n
				}
			}
		}
	}
	return o
}

func (c *Console) shift(a []string, _ string) error {
	if len(a) == 0 {
		return errUsage
	}
	return c.began(c.G.Begin(c.options(a)))
}

func (c *Console) practice(a []string, _ string) error {
	if len(a) == 0 {
		return errUsage
	}
	o := c.options(a)
	o.Kind = game.Practice
	return c.began(c.G.Begin(o))
}

func (c *Console) check(a []string, _ string) error {
	o := game.ShiftOptions{Kind: game.Exam}
	if len(a) > 0 {
		o.Exercise = a[0]
	}
	return c.began(c.G.Begin(o))
}

func (c *Console) sessions(_ []string, _ string) error {
	ids, err := c.G.Sessions()
	if err != nil {
		return err
	}
	for _, id := range ids {
		r, err := c.G.Session(id)
		if err != nil {
			return err
		}
		c.printf("%s %-8s %s %s, %d points, cases %v\n", id, r.Setup.Kind, r.Setup.Start.Format("Jan 2 15:04Z"), strings.Join(r.Setup.Positions, "+"), r.Report.Score, r.Cases)
	}
	return nil
}

func (c *Console) debrief(a []string, _ string) error {
	if len(a) == 0 {
		return errUsage
	}
	d, err := c.G.Debrief(a[0])
	if err != nil {
		return err
	}
	c.printf("%s", d.Report.Text())
	for _, m := range d.Timeline {
		if len(a) > 1 && m.About != a[1] && !strings.Contains(m.Text, a[1]) {
			continue
		}
		c.printf("%6d %s #%d %-8s %s\n", m.Tick, m.At.Format("15:04:05"), m.Seq, m.Kind, m.Text)
	}
	return nil
}

func (c *Console) seek(a []string, _ string) error {
	if len(a) != 2 {
		return errUsage
	}
	tick, err := strconv.Atoi(a[1])
	if err != nil {
		return errUsage
	}
	d, err := c.G.Debrief(a[0])
	if err != nil {
		return err
	}
	f, _ := d.Tape.At(tick)
	c.printf("%s after %d seconds\n", d.Tape.Start.Add(time.Duration(f.Tick)*time.Second).Format("15:04:05Z"), f.Tick)
	for _, m := range f.Marks {
		c.printf("%-9s %9.5f %10.5f %5d ft %3d kt %-10s %s\n", m.Callsign, m.Lat, m.Lon, m.Altitude, m.Speed, m.Phase, m.Owner)
	}
	return nil
}

func (c *Console) verify(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	d, err := c.G.Debrief(a[0])
	if err != nil {
		return err
	}
	if err := d.Player.Verify(d.Digest); err != nil {
		return err
	}
	c.printf("the replay of %s is identical: %d events, digest %.16s\n", a[0], d.Record.Events, d.Digest)
	return nil
}

func (c *Console) cases(_ []string, _ string) error {
	for _, k := range c.G.Cases {
		c.printf("%s %-15s %s %s\n", k.ID, k.State, k.Rule, k.Text)
	}
	return nil
}

func (c *Console) caseInfo(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	k := c.G.Case(a[0])
	if k == nil {
		return errors.New("no such case")
	}
	c.printf("%s, %s, %s at %s: %s\n", k.ID, k.State, k.Rule, k.Opened.Format("Jan 2 15:04:05Z"), k.Text)
	if len(k.Again) > 0 {
		c.printf("and %d more times in the session\n", len(k.Again))
	}
	c.printf("%d aircraft worked; weather %s; doubts %v\n", k.Evidence.Aircraft, k.Evidence.Weather, k.Evidence.Doubts)
	for _, l := range k.Evidence.Transcript {
		c.printf("    %s\n", l)
	}
	if k.Form != nil {
		c.printf("your report: %s %v\n", k.Form.Text, k.Form.Factors)
	}
	if d := k.Decision; d != nil {
		c.printf("decision by %s: %s, %s: %s\n", d.By, d.Cause, d.Remedy, strings.Join(d.Reasons, "; "))
	}
	if d := k.Second; d != nil {
		c.printf("second review by %s: %s, %s: %s\n", d.By, d.Cause, d.Remedy, strings.Join(d.Reasons, "; "))
	}
	return nil
}

func (c *Console) report(a []string, rest string) error {
	if len(a) < 2 {
		return errUsage
	}
	text := strings.TrimSpace(strings.TrimPrefix(rest, a[0]))
	var factors []string
	if f, ok := strings.CutPrefix(a[1], "factor="); ok {
		factors, text = strings.Split(f, ","), strings.TrimSpace(strings.TrimPrefix(text, a[1]))
	}
	if _, err := c.G.Submit(a[0], text, factors...); err != nil {
		return err
	}
	return c.caseInfo(a[:1], "")
}

func (c *Console) acceptDecision(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	_, err := c.G.Accept(a[0])
	return err
}

func (c *Console) appeal(a []string, rest string) error {
	if len(a) < 2 {
		return errUsage
	}
	if _, err := c.G.Appeal(a[0], strings.TrimSpace(strings.TrimPrefix(rest, a[0]))); err != nil {
		return err
	}
	return c.caseInfo(a[:1], "")
}

// During a shift.

// new things that the player would hear or see.
func (c *Console) follow() {
	s := c.G.Shift
	mine := s.Board.Works(s.Player)
	for _, e := range s.Log.Since(c.seen) {
		c.seen = e.Seq
		at := e.Time.Format("15:04:05")
		switch {
		case (e.Type == "radio.transmission" || e.Type == "radio.blocked") && (len(mine) == 0 || slices.Contains(mine, e.Data["channel"])):
			t := e.Data["text"]
			if e.Type == "radio.blocked" {
				t = "(blocked)"
			}
			c.printf("%s %s: %s\n", at, e.Actor, t)
		case e.Type == "phone.ringing" && slices.Contains(mine, e.Data["to"]):
			c.printf("%s telephone %s from %s: %s %s\n", at, e.Entity, e.Data["from"], e.Data["topic"], e.Data["subject"])
		case e.Type == "handoff.offered" && slices.Contains(mine, e.Data["to"]):
			c.printf("%s handoff of %s from %s\n", at, e.Entity, e.Data["from"])
		case e.Type == "rule.finding" && e.Actor == s.Player:
			c.printf("%s * %s: %s (%s)\n", at, e.Data["severity"], e.Data["text"], e.Data["rule"])
		case e.Type == "flight.go_around" || e.Type == "runway.flow":
			c.printf("%s %s %s\n", at, e.Type, e.Entity)
		}
	}
}

func (c *Console) wait(a []string, _ string) error {
	for range count(a, 10) {
		c.G.Shift.Step()
		c.follow()
	}
	return nil
}

func (c *Console) say(_ []string, text string) error {
	out, err := c.G.Shift.Act(engine.Input{Kind: engine.DoSay, Text: text})
	if err != nil {
		return err
	}
	if out.Clearance == nil && out.Result != nil {
		c.printf("? %s\n", out.Result.Reason)
	}
	c.follow()
	return nil
}

func describe(in *engine.Input) string {
	switch in.Kind {
	case engine.DoSay:
		return in.Text
	case engine.DoAccept:
		return "accept " + in.Callsign
	case engine.DoAnswer:
		return fmt.Sprintf("answer %d", in.ID)
	case engine.DoHangUp:
		return fmt.Sprintf("hangup %d %s %s", in.ID, in.Outcome, in.Text)
	case engine.DoRing:
		return fmt.Sprintf("ring %s %s %s %s %s", in.From, in.To, in.Topic, in.Callsign, in.Text)
	}
	return in.Kind
}

func (c *Console) advise(_ []string, _ string) error {
	if in := c.G.Shift.Advise(c.G.Shift.Player); in != nil {
		c.printf("> %s\n", describe(in))
	} else {
		c.printf("nothing to say now; nobody waits, or the frequency is in use\n")
	}
	return nil
}

func (c *Console) auto(a []string, _ string) error {
	s := c.G.Shift
	s.Autoplay(time.Duration(count(a, 60))*time.Second, func(in *engine.Input, err error) {
		c.follow()
		if err != nil {
			c.printf("! %s: %v\n", describe(in), err)
		}
	})
	c.follow()
	return nil
}

func (c *Console) strips(_ []string, _ string) error {
	s := c.G.Shift
	for _, f := range s.Flights() {
		kind, other := "A", f.Origin
		if f.Departure {
			kind, other = "D", f.Dest
		}
		c.printf("%s %-9s %-5s %-5s %-9s rwy %-3s stand %-4s %-8s wants %-9s v%d\n", kind, f.Callsign, f.Type, other, f.Phase, f.Runway, f.Stand, s.Board.Owners[f.Callsign], f.Request, f.Version)
	}
	if slices.Contains(s.Board.Works(s.Player), "PCT_RIC") || len(s.Positions) == 0 {
		for _, t := range s.Air.Targets() {
			if t.Airborne && t.Ours {
				c.printf("  %-9s %-5s %6.0f ft %3.0f kt heading %03.0f\n", t.Callsign, t.Type, t.Altitude, t.Speed, t.Heading)
			}
		}
	}
	return nil
}

func (c *Console) positions(_ []string, _ string) error {
	s := c.G.Shift
	for _, id := range s.Board.IDs() {
		p := s.Board.Positions[id]
		into := ""
		if p.Into != "" {
			into = " (combined with " + p.Into + ")"
		}
		c.printf("%-8s %-9s %s%s\n", id, p.Kind, s.Board.Staff(id), into)
	}
	return nil
}

func (c *Console) act(in engine.Input) error {
	_, err := c.G.Shift.Act(in)
	c.follow()
	return err
}

func act(kind string, least int) func(*Console, []string, string) error {
	return func(c *Console, a []string, _ string) error {
		if len(a) < least {
			return errUsage
		}
		in := engine.Input{Kind: kind, Callsign: strings.ToUpper(a[0])}
		if kind == engine.DoHandoff {
			in.To = a[1]
		} else {
			in.Text = strings.Join(a[1:], " ")
		}
		return c.act(in)
	}
}

func actID(kind string) func(*Console, []string, string) error {
	return func(c *Console, a []string, _ string) error {
		if len(a) == 0 {
			return errUsage
		}
		id, err := strconv.Atoi(a[0])
		if err != nil {
			return errUsage
		}
		return c.act(engine.Input{Kind: kind, ID: id, Text: strings.Join(a[1:], " ")})
	}
}

func actTo(kind string) func(*Console, []string, string) error {
	return func(c *Console, a []string, _ string) error {
		if len(a) == 0 {
			return errUsage
		}
		return c.act(engine.Input{Kind: kind, To: a[0], Text: strings.Join(a[1:], " ")})
	}
}

func (c *Console) calls(_ []string, _ string) error {
	for _, k := range c.G.Shift.Board.Calls {
		c.printf("%d %s to %s, %s %s: %s %s\n", k.ID, k.From, k.To, k.Topic, k.Subject, k.State, k.Outcome)
		for _, l := range k.Lines {
			c.printf("    %s %s: %s\n", l.At.Format("15:04:05"), l.Who, l.Text)
		}
	}
	return nil
}

func (c *Console) ring(a []string, _ string) error {
	if len(a) < 4 {
		return errUsage
	}
	in := engine.Input{Kind: engine.DoRing, From: a[0], To: a[1], Topic: coord.Topic(a[2]), Text: strings.Join(a[3:], " ")}
	if c.G.Shift.Flight(a[3]) != nil {
		in.Callsign, in.Text = a[3], strings.Join(a[4:], " ")
	}
	return c.act(in)
}

func (c *Console) hangup(a []string, _ string) error {
	if len(a) < 2 {
		return errUsage
	}
	id, err := strconv.Atoi(a[0])
	if err != nil {
		return errUsage
	}
	return c.act(engine.Input{Kind: engine.DoHangUp, ID: id, Outcome: a[1], Text: strings.Join(a[2:], " ")})
}

func (c *Console) relief(a []string, _ string) error {
	if len(a) != 1 {
		return errUsage
	}
	id, items, err := c.G.Shift.TakeOver(a[0])
	if err != nil {
		return err
	}
	c.printf("relief %d of %s\n", id, a[0])
	for i, it := range items {
		c.printf("  %d. %s\n", i+1, it)
	}
	return nil
}

func (c *Console) ack(a []string, _ string) error {
	if len(a) != 2 {
		return errUsage
	}
	id, e1 := strconv.Atoi(a[0])
	if a[1] == "all" {
		for i := 0; ; i++ {
			if _, err := c.G.Shift.Act(engine.Input{Kind: engine.DoAck, ID: id, Item: i}); err != nil {
				if e1 != nil {
					return errUsage
				} else if i == 0 {
					return err
				}
				return nil // that was the last one
			}
		}
	}
	item, e2 := strconv.Atoi(a[1])
	if e1 != nil || e2 != nil {
		return errUsage
	}
	return c.act(engine.Input{Kind: engine.DoAck, ID: id, Item: item - 1})
}

func (c *Console) combine(a []string, _ string) error {
	if len(a) != 2 {
		return errUsage
	}
	return c.act(engine.Input{Kind: engine.DoReconfigure, Changes: []coord.Change{{Position: a[0], Into: a[1]}}})
}

func (c *Console) split(a []string, _ string) error {
	if len(a) == 0 {
		return errUsage
	}
	staff := c.G.Shift.Player
	if len(a) > 1 {
		if staff = a[1]; staff == "ai" {
			staff = engine.AI + a[0]
		}
	}
	return c.act(engine.Input{Kind: engine.DoReconfigure, Changes: []coord.Change{{Position: a[0], Staff: staff}}})
}

func (c *Console) end(_ []string, _ string) error {
	r, err := c.G.End()
	if err != nil {
		return err
	}
	c.printf("%s", r.Report.Text())
	if r.Passed != nil {
		c.printf("check %s: %s %s\n", r.Setup.Exercise, map[bool]string{true: "passed", false: "not passed:"}[*r.Passed], strings.Join(r.Notes, "; "))
	}
	for _, id := range r.Cases {
		c.printf("a review was opened: %s\n", id)
	}
	return nil
}
