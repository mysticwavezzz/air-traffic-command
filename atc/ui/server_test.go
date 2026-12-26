package ui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/atc/voice"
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

// ears stands in for the speech models: the recognizer hears what the test
// puts in words, and the synthesizer makes a few samples.
type ears struct {
	mu    sync.Mutex
	words string
	fail  func() error // instead of recognizing anything
	slow  func()       // what goes on while it works
	said  []string     // what voices were made for
}

func (e *ears) Recognize(audio []int16) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.slow != nil {
		e.slow()
	}
	if e.fail != nil {
		return "", e.fail()
	}
	return e.words, nil
}

func (e *ears) Speak(text, voice string, seed uint32) ([]int16, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.said = append(e.said, text)
	return []int16{1, 2, 3}, nil
}

// speech gives the server stand-in models and waits until it has them.
func (w *window) speech() *ears {
	w.t.Helper()
	e := &ears{}
	w.s.Speech(func() (Models, error) { return Models{Recognizer: e, Synthesizer: e, Rate: 24000}, nil })
	for range 500 {
		w.s.mu.Lock()
		ok := w.s.voice.Listens
		w.s.mu.Unlock()
		if ok {
			return e
		}
		time.Sleep(time.Millisecond)
	}
	w.t.Fatal("the models never loaded")
	return nil
}

// say holds the button for a while, says something and lets go. call is the
// telephone line, or 0 for the radio.
func (w *window) say(e *ears, call int, words string) heard {
	w.t.Helper()
	e.mu.Lock()
	e.words = words
	e.mu.Unlock()
	path := w.url + "/api/radio"
	if call != 0 {
		path += fmt.Sprint("?call=", call)
	}
	seconds := 1 + len(strings.Fields(words))/3
	r, err := w.c.Post(path, "application/octet-stream", bytes.NewReader(make([]byte, 2*16000*seconds)))
	if err != nil {
		w.t.Fatal(err)
	}
	defer r.Body.Close()
	var h heard
	if err := json.NewDecoder(r.Body).Decode(&h); err != nil || r.StatusCode != 200 {
		w.t.Fatalf("said %q: %d %v", words, r.StatusCode, err)
	}
	return h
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

// TestDelivery works the first departure through clearance delivery by
// voice, reads the captions and has the readback spoken.
func TestDelivery(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_DEL"`)
	e := w.speech()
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
	clearance := fmt.Sprintf("%s, cleared to %s via the %s departure, maintain five thousand, departure frequency 126.75, squawk %s",
		f.Said, f.ToName, f.SID, f.Squawk)
	if h := w.say(e, 0, clearance); !h.OK || h.Heard != clearance {
		t.Fatalf("%+v", h)
	}
	var own, back bool
	var spoken caption
	for range 60 {
		s := w.state(1)
		for _, c := range s.Radio {
			own = own || !c.Pilot && c.Text == clearance && c.Who == "Richmond Clearance"
			if c.Pilot && c.Who == f.Said && strings.Contains(c.Text, "squawk "+f.Squawk) {
				back, spoken = true, c
			}
		}
		if g := find(s, func(x flight) bool { return x.Callsign == f.Callsign }); back && g.Cleared {
			break
		}
	}
	if !own || !back {
		t.Fatalf("captions: own %v, readback %v", own, back)
	}
	r, err := w.c.Post(w.url+"/api/speak", "application/json", strings.NewReader(fmt.Sprintf(`{"who":%q,"text":%q}`, spoken.From, spoken.Speech)))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if b, _ := io.ReadAll(r.Body); r.StatusCode != 200 || len(b) != 6 || r.Header.Get("X-Rate") != "24000" {
		t.Errorf("the readback as audio: %d, %d bytes", r.StatusCode, len(b))
	}
	if h := w.say(e, 0, f.Said+", runway two, cleared for takeoff"); h.OK || h.Why == "" {
		t.Errorf("delivery cleared a flight for takeoff: %+v", h)
	}
	if h := w.say(e, 0, "Speedbird nine, stand by"); h.OK || h.Why == "" {
		t.Errorf("somebody who is not there: %+v", h)
	}
}

// TestInstructionsAreSpoken checks that a page cannot give them any other way.
func TestInstructionsAreSpoken(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_GND"`)
	for _, kind := range []string{"say", "instruct", "talk", "hang_up"} {
		if code, m := w.try("act", `{"kind":"`+kind+`","text":"United 931, pushback approved"}`); code != 400 {
			t.Errorf("%s: %d %v", kind, code, m)
		}
	}
	for _, verb := range []string{"suggest", "words", "route"} {
		if code, _ := w.try(verb, `{}`); code != 404 {
			t.Errorf("%s: %d", verb, code)
		}
	}
	r, err := w.c.Post(w.url+"/api/radio", "application/octet-stream", bytes.NewReader(make([]byte, 32000)))
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 409 {
		t.Errorf("without speech models: %d", r.StatusCode)
	}
}

// TestVoicesOnlyForWhatIsHeard has a shift go on with and without somebody to
// hear it. Voices cost time, so none are made for what others say to each
// other, while voices are off, or when no page is open.
func TestVoicesOnlyForWhatIsHeard(t *testing.T) {
	w := open(t)
	e := w.speech()
	w.begin(`"RIC_TWR"`)
	run := func() (made, own int) {
		e.mu.Lock()
		e.said = nil
		e.mu.Unlock()
		w.s.mu.Lock()
		s := w.s.g.Shift
		others := map[string]bool{}
		for range 1200 {
			s.Step()
			w.s.prepare()
			for id, c := range s.Channels {
				if c.Current != nil && c.Current.Speaker != radio.Controller {
					if s.Board.Working(id) == "RIC_TWR" {
						own++
					} else {
						others[voice.Speakable(voice.Pronounced(c.Current.From, c.Current.Text))] = true
					}
				}
			}
		}
		w.s.mu.Unlock()
		if len(others) == 0 {
			t.Error("nobody else talked, so this shows nothing")
		}
		time.Sleep(300 * time.Millisecond) // the voices are made on the side
		e.mu.Lock()
		defer e.mu.Unlock()
		for _, x := range e.said {
			if others[x] {
				t.Errorf("a voice was made for another frequency: %q", x)
			}
		}
		return len(e.said), own
	}
	if made, own := run(); made > 0 || own == 0 {
		t.Errorf("no page is open: %d voices, %d s of talk", made, own)
	}
	page := make(chan []byte, 1)
	w.s.mu.Lock()
	w.s.subs[page] = true
	w.s.mu.Unlock()
	if made, _ := run(); made == 0 {
		t.Error("no voices for the own frequency")
	}
	w.do("voices?on=0", "")
	if made, _ := run(); made > 0 {
		t.Errorf("voices are off: %d were made", made)
	}
}

// key presses or releases the microphone's key.
func (w *window) key(down string) {
	w.t.Helper()
	r, err := w.c.Post(w.url+"/api/key?down="+down, "", nil)
	if err != nil || r.StatusCode != 200 {
		w.t.Fatalf("key %s: %v %v", down, r, err)
	}
	r.Body.Close()
}

// TestKeyTakesTheFrequency checks what pressing the key does on a busy
// frequency: a pilot who has just begun is stepped on and calls again, nobody
// begins to talk while the key is down, and what was said is on the air once.
func TestKeyTakesTheFrequency(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_DEL"`)
	e := w.speech()
	talks := func(s *shift) string {
		for _, c := range s.Radio {
			if c.Channel == "RIC_DEL" && c.Now && c.Pilot {
				return c.Text
			}
		}
		return ""
	}
	cut := ""
	for i := 0; cut == ""; i++ {
		if i > 900 {
			t.Fatal("no pilot ever talked")
		}
		cut = talks(w.state(1))
	}
	w.key("1")
	for range 12 {
		if x := talks(w.state(1)); x != "" {
			t.Fatalf("%q was said while the key was down", x)
		}
	}
	w.key("0")
	again := false
	for i := 0; i < 120 && !again; i++ {
		again = talks(w.state(1)) != ""
	}
	if !again {
		t.Error("whoever was stepped on never called again")
	}
	for i := 0; i < 900; i++ {
		s := w.state(1)
		for _, f := range s.Flights {
			if f.Wants != "clearance" {
				continue
			}
			w.key("1")
			w.say(e, 0, f.Said+", stand by")
			n := 0
			for _, c := range w.state(0).Radio {
				if !c.Pilot && c.Channel == "RIC_DEL" && strings.Contains(c.Text, "stand by") && !c.Blocked && !c.Waiting {
					n++
				}
			}
			if n != 1 {
				t.Errorf("it is on the air %d times", n)
			}
			return
		}
	}
	t.Fatal("nobody wanted a clearance")
}

// TestTelephone calls the position below and talks on the line.
func TestTelephone(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_TWR"`)
	e := w.speech()
	w.do("act", `{"kind":"ring","from":"RIC_TWR","to":"RIC_GND","topic":"runway","text":"Crossing of runways"}`)
	var call coord.Call
	for i := 0; call.ID == 0; i++ {
		if i > 120 {
			t.Fatal("nobody answered")
		}
		for _, c := range w.state(1).Calls {
			if c.State == coord.Talking {
				call = c
			}
		}
	}
	// The one who calls cannot approve; the words are only said.
	if h := w.say(e, call.ID, "request approved"); !h.OK {
		t.Fatalf("%+v", h)
	}
	for _, c := range w.state(0).Calls {
		if c.ID == call.ID && (len(c.Lines) == 0 || c.Outcome == "approved" && c.State != coord.Ended) {
			t.Errorf("%+v", c)
		}
	}
}

// TestShiftIsAssessed has every position worked by the computer's advice and
// ends the shift.
func TestShiftIsAssessed(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_DEL","RIC_GND","RIC_TWR","PCT_RIC"`)
	n := 0
	for range 1500 {
		w.state(1)
		w.s.mu.Lock()
		g := w.s.g.Shift
		if in := g.Advise(g.Player); in != nil {
			if _, err := g.Act(*in); err != nil {
				t.Error(err)
			}
			n++
		}
		w.s.mu.Unlock()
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

// TestTelephoneKeyHeld checks that a key held down on a call keeps the
// computer from ending it, and that words for a call that has ended are
// refused, not sent to the radio.
func TestTelephoneKeyHeld(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_TWR"`)
	e := w.speech()
	w.do("act", `{"kind":"ring","from":"RIC_TWR","to":"RIC_GND","topic":"runway","text":"Crossing of runways"}`)
	var call coord.Call
	for i := 0; call.ID == 0; i++ {
		if i > 120 {
			t.Fatal("nobody answered")
		}
		for _, c := range w.state(1).Calls {
			if c.State == coord.Talking {
				call = c
			}
		}
	}
	keep := func() int {
		r, err := w.c.Post(fmt.Sprintf("%s/api/keep?call=%d", w.url, call.ID), "text/plain", strings.NewReader(""))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	// Eight seconds, longer than the computer waits, with the key held.
	for range 8 {
		if code := keep(); code != http.StatusOK {
			t.Fatalf("keep: %d", code)
		}
		w.state(1)
	}
	if c := w.state(0).Calls; !callState(c, call.ID, coord.Talking) {
		t.Fatalf("the call ended while the key was held: %+v", c)
	}
	// Let go: the computer ends the call.
	ended := false
	for i := 0; i < 60 && !ended; i++ {
		ended = callState(w.state(1).Calls, call.ID, coord.Ended)
	}
	if !ended {
		t.Fatal("the call was never ended")
	}
	if h := w.say(e, call.ID, "roger"); h.OK || !strings.Contains(h.Why, "ended") {
		t.Errorf("words for an ended call: %+v", h)
	}
	if code := keep(); code != http.StatusConflict {
		t.Errorf("keep on an ended call: %d", code)
	}
}

func callState(calls []coord.Call, id int, s coord.CallState) bool {
	for _, c := range calls {
		if c.ID == id {
			return c.State == s
		}
	}
	return false
}

// TestRecognizerFails: whatever becomes of the recognizer, nobody is told
// anything, the frequency is free again, the clock goes on and the record says
// what happened. When it works again, so does the radio.
func TestRecognizerFails(t *testing.T) {
	w := open(t)
	w.begin(`"RIC_DEL"`)
	e := w.speech()
	for name, fail := range map[string]func() error{
		"error":   func() error { return errors.New("the model is gone") },
		"panic":   func() error { panic("index out of range") },
		"nothing": func() error { return nil },
	} {
		commands := w.s.g.Shift.Metrics().Commands
		e.mu.Lock()
		e.fail = fail
		e.mu.Unlock()
		w.key("1")
		if h := w.say(e, 0, "anything"); h.OK || h.Why == "" {
			t.Errorf("%s: %+v", name, h)
		}
		now := w.state(0).Now
		if s := w.state(5); !s.Now.After(now) || w.s.g.Shift.Metrics().Commands != commands {
			t.Errorf("%s: the shift does not go on as before", name)
		}
		es := w.s.g.Shift.Log.All()
		if i := slices.IndexFunc(es, func(e event.Event) bool { return e.Type == "radio.unheard" }); i < 0 || es[i].Data["reason"] == "" {
			t.Errorf("%s: not in the record", name)
		}
	}
	e.mu.Lock()
	e.fail = nil
	e.mu.Unlock()
	if h := w.say(e, 0, "Nobody 1, radio check"); h.Heard == "" {
		t.Errorf("%+v", h)
	}
}
