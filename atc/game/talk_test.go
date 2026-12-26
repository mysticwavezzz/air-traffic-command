package game

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/llm"
	"github.com/mmp/vice/atc/policy"
)

// transmissions counts what was said on every frequency.
func transmissions(g *Game) (n int) {
	for _, e := range g.Shift.Log.All() {
		if e.Type == "radio.transmission" {
			n++
		}
	}
	return n
}

func last(l *Lesson) academy.Line { return l.Lines[len(l.Lines)-1] }

// What is said to the instructor does what it says, without any model.
func TestTalk(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	l := teach(t, g, "gnd-taxi", academy.Guided)
	works(t, g, 90*time.Second)
	radio := transmissions(g)
	say := func(words string) academy.Line {
		t.Helper()
		o, d, err := g.Talk(words)
		if err != nil || o != nil || d != nil {
			t.Fatalf("%q: %v %v %v", words, o, d, err)
		}
		return last(l)
	}
	if x := say("What is the rule for a readback?"); len(x.Cite) == 0 || l.Desk.Rule == "" {
		t.Errorf("a rule: %+v", x)
	}
	if x := say("What is the capital of France?"); len(x.Cite) != 0 || !strings.Contains(x.Text, "won't guess") {
		t.Errorf("a question about nothing here: %+v", x)
	}
	say("Pull up the airport diagram")
	if l.Desk.Chart != "AD" {
		t.Errorf("the chart is %q", l.Desk.Chart)
	}
	say("Where is taxiway bravo?")
	if n := len(l.Marks); n == 0 || l.Marks[n-1].Layer != "map" {
		t.Errorf("marks: %+v", l.Marks)
	}
	say("Clear the marks")
	if len(l.Marks) != 0 {
		t.Error("marks are left")
	}
	for i := 0; i < 600 && g.Shift.Advise(g.Shift.Player) == nil; i++ {
		g.Shift.Step()
		l.Tick()
	}
	radio = transmissions(g)
	say("Show me how")
	if l.Control != "instructor" || l.Blocked() == nil {
		t.Error("the instructor did not take over")
	}
	say("I have the controls")
	if l.Control != "student" || l.Blocked() != nil {
		t.Error("the student did not get the controls back")
	}
	if n := transmissions(g); n != radio {
		t.Errorf("%d words to the instructor were on the radio", n-radio)
	}
}

// With a model, the answer is asked for outside of the game, checked, and
// only then said. What the model wants to do is limited to pointing.
func TestTalkWithModel(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	answer := `{"say": "It is on file.", "cites": ["readback"], "tool": "open_chart", "args": {"chart": "AD"}}`
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": answer}}}})
	}))
	defer h.Close()
	c, err := llm.New(llm.Config{Enabled: true, URL: h.URL, Model: "m", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	g.Env.LLM = c
	l := teach(t, g, "del-chart", academy.Guided)
	works(t, g, 60*time.Second)
	o, _, err := g.Talk("Why does a crew have to repeat the readback of a clearance?")
	if err != nil || o == nil || !l.Thinking {
		t.Fatal(o, err)
	}
	if s := o.Question.Screen; strings.Contains(s, `"case"`) || strings.Contains(s, "issues") || strings.Contains(s, "truth") {
		t.Errorf("the model is told what the student has to find: %s", s)
	}
	if n := len(o.Question.Cards); n == 0 || n > 6 {
		t.Errorf("%d rules", n)
	}
	inputs := len(g.Shift.Inputs)
	answer = strings.Replace(answer, "readback", o.Question.Cards[0].ID, 1)
	a, err := o.Answer(context.Background(), c)
	g.Answered(o, a, err)
	if x := last(l); err != nil || x.By != "model" || l.Desk.Chart != "AD" || l.Thinking {
		t.Errorf("%v %+v, chart %q", err, x, l.Desk.Chart)
	}
	// It fails: the scripted answer comes, with its source.
	o, _, _ = g.Talk("When is a clearance amended by voice?")
	answer = `{"say": "I clear it for you.", "cites": [], "tool": "issue_clearance", "args": {"callsign": "DAL1"}}`
	a, err = o.Answer(context.Background(), c)
	if !errors.Is(err, llm.ErrInvalid) {
		t.Errorf("%+v %v", a, err)
	}
	g.Answered(o, a, err)
	if x := last(l); x.By != "script" || x.Text != o.Fallback || l.Trouble == "" {
		t.Errorf("%+v, trouble %q", x, l.Trouble)
	}
	if n := len(g.Shift.Inputs); n != inputs {
		t.Errorf("the conversation did %d things in the simulation", n-inputs)
	}
	// An answer that comes after the session has ended is dropped.
	o, _, _ = g.Talk("When is a clearance amended by voice, again?")
	n := len(l.Lines)
	if _, err := g.Conclude("over"); err != nil {
		t.Fatal(err)
	}
	n = max(n, len(l.Lines))
	g.Answered(o, llm.Answer{Say: "Late."}, nil)
	if len(l.Lines) != n {
		t.Error("a late answer was said")
	}
}

// During an examination nothing is answered and no model is asked.
func TestTalkInExam(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	c, _ := llm.New(llm.Config{Enabled: true, URL: "http://127.0.0.1:1/", Model: "m"})
	g.Env.LLM = c
	l, err := g.Check("s1", "s1-del-check")
	if err != nil {
		t.Skip(err)
	}
	rev := l.Desk
	o, _, err := g.Talk("What is the rule for a readback?")
	if err != nil || o != nil || len(last(l).Cite) != 0 || l.Desk != rev || !strings.Contains(last(l).Text, "can't help") {
		t.Errorf("%v %v %+v", o, err, last(l))
	}
}

// What is found for a question is about it, and nothing is found for what is
// not on file.
func TestLibrary(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	l := teach(t, g, "del-chart", academy.Guided)
	works(t, g, 30*time.Second)
	for ask, want := range map[string]string{
		"How much separation do I need between two aircraft on radar?": "3 miles",
		"When may an aircraft cross a runway?":                         "runway",
		"What's the wake separation behind a heavy?":                   "minutes",
		"What do I do if the readback was wrong?":                      "read",
		"When can I turn a jet after departure at Raleigh?":            "3,000",
		"What is a hot spot?":                                          "hot spot",
		"Which charts is a hotdog on?":                                 "won't guess",
		"Who won the world cup?":                                       "won't guess",
		"Can you tell Delta to hold position for me?":                  "show me how",
	} {
		if _, _, err := g.Talk(ask); err != nil {
			t.Fatal(err)
		}
		x := last(l)
		t.Logf("%s\n   -> %v %s", ask, x.Cite, x.Text)
		if !strings.Contains(strings.ToLower(x.Text), want) {
			t.Errorf("%q does not have %q", ask, want)
		}
	}
}
