package policy

import (
	"fmt"
	"slices"
	"time"
)

// RuleSet is the version of the rules and of how they are checked. It goes
// into every shift, so that a review can say what somebody was held to. It
// changes when a rule, its source or a check does.
const RuleSet = "2026-12-26.2"

// Observability is how much of a rule the simulation can see.
type Observability string

const (
	Observed    Observability = "observed"
	Partial     Observability = "partial"      // the check is narrower than the rule
	NotObserved Observability = "not_observed" // nobody is graded by it
)

// check is what the simulation looks at for a rule, and the test that shows
// it, if there is one of its own.
type check struct{ sees, test string }

var checks = map[string]check{
	"vehicle-runway":      {"who is on the runway and the next arrival when a vehicle is sent, and whether the tower agreed", "TestPlayerWorksAVehicle"},
	"flow-time":           {"the time of the takeoff clearance against the time that was assigned", ""},
	"taxi-route":          {"whether a taxi clearance has a route", ""},
	"cross-explicit":      {"the runways a crew may cross; without a clearance it stops", "TestFixtureHoldUntilAuthorized"},
	"cross-traffic":       {"arrivals by their time to the runway, and departures on their roll", "TestRunwayChecks"},
	"readback":            {"what was read back wrongly, and whether it was corrected", ""},
	"readback-hold-short": {"whether a runway was in what was read back wrongly", ""},
	"luaw":                {"who is lined up, and arrivals to the runway", "TestRunwayChecks"},
	"luaw-combined":       {"who works which position", ""},
	"same-runway-dep":     {"the aircraft ahead, its category and its distance", "TestRunwayChecks"},
	"same-runway-arr":     {"who is on the runway, and arrivals to it", "TestMistakesAreFoundNotHidden"},
	"wake-dep":            {"the wake categories and the time since the roll ahead", "TestWakeByDate"},
	"takeoff-phrase":      {"the runway in the clearance; without one the crew asks", ""},
	"landing-clearance":   {"who is lined up on the runway", "TestRunwayChecks"},
	"handoff":             {"when the next controller accepted, and where the aircraft was", "TestFixtureTwoStageHandoff"},
	"sector-boundary":     {"the outline and the altitudes of the sectors", "TestSplitSectors"},
	"handoff-first":       {"when the next sector accepted, and when the crew was told", "TestSplitSectors"},
	"comm-transfer":       {"whom the crew was told to call; without it the crew asks", ""},
	"relief":              {"the items of the briefing", "TestReliefNeedsTheWholeBriefing"},
	"ifr-clearance":       {"the items of the clearance against the flight plan", ""},
	"flight-direction":    {"the cruising altitude in the flight plan against the course to the destination; near north and south either is taken", "TestCheck"},
	"rvsm":                {"the equipment suffix against the cruising altitude", "TestCheck"},
	"vfr-altitude":        {"the altitude in a VFR flight plan against the course to its destination", "TestCheck"},
	"vzdc-rdu-clearance":  {"the procedure, its transition, who may fly it and the first altitude, in the flight plan and the clearance", "TestPlanCases"},
	"vzdc-rdu-vfr":        {"the code, altitude and frequency a VFR departure is given, and its flight plan", "TestPlanCases"},
	"vzdc-rdu-release":    {"takeoff clearances between a go-around and the next release", "TestReleasesAtRaleigh"},
	"radar-separation":    {"the distance and height between aircraft on radar, and their courses", "TestSuccessiveDepartures"},
	"combining":           {"who works which position, and how many aircraft there are", ""},
	"rest":                {"the schedule, which is made to keep to it", "TestPeople"},
	"vzdc-ric-release":    {"takeoff clearances between a go-around and the next release", "TestReleases"},
	"active-runway":       {"the reported wind", ""},
	"atis":                {"the letter a crew said it has, when it is cleared to taxi", "TestInformation"},
}

// Observability returns how much of the rule the simulation sees, and what
// it looks at.
func (r Rule) Observability() (Observability, string) {
	switch c := checks[r.ID]; {
	case !r.Enforced:
		return NotObserved, ""
	case r.Status == Simplified:
		return Partial, c.sees
	default:
		return Observed, c.sees
	}
}

// was has the paragraphs that had another number in the editions before
// December 24, 2026.
var was = map[string]string{"combining": "2-6-5", "luaw-combined": "2-6-5", "rest": "2-6-7", "relief": "2-1-24"}

// editions lists the editions of a publication that were read, newest first.
var editions = map[string][]string{order65: {"7110.65CC", "7110.65BB"}, order7210: {"7210.3FF", "7210.3EE"}}

// source returns the edition with an ID.
func source(id string) *Source {
	if i := slices.IndexFunc(Sources, func(s Source) bool { return s.ID == id }); i >= 0 {
		return &Sources[i]
	}
	return nil
}

// On returns the rule as it stood on a date, with the edition and paragraph
// it was in. ok is false if there was no such rule then, as far as is known;
// why says so.
func (r Rule) On(at time.Time) (as Rule, ok bool, why string) {
	for i, id := range editions[r.Source] {
		s := source(id)
		if in, _ := s.InForce(at); !in {
			continue
		}
		r.Edition, r.URL = s.Edition+", effective "+s.Effective.Format(time.DateOnly), s.URL
		if sec := was[r.ID]; i > 0 && sec != "" {
			r.Section = sec
		}
		return r, true, ""
	}
	if s := SourceOf(r); s != nil {
		ok, why = s.InForce(at)
	}
	return r, ok, why
}

// Graded reports whether somebody may be held to a rule on a date, in a mode
// and at a facility: its text was read, it was in force and the simulation
// sees what it is about. Otherwise it says why not.
func Graded(id string, at time.Time, m Mode, facility string) (bool, string) {
	r := ByID(id)
	if r == nil {
		return false, "there is no such rule"
	}
	if !r.Gradable() {
		return false, "its source was not read"
	}
	if o, _ := r.Observability(); o == NotObserved {
		return false, "the simulation does not check it"
	}
	if len(r.Modes) > 0 && !slices.Contains(r.Modes, m) {
		return false, "it does not apply in this career"
	}
	if s := SourceOf(*r); s != nil && len(s.Facilities) > 0 && !slices.Contains(s.Facilities, facility) {
		return false, "it does not apply at this facility"
	}
	if _, ok, why := r.On(at); !ok {
		return false, why
	}
	return true, ""
}

// Snapshot is what applies in a mode, at a facility, on a date.
type Snapshot struct {
	Mode     Mode      `json:"mode"`
	Facility string    `json:"facility"`
	On       time.Time `json:"on"`
	From     time.Time `json:"from"` // since when it has been so
	Revision string    `json:"revision"`
	Graded   []string  `json:"graded"`   // rules that somebody is held to
	Ungraded []Reason  `json:"ungraded"` // and those that are for reading only
}

type Reason struct {
	Rule string `json:"rule"`
	Why  string `json:"why"`
}

// At returns the snapshot for a mode, facility and date.
func At(m Mode, facility string, on time.Time) Snapshot {
	s := Snapshot{Mode: m, Facility: facility, On: on, Revision: RuleSet, Graded: []string{}, Ungraded: []Reason{}}
	for _, r := range Rules {
		if ok, why := Graded(r.ID, on, m, facility); ok {
			s.Graded = append(s.Graded, r.ID)
		} else {
			s.Ungraded = append(s.Ungraded, Reason{r.ID, why})
		}
	}
	for _, x := range Applying(m, facility) {
		if ok, _ := x.InForce(on); ok && x.Effective.After(s.From) {
			s.From = x.Effective
		}
	}
	return s
}

func (s Snapshot) String() string {
	return fmt.Sprintf("rule set %s, in force since %s", s.Revision, s.From.Format("January 2, 2006"))
}
