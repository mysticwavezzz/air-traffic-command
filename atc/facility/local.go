package facility

import (
	"encoding/json"
	"slices"
	"strings"

	atcres "github.com/mmp/vice/resources/atc"
)

// Local is what a facility's own procedures say about departures, as data. It
// is there only where they were read; Source is their entry in the policy
// package's register, and Procedures that of the charts, which hold for one
// cycle.
type Local struct {
	Facility    string            `json:"facility"`
	Cycle       string            `json:"cycle"`
	Effective   string            `json:"effective"`
	Until       string            `json:"until"`
	Source      string            `json:"source"`
	Procedures  string            `json:"procedures"`
	PDC         bool              `json:"pdc"` // clearances can go to the crew as text
	Expect      int               `json:"expect_minutes"`
	Initial     map[string]int    `json:"initial"`     // by class: jet, turboprop, other
	Frequencies map[string]string `json:"frequencies"` // of departure: north, south, and combined for when one controller has both
	SIDs        []SID             `json:"sids"`
	STARs       []string          `json:"stars"`
	Gates       []Gate            `json:"gates"`
	// Headings are what a takeoff clearance may have, by flow, class and side;
	// 0 is runway heading.
	Headings map[string]map[string]map[string][]int `json:"headings"`
}

// SID is a departure procedure that is in force.
type SID struct {
	ID      string   `json:"id"` // as in a flight plan
	Name    string   `json:"name"`
	RNAV    bool     `json:"rnav"`
	Exits   []string `json:"exits"` // where a route can go on from it
	Side    string   `json:"side"`  // north, south, or course if it depends
	Chart   string   `json:"chart"`
	Classes []string `json:"classes,omitempty"` // empty for all
	Vectors bool     `json:"vectors,omitempty"` // radar vectors to any fix
	Note    string   `json:"note,omitempty"`
}

type Gate struct {
	Fix  string `json:"fix"`
	Area string `json:"area"`
	Side string `json:"side"`
}

// Fits reports whether a class of aircraft may be given it.
func (s SID) Fits(class string) bool {
	return len(s.Classes) == 0 || class == "" || slices.Contains(s.Classes, class)
}

// SID finds one by its name in a flight plan.
func (l *Local) SID(id string) *SID {
	if l == nil {
		return nil
	}
	if i := slices.IndexFunc(l.SIDs, func(s SID) bool { return s.ID == id }); i >= 0 {
		return &l.SIDs[i]
	}
	return nil
}

// Older finds the procedure that id is another revision of.
func (l *Local) Older(id string) *SID {
	if l == nil {
		return nil
	}
	stem := strings.TrimRight(id, "0123456789")
	if i := slices.IndexFunc(l.SIDs, func(s SID) bool {
		return stem != "" && s.ID != id && strings.TrimRight(s.ID, "0123456789") == stem
	}); i >= 0 {
		return &l.SIDs[i]
	}
	return nil
}

// Local returns the facility's own procedures, or nil if none were read.
func (f *Facility) Local() *Local { return f.local }

func local(id string) *Local {
	b, err := atcres.FS.ReadFile("local/" + strings.ToLower(id) + ".json")
	if err != nil {
		return nil
	}
	l := &Local{}
	if err := json.Unmarshal(b, l); err != nil {
		panic(err) // it is part of the program
	}
	return l
}
