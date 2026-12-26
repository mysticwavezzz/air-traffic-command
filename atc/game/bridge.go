package game

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	av "github.com/mmp/vice/aviation"
	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/wx"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/viceair"
	"github.com/mmp/vice/atc/world"
	atcres "github.com/mmp/vice/resources/atc"
)

// network turns the routes that the airspace can fly into what the world's
// airlines serve.
func network(c *viceair.Catalog, daily int) (world.Network, error) {
	n := world.Network{Home: c.Airport, Airports: map[string]world.Airport{}, Daily: daily}
	add := func(id string) bool {
		ap, ok := db.DB.Airports[av.ICAOAirportCode(id)]
		if ok {
			n.Airports[id] = world.Airport{ID: id, Name: strings.TrimSpace(ap.Name), Lat: float64(ap.Location.Latitude()), Lon: float64(ap.Location.Longitude())}
		}
		return ok
	}
	if !add(c.Airport) {
		return n, fmt.Errorf("unknown airport %s", c.Airport)
	}
	flies := func(rs []viceair.Route, airline string) bool {
		return slices.ContainsFunc(rs, func(r viceair.Route) bool { return r.Airline == airline })
	}
	links := func(rs, back []viceair.Route) []world.Link {
		var ls []world.Link
		for _, r := range rs {
			if r.Other == c.Airport || !flies(back, r.Airline) || !add(r.Other) {
				continue
			}
			if i := slices.IndexFunc(ls, func(l world.Link) bool { return l.Airline == r.Airline && l.Other == r.Other }); i >= 0 {
				ls[i].Weight++
				for _, t := range r.Types {
					if !slices.Contains(ls[i].Types, t) {
						ls[i].Types = append(ls[i].Types, t)
					}
				}
				continue
			}
			ls = append(ls, world.Link{Airline: r.Airline, Other: r.Other, Types: slices.Clone(r.Types), Weight: 1})
		}
		return ls
	}
	n.In, n.Out = links(c.Arrivals, c.Departures), links(c.Departures, c.Arrivals)
	return n, nil
}

// observed rates the recorded weather at an airport.
func observed(home string) func(string, time.Time) (int, string, bool) {
	var mu sync.Mutex
	days := map[int64][]wx.METAR{}
	return func(airport string, at time.Time) (int, string, bool) {
		if airport != home {
			return 0, "", false
		}
		mu.Lock()
		defer mu.Unlock()
		day := at.UTC().Truncate(24 * time.Hour)
		ms, ok := days[day.Unix()]
		if !ok {
			if len(days) > 10 {
				clear(days)
			}
			if w, err := wx.GetMETARWindows([]av.ICAOAirportCode{av.ICAOAirportCode(home)}, day, 24*time.Hour); err == nil {
				ms = w[av.ICAOAirportCode(home)]
			}
			days[day.Unix()] = ms
		}
		var m *wx.METAR
		for i := range ms {
			if !ms[i].Time.After(at) {
				m = &ms[i]
			}
		}
		if m == nil || at.Sub(m.Time) > 3*time.Hour {
			return 0, "", false
		}
		ceiling, vis := 99999, 10.0
		if c, ok := m.Ceiling(); ok {
			ceiling = c
		}
		if v, err := m.Visibility(); err == nil {
			vis = float64(v)
		}
		gust := 0
		if m.WindGust != nil {
			gust = *m.WindGust
		}
		sev, text := world.Rate(ceiling, vis, m.WindSpeed, gust)
		return sev, text, true
	}
}

// closable lists the taxiways that can be closed with every stand still
// connected to every runway.
func closable(f *facility.Facility) []string {
	var out []string
	for _, tw := range f.Taxiways() {
		opt := ground.Options{Penalty: func(from, to string) float64 {
			if e := f.EdgeBetween(from, to); e != nil && e.Name == tw {
				return -1
			}
			return 0
		}}
		ok := true
		for _, fl := range f.Flows {
			for _, r := range slices.Concat(fl.Departures, fl.Arrivals) {
				rw, i := f.Runway(r)
				for _, st := range f.Parking() {
					if !ok || rw == nil || i < 0 {
						break
					}
					if _, err := ground.FindRoute(f, st.ID, rw.Ends[i].Node, opt); err != nil {
						ok = false
					}
				}
			}
		}
		if ok {
			out = append(out, tw)
		}
	}
	return out
}

// lead is how long before it leaves a departure is filed.
const lead = 25 * time.Minute

// bridge lets a session fly the world's flights. It feeds flights to the
// airspace as they come near and reports what becomes of them.
type bridge struct {
	w     *world.World
	air   *viceair.Air
	cat   *viceair.Catalog
	legs  map[string]string // callsign and direction to leg
	entry map[string]time.Time
	// Skipped counts flights that the airspace has no route for. The world
	// flies them by itself.
	Skipped int
	skipped map[string]bool
	flights map[string]*engine.Flight // departures at the gate, by leg
}

func key(callsign string, departure bool) string { return fmt.Sprint(callsign, departure) }

func pick(rs []viceair.Route, id, airline, other string) (viceair.Route, bool) {
	match := func(ok func(viceair.Route) bool) (viceair.Route, bool) {
		var ms []viceair.Route
		for _, r := range rs {
			if ok(r) {
				ms = append(ms, r)
			}
		}
		if len(ms) == 0 {
			return viceair.Route{}, false
		}
		h := fnv.New32a()
		h.Write([]byte(id))
		return ms[h.Sum32()%uint32(len(ms))], true
	}
	if r, ok := match(func(r viceair.Route) bool { return r.Airline == airline && r.Other == other }); ok {
		return r, true
	}
	r, ok := match(func(r viceair.Route) bool { return r.Other == other })
	r.Airline = airline
	return r, ok
}

// traffic takes the flights that are due and returns them for the airspace.
func (b *bridge) traffic(now, from time.Time) viceair.Traffic {
	var t viceair.Traffic
	take := func(l *world.Leg, departure bool, at time.Time) {
		rs, other := b.cat.Arrivals, l.From
		if departure {
			rs, other = b.cat.Departures, l.To
		}
		r, ok := pick(rs, l.ID, l.Airline, other)
		if !ok || b.legs[key(l.Callsign, departure)] != "" && b.w.Legs[b.legs[key(l.Callsign, departure)]].Live {
			if !b.skipped[l.ID] {
				b.skipped[l.ID] = true
				b.Skipped++
			}
			return
		}
		if b.w.Take(l.ID) != nil {
			return
		}
		b.legs[key(l.Callsign, departure)] = l.ID
		f := viceair.Flight{Callsign: l.Callsign, Type: b.w.Aircraft[l.Tail].Type, Route: r, At: latest(at, from)}
		if departure {
			t.Departures = append(t.Departures, f)
			return
		}
		// Those that come the same way enter one behind the other.
		if e := b.entry[r.Flow]; f.At.Before(e.Add(100 * time.Second)) {
			f.At = e.Add(100 * time.Second)
		}
		b.entry[r.Flow] = f.At
		t.Arrivals = append(t.Arrivals, f)
	}
	for _, l := range b.w.Coming(now.Add(26 * time.Minute)) {
		take(l, false, l.EstOn.Add(-25*time.Minute))
	}
	for _, l := range b.w.Leaving(now.Add(lead)) {
		take(l, true, l.EstOut.Add(-lead))
	}
	return t
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Tick keeps the world in step with the session.
func (b *bridge) Tick(now time.Time) {
	if now.Second() != 0 {
		return
	}
	b.w.Advance(now)
	for _, id := range slices.Sorted(maps.Keys(b.flights)) {
		f := b.flights[id]
		l := b.w.Legs[id]
		if l == nil || !l.Live || f.Off != (time.Time{}) {
			delete(b.flights, id)
		} else if l.Status == world.Scheduled && l.Snag != nil && l.Snag.Event != 0 && l.ReadyAt.After(f.Filed.Ready) && l.Attempts == 0 {
			f.Filed.Ready = l.ReadyAt // something came up
		}
		if l != nil && l.Live && f.Off.IsZero() {
			b.w.Missed(id)
			if !l.Slot.Equal(f.Slot) {
				if l.Status == world.Scheduled && !l.ReadyAt.IsZero() {
					f.Filed.Ready = l.ReadyAt
				}
				f.Slot, f.Managed = l.Slot, !l.Slot.IsZero()
			}
		}
	}
	if t := b.traffic(now, now.Add(time.Second)); len(t.Arrivals)+len(t.Departures) > 0 {
		if err := b.air.Add(t); err != nil {
			panic(err) // the catalog and the airspace disagree
		}
	}
}

func (b *bridge) adopt(f *engine.Flight) {
	id := b.legs[key(f.Callsign, f.Departure)]
	l := b.w.Legs[id]
	if l == nil {
		return
	}
	f.Leg, f.Tail = id, l.Tail
	if c := b.w.Crews[l.Crew]; c != nil {
		f.Crew.ID, f.Crew.Traits, f.Crew.Fatigue = c.ID, b.w.Traits(c), b.w.Fatigue(c, b.w.Now)
	}
	f.Area = area(l.Airline)
	if f.Departure {
		f.Filed.Ready = latest(f.Filed.Ready, l.Ready())
		// The clearance comes while the others are still at work.
		h := fnv.New32a()
		h.Write([]byte(id))
		f.Filed.Clear = f.Filed.Ready.Add(-time.Duration(6+h.Sum32()%14) * time.Minute)
		f.Slot, f.Managed = l.Slot, !l.Slot.IsZero()
		b.flights[id] = f
	}
}

// airlineOf returns the letters a callsign begins with: N for N123AB.
func airlineOf(callsign string) string {
	if i := strings.IndexFunc(callsign, unicode.IsDigit); i > 0 {
		return callsign[:i]
	}
	return callsign
}

func area(airline string) string {
	switch airline {
	case "FDX", "UPS", "GTI", "ABX", "ATN", "CKS", "WGN":
		return "cargo"
	case "N", "EJA", "LXJ", "JTL", "WUP", "XOJ", "TWY":
		return "ga"
	}
	return "terminal"
}

func (b *bridge) Departure(f *engine.Flight)             { b.adopt(f) }
func (b *bridge) Arrival(f *engine.Flight)               { b.adopt(f) }
func (b *bridge) Pushed(f *engine.Flight, now time.Time) { b.w.LeftGate(f.Leg, now) }
func (b *bridge) Returned(f *engine.Flight, why string, wait time.Duration, now time.Time) {
	b.w.Returned(f.Leg, why, wait, now)
}
func (b *bridge) Took(f *engine.Flight, now time.Time) {
	b.w.Departed(f.Leg, now)
}
func (b *bridge) Diverted(callsign, to, reason string, now time.Time) {
	b.w.Diverted(b.legs[key(callsign, false)], to, reason, now)
}
func (b *bridge) Parked(f *engine.Flight, now time.Time) {
	b.w.Landed(f.Leg, f.On)
	b.w.Parked(f.Leg, now)
}

// steady is made-up traffic for practice: so many flights an hour, half of
// them arrivals.
// They come in waves, with quiet minutes in between, and not one like the other.
// quiet leaves out those that would be there at the start, and even leaves out
// the waves: checks and scenarios are as busy as they say all the time.
func steady(c *viceair.Catalog, start time.Time, length time.Duration, rate int, seed uint64, quiet, even bool) viceair.Traffic {
	var t viceair.Traffic
	r := rand.New(rand.NewPCG(seed, 0x57ead))
	used := map[string]bool{}
	one := func(rs []viceair.Route, at time.Time) viceair.Flight {
		rt := rs[r.IntN(len(rs))]
		cs := ""
		for cs == "" || used[cs] {
			cs = fmt.Sprintf("%s%d", rt.Airline, 100+r.IntN(5000))
		}
		used[cs] = true
		return viceair.Flight{Callsign: cs, Type: rt.Types[r.IntN(len(rt.Types))], Route: rt, At: at}
	}
	mean := 2 * time.Hour / time.Duration(max(rate, 1))
	wave := time.Duration(34+r.IntN(14)) * time.Minute // from one busy time to the next
	// next draws the time to the next flight. phase puts the departures after
	// the arrivals that they came in as.
	flights := func(from time.Time, phase float64, rs []viceair.Route, add func(time.Time)) {
		if len(rs) == 0 {
			return // the scenario has none
		}
		for at := from; ; {
			busy := 1 + 0.55*math.Sin(2*math.Pi*(float64(at.Sub(start))/float64(wave)-phase))
			if even {
				busy = 1
			}
			at = at.Add(time.Duration(float64(mean) / busy * (0.35 + 1.3*r.Float64())))
			if !at.Before(start.Add(length)) {
				return
			}
			if !quiet || !at.Before(start.Add(4*time.Minute)) {
				add(at)
			}
		}
	}
	first := r.Float64()
	flights(start.Add(-viceair.Warmup), first, c.Arrivals, func(at time.Time) { t.Arrivals = append(t.Arrivals, one(c.Arrivals, at)) })
	flights(start.Add(-15*time.Minute), first+0.35, c.Departures, func(at time.Time) { t.Departures = append(t.Departures, one(c.Departures, at)) })
	slices.SortStableFunc(t.Arrivals, func(a, b viceair.Flight) int { return cmp.Compare(a.At.Unix(), b.At.Unix()) })
	return t
}

// ImportTraffic reads flight records for the home airport; see
// world.ImportHistory.
func (e *Env) ImportTraffic(files []string) (*world.History, error) {
	if _, err := e.catalog(); err != nil { // it loads the list of airports
		return nil, err
	}
	return world.ImportHistory(e.Facility.ID, files, ICAO)
}

// ShippedTraffic is the traffic that new worlds rest on unless the player
// has imported other records, or nil if there is none for the home airport.
func (e *Env) ShippedTraffic() (*world.History, error) {
	b, err := atcres.FS.ReadFile("traffic/" + strings.ToLower(e.Facility.ID) + ".json")
	if err != nil {
		return nil, nil
	}
	return world.ParseHistory(b, e.Facility.ID)
}

// ICAO gives the code of an airport in the United States from the three
// letters that airlines use, or "".
func ICAO(iata string) string {
	for _, p := range []string{"K", "P", "T"} { // Hawaii and Alaska, and Puerto Rico
		if _, ok := db.DB.Airports[av.ICAOAirportCode(p+iata)]; ok && len(iata) == 3 {
			return p + iata
		}
	}
	return ""
}

// Flows lists the traffic management programs that are in force.
func (b *bridge) Flows() []engine.Flow {
	var fs []engine.Flow
	for _, p := range b.w.Programs {
		if !p.Over && p.Airport != b.w.Net.Home {
			fs = append(fs, engine.Flow{ID: p.ID, Airport: p.Airport, Text: p.Advisory()})
		}
	}
	return fs
}
