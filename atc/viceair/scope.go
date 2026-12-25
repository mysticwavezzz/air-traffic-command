package viceair

import (
	"fmt"
	"github.com/mmp/vice/sim"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/facility"
	av "github.com/mmp/vice/aviation"
	vmath "github.com/mmp/vice/math"
	"github.com/mmp/vice/util"
	"github.com/mmp/vice/videomaps"

	"github.com/mmp/vice/atc/engine"
)

// What a radar display shows beyond an engine.Target. Nothing here changes
// the simulation.

// Track is what the radar controller has written down about an aircraft.
type Track struct {
	Squawk    string `json:"squawk,omitempty"`
	Tracker   string `json:"tracker,omitempty"` // the sector that has the radar track
	Handoff   string `json:"handoff,omitempty"` // the sector it is offered to
	Mine      bool   `json:"mine,omitempty"`    // the track is the approach position's
	Offered   bool   `json:"offered,omitempty"` // to the approach position
	Exit      string `json:"exit,omitempty"`
	Cruise    int    `json:"cruise_ft,omitempty"`
	Altitude  int    `json:"assigned_ft,omitempty"`
	Heading   int    `json:"assigned_heading,omitempty"`
	Speed     int    `json:"assigned_kt,omitempty"`
	Direct    string `json:"direct,omitempty"` // the fix it flies to
	Expect    string `json:"expect,omitempty"` // an approach's name
	Cleared   bool   `json:"cleared,omitempty"`
	Scratch   string `json:"scratch,omitempty"`
	CallsUp   bool   `json:"called,omitempty"` // it has checked in
	Departure bool   `json:"departure,omitempty"`
}

// Tracks describes every aircraft in flight that has a flight plan.
func (a *Air) Tracks() map[string]Track {
	m := map[string]Track{}
	for cs, ac := range a.Sim.Aircraft {
		fp := a.radar.plan(ac)
		if ac.WaitingForLaunch || fp == nil {
			continue
		}
		t := Track{Squawk: fp.AssignedSquawk.String(), Tracker: string(fp.TrackingController), Handoff: string(fp.HandoffController),
			Mine: a.radar.ours(fp.TrackingController), Offered: a.radar.offered(ac.ADSBCallsign, fp), Exit: string(ac.Exit.Base()), Cruise: ac.CruiseAltitude,
			Cleared: ac.Nav.Approach.Cleared, Scratch: fp.Scratchpad, Departure: ac.DepartedHere()}
		if v := a.radar.known[string(cs)]; v != nil {
			t.CallsUp = v.called
		}
		if x := ac.Nav.Altitude.Assigned; x != nil {
			t.Altitude = int(*x)
		}
		if x := ac.Nav.Heading.Assigned; x != nil {
			t.Heading = int(math.Round(float64(*x)))
			if t.Heading <= 0 {
				t.Heading += 360
			}
		} else if len(ac.Nav.Waypoints) > 0 {
			t.Direct = strings.TrimPrefix(ac.Nav.Waypoints[0].Fix, "_")
			if !av.IsNamedFix(ac.Nav.Waypoints[0].Fix) {
				t.Direct = ""
			}
		}
		if x := ac.Nav.Speed.Assigned; x != nil && !x.IsMach {
			t.Speed = int(x.Range[0])
		}
		if x := ac.Nav.Approach.Assigned; x != nil {
			t.Expect = x.FullName
		}
		m[string(cs)] = t
	}
	return m
}

// Chart is what does not move on a radar display.
type Chart struct {
	Lat        float64    `json:"lat"`
	Lon        float64    `json:"lon"`
	Sector     string     `json:"sector"`
	Approaches []Approach `json:"approaches"`
	Maps       []MapName  `json:"maps"`
	Fixes      []Fix      `json:"fixes"`
	// Sectors are the ones of a center and those next to them.
	Sectors []Outline `json:"sectors,omitempty"`
}

// Outline is a sector as it is drawn. Position is who works it, if it is one
// of this facility.
type Outline struct {
	facility.Sector
	Position string `json:"position,omitempty"`
}

// Path lists the fixes that are left on an aircraft's way.
func (a *Air) Path(callsign string) []Fix {
	out := []Fix{}
	ac := a.Sim.Aircraft[av.ADSBCallsign(callsign)]
	if ac == nil {
		return out
	}
	for _, wp := range ac.Nav.AssignedWaypoints() {
		name := ""
		if named(wp.Fix) {
			name = wp.Fix
		}
		out = append(out, Fix{name, float64(wp.Location[1]), float64(wp.Location[0])})
	}
	return out
}

// Approach is one to the facility's airport. Straight holds the ones the
// AI controller uses.
type Approach struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Runway   string  `json:"runway"`
	Lat      float64 `json:"lat"` // of the threshold
	Lon      float64 `json:"lon"`
	Course   float64 `json:"course_true"`
	Straight bool    `json:"straight,omitempty"`
	Gate     string  `json:"gate,omitempty"`
	GateAt   float64 `json:"gate_nm,omitempty"`
}

// MapName names a video map.
type MapName struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	On    bool   `json:"on,omitempty"` // shown unless switched off
}

// Fix is a place with a name.
type Fix struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

// middle is where the radar display is centered.
func (a *Air) middle() vmath.Point2LL {
	if a.cfg.Lat != 0 {
		return vmath.Point2LL{float32(a.cfg.Lon), float32(a.cfg.Lat)}
	}
	return a.ap.Location
}

// Chart returns the radar position's approaches, fixes and maps.
func (a *Air) Chart() Chart {
	at, reach := a.middle(), float32(70)
	if a.cfg.Enroute {
		reach = 200
	}
	c := Chart{Lat: float64(at[1]), Lon: float64(at[0]), Sector: string(a.tcw), Approaches: []Approach{}, Fixes: []Fix{}, Maps: []MapName{}}
	fixes := map[string]vmath.Point2LL{}
	add := func(ws []av.Waypoint) {
		for _, w := range ws {
			if av.IsNamedFix(w.Fix) && !w.Location.IsZero() && vmath.NMDistance2LL(at, w.Location) < reach {
				fixes[w.Fix] = w.Location
			}
		}
	}
	for _, id := range util.SortedMapKeys(a.ap.Approaches) {
		if a.cfg.Enroute {
			break
		}
		ap := a.ap.Approaches[id]
		if ap.CirclingOnly {
			continue
		}
		x := Approach{ID: id, Name: ap.FullName, Runway: string(ap.Runway.Base()), Lat: float64(ap.Threshold[1]), Lon: float64(ap.Threshold[0]),
			Course: float64(vmath.Heading2LL(ap.Threshold, ap.OppositeThreshold))}
		if f := a.radar.finals[x.Runway]; f != nil && f.approach == id {
			x.Straight, x.Gate, x.GateAt = true, f.gate, f.gateAt
			for _, ws := range ap.Waypoints {
				add(ws)
			}
		}
		c.Approaches = append(c.Approaches, x)
	}
	for _, ac := range a.Sim.Aircraft {
		if a.cfg.Enroute || string(ac.DepartureAirport) == a.cfg.Airport || string(ac.ArrivalAirport) == a.cfg.Airport {
			add(ac.Nav.Waypoints)
		}
	}
	for _, name := range util.SortedMapKeys(fixes) {
		c.Fixes = append(c.Fixes, Fix{name, float64(fixes[name][1]), float64(fixes[name][0])})
	}
	if a.cfg.Enroute {
		for _, id := range util.SortedMapKeys(a.maps()) {
			c.Maps = append(c.Maps, MapName{id, a.maps()[id].Label, id == "SECTOR" || id == "ARTCC"})
		}
		return c
	}
	names, def, _ := a.Sim.State.VideoMapsForTCW(a.tcw)
	lib := a.maps()
	for _, n := range names {
		if m, ok := lib[n]; ok && !slices.ContainsFunc(c.Maps, func(o MapName) bool { return o.ID == n }) {
			c.Maps = append(c.Maps, MapName{n, m.Label, slices.Contains(def, n)})
		}
	}
	return c
}

func (a *Air) maps() map[string]videomaps.STARSMap {
	fa := &a.Sim.State.FacilityAdaptation
	file := fa.VideoMapFile
	for _, area := range util.SortedMapKeys(fa.Areas) {
		if ac := fa.Areas[area]; string(ac.DefaultAirport) == a.cfg.Airport && ac.VideoMapFile != "" {
			file = ac.VideoMapFile
		}
	}
	load.Lock()
	defer load.Unlock()
	if load.maps == nil {
		load.maps = map[string]map[string]videomaps.STARSMap{}
	}
	if load.maps[file] == nil {
		l, err := videomaps.LoadLibrary(util.GetResourcesFS(), file)
		if err != nil {
			a.lg.Errorf("%s: %v", file, err)
			return nil
		}
		if a.cfg.Enroute {
			l.Maps = centerMaps(l.ERAMMapGroups["MAIN"])
		}
		load.maps[file] = l.Maps
	}
	return load.maps[file]
}

// centerMaps makes video maps of a center's display. What it always shows
// comes in one piece there, and is taken apart by what the lines are: the
// sectors, the edge of the center, and so on.
func centerMaps(g videomaps.ERAMMapGroup) map[string]videomaps.STARSMap {
	ms := map[string]videomaps.STARSMap{}
	what := map[string]string{"SECTOR": "Sector boundaries", "ARTCC": "Center boundary", "APP CTL": "Approach control boundaries"}
	add := func(id, label string, l videomaps.Line) {
		m := ms[id]
		m.Name, m.Label = id, label
		m.Lines = append(m.Lines, l)
		ms[id] = m
	}
	for _, l := range g.BaseMap.Lines {
		if i := int(l.BCGIndex) - 1; i >= 0 && i < len(g.BCGNames) && what[g.BCGNames[i]] != "" {
			add(g.BCGNames[i], what[g.BCGNames[i]], l)
		}
	}
	names := map[string]string{"APP BNDRY": "Approach control boundaries", "J/Q AIRWAY": "High airways", "V/T AIRWAY": "Low airways",
		"ZDC SUA": "Special use airspace", "SHD STAR": "Arrivals, Dulles", "MTV STAR": "Arrivals, Washington", "CHP STAR": "Arrivals, Baltimore",
		"RDU STAR": "Arrivals, Raleigh", "CLT STAR": "Arrivals, Charlotte"}
	for _, m := range g.Maps {
		if n := names[m.Label()]; n != "" {
			for _, l := range m.Lines {
				add(m.Label(), n, l)
			}
		}
	}
	return ms
}

// Map returns the lines of a video map within a distance of the airport, as
// flat lists of latitude and longitude, or nil if there is no such map.
func (a *Air) Map(id string, within float64) [][]float64 {
	m, ok := a.maps()[id]
	if !ok {
		return nil
	}
	out := [][]float64{}
	for _, l := range m.Lines {
		var cur []float64
		near := false
		for _, p := range l.Points {
			cur = append(cur, math.Round(float64(p[1])*1e5)/1e5, math.Round(float64(p[0])*1e5)/1e5)
			near = near || float64(vmath.NMDistance2LL(a.middle(), p)) < within
		}
		if near && len(cur) >= 4 {
			out = append(out, cur)
		}
	}
	return out
}

// Exchange is what the AI radar controller told an aircraft, and its reply.
type Exchange struct {
	At       time.Time
	Callsign string
	Text     string
	Reply    string
}

// Exchanges returns the latest ones, newest last.
func (a *Air) Exchanges() []Exchange { return a.radar.said }

// Written returns how to write a reply that a pilot has spoken: speech has
// "heading one 95", which nobody wants to read. It affects nothing else.
func (a *Air) Written(spoken string) string {
	if w := a.written[spoken]; w != "" {
		return w
	}
	return spoken
}

// Name is what an aircraft is called on the radio.
func (a *Air) Name(callsign string) string {
	t := telephony(av.ADSBCallsign(callsign))
	if t == "" {
		return callsign
	}
	return engine.CallName(callsign, t)
}

// Words puts radar commands for an aircraft into the words a controller
// uses. Commands it has no words for are an error.
func (a *Air) Words(callsign, commands string) (string, error) {
	ac := a.Sim.Aircraft[av.ADSBCallsign(callsign)]
	if ac == nil {
		return "", fmt.Errorf("no aircraft %s on radar", callsign)
	}
	parts := []string{a.Name(callsign)}
	for _, c := range strings.Fields(commands) {
		if c == "FC" {
			parts = append(parts, "contact "+a.onto(ac))
			continue
		}
		w, err := a.word(ac.Altitude(), c)
		if err != nil {
			return "", err
		}
		parts = append(parts, w)
	}
	if len(parts) == 1 {
		return "", fmt.Errorf("no instruction")
	}
	return strings.Join(parts, ", "), nil
}

// onto names who an aircraft has been handed to, and the frequency.
func (a *Air) onto(ac *sim.Aircraft) string {
	if fp := a.radar.plan(ac); fp != nil && a.cfg.Enroute && !a.radar.ours(fp.TrackingController) {
		if c := a.Sim.State.Controllers[fp.TrackingController]; c != nil {
			name := c.RadioName
			if name == "" {
				name = a.cfg.Center
			}
			return name + " " + strings.TrimRight(c.Frequency.String(), "0")
		}
	}
	return a.cfg.Center
}

func (a *Air) word(altitude float32, c string) (string, error) {
	bad := fmt.Errorf("%q is not an instruction", c)
	switch c {
	case "":
		return "", bad
	case "TO":
		return "contact " + a.cfg.Tower, nil
	case "FC":
		return "contact " + a.cfg.Center, nil
	case "DVS":
		return "descend via the arrival", nil
	case "H":
		return "fly present heading", nil
	case "S":
		return "resume normal speed", nil
	case "GOA":
		return "go around", nil
	case "CAC":
		return "cancel approach clearance", nil
	case "SH":
		return "say heading", nil
	case "SA":
		return "say altitude", nil
	case "SI":
		return "say indicated airspeed", nil
	case "ID":
		return "ident", nil
	}
	rest := c[1:]
	n, err := strconv.Atoi(rest)
	number := err == nil && n >= 0
	name := func(id string) string {
		if ap := a.ap.Approaches[id]; ap != nil {
			return ap.FullName + " approach"
		}
		return ""
	}
	switch c[0] {
	case 'H', 'L', 'R':
		if number && len(rest) == 3 && n >= 1 && n <= 360 {
			return map[byte]string{'H': "fly", 'L': "turn left", 'R': "turn right"}[c[0]] + " heading " + rest, nil
		}
	case 'C', 'D':
		if number && n >= 10 && n <= 450 {
			verb := "descend"
			if float32(n*100) > altitude {
				verb = "climb"
			}
			return verb + " and maintain " + feet(n*100), nil
		}
		if c[0] == 'C' {
			for _, p := range []string{"CSI", "C"} {
				if id, ok := strings.CutPrefix(c, p); ok && name(id) != "" {
					return "cleared " + map[string]string{"CSI": "straight-in ", "C": ""}[p] + name(id), nil
				}
			}
			return "", bad
		}
		if len(rest) >= 3 && len(rest) <= 5 && strings.Trim(rest, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "" {
			return "proceed direct " + rest, nil
		}
	case 'S':
		if number && n >= 100 && n <= 350 {
			return fmt.Sprintf("maintain %d knots", n), nil
		}
	case 'E':
		if name(rest) != "" {
			return "expect " + name(rest), nil
		}
	case 'I':
		if ap := a.ap.Approaches[rest]; ap != nil {
			what := "final approach course"
			if ap.Type == av.ILSApproach {
				what = "localizer"
			}
			return "intercept the runway " + string(ap.Runway.Base()) + " " + what, nil
		}
	}
	return "", bad
}

func feet(n int) string {
	if n >= 18000 {
		return fmt.Sprintf("flight level %d", n/100)
	}
	return fmt.Sprintf("%d,%03d", n/1000, n%1000)
}

// Suggest says what the AI controller would do next at the radar position.
// It changes nothing.
func (a *Air) Suggest(mine func(callsign string) bool) *engine.Hint {
	r := a.radar
	r.mine = mine
	defer func() { r.mine = nil }()
	r.known = map[string]*vector{}
	for cs, v := range a.radar.known {
		c := *v
		r.known[cs] = &c
	}
	r.order = slices.Clone(r.order)
	r.finals = maps.Clone(r.finals)
	// Choosing also finds who is about to leave a center's sector, so it comes
	// first; what it notes is in the copy only.
	p := r.choose()
	if cs := r.leaving(); cs != "" {
		return &engine.Hint{Callsign: cs, HandOff: true}
	}
	if p == nil {
		return nil
	}
	h := &engine.Hint{Callsign: p.callsign, Commands: strings.Join(p.commands, " ")}
	var err error
	if h.Text, err = a.Words(h.Callsign, h.Commands); err != nil {
		return nil
	}
	return h
}

// restart has an arrival that went around begin again, once.
func (r *radar) restart() {
	for cs, v := range r.known {
		if ac := r.a.Sim.Aircraft[av.ADSBCallsign(cs)]; ac.Instructions.WentAround && v.cleared && !v.around {
			*v = vector{since: v.since, called: v.called, expect: v.expect, again: true, around: true, first: v.first}
		}
	}
}

// told keeps the notes right when a person gives the commands.
func (r *radar) told(callsign, commands string) {
	v := r.known[callsign]
	if v == nil {
		return
	}
	v.last, v.left = r.a.Now(), commands == "TO" || commands == "FC"
	for _, c := range strings.Fields(commands) {
		rest := c[1:]
		n, err := strconv.Atoi(rest)
		switch {
		case (c[0] == 'H' || c[0] == 'L' || c[0] == 'R') && err == nil:
			v.heading, v.direct, v.on, v.cleared = n, false, nil, false
		case (c[0] == 'C' || c[0] == 'D') && err == nil:
			v.alt = n * 100
		case c[0] == 'S' && err == nil:
			v.speed = n
		case c[0] == 'E' && r.a.ap.Approaches[rest] != nil:
			v.expect = rest
		case c == "DVS":
			v.via = true
		case c == "CAC":
			v.cleared = false
		case c[0] == 'C':
			for _, id := range util.SortedMapKeys(r.finals) {
				f := r.finals[id]
				if ap := r.a.ap.Approaches[strings.TrimPrefix(strings.TrimPrefix(c, "C"), "SI")]; ap != nil && string(ap.Runway.Base()) == f.runway {
					v.cleared, v.on = true, f
				}
			}
		case c[0] == 'D' && len(rest) >= 3:
			v.heading = 0
			if ac := r.a.Sim.Aircraft[av.ADSBCallsign(callsign)]; ac != nil && ac.DepartedHere() {
				v.course = true
			}
			for _, id := range util.SortedMapKeys(r.finals) {
				if r.finals[id].gate == rest {
					v.direct, v.on = true, r.finals[id]
				}
			}
		}
	}
}
