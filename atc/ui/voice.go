package ui

import (
	"encoding/binary"
	"encoding/json"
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
	queued  map[string]bool // what has been given to the speaker ahead of time
}

// Speech has the models loaded, which takes a while, and then used.
func (s *Server) Speech(load func() (Models, error)) {
	s.mu.Lock()
	s.voice.voiced = voiced{Loading: true}
	s.mu.Unlock()
	go func() {
		m, err := load()
		s.mu.Lock()
		defer s.mu.Unlock()
		v := speech{voiced: voiced{Listens: m.Recognizer != nil, Speaks: m.Synthesizer != nil}, rate: m.Rate, queued: map[string]bool{}}
		if err != nil {
			v.Why = err.Error()
		}
		v.mic = voice.NewMic(m.Recognizer)
		v.speaker = voice.NewSpeaker(m.Synthesizer)
		s.voice = v
		s.publish()
	}()
}

// prepare has what pilots are about to say on the player's frequencies
// synthesized before it is heard. The caller holds s.mu.
func (s *Server) prepare() {
	if !s.voice.Speaks {
		return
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
			if t.Speaker != radio.Controller && t.Text != "" && !s.voice.queued[key] {
				if len(s.voice.queued) > 500 {
					clear(s.voice.queued)
				}
				s.voice.queued[key] = true
				s.voice.speaker.Say(*t)
			}
		}
	}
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
			reply(w, http.StatusBadRequest, map[string]string{"error": "no such call"})
			return
		}
		call = n
	}
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		reply(w, http.StatusUnsupportedMediaType, map[string]string{"error": "not audio"})
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, longest))
	if err != nil {
		reply(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "that was more than half a minute"})
		return
	}
	audio := make([]int16, len(b)/2)
	for i := range audio {
		audio[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	clear(b)
	defer clear(audio)

	s.mu.Lock()
	mic, shift := s.voice.mic, s.g != nil && s.g.Shift != nil
	listens := s.voice.Listens
	s.mu.Unlock()
	switch {
	case !shift:
		reply(w, http.StatusConflict, map[string]string{"error": "no shift is going on"})
		return
	case !listens:
		reply(w, http.StatusConflict, map[string]string{"error": "speech recognition is not installed"})
		return
	}
	if err := mic.Press(); err != nil {
		reply(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	mic.Feed(audio)
	h := <-mic.Release() // the simulation goes on meanwhile
	out := heard{Heard: h.Text, Took: int(h.Took / time.Millisecond)}
	switch {
	case h.Err != nil:
		out.Why = h.Err.Error()
	case h.Cancelled:
		out.Why = "the button was not held long enough"
	case h.Text == "":
		out.Why = "nothing was understood"
	default:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.g == nil || s.g.Shift == nil {
			reply(w, http.StatusConflict, map[string]string{"error": "no shift is going on"})
			return
		}
		if call != 0 {
			out.OK, out.Why = s.onPhone(call, h.Text)
		} else {
			out.OK, out.Why = s.onRadio(h.Text, h.Confidence)
		}
		s.publish()
	}
	reply(w, http.StatusOK, out)
}

func (s *Server) onRadio(text string, confidence float64) (bool, string) {
	// The transmission waits for a gap: it was spoken before it could be
	// recognized, and the frequency may have been taken since.
	out, err := s.g.Shift.Act(engine.Input{Kind: engine.DoSay, Text: text, Heard: confidence, Wait: true})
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
		reply(w, http.StatusBadRequest, map[string]string{"error": "no such call"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.g == nil || s.g.Shift == nil {
		reply(w, http.StatusConflict, map[string]string{"error": "no shift is going on"})
		return
	}
	if _, err := s.g.Shift.Act(engine.Input{Kind: engine.DoKeep, ID: id}); err != nil {
		reply(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// speak returns what a station says as audio: 16 bit samples, one channel.
func (s *Server) speak(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		reply(w, http.StatusUnsupportedMediaType, map[string]string{"error": "not JSON"})
		return
	}
	var q struct {
		Who  string `json:"who"`
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q); err != nil || q.Text == "" || len(q.Text) > 600 {
		reply(w, http.StatusBadRequest, map[string]string{"error": "nothing to say"})
		return
	}
	s.mu.Lock()
	speaker, rate, speaks := s.voice.speaker, s.voice.rate, s.voice.Speaks
	s.mu.Unlock()
	if !speaks {
		reply(w, http.StatusConflict, map[string]string{"error": voice.ErrNoVoices.Error()})
		return
	}
	pcm, err := speaker.Speak(q.Who, q.Text)
	if err != nil {
		reply(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	if len(pcm) == 0 {
		reply(w, http.StatusUnprocessableEntity, map[string]string{"error": "no audio"})
		return
	}
	b := make([]byte, 2*len(pcm))
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Rate", strconv.Itoa(rate))
	_, _ = w.Write(b)
}
