// Package voice connects a microphone and a loudspeaker to a session. What
// is said while the push-to-talk button is held goes to a speech recognizer,
// and its text to the same interpretation as typed text. What pilots say
// comes back as audio.
//
// Recognition and synthesis happen away from the simulation, which never
// waits for them. Without a model or a microphone everything can be typed
// and read. Audio stays in memory until it has been recognized and is then
// wiped; it is never stored or sent anywhere.
package voice

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/radio"
)

// Rate is the sample rate of the microphone's audio, in one channel.
const Rate = 16000

// Recognizer turns audio at Rate into text.
type Recognizer interface {
	Recognize(audio []int16) (string, error)
}

// Listener is a Recognizer that knows how sure it is, from 0 to 1, and can
// listen a second time in another way.
type Listener interface {
	Hear(audio []int16, again bool) (text string, sure float64, err error)
}

// Synthesizer turns text into audio for the loudspeaker. The same seed gives
// the same radio.
type Synthesizer interface {
	Speak(text, voice string, seed uint32) ([]int16, error)
}

const (
	shortest = 250 * time.Millisecond // a slip of the finger
	longest  = 30 * time.Second
)

// ErrNoModel means that there is no speech recognition; text still works.
var ErrNoModel = errors.New("speech recognition is not available")

// Heard is what the recognizer made of a transmission.
type Heard struct {
	Text       string        `json:"text"`
	Second     string        `json:"second,omitempty"` // what a second hearing made of it, if the first was not understood
	Confidence float64       `json:"confidence"`
	Audio      time.Duration `json:"audio"` // how long the button was held
	Took       time.Duration `json:"took"`  // from release to text
	Err        error         `json:"-"`
	Cancelled  bool          `json:"cancelled,omitempty"`
}

// Mic is a push-to-talk microphone. Its methods may be called from any
// goroutine.
type Mic struct {
	rec     Recognizer
	timeout time.Duration
	// Understood says whether a text makes sense as an instruction. If it is
	// set and one does not, the audio is heard a second time. It is called
	// away from the simulation and must not wait for long.
	Understood func(text string, sure float64) bool

	mu     sync.Mutex
	down   bool
	audio  []int16
	cancel context.CancelFunc
	busy   bool
	jobs   sync.WaitGroup
}

// NewMic makes a microphone. rec is nil if there is no model.
func NewMic(rec Recognizer) *Mic { return &Mic{rec: rec, timeout: 8 * time.Second} }

// Available reports whether speech can be recognized.
func (m *Mic) Available() bool { return m.rec != nil }

// Down reports whether the button is held.
func (m *Mic) Down() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.down }

// Press begins a transmission.
func (m *Mic) Press() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case m.rec == nil:
		return ErrNoModel
	case m.down:
		return errors.New("already transmitting")
	}
	m.down, m.audio = true, m.audio[:0]
	return nil
}

// Feed adds what the microphone picks up. Outside of a transmission it is
// ignored, so nothing said without the button is ever looked at.
func (m *Mic) Feed(samples []int16) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down && len(m.audio) < int(longest.Seconds()*Rate) {
		m.audio = append(m.audio, samples...)
	}
}

// Cancel drops the transmission, or the recognition of the last one.
func (m *Mic) Cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.down = false
	wipe(m.audio)
	m.audio = m.audio[:0]
	if m.cancel != nil {
		m.cancel()
	}
}

func wipe(a []int16) { clear(a[:cap(a)]) }

// Release ends the transmission and has it recognized. The result comes on
// the channel; exactly one value is sent.
func (m *Mic) Release() <-chan Heard {
	out := make(chan Heard, 1)
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.down {
		out <- Heard{Err: errors.New("not transmitting")}
		return out
	}
	m.down = false
	held := time.Duration(len(m.audio)) * time.Second / Rate
	switch {
	case held < shortest:
		m.audio = m.audio[:0]
		out <- Heard{Audio: held, Cancelled: true}
		return out
	case m.busy:
		// One at a time: a slow computer must not pile up work.
		wipe(m.audio)
		m.audio = m.audio[:0]
		out <- Heard{Audio: held, Err: errors.New("still working on the last transmission")}
		return out
	}
	audio := m.audio
	m.audio, m.busy = nil, true
	ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
	m.cancel = cancel
	m.jobs.Add(1)
	go func() {
		defer m.jobs.Done()
		began := time.Now()
		type result struct {
			text, second string
			sure         float64
			err          error
		}
		got := make(chan result, 1)
		go func() {
			r := m.recognize(audio)
			wipe(audio)
			// Free before the result is known, or somebody who speaks again at
			// once is turned away.
			m.mu.Lock()
			m.busy = false
			m.mu.Unlock()
			got <- result{r.Text, r.Second, r.Confidence, r.Err}
		}()
		h := Heard{Audio: held}
		select {
		case r := <-got:
			h.Text, h.Second, h.Err = r.text, r.second, r.err
			h.Confidence = r.sure
		case <-ctx.Done():
			h.Cancelled = errors.Is(ctx.Err(), context.Canceled)
			if !h.Cancelled {
				h.Err = fmt.Errorf("speech recognition took more than %v", m.timeout)
			}
		}
		cancel()
		h.Took = time.Since(began)
		out <- h
	}()
	return out
}

func (m *Mic) recognize(audio []int16) (h Heard) {
	defer func() {
		if x := recover(); x != nil { // a broken model must not take the shift with it
			h = Heard{Err: fmt.Errorf("speech recognition failed: %v", x)}
		}
	}()
	held := time.Duration(len(audio)) * time.Second / Rate
	l, ok := m.rec.(Listener)
	if !ok {
		text, err := m.rec.Recognize(audio)
		text = strings.TrimSpace(text)
		return Heard{Text: text, Confidence: plausible(text, held), Err: err}
	}
	text, sure, err := l.Hear(audio, false)
	if cut(audio) && number(text) {
		sure = 0 // the number may have gone on
	}
	h = Heard{Text: text, Confidence: min(plausible(text, held), trust(sure)), Err: err}
	if err != nil || m.Understood == nil || m.Understood(h.Text, h.Confidence) {
		return h
	}
	text, sure, err = l.Hear(audio, true)
	if cut(audio) && number(text) {
		sure = 0
	}
	conf := min(plausible(text, held), trust(sure))
	if err == nil && text != h.Text && m.Understood(text, conf) {
		return Heard{Text: text, Second: h.Text, Confidence: conf}
	}
	h.Second = text
	return h
}

// trust turns how likely a model holds its least likely word to be into how
// much to rely on the whole. A model is hardly ever sure of every word of a
// name; only when one is little more than a guess is it better to ask.
func trust(least float64) float64 {
	const guess = 0.12
	if least < guess {
		return 0.5
	}
	return 0.95
}

// cut reports whether somebody was still talking when the audio ended: its
// last moment is about as loud as the talk before it.
func cut(audio []int16) bool {
	const part = Rate / 25
	if len(audio) < 10*part {
		return false
	}
	var loud []float64
	for i := len(audio) % part; i < len(audio); i += part {
		var sum float64
		for _, x := range audio[i : i+part] {
			sum += float64(x) * float64(x)
		}
		loud = append(loud, math.Sqrt(sum/part))
	}
	last := max(loud[len(loud)-1], loud[len(loud)-2])
	slices.Sort(loud)
	talk, quiet := loud[len(loud)*3/4], loud[len(loud)/20]
	return last > talk/10 && last > 3*quiet // a consonant is much softer than a vowel
}

// number reports whether a text ends with a number.
func number(text string) bool {
	fs := strings.Fields(strings.ToLower(strings.TrimRight(text, ".,!? ")))
	if len(fs) == 0 {
		return false
	}
	w := fs[len(fs)-1]
	return w[len(w)-1] >= '0' && w[len(w)-1] <= '9' ||
		slices.Contains([]string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "niner", "hundred", "thousand"}, w)
}

// plausible judges a text by how fast somebody would have had to say it.
// VICE's recognizer does not say how sure it is; when it goes wrong it tends
// to leave out most of what was said, or to make up more than fits.
func plausible(text string, held time.Duration) float64 {
	words := len(strings.Fields(text))
	if words == 0 {
		return 0
	}
	perSecond := float64(words) / max(held.Seconds(), 0.3)
	switch {
	case perSecond > 7:
		return 0.3
	case perSecond < 0.5 && held > 3*time.Second:
		return 0.4
	}
	return 0.95
}

// Wait waits for recognition that is under way.
func (m *Mic) Wait() { m.jobs.Wait() }

// Clip is a transmission as audio.
type Clip struct {
	Transmission radio.Transmission
	Audio        []int16
	Took         time.Duration
	Err          error
}

// Style is how a station sounds. It stays the same for as long as the station
// is on the air, so that a listener can tell the crews apart.
type Style struct {
	Who    string // the station
	Voice  string
	Speed  float32 // 1 is the usual pace
	Pitch  float32 // 1 is the voice's own
	Seed   uint32  // of the radio
	Low    bool    // may wait for others
	Level  float32 // how loud it comes in, to 1
	Breath float32 // seconds between phrases
	// Effect is how strong the radio's sound is, 0 for the usual. Phone is a
	// telephone line, and Blocked two stations at once.
	Effect  float32
	Phone   bool
	Blocked bool
	Plain   bool // without the sound of a radio: a telephone, or as somebody likes it
}

// Tone is how things stand for whoever speaks.
type Tone string

const (
	Calm   Tone = ""
	Busy   Tone = "busy"   // the frequency is crowded, so people are brief
	Urgent Tone = "urgent" // something is wrong
)

// With is the style of somebody in another state of mind. The voice stays the
// same, so that the station can still be told by it.
func (st Style) With(t Tone) Style {
	switch t {
	case Busy:
		st.Speed *= 1.07
		st.Breath *= 0.6
	case Urgent:
		st.Speed *= 1.1
		st.Pitch *= 1.03
		st.Breath *= 0.5
	}
	return st
}

// Streamer is a Synthesizer that hands over audio while it is still working
// on the rest, part after part.
type Streamer interface {
	Stream(parts []string, st Style, emit func([]int16) error) error
}

// Audio is a transmission that may still be being made. It can be read from
// any number of goroutines, from the start each time.
type Audio struct {
	mu   sync.Mutex
	more *sync.Cond
	pcm  []int16
	done bool
	err  error

	ears int  // who listens to it
	left bool // everybody who listened has gone before the end
}

// ErrUnheard ends a voice that nobody listens to any more.
var ErrUnheard = errors.New("nobody listens any more")

// Join says that somebody listens, until ctx is over. Once all who did are
// gone, what is not said yet is not made.
func (a *Audio) Join(ctx context.Context) {
	a.mu.Lock()
	a.ears++
	a.mu.Unlock()
	context.AfterFunc(ctx, func() {
		a.mu.Lock()
		if a.ears--; a.ears == 0 && !a.done {
			a.left = true
		}
		a.mu.Unlock()
		a.more.Broadcast()
	})
}

func (a *Audio) gone() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.left }

func newAudio() *Audio { a := &Audio{}; a.more = sync.NewCond(&a.mu); return a }

func (a *Audio) add(pcm []int16) error {
	a.mu.Lock()
	if a.left {
		a.mu.Unlock()
		return ErrUnheard
	}
	a.pcm = append(a.pcm, pcm...)
	a.mu.Unlock()
	a.more.Broadcast()
	return nil
}

func (a *Audio) finish(err error) {
	a.mu.Lock()
	a.done, a.err = true, err
	a.mu.Unlock()
	a.more.Broadcast()
}

// Next returns the samples from an index on, waiting until there are some. At
// the end it returns none.
func (a *Audio) Next(from int) ([]int16, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for len(a.pcm) <= from && !a.done && !a.left {
		a.more.Wait()
	}
	if a.left && !a.done {
		return nil, ErrUnheard
	}
	return a.pcm[min(from, len(a.pcm)):len(a.pcm):len(a.pcm)], a.err
}

// All waits for the whole of it.
func (a *Audio) All() ([]int16, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for !a.done {
		a.more.Wait()
	}
	return a.pcm, a.err
}

// Speaker synthesizes what is heard on the frequency, one transmission after
// the other, readbacks before new calls. When it cannot keep up it drops the
// oldest, so that what is heard is never long past; the text is always there.
type Speaker struct {
	syn  Synthesizer
	out  chan Clip
	done chan struct{}

	mu      sync.Mutex
	wake    *sync.Cond
	queue   []radio.Transmission
	Dropped int
	cache   map[string]*Audio // finished or being made
	order   []string
	closed  bool
	heard   map[string]time.Time // when what was last heard on a frequency began

	ids map[string]string // who talks for a station, if it is known
}

// Know says who it is that talks for a station: a crew sounds the same
// whatever its flight is called today.
func (s *Speaker) Know(who, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || s.ids[who] == id {
		return
	}
	if len(s.ids) > 500 {
		clear(s.ids)
	}
	s.ids[who] = id
}

// style is how a station sounds, by who talks there.
func (s *Speaker) style(who string) Style {
	s.mu.Lock()
	id := s.ids[who]
	s.mu.Unlock()
	if id == "" { // not known: then it is the station that has a voice
		id = who
	}
	return StyleOf(who, id)
}

const (
	queued = 8
	cached = 64
)

// NewSpeaker starts a synthesizer. syn is nil if there is none; then nothing
// is ever spoken.
func NewSpeaker(syn Synthesizer) *Speaker {
	s := &Speaker{syn: syn, out: make(chan Clip, queued), done: make(chan struct{}), cache: map[string]*Audio{}, heard: map[string]time.Time{}, ids: map[string]string{}}
	s.wake = sync.NewCond(&s.mu)
	if syn == nil {
		close(s.out)
		close(s.done)
		return s
	}
	go s.work()
	return s
}

// Clips delivers the audio.
func (s *Speaker) Clips() <-chan Clip { return s.out }

// Say queues a transmission. It never blocks.
func (s *Speaker) Say(t radio.Transmission) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.syn == nil || s.closed {
		return
	}
	if len(s.queue) >= queued {
		s.queue = s.queue[1:]
		s.Dropped++
	}
	s.queue = append(s.queue, t)
	s.wake.Signal()
}

// Follow speaks what has come up on the given frequencies since the last
// call, except for what the listener says at those positions. Call it after
// each step of a session.
func (s *Speaker) Follow(chs map[string]*radio.Channel, positions []string) {
	for _, p := range positions {
		c := chs[p]
		if c == nil || c.Current == nil || c.Current.Start.Equal(s.heard[p]) {
			continue
		}
		s.heard[p] = c.Current.Start
		if c.Current.Speaker != radio.Controller && c.Current.Text != "" {
			s.Say(*c.Current)
		}
	}
}

// Close stops after what is queued.
func (s *Speaker) Close() {
	s.mu.Lock()
	s.closed = true
	s.wake.Broadcast()
	s.mu.Unlock()
	<-s.done
}

// next takes the most urgent transmission from the queue: a controller waits
// for a readback, but nobody yet knows of a new call.
func (s *Speaker) next() (radio.Transmission, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.queue) == 0 && !s.closed {
		s.wake.Wait()
	}
	if len(s.queue) == 0 {
		return radio.Transmission{}, false
	}
	i := max(0, slices.IndexFunc(s.queue, func(t radio.Transmission) bool { return t.Speaker == radio.PilotReadback }))
	t := s.queue[i]
	s.queue = slices.Delete(s.queue, i, i+1)
	return t, true
}

func (s *Speaker) work() {
	defer close(s.done)
	defer close(s.out)
	for {
		t, ok := s.next()
		if !ok {
			return
		}
		began := time.Now()
		var pcm []int16
		a, err := s.start(t.From, t.Text, t.Speaker == radio.PilotRequest)
		if err == nil {
			pcm, err = a.All()
		}
		select {
		case s.out <- Clip{t, pcm, time.Since(began), err}:
		default: // nobody plays them
			s.mu.Lock()
			s.Dropped++
			s.mu.Unlock()
		}
	}
}

// ErrNoVoices means that nothing can be spoken; there are still captions.
var ErrNoVoices = errors.New("there are no voices; read the captions")

// Speak returns the audio of what a station says, synthesizing it if it has
// not been made yet. One that is being made is waited for, not made twice.
func (s *Speaker) Speak(who, words string) ([]int16, error) {
	a, err := s.start(who, words, false)
	if err != nil {
		return nil, err
	}
	return a.All()
}

// Stream returns the audio of what a station says at once, to be read while
// it is being made.
func (s *Speaker) Stream(who, words string) (*Audio, error) { return s.start(who, words, false) }

// StreamAs is Stream in a tone, through something.
func (s *Speaker) StreamAs(who, words string, t Tone, how Sound) (*Audio, error) {
	st := s.style(who).With(t)
	st.Plain, st.Phone, st.Blocked, st.Effect = how.Clear, how.Phone, how.Blocked, how.Effect
	if how.Pace > 0 {
		st.Speed, st.Breath = min(max(how.Pace, 0.65), 1.2), 0.3+max(0, 1-how.Pace)
	}
	return s.make(who, words, st)
}

// Sound is what a transmission comes through.
type Sound struct {
	Clear   bool    // nothing at all
	Phone   bool    // a telephone line
	Blocked bool    // somebody else transmits as well
	Effect  float32 // how strong the radio's sound is; 0 for the usual
	Pace    float32 // of somebody who explains, instead of the station's own; 1 is that of the radio
}

func (s *Speaker) start(who, words string, low bool) (*Audio, error) {
	st := s.style(who)
	st.Low = low
	return s.make(who, words, st)
}

func (s *Speaker) make(who, words string, st Style) (*Audio, error) {
	if s.syn == nil {
		return nil, ErrNoVoices
	}
	text := Pronounced(who, Speakable(words))
	st = st.said(text)
	key := fmt.Sprint(who, "|", st.Seed, "|", text, "|", st.Speed, st.Pitch, st.Plain, st.Phone, st.Blocked, st.Effect)
	s.mu.Lock()
	defer s.mu.Unlock()
	if a := s.cache[key]; a != nil && !a.gone() {
		return a, nil
	}
	a := newAudio()
	s.cache[key], s.order = a, append(s.order, key)
	if len(s.order) > cached {
		delete(s.cache, s.order[0])
		s.order = s.order[1:]
	}
	go func() {
		err := func() (err error) {
			defer func() {
				if x := recover(); x != nil { // captions still tell what was said
					err = fmt.Errorf("the voices failed: %v", x)
				}
			}()
			if x, ok := s.syn.(Streamer); ok {
				return x.Stream(Parts(text), st, a.add)
			}
			pcm, err := s.syn.Speak(text, st.Voice, st.Seed)
			if err == nil {
				_ = a.add(pcm)
			}
			return err
		}()
		a.finish(err)
		if err != nil { // the next try may work
			s.mu.Lock()
			if s.cache[key] == a {
				delete(s.cache, key)
				s.order = slices.DeleteFunc(s.order, func(k string) bool { return k == key })
			}
			s.mu.Unlock()
		}
	}()
	return a, nil
}

// Parts divides a transmission where a speaker would take a breath, so that
// the first words are ready early. Parts are long enough to sound natural.
func Parts(text string) []string {
	const enough = 4 // words
	var out []string
	from, words := 0, 0
	for i := 0; i < len(text); i++ {
		if text[i] == ' ' {
			words++
		}
		if text[i] == ',' && i+1 < len(text) && words+1 >= enough && len(strings.Fields(text[i+1:])) >= enough {
			out = append(out, strings.TrimSpace(text[from:i+1]))
			from, words = i+1, -1
		}
	}
	return append(out, strings.TrimSpace(text[from:]))
}

func seed(who string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(who))
	return h.Sum32()
}

// Voices are the synthetic voices of the model that VICE uses. They are not
// those of real people whom the game would imitate.
var Voices = []string{"af_alloy", "af_aoede", "af_bella", "af_heart", "af_jessica", "af_kore", "af_nova", "af_river", "af_sarah", "af_sky", "am_adam", "am_echo", "am_eric", "am_fenrir", "am_liam",
	"am_michael", "am_onyx", "am_puck", "bf_alice", "bf_emma", "bf_isabella", "bf_lily", "bm_daniel", "bm_fable", "bm_george", "bm_lewis"}

// Profiles are all voices that a station can have: those of the model, and
// those between two of them. There are 53, all of them synthetic.
func Profiles() []string {
	vs := slices.Clone(Voices)
	for _, b := range callsign.Blends {
		vs = append(vs, b.Name)
	}
	return vs
}

// StyleFor gives a station its way of speaking, always the same one: a voice
// that says its airline's name so that it is understood, a pace, a rhythm and
// a microphone.
func StyleFor(who string) Style { return StyleOf(who, who) }

// StyleOf is the same for a person, id, who talks for a station.
func StyleOf(who, id string) Style {
	h := seed(id)
	all := VoicesFor(who)
	part := func(shift int) float32 { return float32(seed(id+string(rune('a'+shift)))>>8%1000) / 999 }
	return Style{Who: who, Voice: all[int(h>>3)%len(all)], Speed: 0.87 + 0.26*part(0), Pitch: 0.97 + 0.06*part(1), Level: 0.68 + 0.32*part(2), Breath: 0.04 + 0.16*part(3), Seed: h}
}

// said is the style of one transmission: nobody says two things at exactly
// the same pace. The same words come out the same, so that they can be made
// before they are heard.
func (st Style) said(text string) Style {
	h := seed(st.Who + "|" + text)
	st.Speed *= 0.96 + 0.08*float32(h>>8%1000)/999
	st.Pitch *= 0.992 + 0.016*float32(h>>18%1000)/999
	return st
}

// VoicesFor are the voices of the model that a station can have: those that say
// its airline's name so that it is understood.
func VoicesFor(who string) []string {
	vs := Voices
	if n := callsign.ByICAO(callsign.Prefix(who)); n != nil && len(n.Voices) > 0 {
		vs = n.Voices
	}
	all := slices.Clone(vs)
	for _, b := range callsign.Blends { // it says a name as well as both of its voices do
		if slices.Contains(vs, b.A) && slices.Contains(vs, b.B) {
			all = append(all, b.Name)
		}
	}
	return all
}

// VoiceFor gives a station its voice, always the same one.
func VoiceFor(who string) string { return StyleFor(who).Voice }

// Pronounced writes the station's own name the way its voice has to be given
// it to say it well. It is for the synthesizer and never shown.
func Pronounced(who, text string) string {
	n := callsign.ByICAO(callsign.Prefix(who))
	if n == nil || n.Say == "" {
		return text
	}
	i := strings.Index(strings.ToLower(text), strings.ToLower(n.Telephony)+" ")
	if i < 0 {
		return text
	}
	return text[:i] + n.Say + text[i+len(n.Telephony):]
}

// Speakable writes a transmission the way it is said: digits one by one,
// altitudes in thousands and hundreds, and taxiways in the phonetic
// alphabet.
func Speakable(text string) string {
	var out []string
	fields := strings.Fields(text)
	for i, w := range fields {
		core := strings.TrimRight(w, ",.;:?!")
		tail := w[len(core):]
		if spelled(fields, i) {
			out = append(out, w)
			continue
		}
		prev := ""
		if i > 0 {
			prev = strings.ToLower(strings.Trim(fields[i-1], ",."))
		}
		out = append(out, speak(core, prev)+tail)
	}
	return strings.Join(out, " ")
}

// respelled are names that the voice says as they are heard, checked by
// hearing them back. KALLI is left as it is, because the voice says kalli as kali.
var respelled = map[string]string{"KALLI": "kalli", "WATSN": "watson"}

// SayName knows how names of fixes and procedures are said: DUCXS as ducks. It
// returns "" for one that it does not know. The game sets it from VICE's
// tables.
var SayName = func(name string) string { return "" }

// spokenName says a name that is not a word. A name the voice says well is
// respelled; any other is spelled in the phonetic alphabet, as a pilot spells
// a name nobody knows.
func spokenName(name string) string {
	if r, ok := respelled[name]; ok {
		return r
	}
	if r := SayName(name); r != "" {
		return r
	}
	return order.Spell(name)
}

// abbreviations are those that VICE writes with spaces between the letters. Such
// letters are no taxiways.
var abbreviations = []string{"DME", "FMS", "GLS", "GPS", "IFR", "ILS", "IMC", "LDeigh", "NDB", "RNP", "VFR", "VMC", "VOR"}

// spelled reports whether a word is part of an abbreviation, like the L in "I
// L S".
func spelled(fields []string, i int) bool {
	for from := max(0, i-2); from <= i && from+3 <= len(fields); from++ {
		if slices.Contains(abbreviations, fields[from]+fields[from+1]+strings.TrimRight(fields[from+2], ",.;:?!")) && len(fields[from]) == 1 && len(fields[from+1]) == 1 {
			return true
		}
	}
	return false
}

// grouped is a number written with a comma, like 11,000.
var grouped = regexp.MustCompile(`^\d{1,3},\d{3}$`)

func speak(w, prev string) string {
	if grouped.MatchString(w) {
		w = strings.Replace(w, ",", "", 1)
	}
	var digits, letters int
	upper := true
	for _, r := range w {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r >= 'A' && r <= 'Z':
			letters++
		default:
			upper = upper && r == '.'
		}
	}
	if letters == len(w)-1 && letters >= 4 && digits == 1 && w[letters] >= '0' && w[letters] <= '9' { // a procedure, like KALLI7
		return spokenName(w[:letters]) + " " + order.Spell(w[letters:])
	}
	if upper && digits == 0 && letters == len(w) && (letters == 2 || letters == 3) { // an abbreviation, like IFR
		return strings.Join(strings.Split(w, ""), " ")
	}
	if n, ok := strings.CutPrefix(w, "FL"); ok && letters == 2 && digits == 3 {
		return "flight level " + order.Spell(n)
	}
	if upper && digits == 0 && letters == len(w) && letters >= 4 && letters <= 6 { // a fix, like GRACO
		return spokenName(w)
	}
	switch {
	case digits == 0 && letters == 1 && len(w) == 1 && (w != "A" && w != "I" || prev == "via" || prev == "at" || prev == "taxiway" || prev == "on"):
		return order.Spell(w)
	case digits == 0:
		return w
	case letters == 0 && digits == len(w):
		if n := atoi(w); n >= 1000 && n <= 17900 && n%100 == 0 && prev != "squawk" && len(w) >= 4 {
			t, h := n/1000, n%1000/100
			s := order.Spell(fmt.Sprint(t)) + " thousand"
			if h > 0 {
				s += " " + order.Spell(fmt.Sprint(h)) + " hundred"
			}
			return s
		}
		return order.Spell(w)
	case letters == 0 && upper && strings.Count(w, ".") == 1:
		a, b, _ := strings.Cut(w, ".")
		if prev == "altimeter" {
			return order.Spell(a + b)
		}
		return order.Spell(a) + " point " + order.Spell(b)
	case digits <= 2 && letters == 1 && w[len(w)-1] >= 'A': // a runway
		side := map[byte]string{'L': "left", 'R': "right", 'C': "center"}[w[len(w)-1]]
		if side != "" {
			return order.Spell(w[:len(w)-1]) + " " + side
		}
	}
	return order.Spell(w)
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
		if n > math.MaxInt32 {
			return 0
		}
	}
	return n
}
