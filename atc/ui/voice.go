package ui

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/voice"
)

// Models is what Speech found on this computer. Without a recognizer nothing
// can be said; without a synthesizer the pilots are only read.
type Models struct {
	Recognizer  voice.Recognizer
	Synthesizer voice.Synthesizer
	Rate        int // of the synthesizer's audio
}

// voiced is what the windows are told about speech.
type voiced struct {
	Loading bool   `json:"loading,omitempty"`
	Listens bool   `json:"listens"`
	Speaks  bool   `json:"speaks"`
	Why     string `json:"why,omitempty"` // what is missing
}

type speech struct {
	voiced
	mic     *voice.Mic
	speaker *voice.Speaker
	rate    int
	keyed   bool                // the page's key is down
	heard   *capture            // what is being recognized now
	begun   map[string]*capture // by the page's number, from the key going down until it is dealt with
	waits   []waiting
	latency []Latency
	queued  map[string]bool // what has been given to the speaker ahead of time
	silent  bool            // the page plays no voices, so none are made for it
}

// capture is where somebody was talking when the key went down. Recognizing the
// words takes time, in which a call can end and a position can be handed over.
// What was said counts there or nowhere: it is never sent to another place.
type capture struct {
	id        string
	shift     string
	call      int      // the telephone call, or 0 for the radio
	positions []string // that the speaker worked, and so transmitted on
	at        time.Time
}

// here is the capture that would begin now. The caller holds s.mu, and there is
// a shift.
func (s *Server) here(id string, call int) *capture {
	g := s.g.Shift
	return &capture{id: id, shift: g.ID, call: call, positions: g.Board.Works(g.Player), at: time.Now()}
}

// gone says why what was said can no longer be delivered to where it was said,
// or "". The caller holds s.mu.
func (s *Server) gone(c *capture) string {
	if s.g == nil || s.g.Shift == nil || s.g.Shift.ID != c.shift {
		return "that shift has ended"
	}
	g := s.g.Shift
	if c.call != 0 {
		switch x := g.Board.Call(c.call); {
		case x == nil || x.State == coord.Ended || x.State == coord.Missed:
			return "the call ended before that was understood; nothing was sent"
		case x.State != coord.Talking:
			return "that call is " + string(x.State) + "; nothing was sent"
		}
		return ""
	}
	if !slices.Equal(g.Board.Works(g.Player), c.positions) {
		return "your positions changed before that was understood; say it again"
	}
	return ""
}

// Speech has the models loaded, which takes a while, and then used.
func (s *Server) Speech(load func() (Models, error)) {
	s.mu.Lock()
	s.voice.voiced = voiced{Loading: true}
	s.load = load
	s.mu.Unlock()
	go func() {
		m, err := func() (m Models, err error) {
			defer func() {
				if r := recover(); r != nil {
					m, err = Models{}, fmt.Errorf("the speech models could not be used: %v", r)
				}
			}()
			return load()
		}()
		s.mu.Lock()
		defer s.mu.Unlock()
		v := speech{voiced: voiced{Listens: m.Recognizer != nil, Speaks: m.Synthesizer != nil}, rate: m.Rate, queued: map[string]bool{}, begun: map[string]*capture{}}
		if err != nil {
			v.Why = err.Error()
		}
		v.mic = voice.NewMic(m.Recognizer)
		v.mic.Understood = s.understood
		v.speaker = voice.NewSpeaker(m.Synthesizer)
		s.voice = v
		s.publish()
	}()
}

// understood says whether what was heard is an instruction to somebody who is
// on the frequency. Nothing is changed by asking.
func (s *Server) understood(text string, sure float64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.voice.heard != nil && (s.voice.heard.call != 0 || s.gone(s.voice.heard) != "") || s.g == nil || s.g.Shift == nil {
		return true
	}
	return s.g.Shift.Interpret(s.g.Shift.Player, text, max(sure, 0.01)).Status == radio.OK
}

// prepare has what pilots are about to say on the player's frequencies
// synthesized before it is heard. What is said on frequencies that others
// work, or while voices are off, is only text. The caller holds s.mu.
func (s *Server) prepare() {
	if !s.voice.Speaks || s.voice.silent || len(s.subs) == 0 {
		return // nobody would hear them
	}
	g := s.g.Shift
	for _, id := range g.Board.IDs() {
		c := g.Channels[id]
		if c == nil || g.Board.Staff(g.Board.Working(id)) != g.Player {
			continue
		}
		next := c.Queue
		if c.Current != nil {
			next = append([]*radio.Transmission{c.Current}, next...)
		}
		for _, t := range next {
			key := t.From + "|" + t.Text
			if t.Speaker != radio.Controller && !t.Typed && t.Text != "" && !s.voice.queued[key] {
				if len(s.voice.queued) > 500 {
					clear(s.voice.queued)
				}
				s.voice.queued[key] = true
				if f := g.Flight(t.From); f != nil {
					s.voice.speaker.Know(t.From, f.Crew.ID)
				}
				s.voice.speaker.Say(*t)
			}
		}
	}
}

// waiting is an instruction whose answer has not been heard yet.
type waiting struct {
	who        string
	released   time.Time
	recognized time.Duration
}

// Latency is how long a controller waited for an answer: from letting go of
// the key to the words being recognized, and to the first sound of the reply
// being handed to the browser.
type Latency struct {
	Recognized time.Duration `json:"recognized"`
	Answered   time.Duration `json:"answered"`
}

// answered notes that a station's voice is about to be heard.
func (s *Server) answered(who string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.voice.waits, func(w waiting) bool { return w.who == who })
	if i < 0 {
		return
	}
	w := s.voice.waits[i]
	s.voice.waits = slices.Delete(s.voice.waits, i, i+1)
	s.voice.latency = append(s.voice.latency, Latency{w.recognized, time.Since(w.released)})
	if len(s.voice.latency) > 500 {
		s.voice.latency = s.voice.latency[1:]
	}
}

// Latencies returns the measurements of this session, oldest first.
func (s *Server) Latencies() []Latency {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.voice.latency)
}

// longest is what one transmission can be: half a minute at the microphone's
// rate, two bytes a sample.
const longest = 30 * voice.Rate * 2

// heard is what became of something said into the microphone.
type heard struct {
	Heard string `json:"heard"`          // the words recognized
	OK    bool   `json:"ok"`             // whether they were transmitted
	Why   string `json:"why,omitempty"`  // if not
	Took  int    `json:"took,omitempty"` // milliseconds to recognize it
}

// transmit takes what was said while the button was held, recognizes it and
// says it on the radio, or on the telephone if a call is named.
func (s *Server) transmit(w http.ResponseWriter, r *http.Request) {
	call := 0
	if c := r.URL.Query().Get("call"); c != "" {
		n, err := strconv.Atoi(c)
		if err != nil {
			reply(w, http.StatusBadRequest, problem{"no such call", "invalid"})
			return
		}
		call = n
	}
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		reply(w, http.StatusUnsupportedMediaType, problem{"not audio", "invalid"})
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, longest))
	if err != nil {
		reply(w, http.StatusRequestEntityTooLarge, problem{"that was more than half a minute", "too_long"})
		return
	}
	released := time.Now().Add(-tail)
	audio := make([]int16, len(b)/2)
	for i := range audio {
		audio[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	clear(b)
	defer clear(audio)

	s.mu.Lock()
	mic, shift := s.voice.mic, s.g != nil && s.g.Shift != nil
	listens := s.voice.Listens
	var blocked error
	if shift {
		blocked = s.g.Lesson.Blocked()
	}
	var c *capture
	if shift {
		id := r.URL.Query().Get("capture")
		if c = s.voice.begun[id]; c == nil {
			c = s.here(id, call) // the key's own message was lost, or comes from a program without one
		} else if c.call != call {
			call = c.call // where the key went down is what counts
		}
		delete(s.voice.begun, id)
		s.voice.heard = c
	}
	s.mu.Unlock()
	switch {
	case !shift:
		reply(w, http.StatusConflict, problem{"no shift is going on", "no_shift"})
		return
	case blocked != nil:
		refuse(w, http.StatusConflict, "instructor", blocked)
		return
	case !listens:
		reply(w, http.StatusConflict, problem{"speech recognition is not installed", "no_speech"})
		return
	}
	why := ""
	defer func() { s.keyUp(why) }()
	if err := mic.Press(); err != nil {
		refuse(w, http.StatusConflict, "failed", err)
		return
	}
	mic.Feed(audio)
	h := <-mic.Release() // the simulation goes on meanwhile
	out := heard{Heard: radio.Tidy(h.Text), Took: int(h.Took / time.Millisecond)}
	switch {
	case h.Err != nil:
		out.Why = h.Err.Error()
		why = out.Why
	case h.Cancelled:
		out.Why = "the button was not held long enough"
	case h.Text == "":
		out.Why = "nothing was understood"
		why = out.Why
	default:
		s.mu.Lock()
		defer s.mu.Unlock()
		if why := s.gone(c); why != "" {
			out.Why = why
			s.misses(c, h.Text, why)
			break
		}
		if call != 0 {
			out.OK, out.Why = s.onPhone(call, h.Text)
		} else {
			out.OK, out.Why = s.onRadio(h, released)
			s.prepare() // the answer, which is decided already
		}
		s.publish()
	}
	reply(w, http.StatusOK, out)
}

// misses records what was said and could not be delivered. The caller holds s.mu.
func (s *Server) misses(c *capture, text, why string) {
	s.voice.keyed = false
	if s.g == nil || s.g.Shift == nil {
		return
	}
	where := "radio"
	if c.call != 0 {
		where = "call " + strconv.Itoa(c.call)
	}
	_, _ = s.g.Shift.Act(engine.Input{Kind: engine.DoKeyUp, Text: why + " (said on " + where + ": " + text + ")"})
	s.publish()
}

// tail is how long the page goes on recording after the key is let go.
const tail = 200 * time.Millisecond

// key says that the microphone's key was pressed, or let go without anything
// said. While it is down nobody else begins to talk.
func (s *Server) key(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.g == nil || s.g.Shift == nil {
		reply(w, http.StatusConflict, problem{"no shift is going on", "no_shift"})
		return
	}
	if err := s.g.Lesson.Blocked(); err != nil {
		refuse(w, http.StatusConflict, "instructor", err)
		return
	}
	in := engine.Input{Kind: engine.DoKeyDown}
	if r.URL.Query().Get("down") == "0" {
		in.Kind = engine.DoKeyUp
	}
	if _, err := s.g.Shift.Act(in); err != nil {
		refuse(w, http.StatusConflict, "failed", err)
		return
	}
	s.voice.keyed = in.Kind == engine.DoKeyDown
	if id := r.URL.Query().Get("capture"); id != "" {
		if in.Kind == engine.DoKeyUp {
			delete(s.voice.begun, id)
		} else {
			for k, c := range s.voice.begun {
				if time.Since(c.at) > time.Minute {
					delete(s.voice.begun, k)
				}
			}
			call, _ := strconv.Atoi(r.URL.Query().Get("call"))
			s.voice.begun[id] = s.here(id, call)
		}
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// voices is told by the page whether it plays any.
func (s *Server) voices(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.voice.silent = r.URL.Query().Get("on") == "0"
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// keyUp gives the frequency back when nothing came of a transmission, and
// has it noted why if it was not the speaker who let go too soon.
func (s *Server) keyUp(why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.voice.keyed && s.g != nil && s.g.Shift != nil {
		s.voice.keyed = false
		_, _ = s.g.Shift.Act(engine.Input{Kind: engine.DoKeyUp, Text: why})
	}
}

func (s *Server) onRadio(h voice.Heard, released time.Time) (bool, string) {
	s.voice.keyed = false
	out, err := s.g.Shift.Act(engine.Input{Kind: engine.DoSay, Text: h.Text, Second: h.Second, Heard: h.Confidence, Spoken: round(h.Audio.Seconds(), 1),
		Ago: round(time.Since(released).Seconds(), 1)})
	if out.Clearance != nil {
		s.voice.waits = append(s.voice.waits, waiting{out.Clearance.Callsign, released, time.Since(released)})
		if len(s.voice.waits) > 8 {
			s.voice.waits = s.voice.waits[1:]
		}
	}
	switch {
	case err != nil:
		return false, err.Error()
	case out.Clearance == nil && out.Result != nil && out.Result.Reason != "":
		return false, out.Result.Reason
	case out.Clearance == nil:
		return false, "nothing was transmitted"
	}
	return true, ""
}

// onPhone says something on a call. "Approved", "unable" and "roger" answer
// it, as they do between controllers.
func (s *Server) onPhone(id int, text string) (bool, string) {
	g := s.g.Shift
	c := g.Board.Call(id)
	switch {
	case c == nil || c.State == coord.Ended || c.State == coord.Missed:
		return false, "that call has ended"
	case c.State != coord.Talking:
		return false, "that call is " + string(c.State)
	}
	said := " " + strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r < 'a' || r > 'z' }), " ") + " "
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(said, " "+w+" ") })
	}
	outcome := ""
	switch {
	case has("unable", "denied", "disapproved", "not approved", "negative"):
		outcome = "denied"
	case has("approved", "approve"):
		outcome = "approved"
	case has("roger", "noted"):
		outcome = "noted"
	}
	// Only the position that was called decides.
	if outcome != "noted" && g.Board.Staff(g.Board.Working(c.To)) != g.Player {
		outcome = ""
	}
	in := engine.Input{Kind: engine.DoTalk, ID: id, Text: text}
	if outcome != "" {
		in.Kind, in.Outcome = engine.DoHangUp, outcome
	}
	if _, err := g.Act(in); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// keyHeld says that the key is still held down on a call. The page says so once
// a second while it is, so that the call is not ended in the middle of a
// sentence.
func (s *Server) keyHeld(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("call"))
	if err != nil {
		reply(w, http.StatusBadRequest, problem{"no such call", "invalid"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.g == nil || s.g.Shift == nil {
		reply(w, http.StatusConflict, problem{"no shift is going on", "no_shift"})
		return
	}
	if _, err := s.g.Shift.Act(engine.Input{Kind: engine.DoKeep, ID: id}); err != nil {
		refuse(w, http.StatusConflict, "failed", err)
		return
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// speak returns what a station says as audio: 16 bit samples, one channel.
func (s *Server) speak(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		reply(w, http.StatusUnsupportedMediaType, problem{"not JSON", "not_json"})
		return
	}
	var q struct {
		Who  string `json:"who"`
		Text string `json:"text"`
		// Tone is calm, busy or urgent; Clear leaves out the radio's sound.
		Tone  voice.Tone `json:"tone"`
		Clear bool       `json:"clear"`
		// Phone is the sound of a telephone line, Blocked that of two stations
		// at once, and Effect how strong the radio's is, from 0 to 1.
		Phone   bool    `json:"phone"`
		Blocked bool    `json:"blocked"`
		Effect  float32 `json:"effect"`
		// Pace is how fast an instructor speaks, 1 as on the radio.
		Pace float32 `json:"pace"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q); err != nil || q.Text == "" || len(q.Text) > 900 {
		reply(w, http.StatusBadRequest, problem{"nothing to say", "invalid"})
		return
	}
	s.mu.Lock()
	speaker, rate, speaks := s.voice.speaker, s.voice.rate, s.voice.Speaks
	s.mu.Unlock()
	if !speaks {
		reply(w, http.StatusConflict, problem{voice.ErrNoVoices.Error(), "no_speech"})
		return
	}
	a, err := speaker.StreamAs(q.Who, q.Text, q.Tone, voice.Sound{Clear: q.Clear, Phone: q.Phone, Blocked: q.Blocked, Effect: min(max(q.Effect, 0), 1), Pace: q.Pace})
	var pcm []int16
	if err == nil {
		a.Join(r.Context())
		pcm, err = a.Next(0)
	}
	if errors.Is(err, voice.ErrUnheard) {
		return
	}
	if err != nil {
		refuse(w, http.StatusUnprocessableEntity, "failed", err)
		return
	}
	if len(pcm) == 0 {
		reply(w, http.StatusUnprocessableEntity, problem{"no audio", "no_speech"})
		return
	}
	s.answered(q.Who)
	// The first words are played while the others are still being made.
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Rate", strconv.Itoa(rate))
	for at := 0; len(pcm) > 0 && err == nil; {
		b := make([]byte, 2*len(pcm))
		for i, v := range pcm {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
		}
		if _, err := w.Write(b); err != nil {
			return
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		at += len(pcm)
		pcm, err = a.Next(at)
	}
}
