package career

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/policy"
)

var now = time.Date(2025, 12, 1, 12, 0, 0, 0, time.UTC)

func TestLessonsAreComplete(t *testing.T) {
	ids := map[string]bool{}
	for _, l := range Lessons() {
		ids[l.ID] = true
		if l.Title == "" || len(l.Body) < 3 || len(l.Quiz) < 4 || len(l.Rules) == 0 {
			t.Errorf("%s is thin", l.ID)
		}
		for _, r := range l.Rules {
			if policy.ByID(r) == nil {
				t.Errorf("%s refers to rule %q, which does not exist", l.ID, r)
			}
		}
		first := map[int]int{}
		for _, q := range l.Quiz {
			first[q.Answer]++
			if q.Answer < 0 || q.Answer >= len(q.Options) || len(q.Options) < 2 || q.Why == "" {
				t.Errorf("%s: %q is malformed", l.ID, q.Text)
			}
			if q.Rule != "" && !slices.Contains(l.Rules, q.Rule) {
				t.Errorf("%s: %q cites %s, which the lesson does not list", l.ID, q.Text, q.Rule)
			}
		}
		if len(first) == 1 {
			t.Errorf("%s: the answer is always the same", l.ID)
		}
	}
	for _, m := range []policy.Mode{policy.Virtual, policy.Professional} {
		a, _ := policy.For(m)
		for _, q := range a.Ladder() {
			for _, l := range q.Lessons {
				if !ids[l] {
					t.Errorf("%s needs lesson %s, which does not exist", q.ID, l)
				}
			}
		}
	}
}

func right(l *Lesson) []int {
	var a []int
	for _, q := range l.Quiz {
		a = append(a, q.Answer)
	}
	return a
}

func study(t *testing.T, p *Profile, ids ...string) {
	for _, id := range ids {
		if a, err := p.Answer(id, right(FindLesson(id)), now); err != nil || !a.Passed {
			t.Fatalf("%s: %+v %v", id, a, err)
		}
	}
}

func TestLadder(t *testing.T) {
	p, err := New("P", "Pat", policy.Professional, now)
	if err != nil {
		t.Fatal(err)
	}
	if p.May("delivery", now).OK {
		t.Error("delivery is open without a lesson")
	}
	if a, _ := p.Answer("clearance", make([]int, 4), now); a.Passed {
		t.Error("wrong answers pass")
	}
	if err := p.Checked("p-delivery", Check{ID: "delivery-basic", Passed: true}); err == nil {
		t.Error("a check without the lessons counted")
	}
	study(t, p, "orientation", "radio", "clearance")
	if a := p.May("delivery", now); !a.OK || !a.Training {
		t.Errorf("a trainee may not train: %+v", a)
	}
	if err := p.Checked("p-delivery", Check{ID: "delivery-basic", At: now, Passed: false, Notes: []string{"slow"}}); err != nil {
		t.Fatal(err)
	}
	if len(p.Held) != 0 {
		t.Error("a failed check gave a qualification")
	}
	if err := p.Checked("p-delivery", Check{ID: "delivery-basic", At: now, Passed: true}); err != nil {
		t.Fatal(err)
	}
	if a := p.May("delivery", now); !a.OK || a.Training {
		t.Errorf("%+v", a)
	}
	study(t, p, "ground", "coordination")
	if s := p.Next(); s.ID != "p-ground" || s.Ready || !strings.Contains(s.Missing[0], "hours") {
		t.Errorf("%+v", s)
	}
	p.Log(Shift{Kinds: []string{"delivery"}, From: now, To: now.Add(time.Hour), Worked: time.Hour, Practice: true})
	if p.Next().Ready {
		t.Error("practice counts as time on position")
	}
	p.Log(Shift{Kinds: []string{"delivery"}, From: now, To: now.Add(time.Hour), Worked: time.Hour})
	if !p.Next().Ready {
		t.Errorf("%+v", p.Next())
	}
	if a := p.May("delivery", now.AddDate(0, 3, 0)); !a.OK || !a.NotCurrent {
		t.Errorf("after three months: %+v", a)
	}
	if a := p.May("approach", now); a.OK || !strings.Contains(a.Why, "sandbox") {
		t.Errorf("%+v", a)
	}

	// The same person in the other mode needs other things.
	v, _ := New("V", "Pat", policy.Virtual, now)
	study(t, v, "orientation", "radio", "clearance", "ground")
	if s := v.Next(); s.ID != "v-ground" || !s.Ready {
		t.Errorf("%+v", s)
	}
	s, _ := New("S", "Pat", policy.Sandbox, now)
	if !s.May("approach", now).OK {
		t.Error("the sandbox is not open")
	}
}

func TestTraining(t *testing.T) {
	p, _ := New("P", "Pat", policy.Virtual, now)
	study(t, p, "orientation", "radio", "clearance", "ground")
	if err := p.Checked("v-ground", Check{ID: "ground-basic", At: now, Passed: true}); err != nil {
		t.Fatal(err)
	}
	p.Require(Training{Case: "C1", Kind: "ground", Lessons: []string{"ground"}, Check: "ground-basic", Set: now, Suspends: true})
	if p.May("ground", now).OK {
		t.Error("suspended, but may work")
	}
	study(t, p, "ground")
	if p.May("ground", now).OK {
		t.Error("the check is still to do")
	}
	p.Retrained(Check{ID: "ground-basic", At: now, Passed: true})
	if !p.May("ground", now).OK || p.Training[0].Done.IsZero() {
		t.Error("done, but still suspended")
	}
	p.Require(Training{Case: "C2", Kind: "ground", Lessons: []string{"radio"}, Set: now, Suspends: true})
	p.Waive("C2", now)
	if _, ok := p.passed("radio"); !ok || !p.May("ground", now).OK {
		t.Error("a waived training leaves traces")
	}
}

func TestInboxBookmarksOffers(t *testing.T) {
	p, _ := New("P", "Pat", policy.Sandbox, now)
	p.Tell(now, "somebody", "hello", "")
	p.Tell(now, "somebody", "again", "")
	p.MarkRead(1)
	if p.Unread() != 1 {
		t.Error(p.Unread())
	}
	if p.Bookmark("nothing", true) == nil || p.Bookmark("luaw", true) != nil || p.Bookmark("luaw", true) != nil || len(p.Bookmarks) != 1 {
		t.Errorf("%v", p.Bookmarks)
	}
	os := p.Suggest(Outlook{Now: now, Flights: func(from, to time.Time) int { return 10 }, Empty: func(string, time.Time) bool { return false }}, 1)
	if len(os) == 0 || !os[0].From.After(now) {
		t.Errorf("%+v", os)
	}
	b, _ := json.Marshal(p)
	var q Profile
	if err := json.Unmarshal(b, &q); err != nil || q.Validate() != nil {
		t.Error(err)
	}
	q.Mode, q.Held = policy.Virtual, map[string]time.Time{"p-tower": now}
	if q.Validate() == nil {
		t.Error("a qualification of another mode was accepted")
	}
}
