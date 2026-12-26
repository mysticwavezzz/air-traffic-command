//go:build cgo

// Package native runs the speech models on this computer. It needs cgo and
// the sherpa-onnx library.
package native

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/mmp/vice/log"
	"github.com/mmp/vice/speech/asr"
	"github.com/mmp/vice/speech/tts"
	"github.com/mmp/vice/util"

	"github.com/mmp/vice/atc/voice"
)

// Recognizers are the models that can listen, the preferred one first. Each is
// used as its project publishes it, under a license that allows it.
var Recognizers = []struct {
	Folder string
	Kind   asr.Kind
}{
	{"sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8", asr.Transducer}, // NVIDIA, CC BY 4.0
	{"sherpa-onnx-whisper-base.en", asr.Whisper},                   // OpenAI, MIT
}

type recognizer struct {
	m    *asr.Model
	name string
}

// Recognizer loads the first speech recognition model that is installed and
// works. ATC_RECOGNIZER names one to use instead. It is warmed up, because the
// first use is slow.
func Recognizer() (voice.Recognizer, error) {
	want := os.Getenv("ATC_RECOGNIZER")
	var failed error
	for _, r := range Recognizers {
		if want != "" && want != r.Folder {
			continue
		}
		if !util.ResourceExists("models/" + r.Folder + "/.complete") {
			continue
		}
		m, err := asr.Load(util.GetResourcePath("models/"+r.Folder), r.Kind, threads())
		if err == nil {
			_, _, err = m.Recognize(make([]float32, voice.Rate))
		}
		if err == nil {
			return recognizer{m, r.Folder}, nil
		}
		failed = errors.Join(failed, err)
	}
	if failed != nil {
		return nil, failed
	}
	return nil, fmt.Errorf("%w: no model is installed", voice.ErrNoModel)
}

// threads leaves something for the simulation and the page. More than eight do
// not make either model faster.
func threads() int { return max(1, min(8, runtime.NumCPU())) }

func (r recognizer) Name() string { return r.name }

func (r recognizer) Recognize(audio []int16) (string, error) {
	text, _, err := r.Hear(audio, false)
	return text, err
}

// loud is the level that audio is brought to: the model hardly hears quiet
// speech. What is quieter than a whisper is left alone, so that a room's noise
// does not become words.
const loud, whisper = 0.5, 0.004

// Hear recognizes audio and says how sure the model is. again listens another
// time with silence around the audio, which changes what a model makes of it.
func (r recognizer) Hear(audio []int16, again bool) (string, float64, error) {
	pad := 0
	if again {
		pad = voice.Rate * 3 / 10
	}
	f := make([]float32, pad+len(audio)+pad)
	defer clear(f)
	peak, sum := 0.0, 0.0
	for i, s := range audio {
		v := float64(s) / math.MaxInt16
		f[pad+i] = float32(v)
		peak, sum = max(peak, math.Abs(v)), sum+v*v
	}
	if len(audio) == 0 || math.Sqrt(sum/float64(len(audio))) < whisper {
		return "", 0, nil
	}
	for i := range f {
		f[i] *= float32(loud / peak)
	}
	text, sure, err := r.m.Recognize(f)
	if strings.HasPrefix(text, "[") || strings.HasPrefix(text, "(") {
		text = "" // Whisper's way to say that there were no words
	}
	return text, sure, err
}

// OutputRate is the sample rate of synthesized speech.
const OutputRate = 24000

type synthesizer struct {
	mu    sync.Mutex
	plain bool
}

// Synthesizer loads the voices: those of Pocket TTS and, while these are used
// already, those of Kokoro, or only the latter. ATC_VOICES names the one to use
// alone.
func Synthesizer(lg *log.Logger, rate int, plain bool) (voice.Synthesizer, error) {
	want := os.Getenv("ATC_VOICES")
	if want == "kokoro" {
		return Kokoro(lg, rate, plain)
	}
	p, err := newPocket(lg, rate, plain, want != "pocket")
	if err != nil && want != "pocket" {
		lg.Warnf("the voices of Pocket TTS are not used: %v", err)
		return Kokoro(lg, rate, plain)
	}
	if err == nil && want != "pocket" {
		go func() {
			if _, err := p.fallback(); err != nil {
				lg.Warnf("the voices of Kokoro are not used: %v", err)
			}
		}()
	}
	return p, err
}

// Kokoro loads the voices of Kokoro. With plain set it leaves out the sound of
// a radio. rate is that of the audio it makes; the first call decides it.
func Kokoro(lg *log.Logger, rate int, plain bool) (voice.Synthesizer, error) {
	tts.PreloadTTSModel(lg, nil, rate)
	for began := time.Now(); time.Since(began) < time.Minute; time.Sleep(50 * time.Millisecond) {
		if err, done := tts.CheckTTSLoadError(); done {
			return &synthesizer{plain: plain}, err
		}
	}
	return nil, errors.New("the voices took too long to load")
}

func (s *synthesizer) Speak(text, voice string, seed uint32) ([]int16, error) {
	if s.plain {
		return tts.SynthesizePlainTTS(text, voice)
	}
	return tts.SynthesizeReadbackTTS(text, voice, seed)
}

// Stream speaks a transmission part by part.
func (s *synthesizer) Stream(parts []string, st voice.Style, emit func([]int16) error) error {
	return tts.SynthesizeStream(parts, style(st, s.plain), emit)
}

func style(st voice.Style, plain bool) tts.Style {
	return tts.Style{Voice: st.Voice, Speed: st.Speed, Pitch: st.Pitch, Seed: st.Seed, Plain: plain || st.Plain, Low: st.Low,
		Phone: st.Phone, Blocked: st.Blocked, Effect: st.Effect, Level: st.Level, Breath: st.Breath}
}
