package coord

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

var now = time.Unix(1e9, 0)

func board() *Board {
	return New([]Position{{ID: "TEST_GND", Kind: "ground", Staff: "g"}, {ID: "TEST_TWR", Kind: "tower", Staff: "t"},
		{ID: "TEST_APP", Kind: "approach", Staff: "a"}, {ID: "TEST_CTR", Kind: "center", Staff: "c"}}, nil)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestFixtureTwoStageHandoff(t *testing.T) {
	b := board()
	must(t, b.Assume("SIM101", "TEST_APP"))
	_, err := b.Offer("a", "SIM101", "TEST_CTR", now)
	must(t, err)
	if b.Owners["SIM101"] != "TEST_APP" || b.MayIssue("a", "SIM101") != nil || b.MayIssue("c", "SIM101") == nil {
		t.Fatal("an offer moved the aircraft")
	}
	if err := b.Transfer("a", "SIM101"); !errors.Is(err, ErrState) {
		t.Fatalf("transferred before it was accepted: %v", err)
	}
	if err := b.Accept("g", "SIM101"); !errors.Is(err, ErrNotOwner) {
		t.Fatalf("the wrong position accepted: %v", err)
	}
	must(t, b.Accept("c", "SIM101"))
	if b.MayIssue("a", "SIM101") != nil || b.MayIssue("c", "SIM101") == nil {
		t.Fatal("accepting moved communications")
	}
	must(t, b.Transfer("a", "SIM101"))
	if b.Owners["SIM101"] != "TEST_CTR" || b.MayIssue("a", "SIM101") == nil || b.MayIssue("c", "SIM101") != nil {
		t.Fatal("the transfer is not complete")
	}
}

func TestHandoffsThatFail(t *testing.T) {
	b := board()
	must(t, b.Assume("SIM101", "TEST_APP"))
	if err := b.Assume("SIM101", "TEST_CTR"); err == nil {
		t.Error("two owners")
	}
	_, err := b.Offer("a", "SIM101", "TEST_CTR", now)
	must(t, err)
	if _, err := b.Offer("a", "SIM101", "TEST_TWR", now); !errors.Is(err, ErrPending) {
		t.Errorf("two handoffs at once: %v", err)
	}
	must(t, b.Reject("c", "SIM101", "volume"))
	if b.Owners["SIM101"] != "TEST_APP" {
		t.Error("a rejected handoff moved the aircraft")
	}
	_, err = b.Offer("a", "SIM101", "TEST_CTR", now)
	must(t, err)
	b.ExpireAfter(time.Minute, now.Add(2*time.Minute))
	if b.Pending("SIM101") != nil || b.MayIssue("a", "SIM101") != nil {
		t.Error("an unanswered handoff did not come back")
	}
}

func TestReconfigureIsAtomic(t *testing.T) {
	b := board()
	must(t, b.Assume("SIM101", "TEST_GND"))
	must(t, b.Reconfigure([]Change{{Position: "TEST_GND", Into: "TEST_TWR"}}))
	if b.Staff("TEST_GND") != "t" || b.MayIssue("t", "SIM101") != nil || b.MayIssue("g", "SIM101") == nil {
		t.Fatal("combining did not move the work")
	}
	before := map[string]Position{}
	for k, v := range b.Positions {
		before[k] = *v
	}
	for _, bad := range [][]Change{
		{{Position: "TEST_GND", Staff: "x"}, {Position: "TEST_TWR", Into: "NOWHERE"}},
		{{Position: "TEST_GND", Staff: "x"}, {Position: "TEST_TWR"}},
		{{Position: "TEST_TWR", Into: "TEST_APP"}, {Position: "TEST_APP", Into: "TEST_GND"}}, // a circle
	} {
		if b.Reconfigure(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
		after := map[string]Position{}
		for k, v := range b.Positions {
			after[k] = *v
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("%+v was applied in part", bad)
		}
	}
	must(t, b.Reconfigure([]Change{{Position: "TEST_GND", Staff: "g2"}}))
	if b.MayIssue("g2", "SIM101") != nil || b.MayIssue("t", "SIM101") == nil {
		t.Error("splitting did not move the work")
	}
}

func TestPhone(t *testing.T) {
	b := board()
	c, err := b.Ring("TEST_TWR", "TEST_APP", TopicRelease, "SIM101", "request release SIM101", now)
	must(t, err)
	if b.Answer(c.ID, "t", now) == nil || b.Answer(c.ID, "g", now) == nil {
		t.Fatal("somebody else answered")
	}
	must(t, b.Answer(c.ID, "a", now))
	must(t, b.Hold(c.ID, "a", true, now))
	if b.Say(c.ID, "a", "hello?", now) == nil {
		t.Error("talked on hold")
	}
	must(t, b.Hold(c.ID, "a", false, now))
	must(t, b.Say(c.ID, "t", "any time", now))
	if b.Resolve(c.ID, "t", "approved", "", now) == nil {
		t.Error("the caller approved its own request")
	}
	must(t, b.Resolve(c.ID, "a", "approved", "released", now))
	if len(c.Lines) != 3 || c.Outcome != "approved" || c.State != Ended {
		t.Errorf("%+v", c)
	}
	d, _ := b.Ring("TEST_CTR", "TEST_APP", TopicInfo, "", "", now)
	b.ExpireCalls(now.Add(time.Minute))
	if d.State != Missed {
		t.Error("rings forever")
	}
}

func TestReliefNeedsTheWholeBriefing(t *testing.T) {
	b := board()
	r, err := b.StartRelief("TEST_TWR", "t2", []BriefItem{{Topic: "weather"}, {Topic: "traffic"}}, now)
	must(t, err)
	must(t, b.AckRelief(r.ID, 0))
	if b.FinishRelief(r.ID, now) == nil || b.Staff("TEST_TWR") != "t" {
		t.Fatal("took the position without the briefing")
	}
	must(t, b.AckRelief(r.ID, 1))
	must(t, b.FinishRelief(r.ID, now))
	if b.Staff("TEST_TWR") != "t2" {
		t.Error("relief did not happen")
	}
}

// TestKeyHeldKeepsCall checks that a call counts as heard from the last word
// or the last time the key was held down on it, and that only somebody on the
// call can hold it.
func TestKeyHeldKeepsCall(t *testing.T) {
	b := board()
	c, err := b.Ring("TEST_TWR", "TEST_APP", TopicRelease, "SIM101", "", now)
	must(t, err)
	must(t, b.Answer(c.ID, "a", now))
	if !c.LastHeard().Equal(now) {
		t.Fatalf("answered at %v, heard at %v", now, c.LastHeard())
	}
	later := now.Add(4 * time.Second)
	must(t, b.Keep(c.ID, "a", later))
	if !c.LastHeard().Equal(later) {
		t.Errorf("held down at %v, heard at %v", later, c.LastHeard())
	}
	if b.Keep(c.ID, "g", later) == nil {
		t.Error("somebody not on the call held it")
	}
	said := later.Add(time.Second)
	must(t, b.Say(c.ID, "t", "request release", said))
	if !c.LastHeard().Equal(said) {
		t.Errorf("said at %v, heard at %v", said, c.LastHeard())
	}
	must(t, b.Resolve(c.ID, "a", "approved", "", said))
	if b.Keep(c.ID, "t", said) == nil {
		t.Error("kept a call that had ended")
	}
}
