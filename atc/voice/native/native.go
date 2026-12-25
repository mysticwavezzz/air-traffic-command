//go:build cgo

// Package native uses the speech models that come with VICE. It needs cgo
// and VICE's native libraries.
package native

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/mmp/vice/log"
	"github.com/mmp/vice/parakeet"
	"github.com/mmp/vice/speech/tts"
	"github.com/mmp/vice/util"

	"github.com/mmp/vice/atc/voice"
)

const model = "models/ggml-rasr-parakeet-v1-q8_0.bin"

type recognizer struct{ m *parakeet.Model }

// Recognizer loads the speech recognition model. It is warmed up, because
// the first use is slow.
func Recognizer() (voice.Recognizer, error) {
	if !util.ResourceExists(model) {
		return nil, fmt.Errorf("%w: %s is missing", voice.ErrNoModel, model)
	}
	m, err := parakeet.LoadModel(util.GetResourcePath(model))
	if err != nil {
		return nil, err
	}
	if _, err := m.Transcribe(make([]float32, voice.Rate)); err != nil {
		return nil, err
	}
	return recognizer{m}, nil
}

func (r recognizer) Recognize(audio []int16) (string, error) {
	f := make([]float32, len(audio))
	for i, s := range audio {
		f[i] = float32(s) / math.MaxInt16
	}
	defer clear(f)
	text, err := r.m.Transcribe(f)
	if err == nil && text == "" {
		text, err = r.m.TranscribePadded(f) // it misses some short ones without
	}
	return text, err
}

// OutputRate is the sample rate of synthesized speech.
const OutputRate = 24000

type synthesizer struct {
	mu    sync.Mutex
	plain bool
}

// Synthesizer loads the speech synthesis model. With plain set it leaves out
// the sound of a radio. rate is that of the audio it makes; the first call
// decides it.
func Synthesizer(lg *log.Logger, rate int, plain bool) (voice.Synthesizer, error) {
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
	return tts.SynthesizeStream(parts, tts.Style{Voice: st.Voice, Speed: st.Speed, Pitch: st.Pitch, Seed: st.Seed, Plain: s.plain, Low: st.Low}, emit)
}
