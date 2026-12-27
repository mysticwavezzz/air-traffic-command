package engine

import (
	"fmt"
	"slices"
	"time"

	"github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/ground"
)

// Gates belong to airlines. When everything an airline has is taken, because a
// departure is late or several came at once, the next one waits for its gate
// or is sent to another one. Which airline has which gates is an assumption:
// each has a row of about a fifth of the terminal's, by its name.

// gates returns the stands that a flight's operator uses, in order.
func (s *Session) gates(f *Flight) []string {
	var all []string
	for _, n := range s.F.Parking() {
		if n.Area == f.Area {
			all = append(all, n.ID)
		}
	}
	if f.Area != "terminal" || len(all) < 10 {
		return all
	}
	n := max(5, len(all)/5)
	first := int(s.stableFor(callsign.Prefix(f.Callsign))) % len(all)
	var own []string
	for i := range n {
		own = append(own, all[(first+i)%len(all)])
	}
	return own
}

// stableFor is the same in every session: an airline does not move.
func (s *Session) stableFor(what string) uint32 {
	h := uint32(2166136261)
	for _, b := range []byte(s.F.ID + what) {
		h = (h ^ uint32(b)) * 16777619
	}
	return h >> 7
}

// gateFor finds a stand for a flight: one of its operator's, or else any on
// its part of the airport.
func (s *Session) gateFor(f *Flight) string {
	if f.inTo != "" && s.Surf.StandFree(f.inTo) && s.Surf.Fits(f.inTo, f.Type) {
		return f.inTo // the one that ground has counted on
	}
	if s.Cfg.World != nil {
		for _, g := range s.gates(f) {
			if s.Surf.StandFree(g) && s.Surf.Fits(g, f.Type) {
				return g
			}
		}
	}
	return s.freeStand(f.Type, f.Area)
}

// likelyGate is where an arrival is going to park as things are now, and how it
// gets there. Unlike gateFor it moves nobody to make room. Of the gates that it
// can have, it gets the first one to which it does not come against somebody
// who taxis already: two that have both just left the runway cannot go back.
func (s *Session) likelyGate(f *Flight, others []way) (string, []string) {
	var all []string
	if s.Cfg.World != nil {
		all = s.gates(f)
	} else {
		for _, n := range s.F.Parking() {
			if f.Area == "" || n.Area == f.Area {
				all = append(all, n.ID)
			}
		}
	}
	first, in, tried := "", []string(nil), 0
	for _, g := range all {
		if !s.Surf.StandFree(g) || !s.Surf.Fits(g, f.Type) || first != "" && s.F.Node(g).Area != s.F.Node(first).Area {
			continue
		}
		w := s.Surf.Expected(f.Type, f.Runway, g)
		if first == "" {
			first, in = g, w
		}
		if !s.against(w, others) {
			return g, w
		}
		if tried++; tried == 10 {
			break
		}
	}
	if first == "" {
		first = s.Surf.FreeStandFor(f.Type, f.Area)
		in = s.Surf.Expected(f.Type, f.Runway, first)
	}
	return first, in
}

// against reports whether somebody goes the other way on a taxiway that is part
// of a way.
func (s *Session) against(nodes []string, others []way) bool {
	for i := range max(0, len(nodes)-1) {
		if s.F.EdgeBetween(nodes[i], nodes[i+1]).Kind == facility.EdgeRamp {
			continue
		}
		for _, o := range others {
			if j := slices.Index(o.nodes, nodes[i+1]); j >= 0 && j+1 < len(o.nodes) && o.nodes[j+1] == nodes[i] {
				return true
			}
		}
	}
	return false
}

// conflict says which gate an arrival is to have although somebody is still
// there, or "" if there is no such problem.
func (s *Session) conflict(f *Flight) string {
	if s.Cfg.World == nil || !s.Cfg.Ramp {
		return ""
	}
	best, soon := "", time.Time{}
	for _, g := range s.gates(f) {
		if s.Surf.StandFree(g) {
			if s.Surf.Fits(g, f.Type) {
				return ""
			}
			continue // free, and too small or too close to a neighbor
		}
		for _, o := range s.Flights() {
			if a := s.Surf.Get(o.Callsign); o.Stand == g && o.Departure && a != nil && a.Phase == ground.AtStand &&
				o.Filed.Ready.Sub(s.Now()) < 15*time.Minute && (best == "" || o.Filed.Ready.Before(soon)) {
				best, soon = g, o.Filed.Ready
			}
		}
	}
	return best
}

// awaitsGate notes that an arrival's gate is not free yet. It has another one
// in reserve, which its operator gives it when this takes too long.
func (s *Session) awaitsGate(f *Flight) {
	g := s.conflict(f)
	if g == "" {
		return
	}
	f.GateBusy, f.GateTill = g, s.Now().Add(time.Duration(5+s.stable(f.Callsign, "gate")%6)*time.Minute)
	s.log("gate.conflict", event.SourceWorld, "", f.Callsign, map[string]string{"stand": g, "reserve": f.Stand})
}

// gateWork gives those that wait for a gate the one that has become free, or
// the other one.
func (s *Session) gateWork() {
	for _, f := range s.Flights() {
		if f.GateBusy == "" || f.Departure {
			continue
		}
		free := s.Surf.StandFree(f.GateBusy)
		if free || !s.Now().Before(f.GateTill) {
			s.settlesGate(f)
			f.Crew.Settle()
			f.Crew.GateNews = "our gate is open now, "
			if !free {
				f.Crew.GateNews = "they've given us another gate, "
			}
		}
	}
}

// settlesGate decides where an arrival parks after all.
func (s *Session) settlesGate(f *Flight) {
	if f.GateBusy == "" {
		return
	}
	if a := s.Surf.Get(f.Callsign); a != nil && s.Surf.StandFree(f.GateBusy) {
		f.Stand, a.Stand = f.GateBusy, f.GateBusy
	}
	s.log("gate.assigned", event.SourceWorld, "", f.Callsign, map[string]string{"stand": f.Stand, "instead_of": f.GateBusy})
	f.GateBusy, f.GateTill = "", time.Time{}
}

// pressed reports whether an aircraft that stands off a runway is in the way of
// one that is about to land and leave it there.
func (s *Session) pressed(f *Flight) bool {
	return slices.ContainsFunc(s.Flights(), func(o *Flight) bool {
		return o.Phase == Final && s.pair(o.Runway) == s.pair(f.Runway) && o.Seconds < 150
	})
}

// window is how long before and after its time a flight under a program may
// take off.
const window = 5 * time.Minute

// waitsForSlot reports whether it is too early for a flight to take off.
func (s *Session) waitsForSlot(f *Flight) bool {
	return !f.Slot.IsZero() && s.Now().Before(f.Slot.Add(-window))
}

// Flow is a restriction for flights to an airport, in words.
type Flow struct{ ID, Airport, Text string }

// flowNews has the controller above tell the player about programs that
// concern flights from here, once.
func (s *Session) flowNews() {
	w, ok := s.Cfg.World.(interface{ Flows() []Flow })
	if !ok {
		return
	}
	for _, p := range w.Flows() {
		if s.newsOf[p.ID] || !slices.ContainsFunc(s.Flights(), func(f *Flight) bool { return f.Departure && f.Dest == p.Airport && f.Off.IsZero() }) {
			continue
		}
		if s.newsOf == nil {
			s.newsOf = map[string]bool{}
		}
		s.newsOf[p.ID] = true
		s.log("flow.received", event.SourceWorld, "", p.Airport, map[string]string{"text": p.Text})
		to := s.first("ground", "tower")
		from := ""
		for _, k := range []string{"tower", "approach"} {
			if q := s.position(k); q != "" && s.Board.Staff(q) != s.Board.Staff(to) {
				from = q
				break
			}
		}
		if to == "" || from == "" || IsAI(s.Board.Staff(to)) {
			continue
		}
		_, _ = s.Board.Ring(from, to, coord.TopicInfo, p.Airport, p.Text+". Departure times are on the strips", s.Now())
	}
}

func (s *Session) flows() []string {
	var out []string
	if w, ok := s.Cfg.World.(interface{ Flows() []Flow }); ok {
		for _, p := range w.Flows() {
			if slices.ContainsFunc(s.Flights(), func(f *Flight) bool { return f.Departure && f.Dest == p.Airport && f.Off.IsZero() }) {
				out = append(out, p.Text)
			}
		}
	}
	return out
}

func slotText(t time.Time) string { return fmt.Sprintf("%02d%02d", t.UTC().Hour(), t.UTC().Minute()) }
