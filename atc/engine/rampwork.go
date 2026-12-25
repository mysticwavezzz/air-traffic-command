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
	return s.Cfg.Ramp && !s.PushControl && !f.Managed && f.Stand != "" && ground.PushOnto(s.F, f.Stand) == ""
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
	if len(busy) >= max(2, (n+3)/4) {
		s.tugs[area] = busy
		return false
	}
	s.tugs[area] = append(busy, till)
	return true
}

// rampWork pushes back those that need nobody's approval, and has some crews
// turn back.
func (s *Session) rampWork() {
	if !s.Cfg.Ramp {
		return
	}
	for _, f := range s.Flights() {
		a := s.Surf.Get(f.Callsign)
		if !f.Departure || a == nil {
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
		why := ""
		switch {
		case !s.clearBehind(f):
			why = "traffic behind"
		case !s.tug(f.Stand, s.Now().Add(4*time.Minute)):
			why = "no tug free"
		default:
			if err := s.Surf.Push(f.Callsign); err != nil {
				why = err.Error()
			}
		}
		if why == "" {
			s.log("ramp.pushed", event.SourceSim, "", f.Callsign, map[string]string{"stand": f.Stand})
		} else if f.Waits != why {
			s.log("ramp.waits", event.SourceSim, "", f.Callsign, map[string]string{"stand": f.Stand, "for": why})
		}
		f.Waits = why
	}
}

// turnsBack has a few crews find a reason to go back to the gate.
func (s *Session) turnsBack(f *Flight, a *ground.Aircraft) {
	r := s.of(f.Callsign, "back")
	if r > 0.012 || s.kindOf(s.Board.Owners[f.Callsign]) != "ground" || s.Now().Sub(a.PhaseSince) < time.Duration(40+60*s.of(f.Callsign, "when"))*time.Second || s.remaining(a) < 1500 {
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
	f.Phase, f.Back, f.Returned, f.Request = Preflight, "", true, ""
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
	if f.Stand = s.freeStand(f.Area); f.Stand == "" {
		return errors.New("there is no gate free")
	}
	return nil
}

// tailFor is where ground wants the tail of a pushback that ends on a
// taxiway: away from where the flight taxies next.
func (s *Session) tailFor(f *Flight) string {
	arcs := s.F.Arcs(f.Stand)
	if ground.PushOnto(s.F, f.Stand) == "" || len(arcs) == 0 {
		return ""
	}
	node, err := s.Surf.DepartureNode(f.Runway, "")
	if err != nil {
		return ""
	}
	r, err := ground.FindRoute(s.F, arcs[0].To, node, ground.Options{})
	if err != nil || len(r.Nodes) < 2 {
		return ""
	}
	return ground.Compass(s.F.HeadingOn(r.Nodes[0], r.Nodes[1], 0) + 180)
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
