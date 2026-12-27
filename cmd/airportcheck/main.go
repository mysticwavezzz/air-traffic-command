// Airportcheck tries out an airport that the registration tool made
// (tools/airport), with the game's own rules of moving, routing and
// controlling, and writes what does not work as JSON.
//
//	airportcheck -dir airports -id KCHO -parts load,reach,drive,jam,play
//
// load is the airport's file; reach is whether there are ways from every stand
// to every runway and back; drive has an aircraft go every way; jam has a busy
// hour under the computer's controllers; play has every position worked for a
// while the way a player would.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/atc/viceair"
)

// Part is what one of the checks found.
type Part struct {
	Name     string           `json:"name"`
	OK       bool             `json:"ok"`
	Text     string           `json:"text"`
	Tried    int              `json:"tried"`
	Failed   int              `json:"failed"`
	Seconds  float64          `json:"seconds"`
	Problems []ground.Problem `json:"problems"`
	Data     map[string]any   `json:"data,omitempty"`
}

func main() {
	dir := flag.String("dir", "airports", "where the registered airports are")
	id := flag.String("id", "", "the airport")
	parts := flag.String("parts", "load,reach,drive,jam,play", "which checks")
	minutes := flag.Int("minutes", 25, "how long the positions are played")
	only := flag.String("stands", "", "only these stands, for drive")
	seeds := flag.Int("seeds", 4, "how many busy hours, for jam")
	workers := flag.Int("workers", runtime.NumCPU(), "how many checks at a time")
	flown := flag.Bool("flown", false, "only tell who flies to and from it")
	flag.Parse()
	enc := json.NewEncoder(os.Stdout)
	if *flown {
		fs, err := viceair.Recorded(*id)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		enc.Encode(fs)
		return
	}
	enc.SetIndent("", " ")
	var out []Part
	fail := func(name string, err error) {
		out = append(out, Part{Name: name, Text: err.Error(), Failed: 1, Problems: []ground.Problem{{Code: name + "-failed", Text: err.Error()}}})
		enc.Encode(out)
	}
	if err := facility.Extend(*dir, true, *id); err != nil {
		fail("load", err)
		return
	}
	f, err := facility.Builtin(*id)
	if err != nil {
		fail("load", err)
		return
	}
	c := check{f: f, workers: *workers, minutes: *minutes, seeds: *seeds}
	if *only != "" {
		c.only = strings.Split(*only, ",")
	}
	c.sizes()
	for _, p := range strings.Split(*parts, ",") {
		t := time.Now()
		var x Part
		switch p {
		case "load":
			x = c.load()
		case "reach":
			x = c.reach()
		case "drive":
			x = c.drive()
		case "jam":
			x = c.jam()
		case "play":
			x = c.play()
		default:
			continue
		}
		x.Name, x.OK, x.Seconds = p, x.Failed == 0, time.Since(t).Seconds()
		if x.Problems == nil {
			x.Problems = []ground.Problem{}
		}
		out = append(out, x)
	}
	enc.Encode(out)
}

type check struct {
	f                       *facility.Facility
	workers, minutes, seeds int
	only                    []string
	fits                    map[string][]string // the types that have room, by stand, largest first
}

var types = []string{"B77W", "B763", "B738", "CRJ9", "DH8D", "BE20", "C172"}

func (c *check) sizes() {
	c.fits = map[string][]string{}
	for _, p := range c.f.Parking() {
		for _, t := range types {
			if ground.CanUse(c.f, p.ID, t) {
				c.fits[p.ID] = append(c.fits[p.ID], t)
			}
		}
	}
}

// ends are the runway ends that the flows use, or all of them.
func (c *check) ends() (dep, arr []string) {
	add := func(l []string, v ...string) []string {
		for _, x := range v {
			if !slices.Contains(l, x) {
				l = append(l, x)
			}
		}
		return l
	}
	for _, w := range c.f.Flows {
		dep, arr = add(dep, w.Departures...), add(arr, w.Arrivals...)
	}
	return dep, arr
}

func (c *check) load() Part {
	f := c.f
	count := map[string]int{}
	for _, n := range f.Nodes {
		count[n.Kind]++
	}
	feet := map[string]float64{}
	for _, e := range f.Edges {
		feet[e.Kind] += e.Length
	}
	big := map[string]string{}
	for id, ts := range c.fits {
		if len(ts) > 0 {
			big[id] = ts[0]
		}
	}
	x := Part{Tried: 1, Text: "the file is sound", Data: map[string]any{"places": count, "feet": feet, "stands": big, "marks": len(f.Marks())}}
	for _, p := range f.Parking() {
		if len(c.fits[p.ID]) == 0 {
			x.Failed++
			q := ground.Problem{Code: "stand-too-small", Stand: p.ID, Text: "no aircraft has room on stand " + p.ID}
			q.Lat, q.Lon = p.Lat, p.Lon
			x.Problems = append(x.Problems, q)
		}
	}
	return x
}

func (c *check) each(n int, do func(i int)) {
	var wg sync.WaitGroup
	jobs := make(chan int)
	for range c.workers {
		wg.Go(func() {
			for i := range jobs {
				do(i)
			}
		})
	}
	for i := range n {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
}

func (c *check) stands() []*facility.Node {
	return slices.DeleteFunc(c.f.Parking(), func(n *facility.Node) bool { return len(c.only) > 0 && !slices.Contains(c.only, n.ID) })
}

func (c *check) reach() Part {
	dep, arr := c.ends()
	ps := c.stands()
	found := make([][]ground.Problem, len(ps))
	tried := make([]int, len(ps))
	limits, usable := map[string]string{}, map[string]float64{}
	var mu sync.Mutex
	c.each(len(ps), func(i int) {
		id, why := ps[i].ID, ""
		for k, t := range c.fits[id] {
			tried[i] += len(dep) + len(arr)
			p := ground.Reach(c.f, id, t, dep, arr)
			bad := len(p) > 0
			if bad {
				why = "a " + t + ": " + p[0].Text
			} else {
				d, off := ground.Drive(c.f, id, t, dep[i%len(dep)], arr[i%len(arr)])
				if j := slices.IndexFunc(d, func(p ground.Problem) bool { return stuck(p.Code) }); j >= 0 {
					bad, p, why = true, d[j:j+1], "a "+t+": "+d[j].Text
				} else if off.Near > 20 {
					bad, why = true, fmt.Sprintf("a %s is off the pavement near its stand for %d seconds", t, off.Near)
				}
			}
			if !bad {
				mu.Lock()
				if k > 0 {
					limits[id] = why
				}
				usable[id] = ground.Span(t)
				mu.Unlock()
				c.fits[id], found[i] = c.fits[id][k:], nil
				return
			}
			if len(p) > 0 {
				found[i] = p // what is said of the smallest
			}
		}
		if len(c.fits[id]) > 0 && len(found[i]) == 0 {
			found[i] = []ground.Problem{{Code: "no-way", Stand: id, Text: why}}
		}
	})
	sizes := map[string]float64{}
	for _, t := range types {
		sizes[t] = ground.Span(t)
	}
	x := Part{Problems: slices.Concat(found...), Data: map[string]any{"limits": limits, "usable": usable, "sizes": sizes}}
	for _, n := range tried {
		x.Tried += n
	}
	for _, p := range found {
		if len(p) > 0 {
			x.Failed++
		}
	}
	x.Text = fmt.Sprintf("%d of %d stands have a way to and from every runway end in use", len(ps)-x.Failed, len(ps))
	return x
}

func (c *check) drive() Part {
	dep, arr := c.ends()
	ps := c.stands()
	if len(dep) == 0 || len(arr) == 0 {
		return Part{Failed: 1, Text: "no runway is in use"}
	}
	type job struct {
		stand, typ, out, in string
	}
	var jobs []job
	for i, p := range ps {
		ts := c.fits[p.ID]
		if len(ts) == 0 {
			continue
		}
		// The largest and the smallest, on different runways.
		jobs = append(jobs, job{p.ID, ts[0], dep[i%len(dep)], arr[i%len(arr)]})
		if t := ts[min(len(ts)-1, 1+i%3)]; t != ts[0] {
			jobs = append(jobs, job{p.ID, t, dep[(i+1)%len(dep)], arr[(i+1)%len(arr)]})
		}
	}
	// And every runway end at least once from a stand in the middle of the list.
	for i := range max(len(dep), len(arr)) {
		if p := ps[(i*7+3)%len(ps)]; len(c.fits[p.ID]) > 0 {
			jobs = append(jobs, job{p.ID, c.fits[p.ID][len(c.fits[p.ID])/2], dep[i%len(dep)], arr[i%len(arr)]})
		}
	}
	found := make([][]ground.Problem, len(jobs))
	off := make([]ground.Off, len(jobs))
	c.each(len(jobs), func(i int) {
		j := jobs[i]
		found[i], off[i] = ground.Drive(c.f, j.stand, j.typ, j.out, j.in)
	})
	x := Part{Tried: len(jobs), Problems: slices.Concat(found...)}
	secs := 0
	for i, p := range found {
		secs += off[i].All
		if slices.ContainsFunc(p, func(p ground.Problem) bool { return grave(p.Code) }) || off[i].All > 20 {
			x.Failed++
		}
	}
	x.Text = fmt.Sprintf("%d of %d trips from a stand to a runway and back went as they should; %d seconds off the pavement in all", x.Tried-x.Failed, x.Tried, secs)
	return x
}

// stuck says whether a problem keeps an aircraft from its stand or runway.
func stuck(code string) bool {
	return strings.HasPrefix(code, "stuck") || strings.HasPrefix(code, "no-") || code == "ran-hold"
}

func grave(code string) bool {
	return code != "off-pavement" && code != "not-clear" && code != "hits-building"
}

func (c *check) jam() Part {
	dep, _ := c.ends()
	x := Part{Data: map[string]any{}}
	if len(dep) == 0 || len(c.f.Parking()) < 2 {
		x.Text = "not tried: it takes two stands"
		return x
	}
	found := make([][]ground.Problem, c.seeds)
	moved := make([]int, c.seeds)
	led := make([]int, c.seeds)
	touch := make([][]ground.Problem, c.seeds)
	c.each(c.seeds, func(i int) {
		// As the flows of the airport have it: where they take off, and where they land.
		w := c.f.Flows[i%len(c.f.Flows)]
		end, k := dep[i%len(dep)], i/len(c.f.Flows)
		if len(w.Departures) > 0 {
			end = w.Departures[k%len(w.Departures)]
		}
		start := time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC)
		air := engine.NewSynthetic(start, uint64(7000+i), end)
		if len(w.Arrivals) > 0 {
			air.Lands = w.Arrivals[k%len(w.Arrivals)]
		}
		// As many as it has stands for: each is taken for some 40 minutes.
		every := min(max(2600/len(c.f.Parking()), 85), 260)
		if r, _ := c.f.Runway(end); r != nil && air.Lands != "" && air.Lands != end && slices.ContainsFunc(r.Ends[:], func(e facility.RunwayEnd) bool { return e.ID == air.Lands }) {
			every *= 2 // against each other on one runway, as some do in fog: half as many can come and go
		}
		air.Interval, air.Max = time.Duration(every)*time.Second, 55*60/every
		s, err := engine.New(engine.Config{Facility: c.f, Air: air, Ramp: true, Seed: uint64(i), Mode: policy.Sandbox})
		if err != nil {
			found[i] = append(found[i], ground.Problem{Code: "jam-failed", End: end, Text: err.Error()})
			return
		}
		since, met, began := map[string]time.Time{}, map[string]bool{}, time.Now()
		for range 70 * 60 {
			s.Step()
			if time.Since(began) > 5*time.Minute { // it takes seconds when all is well, and a minute on a busy computer
				found[i] = append(found[i], ground.Problem{Code: "jam-slow", End: end, Text: "the game cannot keep up with this airport: finding ways takes too long"})
				return
			}
			for _, p := range s.Surf.Touching() {
				if k := p[0] + p[1]; !met[k] {
					met[k] = true
					a, o := s.Surf.Get(p[0]), s.Surf.Get(p[1])
					q := ground.Problem{Code: "touch", End: end, Type: a.Type, Stand: a.Stand, At: [2]int{int(a.P.X), int(a.P.Y)},
						Text: fmt.Sprintf("%s (%s at %s) and %s (%s at %s) touch at %s", a.Callsign, a.Phase, a.Node(), o.Callsign, o.Phase, o.Node(), s.Now().Format("15:04:05"))}
					q.Lat, q.Lon = c.f.Unproject(a.P)
					touch[i] = append(touch[i], q)
				}
			}
			for _, a := range s.Surf.All() {
				if a.Blocked != "traffic" {
					delete(since, a.Callsign)
				} else if since[a.Callsign].IsZero() {
					since[a.Callsign] = s.Now()
				} else if s.Now().Sub(since[a.Callsign]) > 12*time.Minute {
					o := a
					n := 0
					for o != nil && o.Blocked == "traffic" && n < 50 {
						n++
						if o = s.Surf.Get(o.BlockedBy); o == a {
							break
						}
					}
					if o == nil || o != a { // it waits behind somebody who waits for the runway
						since[a.Callsign] = s.Now()
						continue
					}
					p := ground.Problem{Code: "deadlock", End: end, Type: a.Type, Stand: a.Stand, Text: fmt.Sprintf("%s and %s wait for each other at %s", a.Callsign, a.BlockedBy, a.Node())}
					p.At = [2]int{int(a.P.X), int(a.P.Y)}
					p.Lat, p.Lon = c.f.Unproject(a.P)
					if a.Leg > 0 && a.Leg < len(a.Path) {
						p.Edge = [2]string{min(a.Path[a.Leg-1], a.Path[a.Leg]), max(a.Path[a.Leg-1], a.Path[a.Leg])}
					}
					found[i] = append(found[i], p)
					return
				}
			}
		}
		for _, e := range s.Log.All() {
			if e.Type == "surface.marshalled_around" && e.Data["knot"] != "" {
				led[i]++
			}
		}
		m := s.Metrics()
		moved[i] = m.Departures + m.Arrivals
		if moved[i] < air.Max/3 {
			found[i] = append(found[i], ground.Problem{Code: "slow", End: end, Text: fmt.Sprintf("only %d of %d aircraft came or went in 70 minutes on runway %s", moved[i], air.Max, end)})
		}
	})
	x.Tried, x.Problems = c.seeds, slices.Concat(found...)
	n, l := 0, 0
	for i, p := range found {
		n, l = n+moved[i], l+led[i]
		if len(p) > 0 {
			x.Failed++
		}
	}
	near := slices.Concat(touch...)
	x.Problems = append(x.Problems, near...)
	x.Data["movements"], x.Data["recovered"], x.Data["touched"] = n, l, len(near)
	x.Text = fmt.Sprintf("%d of %d busy hours without a jam; %d aircraft came and went, %d knots were undone, %d times two touched", x.Tried-x.Failed, x.Tried, n, l, len(near))
	return x
}

// play works each position the way the game's own advice says.
func (c *check) play() Part {
	x := Part{Data: map[string]any{}}
	dir, err := os.MkdirTemp("", "airportcheck")
	if err != nil {
		return Part{Failed: 1, Text: err.Error()}
	}
	defer os.RemoveAll(dir)
	if c.f.Airspace.Tracon == "" {
		x.Text = "not tried: there is no airspace around this airport in the simulator"
		x.Data["skipped"] = true
		return x
	}
	env, err := game.NewEnv(dir)
	if err != nil {
		return Part{Failed: 1, Text: err.Error(), Problems: []ground.Problem{{Code: "play-failed", Text: err.Error()}}}
	}
	type job struct {
		p    facility.Position
		flow string
	}
	var jobs []job
	for _, p := range c.f.Positions {
		if p.Kind == "center" {
			continue
		}
		for i, w := range c.f.Flows {
			if i < 2 || p.Kind == "approach" {
				jobs = append(jobs, job{p, w.ID})
			}
		}
	}
	found := make([][]ground.Problem, len(jobs))
	told := make([]map[string]any, len(jobs))
	c.each(len(jobs), func(i int) {
		j := jobs[i]
		bad := func(code, format string, a ...any) {
			found[i] = append(found[i], ground.Problem{Code: code, Stand: j.p.Kind, End: j.flow, Text: fmt.Sprintf(format, a...)})
		}
		defer func() {
			if r := recover(); r != nil {
				if os.Getenv("ATC_STACK") != "" {
					panic(r)
				}
				bad("play-crash", "%s with the %s flow: the program stopped: %v", j.p.RadioName, j.flow, r)
			}
		}()
		st, err := store.Open(filepath.Join(dir, fmt.Sprint(i, ".db")))
		if err != nil {
			bad("play-failed", "%v", err)
			return
		}
		defer st.Close()
		g, err := game.Create(env, st, game.Options{ID: "a", Name: "Check", Player: "Pat", Mode: policy.Sandbox, Seed: uint64(300 + i), Start: time.Date(2025, 10, 6, 13, 0, 0, 0, time.UTC)})
		if err != nil {
			bad("play-failed", "%v", err)
			return
		}
		// Somebody may just have needed a little longer to get to the runway.
		long, more := time.Duration(c.minutes)*time.Minute, 15*time.Minute
		s, err := g.Begin(game.ShiftOptions{Kind: game.Practice, Positions: []string{j.p.ID}, Length: long + more, Rate: 24, Calm: true, Override: true})
		if err != nil {
			bad("cannot-begin", "%s cannot be worked: %v", j.p.RadioName, err)
			return
		}
		if _, err := s.Act(engine.Input{Kind: engine.DoRunways, To: j.flow}); err != nil && j.p.Kind == "tower" {
			bad("no-flow", "the %s flow cannot be used: %v", j.flow, err)
		}
		var next time.Time
		did, refused, why := 0, 0, ""
		for n := range int((long + more) / time.Second) {
			if n >= int(long/time.Second) {
				if m := s.Metrics(); m.Departures > 0 && m.Arrivals > 0 {
					break
				}
			}
			if !s.Now().Before(next) {
				if in := s.Advise(s.Player); in != nil {
					out, err := s.Act(*in)
					did++
					if err != nil {
						refused++
						why = err.Error()
					} else if out.Result != nil && out.Clearance == nil {
						refused++
						why = fmt.Sprintf("%q: %s", in.Text, out.Result.Reason)
					}
					next = s.Now().Add(4 * time.Second)
				}
			}
			s.Step()
		}
		lost := map[string]int{}
		for _, e := range s.Log.All() {
			if e.Type == "error" {
				lost[e.Data["what"]+": "+e.Data["error"]]++
			}
		}
		for k, n := range lost {
			bad("error", "%s, %s flow: %s (%d times)", j.p.RadioName, j.flow, k, n)
		}
		m := s.Metrics()
		if m.Departures == 0 && c.minutes >= 20 {
			bad("no-departures", "%s, %s flow: nobody took off in %.0f minutes", j.p.RadioName, j.flow, (long + more).Minutes())
		}
		if m.Arrivals == 0 && c.minutes >= 20 {
			bad("no-arrivals", "%s, %s flow: nobody landed in %.0f minutes", j.p.RadioName, j.flow, (long + more).Minutes())
		}
		told[i] = map[string]any{"position": j.p.Kind, "flow": j.flow, "instructions": did, "refused": refused, "departures": m.Departures, "arrivals": m.Arrivals, "go_arounds": m.GoArounds}
		if refused > 0 && refused*8 > did {
			bad("refused", "%s, %s flow: %d of %d instructions that the game suggests were not taken, for instance %s", j.p.RadioName, j.flow, refused, did, why)
		}
		if did == 0 {
			bad("nothing-to-do", "%s, %s flow: nobody called in %d minutes", j.p.RadioName, j.flow, c.minutes)
		}
		if m.Departures+m.Arrivals == 0 {
			bad("no-traffic", "%s, %s flow: nobody came or went in %d minutes", j.p.RadioName, j.flow, c.minutes)
		}
		if m.GoArounds > 2+m.Arrivals/2 {
			bad("go-arounds", "%s, %s flow: %d go-arounds for %d landings", j.p.RadioName, j.flow, m.GoArounds, m.Arrivals)
		}
	})
	x.Tried, x.Problems = len(jobs), slices.Concat(found...)
	for _, p := range found {
		if len(p) > 0 {
			x.Failed++
		}
	}
	x.Data["shifts"] = told
	x.Text = fmt.Sprintf("%d of %d shifts, one for each position and flow, went as they should", x.Tried-x.Failed, x.Tried)
	return x
}
