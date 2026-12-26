// Package fpl is about flight plans: what is in one, how it is amended, and
// what is wrong with it. It knows nothing of the simulation. What it says
// about a plan follows from the plan, the procedures of the facility and the
// order's rules, and a plan can be right in more than one way.
package fpl

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mmp/vice/atc/facility"
)

// Plan is a flight plan as a controller sees it.
type Plan struct {
	Callsign string `json:"cs"`
	Rules    string `json:"rules"` // IFR or VFR
	Type     string `json:"type"`
	Equip    string `json:"equip"` // the suffix, such as L
	From     string `json:"from"`
	To       string `json:"to"`
	Cruise   int    `json:"cruise"`  // feet
	Initial  int    `json:"initial"` // what it is cleared to at first
	SID      string `json:"sid"`
	Route    string `json:"route"` // after the departure procedure
	Squawk   string `json:"sq"`
	Remarks  string `json:"remarks,omitempty"`
	Pattern  bool   `json:"pattern,omitempty"` // VFR that stays at the airport
}

// Facts are what is known about a flight and its surroundings.
type Facts struct {
	Class   string // jet, turboprop or other; "" if not known
	Ceiling int    // of the type, 0 if not known
	Course  int    // magnetic from the origin to the destination, 0 if not known
	Known   func(fix string) bool
	Codes   []string // beacon codes that others have
	Local   *facility.Local
}

// Issue is something wrong with a plan. Rule is in the policy register.
type Issue struct {
	Field string `json:"field"`
	Code  string `json:"code"` // stable, for programs
	Text  string `json:"text"`
	Rule  string `json:"rule"`
}

// Fields can be amended.
var Fields = []string{"rules", "type", "equip", "to", "cruise", "initial", "sid", "route", "sq", "remarks", "pattern"}

// The equipment suffixes (7110.65 table 2-3-10): whether the aircraft can fly
// area navigation, and whether it is approved for reduced vertical separation.
var suffixes = map[string][2]bool{"H": {false, true}, "O": {false, true}, "W": {false, true}, "Z": {true, true}, "L": {true, true},
	"X": {}, "T": {}, "U": {}, "D": {}, "B": {}, "A": {}, "M": {}, "N": {}, "P": {},
	"Y": {true, false}, "C": {true, false}, "I": {true, false}, "V": {true, false}, "S": {true, false}, "G": {true, false}}

// RNAV and RVSM read an equipment suffix.
func RNAV(equip string) bool { return suffixes[equip][0] }
func RVSM(equip string) bool { return suffixes[equip][1] }

var (
	airway = regexp.MustCompile(`^(J|V|Q|T|A|B|G|R|L|M|Y|AR|BR|RTE|UL|UM|UN)\d{1,4}[A-Z]?$`)
	fix    = regexp.MustCompile(`^([A-Z]{2,5}|K[A-Z0-9]{3,4}[A-Z]?|\d{4}[NS]\d{5}[EW]|[A-Z]{3}\d{6})$`)
	proc   = regexp.MustCompile(`^[A-Z]{3,6}\d$`)
	apt    = regexp.MustCompile(`^[A-Z0-9]{3,4}$`)
	code   = regexp.MustCompile(`^[0-7]{4}$`)
)

// Element says what a part of a route is: airway, fix, procedure, direct, or
// "" for nothing that could be in one.
func Element(tok string) string {
	switch {
	case tok == "DCT":
		return "direct"
	case airway.MatchString(tok):
		return "airway"
	case proc.MatchString(tok):
		return "procedure"
	case fix.MatchString(tok):
		return "fix"
	}
	return ""
}

// First is the first fix of the route after the departure procedure.
func (p Plan) First() string {
	for _, t := range strings.Fields(p.Route) {
		if t != "DCT" {
			return t
		}
	}
	return ""
}

// Set changes one field, given as text. A value that could not be one of the
// field is refused.
func (p Plan) Set(field, v string) (Plan, error) {
	v = strings.ToUpper(strings.Join(strings.Fields(v), " "))
	feet := func() (int, error) {
		t := strings.TrimPrefix(v, "FL")
		n, err := strconv.Atoi(t)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("%q is not an altitude", v)
		}
		if n < 1000 { // flight levels and altitudes are filed in hundreds
			n *= 100
		}
		if n > 60000 || n%100 != 0 {
			return 0, fmt.Errorf("%q is not an altitude", v)
		}
		return n, nil
	}
	var err error
	switch field {
	case "rules":
		if v != "IFR" && v != "VFR" {
			return p, fmt.Errorf("flight rules are IFR or VFR")
		}
		p.Rules = v
	case "type":
		if !apt.MatchString(v) && (len(v) != 2 || Element(v) == "") {
			return p, fmt.Errorf("%q is not an aircraft type", v)
		}
		p.Type = v
	case "equip":
		v = strings.TrimPrefix(v, "/")
		if _, ok := suffixes[v]; !ok {
			return p, fmt.Errorf("%q is not an equipment suffix", v)
		}
		p.Equip = v
	case "to":
		if !apt.MatchString(v) {
			return p, fmt.Errorf("%q is not an airport", v)
		}
		p.To = v
	case "cruise":
		p.Cruise, err = feet()
	case "initial":
		p.Initial, err = feet()
	case "sid":
		if v != "" && Element(v) != "procedure" {
			return p, fmt.Errorf("%q is not a departure procedure", v)
		}
		p.SID = v
	case "route":
		for _, t := range strings.Fields(v) {
			if Element(t) == "" {
				return p, fmt.Errorf("%q cannot be part of a route", t)
			}
		}
		p.Route = v
	case "sq":
		if !code.MatchString(v) {
			return p, fmt.Errorf("a beacon code has four digits from 0 to 7")
		}
		p.Squawk = v
	case "remarks":
		if len(v) > 200 {
			return p, fmt.Errorf("remarks have up to 200 characters")
		}
		p.Remarks = v
	case "pattern":
		p.Pattern = v == "YES" || v == "TRUE"
	default:
		return p, fmt.Errorf("a flight plan has no field %q", field)
	}
	return p, err
}

// Get gives a field as text, the way that Set takes it.
func (p Plan) Get(field string) string {
	n := func(x int) string {
		if x == 0 {
			return ""
		}
		return strconv.Itoa(x)
	}
	switch field {
	case "rules":
		return p.Rules
	case "type":
		return p.Type
	case "equip":
		return p.Equip
	case "to":
		return p.To
	case "cruise":
		return n(p.Cruise)
	case "initial":
		return n(p.Initial)
	case "sid":
		return p.SID
	case "route":
		return p.Route
	case "sq":
		return p.Squawk
	case "remarks":
		return p.Remarks
	case "pattern":
		if p.Pattern {
			return "YES"
		}
	}
	return ""
}

// Eastbound reports whether a course has the odd altitudes.
func Eastbound(course int) bool { return (course+360)%360 < 180 }

// Direction reports whether a cruising altitude suits a course. The table is
// that of 7110.65 4-5-2; within 10 degrees of where the halves meet either is
// taken, since a course is not a route.
func Direction(alt, course int, vfr bool) bool {
	if alt == 0 || course == 0 {
		return true
	}
	c := (course + 360) % 360
	if c < 10 || c > 350 || c > 170 && c < 190 {
		return true
	}
	odd := (alt/1000)%2 == 1
	switch {
	case vfr:
		if alt < 3500 {
			return true
		}
		return alt%1000 == 500 && odd == Eastbound(c)
	case alt > 41000: // every other odd level: 430 west, 450 east
		if alt%1000 != 0 || !odd {
			return false
		}
		return ((alt/1000-41)%4 == 0) == Eastbound(c)
	}
	return alt%1000 == 0 && odd == Eastbound(c)
}

// Side is which departure controller a flight goes to.
func Side(p Plan, f Facts) string {
	s := f.Local.SID(p.SID)
	if s != nil && s.Side != "course" {
		return s.Side
	}
	if f.Local != nil {
		for _, g := range f.Local.Gates {
			if g.Fix == p.First() {
				return g.Side
			}
		}
	}
	if f.Course > 0 && f.Course >= 55 && f.Course < 230 { // as on the charts of these procedures
		return "south"
	}
	return "north"
}

// Fitting lists the departure procedures that would do for a plan.
func Fitting(p Plan, f Facts) []facility.SID {
	if f.Local == nil {
		return nil
	}
	var out []facility.SID
	for _, s := range f.Local.SIDs {
		if s.Fits(f.Class) && (!s.RNAV || RNAV(p.Equip)) && (s.Vectors || slices.Contains(s.Exits, p.First())) {
			out = append(out, s)
		}
	}
	return out
}

// Check lists what is wrong with a plan. It is empty for one that can be
// cleared as it is.
func Check(p Plan, f Facts) []Issue {
	var out []Issue
	add := func(field, code, rule, format string, a ...any) {
		out = append(out, Issue{field, code, fmt.Sprintf(format, a...), rule})
	}
	const items, local, vfr = "ifr-clearance", "vzdc-rdu-clearance", "vzdc-rdu-vfr"
	if p.Squawk == "" {
		add("sq", "no_code", items, "no beacon code is assigned")
	} else if slices.Contains([]string{"1200", "0000", "7500", "7600", "7700", "7777"}, p.Squawk) {
		add("sq", "reserved_code", items, "%s is not a code for a flight plan", p.Squawk)
	} else if slices.Contains(f.Codes, p.Squawk) {
		add("sq", "same_code", items, "another flight has %s", p.Squawk)
	}
	if p.Rules == "VFR" {
		if p.Pattern {
			return out
		}
		if p.To == "" {
			add("to", "no_destination", vfr, "flight following needs a destination")
		}
		if p.Type == "" {
			add("type", "no_type", vfr, "flight following needs an aircraft type")
		}
		if p.Cruise == 0 {
			add("cruise", "no_altitude", vfr, "flight following needs the altitude it wants")
		} else if !Direction(p.Cruise, f.Course, true) {
			add("cruise", "direction", "vfr-altitude", "%d is not a VFR cruising altitude on a course of %03d", p.Cruise, f.Course)
		}
		initial(p, f, add, vfr)
		return out
	}
	toks := strings.Fields(p.Route)
	if len(toks) == 0 {
		add("route", "no_route", items, "no route is filed")
	}
	for i, t := range toks {
		switch k := Element(t); {
		case k == "":
			add("route", "element", items, "%s cannot be part of a route", t)
		case k == "airway" && (i == 0 || i == len(toks)-1 || Element(toks[i-1]) == "airway" || Element(toks[i-1]) == "direct"):
			add("route", "airway", items, "airway %s has no fix to join or leave it at", t)
		case k == "fix" && f.Known != nil && !f.Known(t):
			add("route", "unknown_fix", items, "%s is not a known fix", t)
		}
	}
	if l := f.Local; l != nil {
		s := l.SID(p.SID)
		switch {
		case p.SID == "":
			if len(Fitting(p, f)) > 0 {
				add("sid", "no_sid", local, "no departure procedure is assigned, and there is one for this route")
			}
		case s == nil:
			if o := l.Older(p.SID); o != nil {
				add("sid", "old_sid", local, "%s is not in force; the present one is %s", p.SID, o.ID)
			} else {
				add("sid", "unknown_sid", local, "%s is not a procedure of this airport", p.SID)
			}
		default:
			if !s.Fits(f.Class) {
				add("sid", "class", local, "%s is for %s aircraft only", s.ID, strings.Join(s.Classes, " and "))
			}
			if s.RNAV && !RNAV(p.Equip) {
				add("sid", "rnav", local, "%s is an RNAV procedure and the aircraft is filed as /%s, without RNAV", s.ID, p.Equip)
			}
			if first := p.First(); !s.Vectors && first != "" && !slices.Contains(s.Exits, first) {
				add("sid", "transition", local, "%s leads to %s, and the route goes on at %s", s.ID, strings.Join(s.Exits, " or "), first)
			}
		}
		initial(p, f, add, local)
	}
	switch {
	case p.Cruise == 0:
		add("cruise", "no_altitude", items, "no cruising altitude is filed")
	case f.Ceiling > 0 && p.Cruise > f.Ceiling:
		add("cruise", "ceiling", items, "a %s does not climb to %d", p.Type, p.Cruise)
	case p.Cruise >= 29000 && p.Cruise <= 41000 && !RVSM(p.Equip):
		add("cruise", "rvsm", "rvsm", "FL%d needs an aircraft approved for reduced vertical separation, and /%s is not", p.Cruise/100, p.Equip)
	case !Direction(p.Cruise, f.Course, false):
		add("cruise", "direction", "flight-direction", "%d is an altitude for the other direction; the course is %03d", p.Cruise, f.Course)
	}
	return out
}

func initial(p Plan, f Facts, add func(field, code, rule, format string, a ...any), rule string) {
	if f.Local == nil || f.Class == "" {
		return
	}
	want := f.Local.Initial[f.Class]
	if p.Rules == "VFR" {
		if p.Initial == 0 || p.Initial > want {
			add("initial", "initial", rule, "a VFR %s departure stays at or below %d", noun(f.Class), want)
		}
		return
	}
	if p.Initial != want {
		add("initial", "initial", rule, "the initial altitude for a %s is %d, not %d", noun(f.Class), want, p.Initial)
	}
}

func noun(class string) string {
	if class == "other" {
		return "piston aircraft"
	}
	return class
}

// Change is one field of an amendment.
type Change struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// Diff lists what differs between two plans.
func Diff(a, b Plan) []Change {
	var cs []Change
	for _, f := range Fields {
		if x, y := a.Get(f), b.Get(f); x != y {
			cs = append(cs, Change{f, x, y})
		}
	}
	return cs
}
