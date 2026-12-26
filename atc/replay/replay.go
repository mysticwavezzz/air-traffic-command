// Package replay looks at sessions again. A recording has the positions of
// all aircraft every few seconds, for moving through a session quickly; the
// recorded inputs reproduce any moment exactly, by running the session again.
package replay

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/event"
)

// Every is how many seconds are between two frames.
const Every = 5

// Mark is where an aircraft was.
type Mark struct {
	Callsign string  `json:"c"`
	Lat      float64 `json:"a"`
	Lon      float64 `json:"o"`
	Altitude int     `json:"h,omitempty"`
	Heading  int     `json:"d"`
	Speed    int     `json:"s,omitempty"`
	Phase    string  `json:"p,omitempty"`
	Owner    string  `json:"w,omitempty"`
}

// Seen is a track as it was displayed.
type Seen struct {
	Track    int     `json:"n"`
	Callsign string  `json:"c,omitempty"`
	Lat      float64 `json:"a"`
	Lon      float64 `json:"o"`
	Altitude *int    `json:"h,omitempty"`
	Course   int     `json:"d"`
	Speed    int     `json:"s,omitempty"`
	Code     string  `json:"q,omitempty"`
	State    string  `json:"t,omitempty"` // "" if associated with a flight plan
	Airborne bool    `json:"f,omitempty"`
}

// Frame is one moment.
type Frame struct {
	Tick  int    `json:"t"`
	Marks []Mark `json:"m"`
	// Seen is what the displays showed at the time. Recordings of earlier
	// versions do not have it.
	Seen []Seen `json:"v,omitempty"`
}

// Recording belongs to a session.
type Recording struct {
	Start  time.Time `json:"start"`
	Frames []Frame   `json:"frames"`
}

// Record adds a frame when one is due. It is called after every step.
func (r *Recording) Record(s *engine.Session) {
	tick := s.Metrics().Ticks
	if len(r.Frames) == 0 {
		// Ticks count from when the session was made, which can be some minutes
		// before the shift that is recorded.
		r.Start = s.Now().Add(-time.Duration(s.Metrics().Ticks) * time.Second)
	} else if tick < r.Frames[len(r.Frames)-1].Tick+Every {
		return
	}
	r.Frames = append(r.Frames, Snapshot(s))
}

func round(x float64, places int) float64 {
	p := math.Pow10(places)
	return math.Round(x*p) / p
}

// Snapshot is where everything is now.
func Snapshot(s *engine.Session) Frame {
	f := Frame{Tick: s.Metrics().Ticks}
	for _, a := range s.Surf.All() {
		lat, lon := s.F.Unproject(a.P)
		f.Marks = append(f.Marks, Mark{a.Callsign, round(lat, 5), round(lon, 5), 0, int(a.Heading), int(a.Speed), string(a.Phase), s.Board.Owners[a.Callsign]})
	}
	for _, t := range s.Air.Targets() {
		if !t.Airborne || s.Surf.Get(t.Callsign) != nil {
			continue
		}
		f.Marks = append(f.Marks, Mark{t.Callsign, round(t.Lat, 5), round(t.Lon, 5), int(t.Altitude), int(t.Heading), int(t.Speed), "airborne", s.Board.Owners[t.Callsign]})
	}
	for _, k := range s.Eyes.Tracks() {
		v := Seen{k.ID, k.Callsign, round(k.Lat, 5), round(k.Lon, 5), k.Altitude, int(k.Course), int(k.Speed), k.Code, string(k.State), k.Airborne}
		if v.State == "associated" {
			v.State = ""
		}
		f.Seen = append(f.Seen, v)
	}
	slices.SortFunc(f.Marks, func(a, b Mark) int { return strings.Compare(a.Callsign, b.Callsign) })
	return f
}

// At returns the picture at a tick, with positions between frames filled in.
func (r *Recording) At(tick int) (Frame, bool) {
	n := len(r.Frames)
	if n == 0 {
		return Frame{}, false
	}
	i, exact := slices.BinarySearchFunc(r.Frames, tick, func(f Frame, t int) int { return f.Tick - t })
	switch {
	case exact:
		return r.Frames[i], true
	case i == 0:
		return r.Frames[0], true
	case i == n:
		return r.Frames[n-1], true
	}
	a, b := r.Frames[i-1], r.Frames[i]
	k := float64(tick-a.Tick) / float64(b.Tick-a.Tick)
	next := map[string]Mark{}
	for _, m := range b.Marks {
		next[m.Callsign] = m
	}
	f := Frame{Tick: tick}
	for _, m := range a.Marks {
		if o, ok := next[m.Callsign]; ok {
			m.Lat, m.Lon = m.Lat+(o.Lat-m.Lat)*k, m.Lon+(o.Lon-m.Lon)*k
			m.Altitude += int(float64(o.Altitude-m.Altitude) * k)
			m.Heading = (m.Heading + int(math.Remainder(float64(o.Heading-m.Heading), 360)*k) + 360) % 360
			m.Speed += int(float64(o.Speed-m.Speed) * k)
		}
		f.Marks = append(f.Marks, m)
	}
	return f, true
}

// Pack compresses a recording for storage.
func (r *Recording) Pack() ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if err := json.NewEncoder(z).Encode(r); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Unpack reads a recording that was packed.
func Unpack(b []byte) (*Recording, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("recording: %w", err)
	}
	b, err = io.ReadAll(io.LimitReader(z, 1<<30))
	if err != nil {
		return nil, fmt.Errorf("recording: %w", err)
	}
	r := &Recording{}
	return r, json.Unmarshal(b, r)
}

// Moment is an entry of the timeline, to jump to.
type Moment struct {
	Tick  int       `json:"tick"`
	At    time.Time `json:"at"`
	Seq   uint64    `json:"seq"`
	Kind  string    `json:"kind"` // finding, runway, radio, handoff, phone, position or flight
	Text  string    `json:"text"`
	About string    `json:"about,omitempty"` // a callsign or position
}

// Timeline lists the moments of a session worth going to. kinds and about
// narrow it down if they are not empty.
func Timeline(start time.Time, events []event.Event, about string, kinds ...string) []Moment {
	var out []Moment
	for _, e := range events {
		kind, text := describe(e)
		if kind == "" || len(kinds) > 0 && !slices.Contains(kinds, kind) || about != "" && e.Entity != about && e.Actor != about {
			continue
		}
		// What happens during a step has the time of its start or its end; it
		// has certainly happened a second later.
		out = append(out, Moment{int(e.Time.Sub(start)/time.Second) + 1, e.Time, e.Seq, kind, text, e.Entity})
	}
	return out
}

func describe(e event.Event) (kind, text string) {
	d := e.Data
	switch e.Type {
	case "rule.finding":
		return "finding", d["severity"] + ": " + d["text"]
	case "radio.transmission":
		return "radio", e.Actor + ": " + d["text"]
	case "radio.blocked":
		return "radio", e.Actor + ": (blocked) " + d["text"]
	case "radio.unclear":
		return "radio", e.Actor + ": \"" + d["text"] + "\" was not understood: " + d["reason"]
	case "radio.unheard":
		return "radio", e.Actor + " said something that was not recognized: " + d["reason"]
	case "center.flow":
		return "traffic", d["what"]
	case "staffing.suggested":
		return "staffing", d["text"]
	case "flight.departed":
		return "flight", e.Entity + " took off from runway " + d["runway"]
	case "flight.landed":
		return "flight", e.Entity + " landed on runway " + d["runway"]
	case "flight.go_around":
		return "flight", e.Entity + " went around"
	case "flight.arrived":
		return "flight", e.Entity + " parked at " + d["stand"]
	case "runway.flow":
		return "runway", "configuration " + d["flow"]
	case "runway.occupied":
		return "runway", e.Entity + " on runway " + d["runway"]
	case "field.close", "field.reopen":
		return "runway", e.Entity + " " + strings.TrimPrefix(e.Type, "field.") + " " + d["reason"]
	case "handoff.offered", "handoff.accepted", "handoff.rejected", "handoff.recalled", "handoff.expired":
		return "handoff", e.Entity + " " + strings.TrimPrefix(e.Type, "handoff.") + ", " + d["from"] + " to " + d["to"]
	case "phone.ringing", "phone.talking", "phone.ended", "phone.missed":
		return "phone", d["from"] + " to " + d["to"] + " " + strings.TrimPrefix(e.Type, "phone.") + " " + d["outcome"]
	case "position.opened", "position.combined", "relief.complete":
		return "position", e.Entity + " " + strings.Replace(e.Type, ".", " ", 1) + " " + d["staff"] + d["into"] + d["on"]
	}
	return "", ""
}

// Player runs a session again and stops anywhere.
type Player struct {
	// Make returns the session's configuration, with its airspace as it was
	// at the start.
	Make   func() (engine.Config, error)
	Inputs []engine.Input
	Ticks  int // how long the session was

	s *engine.Session
}

// ErrDifferent means that a session did not run the way it did when it was
// recorded, for example because the program has changed since.
var ErrDifferent = errors.New("the replay differs from the recording")

// Seek goes to a tick, forward from where the player is or from the start
// again, and returns the session as it was then. It is only to be looked at.
func (p *Player) Seek(tick int) (*engine.Session, error) {
	tick = min(max(0, tick), p.Ticks)
	if p.s == nil || p.s.Metrics().Ticks > tick {
		cfg, err := p.Make()
		if err != nil {
			return nil, err
		}
		if p.s, err = engine.Replay(cfg, p.Inputs, tick, nil); err != nil {
			return nil, err
		}
		return p.s, nil
	}
	p.s.Continue(p.Inputs, tick)
	return p.s, nil
}

// Verify plays the whole session and compares it with the digest it ended
// with.
func (p *Player) Verify(digest string) error {
	s, err := p.Seek(p.Ticks)
	if err != nil {
		return err
	}
	if s.Digest() != digest {
		return ErrDifferent
	}
	return nil
}
