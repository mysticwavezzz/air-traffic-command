package academy

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/review"
)

// Status is what a piece of evidence says.
type Status string

const (
	Passed        Status = "passed"
	Missing       Status = "not shown"            // it could have been done and was not
	StudentError  Status = "student error"        //
	Assisted      Status = "assisted"             // done with help, so it does not count as independent
	Uncertain     Status = "recognizer uncertain" // the speech recognizer may be to blame; nobody is held to it
	Unsupported   Status = "unsupported rule"     // it was seen, but the rule does not apply here or was not read
	NotObservable Status = "not observable"       // the simulation cannot see it
	OthersError   Status = "pilot or AI error"
	NeedsReview   Status = "needs review"
)

// Item is one piece of evidence. Events are numbers in the log of the session.
type Item struct {
	Competency string    `json:"competency"`
	Status     Status    `json:"status"`
	Text       string    `json:"text"`
	Rule       string    `json:"rule,omitempty"`
	Cite       string    `json:"cite,omitempty"` // where the rule stands
	Severity   string    `json:"severity,omitempty"`
	At         time.Time `json:"at,omitzero"`
	Callsign   string    `json:"callsign,omitempty"`
	Events     []uint64  `json:"events,omitempty"`
}

// Span is when an instructor helped or had the controls.
type Span struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	What string    `json:"what"` // help or demonstration
}

func (s Span) has(t time.Time) bool { return !t.Before(s.From) && !t.After(s.To) }

// Judged is what came of an attempt.
type Judged struct {
	Outcome    string        `json:"outcome"` // satisfactory, unsatisfactory or incomplete
	Critical   bool          `json:"critical,omitempty"`
	Score      int           `json:"score"`
	Items      []Item        `json:"items"`
	Deficient  []string      `json:"deficient,omitempty"` // in words, what has to be better
	Priorities []Priority    `json:"priorities,omitempty"`
	Report     review.Report `json:"report"`
}

// Priority is what to work on next.
type Priority struct {
	Competency string `json:"competency"`
	Title      string `json:"title"`
	Why        string `json:"why"`
	Module     string `json:"module"`
	Count      int    `json:"count"`
}

// Outcomes.
const (
	Satisfactory   = "satisfactory"
	Unsatisfactory = "unsatisfactory"
	Incomplete     = "incomplete"
)

func cite(rule string) string {
	r := policy.ByID(rule)
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.Source + " " + r.Section)
}

// Judge goes through the log of a session. It is the same for the same log:
// no language model has a part in it. A student is not held to what they
// could not see, to what was misheard, or to rules that do not apply; what an
// instructor did or helped with is told apart.
func Judge(x *Exercise, events []event.Event, who string, spans []Span, over bool) Judged {
	j := Judged{Report: review.Assess(events, who)}
	j.Score = j.Report.Score
	helped := func(t time.Time) string {
		for _, s := range spans {
			if s.has(t) {
				return s.What
			}
		}
		return ""
	}
	errs := map[string]int{}
	note := func(i Item) {
		i.Cite = cite(i.Rule)
		j.Items = append(j.Items, i)
	}
	caught := map[string]bool{} // clearances whose wrong readback was put right
	for _, e := range events {
		switch e.Type {
		case "rule.finding":
			if e.Actor != who {
				continue
			}
			c := The.ForRule(e.Data["rule"])
			i := Item{Status: StudentError, Text: e.Data["text"], Rule: e.Data["rule"], Severity: e.Data["severity"], At: e.Time, Callsign: e.Entity, Events: append([]uint64{e.Seq}, e.Causes...)}
			if c != nil {
				i.Competency = c.ID
			}
			switch {
			case helped(e.Time) == "demonstration":
				continue // it was not theirs
			case e.Data["ungraded"] != "":
				i.Status, i.Text = Unsupported, i.Text+" ("+e.Data["ungraded"]+")"
			case i.Severity == policy.Info.String():
				i.Status = NeedsReview
			case helped(e.Time) != "":
				i.Status = Assisted
			default:
				if i.Severity == policy.Major.String() {
					j.Critical = true
				}
				if i.Severity != policy.Advisory.String() {
					errs[i.Competency]++
				}
			}
			note(i)
		case "radio.readback_error":
			note(Item{Competency: "radio-readback", Status: OthersError, Text: "a crew read back wrongly: " + e.Data["what"], Rule: "readback", At: e.Time, Callsign: e.Entity, Events: []uint64{e.Seq}})
		case "clearance.issued":
			if e.Actor == who && strings.Contains(strings.ToLower(e.Data["text"]), "negative") {
				caught[e.Entity] = true
			}
		case "radio.unclear":
			h, err := strconv.ParseFloat(e.Data["heard"], 64)
			if e.Actor == who && err == nil && h > 0 && h < 0.6 {
				note(Item{Competency: "radio-phrase", Status: Uncertain, Text: "not made out: " + e.Data["text"], At: e.Time, Events: []uint64{e.Seq}})
			}
		case "radio.unheard":
			if e.Actor == who {
				note(Item{Competency: "radio-phrase", Status: Uncertain, Text: "nothing was heard: " + e.Data["reason"], At: e.Time, Events: []uint64{e.Seq}})
			}
		}
	}
	for _, w := range x.Shows {
		i := Item{Competency: w.Competency, Text: w.What}
		alone, withHelp := 0, 0
		for _, e := range events {
			if e.Type != w.Event || !w.Any && e.Actor != who || !matches(e, w.Data) {
				continue
			}
			switch helped(e.Time) {
			case "demonstration":
				continue
			case "":
				alone++
			default:
				withHelp++
			}
			if len(i.Events) < 12 {
				i.Events = append(i.Events, e.Seq)
			}
			i.At = e.Time
		}
		switch {
		case alone >= w.Least:
			i.Status, i.Text = Passed, fmt.Sprintf("%s: %d times", w.What, alone)
		case alone+withHelp >= w.Least:
			i.Status, i.Text = Assisted, fmt.Sprintf("%s: %s, %d of them with help", w.What, times(alone+withHelp), withHelp)
		default:
			i.Status, i.Text = Missing, fmt.Sprintf("%s: %s, %d needed", w.What, times(alone+withHelp), w.Least)
		}
		note(i)
	}
	missing := map[string]bool{}
	for _, i := range j.Items {
		if i.Status == Missing {
			j.Deficient = append(j.Deficient, i.Text)
			missing[i.Competency] = true
		}
	}
	for _, c := range The.Competencies {
		if n := errs[c.ID]; n > x.Allow {
			j.Deficient = append(j.Deficient, fmt.Sprintf("%s: %d mistakes, and %d are allowed", c.Title, n, x.Allow))
		}
	}
	if n := errs[""]; n > x.Allow {
		j.Deficient = append(j.Deficient, fmt.Sprintf("other rules: %d mistakes, and %d are allowed", n, x.Allow))
	}
	if j.Critical {
		j.Deficient = append([]string{"a critical safety error, which cannot be made up for"}, j.Deficient...)
	}
	if j.Report.Aircraft < x.Aircraft {
		j.Deficient = append(j.Deficient, fmt.Sprintf("%d aircraft were worked, and %d are needed", j.Report.Aircraft, x.Aircraft))
	}
	if j.Report.Rated && j.Score < x.Score {
		j.Deficient = append(j.Deficient, fmt.Sprintf("%d points of 100 for the session, and %d are needed", j.Score, x.Score))
	}
	switch {
	case !over && (len(j.Deficient) > 0 || !j.Report.Rated):
		j.Outcome = Incomplete
	case len(j.Deficient) > 0:
		j.Outcome = Unsatisfactory
	default:
		j.Outcome = Satisfactory
	}
	j.Priorities = priorities(j.Items, errs, missing)
	return j
}

func matches(e event.Event, data map[string]string) bool {
	for k, v := range data {
		got := e.Data[k]
		if k == "entity" {
			got = e.Entity
		}
		if v == "" && got != "" || strings.HasPrefix(v, "!") && strings.Contains(got, v[1:]) || v != "" && v[0] != '!' && !strings.Contains(strings.ToLower(got), strings.ToLower(v)) {
			return false
		}
	}
	return true
}

// priorities are the two or three things that would help most.
func priorities(items []Item, errs map[string]int, missing map[string]bool) []Priority {
	var ps []Priority
	weight := map[string]int{}
	for _, i := range items {
		switch {
		case i.Competency == "":
		case i.Status == StudentError && i.Severity == policy.Major.String():
			weight[i.Competency] += 10
		case i.Status == StudentError:
			weight[i.Competency] += 2
		case i.Status == Missing:
			weight[i.Competency] += 3
		case i.Status == Assisted:
			weight[i.Competency]++
		}
	}
	for _, c := range The.Competencies {
		if weight[c.ID] == 0 {
			continue
		}
		why := ""
		for _, i := range items {
			if i.Competency == c.ID && (i.Status == StudentError || i.Status == Missing || i.Status == Assisted) {
				why = i.Text
				break
			}
		}
		ps = append(ps, Priority{Competency: c.ID, Title: c.Title, Why: why, Module: c.Remedy, Count: max(errs[c.ID], 1)})
	}
	slices.SortStableFunc(ps, func(a, b Priority) int { return weight[b.Competency] - weight[a.Competency] })
	return ps[:min(3, len(ps))]
}

func times(n int) string {
	switch n {
	case 0:
		return "not once"
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return fmt.Sprintf("%d times", n)
}
