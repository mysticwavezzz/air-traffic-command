package pilot

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/order"
)

var now = time.Unix(1e9, 0)

func ok(order.Order) string { return "" }

func TestCrewsDiffer(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	a, b := NewTraits(r), NewTraits(r)
	if a == b {
		t.Error("identical crews")
	}
	slow, quick := Crew{Traits: Traits{Pace: 4}}, Crew{Traits: Traits{Pace: 1}}
	if slow.Delay(0.5, r) <= quick.Delay(0.5, r) {
		t.Error("pace has no effect")
	}
}

func TestRequestsFollowTheSituation(t *testing.T) {
	c := Crew{Callsign: "SIM101", Traits: Traits{Experience: 1, Chatty: 1}}
	v := View{Now: now, Phase: "at_stand", Position: "delivery", Parking: "gate 4"}
	if c.Think(v, false) != nil {
		t.Error("called before it was ready")
	}
	v.Ready = true
	if q := c.Think(v, false); q == nil || q.Need != NeedClearance {
		t.Fatalf("%+v", q)
	}
	// It does not repeat itself every second.
	for i := range 60 {
		v.Now = now.Add(time.Duration(i+1) * time.Second)
		if q := c.Think(v, false); q != nil {
			t.Fatalf("called again after %d s: %+v", i+1, q)
		}
	}
	v.Now = now.Add(5 * time.Minute)
	if c.Think(v, false) == nil {
		t.Error("gave up")
	}
	c.Hear([]order.Order{{Kind: order.StandBy}}, v, ok, 0, rand.New(rand.NewPCG(1, 1)))
	v.Now = v.Now.Add(30 * time.Second)
	if c.Think(v, false) != nil {
		t.Error("ignored a stand by")
	}
	// Once lined up in the queue there is nothing to ask for.
	c.Cleared = true
	v.Phase, v.Position = "taxiing", "ground"
	if c.Think(v, false) != nil {
		t.Error("called for no reason")
	}
}

func TestUnableAndMisheard(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	c := Crew{Callsign: "SIM101", Traits: Traits{Experience: 1}}
	a := c.Hear([]order.Order{{Kind: order.Exit, At: "U3"}}, View{Now: now}, func(order.Order) string { return "past it" }, 0, r)
	if a.Unable == "" || len(a.Orders) != 0 || !strings.HasPrefix(a.Text, "unable") {
		t.Errorf("%+v", a)
	}
	// A crew can miss an instruction to hold short, but never hears a
	// runway clearance that was not given.
	c.Traits.Experience = 0
	missed := 0
	for range 3000 {
		in := []order.Order{{Kind: order.Taxi, Runway: "16", Via: []string{"A"}, HoldShort: []string{"20"}}}
		a := c.Hear(in, View{Now: now, Workload: 1}, ok, 3, r)
		if a.Wrong != "" {
			missed++
		}
		for _, o := range a.Orders {
			if o.Kind != order.Taxi || o.Runway != "16" || len(o.Cross) > 0 {
				t.Fatalf("invented an instruction: %+v", o)
			}
		}
		if len(in[0].HoldShort) != 1 {
			t.Fatal("changed what the controller said")
		}
	}
	if missed == 0 || missed > 1500 {
		t.Errorf("%d of 3000 misheard", missed)
	}
}

// Crews answer after different times, and each has its habit.
func TestReply(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var all []float64
	for range 400 {
		c := Crew{Traits: NewTraits(r)}
		for range 5 {
			all = append(all, c.Reply(0.2, r).Seconds())
		}
	}
	slices.Sort(all)
	at := func(p float64) float64 { return all[int(p*float64(len(all)-1))] }
	t.Logf("5%% %.1f s, 25%% %.1f, half %.1f, 75%% %.1f, 95%% %.1f, longest %.1f", at(.05), at(.25), at(.5), at(.75), at(.95), at(1))
	if at(.05) > 0.7 || at(.5) > 1.6 || at(.95) < 1.8 || at(1) > 4 {
		t.Error("that is not how crews answer")
	}
	slow, quick := Crew{Traits: Traits{Pace: 4}}, Crew{Traits: Traits{Pace: 1.2}}
	for range 100 {
		if slow.Reply(0, r) <= quick.Reply(0, r) {
			t.Fatal("a slow crew is as quick as a quick one")
		}
	}
}
