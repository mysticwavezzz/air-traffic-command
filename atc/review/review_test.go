package review

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/event"
)

var t0 = time.Date(2025, 12, 1, 12, 0, 0, 0, time.UTC)

// story builds the events of a session. Each entry is seconds, type, actor,
// entity and pairs of data.
func story(rows ...[]string) []event.Event {
	l := event.NewLog()
	secs := map[string]int{"0": 0}
	for i, r := range rows {
		d := map[string]string{}
		for k := 4; k+1 < len(r); k += 2 {
			d[r[k]] = r[k+1]
		}
		at, _ := time.ParseDuration(r[0] + "s")
		secs[r[0]] = i
		l.Append(event.Event{Time: t0.Add(at), Type: r[1], Actor: r[2], Entity: r[3], Data: d})
	}
	return l.All()
}

func finding(at, rule, cs, text string) []string {
	return []string{at, "rule.finding", "me", cs, "rule", rule, "severity", "major", "text", text, "position", "TWR"}
}

func TestOnlyTheOwnWorkCounts(t *testing.T) {
	es := story([]string{"0", "position.opened", "", "TWR", "staff", "me"}, []string{"0", "position.opened", "", "GND", "staff", "AI:GND"},
		[]string{"10", "radio.transmission", "A1", "TWR", "ref", "taxi", "text", "x"}, []string{"30", "clearance.issued", "me", "A1", "id", "K1"},
		[]string{"40", "radio.transmission", "A2", "GND", "ref", "taxi", "text", "x"}, []string{"400", "clearance.issued", "AI:GND", "A2", "id", "K2"},
		[]string{"410", "radio.readback_error", "", "A2", "id", "K2"},
		[]string{"420", "rule.finding", "AI:GND", "A2", "rule", "cross-traffic", "severity", "major", "text", "x"},
		[]string{"430", "radio.transmission", "A3", "TWR", "ref", "taxi", "text", "x"}, []string{"440", "clearance.issued", "me", "A3", "id", "K3"},
		[]string{"500", "clearance.issued", "me", "A3", "id", "K4"})
	r := Assess(es, "me")
	if r.Major != 0 || r.Instructions != 3 || r.Aircraft != 2 || r.Score != 100 || r.Answer != 20*time.Second && r.Answer != 10*time.Second {
		t.Errorf("%+v", r)
	}
	if r.Rated {
		t.Error("three instructions are not enough to rate")
	}
	if len(Find("S", es, "me", nil, 1)) != 0 {
		t.Error("a case about somebody else")
	}
	if Assess(nil, "me").Rated {
		t.Error("nothing was rated")
	}
}

func TestSlowAndUnclear(t *testing.T) {
	rows := [][]string{{"0", "position.opened", "", "TWR", "staff", "me"}}
	for _, k := range []string{"100", "400", "700"} {
		at, _ := time.ParseDuration(k + "s")
		rows = append(rows, []string{k, "radio.transmission", "A" + k, "TWR", "ref", "push", "text", "x"},
			[]string{k, "radio.unclear", "me", "", "text", "x"},
			[]string{strings.TrimSuffix((at + 200*time.Second).String(), "s"), "clearance.issued", "me", "A" + k, "id", "K" + k})
	}
	for i := range rows { // durations such as 5m0
		if d, err := time.ParseDuration(rows[i][0] + "s"); err == nil {
			rows[i][0] = strings.TrimSuffix((d).String(), "s")
		}
	}
	r := Assess(story(rows...), "me")
	i := slices.IndexFunc(r.Parts, func(p Part) bool { return p.Name == "service" })
	if i < 0 || r.Parts[i].Score > 20 || len(r.Parts[i].Evidence) != 3 {
		t.Errorf("%+v", r.Parts)
	}
	if ok, why := ExerciseFor("tower-basic").Grade(r); ok || len(why) == 0 {
		t.Error("that passed")
	}
}

func one(t *testing.T, rows ...[]string) *Case {
	t.Helper()
	cs := Find("S1", story(append([][]string{{"0", "position.opened", "", "TWR", "staff", "me"}}, rows...)...), "me", map[string]string{"TWR": "tower"}, 7)
	if len(cs) != 1 || cs[0].ID != "CASE-0007" || cs[0].Kind != "tower" {
		t.Fatalf("%+v", cs)
	}
	return cs[0]
}

func decide(t *testing.T, c *Case, past int) *Decision {
	t.Helper()
	if err := c.Decide("SUP1", past, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return c.Decision
}

func TestTheCauseIsNotAlwaysTheController(t *testing.T) {
	bad := finding("600", "same-runway-dep", "A1", "A2 is not far enough")
	for name, x := range map[string]struct {
		rows  [][]string
		cause Cause
	}{
		"controller":  {[][]string{{"590", "clearance.issued", "me", "A1", "id", "K1"}, bad}, Controller},
		"pilot":       {[][]string{{"580", "clearance.issued", "me", "A1", "id", "K1"}, {"595", "pilot.deviation", "A1", "A1"}, bad}, Pilot},
		"system":      {[][]string{{"580", "clearance.issued", "me", "A1", "id", "K1"}, {"595", "error", "", ""}, bad}, System},
		"just began":  {[][]string{{"550", "relief.complete", "", "TWR", "on", "me", "off", "AI:TWR"}, bad}, Undetermined},
		"handed over": {[][]string{{"550", "ownership.transferred", "", "A1", "to", "TWR"}, bad}, Undetermined},
		"readback":    {[][]string{{"550", "clearance.issued", "me", "A1", "id", "K1"}, {"560", "radio.readback_error", "", "A1", "id", "K1"}, bad}, Undetermined},
		"dark": {[][]string{{"590", "clearance.issued", "me", "A1", "id", "K1"}, {"580", "surveillance.track", "", "A2", "state", "coasting"},
			finding("600", "radar-separation", "A1", "A2 is too close")}, Unobservable},
		"seen again": {[][]string{{"570", "surveillance.track", "", "A2", "state", "coasting"}, {"580", "surveillance.track", "", "A2", "state", "associated"}, {"590", "clearance.issued", "me", "A1", "id", "K1"},
			finding("600", "radar-separation", "A1", "A2 is too close")}, Controller},
		"unsure":   {[][]string{{"590", "clearance.issued", "me", "A1", "id", "K1", "text", "x", "understood", "y", "confidence", "0.60"}, bad}, Recognition},
		"sure":     {[][]string{{"590", "clearance.issued", "me", "A1", "id", "K1", "text", "x", "understood", "y", "confidence", "0.93"}, bad}, Controller},
		"computer": {[][]string{{"590", "clearance.issued", "ai:APP", "A2", "id", "K1"}, bad}, Computer},
		// Trouble with an aircraft that has nothing to do with it is no excuse.
		"other": {[][]string{{"560", "radio.readback_error", "", "B9", "id", "K1"}, bad}, Controller},
	} {
		c := one(t, x.rows...)
		if d := decide(t, c, 0); d.Cause != x.cause {
			t.Errorf("%s: %s, %v", name, d.Cause, d.Reasons)
		} else if d.Cause != Controller && d.Remedy != NoAction {
			t.Errorf("%s: %s follows", name, d.Remedy)
		} else if d.Cause == Controller && d.Remedy != Coaching {
			t.Errorf("%s: a first case leads to %s", name, d.Remedy)
		}
	}
}

func TestRemediesAreProportionate(t *testing.T) {
	bad := finding("600", "same-runway-dep", "A1", "A2 is not far enough")
	want := []Remedy{Coaching, Refresher, Retrain, Retrain}
	open := []Remedy{Coaching, Refresher, Refresher, Refresher}
	for past := range want {
		if d := decide(t, one(t, bad), past); d.Remedy != want[past] {
			t.Errorf("after %d cases: %s", past, d.Remedy)
		}
		c := one(t, bad)
		if err := c.Submit("I was too quick", []string{"workload"}, t0); err != nil {
			t.Fatal(err)
		}
		if d := decide(t, c, past); d.Remedy != open[past] {
			t.Errorf("after %d cases, with a report: %s", past, d.Remedy)
		}
	}
	if d := decide(t, one(t, bad, finding("900", "same-runway-dep", "A3", "x"), finding("1200", "same-runway-dep", "A4", "x")), 0); d.Remedy != Refresher || d.Lesson != "tower" {
		t.Errorf("%+v", d)
	}
}

func TestSteps(t *testing.T) {
	c := one(t, finding("600", "wake-dep", "A1", "A2 is not far enough"))
	if c.Contest("no", t0) == nil || c.Hear("SUP2", t0) == nil || c.Accept(t0) == nil {
		t.Error("steps can be skipped")
	}
	if c.Submit(" ", nil, t0) == nil || c.Submit("x", []string{"aliens"}, t0) == nil {
		t.Error("an empty report or an unknown factor was accepted")
	}
	if c.Decide("me", 0, t0) == nil {
		t.Error("somebody decided their own case")
	}
	decide(t, c, 2)
	if c.Submit("late", nil, t0) == nil {
		t.Error("a report after the decision")
	}
	if err := c.Contest("They were told in time.", t0); err != nil {
		t.Fatal(err)
	}
	if c.Hear("SUP1", t0) == nil || c.Hear("me", t0) == nil {
		t.Error("the same person heard the appeal")
	}
	c.Evidence.Aircraft = Busy
	if err := c.Hear("SUP2", t0); err != nil {
		t.Fatal(err)
	}
	if c.State != Closed || c.Final().Remedy != Refresher || len(c.History) != 4 {
		t.Errorf("%s %+v", c.State, c.Final())
	}
}

func TestEvidence(t *testing.T) {
	c := one(t, []string{"100", "radio.transmission", "A1", "TWR", "text", "long ago"}, []string{"500", "radio.transmission", "A1", "TWR", "text", "ready"},
		[]string{"510", "radio.transmission", "B9", "TWR", "text", "something else"}, []string{"520", "radio.transmission", "A2", "TWR", "text", "rolling"},
		[]string{"590", "clearance.issued", "me", "A1", "id", "K1"}, finding("600", "same-runway-dep", "A1", "A2 is not far enough"))
	if tr := strings.Join(c.Evidence.Transcript, "\n"); strings.Contains(tr, "long ago") || strings.Contains(tr, "something else") || !strings.Contains(tr, "A1: ready") || !strings.Contains(tr, "A2: rolling") {
		t.Errorf("%s", tr)
	}
	if c.Evidence.Positions["TWR"] != "me" {
		t.Errorf("%v", c.Evidence.Positions)
	}
}
