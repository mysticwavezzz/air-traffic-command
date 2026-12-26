package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/fpl"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
)

// Where the local procedures have a list of departure headings, the tower
// assigns one with the takeoff clearance, and the aircraft flies it.

// TakeoffHeadings returns what a departure may be given; 0 is runway heading.
// It is empty where the tower gives none or the list does not cover the runway.
func (s *Session) TakeoffHeadings(f *Flight) []int {
	l := s.F.Local()
	if l == nil || f == nil || f.Filed.Rules == "VFR" {
		return nil
	}
	for _, fl := range s.F.Flows {
		if !slices.Contains(fl.Departures, f.Runway) {
			continue
		}
		x := s.PlanFacts(f)
		c := l.Headings[fl.ID][x.Class]
		if c == nil {
			c = l.Headings[fl.ID]["other"]
		}
		return c[fpl.Side(s.Plan(f), x)]
	}
	return nil
}

// HeadingText is how one is written.
func HeadingText(h int) string {
	if h == 0 {
		return "runway heading"
	}
	return fmt.Sprintf("%03d", h)
}

func (s *Session) withHeading(f *Flight, o order.Order) order.Order {
	if hs := s.TakeoffHeadings(f); len(hs) > 0 {
		if o.Heading = hs[0]; hs[0] == 0 {
			o.Text = order.RunwayHeading
		}
	}
	return o
}

func (s *Session) reviewHeading(f *Flight, o order.Order) []policy.Finding {
	hs := s.TakeoffHeadings(f)
	if len(hs) == 0 {
		return nil
	}
	var ts []string
	for _, h := range hs {
		ts = append(ts, HeadingText(h))
	}
	want := strings.Join(ts, " or ")
	switch {
	case o.Heading == 0 && o.Text != order.RunwayHeading:
		return []policy.Finding{{Rule: "vzdc-rdu-tower", Severity: policy.Minor, Text: "takeoff clearance without a heading; " + want + " is the standard here"}}
	case !slices.Contains(hs, o.Heading):
		return []policy.Finding{{Rule: "vzdc-rdu-tower", Severity: policy.Minor, Text: fmt.Sprintf("departure heading %s; %s is the standard for this one, and anything else is agreed with departure control", HeadingText(o.Heading), want)}}
	}
	return nil
}

// turns has a departure take up its heading once it has climbed enough.
func (s *Session) turns(f *Flight, t Target) {
	if f.Turned || f.Turn == 0 || !t.Airborne || t.Altitude < s.F.ElevationFt+500 {
		return
	}
	f.Turned = true
	if _, err := s.Air.Radar(f.Callsign, fmt.Sprintf("H%03d", f.Turn)); err != nil {
		s.log("error", event.SourceSystem, "", f.Callsign, map[string]string{"what": "departure heading", "error": err.Error()})
	}
}
