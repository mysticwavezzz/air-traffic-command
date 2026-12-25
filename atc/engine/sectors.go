package engine

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// A center can have more than one sector. Each is a position with a frequency
// and an outline; an aircraft belongs to one of them, from when the center
// takes it over until it is handed on. Between sectors that different people
// work a handoff goes the whole way: offered, accepted, the crew told to
// change, and the crew calling the other sector. Sectors that one person works
// pass aircraft between them without a word.

const (
	// soon is how long before a boundary an AI controller offers an aircraft
	// to the sector behind it.
	soon = 150 * time.Second
	// slack is how far, in miles, an aircraft may be on the wrong side of a
	// boundary before anybody thinks of it.
	slack = 2.5
	// full is how many aircraft an AI controller takes before it turns a
	// handoff down.
	full = 16
)

// checkin is a crew that is about to call a sector for the first time.
type checkin struct {
	callsign, to string
	at           time.Time
}

// sectored reports whether the facility has several radar positions.
func (s *Session) sectored() bool { return len(s.radars) > 1 }

// radarOf is the position that has an aircraft on radar, or would have it.
func (s *Session) radarOf(callsign string) string {
	if !s.sectored() {
		return s.radarPosition()
	}
	if o := s.Board.Owners[callsign]; o != "" {
		return o
	}
	if t, ok := s.Air.Target(callsign); ok {
		return s.nearest(t)
	}
	return s.radarPosition()
}

// RadarOf is radarOf for the displays.
func (s *Session) RadarOf(callsign string) string { return s.radarOf(callsign) }

// sectorAt returns the position whose sector an aircraft is in, or "".
func (s *Session) sectorAt(lat, lon, altitude float64) string {
	for _, id := range s.radars {
		if x := s.F.Position(id).Sector; x != nil && x.Contains(lat, lon, altitude) {
			return id
		}
	}
	return ""
}

// nearest is the sector that an aircraft is in or closest to.
func (s *Session) nearest(t Target) string {
	best, dist := s.radarPosition(), math.Inf(1)
	for _, id := range s.radars {
		x := s.F.Position(id).Sector
		if x == nil {
			continue
		}
		if x.Inside(t.Lat, t.Lon) {
			return id
		}
		if d := x.Edge(t.Lat, t.Lon); d < dist {
			best, dist = id, d
		}
	}
	return best
}

// next is the sector an aircraft gets into within a time if it goes on the
// way it does, or "" if it stays in its own or leaves the facility.
func (s *Session) nextSector(t Target, within time.Duration) string {
	own := s.radarOf(t.Callsign)
	for d := time.Duration(0); d <= within; d += 15 * time.Second {
		lat, lon := facility.Along(t.Lat, t.Lon, t.Heading-s.F.MagVarWest, t.Speed*d.Hours())
		if p := s.sectorAt(lat, lon, t.Altitude); p != "" && p != own {
			return p
		}
	}
	return ""
}

// sectors keeps track of whose every aircraft is and has the AI controllers
// hand them over.
func (s *Session) sectors() {
	if !s.F.Airspace.Enroute || s.F.Position(s.radars[0]).Sector == nil {
		return
	}
	for _, t := range s.Air.Targets() {
		if !t.Airborne {
			continue
		}
		own := s.Board.Owners[t.Callsign]
		if !t.Ours {
			if own != "" {
				s.Board.Drop(t.Callsign)
				delete(s.astray, t.Callsign)
				delete(s.inside, t.Callsign)
			}
			continue
		}
		if own == "" {
			own = s.nearest(t)
			must(s.Board.Assume(t.Callsign, own))
		}
		at := s.sectorAt(t.Lat, t.Lon, t.Altitude)
		if at != "" && at != own && s.Board.Working(at) == s.Board.Working(own) && s.Board.Pending(t.Callsign) == nil {
			must(s.Board.Pass(t.Callsign, at))
			own = at
		}
		s.boundary(t, own)
		if to := s.nextSector(t, soon); to != "" && s.inside[t.Callsign] == own && s.Board.Working(to) != s.Board.Working(own) && IsAI(s.Board.Staff(own)) &&
			s.Board.Pending(t.Callsign) == nil && s.Now().Sub(s.offered[t.Callsign]) > time.Minute {
			s.offered[t.Callsign] = s.Now()
			_, _ = s.Board.Offer(s.Board.Staff(own), t.Callsign, to, s.Now())
		}
	}
	for _, cs := range slices.Sorted(maps.Keys(s.Board.Owners)) {
		if _, ok := s.Air.Target(cs); !ok {
			s.Board.Drop(cs)
		}
	}
	// An AI controller looks at an offer for a few seconds.
	for _, h := range slices.Clone(s.Board.Handoffs) {
		who := s.Board.Staff(h.To)
		if h.State != coord.Offered || !IsAI(who) || s.Now().Sub(h.At) < time.Duration(5+s.stable(h.Callsign, "accepts")%8)*time.Second {
			continue
		}
		n := 0
		for _, o := range s.Board.Owners {
			if s.Board.Staff(o) == who {
				n++
			}
		}
		if n >= full {
			_ = s.Board.Reject(who, h.Callsign, "the sector is full")
			continue
		}
		_ = s.Board.Accept(who, h.Callsign)
	}
	s.checkins = slices.DeleteFunc(s.checkins, func(c checkin) bool {
		if s.Now().Before(c.at) {
			return false
		}
		if t, ok := s.Air.Target(c.callsign); ok && s.Channels[c.to] != nil {
			s.Channels[c.to].Add(radio.Transmission{Speaker: radio.PilotRequest, From: c.callsign, To: c.to, NotUntil: s.Now(),
				Text: s.F.Position(c.to).RadioName + ", " + CallName(t.Callsign, t.Telephony) + ", " + level(t.Altitude)})
		}
		return true
	})
}

func level(altitude float64) string {
	if a := math.Round(altitude / 100); a >= 180 {
		return fmt.Sprintf("flight level %.0f", a)
	}
	return fmt.Sprintf("%.0f", math.Round(altitude/100)*100)
}

// boundary notes an aircraft that is in somebody else's airspace without
// having been handed over or pointed out (7110.65 2-1-14).
func (s *Session) boundary(t Target, own string) {
	x := s.F.Position(own).Sector
	if x == nil {
		return
	}
	in := x.Inside(t.Lat, t.Lon)
	if in {
		s.inside[t.Callsign] = own
	}
	out := !in && s.inside[t.Callsign] == own && x.Edge(t.Lat, t.Lon) > slack
	at := s.sectorAt(t.Lat, t.Lon, t.Altitude)
	if at != "" && s.Board.Working(at) == s.Board.Working(own) {
		out = false
	}
	if h := s.Board.Pending(t.Callsign); h != nil || s.Air.Leaving(t.Callsign) || s.pointedOut(t.Callsign, own, at) {
		out = false // that somebody else has said yes, or been asked, is enough
	}
	if !out {
		delete(s.astray, t.Callsign)
		return
	}
	since, ok := s.astray[t.Callsign]
	switch {
	case !ok:
		s.astray[t.Callsign] = s.Now()
	case since.IsZero(): // noted already
	case s.Now().Sub(since) >= 20*time.Second:
		s.astray[t.Callsign] = time.Time{}
		s.find(policy.Finding{Rule: "sector-boundary", Severity: policy.Minor,
			Text: t.Callsign + " left sector " + x.ID + " without a handoff or a point out"}, s.Board.Staff(own), own, t.Callsign, 0)
	}
}

// pointedOut says whether the one who works sector at, if that is known, has
// agreed to an aircraft passing through that own keeps talking to.
func (s *Session) pointedOut(callsign, own, at string) bool {
	return slices.ContainsFunc(s.Board.Calls, func(c *coord.Call) bool {
		return c.Topic == coord.TopicPointOut && c.Subject == callsign && c.Outcome == "approved" &&
			s.Board.Working(c.From) == s.Board.Working(own) && (at == "" || s.Board.Working(c.To) == s.Board.Working(at))
	})
}

// passes has an AI controller tell a crew whose handoff was accepted to change
// to the other sector.
func (s *Session) passes(who, pos string) bool {
	for _, h := range s.Board.Handoffs {
		if h.State != coord.Accepted || h.From != pos {
			continue
		}
		t, ok := s.Air.Target(h.Callsign)
		if !ok || !t.Ours {
			continue
		}
		o := s.sectorContact(h.To)
		text := order.Written.Transmission(CallName(t.Callsign, t.Telephony), []order.Order{o})
		if s.advise != nil {
			s.advise.Kind, s.advise.Callsign, s.advise.Orders, s.advise.Text = DoInstruct, t.Callsign, []order.Order{o}, text
			return true
		}
		if _, err := s.Instruct(who, policy.RoleController, t.Callsign, []order.Order{o}, text); err == nil {
			s.aiBusy[who] = s.Now().Add(radio.Duration(text) + 2*time.Second)
			return true
		}
	}
	return false
}

func (s *Session) sectorContact(to string) order.Order {
	p := s.F.Position(to)
	return order.Order{Kind: order.Contact, Position: p.RadioName, Frequency: p.Frequency}
}

// toSector reads an instruction to change frequency as one to a sector of this
// facility, if it names the frequency of one or a handoff to one is accepted.
func (s *Session) toSector(who, callsign, text string) *order.Order {
	if !s.sectored() {
		return nil
	}
	own := s.radarOf(callsign)
	if h := s.Board.Pending(callsign); h != nil && s.Board.Staff(h.From) == who && s.F.Position(h.To) != nil {
		o := s.sectorContact(h.To)
		return &o
	}
	for _, id := range s.radars {
		if f := strings.TrimRight(s.F.Position(id).Frequency, "0"); id != own && strings.Contains(text, f) {
			o := s.sectorContact(id)
			return &o
		}
	}
	return nil
}

// changes has a crew in a center change to another sector's frequency. If that
// sector has not taken the handoff, nobody knows them there and they come back.
func (s *Session) changes(t radio.Transmission) bool {
	if len(t.Orders) == 0 || t.Orders[0].Kind != order.Contact || !s.F.Airspace.Enroute {
		return false
	}
	x, ok := s.Air.Target(t.To)
	if t.Blocked || !ok {
		return true
	}
	name := CallName(x.Callsign, x.Telephony)
	s.Channels[t.Channel].Add(radio.Transmission{Speaker: radio.PilotReadback, From: t.To, To: t.From,
		Text: strings.TrimRight(t.Orders[0].Frequency, "0") + ", " + name, NotUntil: s.Now().Add(time.Second - s.ago)})
	to := ""
	for _, id := range s.radars {
		if s.F.Position(id).Frequency == t.Orders[0].Frequency {
			to = id
		}
	}
	who := s.Board.Staff(t.From)
	if h := s.Board.Pending(t.To); h == nil || h.State != coord.Accepted || h.To != to || s.Board.Transfer(who, t.To) != nil {
		s.find(policy.Finding{Rule: "handoff-first", Severity: policy.Minor, Text: t.To + " was sent to another sector before that sector had accepted it"},
			who, t.From, t.To, uint64(t.ID))
		s.Channels[t.Channel].Add(radio.Transmission{Speaker: radio.PilotRequest, From: t.To, To: t.From, NotUntil: s.Now().Add(25 * time.Second),
			Text: s.F.Position(t.From).RadioName + ", " + name + ", they don't have us yet, back with you"})
		return true
	}
	s.checkins = append(s.checkins, checkin{t.To, to, s.Now().Add(time.Duration(8+s.stable(t.To, "retunes")%6) * time.Second)})
	return true
}

// SectorTraffic counts the aircraft that each radar position has.
func (s *Session) SectorTraffic() map[string]int {
	n := map[string]int{}
	for _, id := range s.radars {
		n[id] = 0
	}
	for _, t := range s.Air.Targets() {
		if t.Ours && t.Airborne {
			n[s.radarOf(t.Callsign)]++
		}
	}
	return n
}

// listens has an AI controller who takes a position go through the briefing.
func (s *Session) listens() {
	for _, r := range s.Board.Reliefs {
		if !r.Done.IsZero() || r.Dropped || !IsAI(r.On) {
			continue
		}
		for i := range r.Items {
			if !r.Items[i].Ack {
				if s.Now().Sub(r.Started) >= time.Duration(i+1)*5*time.Second {
					must(s.Board.AckRelief(r.ID, i))
				}
				break
			}
		}
		if !slices.ContainsFunc(r.Items, func(b coord.BriefItem) bool { return !b.Ack }) {
			if s.Board.FinishRelief(r.ID, s.Now()) != nil {
				_ = s.Board.DropRelief(r.ID)
			}
		}
	}
}

// hears has the crew that an AI radar controller talks to understand what was
// said, which goes wrong as often as when a person says it.
func (s *Session) hears(callsign, commands string) string {
	c := s.cockpits[callsign]
	if c == nil {
		return commands
	}
	c.told(commands)
	c.wrong, c.wrongAt, c.lapse, c.watched = "", time.Time{}, "", false
	p := float64(s.stable(callsign, "slip"+commands+s.Now().Format("150405"))) / (1 << 25)
	heard, lapse, what := s.slips(callsign, commands, p)
	c.by = s.Board.Staff(s.radarOf(callsign))
	switch {
	case what == "":
	case lapse == "":
		s.metrics.Misheard++
		s.log("radio.readback_error", event.SourceSim, "", callsign, map[string]string{"what": what})
	default:
		c.lapse, c.lapseAt = lapse, s.Now().Add(12*time.Second)
	}
	return heard
}
