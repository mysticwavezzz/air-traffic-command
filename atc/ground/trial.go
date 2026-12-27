package ground

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/mmp/vice/atc/facility"
)

// Trial tries out an airport that nobody has looked at yet: one aircraft at a
// time goes from a stand to a runway, and one that landed comes in to it. It
// moves the way it does in the game.

// Problem is something that went wrong at a place.
type Problem struct {
	Code  string `json:"code"`
	Text  string `json:"text"`
	Stand string `json:"stand,omitempty"`
	Type  string `json:"type,omitempty"`
	End   string `json:"end,omitempty"`
	// Edge is the line where it was, if it was on one, and P the place.
	Edge [2]string      `json:"edge,omitzero"`
	P    facility.Point `json:"-"`
	At   [2]int         `json:"at,omitzero"`
	Lat  float64        `json:"lat,omitempty"`
	Lon  float64        `json:"lon,omitempty"`
	N    int            `json:"n,omitempty"` // how often, or for how many seconds
}

func (p *Problem) place(f *facility.Facility, at facility.Point) {
	p.P, p.At = at, [2]int{int(math.Round(at.X)), int(math.Round(at.Y))}
	p.Lat, p.Lon = f.Unproject(at)
}

// CanUse says whether a type has room on a stand while the stands around it
// are taken by a common airliner's little sister, a regional jet.
func CanUse(f *facility.Facility, stand, typ string) bool {
	s := New(f, time.Unix(0, 0), nil)
	n := 0
	for _, p := range f.Parking() {
		d := p.P.Dist(f.Node(stand).P)
		if p.ID == stand || d > 260 {
			continue
		}
		if either(p, f.Node(stand)) {
			continue // two gates for one jet: the one is empty while the other is used
		}
		other := "CRJ9"
		if p.Area == "ga" {
			other = "C172"
		}
		n++
		if _, err := s.Park(fmt.Sprint("O", n), other, "F", p.ID); err != nil {
			continue
		}
	}
	return s.Fits(stand, typ)
}

// Reach checks without moving anything that an aircraft can be pushed back
// from a stand and has a way to each of the runway ends, and from an exit of
// each back.
func Reach(f *facility.Facility, stand, typ string, departures, arrivals []string) (ps []Problem) {
	bad := func(code, end, format string, a ...any) {
		p := Problem{Code: code, Stand: stand, Type: typ, End: end, Text: fmt.Sprintf(format, a...)}
		p.place(f, f.Node(stand).P)
		ps = append(ps, p)
	}
	s := New(f, time.Unix(0, 0), nil)
	if len(f.Arcs(stand)) == 0 {
		bad("no-lane", "", "stand %s is not connected with anything", stand)
		return ps
	}
	if _, err := s.Park("AAL1", typ, "F", stand); err != nil {
		bad("no-parking", "", "a %s cannot park at %s: %v", typ, stand, err)
		return ps
	}
	at := f.Arcs(stand)[0].To
	for _, e := range departures {
		r, i := f.Runway(e)
		if r == nil || i < 0 {
			bad("no-runway", e, "there is no runway %s", e)
			continue
		}
		ws := s.ways(s.Get("AAL1"), at, r.Ends[i].Node)
		if len(ws) == 0 {
			bad("no-pushback", e, "a %s cannot be pushed back from %s", typ, stand)
			return ps
		}
		if _, err := FindRoute(f, at, r.Ends[i].Node, Options{Nose: ws[0].nose, Pointed: true}); err != nil {
			bad("no-route-out", e, "no way from %s to runway %s after the pushback: %v", stand, e, err)
		}
	}
	for _, e := range arrivals {
		r, i := f.Runway(e)
		if r == nil || i < 0 {
			continue
		}
		n := 0
		for _, x := range s.Exits(e) {
			if _, err := FindRoute(f, x.Hold, stand, Options{Behind: x.Node}); err == nil {
				n++
			}
		}
		if n == 0 {
			bad("no-route-in", e, "no exit of runway %s leads to %s", e, stand)
		}
	}
	return ps
}

// Off is for how many seconds an aircraft was off the pavement: in all, and
// near its stand, where that depends on its size.
type Off struct{ All, Near int }

// Drive has one aircraft go out from a stand and take a runway, and one land
// and come in to the stand, and reports what no aircraft could do or what took
// too long.
func Drive(f *facility.Facility, stand, typ, out, in string) (ps []Problem, off Off) {
	s := New(f, time.Unix(0, 0), nil)
	const cs = "AAL1"
	seen := map[string]int{}
	var last *Aircraft
	report := func(code string, a *Aircraft, end, format string, v ...any) {
		p := Problem{Code: code, Stand: stand, Type: typ, End: end, Text: fmt.Sprintf(format, v...), N: 1}
		p.place(f, a.P)
		if l := min(a.Leg, len(a.Path)-1); l > 0 {
			p.Edge = [2]string{a.Path[l-1], a.Path[l]}
			p.Edge[0], p.Edge[1] = min(p.Edge[0], p.Edge[1]), max(p.Edge[0], p.Edge[1])
		}
		k := code + p.Edge[0] + "|" + p.Edge[1]
		if i, ok := seen[k]; ok {
			ps[i].N++
			return
		}
		seen[k] = len(ps)
		ps = append(ps, p)
	}
	a, err := s.Park(cs, typ, "F", stand)
	if err != nil {
		return []Problem{{Code: "no-parking", Stand: stand, Type: typ, Text: err.Error()}}, off
	}
	fail := func(code, end string, err error) ([]Problem, Off) {
		report(code, a, end, "%s to %s: %v", stand, end, err)
		return ps, off
	}
	var slid struct { // a second ago
		at          *Aircraft
		way, turned float64
	}
	step := func(end string) {
		s.Step(time.Second)
		b := *a
		if last != nil {
			moved, turned := a.P.Dist(last.P), math.Abs(facility.Turned(last.Heading, a.Heading))
			most := moved/Turning(a.Type)*180/math.Pi*1.35 + 1.5
			if a.Tug != nil || last.Tug != nil {
				most = pivoting + 2
			}
			if turned > most+1 {
				report("turns-too-tight", a, end, "a %s turned %.0f degrees in %.0f ft", typ, turned, moved)
			}
			if far := max(a.Speed, last.Speed)*1.45 + 9; moved > far {
				report("jumps", a, end, "a %s jumped %.0f ft", typ, moved)
			}
			if moved > 3 && a.Tug == nil && a.Phase != Pushing && last.Phase != Pushing {
				// The nose goes into a turn before the body does, so the turn
				// of the next second counts as well.
				if slid.at != nil && slid.way > 9+max(slid.turned, turned)/2 {
					report("slides", slid.at, end, "a %s slid %.0f degrees sideways", typ, slid.way)
				}
				slid.at, slid.way, slid.turned = &b, math.Abs(facility.Turned(last.P.Bearing(a.P), a.Heading)), turned
			} else {
				slid.at = nil
			}
			if moved > 0 && len(f.Pavement) > 0 && !f.Paved(a.P, 5) {
				off.All++
				if a.P.Dist(f.Node(stand).P) < 500 {
					off.Near++
				}
				report("off-pavement", a, end, "a %s was off the pavement", typ)
			}
			if moved > 0 && f.Built(a.P, Span(typ)*.38) && !f.Built(f.Node(stand).P, Span(typ)*.5) {
				report("hits-building", a, end, "a wing of a %s comes to a building", typ)
			}
		}
		last = &b
	}
	run := func(end string, until Phase, cross bool) error {
		// At a hold line before a runway that it only crosses it goes on, unless
		// that line is for the runway behind it too.
		held := 0
		for n := 0; a.Phase != until || until == HoldShort && held < 45 && len(Crossings(f, a.Path[min(a.Leg, len(a.Path)):])) > 0; n++ {
			step(end)
			if held++; a.Phase != HoldShort {
				held = 0
			}
			if cross {
				for _, x := range Crossings(f, a.Path[min(a.Leg, len(a.Path)):]) {
					s.Authorize(cs, x, Cross)
				}
			}
			if n > 3600 {
				return fmt.Errorf("still %s after an hour, at %s, waiting for %q", a.Phase, a.Node(), a.Blocked)
			}
		}
		return nil
	}
	r, i := f.Runway(out)
	if r == nil || i < 0 {
		return fail("no-runway", out, errors.New("no such runway"))
	}
	node := r.Ends[i].Node
	if err := s.PushTo(cs, node); err != nil {
		return fail("no-pushback", out, err)
	}
	if err := run(out, Pushed, true); err != nil {
		return fail("stuck-pushback", out, err)
	}
	if _, err := s.Taxi(cs, node, Options{}); err != nil {
		return fail("no-route-out", out, err)
	}
	s.SetRunway(cs, out)
	// It has to stop at every hold line that it has no clearance for.
	first := Crossings(f, a.Path[min(a.Leg, len(a.Path)):])
	if len(first) > 0 {
		for n := 0; n < 3600 && a.Phase != HoldShort; n++ {
			step(out)
			for _, q := range f.Runways {
				if slices.ContainsFunc(s.Occupants(q.ID), func(t Token) bool { return true }) {
					return fail("ran-hold", out, fmt.Errorf("it went onto runway %s without a clearance", q.ID))
				}
			}
		}
	}
	if err := run(out, HoldShort, true); err != nil {
		return fail("stuck-out", out, err)
	}
	if err := s.Authorize(cs, out, LineUp); err != nil {
		return fail("no-line-up", out, err)
	}
	if err := run(out, LinedUp, true); err != nil {
		return fail("stuck-line-up", out, err)
	}
	if d := math.Abs(facility.Turned(a.Heading, r.Ends[i].TrueHdg)); d > 2.5 {
		report("not-lined-up", a, out, "lined up %.0f degrees off", d)
	}
	s.Remove(cs)
	last = nil
	if a, err = s.Touchdown(cs, typ, "F", in, stand, 220); err != nil {
		return append(ps, Problem{Code: "no-exit", Stand: stand, Type: typ, End: in, Text: err.Error()}), off
	}
	if err := run(in, OffRunway, true); err != nil {
		return fail("stuck-landing", in, err)
	}
	if o := s.Occupants(in); len(o) > 0 {
		report("not-clear", a, in, "it stopped with its tail over the hold line")
	}
	if _, err := s.Taxi(cs, stand, Options{}); err != nil {
		return fail("no-route-in", in, err)
	}
	if err := run(in, AtStand, true); err != nil {
		return fail("stuck-in", in, err)
	}
	return ps, off
}
