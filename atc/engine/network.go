package engine

import (
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/pilot"
	"github.com/mmp/vice/atc/policy"
)

// On a volunteer network nobody has to be there. A position is open while
// somebody is logged on to it. Until then the next one above works it as well,
// and when somebody logs on, or is about to leave, the two of them talk about
// it first. No real network has any part in this: the people and their times
// come with the session's configuration.

// Login is when somebody works a position on a simulated network.
type Login struct {
	Position string    `json:"position"`
	Name     string    `json:"name"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
}

// ladder is who works a position that nobody is logged on to: the first of
// these that is open.
var ladder = map[string][]string{"delivery": {"ground", "tower", "approach"}, "ground": {"tower", "approach"}, "tower": {"approach"}}

// logged returns who is logged on to a position now, or nil.
func (s *Session) logged(position string) *Login {
	now := s.Now()
	for i := range s.Cfg.Online {
		if l := &s.Cfg.Online[i]; l.Position == position && !now.Before(l.From) && now.Before(l.To) {
			return l
		}
	}
	return nil
}

// OnlineName is who works a position on the network, or "".
func (s *Session) OnlineName(position string) string {
	if l := s.logged(s.Board.Working(position)); l != nil && strings.HasPrefix(s.Board.Staff(position), AI) {
		return l.Name
	}
	return ""
}

// covers returns the position that works another one while nobody is logged
// on there, or "" if there is none.
func (s *Session) covers(position string) string {
	for _, k := range ladder[s.kindOf(position)] {
		p := s.position(k)
		if p != "" && (s.logged(p) != nil || s.Board.Staff(p) == s.Cfg.Player && s.Cfg.Player != "" || k == "approach") && s.Board.Positions[p].Into == "" {
			return p
		}
	}
	return ""
}

// network opens and closes positions as people come and go. A change that
// takes something from the player, or gives them something, is talked about on
// the telephone first.
func (s *Session) network() {
	if len(s.Cfg.Online) == 0 {
		return
	}
	if s.rang == nil {
		s.rang = map[string]time.Time{}
	}
	for _, id := range s.Board.IDs() {
		kind := s.kindOf(id)
		if ladder[kind] == nil || s.Board.Staff(id) == s.Cfg.Player && s.Board.Positions[id].Into == "" {
			continue
		}
		l, p := s.logged(id), s.Board.Positions[id]
		switch {
		case l != nil && p.Into != "": // somebody has come
			if s.Board.Staff(id) != s.Cfg.Player {
				s.opens(id, l)
				continue
			}
			s.proposes(id, s.Board.Working(id), l.Name+" is online as "+s.name(id)+" and can take the position from you", func() { s.opens(id, l) })
		case l == nil && p.Into == "": // and here somebody has left, or was never there
			to := s.covers(id)
			if to == "" || to == id {
				continue
			}
			if s.Board.Staff(to) != s.Cfg.Player {
				s.closes(id, to)
				continue
			}
			// Then it falls to the player, with or without an answer.
			first := s.rang[id].IsZero()
			if first {
				s.proposes(id, to, s.name(id)+" is closing, you have the position", func() { s.closes(id, to) })
			} else if s.Now().Sub(s.rang[id]) > 2*time.Minute {
				s.closes(id, to)
			}
		}
	}
}

// proposes calls the player about a position, and again some minutes later if
// they did not agree.
func (s *Session) proposes(id, to, text string, then func()) {
	if at := s.rang[id]; !at.IsZero() && s.Now().Sub(at) < 8*time.Minute {
		return
	}
	from := id
	if s.Board.Staff(id) == s.Cfg.Player {
		// Nobody is on the position yet, so the call is from the one above.
		if from = s.radarPosition(); from == "" || s.Board.Staff(from) == s.Cfg.Player {
			then()
			return
		}
	}
	c, err := s.Board.Ring(from, to, coord.TopicStaffing, id, text, s.Now())
	if err != nil {
		return
	}
	s.rang[id] = s.Now()
	s.hooks[c.ID] = func(outcome string) {
		if outcome == "approved" || outcome == "noted" {
			then()
		}
	}
}

func (s *Session) opens(id string, l *Login) {
	if s.Board.Reconfigure([]coord.Change{{Position: id, Staff: AI + id}}) == nil {
		delete(s.rang, id)
		s.log("network.logged_on", event.SourceSim, "", id, map[string]string{"name": l.Name})
	}
}

func (s *Session) closes(id, to string) {
	ch := []coord.Change{{Position: id, Into: to}}
	for _, o := range s.Board.IDs() { // what is combined with it goes along
		if s.Board.Positions[o].Into == id {
			ch = append(ch, coord.Change{Position: o, Into: to})
		}
	}
	if s.Board.Reconfigure(ch) == nil {
		delete(s.rang, id)
		s.log("network.logged_off", event.SourceSim, "", id, map[string]string{"covered_by": to})
	}
}

// takesOver puts a person on positions of an airport that is running already.
func (s *Session) takesOver(who string, positions []string) error {
	var known []string
	for _, p := range positions {
		if s.F.Position(p) != nil {
			known = append(known, p)
		}
	}
	if err := s.signOn(who, known); err != nil {
		return err
	}
	for _, p := range known {
		s.log("position.taken", s.sourceOf(who), who, p, map[string]string{"traffic": itoa(len(s.mine(p)))})
	}
	return nil
}

// begins has the shift itself start now: what came before was other people's.
func (s *Session) begins() {
	ticks, tick, keep := s.metrics.Ticks, s.metrics.TickTime, s.metrics.KeepTickTime
	s.metrics = Metrics{Ticks: ticks, TickTime: tick, KeepTickTime: keep}
	s.Start = s.Now()
	s.Findings = nil
	s.log("shift.begins", event.SourceSystem, s.Cfg.Player, s.F.ID, map[string]string{"role": string(s.Cfg.Role)})
}

// served reports whether a mode's network has somebody to work a position
// below, so that the player does not get it on signing on.
func (s *Session) served(position string) bool {
	return s.Cfg.Mode == policy.Virtual && slices.ContainsFunc(s.Cfg.Online, func(l Login) bool { return l.Position == position }) && s.logged(position) != nil
}

// The people who fly on a volunteer network do so for fun, with what they have
// at home. The shares are the game's guesses.
const (
	typers = 4  // of a hundred pilots listen and write back
	novice = 16 // of a hundred are new to it
)

// Types reports whether a pilot can only write. Somebody who does still hears
// what the controller says.
func (s *Session) Types(callsign string) bool {
	return s.Cfg.Strangers && s.stable(callsign, "keyboard")%100 < typers
}

// stranger is how the pilot of a flight is on a simulated network. Somebody new
// takes longer, asks more and slips more often, and is nothing worse than that.
func (s *Session) stranger(callsign string, t pilot.Traits) pilot.Traits {
	if s.Cfg.Strangers && s.stable(callsign, "beginner")%100 < novice {
		t.Experience *= 0.35
		t.Procedures = 0.3 + 0.3*t.Procedures
		t.Familiar *= 0.3
		t.Confident *= 0.5
		t.Pace += 0.8
	}
	return t
}
