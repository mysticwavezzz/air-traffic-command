// speech/tts/stream.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package tts

import (
	"fmt"
	"slices"

	"github.com/mmp/vice/math"
	"github.com/mmp/vice/rand"
)

// Style is how a transmission is spoken. The zero values of Speed and Pitch
// mean the usual ones.
type Style struct {
	Voice string
	Speed float32 // relative to the playback speed
	Pitch float32 // relative to the voice's own
	Seed  uint32  // of the radio
	Plain bool    // leave out the sound of the radio
	Low   bool    // yield to other synthesis
}

// SynthesizeStream speaks parts of one transmission after another and hands
// over the audio of each as soon as it is ready, so that playing can start
// long before all of it has been made. The parts come out as one
// transmission: one squelch, one radio, and natural pauses between them.
func SynthesizeStream(parts []string, st Style, emit func([]int16) error) error {
	t := globalTTS
	<-t.done
	mu, e := &t.readbackMu, t.readbackTTS
	if st.Low {
		mu, e = &t.contactMu, t.contactTTS
	}
	if e == nil {
		return fmt.Errorf("no voices: %w", t.loadErr)
	}
	id := slices.Index(kokoroVoiceNames, st.Voice)
	if id < 0 {
		return fmt.Errorf("%s: invalid voice", st.Voice)
	}
	speed, pitch := voiceSpeed(st.Voice), float32(1)
	if st.Speed > 0 {
		speed *= st.Speed
	}
	if st.Pitch > 0 {
		pitch = st.Pitch
	}
	kokoro := math.Clamp(speed, 0.8, maxKokoroSpeed)
	radio := newRadioStream(t.targetSampleRate, st.Seed)
	for i, part := range parts {
		mu.Lock()
		audio, err := e.Generate(part, id, kokoro)
		mu.Unlock()
		if err != nil {
			return err
		}
		samples := audio.Samples
		if len(parts) > 1 {
			samples = trimSilence(samples, audio.SampleRate, i == 0, i == len(parts)-1)
		}
		// Played faster it sounds higher; the time stretch makes up for it.
		samples = timeStretch(samples, audio.SampleRate, kokoroTempo(speed)/kokoroTempo(kokoro)/pitch)
		pcm := t.convertAndResample(samples, int(float32(audio.SampleRate)*pitch))
		if !st.Plain {
			key := make([]int16, t.targetSampleRate*20/1000)
			if i == 0 {
				pcm = append(slices.Clone(key), pcm...)
			}
			if i == len(parts)-1 {
				pcm = append(pcm, key...)
			}
			radio.process(pcm, i == 0, i == len(parts)-1)
		}
		if err := emit(pcm); err != nil {
			return err
		}
	}
	return nil
}

// trimSilence shortens the quiet that the model leaves around every part to a
// breath, except where the transmission begins and ends.
func trimSilence(s []float32, rate int, first, last bool) []float32 {
	const quiet = 0.01
	pause := rate * 60 / 1000
	from, to := 0, len(s)
	for from < len(s) && math.Abs(s[from]) < quiet {
		from++
	}
	for to > from && math.Abs(s[to-1]) < quiet {
		to--
	}
	if first {
		pause /= 2
	}
	from = max(0, from-pause)
	if last {
		return s[from:min(len(s), to+pause)]
	}
	return s[from:min(len(s), to+pause)]
}

// radioStream is addRadioEffect for a transmission that comes in pieces.
type radioStream struct {
	rate                           int
	static, engine, drive, inverse float32
	peak                           float32
	hp, lp1, lp2                   biquad
	nhp, nlp1, nlp2, elp           biquad
	noise                          *rand.Rand
	at                             int
}

func newRadioStream(rate int, seed uint32) *radioStream {
	p := rand.Make()
	p.Seed(uint64(seed))
	hp, lp := float32(p.IntRange(340, 400)), float32(p.IntRange(2300, 2550))
	r := &radioStream{rate: rate, static: p.Float32Range(0.10, 0.20), engine: p.Float32Range(0.025, 0.075), drive: p.Float32Range(1.45, 2.05),
		hp: highpassBiquad(rate, hp), lp1: lowpassBiquad(rate, lp), lp2: lowpassBiquad(rate, lp),
		nhp: highpassBiquad(rate, hp), nlp1: lowpassBiquad(rate, lp), nlp2: lowpassBiquad(rate, lp), elp: lowpassBiquad(rate, 230), noise: rand.Make()}
	r.inverse = 1 / tanhApprox(r.drive)
	return r
}

func (r *radioStream) process(pcm []int16, first, last bool) {
	buf := make([]float32, len(pcm))
	for i, v := range pcm {
		x := r.lp2.process(r.lp1.process(r.hp.process(float32(v) / 32767)))
		buf[i] = x
		r.peak = max(r.peak, math.Abs(x))
	}
	gain := float32(0.78)
	if r.peak > 0.001 {
		gain /= r.peak
	}
	attack, speechRelease, noiseRelease := r.rate*4/1000, r.rate*10/1000, r.rate*35/1000
	for i, speech := range buf {
		speech = math.Clamp(tanhApprox(speech*gain*r.drive)*r.inverse, -0.78, 0.78)
		static := r.nhp.process(r.nlp2.process(r.nlp1.process(r.noise.Float32Range(-1, 1))))
		noise := static*r.static + r.elp.process(r.noise.Float32Range(-1, 1))*r.engine
		se, ne := float32(1), float32(1)
		if first && i < attack {
			ne = float32(i) / float32(attack)
			se = ne * ne
		}
		if left := len(pcm) - i; last {
			if left <= noiseRelease {
				ne = float32(left) / float32(noiseRelease)
			}
			if left <= speechRelease {
				se = float32(left) / float32(speechRelease)
			}
		}
		pcm[i] = int16(math.Clamp(int((speech*se+noise*ne)*32767), -32768, 32767))
	}
}
