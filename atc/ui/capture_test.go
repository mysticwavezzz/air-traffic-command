package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
)

// hold presses the key on a line, has the recognizer take its time while
// something happens, and returns what became of the words. then is the line the
// page is on when the key comes up, which must not matter.
func (w *window) hold(e *ears, id string, call, then int, words string, meanwhile func()) heard {
	w.t.Helper()
	r, err := w.c.Post(fmt.Sprintf("%s/api/key?down=1&capture=%s&call=%d", w.url, id, call), "", nil)
	if err != nil || r.StatusCode != 200 {
		w.t.Fatal(err, r)
	}
	r.Body.Close()
	e.mu.Lock()
	e.words, e.slow = words, meanwhile
	e.mu.Unlock()
	defer func() { e.mu.Lock(); e.slow = nil; e.mu.Unlock() }()
	r, err = w.c.Post(fmt.Sprintf("%s/api/radio?capture=%s&call=%d", w.url, id, then), "application/octet-stream", bytes.NewReader(make([]byte, 96000)))
	if err != nil {
		w.t.Fatal(err)
	}
	defer r.Body.Close()
	var h heard
	if err := json.NewDecoder(r.Body).Decode(&h); err != nil {
		w.t.Fatal(err)
	}
	return h
}

func (w *window) said() (radio int, unheard []string) {
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	for _, v := range w.s.g.Shift.Log.All() {
		switch v.Type {
		case "clearance.issued":
			if v.Actor == w.s.g.Shift.Player {
				radio++
			}
		case "radio.unheard":
			unheard = append(unheard, v.Data["reason"])
		}
	}
	return
}

// TestSlowRecognition checks that words go to where the key went down or
// nowhere, however long it takes to recognize them and whatever happens
// meanwhile.
func TestSlowRecognition(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_GND","RIC_DEL"`)
	e := w.speech()
	var f flight
	for i := 0; f.Callsign == ""; i++ {
		if i > 900 {
			t.Fatal("nobody calls")
		}
		for _, x := range w.state(1).Flights {
			if x.Wants != "" && x.Owner == "RIC_DEL" {
				f = x
			}
		}
	}
	order := f.Said + ", stand by"
	ring := func() int {
		w.do("act", `{"kind":"ring","from":"RIC_GND","to":"RIC_TWR","topic":"runway","text":"Crossing of runways"}`)
		for range 120 {
			for _, c := range w.state(1).Calls {
				if c.State == coord.Talking {
					return c.ID
				}
			}
		}
		t.Fatal("nobody answered")
		return 0
	}
	end := func(id int) func() {
		return func() {
			w.s.mu.Lock()
			defer w.s.mu.Unlock()
			_, _ = w.s.g.Shift.Act(engine.Input{Kind: engine.DoHangUp, ID: id, Outcome: "noted", Text: "roger"})
		}
	}

	// The call ends while the words are recognized. The page, which has moved
	// on to the radio by then, says so; the words stay off it.
	call := ring()
	h := w.hold(e, "a", call, 0, order, end(call))
	n, missed := w.said()
	if h.OK || !strings.Contains(h.Why, "call ended") || n != 0 {
		t.Errorf("the call ended: %+v, %d transmissions", h, n)
	}
	if len(missed) != 1 || !strings.Contains(missed[0], "call ended") {
		t.Errorf("the record: %q", missed)
	}

	// The other way round: a call comes up while something is said on the radio.
	h = w.hold(e, "b", 0, 1, order, func() { ring() })
	if n, _ = w.said(); !h.OK || n != 1 {
		t.Errorf("said on the radio: %+v, %d transmissions", h, n)
	}

	// The position is handed over meanwhile.
	h = w.hold(e, "c", 0, 0, order, func() {
		w.s.mu.Lock()
		defer w.s.mu.Unlock()
		_ = w.s.g.Shift.Board.Reconfigure([]coord.Change{{Position: "RIC_DEL", Staff: engine.AI + "RIC_DEL"}})
	})
	if n, _ = w.said(); h.OK || !strings.Contains(h.Why, "positions changed") || n != 1 {
		t.Errorf("handed over: %+v, %d transmissions", h, n)
	}

	// The shift ends meanwhile.
	h = w.hold(e, "d", 0, 0, order, func() { w.s.mu.Lock(); w.s.g.Shift.ID += "x"; w.s.mu.Unlock() })
	if h.OK || !strings.Contains(h.Why, "shift has ended") {
		t.Errorf("another shift: %+v", h)
	}
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	if w.s.voice.keyed || len(w.s.voice.begun) != 0 {
		t.Error("the key is stuck")
	}
}
