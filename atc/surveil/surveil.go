package surveil

import (
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/mmp/vice/atc/util"
)

// Source is a kind of sensor, or another way to know.
type Source string

const (
	Primary   Source = "primary"   // an echo: a place, and nothing else
	Secondary Source = "secondary" // the transponder's answer
	Broadcast Source = "adsb"
	Visual    Source = "visual" // from the tower's windows
	FlightPln Source = "flight_plan"
	Report    Source = "pilot"
)

// Observation is what one sensor saw at one time. What it could not know is
// not there: an echo has no altitude, which is not an altitude of zero.
type Observation struct {
	At       time.Time `json:"at"`
	Source   Source    `json:"source"`
	Lat      float64   `json:"lat"`
	Lon      float64   `json:"lon"`
	Altitude *int      `json:"altitude_ft,omitempty"`
	Code     string    `json:"code,omitempty"`
	Reported string    `json:"reported,omitempty"` // the identity it broadcasts
	Ident    bool      `json:"ident,omitempty"`
	Speed    *float64  `json:"speed_kt,omitempty"` // if it says so itself
	Course   *float64  `json:"course_true,omitempty"`
	// Reliability is from 0 to 1. Until says when it is too old to use.
	Reliability float64   `json:"reliability"`
	Until       time.Time `json:"until"`
}

// State says how much is known of a track.
type State string

const (
	Associated   State = "associated"   // with a flight plan
	Unassociated State = "unassociated" // a transponder without one
	Echo         State = "primary"      // an echo only
	Coasting     State = "coasting"     // moved on from what was seen last
	Lost         State = "lost"
)

// Track is an aircraft as the controllers see it.
type Track struct {
	ID       int    `json:"id"`
	Callsign string `json:"callsign,omitempty"` // of the flight plan it is associated with
	Reported string `json:"reported,omitempty"`
	State    State  `json:"state"`
	// Notes are doubts about it: wrong_code, duplicate_code, no_altitude,
	// ident, limited.
	Notes    []string  `json:"notes,omitempty"`
	Lat      float64   `json:"lat"`
	Lon      float64   `json:"lon"`
	Altitude *int      `json:"altitude_ft,omitempty"`
	AltAt    time.Time `json:"altitude_at,omitzero"`
	Speed    float64   `json:"speed_kt"`
	Course   float64   `json:"course_true"`
	Code     string    `json:"code,omitempty"`
	Seen     time.Time `json:"seen"`
	Begun    time.Time `json:"begun"`
	Sources  []Source  `json:"sources"`
	Airborne bool      `json:"airborne"`
	InSight  bool      `json:"in_sight,omitempty"` // of the tower
	Tail     []Observation

	of    string // the aircraft, which only the simulation knows
	known bool   // by sight
	sensed,
	seen time.Time
}

// Of is the aircraft that a track really is. It is for the simulation, for
// reviews and for tests, never for a display or a controller.
func (t *Track) Of() string { return t.of }

// Has reports whether a track has a note.
func (t *Track) Has(note string) bool { return slices.Contains(t.Notes, note) }

// Truth is where an aircraft really is.
type Truth struct {
	Callsign  string
	Lat, Lon  float64
	Altitude  float64 // feet
	Speed     float64 // over the ground, knots
	Course    float64 // true
	Airborne  bool
	Parked    bool
	Light     bool // a small one, harder to see
	NoPrimary bool
	// Known is set if the tower knows from its strips which one it is as long
	// as it sees it.
	Known bool
}

// Site is where the sensors are.
type Site struct {
	Lat, Lon, Elevation float64
	// Enroute has radars all around and a slower picture.
	Enroute bool
}

// System observes the traffic of one facility.
type System struct {
	Site     Site
	Avionics map[string]*Avionics // by callsign, of the aircraft
	Seed     uint64

	tracks map[string]*Track // by aircraft
	next   int
}

func New(site Site, seed uint64) *System {
	return &System{Site: site, Seed: seed, Avionics: map[string]*Avionics{}, tracks: map[string]*Track{}, next: 1}
}

// chance is the same for the same aircraft, purpose and time in every replay,
// and takes nothing from the numbers that others draw.
func (y *System) chance(callsign, what string, n int64) float64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strconv.FormatUint(y.Seed, 36) + callsign + what + strconv.FormatInt(n, 36)))
	x := h.Sum64()
	x ^= x >> 31
	x *= 0x9e3779b97f4a7c15
	x ^= x >> 29
	return float64(x>>11) / (1 << 53)
}

func (y *System) sweep() time.Duration {
	if y.Site.Enroute {
		return 12 * time.Second
	}
	return 5 * time.Second
}

const (
	broadcastRate = time.Second
	coastFor      = 30 * time.Second
	rememberFor   = 10 * time.Minute
	wrongAfter    = 8 * time.Second // a new code is believed after this
)

// horizon is how far, in miles, an antenna sees something at a height above it.
func horizon(feet float64) float64 { return 1.23 * (math.Sqrt(math.Max(0, feet)) + math.Sqrt(80)) }

// Miles is the distance between two places.
func Miles(lat, lon, lat2, lon2 float64) float64 {
	return math.Hypot(lat2-lat, (lon2-lon)*math.Cos((lat+lat2)*math.Pi/360)) * 60
}

func move(lat, lon, course, miles float64) (float64, float64) {
	s, c := math.Sincos(course * math.Pi / 180)
	return lat + miles*c/60, lon + miles*s/60/math.Cos(lat*math.Pi/180)
}

// Weather is what limits the view from the tower.
type Weather struct {
	Visibility float64 // statute miles
	Ceiling    float64 // feet above the field, 0 if there is none
}

// Step observes everything once. plans gives the callsign of each flight plan
// by its code.
func (y *System) Step(now time.Time, traffic []Truth, plans map[string]string, wx Weather) {
	here := map[string]bool{}
	for _, t := range traffic {
		here[t.Callsign] = true
		y.observe(now, t, wx)
	}
	assigned := map[string]string{} // code by callsign
	for code, cs := range plans {
		assigned[cs] = code
	}
	codes := map[string]int{}
	for _, t := range y.tracks {
		if t.Code != "" && t.Code != "1200" && t.State != Lost && now.Sub(t.sensed) < coastFor {
			codes[t.Code]++
		}
	}
	taken := map[string]*Track{} // the track of each flight plan
	for _, k := range util.Keys(y.tracks) {
		if t := y.tracks[k]; t.Callsign != "" && t.State != Lost {
			taken[t.Callsign] = t
		}
	}
	for _, k := range util.Keys(y.tracks) {
		t := y.tracks[k]
		age := now.Sub(t.sensed)
		if t.sensed.IsZero() {
			age = now.Sub(t.seen)
		}
		if age > rememberFor || !here[k] && age > coastFor {
			delete(y.tracks, k)
			continue
		}
		if age > coastFor && now.Sub(t.seen) > 5*time.Second {
			t.State, t.Notes = Lost, nil
			continue
		}
		y.know(now, t, plans, assigned, codes, taken)
	}
}

func (y *System) observe(now time.Time, a Truth, wx Weather) {
	v := y.Avionics[a.Callsign]
	if v == nil {
		v = &Avionics{Mode: Altitude, Encoder: true, ADSB: ADSBReady}
	}
	away := Miles(y.Site.Lat, y.Site.Lon, a.Lat, a.Lon)
	up := a.Altitude - y.Site.Elevation
	sees := away < horizon(up)
	if y.Site.Enroute {
		sees = a.Altitude > 1500
	}
	var obs []Observation
	n := now.Unix()
	altitude := func() *int {
		if v.Mode != Altitude || !v.Encoder {
			return nil
		}
		x := int(math.Round(a.Altitude/100)) * 100
		return &x
	}
	ident := now.Before(v.Ident)
	near := !y.Site.Enroute && away < 4
	if v.Broadcasts() && (sees || near) && y.chance(a.Callsign, "adsb", n) > 0.02 {
		sp, cr := math.Round(a.Speed), a.Course
		obs = append(obs, Observation{At: now, Source: Broadcast, Lat: a.Lat, Lon: a.Lon, Altitude: altitude(), Code: v.Code, Reported: a.Callsign, Ident: ident,
			Speed: &sp, Course: &cr, Reliability: 0.98, Until: now.Add(4 * time.Second)})
	}
	sweep := int64(y.sweep() / time.Second)
	// Each aircraft is under the beam at its own moment.
	if (n+int64(y.chance(a.Callsign, "azimuth", 0)*float64(sweep)))%sweep == 0 && a.Airborne && sees {
		k := n / sweep
		life := now.Add(y.sweep()*5/2 + time.Second)
		if v.Transmits() && y.chance(a.Callsign, "secondary", k) > 0.03 {
			obs = append(obs, Observation{At: now, Source: Secondary, Lat: a.Lat, Lon: a.Lon, Altitude: altitude(), Code: v.Code, Ident: ident, Reliability: 0.95, Until: life})
		}
		if !a.NoPrimary && y.chance(a.Callsign, "primary", k) > 0.12 {
			obs = append(obs, Observation{At: now, Source: Primary, Lat: a.Lat, Lon: a.Lon, Reliability: 0.8, Until: life})
		}
	}
	far := 9.0
	if a.Light {
		far = 5
	}
	inSight := !y.Site.Enroute && away*1.15 < math.Min(far*1.15, wx.Visibility) && (!a.Airborne || wx.Ceiling == 0 || up < wx.Ceiling)
	if inSight {
		obs = append(obs, Observation{At: now, Source: Visual, Lat: a.Lat, Lon: a.Lon, Reliability: 0.6, Until: now.Add(2 * time.Second)})
	}
	t := y.tracks[a.Callsign]
	if t == nil {
		if len(obs) == 0 {
			return
		}
		t = &Track{ID: y.next, Begun: now, of: a.Callsign, Lat: a.Lat, Lon: a.Lon}
		y.next++
		y.tracks[a.Callsign] = t
	}
	t.InSight, t.known = inSight, inSight && a.Known
	if inSight {
		t.seen = now
	}
	if len(obs) == 0 {
		if t.State != Lost && !t.sensed.IsZero() && a.Airborne {
			// Nobody saw it. It is moved on as it went before, wherever it
			// may really be.
			t.Lat, t.Lon = move(t.Lat, t.Lon, t.Course, t.Speed/3600)
		}
		return
	}
	best := obs[0]
	if t.State == Lost && best.Source != Visual {
		t.Begun = now
	}
	if best.Source == Visual && now.Sub(t.sensed) < y.sweep()*3 && a.Airborne {
		// The radar's picture stays the radar's.
		t.Lat, t.Lon = move(t.Lat, t.Lon, t.Course, t.Speed/3600)
		return
	}
	if best.Source != Visual {
		t.sensed, t.Seen = now, now
		if best.Speed != nil {
			t.Speed, t.Course = *best.Speed, *best.Course
		} else if last := t.before(now, 9*time.Second); last != nil {
			dt := now.Sub(last.At).Hours()
			d := Miles(last.Lat, last.Lon, best.Lat, best.Lon)
			t.Speed = math.Round(d / dt)
			if d > 0.02 {
				t.Course = math.Mod(math.Atan2((best.Lon-last.Lon)*math.Cos(best.Lat*math.Pi/180), best.Lat-last.Lat)*180/math.Pi+360, 360)
			}
		}
	} else {
		t.Seen = now
		t.Speed, t.Course = a.Speed, a.Course // plain to see
	}
	t.Lat, t.Lon, t.Airborne = best.Lat, best.Lon, a.Airborne
	t.Sources = t.Sources[:0]
	for _, o := range obs {
		t.Sources = append(t.Sources, o.Source)
	}
	if best.Source == Broadcast || best.Source == Secondary {
		t.Altitude, t.Code = best.Altitude, best.Code
		if best.Altitude != nil {
			t.AltAt = now
		}
		if best.Reported != "" {
			t.Reported = best.Reported
		}
	} else if best.Source == Primary && now.Sub(t.answered()) > y.sweep()*3 {
		t.Altitude, t.Code, t.Reported = nil, "", ""
	}
	if best.Source != Visual {
		t.Tail = append(t.Tail, best)
		if len(t.Tail) > 24 {
			t.Tail = slices.Delete(t.Tail, 0, len(t.Tail)-24)
		}
	}
}

// before is the latest observation that is at least so old.
func (t *Track) before(now time.Time, age time.Duration) *Observation {
	for i := len(t.Tail) - 1; i >= 0; i-- {
		if now.Sub(t.Tail[i].At) >= age {
			return &t.Tail[i]
		}
	}
	return nil
}

// steady reports whether it has sent the same code for a while.
func (t *Track) steady(now time.Time) bool {
	for i := len(t.Tail) - 1; i >= 0; i-- {
		if o := t.Tail[i]; o.Source != Primary && o.Code != t.Code {
			return false
		} else if now.Sub(o.At) > wrongAfter {
			return true
		}
	}
	return false
}

// answered is when its transponder was last heard.
func (t *Track) answered() time.Time {
	for i := len(t.Tail) - 1; i >= 0; i-- {
		if t.Tail[i].Source != Primary {
			return t.Tail[i].At
		}
	}
	return time.Time{}
}

// know says who a track is. An association once made is kept as long as the
// track is unbroken, because a controller knows who it was.
func (y *System) know(now time.Time, t *Track, plans, assigned map[string]string, codes map[string]int, taken map[string]*Track) {
	was := t.State
	t.Notes = nil
	if was == Lost {
		t.Callsign = "" // it has to be identified again
	}
	if t.Code != "" && now.Sub(t.Begun) >= time.Second {
		if cs := plans[t.Code]; cs != "" && cs != t.Callsign && (taken[cs] == nil || taken[cs] == t) && (t.Callsign == "" || assigned[t.Callsign] != t.Code) {
			if t.Callsign == "" || t.steady(now) && taken[cs] == nil {
				t.Callsign, taken[cs] = cs, t
			}
		}
	}
	if t.known && t.Callsign == "" && taken[t.of] == nil {
		t.Callsign, taken[t.of] = t.of, t
	}
	if t.Callsign != "" && !t.known && assigned[t.Callsign] == "" && len(assigned) > 0 && t.Code != "" {
		t.Callsign = "" // its flight plan is gone
	}
	switch {
	case t.sensed.IsZero() || now.Sub(t.sensed) > y.sweep()*3:
		t.State = Coasting
		if now.Sub(t.seen) < 3*time.Second {
			t.State = Unassociated
			t.Notes = append(t.Notes, "limited")
			if t.Callsign != "" {
				t.State = Associated
			}
			t.Altitude, t.Code = nil, ""
		}
	case t.Callsign != "":
		t.State = Associated
	case t.Code == "":
		t.State = Echo
	default:
		t.State = Unassociated
	}
	if t.State == Coasting {
		return
	}
	if t.Code != "" && t.Callsign != "" && assigned[t.Callsign] != t.Code {
		t.Notes = append(t.Notes, "wrong_code")
	}
	if t.Code != "" && codes[t.Code] > 1 {
		t.Notes = append(t.Notes, "duplicate_code")
	}
	if t.Altitude == nil && t.Airborne {
		t.Notes = append(t.Notes, "no_altitude")
	}
	if n := len(t.Tail); n > 0 && t.Tail[n-1].Ident {
		t.Notes = append(t.Notes, "ident")
	}
}

// Tracks returns what is on the displays, by number. Tracks that are lost are
// left out.
func (y *System) Tracks() []*Track {
	var ts []*Track
	for _, t := range y.tracks {
		if t.State != Lost && t.State != "" {
			ts = append(ts, t)
		}
	}
	slices.SortFunc(ts, func(a, b *Track) int { return a.ID - b.ID })
	return ts
}

// Find returns the track that is associated with a callsign, or nil.
func (y *System) Find(callsign string) *Track {
	if t := y.tracks[callsign]; t != nil && t.Callsign == callsign && t.State != Lost {
		return t
	}
	for _, k := range util.Keys(y.tracks) {
		if t := y.tracks[k]; t.Callsign == callsign && t.State != Lost {
			return t
		}
	}
	return nil
}

// TrackOf returns the track of an aircraft whether or not anybody knows whose
// it is. It is for the simulation, not for a display.
func (y *System) TrackOf(aircraft string) *Track { return y.tracks[aircraft] }

// Associate ties a track to a flight plan by hand, as a controller does after
// identifying an aircraft. It takes it from any other track.
func (y *System) Associate(id int, callsign string) bool {
	var to *Track
	for _, t := range y.tracks {
		if t.ID == id && t.State != Lost {
			to = t
		}
	}
	if to == nil {
		return false
	}
	for _, t := range y.tracks {
		if t.Callsign == callsign {
			t.Callsign = ""
		}
	}
	to.Callsign = callsign
	return true
}

// Rename follows an aircraft that gets another callsign, for its next flight.
func (y *System) Rename(from, to string) {
	if v := y.Avionics[from]; v != nil {
		y.Avionics[to] = v
		delete(y.Avionics, from)
	}
	delete(y.tracks, from)
}

// Forget drops an aircraft that is gone.
func (y *System) Forget(callsign string) { delete(y.Avionics, callsign) }
