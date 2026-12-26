package engine

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
)

// Advise suggests what somebody on position could do now, which is what an
// AI controller would. It returns nil if there is nothing to do. It is for
// learners: nothing happens until the suggestion is carried out with Do, and
// asking for it leaves no trace in the session.
func (s *Session) Advise(who string) *Input {
	in := Input{Who: who, Role: policy.RoleController}
	for _, h := range s.Board.Handoffs {
		if h.State == coord.Offered && s.Board.Staff(h.To) == who {
			in.Kind, in.Callsign = DoAccept, h.Callsign
			return &in
		}
	}
	if s.worksRadar(who) {
		for _, cs := range s.Air.Offered() {
			if s.Board.Staff(s.radarOf(cs)) != who {
				continue
			}
			in.Kind, in.Callsign = DoAccept, cs
			return &in
		}
	}
	for _, c := range s.Board.Calls {
		if s.Board.Staff(c.To) != who {
			continue
		}
		switch c.State {
		case coord.Ringing:
			in.Kind, in.ID = DoAnswer, c.ID
			return &in
		case coord.Talking:
			out, text := "noted", "roger"
			switch c.Topic {
			case coord.TopicRunway:
				out, text = s.crossingAnswer(c)
			case coord.TopicRelease, coord.TopicPointOut, coord.TopicSpacing:
				out, text = "approved", "approved"
			}
			in.Kind, in.ID, in.Outcome, in.Text = DoHangUp, c.ID, out, text
			return &in
		}
	}

	promised := maps.Clone(s.promised)
	s.advise = &in
	defer func() { s.advise, s.promised = nil, promised }()
	for _, pos := range s.Board.Works(who) { // these cannot wait
		if s.quiet(pos) && s.corrects(who, pos) {
			return &in
		}
	}
	for _, pos := range s.Board.Works(who) {
		if !s.quiet(pos) {
			continue
		}
		var ok bool
		switch s.job(pos) {
		case "delivery":
			ok = s.delivers(who, pos)
		case "ground":
			ok = s.position("delivery") == "" && s.delivers(who, pos) || s.grounds(who, pos)
		case "tower":
			ok = s.towers(who, pos)
		case "approach":
			ok = s.correctsAir(pos) || s.answersAir(who, pos) || s.passes(who, pos) || s.vectors(who, &in) || s.checksCodes(who, pos)
		}
		ok = ok || s.notifies(who, pos)
		if ok && in.Kind != "" {
			return &in
		}
	}
	return nil
}

// vectors takes over what the airborne simulation suggests.
func (s *Session) vectors(who string, in *Input) bool {
	mine := s.onScope(who)
	if on := mine; on != nil { // one that is offered to somebody already is left alone
		mine = func(cs string) bool { return on(cs) && s.Board.Pending(cs) == nil }
	}
	h := s.Air.Suggest(mine)
	switch {
	case h == nil:
		return false
	case !h.HandOff && s.flights[h.Callsign] != nil && s.Board.Owners[h.Callsign] != s.radarPosition():
		return false // the tower has yet to send it over
	case h.HandOff:
		in.Kind, in.Callsign, in.To = DoHandoff, h.Callsign, Center
	default:
		in.Kind, in.Callsign, in.Text = DoInstruct, h.Callsign, h.Text
		in.Orders = []order.Order{{Kind: order.Radar, Text: h.Commands}}
	}
	return true
}

// advisesPlan suggests the next change to a flight plan.
func (s *Session) advisesPlan(f *Flight, right fpl.Plan) bool {
	s.advise.Kind, s.advise.Callsign, s.advise.Outcome = DoAmend, f.Callsign, "to be right"
	if right.Squawk == "" {
		s.advise.To, s.advise.Text = "sq", "auto"
		return true
	}
	for _, c := range fpl.Diff(s.Plan(f), right) {
		s.advise.To, s.advise.Text = c.Field, c.To
		for _, i := range s.PlanIssues(f) {
			if i.Field == c.Field {
				s.advise.Outcome = i.Text
			}
		}
		return true
	}
	s.advise.Kind = ""
	return false
}

// advised notes an instruction instead of giving it.
func (s *Session) advised(f *Flight, orders []order.Order) bool {
	s.advise.Kind, s.advise.Callsign = DoSay, f.Callsign
	k := orders[0].Kind
	if o := s.informs(f); o != nil && (k == order.ReadbackCorrect || k == order.Push || k == order.Taxi) {
		orders = append(slices.Clone(orders), *o)
	}
	s.advise.Text = order.Written.Transmission(f.said(), orders)
	return true
}

// Told is when a flight was last given an instruction, or zero.
func (f *Flight) Told() time.Time { return f.lastTold() }

// IsAI reports whether a name is that of an AI controller.
func IsAI(who string) bool { return strings.HasPrefix(who, AI) }
