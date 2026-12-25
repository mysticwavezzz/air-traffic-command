package engine

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
)

// Whoever is in charge sees when one controller has more than one position
// can take, or when positions are open that nobody needs, and says so. It is
// a suggestion: nothing changes until somebody reconfigures.

const (
	muchWork   = 8                // aircraft of a controller with several positions
	littleWork = 2                // at a whole facility
	muchFor    = 2 * time.Minute  // how long it has to be like that
	littleFor  = 15 * time.Minute //
	sayAgain   = 10 * time.Minute // for the same thing
)

// Staffing is a change of the positions that whoever is in charge suggests.
type Staffing struct {
	Text    string         `json:"text"`
	Changes []coord.Change `json:"changes"`
	At      time.Time      `json:"at"`
}

// load counts the aircraft that each position works.
func (s *Session) load() map[string]int {
	n := map[string]int{}
	for _, at := range s.Board.Owners {
		n[at]++
	}
	return n
}

// staffing looks at who has how much to do.
func (s *Session) staffing() {
	if s.Cfg.Player == "" || len(s.Board.IDs()) < 2 {
		return
	}
	n, total := s.load(), 0
	for _, k := range n {
		total += k
	}
	var give string // the position to open
	var who string
	most := 0
	for _, id := range s.Board.IDs() {
		w := s.Board.Staff(id)
		if w == "" || w == who || w != s.Cfg.Player && !s.Cfg.InCharge {
			continue
		}
		ps, has := s.Board.Works(w), 0
		for _, p := range ps {
			has += n[p]
		}
		if len(ps) < 2 || has < muchWork || has <= most {
			continue
		}
		who, most = w, has
		if give = s.givesAway(ps, n); give == "" {
			who, most = "", 0
		}
	}
	now := s.Now()
	if give == "" {
		s.busySince = time.Time{}
	} else if s.busySince.IsZero() {
		s.busySince = now
	}
	if total > littleWork || s.calmSince.IsZero() {
		s.calmSince = now
	}
	var next *Staffing
	switch {
	case give != "" && now.Sub(s.busySince) >= muchFor:
		next = &Staffing{Text: fmt.Sprintf("There are %d aircraft for one controller at %d positions. %s should be opened.", most, len(s.Board.Works(who)), s.name(give)),
			Changes: []coord.Change{{Position: give, Staff: AI + give}}}
	case give == "" && s.Cfg.InCharge && now.Sub(s.calmSince) >= littleFor:
		// Delivery goes with ground, and nothing with the tower.
		d, g := s.position("delivery"), s.position("ground")
		if d != "" && g != "" && d != g && strings.HasPrefix(s.Board.Staff(d), AI) && s.Board.Positions[d].Into == "" && s.Board.Positions[g].Into == "" {
			next = &Staffing{Text: fmt.Sprintf("It is quiet. %s can be combined with %s.", s.name(d), s.name(g)), Changes: []coord.Change{{Position: d, Into: g}}}
		}
	}
	if next == nil {
		s.Suggested = nil
		return
	}
	if was := s.Suggested; was != nil && slices.Equal(was.Changes, next.Changes) && now.Sub(was.At) < sayAgain {
		return
	}
	next.At = now
	s.Suggested = next
	s.log("staffing.suggested", event.SourceSystem, "", next.Changes[0].Position, map[string]string{"text": next.Text})
}

// givesAway picks the position that somebody with several should be rid of.
// The tower stays, since nothing should be combined with it when it is busy;
// otherwise the busiest does. Of the rest the busiest goes, or ground before
// delivery.
func (s *Session) givesAway(ps []string, n map[string]int) string {
	keep := s.position("tower")
	if !slices.Contains(ps, keep) {
		keep = ps[0]
		for _, p := range ps {
			if n[p] > n[keep] {
				keep = p
			}
		}
	}
	best := ""
	for _, p := range slices.Backward(s.F.Positions) {
		if p.ID != keep && slices.Contains(ps, p.ID) && (best == "" || n[p.ID] > n[best]) {
			best = p.ID
		}
	}
	return best
}

func (s *Session) name(id string) string {
	for _, p := range s.F.Positions {
		if p.ID == id {
			return p.RadioName
		}
	}
	return id
}
