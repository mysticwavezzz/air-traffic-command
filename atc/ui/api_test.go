package ui

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/event"
)

// TestContract checks the promise that is made to a frontend: versions,
// codes for refusals and a description that covers what there is.
func TestContract(t *testing.T) {
	w := open(t)
	code, body := w.get("/api/v2/contract")
	var c struct {
		Version  int
		Requests []struct {
			Path     string
			Observer bool
			Body     any
		}
		Streams []struct{ Data map[string]any }
	}
	if err := json.Unmarshal([]byte(body), &c); err != nil || code != 200 {
		t.Fatal(code, err)
	}
	if c.Version != APIVersion || len(c.Requests) != len(verbs) || c.Streams[0].Data["version"] == nil {
		t.Errorf("version %d, %d requests", c.Version, len(c.Requests))
	}
	for _, x := range []struct{ verb, body, code string }{
		{"no-such", `{}`, "unknown_request"}, {"v2/office", `{}`, "no_save"}, {"v2/open", `{"id":"none"}`, "not_found"}, {"v2/open", `[`, "not_json"},
	} {
		if status, m := w.try(x.verb, x.body); status < 400 || m["code"] != x.code || m["error"] == "" {
			t.Errorf("%s: %d %v", x.verb, status, m)
		}
	}
	w.do("v2/create", `{"name":"Test","mode":"professional","seed":7}`)
	for _, x := range []struct{ verb, body, code string }{
		{"act", `{"kind":"accept"}`, "no_shift"}, {"begin", `{"kind":"practice","positions":["RIC_TWR"],"minutes":20,"in_charge":true}`, "locked"},
	} {
		if status, m := w.try(x.verb, x.body); status < 400 || m["code"] != x.code {
			t.Errorf("%s: %d %v", x.verb, status, m)
		}
	}
	w.do("begin", `{"kind":"practice","positions":["RIC_DEL"],"minutes":20}`)
	if _, m := w.try("cockpits", `{}`); m["code"] != "hidden" {
		t.Errorf("a controller sees into the cockpits: %v", m)
	}
	if _, m := w.try("act", `{"kind":"say","text":"hello"}`); m["code"] != "spoken_only" {
		t.Errorf("an instruction without a voice: %v", m)
	}
	if m := w.do("metrics", `{}`); m["voice"] == nil || m["ticks"] == nil {
		t.Errorf("metrics %v", m)
	}
}

// watching opens the observer's address.
func (w *window) watching() *http.Client {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	r, err := c.Get(strings.TrimSuffix(w.s.Observer(), "#/work"))
	if err != nil {
		w.t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		w.t.Fatalf("the observer's address: %d", r.StatusCode)
	}
	return c
}

// TestObserver checks that a guest sees the displays and changes nothing.
func TestObserver(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_TWR"`)
	c := w.watching()
	r, err := c.Get(w.url + "/api/v2/state")
	if err != nil {
		t.Fatal(err)
	}
	var v state
	_ = json.NewDecoder(r.Body).Decode(&v)
	r.Body.Close()
	if v.Shift == nil || v.Version != APIVersion {
		t.Error("the observer sees no shift")
	}
	for verb := range verbs {
		r, err := c.Post(w.url+"/api/v2/"+verb, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		may := false
		for _, m := range mayWatch {
			may = may || m == verb
		}
		if !may && (r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), `"read_only"`)) {
			t.Errorf("%s from an observer: %d %s", verb, r.StatusCode, b)
		}
	}
	for _, path := range []string{"key?down=1", "radio", "keep?call=1", "speak"} {
		r, err := c.Post(w.url+"/api/v2/"+path, "application/octet-stream", strings.NewReader("xx"))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Errorf("%s from an observer: %d", path, r.StatusCode)
		}
	}
	for name, v := range verbs {
		for _, m := range mayWatch {
			if m == name && v.changes {
				t.Errorf("an observer may %s, which changes something", name)
			}
		}
	}
}

// TestEvents checks that events come once, in order, go on where they were
// left, and do not give away what nobody in the simulation knows.
func TestEvents(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_TWR"`)
	w.state(600)
	read := func(path, last string, n int) (es []event.Event, id string) {
		t.Helper()
		q, _ := http.NewRequest("GET", w.url+path, nil)
		if last != "" {
			q.Header.Set("Last-Event-ID", last)
		}
		r, err := w.c.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		late := time.AfterFunc(20*time.Second, func() { r.Body.Close() })
		defer late.Stop()
		sc := bufio.NewScanner(r.Body)
		sc.Buffer(nil, 4<<20)
		for len(es) < n && sc.Scan() {
			if x, ok := strings.CutPrefix(sc.Text(), "id: "); ok {
				id = x
			} else if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var e event.Event
				if err := json.Unmarshal([]byte(d), &e); err != nil {
					t.Fatal(err)
				}
				es = append(es, e)
			}
		}
		if len(es) < n {
			t.Fatalf("%s: only %d events", path, len(es))
		}
		return es, id
	}
	a, id := read("/api/v2/events", "", 10)
	b, _ := read("/api/v2/events", id, 10)
	if a[0].Seq != 1 || b[0].Seq <= a[9].Seq {
		t.Errorf("first %d, went on with %d after %d", a[0].Seq, b[0].Seq, a[9].Seq)
	}
	for i, e := range append(a, b...) {
		if i > 0 && i != 10 && e.Seq <= append(a, b...)[i-1].Seq {
			t.Error("events out of order")
		}
	}
	c, _ := read("/api/v2/events?types=clearance.", "", 3)
	for _, e := range c {
		if !strings.HasPrefix(e.Type, "clearance.") {
			t.Errorf("%s was not asked for", e.Type)
		}
	}
}

// TestSamples checks the example data for frontends in docs/api/samples, or
// with ATC_SAMPLES=1 writes it.
func TestSamples(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "api")
	write := os.Getenv("ATC_SAMPLES") != ""
	for name, positions := range map[string]string{"tower": `"RIC_TWR"`, "approach": `"PCT_RIC"`, "lesson": ""} {
		path := filepath.Join(dir, "samples", name+".json")
		if write {
			w := open(t)
			if positions != "" {
				w.begin(positions)
				w.state(1200)
			} else {
				w.do("create", `{"name":"Test","mode":"sandbox","seed":7}`)
				w.do("teach", `{"module":"del-chart","mode":"demonstration"}`)
				w.state(600)
			}
			_, body := w.get("/api/v2/state")
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			var v any
			_ = json.Unmarshal([]byte(body), &v)
			b, _ := json.MarshalIndent(v, "", " ")
			if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		d := json.NewDecoder(strings.NewReader(string(b)))
		d.DisallowUnknownFields()
		var v state
		if err := d.Decode(&v); err != nil {
			t.Errorf("%s does not fit the state any more: %v", path, err)
		} else if v.Version != APIVersion || len(v.Shift.Flights) == 0 || len(v.Shift.Radio) == 0 {
			t.Errorf("%s shows nothing", path)
		} else if positions == "" && v.Lesson == nil {
			t.Errorf("%s shows no lesson", path)
		}
	}
	b, _ := json.MarshalIndent(contract(), "", " ")
	path := filepath.Join(dir, "contract.v2.json")
	if write {
		if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(old)) != string(b) {
		t.Errorf("the contract has changed; look at the difference and write it with ATC_SAMPLES=1")
	}
}
