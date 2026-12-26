//go:build cgo

package native

import (
	"bufio"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mmp/vice/log"
	"github.com/mmp/vice/speech/tts"
	"github.com/mmp/vice/util"

	"github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/models"
	"github.com/mmp/vice/atc/voice"
)

// Pocket TTS runs as a program of its own beside this one, atc-voice, that is
// built from Kyutai's source by scripts/build_pocket.sh. They talk through
// pipes. Stations get its voices. Those of Kokoro take much more memory and
// computing, so it is loaded only when more stations talk than there are voices,
// or when Pocket TTS fails, while nobody waits for it, and is given up again when
// it has had nothing to say for a while. If Pocket TTS is not there Kokoro
// speaks alone.

//go:embed pocket.yaml
var pocketConfig []byte

// PocketVoice is a voice of Pocket TTS that may be used for any purpose.
type PocketVoice struct {
	Name string
	Pace float32 // that brings it to the pace of the others
}

// PocketVoices are those whose license allows any use. Kyutai made them from
// recordings that people gave for this: VCTK and Alba MacKenna (CC BY 4.0), and
// donated voices and LibriVox readers (CC0). Two more that Kyutai offers are
// not for commercial use, and are left out.
var PocketVoices = []PocketVoice{
	{"alba", 1.06}, {"anna", 1.21}, {"azelma", 1.14}, {"bill_boerst", 1.06}, {"caro_davy", 1.25}, {"charles", 1.08}, {"eponine", 1.16}, {"eve", 1.06}, {"fantine", 1.09}, {"george", 1.02},
	{"jane", 1.14}, {"javert", 1.22}, {"marius", 0.92}, {"mary", 1.11}, {"michael", 1.09}, {"paul", 1.15}, {"peter_yearsley", 1.11}, {"stuart_bell", 1.28}, {"vera", 1.15},
}

// pocketPace is how much faster than the model speaks a controller or pilot
// does. Most of the difference is in the pauses, which are cut to a breath.
const pocketPace = 1.18

// pocketRate is the sample rate of the model.
const pocketRate = 24000

type pocket struct {
	lg    *log.Logger
	dir   string
	rate  int
	plain bool

	busy sync.Mutex // one transmission at a time
	run  *speaking
	low  sync.Mutex // those that may wait do so here

	mu     sync.Mutex
	cast   map[uint32]*role
	failed int

	back   bool // Kokoro may take over
	behind sync.Mutex
	second voice.Synthesizer
	both   atomic.Bool // Kokoro is loaded, and its voices are given to stations
	asked  bool        // Kokoro is being loaded, or cannot be; p.mu
	rest   *time.Timer // until it is unloaded; p.behind
}

// role is the voice that a station has.
type role struct {
	voice string
	last  time.Time
}

// speaking is the running program.
type speaking struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func pocketProgram() (string, error) {
	name := "atc-voice"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if p := os.Getenv("ATC_VOICE_PROGRAM"); p != "" {
		return p, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	for _, p := range []string{filepath.Join(filepath.Dir(self), name), filepath.Join("dist", name)} {
		if _, err := os.Stat(p); err == nil {
			return filepath.Abs(p)
		}
	}
	return "", fmt.Errorf("%s is not beside the program", name)
}

func newPocket(lg *log.Logger, rate int, plain, back bool) (*pocket, error) {
	if !util.ResourceExists("models/" + models.Pocket + "/.complete") {
		return nil, errors.New("they are not installed")
	}
	dir, err := filepath.Abs(util.GetResourcePath("models/" + models.Pocket))
	if err != nil {
		return nil, err
	}
	p := &pocket{lg: lg, dir: dir, rate: rate, plain: plain, back: back, cast: map[uint32]*role{}}
	p.busy.Lock()
	defer p.busy.Unlock()
	return p, p.start()
}

// start runs the program and waits until its model is loaded. p.busy is held.
func (p *pocket) start() error {
	exe, err := pocketProgram()
	if err != nil {
		return err
	}
	config := filepath.Join(p.dir, "atc.yaml")
	if b, err := os.ReadFile(config); err != nil || string(b) != string(pocketConfig) {
		if err := os.WriteFile(config, pocketConfig, 0o644); err != nil {
			return err
		}
	}
	c := exec.Command(exe, "pipe", "--config", "atc.yaml", "--quantize")
	c.Dir = p.dir
	quiet(c)
	in, err := c.StdinPipe()
	if err != nil {
		return err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	r := &speaking{c, in, bufio.NewReaderSize(out, 1<<16)}
	// A model that does not load must not keep anybody waiting for ever.
	t := time.AfterFunc(time.Minute, func() { _ = c.Process.Kill() })
	defer t.Stop()
	if err := r.answer(nil); err != nil {
		r.stop()
		return fmt.Errorf("the voices did not load: %w", err)
	}
	p.run = r
	runtime.AddCleanup(p, func(r *speaking) { r.stop() }, r)
	return nil
}

func (r *speaking) stop() {
	_ = r.in.Close()
	_ = r.cmd.Process.Kill()
	_ = r.cmd.Wait()
}

// answer reads audio until the program says that it has ended.
func (r *speaking) answer(take func([]float32) error) error {
	const failed = 1<<32 - 1
	var taking error
	for {
		var n uint32
		if err := binary.Read(r.out, binary.LittleEndian, &n); err != nil {
			return fmt.Errorf("the voices stopped: %w", err)
		}
		bad := n == failed
		if bad {
			if err := binary.Read(r.out, binary.LittleEndian, &n); err != nil {
				return err
			}
		}
		if n == 0 {
			return taking
		}
		if n > 1<<26 {
			return fmt.Errorf("the voices sent %d bytes at once", n)
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(r.out, b); err != nil {
			return err
		}
		if bad {
			return refused(b)
		}
		if take == nil || taking != nil {
			continue
		}
		s := make([]float32, n/2)
		for i := range s {
			s[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
		}
		if taking = take(s); taking != nil {
			if _, err := io.WriteString(r.in, "stop\n"); err != nil {
				return err
			}
		}
	}
}

// refused is what the program says of a request it cannot do; it goes on.
type refused string

func (r refused) Error() string { return string(r) }

func (p *pocket) Name() string { return "Pocket TTS" }

func (p *pocket) Speak(text, name string, seed uint32) ([]int16, error) {
	var pcm []int16
	err := p.Stream([]string{text}, voice.Style{Voice: name, Speed: 1, Pitch: 1, Seed: seed}, func(s []int16) error { pcm = append(pcm, s...); return nil })
	return pcm, err
}

// Stream speaks a transmission and hands it over as it is made.
func (p *pocket) Stream(parts []string, st voice.Style, emit func([]int16) error) error {
	if st.Low {
		p.low.Lock()
		defer p.low.Unlock()
	}
	if err := emit(nil); err != nil {
		return err
	}
	sent := false
	take := func(s []int16) error { sent = true; return emit(s) }
	name := p.part(st)
	i := slices.IndexFunc(PocketVoices, func(v PocketVoice) bool { return v.Name == name })
	if i < 0 {
		other := st
		other.Voice = name
		if k := p.other(); k != nil {
			err := k.(voice.Streamer).Stream(parts, other, take)
			if err == nil || sent {
				return err
			}
			p.lg.Errorf("Kokoro: %v", err)
		}
		i = int(st.Seed>>3) % len(PocketVoices)
	}
	var err error
	for range 2 { // starting it again takes less time than loading Kokoro
		p.busy.Lock()
		if err = emit(nil); err != nil { // nobody waited for it
			p.busy.Unlock()
			return err
		}
		err = p.stream(pocketSpell(strings.Join(parts, " ")), PocketVoices[i], st, take)
		var no refused
		if err != nil && !errors.As(err, &no) && !errors.Is(err, voice.ErrUnheard) && p.run != nil {
			p.run.stop()
			p.run = nil
		}
		p.busy.Unlock()
		if err == nil || sent || errors.As(err, &no) {
			break
		}
	}
	if err == nil || sent || !p.back {
		return err
	}
	p.lg.Errorf("Pocket TTS: %v", err)
	k, kerr := p.fallback()
	if kerr != nil {
		return errors.Join(err, kerr)
	}
	return k.(voice.Streamer).Stream(parts, st, emit)
}

// fallback loads Kokoro if it is not loaded yet.
func (p *pocket) fallback() (voice.Synthesizer, error) {
	p.behind.Lock()
	defer p.behind.Unlock()
	if p.second == nil {
		k, err := Kokoro(p.lg, p.rate, p.plain)
		if err != nil {
			return nil, err
		}
		p.second = k
		p.both.Store(true)
	}
	p.used()
	return p.second, nil
}

// other returns Kokoro if it is loaded, and nil if not.
func (p *pocket) other() voice.Synthesizer {
	p.behind.Lock()
	defer p.behind.Unlock()
	if p.second != nil {
		p.used()
	}
	return p.second
}

// idle is how long Kokoro stays loaded without anything to say.
const idle = 10 * time.Minute

// used puts off the time when Kokoro is unloaded. p.behind is held.
func (p *pocket) used() {
	if p.rest != nil {
		p.rest.Stop()
	}
	p.rest = time.AfterFunc(idle, p.unload)
}

func (p *pocket) unload() {
	p.behind.Lock()
	defer p.behind.Unlock()
	if p.second == nil {
		return
	}
	p.both.Store(false)
	p.second = nil
	tts.Unload()
	p.mu.Lock()
	p.asked = false
	p.mu.Unlock()
}

// ask has Kokoro loaded while the game goes on. p.mu is held.
func (p *pocket) ask() {
	if !p.back || p.asked || p.both.Load() {
		return
	}
	p.asked = true
	go func() {
		if _, err := p.fallback(); err != nil {
			p.lg.Warnf("the voices of Kokoro are not used: %v", err)
		}
	}()
}

func (p *pocket) stream(text string, v PocketVoice, st voice.Style, emit func([]int16) error) error {
	const tries = 3 // after that it is left alone
	if p.run == nil {
		if p.failed >= tries {
			return errors.New("the voices failed too often")
		}
		p.failed++
		if err := p.start(); err != nil {
			return err
		}
	}
	s := style(st, p.plain)
	s.Speed = max(0.65, s.Speed) * pocketPace * v.Pace
	if s.Pitch > 0 { // there are fewer voices, so they differ more in pitch
		s.Pitch = 1 + 1.6*(s.Pitch-1)
	}
	b, err := json.Marshal(map[string]string{"voice": "embeddings/" + v.Name + ".safetensors", "text": text})
	if err != nil {
		return err
	}
	if _, err := p.run.in.Write(append(b, '\n')); err != nil {
		return err
	}
	l := tts.NewLive(pocketRate, p.rate, s, emit)
	if err := p.run.answer(l.Add); err != nil {
		return err
	}
	p.failed = 0
	return l.End()
}

const (
	// lately is how long a voice belongs to whoever was heard with it last.
	// By then a listener takes the next one for somebody else, all the more as
	// no two stations have the same pitch, pace and radio.
	lately = 8 * time.Minute
	// Roles of stations that have been silent for so long are forgotten.
	forgotten = 2 * time.Hour
	// aside is the share of the stations heard lately that Kokoro may speak
	// for: one of so many.
	aside = 4
)

// part gives a station its voice. It keeps it. A new one gets the voice that
// goes with who it is, or if that was heard lately another one: of Pocket TTS,
// which sound more like people, or else one of Kokoro that says the name of the
// airline well. If all were heard lately it gets the one of Pocket TTS that was
// heard the longest ago.
func (p *pocket) part(st voice.Style) string {
	for _, v := range PocketVoices {
		if v.Name == st.Voice {
			return v.Name
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	ours := func(v string) bool {
		return slices.ContainsFunc(PocketVoices, func(x PocketVoice) bool { return x.Name == v })
	}
	if r := p.cast[st.Seed]; r != nil && (ours(r.voice) || p.both.Load()) {
		r.last = now
		return r.voice
	}
	used := map[string]time.Time{}
	active, theirs := 0, 0 // stations heard lately, and those of them that Kokoro speaks for
	for k, r := range p.cast {
		if now.Sub(r.last) > forgotten {
			delete(p.cast, k)
			continue
		}
		if now.Sub(r.last) <= lately {
			if active++; !ours(r.voice) {
				theirs++
			}
		}
		if r.last.After(used[r.voice]) {
			used[r.voice] = r.last
		}
	}
	first := int(st.Seed >> 3)
	var all []string
	for k := range PocketVoices {
		all = append(all, PocketVoices[(first+k)%len(PocketVoices)].Name)
	}
	best := all[0]
	for _, v := range all {
		if now.Sub(used[v]) > lately {
			best = v
			break
		}
		if used[v].Before(used[best]) {
			best = v
		}
	}
	if now.Sub(used[best]) <= lately {
		p.ask() // for those that come next
		if p.both.Load() && theirs*aside < active {
			vs := voice.VoicesFor(st.Who)
			for k := range vs {
				if v := vs[(first+k)%len(vs)]; now.Sub(used[v]) > lately {
					best = v
					break
				}
			}
		}
	}
	p.cast[st.Seed] = &role{best, now}
	return best
}

// pocketNames are airlines' names as Pocket TTS has to be given them to say
// them well. What Kokoro needs is another matter, and is taken back first.
var pocketNames = map[string]string{"execjet": "Execk Jet", "ups": "U P S", "goodspeed": "Good speed", "cargo south": "cargo southe"}

// pocketSpell writes a transmission the way Pocket TTS says it well.
func pocketSpell(text string) string {
	for _, n := range callsign.All() {
		form := pocketNames[strings.ToLower(n.Telephony)]
		if form == "" {
			form = n.Telephony
		}
		for _, was := range []string{n.Say, n.Telephony} {
			if was == "" || was == form {
				continue
			}
			if i := strings.Index(strings.ToLower(text), strings.ToLower(was)+" "); i >= 0 && (i == 0 || text[i-1] == ' ') {
				text = text[:i] + form + text[i+len(was):]
				break
			}
		}
	}
	return text
}
