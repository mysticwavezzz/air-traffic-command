package engine

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/ground"
)

// The ramps outside the movement area are not the tower's. Crews push back
// there with their ramp workers when they are ready and the way is clear, and
// call ground to taxi. Ground is asked for a pushback that ends on a taxiway,
// by flights under a traffic management program, and by everybody while it
// controls pushbacks because there is so much traffic.

// alone reports whether a flight pushes back without asking.
func (s *Session) alone(f *Flight) bool {
	// Now and then a crew asks although nobody has to be asked.
	return s.Cfg.Ramp && !s.PushControl && !f.Managed && f.Crew.Traits.Procedures > 0.27 && f.Stand != "" && ground.PushOnto(s.F, f.Stand) == ""
}

// tugArea is the ramp whose tugs a stand has.
func (s *Session) tugArea(stand string) string {
	if n := s.F.Node(stand); n != nil {
		return n.Area
	}
	return ""
}

// tug takes a free tug at a stand's ramp until a time, or says that there is
// none. Every four stands share one, and no ramp has fewer than two.
func (s *Session) tug(stand string, till time.Time) bool {
	area := s.tugArea(stand)
	n := 0
	for _, p := range s.F.Parking() {
		if p.Area == area {
			n++
		}
	}
	busy := slices.DeleteFunc(s.tugs[area], func(t time.Time) bool { return !t.After(s.Now()) })
	s.tugs[area] = busy
	if len(busy) >= max(2, (n+3)/4)-s.shortTugs {
		return false
	}
	if !till.IsZero() {
		s.tugs[area] = append(busy, till)
	}
	return true
}

// tugTime is how long a pushback keeps a tug and its crew, with the way back.
func (s *Session) tugTime(f *Flight) time.Duration {
	return time.Duration(210+120*s.of(f.Callsign, "tug")) * time.Second
}

// Why an approved pushback has not begun. The crew sees both from its seat.
const (
	behind = "traffic behind"
	noTug  = "no tug free"
)

// heldAtGate returns what keeps a flight from being pushed back right now, or
// "". It takes nothing.
func (s *Session) heldAtGate(f *Flight) string {
	switch {
	case !s.clearBehind(f):
		return behind
	case s.Cfg.Ramp && !s.tug(f.Stand, time.Time{}):
		return noTug
	}
	return ""
}

// waitsFor is how a crew says that.
var waitsFor = map[string][]string{
	behind: {"there's one moving behind us, we'll push when it's clear", "we have traffic behind us, we'll go when it's past"},
	noTug:  {"the tug isn't here yet, we'll push when it is", "we're waiting on the tug, we'll push as soon as it's hooked up"},
}

// pushes begins a pushback that needs nobody's word any more, if the ramp
// allows it, and otherwise notes what for it waits.
func (s *Session) pushes(f *Flight) bool {
	why := s.heldAtGate(f)
	if why == "" {
		a := s.Surf.Get(f.Callsign)
		a.Tail = f.tail
		if err := s.Surf.PushTo(f.Callsign, s.outTo(f)); err != nil {
			a.Tail, why = "", behind
		} else {
			a.Out = s.wayOut(f, a.Path[len(a.Path)-1])
		}
	}
	if why != "" {
		if f.Waits != why {
			s.log("ramp.waits", event.SourceSim, "", f.Callsign, map[string]string{"stand": f.Stand, "for": why})
		}
		f.Waits = why
		return false
	}
	if s.Cfg.Ramp {
		s.tug(f.Stand, s.Now().Add(s.tugTime(f)))
	}
	if f.Approved.IsZero() {
		s.log("ramp.pushed", event.SourceSim, "", f.Callsign, map[string]string{"stand": f.Stand})
	}
	f.Waits, f.Approved, f.tail = "", time.Time{}, ""
	return true
}

// stale is how long after an approval a crew that could not use it asks
// whether it still stands: the controller may have forgotten.
const stale = 7 * time.Minute

// rampWork pushes back those that need nobody's approval, and has some crews
// turn back.
func (s *Session) rampWork() {
	for _, f := range s.Flights() {
		a := s.Surf.Get(f.Callsign)
		if !f.Departure || a == nil {
			continue
		}
		if a.Phase == ground.AtStand && !f.Approved.IsZero() {
			if !s.pushes(f) && s.Now().Sub(f.Approved) > stale {
				f.Approved = time.Time{}
			}
			continue
		}
		if !s.Cfg.Ramp {
			continue
		}
		if a.Phase == ground.Taxiing && f.Back == "" && !f.Returned && a.Runway != "" {
			s.turnsBack(f, a)
			continue
		}
		if a.Phase != ground.AtStand || !f.Crew.Cleared || s.kindOf(s.Board.Owners[f.Callsign]) != "ground" || !s.alone(f) ||
			s.Now().Before(f.Filed.Ready.Add(time.Duration(10+50*s.of(f.Callsign, "doors"))*time.Second)) || f.dueCl != nil {
			continue
		}
		s.pushes(f)
	}
}

// turnsBack has a few crews find a reason to go back to the gate.
func (s *Session) turnsBack(f *Flight, a *ground.Aircraft) {
	r := s.of(f.Callsign, "back")
	if r > 0.012 || s.kindOf(s.Board.Owners[f.Callsign]) != "ground" || s.Now().Sub(a.PhaseSince) < time.Duration(40+60*s.of(f.Callsign, "when"))*time.Second || s.remaining(a) < 1500 {
		return
	}
	// Not where it would have to go back against all that come behind it.
	if w, err := s.Surf.PlanTaxi(f.Callsign, f.Stand, ground.Options{}); f.Stand != "" && (err != nil || s.contested(f.Callsign, way{nodes: w.Nodes, wait: callTakes}) < farAhead) {
		return
	}
	f.Back = []string{"a warning light", "a sick passenger", "a passenger who won't sit down", "a door light"}[int(r/0.012*3.99)]
	s.log("flight.wants_back", event.SourceSim, "", f.Callsign, map[string]string{"reason": f.Back})
}

// backAtGate is when a departure that turned back is parked again. It is the
// same flight, and tries once more.
func (s *Session) backAtGate(f *Flight) {
	wait := time.Duration(18+30*s.of(f.Callsign, "repair")) * time.Minute
	s.log("flight.returned", event.SourceSim, "", f.Callsign, map[string]string{"flight": f.ID, "stand": f.Stand, "reason": f.Back, "minutes": fmt.Sprint(int(wait.Minutes()))})
	if s.Cfg.World != nil {
		s.Cfg.World.Returned(f, f.Back, wait, s.Now())
	}
	f.Phase, f.Back, f.Returned, f.Request, f.Approved = Preflight, "", true, "", time.Time{}
	f.Filed.Ready = s.Now().Add(wait)
	if a := s.Surf.Get(f.Callsign); a != nil {
		a.Runway = ""
	}
}

// standFor makes sure that a flight that goes to a stand has a free one.
func (s *Session) standFor(f *Flight) error {
	if f.Back == "" || f.Stand != "" && s.Surf.StandFree(f.Stand) {
		return nil
	}
	if f.Stand = s.freeStand(f.Type, f.Area); f.Stand == "" {
		return errors.New("there is no gate free")
	}
	return nil
}

// tailFor is where ground wants the tail of a pushback that ends on a
// taxiway: away from where the flight taxies next.
func (s *Session) tailFor(f *Flight) string {
	if ground.PushOnto(s.F, f.Stand) == "" {
		return ""
	}
	nose, ok := s.Surf.NoseAfter(f.Callsign, "", s.outTo(f))
	if !ok {
		return ""
	}
	return ground.Compass(nose + 180)
}

// outTo is the place a departure is going to taxi to, or "".
func (s *Session) outTo(f *Flight) string {
	node, err := s.Surf.DepartureNode(f.Runway, "")
	if err != nil {
		return ""
	}
	return node
}

// controlPushes begins or ends ground's approval of all pushbacks.
func (s *Session) controlPushes(who string, on bool) {
	if s.PushControl != on {
		s.PushControl = on
		s.log("ramp.control", s.sourceOf(who), who, "", map[string]string{"on": fmt.Sprint(on)})
	}
}

// started is how long after a pushback a crew has its engines running and is
// ready to taxi.
func (s *Session) started(f *Flight) time.Duration {
	if !s.Cfg.Ramp {
		return 0
	}
	return time.Duration(35+40*s.of(f.Callsign, "start")) * time.Second
}
