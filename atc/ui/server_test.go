package ui

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/store"
)

type window struct {
	t   *testing.T
	s   *Server
	url string
	c   *http.Client
}

func open(t *testing.T) *window {
	t.Helper()
	env, err := game.NewEnv(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "saves.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() }) // runs after the server has saved
	s, err := New(env, st)
	if err != nil {
		t.Fatal(err)
	}
	l, address, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- s.Serve(ctx, l) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	base, _, _ := strings.Cut(address, "/?")
	jar, _ := cookiejar.New(nil)
	w := &window{t, s, base, &http.Client{Jar: jar}}
	if code, _ := w.get("/?token=" + s.token); code != 200 {
		t.Fatalf("the address with the token: %d", code)
	}
	return w
}

func (w *window) get(path string) (int, string) {
	w.t.Helper()
	r, err := w.c.Get(w.url + path)
	if err != nil {
		w.t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

func (w *window) try(verb, body string) (int, map[string]any) {
	w.t.Helper()
	r, err := w.c.Post(w.url+"/api/"+verb, "application/json", strings.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	defer r.Body.Close()
	var v any
	_ = json.NewDecoder(r.Body).Decode(&v)
	m, _ := v.(map[string]any)
	return r.StatusCode, m
}

func (w *window) do(verb, body string) map[string]any {
	w.t.Helper()
	code, m := w.try(verb, body)
	if code != 200 {
		w.t.Fatalf("%s %s: %d %v", verb, body, code, m)
	}
	return m
}

func (w *window) begin(positions string) {
	w.t.Helper()
	w.do("create", `{"name":"Test","mode":"sandbox","seed":7}`)
	w.do("begin", `{"kind":"practice","positions":[`+positions+`],"minutes":60,"rate":30}`)
}

// state steps the session and returns what a window would see then.
func (w *window) state(seconds int) *shift {
	w.t.Helper()
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	for range seconds {
		w.s.g.Shift.Step()
	}
	return w.s.snapshot().Shift
}

// TestOnlyThisComputer checks that another program or page cannot give
// commands: they need the token, and a browser's request the right origin.
func TestOnlyThisComputer(t *testing.T) {
	w := open(t)
	stranger := &http.Client{}
	for _, path := range []string{"/", "/main.js", "/?token=wrong", "/api/stream"} {
		r, err := stranger.Get(w.url + path)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode < 400 {
			t.Errorf("%s without the token: %d", path, r.StatusCode)
		}
	}
	u, _ := url.Parse(w.url)
	send := func(change func(*http.Request)) int {
		q, _ := http.NewRequest("POST", w.url+"/api/saves", strings.NewReader("{}"))
		q.Header.Set("Content-Type", "application/json")
		change(q)
		r, err := w.c.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := send(func(q *http.Request) { q.Header.Set("Origin", "http://"+u.Host) }); c != 200 {
		t.Errorf("the page itself: %d", c)
	}
	for name, change := range map[string]func(*http.Request){
		"another origin":     func(q *http.Request) { q.Header.Set("Origin", "https://example.com") },
		"a rebound host":     func(q *http.Request) { q.Host = "example.com" },
		"a form's body type": func(q *http.Request) { q.Header.Set("Content-Type", "text/plain") },
	} {
		if c := send(change); c < 400 {
			t.Errorf("%s: %d", name, c)
		}
	}
	r, err := w.c.Get(w.url + "/")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if p := r.Header.Get("Content-Security-Policy"); !strings.Contains(p, "script-src 'self'") || strings.Contains(p, "unsafe") {
		t.Errorf("content policy %q", p)
	}
}

func TestPageHasItsParts(t *testing.T) {
	w := open(t)
	seen := map[string]bool{}
	var visit func(string)
	visit = func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		code, body := w.get("/" + path)
		if code != 200 || body == "" {
			t.Errorf("%s: %d", path, code)
		}
		if strings.HasSuffix(path, ".woff2") {
			return
		}
		for _, m := range regexp.MustCompile(`(?:src="|href="|from '\./|url\()([\w./-]+\.(?:js|css|svg|woff2))`).FindAllStringSubmatch(body, -1) {
			visit(m[1])
		}
		if regexp.MustCompile(`https?://`).MatchString(strings.ReplaceAll(body, "http://www.w3.org/2000/svg", "")) {
			t.Errorf("%s names an address elsewhere", path)
		}
	}
	visit("")
	if len(seen) < 12 {
		t.Errorf("only %v", seen)
	}
}

// TestStream checks that windows get the state and then its changes.
func TestStream(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_TWR"`)
	r, err := w.c.Get(w.url + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	sc := bufio.NewScanner(r.Body)
	sc.Buffer(nil, 4<<20)
	next := func() (v state) {
		for sc.Scan() {
			if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				if err := json.Unmarshal([]byte(d), &v); err != nil {
					t.Fatal(err)
				}
				return v
			}
		}
		t.Fatal("the stream ended")
		return v
	}
	if v := next(); v.Shift == nil || v.Rate != 0 {
		t.Fatalf("first %+v", v)
	}
	w.do("rate", `{"rate":2}`)
	for deadline := time.Now().Add(5 * time.Second); ; {
		if v := next(); v.Rate == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the change of speed did not come")
		}
	}
}

// TestBegin checks that a position is worked alone unless those below it are
// asked for.
func TestBegin(t *testing.T) {
	mine := func(s *shift) (n int) {
		for _, p := range s.Positions {
			if p.Mine {
				n++
			}
		}
		return n
	}
	w := open(t)
	w.begin(`"RIC_TWR"`)
	if n := mine(w.state(0)); n != 1 {
		t.Errorf("%d positions", n)
	}
	w.do("abandon", "{}")
	w.do("begin", `{"kind":"practice","positions":["RIC_TWR"],"top_down":true,"minutes":60,"rate":30}`)
	if n := mine(w.state(0)); n != 3 {
		t.Errorf("%d positions from the top down", n)
	}
	if code, m := w.try("begin", `{"kind":"practice","positions":["RIC_TWR"]}`); code < 400 {
		t.Errorf("a second shift: %v", m)
	}
	if code, _ := w.try("act", `{"kind":"instruct","colour":"red"}`); code != 400 {
		t.Errorf("an unknown field: %d", code)
	}
	if code, _ := w.try("nonsense", `{}`); code != 404 {
		t.Errorf("an unknown verb: %d", code)
	}
}

// TestDelivery works the first departure through clearance delivery the way
// the display does, and reads the captions.
func TestDelivery(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_DEL"`)
	find := func(s *shift, ok func(flight) bool) *flight {
		for i, f := range s.Flights {
			if ok(f) {
				return &s.Flights[i]
			}
		}
		return nil
	}
	var f *flight
	for i := 0; f == nil; i++ {
		if i > 600 {
			t.Fatal("nobody asks for a clearance")
		}
		f = find(w.state(1), func(f flight) bool { return f.Wants == "clearance" })
	}
	clearance := `{"kind":"clear_ifr","dest":"` + f.ToName + `","procedure":"` + f.SID + `","altitude":5000,"frequency":"126.75","squawk":"` + f.Squawk + `"}`
	said := w.do("words", `{"callsign":"`+f.Callsign+`","orders":[`+clearance+`]}`)["text"].(string)
	if !strings.HasPrefix(said, f.Said+", cleared to "+f.ToName) {
		t.Errorf("words %q", said)
	}
	if r := w.do("act", `{"kind":"instruct","callsign":"`+f.Callsign+`","orders":[`+clearance+`]}`); r["ok"] != true || r["text"] != said {
		t.Fatalf("%v", r)
	}
	var own, back bool
	for range 60 {
		s := w.state(1)
		for _, c := range s.Radio {
			own = own || !c.Pilot && c.Text == said && c.Who == "Richmond Clearance"
			back = back || c.Pilot && c.Who == f.Said && strings.Contains(c.Text, "squawk "+f.Squawk)
		}
		if g := find(s, func(x flight) bool { return x.Callsign == f.Callsign }); back && g.Cleared {
			break
		}
	}
	if !own || !back {
		t.Fatalf("captions: own %v, readback %v", own, back)
	}
	if code, m := w.try("act", `{"kind":"instruct","callsign":"`+f.Callsign+`","orders":[{"kind":"takeoff","runway":"2"}]}`); code == 200 && m["ok"] == true {
		t.Error("delivery cleared a flight for takeoff")
	}
}

// TestWaitsForAGap checks that a controller does not talk over a pilot.
func TestWaitsForAGap(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_DEL"`)
	for i := 0; ; i++ {
		if i > 900 {
			t.Fatal("no pilot was talking while another one waited")
		}
		s := w.state(1)
		talking := false
		for _, c := range s.Radio {
			talking = talking || c.Channel == "RIC_DEL" && c.Now && c.Pilot
		}
		if !talking {
			continue
		}
		for _, f := range s.Flights {
			if f.Wants != "clearance" {
				continue
			}
			w.do("act", `{"kind":"instruct","callsign":"`+f.Callsign+`","orders":[{"kind":"stand_by"}]}`)
			waiting := 0
			for _, c := range w.state(0).Radio {
				if c.Waiting {
					waiting++
				}
				if c.Blocked && !c.Pilot {
					t.Error("it was transmitted over the pilot")
				}
			}
			if waiting != 1 {
				t.Errorf("%d transmissions wait", waiting)
			}
			for _, c := range w.state(30).Radio {
				if !c.Pilot && c.Channel == "RIC_DEL" && strings.Contains(c.Text, "stand by") && !c.Blocked && !c.Waiting {
					return
				}
			}
			t.Fatal("it was never transmitted")
		}
	}
}

// TestSuggestionsCanBeFollowed has every position worked by what the screens
// suggest.
func TestSuggestionsCanBeFollowed(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_DEL","RIC_GND","RIC_TWR","PCT_RIC"`)
	n := 0
	for range 1500 {
		w.state(1)
		x := w.do("suggest", "{}")
		if x["action"] == nil {
			continue
		}
		b, _ := json.Marshal(x["action"])
		if r := w.do("act", string(b)); r["ok"] != true {
			t.Errorf("%v: %v", x["text"], r["reason"])
		}
		n++
	}
	s := w.state(0)
	if n < 60 || s.Off+s.On < 6 {
		t.Errorf("%d done, %d departures, %d arrivals", n, s.Off, s.On)
	}
	for _, f := range s.Findings {
		if f.Severity == "major" || f.Severity == "critical" {
			t.Errorf("%+v", f)
		}
	}
	id := w.do("end", "{}")["id"].(string)
	d := w.do("debrief", `{"id":"`+id+`"}`)
	if d["tape"] == nil || d["timeline"] == nil {
		t.Error("nothing to replay")
	}
}

func TestSavedOnTheWayOut(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_GND"`)
	w.state(20)
	tick := w.s.g.Shift.Metrics().Ticks
	w.do("close", "{}")
	ss := []store.Save{}
	r, err := w.c.Post(w.url+"/api/saves", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&ss); err != nil || len(ss) != 1 {
		t.Fatalf("%v %v", ss, err)
	}
	w.do("open", `{"id":"`+ss[0].ID+`"}`)
	w.do("resume", "{}")
	if n := w.s.g.Shift.Metrics().Ticks; n != tick {
		t.Errorf("it goes on at %d instead of %d", n, tick)
	}
}
