package ui

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/util"
)

// A file for whoever looks into a problem: how the program ran on this
// computer, and what was said and done in the shift. It is made when somebody
// asks for it and stays on this computer; nothing is sent anywhere. It has no
// recordings, and calls the player "player".

// sample is how the program was doing at one time.
type sample struct {
	At        time.Time `json:"at"`
	Shift     string    `json:"shift,omitempty"` // the time in the shift
	Rate      int       `json:"rate"`            // simulated seconds a second
	HeapMB    uint64    `json:"heap_mb"`
	SystemMB  uint64    `json:"system_mb"` // of the program itself, without the speech models
	Routines  int       `json:"routines"`
	StepMS    float64   `json:"step_ms"` // the slowest second of the simulation since the last sample
	Aircraft  int       `json:"aircraft"`
	Queued    int       `json:"queued"` // calls that wait for their frequency
	Uses      int       `json:"uses"`   // transmissions so far
	Blocked   int       `json:"blocked"`
	Listening bool      `json:"listens"`
	Speaking  bool      `json:"speaks"`
}

// watch notes how long a step took, and once a minute how the program is doing.
// The caller holds s.mu.
func (s *Server) watch(took time.Duration) {
	s.slowest = max(s.slowest, took)
	now := time.Now()
	if now.Sub(s.sampled) < time.Minute {
		return
	}
	s.sampled = now
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	x := sample{At: now, Rate: s.rate, HeapMB: m.HeapAlloc >> 20, SystemMB: m.Sys >> 20, Routines: runtime.NumGoroutine(), StepMS: float64(s.slowest.Microseconds()) / 1000,
		Listening: s.voice.Listens, Speaking: s.voice.Speaks}
	s.slowest = 0
	if g := s.g; g != nil && g.Shift != nil {
		x.Shift, x.Aircraft = g.Shift.Now().UTC().Format("15:04:05Z"), len(g.Shift.Surf.All())+len(g.Shift.Air.Targets())
		for _, k := range util.Keys(g.Shift.Channels) {
			c := g.Shift.Channels[k]
			x.Queued, x.Uses, x.Blocked = x.Queued+len(c.Queue), x.Uses+c.Uses, x.Blocked+c.Blocks
		}
	}
	if s.samples = append(s.samples, x); len(s.samples) > 24*60 {
		s.samples = s.samples[1:]
	}
}

// diagnostics writes the file.
func (s *Server) diagnostics(w http.ResponseWriter, r *http.Request) {
	files := map[string]any{}
	s.mu.Lock()
	info := map[string]any{"program": game.App, "behavior": engine.Behavior, "made": time.Now().UTC(), "system": runtime.GOOS + "/" + runtime.GOARCH, "processors": runtime.NumCPU(),
		"go": runtime.Version(), "speech": s.voice.voiced, "browser": r.UserAgent(), "last_problem": s.trouble, "note": "No sound recordings and no names of real people are in this file. Nothing was sent anywhere."}
	files["samples.json"] = slices.Clone(s.samples)
	files["speech_times.json"] = slices.Clone(s.voice.latency)
	var events []event.Event
	var talk []radio.Transmission
	player := ""
	if g := s.g; g != nil {
		info["mode"] = g.Profile.Mode
		if sh := g.Shift; sh != nil {
			player = sh.Player
			events, talk = sh.Log.All(), slices.Clone(sh.Radio)
			info["shift"] = map[string]any{"id": sh.ID, "kind": sh.Kind, "seed": sh.Seed, "positions": sh.Board.Works(player), "start": sh.Start(), "now": sh.Now(), "findings": sh.Findings}
			// With these the shift can be played again exactly as it was.
			files["setup.json"], files["inputs.json"] = sh.Setup, slices.Clone(sh.Inputs)
		} else if n := len(g.Profile.Shifts); n > 0 {
			id := g.Profile.Shifts[n-1].Session
			if d, err := g.Debrief(id); err == nil {
				info["shift"] = map[string]any{"id": id, "report": d.Report}
				files["setup.json"], files["inputs.json"], files["timeline.json"] = d.Record.Setup, d.Record.Inputs, d.Timeline
				player = d.Record.Setup.Player
			} else {
				info["shift_problem"] = err.Error()
			}
		}
	}
	s.mu.Unlock()

	hide := func(b []byte) []byte {
		if len(player) < 3 || player == "player" {
			return b
		}
		return []byte(strings.ReplaceAll(string(b), player, "player"))
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="atc-diagnostics-%s.zip"`, time.Now().Format("20060102-1504")))
	z := zip.NewWriter(w)
	put := func(name string, f func(io.Writer) error) {
		if x, err := z.Create(name); err == nil {
			_ = f(x)
		}
	}
	files["info.json"] = info
	for _, name := range util.Keys(files) {
		put(name, func(w io.Writer) error {
			b, err := json.MarshalIndent(files[name], "", " ")
			if err == nil {
				_, err = w.Write(hide(b))
			}
			return err
		})
	}
	if len(events) > 0 {
		put("events.jsonl", func(w io.Writer) error {
			for _, e := range events {
				b, err := json.Marshal(e)
				if err != nil {
					return err
				}
				if _, err := w.Write(append(hide(b), '\n')); err != nil {
					return err
				}
			}
			return nil
		})
		put("radio.txt", func(w io.Writer) error {
			for _, t := range talk {
				mark := ""
				if t.Blocked {
					mark = " [blocked]"
				}
				if _, err := fmt.Fprintf(w, "%s %-8s %-9s %s%s\n", t.Start.UTC().Format("15:04:05"), t.Channel, t.From, hide([]byte(t.Text)), mark); err != nil {
					return err
				}
			}
			return nil
		})
	}
	_ = z.Close()
}
