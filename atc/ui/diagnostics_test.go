package ui

import (
	"archive/zip"
	"io"
	"strings"
	"testing"
	"time"
)

// The file for a problem report has what is needed to play the shift again, and
// not the player's name.
func TestDiagnostics(t *testing.T) {
	w := open(t)
	w.do("create", `{"name":"Quillon Farthing","mode":"sandbox","seed":7}`)
	w.do("begin", `{"kind":"practice","positions":["RIC_GND"],"minutes":30,"rate":20,"calm":true}`)
	w.s.mu.Lock()
	for range 120 {
		w.s.g.Shift.Step()
	}
	w.s.sampled = time.Time{}
	w.s.watch(3 * time.Millisecond)
	w.s.mu.Unlock()
	code, body := w.get("/api/diagnostics")
	if code != 200 {
		t.Fatalf("%d: %s", code, body)
	}
	z, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		got[f.Name] = string(b)
		if strings.Contains(string(b), "Quillon") {
			t.Errorf("the player's name is in %s", f.Name)
		}
	}
	for _, name := range []string{"info.json", "samples.json", "setup.json", "inputs.json", "events.jsonl", "radio.txt", "speech_times.json"} {
		if len(got[name]) < 3 {
			t.Errorf("%s is missing or empty", name)
		}
	}
	if !strings.Contains(got["samples.json"], `"step_ms": `) {
		t.Error("no samples")
	}
}
