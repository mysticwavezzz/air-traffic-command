package game

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// holder is somebody of the virtual career who holds everything up to approach.
func holder(t *testing.T, mode policy.Mode) *Game {
	g, _ := before(t, mode)
	for _, q := range []string{"v-ground", "v-tower", "v-approach", "p-delivery", "p-ground", "p-tower", "p-approach"} {
		g.Profile.Held[q] = g.World.Now
	}
	return g
}

// The network's pilots are of all sorts, a few only write, and none of them
// flies in the professional career.
func TestStrangers(t *testing.T) {
	g := holder(t, policy.Virtual)
	s, err := g.Begin(ShiftOptions{Positions: []string{"RIC_TWR"}, TopDown: true, Length: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Strangers {
		t.Fatal("no pilots of the network")
	}
	n, typed, spoke := 0, 0, 0
	for range 5 {
		s.Run(15 * time.Minute)
	}
	for _, x := range s.Radio {
		if x.Speaker == radio.Controller {
			continue
		}
		n++
		if x.Typed != s.Types(x.From) {
			t.Errorf("%s typed %v", x.From, x.Typed)
		}
		if x.Typed {
			typed++
			if x.End.After(x.Start) {
				t.Errorf("a text took up the frequency: %+v", x)
			}
		} else {
			spoke++
		}
	}
	t.Logf("%d calls, %d of them written", n, typed)
	if spoke == 0 || typed > n/4 {
		t.Errorf("%d of %d calls were written", typed, n)
	}
	p := holder(t, policy.Professional)
	if s, err := p.Begin(ShiftOptions{Positions: []string{"RIC_TWR"}}); err != nil || s.Strangers || len(s.Online) != 0 || s.Types("N1") {
		t.Errorf("the professional career has the network's people: %v", err)
	}
}

// An event brings more people, and a solo endorsement does not count at it.
func TestEvent(t *testing.T) {
	g := holder(t, policy.Virtual)
	radar := g.Env.Facility.PositionOf("approach").ID
	at := g.World.Now
	for g.World.FlyIn(at) == "" {
		at = at.Add(24 * time.Hour)
	}
	if at.Add(-8*time.Hour).Weekday() != time.Saturday {
		t.Errorf("an event on a %s", at.Weekday())
	}
	online := func(at time.Time) (n time.Duration) {
		for seed := range uint64(40) {
			for _, l := range g.online(&Setup{Mode: policy.Virtual, Kind: Work, Seed: seed, Start: at, Length: time.Hour}, ShiftOptions{Positions: []string{radar}, TopDown: true}) {
				n += l.To.Sub(l.From)
			}
		}
		return n
	}
	if e, o := online(at), online(at.Add(7*24*time.Hour)); e <= o {
		t.Errorf("%s of people online at the event and %s a week later", e, o)
	}
	delete(g.Profile.Held, "v-approach")
	g.World.Advance(at)
	g.Profile.Academy = true
	g.Profile.Solo = map[string]time.Time{"approach": g.World.Now.Add(10 * 24 * time.Hour)}
	if _, err := g.Begin(ShiftOptions{Positions: []string{radar}}); !errors.Is(err, career.ErrLocked) || !strings.Contains(err.Error(), "event") {
		t.Errorf("a solo endorsement at an event: %v", err)
	}
	g.World.Advance(at.Add(2 * 24 * time.Hour))
	if _, err := g.Begin(ShiftOptions{Positions: []string{radar}}); err != nil {
		t.Errorf("two days later: %v", err)
	}
}

// The training department writes about what is next, once.
func TestAcademyMail(t *testing.T) {
	g, _ := start(t, policy.Virtual)
	if err := g.Book("obs-welcome", academy.Classroom, 0); err != nil {
		t.Fatal(err)
	}
	g.mail()
	g.mail()
	n := 0
	for _, m := range g.Profile.Inbox {
		if m.From == "Morgan Ellery" && strings.Contains(m.Text, "whenever you are") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d messages about the appointment", n)
	}
	if slices.ContainsFunc(g.Profile.Inbox, func(m career.Message) bool { return strings.Contains(m.Text, "the course at the academy") }) {
		t.Error("the old ladder still writes")
	}
}
