package main

import (
	"fmt"
	"math"

	"github.com/mmp/vice/atc/facility"
)

// sketch says what cannot be had from the published data of an airport: what
// it is called on the radio, on which side of its runway the terminal is, and
// which of VICE's airspaces surrounds it. The rest is laid out by rule.
type sketch struct {
	Facility string `json:"facility"`
	Call     string `json:"call"`   // Norfolk, as in Norfolk Tower
	Prefix   string `json:"prefix"` // of its positions
	// Side is where the terminal is, seen in the direction of the runway
	// with the lower number: left or right.
	Side     string            `json:"side"`
	Approach map[string]string `json:"approach"` // id, name and the use of its frequency
	Center   string            `json:"center"`
	Stands   map[string]int    `json:"stands"` // by area
	Airspace facility.Airspace `json:"airspace"`
}

const feetPerNM = 6076.115

// Distances from the centerline, in feet: the hold lines and the parallel
// taxiway of a runway for airliners (AC 150/5300-13), then the apron.
const (
	holdAt, taxiAt, laneAt, standAt = 280, 400, 720, 930
	standGap                        = 190
)

func (k sketch) build(apt, frq string) (*facility.Facility, error) {
	f, err := published(k.Facility, apt, frq)
	if err != nil {
		return nil, err
	}
	if len(f.Runways) != 1 {
		return nil, fmt.Errorf("%s has %d runways; a field with more than one needs a digitized diagram", f.ID, len(f.Runways))
	}
	f.Notice = "SIMULATION ONLY. NOT FOR NAVIGATION. The runway and the frequencies are published. The taxiways and stands are made up."
	f.Sources = append(f.Sources, facility.Source{ID: "sketch", Title: "Layout by rule", License: "project",
		Covers: "every taxiway, hold line, stand and taxiway name", Verification: facility.Approximate})
	f.Airspace = k.Airspace

	rw := &f.Runways[0]
	a, b := rw.Ends[0], rw.Ends[1]
	cos := math.Cos(a.Lat * math.Pi / 180)
	dx, dy := (b.Lon-a.Lon)*60*feetPerNM*cos, (b.Lat-a.Lat)*60*feetPerNM
	long := math.Hypot(dx, dy)
	ux, uy := dx/long, dy/long
	vx, vy := uy, -ux // to the right
	if k.Side == "left" {
		vx, vy = -vx, -vy
	}
	add := func(id, kind string, u, v float64, area, label string) {
		x, y := u*ux+v*vx, u*uy+v*vy
		f.Nodes = append(f.Nodes, facility.Node{ID: id, Kind: kind, Area: area, Label: label, Lat: a.Lat + y/(60*feetPerNM), Lon: a.Lon + x/(60*feetPerNM*cos)})
	}
	join := func(from, to, kind, name string, protects ...string) {
		f.Edges = append(f.Edges, facility.Edge{From: from, To: to, Kind: kind, Name: name, Protects: protects})
	}
	n := max(3, int(math.Round(long/1700))+1) // connectors
	for i := range n {
		u, name := long*float64(i)/float64(n-1), fmt.Sprintf("A%d", i+1)
		run, hold, taxi := "R_"+name, "H_"+name, "A_"+name
		add(run, facility.KindRunway, u, 0, "", "")
		add(hold, facility.KindHold, u, holdAt, "", "")
		add(taxi, "junction", u, taxiAt, "", "")
		rw.Nodes = append(rw.Nodes, run)
		join(run, hold, facility.EdgeProtected, name, rw.ID)
		join(hold, taxi, facility.EdgeTaxiway, name)
		if i > 0 {
			last := fmt.Sprintf("A%d", i)
			join("R_"+last, run, facility.EdgeRunway, "", rw.ID)
			join("A_"+last, taxi, facility.EdgeTaxiway, "A")
		}
	}
	rw.Ends[0].Node, rw.Ends[1].Node = rw.Nodes[0], rw.Nodes[n-1]

	// The apron: a lane along the taxiway, with stands on its far side and
	// two or more ways out.
	total := 0
	for _, area := range []string{"terminal", "cargo", "ga"} {
		total += k.Stands[area]
	}
	if total == 0 || float64(total)*standGap > long {
		return nil, fmt.Errorf("%d stands do not fit along %.0f feet", total, long)
	}
	u, prev, i := long/2-float64(total)*standGap/2, "", 0
	for _, area := range []string{"terminal", "cargo", "ga"} {
		for j := range k.Stands[area] {
			lane, stand := fmt.Sprintf("L%d", i+1), fmt.Sprintf("%c%d", area[0]-'a'+'A', j+1)
			add(lane, "junction", u, laneAt, "", "")
			title := map[string]string{"terminal": "Terminal stand", "cargo": "Cargo stand", "ga": "General aviation stand"}[area]
			add(stand, facility.KindParking, u, standAt, area, fmt.Sprintf("%s %d", title, j+1))
			join(stand, lane, facility.EdgeRamp, "")
			if prev != "" {
				join(prev, lane, facility.EdgeRamp, "")
			}
			if i%6 == 2 || i == total-1 && total < 3 {
				near := int(math.Round(u / long * float64(n-1)))
				join(lane, fmt.Sprintf("A_A%d", near+1), facility.EdgeRamp, "")
			}
			u, prev, i = u+standGap, lane, i+1
		}
	}

	f.Flows = []facility.Flow{{ID: "low", Departures: []string{a.ID}, Arrivals: []string{a.ID}}, {ID: "high", Departures: []string{b.ID}, Arrivals: []string{b.ID}}}
	for _, p := range []facility.Position{
		{ID: k.Prefix + "_DEL", Kind: "delivery", RadioName: k.Call + " Clearance", Frequency: f.pick("CD PRE TAXI CLNC")},
		{ID: k.Prefix + "_GND", Kind: "ground", RadioName: k.Call + " Ground", Frequency: f.pick("GND/P")},
		{ID: k.Prefix + "_TWR", Kind: "tower", RadioName: k.Call + " Tower", Frequency: f.pick("LCL/P")},
		{ID: k.Approach["id"], Kind: "approach", RadioName: k.Approach["name"], Frequency: f.pick(k.Approach["use"])},
	} {
		if p.Verified = p.Frequency != ""; !p.Verified {
			if p.Kind == "delivery" {
				continue // ground does its work
			}
			return nil, fmt.Errorf("no published frequency for %s", p.ID)
		}
		f.Positions = append(f.Positions, p)
	}
	f.Positions = append(f.Positions, facility.Position{ID: "CTR", Kind: "center", RadioName: k.Center})
	return f.Facility, nil
}
