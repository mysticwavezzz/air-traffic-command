package game

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/llm"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/replay"
	"github.com/mmp/vice/atc/store"
)

var shared *Env

// env shares the slow part of the set-up; the clock is the test's own.
func env(t testing.TB, clock *time.Time) *Env {
	if shared == nil {
		e, err := NewEnv(os.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		shared = e
	}
	if _, err := shared.catalog(); err != nil {
		t.Fatal(err)
	}
	return &Env{Facility: shared.Facility, Sectors: shared.Sectors, Airports: shared.Airports, LogDir: t.TempDir(), Clock: func() time.Time { return *clock }, cat: shared.cat, once: shared.once}
}

func start(t testing.TB, mode policy.Mode) (*Game, *time.Time) {
	t.Helper()
	return begin(t, Options{Mode: mode})
}

// before is a save with the ratings of before there was an academy.
func before(t testing.TB, mode policy.Mode) (*Game, *time.Time) {
	t.Helper()
	return begin(t, Options{Mode: mode, Classic: true})
}

func begin(t testing.TB, o Options) (*Game, *time.Time) {
	t.Helper()
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	e := env(t, &clock)
	st, err := store.Open(filepath.Join(t.TempDir(), "saves.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if o.Seed == 0 {
		o.Seed = 11
	}
	o.ID, o.Name, o.Player, o.Start = "a", "Test", "Pat", time.Date(2025, 10, 6, 13, 0, 0, 0, time.UTC)
	g, err := Create(e, st, o)
	if err != nil {
		t.Fatal(err)
	}
	return g, &clock
}

// follow plays for a time by doing what is suggested, typed as text.
func follow(t testing.TB, s *Shift, d time.Duration) {
	t.Helper()
	var next time.Time
	for range int(d / time.Second) {
		if !s.Now().Before(next) {
			if in := s.Advise(s.Player); in != nil {
				out, err := s.Act(*in)
				if err != nil {
					t.Fatalf("%+v: %v", in, err)
				}
				if out.Result != nil && out.Clearance == nil {
					t.Errorf("%q was not understood: %s", in.Text, out.Result.Reason)
				}
				next = s.Now().Add(4 * time.Second)
			}
		}
		s.Step()
	}
}

func study(t testing.TB, g *Game, ids ...string) {
	t.Helper()
	for _, id := range ids {
		var as []int
		for _, q := range career.FindLesson(id).Quiz {
			as = append(as, q.Answer)
		}
		if a, err := g.Profile.Answer(id, as, g.World.Now); err != nil || !a.Passed {
			t.Fatal(id, err)
		}
	}
}

// TestCareer goes from a new save to the first qualification and a shift in
// the living world, through the checks, saving in the middle.
func TestCareer(t *testing.T) {
	g, clock := before(t, policy.Virtual)
	if _, err := g.Begin(ShiftOptions{Positions: []string{"RIC_GND"}}); !errors.Is(err, career.ErrLocked) {
		t.Errorf("a beginner got ground control: %v", err)
	}
	if _, err := g.Begin(ShiftOptions{Kind: Exam}); !errors.Is(err, career.ErrLocked) {
		t.Errorf("a check without lessons: %v", err)
	}
	study(t, g, "orientation", "radio", "clearance", "ground")

	// A trainee works with a mentor, and takes over with a briefing.
	s, err := g.Begin(ShiftOptions{Positions: []string{"RIC_GND"}, TopDown: true, Relief: true, Length: 40 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Trainee || s.Mentor == "" || !slices.Equal(s.Positions, []string{"RIC_GND", "RIC_DEL"}) {
		t.Errorf("%+v", s.Setup)
	}
	s.Run(3 * time.Minute)
	for _, pos := range s.Positions {
		id, items, err := s.TakeOver(pos)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) < 3 {
			t.Errorf("a thin briefing: %q", items)
		}
		if _, err := s.Act(engine.Input{Kind: engine.DoFinishRelief, ID: id}); err == nil {
			t.Error("the relief was finished before the briefing was")
		}
		for i := range items {
			if _, err := s.Act(engine.Input{Kind: engine.DoAck, ID: id, Item: i}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Act(engine.Input{Kind: engine.DoFinishRelief, ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	follow(t, s, 15*time.Minute)

	// Leave in the middle and come back days later.
	if err := g.Store(); err != nil {
		t.Fatal(err)
	}
	digest, worldNow := s.Digest(), g.World.Now
	*clock = clock.Add(72 * time.Hour)
	h, err := Open(g.Env, g.St, "a")
	if err != nil {
		t.Fatal(err)
	}
	if h.Pending() == nil {
		t.Fatal("the shift is gone")
	}
	if _, err := h.Begin(ShiftOptions{Positions: []string{"RIC_GND"}}); !errors.Is(err, ErrPending) {
		t.Errorf("a second shift: %v", err)
	}
	if err := h.Resume(); err != nil {
		t.Fatal(err)
	}
	if h.Shift.Digest() != digest || !h.World.Now.Equal(worldNow) {
		t.Fatal("the shift is not where it was left")
	}
	g, s = h, h.Shift
	follow(t, s, 22*time.Minute)
	if !s.Over() {
		t.Error("the shift is not over")
	}
	r, err := g.End()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s\n%s", s.Status(), r.Report.Text())
	if r.Report.Score < 80 || !r.Report.Rated {
		t.Errorf("following the suggestions gives %d points", r.Report.Score)
	}
	if h := g.Profile.Hours("ground"); h < 0.55 || h > 0.7 {
		t.Errorf("%.2f hours were logged", h)
	}
	if g.Profile.Unread() < 2 {
		t.Error("nobody said anything about the shift")
	}
	if err := g.World.Check(); err != nil {
		t.Error(err)
	}
	flown := 0
	for _, e := range g.World.Log.All() {
		if e.Type == "leg.out" && e.Data["session"] == "true" {
			flown++
		}
	}
	if flown != s.Metrics().Departures || flown == 0 {
		t.Errorf("the world counts %d departures, the session %d", flown, s.Metrics().Departures)
	}
	if s.bridge.Skipped > 0 {
		t.Errorf("%d flights have no route", s.bridge.Skipped)
	}

	// The debrief: jump about in the tape, and to an exact moment.
	d, err := g.Debrief(r.Setup.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Timeline) < 20 || !slices.ContainsFunc(d.Timeline, func(m replay.Moment) bool { return m.Kind == "radio" }) {
		t.Errorf("%d moments", len(d.Timeline))
	}
	mid := d.Timeline[len(d.Timeline)/2]
	f, ok := d.Tape.At(mid.Tick)
	if !ok || f.Tick != mid.Tick || len(f.Marks) == 0 {
		t.Error("no picture")
	}
	at, err := d.Player.Seek(mid.Tick)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := at.Log.Get(mid.Seq); !ok || e.Data["text"] != d.Events[mid.Seq-1].Data["text"] {
		t.Error("the event is not in the replayed session at its time")
	}
	if _, err := d.Player.Seek(mid.Tick / 2); err != nil { // back
		t.Error(err)
	}
	if err := d.Player.Verify(r.Digest); err != nil {
		t.Error(err)
	}

	// The practical check.
	before := g.World.Digest
	if s, err = g.Begin(ShiftOptions{Kind: Exam}); err != nil {
		t.Fatal(err)
	}
	follow(t, s, s.Length)
	if r, err = g.End(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s\n%s", s.Status(), r.Report.Text())
	if r.Passed == nil || !*r.Passed {
		t.Fatalf("the check was not passed: %v", r.Notes)
	}
	if _, ok := g.Profile.Held["v-ground"]; !ok {
		t.Error("no qualification")
	}
	if g.World.Digest != before {
		t.Error("the check changed the world")
	}
	if a := g.Profile.May("ground", g.World.Now); !a.OK || a.Training {
		t.Errorf("%+v", a)
	}

	// Away for days: the world goes on for one.
	from := g.World.Now
	*clock = clock.Add(5 * 24 * time.Hour)
	if g, err = Open(g.Env, g.St, "a"); err != nil {
		t.Fatal(err)
	}
	if g.Away == nil || !g.Away.Capped || g.World.Now.Sub(from) != 24*time.Hour {
		t.Errorf("%+v", g.Away)
	}
	t.Log(g.Away.Text)
	if len(g.Offers()) == 0 {
		t.Error("no shift is suggested")
	}
}

// TestCases plays badly on purpose and follows a case to its end.
func TestCases(t *testing.T) {
	g, _ := start(t, policy.Professional)
	for _, q := range []string{"p-delivery", "p-ground", "p-tower"} {
		g.Profile.Held[q] = g.World.Now
	}
	study(t, g, "tower", "ground")
	var ids []string
	for range 4 {
		s, err := g.Begin(ShiftOptions{Positions: []string{"RIC_TWR"}, Length: 40 * time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		// Whoever holds short goes at once.
		said := map[string]time.Time{}
		for range 2400 {
			for _, f := range s.Flights() {
				if s.Board.Owners[f.Callsign] == "RIC_TWR" && f.Request == "takeoff" {
					if s.Now().Sub(said[f.Callsign]) < 15*time.Second {
						continue
					}
					said[f.Callsign] = s.Now()
					if _, err := s.Act(engine.Input{Kind: engine.DoSay, Callsign: f.Callsign, Text: f.Callsign + " runway " + f.Runway + " cleared for takeoff"}); err != nil {
						t.Fatal(err)
					}
				} else if s.Metrics().Ticks%6 == 0 {
					if in := s.Advise(s.Player); in != nil && !strings.Contains(in.Text, "line up") {
						_, _ = s.Act(*in)
					}
				}
			}
			s.Step()
		}
		r, err := g.End()
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.Cases...)
		t.Logf("%d points, cases %v", r.Report.Score, r.Cases)
	}
	if len(ids) < 1 {
		t.Skip("nothing serious happened")
	}
	c, err := g.Submit(ids[0], "I did not check the runway before the clearance.", "workload")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %s", c.Text, g.Profile.Inbox[len(g.Profile.Inbox)-1].Text)
	if len(c.Evidence.Events) == 0 || len(c.Evidence.Transcript) == 0 || c.Decision == nil || c.Form == nil {
		t.Errorf("%+v", c)
	}
	if c, err = g.Appeal(ids[0], "The aircraft was already rolling."); err != nil {
		t.Fatal(err)
	}
	if c.Second == nil || c.Second.By == c.Decision.By || c.Second.By == player {
		t.Errorf("the appeal was heard by %+v", c.Second)
	}
	if _, err := g.Appeal(ids[0], "again"); err == nil {
		t.Error("a second appeal")
	}
	t.Log(g.Profile.Inbox[len(g.Profile.Inbox)-1].Text)
}

func TestObserverAndSandbox(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	s, err := g.Begin(ShiftOptions{Role: policy.RoleObserver, Length: 10 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	s.Run(5 * time.Minute)
	if _, err := s.Act(engine.Input{Kind: engine.DoSay, Text: "ATC1 hold position"}); !errors.Is(err, engine.ErrReadOnly) {
		t.Errorf("an observer: %v", err)
	}
	if err := g.Abandon(); err != nil {
		t.Fatal(err)
	}
	if s, err = g.Begin(ShiftOptions{Positions: []string{"PCT_RIC"}, TopDown: true, Length: 10 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	if len(s.Positions) != 4 {
		t.Error(s.Positions)
	}
	s.Run(2 * time.Minute)
	if _, err := g.End(); err != nil {
		t.Fatal(err)
	}
	if len(g.Cases) > 0 {
		t.Error("the sandbox has consequences")
	}
}

// TestModesAndRoles starts a shift in every mode and works every position.
func TestModesAndRoles(t *testing.T) {
	for _, mode := range []policy.Mode{policy.Virtual, policy.Professional, policy.Sandbox} {
		g, _ := before(t, mode)
		if mode != policy.Sandbox { // somebody who holds no position yet has to study first
			if len(g.Offers()) > 0 {
				t.Errorf("%s: a beginner is offered a shift", mode)
			}
			study(t, g, "orientation", "radio", "clearance", "ground")
		}
		if len(g.Offers()) == 0 {
			t.Errorf("%s: no shift is offered", mode)
		}
		pos := "RIC_DEL"
		if mode != policy.Sandbox {
			if _, err := g.Begin(ShiftOptions{Positions: []string{"PCT_RIC"}}); err == nil {
				t.Errorf("%s: a beginner works approach", mode)
			}
		}
		s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{pos}, Length: 5 * time.Minute, Rate: 40})
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if len(s.Positions) != 1 || s.Positions[0] != pos {
			t.Errorf("%s: %v", mode, s.Positions)
		}
		follow(t, s, 5*time.Minute)
		if _, err := g.End(); err != nil {
			t.Fatal(err)
		}
		if g, err = Open(g.Env, g.St, "a"); err != nil || g.Profile.Mode != mode || len(g.Profile.Shifts) != 1 {
			t.Errorf("%s: %v, %+v", mode, err, g)
		}
	}
	for _, pos := range []string{"RIC_DEL", "RIC_GND", "RIC_TWR", "PCT_RIC"} {
		g, _ := start(t, policy.Sandbox)
		s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{pos}, Length: 30 * time.Minute, Rate: 40})
		if err != nil {
			t.Fatal(err)
		}
		done := map[string]int{}
		s.Autoplay(25*time.Minute, func(in *engine.Input, err error) {
			if err != nil {
				t.Errorf("%s: %+v: %v", pos, in, err)
			}
			done[string(in.Kind)]++
		})
		t.Logf("%s: %v", pos, done)
		if len(done) == 0 {
			t.Errorf("%s has nothing to do", pos)
		}
		_ = g.Abandon()
	}
}

// TestFixtureInvalidLLM: what a language model answers is only ever used as
// wording, so a malformed answer changes no clearance.
func TestFixtureInvalidLLM(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		_, _ = w.Write([]byte(`{"choices": [{"message": {"content": "{\"clearance\": `))
	}))
	defer srv.Close()
	g, _ := start(t, policy.Sandbox)
	c, err := llm.New(llm.Config{Enabled: true, URL: srv.URL, Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	g.Env.LLM = c
	s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"RIC_TWR"}, TopDown: true, Length: time.Hour, Rate: 40})
	if err != nil {
		t.Fatal(err)
	}
	var f *engine.Flight
	for range 50 {
		follow(t, s, time.Minute)
		for _, x := range s.Flights() {
			if x.Version >= 5 && (f == nil || x.Callsign < f.Callsign) {
				f = x
			}
		}
		if f != nil {
			break
		}
	}
	if f == nil {
		t.Fatal("no aircraft has had five clearances")
	}
	version, digest := f.Version, s.Digest()
	r := c.Reword(context.Background(), "a pilot's answer", "UNABLE", nil)
	if !r.Fallback || r.Text != "UNABLE" || r.Reason == "" {
		t.Errorf("%+v", r)
	}
	if f.Version != version || s.Digest() != digest {
		t.Error("the session changed")
	}
	if _, err := g.End(); err != nil {
		t.Fatal(err)
	}
	if asked == 0 {
		t.Error("the model was never asked")
	}
}

// TestNoWeatherOnFile starts on a day for which no weather is bundled.
func TestNoWeatherOnFile(t *testing.T) {
	g, clock := start(t, policy.Sandbox)
	*clock = time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC)
	g, err := Create(g.Env, g.St, Options{ID: "b", Name: "Later", Player: "Pat", Mode: policy.Sandbox, Seed: 3, Start: time.Date(2035, 5, 7, 13, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []Kind{Work, Practice} {
		s, err := g.Begin(ShiftOptions{Kind: kind, Positions: []string{"RIC_TWR"}, TopDown: true, Length: 15 * time.Minute})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		w := s.Air.Weather()
		t.Logf("%s: %+v", kind, w)
		if !w.Fallback {
			t.Error("the weather is not marked as made up")
		}
		follow(t, s, 5*time.Minute)
		if _, err := g.End(); err != nil {
			t.Fatal(err)
		}
	}
}
