package world

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// HistorySchema is the version of the file that ImportHistory makes.
const HistorySchema = 1

// SyntheticTraffic is what a world's schedule rests on without a History.
const SyntheticTraffic = "A made-up schedule: the airlines and routes of the simulator's data, with even weights. It is no airline's timetable."

// History is what flight records say about a home airport in sum: who flew
// where and how often. There are no single flights in it. It decides how
// often a world's airlines fly the routes that it has anyway.
type History struct {
	Schema  int           `json:"schema"`
	Home    string        `json:"home"`
	Source  string        `json:"source"`
	From    string        `json:"from"` // the first and last day
	To      string        `json:"to"`
	Files   []HistoryFile `json:"files"`
	Flights int           `json:"flights"` // to and from the home airport
	Links   []HistoryLink `json:"links"`
	// Hours counts departures and arrivals by the local hour of the schedule.
	Out        [24]int `json:"out_by_hour"`
	In         [24]int `json:"in_by_hour"`
	Cancelled  int     `json:"cancelled"`
	Diverted   int     `json:"diverted"`
	Late       int     `json:"late"` // arrived 15 minutes or more behind schedule
	TaxiOut    float64 `json:"taxi_out_median_min"`
	TaxiIn     float64 `json:"taxi_in_median_min"`
	Limits     string  `json:"limits"`
	SumOfLinks string  `json:"sum"` // sha256 of links, to notice a damaged file
}

type HistoryFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

type HistoryLink struct {
	Airline string `json:"airline"` // ICAO
	Other   string `json:"other"`   // ICAO
	Out     int    `json:"out"`
	In      int    `json:"in"`
}

// carriers are the reporting carriers' ICAO codes.
var carriers = map[string]string{"AA": "AAL", "AS": "ASA", "B6": "JBU", "DL": "DAL", "F9": "FFT", "G4": "AAY", "HA": "HAL", "NK": "NKS", "UA": "UAL", "WN": "SWA",
	"9E": "EDV", "C5": "UCA", "EV": "ASQ", "G7": "GJS", "MQ": "ENY", "OH": "JIA", "OO": "SKW", "PT": "PDT", "QX": "QXE", "YV": "ASH", "YX": "RPA", "ZW": "AWI"}

// ImportHistory reads monthly files of the Reporting Carrier On-Time
// Performance table of the Bureau of Transportation Statistics, as CSV or as
// the zip file that it comes in. known gives the ICAO code of an airport
// from its IATA code, or "".
func ImportHistory(home string, files []string, known func(iata string) string) (*History, error) {
	h := &History{Schema: HistorySchema, Home: home, Source: "Bureau of Transportation Statistics, Reporting Carrier On-Time Performance (1987-present)",
		Limits: "Only scheduled domestic flights of the larger United States airlines. Cargo, international, military and private flights are not in it."}
	links := map[[2]string]*HistoryLink{}
	var out, in []float64
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(b)
		h.Files = append(h.Files, HistoryFile{filepath.Base(name), hex.EncodeToString(sum[:])})
		if slices.ContainsFunc(h.Files[:len(h.Files)-1], func(f HistoryFile) bool { return f.SHA256 == h.Files[len(h.Files)-1].SHA256 }) {
			return nil, fmt.Errorf("%s was given twice", filepath.Base(name))
		}
		r, err := table(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
		if err := h.read(r, known, links, &out, &in); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(name), err)
		}
	}
	if h.Flights == 0 {
		return nil, fmt.Errorf("no flights to or from %s", home)
	}
	for _, l := range links {
		h.Links = append(h.Links, *l)
	}
	slices.SortFunc(h.Links, func(a, b HistoryLink) int { return strings.Compare(a.Airline+a.Other, b.Airline+b.Other) })
	h.TaxiOut, h.TaxiIn = median(out), median(in)
	h.SumOfLinks = h.sum()
	return h, nil
}

// table opens the CSV in a file.
func table(b []byte) (io.Reader, error) {
	if !bytes.HasPrefix(b, []byte("PK")) {
		return bytes.NewReader(b), nil
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		if strings.EqualFold(filepath.Ext(f.Name), ".csv") {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			return io.LimitReader(r, 2<<30), nil
		}
	}
	return nil, errors.New("there is no table in it")
}

func (h *History) read(r io.Reader, known func(string) string, links map[[2]string]*HistoryLink, taxiOut, taxiIn *[]float64) error {
	c := csv.NewReader(r)
	c.FieldsPerRecord, c.ReuseRecord = -1, true
	head, err := c.Read()
	if err != nil {
		return err
	}
	col := map[string]int{}
	for i, n := range head {
		col[strings.ToLower(strings.Trim(n, "\ufeff\" "))] = i
	}
	for _, n := range []string{"flightdate", "iata_code_reporting_airline", "origin", "dest", "crsdeptime", "crsarrtime", "cancelled", "diverted", "arrdelay", "taxiout", "taxiin"} {
		if _, ok := col[n]; !ok {
			return fmt.Errorf("the column %q is missing; it has to be the whole table from the prezipped files", n)
		}
	}
	for {
		row, err := c.Read()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		get := func(n string) string {
			if i := col[n]; i < len(row) {
				return row[i]
			}
			return ""
		}
		from, to := known(get("origin")), known(get("dest"))
		if from != h.Home && to != h.Home || from == to {
			continue
		}
		h.Flights++
		if d := get("flightdate"); h.From == "" || d < h.From {
			h.From = d
		}
		if d := get("flightdate"); d > h.To {
			h.To = d
		}
		num := func(n string) (float64, bool) { x, err := strconv.ParseFloat(get(n), 64); return x, err == nil }
		hour := func(n string) int { x, _ := strconv.Atoi(get(n)); return x / 100 % 24 }
		if x, _ := num("cancelled"); x > 0 {
			h.Cancelled++
		}
		if x, _ := num("diverted"); x > 0 {
			h.Diverted++
		}
		if x, ok := num("arrdelay"); ok && x >= 15 {
			h.Late++
		}
		dep, other := from == h.Home, from
		if dep {
			other = to
			h.Out[hour("crsdeptime")]++
			if x, ok := num("taxiout"); ok {
				*taxiOut = append(*taxiOut, x)
			}
		} else {
			h.In[hour("crsarrtime")]++
			if x, ok := num("taxiin"); ok {
				*taxiIn = append(*taxiIn, x)
			}
		}
		airline := carriers[get("iata_code_reporting_airline")]
		if airline == "" || other == "" {
			continue // counted, but nobody whom the simulator knows
		}
		k := [2]string{airline, other}
		if links[k] == nil {
			links[k] = &HistoryLink{Airline: airline, Other: other}
		}
		if dep {
			links[k].Out++
		} else {
			links[k].In++
		}
	}
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	slices.Sort(xs)
	return xs[len(xs)/2]
}

func (h *History) sum() string {
	b, err := json.Marshal(h.Links)
	if err != nil {
		panic(err) // it is only strings and numbers
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// ReadHistory reads a file that ImportHistory's result was written to.
func ReadHistory(name, home string) (*History, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return ParseHistory(b, home)
}

// ParseHistory is ReadHistory for the contents of a file.
func ParseHistory(b []byte, home string) (*History, error) {
	var h History
	if err := json.Unmarshal(b, &h); err != nil {
		return nil, err
	}
	switch {
	case h.Schema != HistorySchema:
		return nil, fmt.Errorf("traffic data of version %d are not supported", h.Schema)
	case h.Home != home:
		return nil, fmt.Errorf("the traffic data are for %s", h.Home)
	case h.SumOfLinks != h.sum():
		return nil, errors.New("the traffic data are damaged")
	}
	return &h, nil
}

// Write saves it.
func (h *History) Write(name string) error {
	b, err := json.MarshalIndent(h, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(name, b, 0o644)
}

// Weigh has the network's airlines fly their routes as often as they did, in
// proportion. Routes that are not in the records keep a small share: they are
// flown by airlines that do not report, or were not flown then.
func (h *History) Weigh(n *Network) {
	weigh := func(ls []Link, count func(HistoryLink) int) {
		for i := range ls {
			ls[i].Weight = 1
			if ls[i].Airline == "N" {
				continue
			}
			for _, x := range h.Links {
				if x.Airline == ls[i].Airline && x.Other == ls[i].Other {
					ls[i].Weight = 1 + 200*count(x)/h.Flights
				}
			}
		}
	}
	weigh(n.Out, func(l HistoryLink) int { return l.Out })
	weigh(n.In, func(l HistoryLink) int { return l.In })
	n.Traffic = h.String()
	h.Profile(n)
}

// Profile gives a network the times of day, the taxi times and the shares of
// late and cancelled flights from the records.
func (h *History) Profile(n *Network) {
	n.Hours, n.TaxiOut, n.TaxiIn = h.Out[:], h.TaxiOut, h.TaxiIn
	if h.Flights > 0 {
		n.Late, n.Cancelled = float64(h.Late)/float64(h.Flights), float64(h.Cancelled)/float64(h.Flights)
	}
}

func (h *History) String() string {
	return fmt.Sprintf("How often routes are flown follows %d recorded flights from %s to %s (%s). The single flights are made up. %s", h.Flights, h.From, h.To, h.Source, h.Limits)
}
