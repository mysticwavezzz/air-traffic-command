// Command airportaudit reports where the lines of registered airports lie off
// the pavement, by kind of line. It is a check on the registration tool's
// output: a line on the ground is on pavement, or it is wrong.
//
//	go run ./cmd/airportaudit airports/KCHO/facility.json ...
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"

	"github.com/mmp/vice/atc/facility"
)

func main() {
	if len(os.Args) > 2 && os.Args[1] == "-lines" {
		lines(os.Args[2])
		return
	}
	for _, path := range os.Args[1:] {
		fp, err := os.Open(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		f, err := facility.Load(fp)
		fp.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, path, err)
			os.Exit(1)
		}
		type row struct{ n, off, length, offLength, guessed float64 }
		turnReport(f)
		rows := map[facility.Purpose]*row{}
		type spot struct {
			purpose facility.Purpose
			at      facility.Point
			off     float64
		}
		var worst []spot
		var total, totalOff float64
		for _, m := range f.Marks() {
			r := rows[m.Purpose]
			if r == nil {
				r = &row{}
				rows[m.Purpose] = r
			}
			r.n++
			var lineOff, lineLen float64
			for i := 1; i < len(m.Line); i++ {
				a, b := m.Line[i-1], m.Line[i]
				d := a.Dist(b)
				steps := int(math.Max(1, math.Ceil(d/5)))
				var off float64
				for s := 0; s < steps; s++ {
					p := a.Lerp(b, (float64(s)+.5)/float64(steps))
					if !f.Paved(p, 10) {
						off += d / float64(steps)
						if len(worst) < 100000 {
							worst = append(worst, spot{m.Purpose, p, 0})
						}
					}
				}
				r.length += d
				r.offLength += off
				lineOff += off
				lineLen += d
			}
			if m.Basis == facility.Approximate {
				r.guessed += lineLen
			}
			total += lineLen
			totalOff += lineOff
			if lineOff > 0 && len(m.Line) > 0 {
				r.off++
			}
		}
		var guessed float64
		for _, r := range rows {
			guessed += r.guessed
		}
		fmt.Printf("%s: %d ft of lines, %.0f%% off the pavement, %.0f%% guessed (no paint, no survey)\n", f.ID, int(total), 100*totalOff/math.Max(total, 1), 100*guessed/math.Max(total, 1))
		var kinds []facility.Purpose
		for k := range rows {
			kinds = append(kinds, k)
		}
		sort.Slice(kinds, func(i, j int) bool { return rows[kinds[i]].length > rows[kinds[j]].length })
		for _, k := range kinds {
			r := rows[k]
			fmt.Printf("  %-13s lines %5.0f  length %7.0f ft  off pavement %7.0f ft (%3.0f%%)  guessed %7.0f ft (%3.0f%%)\n", k, r.n, r.length, r.offLength, 100*r.offLength/math.Max(r.length, 1), r.guessed, 100*r.guessed/math.Max(r.length, 1))
		}
	}
}

// drawnLine is a line as it is drawn: its purpose, its points and its box.
type drawnLine struct {
	purpose facility.Purpose
	line    []facility.Point
	box     [4]float64
}

// distSeg is how far a point is from a segment.
func distSeg(p, a, b facility.Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.0
	if l2 := dx*dx + dy*dy; l2 > 0 {
		t = math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l2))
	}
	return math.Hypot(p.X-(a.X+t*dx), p.Y-(a.Y+t*dy))
}

// polyNear reports whether a point is within a few feet of a line.
func polyNear(p facility.Point, l []facility.Point, within float64) bool {
	for i := 1; i < len(l); i++ {
		if distSeg(p, l[i-1], l[i]) < within {
			return true
		}
	}
	return false
}

// sharedShare is the share of a line's points, away from its two ends, that
// lie within a few feet of another drawn line.
func sharedShare(i int, all []drawnLine, within float64) float64 {
	l := all[i].line
	if len(l) < 3 {
		return 0
	}
	a, b := l[0], l[len(l)-1]
	var total, hit float64
	for _, p := range l {
		if p.Dist(a) < 25 || p.Dist(b) < 25 {
			continue
		}
		total++
		for j := range all {
			o := &all[j]
			if j == i || p.X < o.box[0]-within || p.X > o.box[2]+within || p.Y < o.box[1]-within || p.Y > o.box[3]+within {
				continue
			}
			if polyNear(p, o.line, within) {
				hit++
				break
			}
		}
	}
	if total == 0 {
		return 0
	}
	return hit / total
}

// onRunway reports whether any point of a line lies on a runway.
func onRunway(f *facility.Facility, l []facility.Point) bool {
	for _, r := range f.Runways {
		for _, p := range l {
			if distSeg(p, r.Ends[0].P, r.Ends[1].P) < r.WidthFt/2 {
				return true
			}
		}
	}
	return false
}

// turnReport counts the curves drawn between lines that lie on a runway or run
// along another line, and the lines drawn over another line. There should be none.
func turnReport(f *facility.Facility) {
	var all []drawnLine
	for _, m := range f.Marks() {
		if m.Purpose == facility.HoldRunway || m.Purpose == facility.Enhanced || len(m.Line) < 2 {
			continue
		}
		d := drawnLine{purpose: m.Purpose, line: m.Line, box: [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}}
		for _, p := range m.Line {
			d.box = [4]float64{math.Min(d.box[0], p.X), math.Min(d.box[1], p.Y), math.Max(d.box[2], p.X), math.Max(d.box[3], p.Y)}
		}
		all = append(all, d)
	}
	overTol := 4.0 // feet: two lines this close, over most of their length, are drawn over each other
	if v := os.Getenv("AUDIT_WITHIN"); v != "" {
		overTol, _ = strconv.ParseFloat(v, 64)
	}
	var turns, runway, along, over int
	byPurpose, runwayBy := map[facility.Purpose]int{}, map[facility.Purpose]int{}
	for i, d := range all {
		if onRunway(f, d.line) {
			runwayBy[d.purpose]++
		}
		if d.purpose == facility.TurnLine || d.purpose == facility.LeadLine {
			turns++
			if onRunway(f, d.line) {
				runway++
			}
			if sharedShare(i, all, 8) > .3 {
				along++
			}
		}
		if sharedShare(i, all, overTol) > .5 {
			over++
			byPurpose[d.purpose]++
		}
	}
	fmt.Printf("  curves between lines: %d; on a runway: %d; along another line: %d\n", turns, runway, along)
	fmt.Printf("  lines drawn over another line: %d %v\n", over, byPurpose)
	fmt.Printf("  lines drawn on a runway, by kind: %v\n", runwayBy)
}

// lines writes every line as the game draws it, in feet, as JSON.
func lines(path string) {
	fp, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer fp.Close()
	f, err := facility.Load(fp)
	if err != nil {
		fmt.Fprintln(os.Stderr, path, err)
		os.Exit(1)
	}
	type out struct {
		Purpose facility.Purpose `json:"purpose"`
		Line    [][2]float64     `json:"line"`
	}
	var all []out
	for _, m := range f.Marks() {
		o := out{Purpose: m.Purpose}
		for _, p := range m.Line {
			o.Line = append(o.Line, [2]float64{math.Round(p.X*10) / 10, math.Round(p.Y*10) / 10})
		}
		all = append(all, o)
	}
	json.NewEncoder(os.Stdout).Encode(all)
}
