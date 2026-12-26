// atcimport builds a facility bundle from FAA NASR data and a digitized
// airport diagram.
//
//	atcimport -apt APT_CSV.zip -frq FRQ_CSV.zip -chart kric_taxi_chart.json -o kric.json
//
// If there is a kric_survey.json next to the diagram, the lines are taken
// from there; see scripts/survey.
//
// Without a digitized diagram it lays out a plain field around the published
// runway: a parallel taxiway, connectors and stands, all marked approximate.
//
//	atcimport -apt APT_CSV.zip -frq FRQ_CSV.zip -sketch korf_sketch.json -o korf.json
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/mmp/vice/atc/facility"
)

type chart struct {
	Schema   int    `json:"schema_version"`
	Facility string `json:"facility"`
	Chart    struct {
		ID, Title, URL, Effective, SHA256 string
	} `json:"chart"`
	Method      string                       `json:"method"`
	Calibration struct{ X, Y [2][2]float64 } `json:"calibration"`
	Nodes       []struct {
		ID, Kind, Label, Area string
		X                     float64
		Y                     *float64
		OnRunway              string `json:"on_runway"`
	} `json:"nodes"`
	Edges []struct {
		facility.Edge
		Course [][2]float64 `json:"course"` // where it bends
	} `json:"edges"`
	// Positions have the FAA's word for the use of their frequency, or, for
	// a radar position, the frequency; the scenario has the last word on it.
	Positions    []struct{ ID, Kind, Name, Use, Frequency string } `json:"positions"`
	Pavement     [][][2]float64                                    `json:"pavement"`
	Buildings    [][][2]float64                                    `json:"buildings"`
	Dependencies []facility.Dependency                             `json:"runway_dependencies"`
	Flows        []facility.Flow                                   `json:"flows"`
	HotSpots     []facility.HotSpot                                `json:"hot_spots"`
	Airspace     facility.Airspace                                 `json:"airspace"`
}

// survey is what scripts/survey found on an aerial photograph: where the
// painted lines are. Where there is one it takes the place of the lines read
// from the diagram.
type survey struct {
	Photograph facility.Source `json:"photograph"`
	Nodes      []struct {
		ID, Kind string
		X, Y     float64
	} `json:"nodes"`
	Labels  map[string]string   `json:"labels"`
	Runways map[string][]string `json:"runways"`
	Edges   []struct {
		facility.Edge
		Course  [][2]float64 `json:"course"`
		OnPaint float64      `json:"on_paint"`
	} `json:"edges"`
	Turns    [][]any `json:"turns"` // from, at, to, feet, seen
	Markings []struct {
		Purpose facility.Purpose `json:"purpose"`
		Line    [][2]float64     `json:"line"`
	} `json:"markings"`
	Pavement  [][][2]float64 `json:"pavement"`
	Buildings [][][2]float64 `json:"buildings"`
}

// apply puts the lines of a survey in place of those of the diagram.
func (v *survey) apply(f *facility.Facility, c *chart) error {
	at := func(p [2]float64) facility.LatLon {
		lat, lon := f.Unproject(facility.Point{X: p[0], Y: p[1]})
		return facility.LatLon{tenth(lat), tenth(lon)}
	}
	places := func(ps [][2]float64) (l []facility.LatLon) {
		for _, p := range ps {
			l = append(l, at(p))
		}
		return l
	}
	v.Photograph.Covers = "where taxiways, lines, hold bars, stands, pavement and buildings are"
	v.Photograph.Verification = facility.Surveyed
	f.Sources = slices.Insert(f.Sources, len(f.Sources)-1, v.Photograph)
	f.Nodes, f.Edges, f.Pavement, f.Buildings = nil, nil, nil, nil
	for _, n := range v.Nodes {
		p := at([2]float64{n.X, n.Y})
		node := facility.Node{ID: n.ID, Kind: n.Kind, Lat: p[0], Lon: p[1], Label: v.Labels[n.ID]}
		for _, o := range c.Nodes {
			if o.ID == n.ID {
				node.Label, node.Area = o.Label, o.Area
			}
		}
		f.Nodes = append(f.Nodes, node)
	}
	for i := range f.Runways {
		r := &f.Runways[i]
		if r.Nodes = v.Runways[r.ID]; len(r.Nodes) < 2 {
			return fmt.Errorf("the survey does not have runway %s", r.ID)
		}
		r.Ends[0].Node, r.Ends[1].Node = r.Nodes[0], r.Nodes[len(r.Nodes)-1]
	}
	for _, e := range v.Edges {
		e.Edge.Via, e.Edge.Seen = places(e.Course), e.OnPaint
		f.Edges = append(f.Edges, e.Edge)
	}
	for _, t := range v.Turns {
		if feet, seen := t[3].(float64), t[4].(float64); seen >= .6 {
			f.Turns = append(f.Turns, facility.Turn{From: t[0].(string), At: t[1].(string), To: t[2].(string), Feet: feet, Seen: seen})
		}
	}
	for _, m := range v.Markings {
		f.Painted = append(f.Painted, facility.Marking{Purpose: m.Purpose, Basis: facility.Surveyed, Places: places(m.Line)})
	}
	for _, r := range v.Pavement {
		f.Pavement = append(f.Pavement, places(r))
	}
	for _, r := range v.Buildings {
		f.Buildings = append(f.Buildings, places(r))
	}
	return nil
}

func main() {
	apt := flag.String("apt", "", "NASR APT_CSV.zip")
	frq := flag.String("frq", "", "NASR FRQ_CSV.zip")
	chartFile := flag.String("chart", "", "digitized airport diagram")
	sketchFile := flag.String("sketch", "", "what to call things at an airport without a digitized diagram")
	out := flag.String("o", "", "facility bundle to write")
	flag.Parse()
	if *apt == "" || *frq == "" || (*chartFile == "") == (*sketchFile == "") || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*apt, *frq, *chartFile, *sketchFile, *out); err != nil {
		fmt.Fprintln(os.Stderr, "atcimport:", err)
		os.Exit(1)
	}
}

func run(apt, frq, chartFile, sketchFile, out string) error {
	var f *facility.Facility
	var err error
	if chartFile != "" {
		var c chart
		if err := read(chartFile, &c); err != nil {
			return err
		}
		if f, err = build(c, apt, frq); err != nil {
			return err
		}
		if s := strings.Replace(chartFile, "_taxi_chart", "_survey", 1); s != chartFile {
			var v survey
			if err := read(s, &v); err == nil {
				err = v.apply(f, &c)
				if err != nil {
					return err
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	} else {
		var k sketch
		if err := read(sketchFile, &k); err != nil {
			return err
		}
		f, err = k.build(apt, frq)
	}
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	// Loading it back runs every lint check, so a bad bundle is never written.
	loaded, err := facility.Load(bytes.NewReader(b))
	if err != nil {
		return err
	}
	fmt.Printf("%s: %d nodes, %d edges, %d runways, %d stands, taxiways %s\n", loaded.ID, len(loaded.Nodes),
		len(loaded.Edges), len(loaded.Runways), len(loaded.Parking()), strings.Join(loaded.Taxiways(), " "))
	return os.WriteFile(out, append(b, '\n'), 0o644)
}

func read(file string, v any) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

// rows returns the records of a CSV in a NASR archive whose column has the
// given value, the archive's hash, and the effective date the records carry.
func rows(file, name, column, value string) ([]map[string]string, string, string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, "", "", err
	}
	sum := sha256.Sum256(data)
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, "", "", fmt.Errorf("%s: %w", file, err)
	}
	i := slices.IndexFunc(z.File, func(f *zip.File) bool { return path.Base(f.Name) == name })
	if i < 0 {
		return nil, "", "", fmt.Errorf("%s has no %s", file, name)
	}
	r, err := z.File[i].Open()
	if err != nil {
		return nil, "", "", err
	}
	defer r.Close()
	cr := csv.NewReader(r)
	head, err := cr.Read()
	if err != nil {
		return nil, "", "", err
	}
	if !slices.Contains(head, column) {
		return nil, "", "", fmt.Errorf("%s has no column %s: the format has changed", name, column)
	}
	var found []map[string]string
	effective := ""
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, "", "", fmt.Errorf("%s: %w", name, err)
		}
		m := make(map[string]string, len(head))
		for i, h := range head {
			m[h] = rec[i]
		}
		if m[column] == value {
			found, effective = append(found, m), m["EFF_DATE"]
		}
	}
	if len(found) == 0 {
		return nil, "", "", fmt.Errorf("%s: nothing for %s", name, value)
	}
	return found, hex.EncodeToString(sum[:]), effective, nil
}

// field is what the FAA publishes as data about an airport: its place, its
// runways and its frequencies.
type field struct {
	*facility.Facility
	pick func(use string) string // a civil VHF frequency by its use
}

func published(id, apt, frq string) (*field, error) {
	lid := strings.TrimPrefix(id, "K")
	base, aptHash, eff, err := rows(apt, "APT_BASE.csv", "ARPT_ID", lid)
	if err != nil {
		return nil, err
	}
	rwys, _, _, err := rows(apt, "APT_RWY.csv", "ARPT_ID", lid)
	if err != nil {
		return nil, err
	}
	ends, _, _, err := rows(apt, "APT_RWY_END.csv", "ARPT_ID", lid)
	if err != nil {
		return nil, err
	}
	freqs, frqHash, _, err := rows(frq, "FRQ.csv", "SERVICED_FACILITY", lid)
	if err != nil {
		return nil, err
	}

	var numErr error
	num := func(m map[string]string, k string) float64 {
		v, err := strconv.ParseFloat(m[k], 64)
		if err != nil && numErr == nil {
			numErr = fmt.Errorf("%s %q: %w", k, m[k], err)
		}
		return v
	}

	const nasrURL = "https://www.faa.gov/air_traffic/flight_info/aeronav/Aero_Data/NASR_Subscription/2026-12-24/"
	const usGov = "US Government work, public domain (17 USC 105)"
	f := &facility.Facility{
		Schema: 1, ID: id, Name: base[0]["ARPT_NAME"],
		Sources: []facility.Source{
			{ID: "nasr-apt", Title: "FAA NASR APT", URL: nasrURL, Effective: eff, SHA256: aptHash, License: usGov,
				Covers: "airport reference point, runway ends, lengths, headings, elevations", Verification: facility.Official},
			{ID: "nasr-frq", Title: "FAA NASR FRQ", URL: nasrURL, Effective: eff, SHA256: frqHash, License: usGov,
				Covers: "tower, ground and clearance delivery frequencies", Verification: facility.Official},
		},
		RefLat: num(base[0], "LAT_DECIMAL"), RefLon: num(base[0], "LONG_DECIMAL"), ElevationFt: num(base[0], "ELEV"),
	}
	f.MagVarWest = num(base[0], "MAG_VARN")
	if base[0]["MAG_HEMIS"] == "E" {
		f.MagVarWest = -f.MagVarWest
	}

	trim := func(s string) string { return strings.TrimLeft(s, "0") }
	for _, r := range rwys {
		a, b, _ := strings.Cut(r["RWY_ID"], "/")
		rw := facility.Runway{ID: trim(a) + "/" + trim(b), LengthFt: num(r, "RWY_LEN"), WidthFt: num(r, "RWY_WIDTH")}
		n := 0
		for _, id := range []string{a, b} {
			for _, e := range ends {
				if e["RWY_END_ID"] == id && n < 2 {
					rw.Ends[n] = facility.RunwayEnd{ID: trim(id), TrueHdg: num(e, "TRUE_ALIGNMENT"),
						Lat: num(e, "LAT_DECIMAL"), Lon: num(e, "LONG_DECIMAL"), ElevFt: num(e, "RWY_END_ELEV")}
					n++
				}
			}
		}
		if n != 2 {
			return nil, fmt.Errorf("runway %s: %d ends published", rw.ID, n)
		}
		f.Runways = append(f.Runways, rw)
	}
	// Civil VHF primary frequencies.
	pick := func(use string) string {
		for _, r := range freqs {
			if v, _ := strconv.ParseFloat(r["FREQ"], 64); r["FACILITY"] == lid && r["FREQ_USE"] == use && v >= 118 && v < 137 {
				return r["FREQ"]
			}
		}
		return ""
	}
	return &field{f, pick}, numErr
}

// tenth leaves out what is less than about a tenth of a foot.
func tenth(deg float64) float64 { return math.Round(deg*1e7) / 1e7 }

func build(c chart, apt, frq string) (*facility.Facility, error) {
	f, err := published(c.Facility, apt, frq)
	if err != nil {
		return nil, err
	}
	const usGov = "US Government work, public domain (17 USC 105)"
	f.Notice = "SIMULATION ONLY. NOT FOR NAVIGATION. " + c.Method
	f.Sources = append(f.Sources,
		facility.Source{ID: c.Chart.ID, Title: c.Chart.Title, URL: c.Chart.URL, Effective: c.Chart.Effective, SHA256: c.Chart.SHA256,
			License: usGov, Covers: "taxiway names, topology, positions, hold lines, hot spot, outlines of pavement and buildings", Verification: facility.ChartDerived},
		facility.Source{ID: "stands", Title: "Stand placement", License: "project", Covers: "parking stands and ramp paths",
			Verification: facility.Approximate})
	f.Airspace, f.Dependencies, f.Flows, f.HotSpots = c.Airspace, c.Dependencies, c.Flows, c.HotSpots
	byPair := map[string]*facility.Runway{}
	for i := range f.Runways {
		byPair[f.Runways[i].ID] = &f.Runways[i]
	}

	interp := func(cal [2][2]float64, v float64) float64 {
		return cal[0][1] + (v-cal[0][0])*(cal[1][1]-cal[0][1])/(cal[1][0]-cal[0][0])
	}
	places := func(px [][2]float64) []facility.LatLon {
		var v []facility.LatLon
		for _, p := range px {
			v = append(v, facility.LatLon{tenth(interp(c.Calibration.Y, p[1])), tenth(interp(c.Calibration.X, p[0]))})
		}
		return v
	}
	for _, e := range c.Edges {
		e.Edge.Via = places(e.Course)
		f.Edges = append(f.Edges, e.Edge)
	}
	for _, r := range c.Pavement {
		f.Pavement = append(f.Pavement, places(r))
	}
	for _, r := range c.Buildings {
		f.Buildings = append(f.Buildings, places(r))
	}
	for i, n := range c.Nodes {
		node := facility.Node{ID: n.ID, Kind: n.Kind, Label: n.Label, Area: n.Area}
		if n.OnRunway == "" {
			node.Lon, node.Lat = interp(c.Calibration.X, n.X), interp(c.Calibration.Y, *n.Y)
		} else {
			rw := byPair[n.OnRunway]
			if rw == nil {
				return nil, fmt.Errorf("node %s is on unpublished runway %s", n.ID, n.OnRunway)
			}
			// Nodes are listed from Ends[0]; those without a y are the ends.
			t := 0.0
			if n.Y != nil {
				t = (interp(c.Calibration.Y, *n.Y) - rw.Ends[0].Lat) / (rw.Ends[1].Lat - rw.Ends[0].Lat)
			} else if len(rw.Nodes) > 0 {
				t = 1
			}
			if t < 0 || t > 1 {
				return nil, fmt.Errorf("node %s is off the end of runway %s", n.ID, rw.ID)
			}
			node.Lat = rw.Ends[0].Lat + t*(rw.Ends[1].Lat-rw.Ends[0].Lat)
			node.Lon = rw.Ends[0].Lon + t*(rw.Ends[1].Lon-rw.Ends[0].Lon)
			if n.Y == nil {
				rw.Ends[int(t)].Node = c.Nodes[i].ID
			}
			rw.Nodes = append(rw.Nodes, n.ID)
		}
		f.Nodes = append(f.Nodes, node)
	}

	for _, p := range c.Positions {
		fr := p.Frequency
		if p.Use != "" {
			if fr = f.pick(p.Use); fr == "" {
				return nil, fmt.Errorf("no published frequency for %s", p.Use)
			}
		}
		f.Positions = append(f.Positions, facility.Position{ID: p.ID, Kind: p.Kind, RadioName: p.Name, Frequency: fr, Verified: fr != ""})
	}
	return f.Facility, nil
}
