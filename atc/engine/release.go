package engine

import (
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/policy"
)

// releaseRule is the local rule that departures are released by themselves
// until somebody goes around.
const releaseRule = "vzdc-ric-release"

// releaseRule is the rule of this facility about them.
func (s *Session) releaseRule() string {
	if s.F.ID == "KRDU" {
		return "vzdc-rdu-release"
	}
	return releaseRule
}

// releases is why the automatic releases of departures are suspended.
type releases struct {
	callsign string // who went around; empty while departures need no release
	since    time.Time
	rang     time.Time // when somebody last called about it
}

// Stopped reports whether departures wait for a release from approach.
func (s *Session) Stopped() bool { return s.stopped.callsign != "" }

// stopReleases suspends the releases after a go-around, where that is the
// procedure. One person who works both positions needs nobody's release.
func (s *Session) stopReleases(f *Flight) {
	tw, ap := s.position("tower"), s.radarPosition()
	if tw == "" || ap == "" || s.Board.Staff(tw) == s.Board.Staff(ap) {
		return
	}
	if ok, _ := policy.Graded(s.releaseRule(), s.Now(), s.Cfg.Mode, s.F.ID); !ok {
		return
	}
	s.stopped = releases{callsign: f.Callsign, since: s.Now()}
	s.log("coordination.releases", event.SourceSim, s.Board.Staff(ap), f.Callsign, map[string]string{"state": "suspended"})
}

// clearOfTower reports whether approach has the aircraft that went around, or
// it is on the ground.
func (s *Session) clearOfTower() bool {
	f := s.flights[s.stopped.callsign]
	return f == nil || s.Surf.Get(f.Callsign) != nil || s.kindOf(s.Board.Owners[f.Callsign]) != "tower"
}

// releasing has approach give the releases back, and an AI tower ask for
// them. It is a phone call if there is a person at either end.
func (s *Session) releasing() {
	if !s.Stopped() {
		return
	}
	tw, ap := s.position("tower"), s.radarPosition()
	if tw == "" || ap == "" || s.Board.Staff(tw) == s.Board.Staff(ap) {
		s.restore()
		return
	}
	aiTower, aiApproach := strings.HasPrefix(s.Board.Staff(tw), AI), strings.HasPrefix(s.Board.Staff(ap), AI)
	past := s.Now().Sub(s.stopped.since)
	if aiTower && aiApproach {
		if past > time.Minute && s.clearOfTower() || past > 4*time.Minute {
			s.restore() // over the landline between two AI controllers
		}
		return
	}
	for _, c := range s.Board.Calls {
		if c.Topic == coord.TopicRelease && c.State != coord.Ended && c.State != coord.Missed {
			s.stopped.rang = s.Now()
			return
		}
	}
	if !s.stopped.rang.IsZero() && s.Now().Sub(s.stopped.rang) < time.Minute {
		return
	}
	from, to, text := tw, ap, s.stopped.callsign+" went around, request release of departures"
	switch {
	case aiTower:
		if past < 8*time.Second {
			return
		}
	case past < 90*time.Second || !s.clearOfTower() && past < 4*time.Minute:
		return
	default:
		from, to, text = ap, tw, "automatic releases are restored"
	}
	_, _ = s.Board.Ring(from, to, coord.TopicRelease, s.stopped.callsign, text, s.Now())
}

// releaseAnswer is what an AI controller says to a call about releases.
func (s *Session) releaseAnswer(c *coord.Call) (outcome, text string) {
	switch {
	case c.From == s.radarPosition():
		return "noted", "roger"
	case s.Stopped() && !s.clearOfTower():
		return "denied", "hold for release, I do not have " + s.stopped.callsign + " yet"
	}
	return "approved", "released, automatic releases are restored"
}

// released follows a call about releases that has ended.
func (s *Session) released(c *coord.Call) {
	if c != nil && c.Topic == coord.TopicRelease && s.Stopped() && (c.From == s.radarPosition() || c.Outcome == "approved") {
		s.restore()
	}
}

func (s *Session) restore() {
	s.log("coordination.releases", event.SourceSim, "", s.stopped.callsign, map[string]string{"state": "automatic"})
	s.stopped = releases{}
}
