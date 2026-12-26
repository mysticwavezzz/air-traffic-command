package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/llm"
	"github.com/mmp/vice/atc/policy"
)

// Wondering is a question that a script has no exact answer to. A language model may
// answer it, outside of the game's lock; Fallback is what is said otherwise.
type Wondering struct {
	Question llm.Question
	session  string
	mode     academy.Mode
	Words    string
	Fallback string
	Cite     []string
}

// spoken makes one string of the words, for looking phrases up in.
func spoken(words string) string {
	return " " + strings.Join(strings.FieldsFunc(strings.ToLower(words), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }), " ") + " "
}

// Talk is what the student says to the instructor, on their own line and never
// on the radio. What is asked for in plain words is done at once. A question is
// answered from the rules that apply here; if there is a language model, it is
// returned for that instead. In an oral examination the words are the answer.
func (g *Game) Talk(words string) (*Wondering, *Done, error) {
	l := g.Lesson
	if words = strings.TrimSpace(words); words == "" || len(words) > 600 {
		return nil, nil, fmt.Errorf("say something, in up to 600 letters")
	}
	if l == nil {
		return nil, nil, errNone
	}
	if l.Mode == academy.Exam {
		if l.exam != nil && l.exam.Kind == "oral" {
			d, err := g.Says(words)
			return nil, d, err
		}
		l.Heard(l.world(), words)
		l.Announce(l.world(), "I can't help with anything during the examination. Work it as you think best.")
		return nil, nil, nil
	}
	said, w := spoken(words), l.world()
	has := func(ps ...string) bool {
		return slices.ContainsFunc(ps, func(p string) bool { return strings.Contains(said, " "+p+" ") })
	}
	short := len(strings.Fields(said)) <= 7
	reply := func(text string, cite ...string) (*Wondering, *Done, error) {
		return nil, nil, l.Replies(w, words, text, "script", cite...)
	}
	note := func() { l.Heard(w, words) }
	do := func(tool string, args map[string]string) error {
		if r := l.Do(w, academy.Call{SessionID: l.ID, Tool: tool, Actor: "script", Args: args}); r.Status != "success" {
			return fmt.Errorf("%s", r.Reason)
		}
		return nil
	}
	// What is about the lesson itself comes first, also while a question waits.
	switch {
	case has("my controls", "i have the controls", "i have control", "my position", "let me do it", "let me try", "i ll take it", "give it back"):
		note()
		if l.Control != "instructor" {
			return reply("You have the controls already.")
		}
		l.Take()
		return reply("Your controls. I'm next to you.")
	case has("show me how", "you do it", "do it for me", "your controls", "demonstrate", "can you do", "take over"):
		note()
		if err := l.Give(); err != nil {
			return reply("I can't do that here: " + err.Error() + ".")
		}
		return nil, nil, l.Replies(w, "", "My controls. Watch what I look at first.", "script")
	case short && has("stop", "quiet", "be quiet", "hold on", "wait"):
		note()
		l.Hush()
		return nil, nil, nil
	case short && has("pause", "freeze", "stop the clock"):
		note()
		_ = do("request_pause", nil)
		return nil, nil, l.Replies(w, "", "Paused. Take your time.", "script")
	case short && has("resume", "unpause", "start the clock", "carry on with the traffic") && l.Mode != academy.Classroom:
		note()
		_ = do("resume", nil)
		return nil, nil, nil
	case short && has("repeat", "say again", "again please", "one more time", "say that again"):
		note()
		if l.Mode == academy.Classroom {
			l.Repeat(w)
		} else if n := lastSaid(l.Session); n != "" {
			return nil, nil, l.Replies(w, "", n, "script")
		}
		return nil, nil, nil
	case l.Mode == academy.Classroom && short && has("go back", "previous", "back"):
		note()
		l.Back(w)
		return nil, nil, nil
	case short && has("clear the marks", "clear the annotations", "remove the marks", "clear the screen"):
		note()
		_ = do("clear_annotations", nil)
		return nil, nil, nil
	case l.Mode == academy.Classroom && short && l.Asked == "" && has("next", "continue", "go on", "go ahead", "ready", "yes", "ok", "okay", "got it", "understood", "carry on", "makes sense"):
		note()
		l.Next(w)
		return nil, nil, nil
	case l.Mode == academy.Classroom && short && has("skip", "next question", "next one"):
		note()
		l.Next(w)
		return nil, nil, nil
	case has("i don t know", "no idea", "give me the answer") && l.Asked != "":
		l.Tries = 1
		_, err := l.Answer(w, -1, "I don't know")
		if l.Asked != "" { // a question with choices asks for a number then
			if q := academy.The.Question(l.Asked); q != nil && len(q.Options) > 0 {
				_, err = l.Answer(w, (q.Answer+1)%len(q.Options), "I don't know")
			}
		}
		return nil, nil, err
	}
	asks := strings.Contains(words, "?") || slices.ContainsFunc([]string{" what ", " why ", " how ", " when ", " where ", " which ", " who ", " can ", " do ", " does ", " is ", " explain ", " tell ", " show "}, func(p string) bool { return strings.HasPrefix(said, p) })
	if l.Asked != "" && !(asks && len(strings.Fields(said)) > 3 && !strings.HasPrefix(said, " is ")) {
		_, err := l.Answer(w, number(said), words)
		return nil, nil, err
	}
	general := has("if", "when", "about", "with", "for") // of what is done in a case, and not of now
	if has("help", "hint", "stuck", "what now", "what next", "who is next") || !general && has("what should i do", "what do i do", "what do i say", "what should i say", "what would you do") {
		note()
		return nil, nil, l.Hint()
	}
	if has("how am i doing", "how did i do", "my progress") {
		return reply(l.standing())
	}
	if has("thank you", "thanks", "great", "cool", "ok", "okay", "got it") && short {
		return reply("Good.")
	}
	if l.Control != "instructor" && has("tell", "call", "clear", "ask", "turn", "answer") && has("for me") {
		return reply("I don't talk to anybody for you. If you want to see it done, say: show me how.")
	}
	charts := w.charts()
	if has("chart", "diagram", "plate", "show me", "pull up", "open", "bring up") {
		if id := chartIn(charts, said); id != "" {
			if err := do("open_chart", map[string]string{"chart": id}); err == nil {
				note()
				return nil, nil, l.Replies(w, "", charts.Get(id).Title+".", "script")
			}
		}
	}
	if f := w.facility(); f != nil && has("where is", "where s", "show me", "point to", "which one is") {
		if args := placeIn(f, said); args != nil {
			_ = do("clear_annotations", nil)
			if err := do("annotate_map", args); err == nil {
				note()
				return nil, nil, l.Replies(w, "", "Here, on the map.", "script")
			}
		}
	}
	if cs := l.flightIn(said); cs != "" {
		_ = do("select_flight", map[string]string{"callsign": cs})
		if text, rules := l.about(cs); text != "" && !g.Env.LLM.On() {
			return reply(text, rules...)
		}
	}
	// A question. Rules that apply here are the only source.
	query := said
	if has("why", "explain", "what does that mean", "more about that") && len(strings.Fields(said)) <= 5 {
		if c := lastCited(l.Session); c != "" {
			r := policy.ByID(c)
			query = r.Title
		}
	}
	mode, at, fac := policy.Virtual, g.now(), "KRDU"
	if g.Shift != nil {
		fac = g.Shift.F.ID
	}
	found := Find(query, mode, fac, at)
	told, best := taught(query, l.Module)
	var rs []policy.Rule
	for _, f := range found {
		rs = append(rs, f.Rule)
	}
	o := &Wondering{session: l.ID, mode: l.Mode, Words: words}
	switch {
	case len(found) > 0 && found[0].Share >= answers && found[0].Share >= best-0.15:
		r := found[0].Rule
		if as, ok, _ := r.On(at); ok {
			r = as
		}
		o.Fallback, o.Cite = r.Summary+" That is from "+source(r)+".", []string{r.ID}
	case best >= answers:
		p := told[0]
		o.Fallback = apart(p.Text)
		if len(p.Rules) > 0 {
			o.Cite = p.Rules[:1]
		}
	default:
		o.Fallback = "I don't have anything on file that answers that, so I won't guess."
		if len(found) > 0 {
			o.Fallback += " The nearest I have is about this: " + strings.ToLower(found[0].Title[:1]) + found[0].Title[1:] + "."
		} else {
			o.Fallback += " Try other words, or look in the reference library."
		}
	}
	if !g.Env.LLM.On() {
		if len(o.Cite) > 0 {
			_ = do("show_reference_card", map[string]string{"rule": o.Cite[0]})
		}
		return reply(o.Fallback, o.Cite...)
	}
	m := academy.The.Module(l.Module)
	q := llm.Question{Words: words, With: l.With, Lesson: m.Title + ". " + m.Goal + " Mode: " + string(l.Mode) + ".", Tools: pointing, Check: func(tool string, args map[string]string) error {
		for k := range args { // what does not belong to the tool does no harm
			if !slices.Contains(points[tool], k) || args[k] == "" {
				delete(args, k)
			}
		}
		return academy.Valid(academy.Act{Tool: tool, Args: args})
	}}
	for _, p := range told {
		q.Notes = append(q.Notes, p.Text)
	}
	if c := lastCited(l.Session); c != "" && !slices.ContainsFunc(rs, func(r policy.Rule) bool { return r.ID == c }) {
		rs = append(rs, *policy.ByID(c))
	}
	for _, r := range rs {
		if as, ok, _ := r.On(at); ok {
			r = as
		}
		q.Cards = append(q.Cards, llm.Card{ID: r.ID, Title: r.Title, Text: r.Summary, Source: source(r)})
	}
	for _, c := range charts.All() {
		q.Charts = append(q.Charts, c.ID)
	}
	if b, err := json.Marshal(w.State()); err == nil {
		q.Screen = string(b)
	}
	for _, x := range l.Lines[max(0, len(l.Lines)-8):] {
		if x.Kind != "tool" && x.Kind != "note" {
			q.Recent = append(q.Recent, x.Who+": "+x.Text)
		}
	}
	o.Question = q
	note()
	l.Thinking = true
	return o, nil, nil
}

// pointing are the tools offered to a model in an answer, in words.
var pointing = map[string]string{
	"open_chart":             `{"chart": "a name from charts"}`,
	"show_reference_card":    `{"rule": "a rule id"}`,
	"select_flight":          `{"callsign": "from the screen"}`,
	"annotate_map":           `{"taxiway": "A"} or {"runway": "5L"} or {"callsign": "..."}, with "label": "a few words"`,
	"highlight_chart_region": `{"chart": "a name from charts", "word": "a word that is printed on it"}`,
}

// points are what each of them can be told.
var points = map[string][]string{"open_chart": {"chart"}, "show_reference_card": {"rule"}, "select_flight": {"callsign"},
	"annotate_map": {"taxiway", "runway", "callsign", "label"}, "highlight_chart_region": {"chart", "word"}}

// Answer asks the model, without the game's lock.
func (o *Wondering) Answer(ctx context.Context, c *llm.Client) (llm.Answer, error) {
	return c.Instruct(ctx, o.Question)
}

// Answered has the instructor say what came of a question: the model's answer,
// or the scripted one if there was an error. An answer to a session that has
// ended, or has become an examination, is dropped.
func (g *Game) Answered(o *Wondering, a llm.Answer, err error) {
	l := g.Lesson
	if l == nil || l.ID != o.session || l.Ended != "" || l.Mode == academy.Exam {
		return
	}
	l.Thinking = false
	w := l.world()
	if err != nil {
		if len(o.Cite) > 0 {
			l.Do(w, academy.Call{SessionID: l.ID, Tool: "show_reference_card", Actor: "script", Args: map[string]string{"rule": o.Cite[0]}})
		}
		l.Trouble = err.Error()
		_ = l.Replies(w, "", o.Fallback, "script", o.Cite...)
		return
	}
	l.Trouble = ""
	switch {
	case a.Tool != "":
		l.Asking()
		r := l.Do(w, academy.Call{SessionID: l.ID, Revision: l.Revision, Tool: a.Tool, Args: a.Args, Actor: "model", Mode: o.mode})
		if r.Status != "success" {
			l.Trouble = a.Tool + ": " + r.Reason
		}
	case len(a.Cites) > 0:
		l.Do(w, academy.Call{SessionID: l.ID, Tool: "show_reference_card", Actor: "script", Args: map[string]string{"rule": a.Cites[0]}})
	}
	_ = l.Replies(w, "", a.Say, "model", a.Cites...)
}

func source(r policy.Rule) string {
	return strings.TrimSpace(r.Source + " " + r.Section)
}

func lastSaid(s *academy.Session) string {
	for i := len(s.Lines) - 1; i >= 0; i-- {
		if x := s.Lines[i]; x.Who == "instructor" {
			return x.Text
		}
	}
	return ""
}

func lastCited(s *academy.Session) string {
	for i := len(s.Lines) - 1; i >= 0; i-- {
		if x := s.Lines[i]; x.Who == "instructor" && len(x.Cite) > 0 && policy.ByID(x.Cite[0]) != nil {
			return x.Cite[0]
		}
	}
	return ""
}

// number is the option that was named: "two", "number 2", "the second one".
// Without one it is -1.
func number(said string) int {
	w := strings.Fields(said)
	if len(w) > 4 {
		return -1
	}
	for i, ns := range [][]string{{"1", "one", "first", "a"}, {"2", "two", "second", "b"}, {"3", "three", "third", "c"}, {"4", "four", "fourth", "d"}} {
		for _, x := range w {
			if slices.Contains(ns, x) && (x != "a" || len(w) == 1) {
				return i
			}
		}
	}
	return -1
}

// chartIn finds the chart that is named in a sentence.
func chartIn(cs *facility.Charts, said string) string {
	for _, c := range cs.All() {
		name := strings.ToLower(strings.TrimRight(strings.Split(c.ID, "-")[0], "0123456789LRC"))
		if len(name) > 2 && strings.Contains(said, " "+name+" ") && c.Kind != "approach" {
			return c.ID
		}
	}
	if strings.Contains(said, " airport diagram ") || strings.Contains(said, " diagram ") {
		return "AD"
	}
	if strings.Contains(said, " hot spot") {
		return "HOTSPOT"
	}
	kind := ""
	if strings.Contains(said, " ils ") {
		kind = "ILS"
	} else if strings.Contains(said, " rnav ") || strings.Contains(said, " gps ") {
		kind = "RNAV"
	}
	if kind != "" {
		if rwy := runwayIn(said); rwy != "" && cs.Get(kind+rwy) != nil {
			return kind + rwy
		}
	}
	return ""
}

// runwayIn is a runway as it is spoken: "two three left".
func runwayIn(said string) string {
	digit := map[string]string{"zero": "0", "one": "1", "two": "2", "three": "3", "tree": "3", "four": "4", "five": "5", "fife": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9", "niner": "9", "left": "L", "right": "R", "center": "C"}
	out := ""
	for _, w := range strings.Fields(said) {
		if d, ok := digit[w]; ok {
			out += d
			if strings.ContainsAny(d, "LRC") {
				return out
			}
		} else if len(w) <= 3 && w[0] >= '0' && w[0] <= '9' {
			out += strings.ToUpper(w)
		} else if out != "" {
			break
		}
	}
	return out
}

func placeIn(f *facility.Facility, said string) map[string]string {
	if strings.Contains(said, " runway ") {
		if r := runwayIn(said[strings.Index(said, " runway ")+7:]); r != "" {
			if rw, _ := f.Runway(r); rw != nil {
				return map[string]string{"runway": r, "label": "Runway " + r}
			}
		}
	}
	if i := strings.Index(said, " taxiway "); i >= 0 {
		w := strings.Fields(said[i+8:])
		if len(w) > 0 {
			t := strings.ToUpper(w[0])
			if len(t) > 2 {
				t = t[:1] // alpha, bravo
			}
			if len(w) > 1 {
				if n := number(" " + w[1] + " "); n >= 0 && slices.Contains(f.Taxiways(), t+strconv.Itoa(n+1)) {
					t += strconv.Itoa(n + 1)
				}
			}
			if slices.Contains(f.Taxiways(), t) {
				return map[string]string{"taxiway": t, "label": "Taxiway " + t}
			}
		}
	}
	return nil
}

// flightIn finds the flight that is named in a sentence.
func (l *Lesson) flightIn(said string) string {
	s := l.g.Shift
	if s == nil {
		return ""
	}
	for _, f := range s.Flights() {
		name := spoken(f.Said())
		if strings.Contains(said, strings.TrimRight(name, " ")+" ") || strings.Contains(said, " "+strings.ToLower(f.Callsign)+" ") {
			return f.Callsign
		}
		// The number alone is enough if nobody else has it.
		digits := strings.TrimLeft(f.Callsign, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
		if len(digits) >= 3 && strings.Contains(said, " "+digits+" ") {
			return f.Callsign
		}
	}
	return ""
}

// about says what can be read of a flight, and where to look; not what is
// wrong with its plan.
func (l *Lesson) about(cs string) (string, []string) {
	s := l.g.Shift
	if in := s.Advise(s.Player); in != nil && in.Callsign == cs {
		text, rules := l.reason(in, false)
		if in.Kind == engine.DoAmend {
			text = fmt.Sprintf("Compare the %s of %s with the rest of its plan, and with the chart.", fieldNames[in.To], in.Callsign)
		}
		return text, rules
	}
	f := s.Flight(cs)
	if f == nil {
		return "", nil
	}
	p := s.Plan(f)
	t := fmt.Sprintf("%s is a %s to %s", f.Said(), p.Type, p.To)
	if f.Departure && p.SID != "" {
		t += ", filed over the " + p.SID + " departure"
	}
	if fpl.Element(p.SID) == "procedure" && w(l).charts().Find(p.SID) != nil {
		t += "; its chart is under Charts"
	}
	if f.Request != "" {
		return t + ". It waits for: " + strings.ReplaceAll(string(f.Request), "_", " ") + ".", nil
	}
	return t + ". It needs nothing from you now.", nil
}

func w(l *Lesson) *place { return l.world() }

// standing is what the evidence says so far, for a student who asks. It is
// practice: in an examination nobody is told.
func (l *Lesson) standing() string {
	s := l.g.Shift
	x := academy.The.Exercise(l.Exercise)
	if s == nil || x == nil || l.Mode == academy.Classroom {
		m := academy.The.Module(l.Module)
		return fmt.Sprintf("We're at part %d of %d of this lesson.", l.Step, len(m.Steps))
	}
	j := academy.Judge(x, s.Log.All(), player, l.Spans, false)
	good, bad := 0, []string{}
	for _, i := range j.Items {
		switch i.Status {
		case academy.Passed:
			good++
		case academy.StudentError:
			bad = append(bad, i.Text)
		}
	}
	if len(bad) == 0 {
		return fmt.Sprintf("Nothing has gone wrong so far, and %d things of this exercise are shown already. Keep going.", good)
	}
	return fmt.Sprintf("%d things to talk about afterwards. The last one: %s.", len(bad), bad[len(bad)-1])
}

// Discuss answers a question about an attempt after it is over, from its own
// evidence and the rules. Nothing is made up: what the evidence does not say is
// said to be missing.
func (g *Game) Discuss(attempt, words string) (text string, cite []string, err error) {
	i := slices.IndexFunc(g.Academy.Attempts, func(a academy.Attempt) bool { return a.ID == attempt })
	if i < 0 || g.Academy.Attempts[i].Judged == nil {
		return "", nil, fmt.Errorf("%w: attempt %s", errNone, attempt)
	}
	j, said := g.Academy.Attempts[i].Judged, spoken(words)
	if strings.Contains(said, " practi") || strings.Contains(said, " improve ") || strings.Contains(said, " work on ") || strings.Contains(said, " next ") {
		if len(j.Priorities) == 0 {
			if s := g.Academy.Suggest(); s != nil {
				return "Nothing of this session has to be repeated. Next is \"" + s.Title + "\": " + s.Why + ".", nil, nil
			}
			return "Nothing of this session has to be repeated.", nil, nil
		}
		for n, p := range j.Priorities[:min(3, len(j.Priorities))] {
			text += map[int]string{0: "First ", 1: " Then ", 2: " And "}[n] + strings.ToLower(p.Title[:1]) + p.Title[1:] + ": " + strings.TrimSuffix(p.Why, ".") + "."
		}
		return text, nil, nil
	}
	best, most := -1, 0
	for k, x := range j.Items {
		n := 0
		for _, w := range strings.Fields(said) {
			if len(w) > 3 && !slices.Contains(plainWords, w) && strings.Contains(strings.ToLower(x.Text+" "+x.Callsign+" "+x.Rule), strings.TrimSuffix(w, "s")) {
				n++
			}
		}
		if x.Status == academy.StudentError {
			n *= 2
		}
		if n > most {
			best, most = k, n
		}
	}
	if best < 0 && (strings.Contains(said, " why ") || strings.Contains(said, " fail") || strings.Contains(said, " wrong ") || strings.Contains(said, " better ")) {
		if len(j.Priorities) == 0 {
			return "There is nothing in the evidence that went wrong.", nil, nil
		}
		p := j.Priorities[0]
		best = slices.IndexFunc(j.Items, func(x academy.Item) bool {
			return x.Competency == p.Competency && x.Status == academy.StudentError
		})
		if best < 0 {
			return "The first thing to work on is " + strings.ToLower(p.Title[:1]) + p.Title[1:] + ": " + p.Why + ".", nil, nil
		}
	}
	if best >= 0 {
		x := j.Items[best]
		text = x.Text + "."
		if !x.At.IsZero() {
			text = "At " + x.At.Format("15:04:05") + ": " + text
		}
		if r := policy.ByID(x.Rule); r != nil {
			text, cite = text+" The rule: "+r.Summary, []string{r.ID}
		}
		return text, cite, nil
	}
	if rs := Lookup(said, policy.Virtual, "KRDU", g.now().Add(time.Second)); len(rs) > 0 {
		return "The evidence of this session has nothing about that. The rule is: " + rs[0].Summary, []string{rs[0].ID}, nil
	}
	return "The evidence of this session has nothing about that, and I have no rule on file for it.", nil, nil
}
