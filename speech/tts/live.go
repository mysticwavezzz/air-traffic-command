// speech/tts/live.go
// SPDX: GPL-3.0-only

package tts

import (
	"github.com/mmp/vice/math"
)

// Live turns the voice of a model that hands over audio as it makes it into a
// transmission: pauses are cut to a breath, the pace and pitch are set, and
// the radio is laid over it, all while the rest is still being made.
type Live struct {
	st      Style
	from    int
	rate    int
	gate    gate
	stretch *stretcher
	radio   *radioStream
	pitch   float32
	begun   bool
	emit    func([]int16) error
	pending []int16
}

// NewLive begins a transmission of audio that comes at one rate and leaves at
// another. st.Speed is relative to how the model speaks.
func NewLive(from, rate int, st Style, emit func([]int16) error) *Live {
	l := &Live{st: st, from: from, rate: rate, pitch: 1, emit: emit, radio: newRadioStream(rate, st)}
	if st.Pitch > 0 {
		l.pitch = st.Pitch
	}
	speed := st.Speed
	if speed <= 0 {
		speed = 1
	}
	l.gate = newGate(from, st.Breath)
	// Played faster it sounds higher; the stretch makes up for it.
	l.stretch = newStretcher(from, speed/l.pitch)
	return l
}

// Add takes the next samples.
func (l *Live) Add(s []float32) error { return l.put(l.gate.add(s), false) }

// End is called once after the last of them.
func (l *Live) End() error { return l.put(l.gate.end(), true) }

func (l *Live) put(s []float32, last bool) error {
	s = l.stretch.add(s, last)
	s = resampleAudio(s, int(float32(l.from)*l.pitch), l.rate)
	pcm := l.pending
	for _, v := range s {
		pcm = append(pcm, int16(math.Clamp(v, -1, 1)*32767))
	}
	l.pending = nil
	// The radio's level follows the loudest sound so far, so it begins with
	// enough of the voice to know it.
	if least := l.rate / 6; !last && !l.begun && len(pcm) < least || !last && len(pcm) == 0 {
		l.pending = pcm
		return nil
	}
	if !l.st.Plain {
		key := make([]int16, l.rate*20/1000)
		if !l.begun {
			pcm = append(key, pcm...)
		}
		if last {
			pcm = append(pcm, make([]int16, l.rate*40/1000)...)
		}
		l.radio.process(pcm, !l.begun, last)
	}
	l.begun = true
	return l.emit(pcm)
}

// gate drops the quiet at both ends of speech and shortens it in between.
type gate struct {
	block, pause int
	in, held     []float32
	begun        bool
}

func newGate(rate int, breath float32) gate {
	if breath == 0 {
		breath = 0.06
	}
	return gate{block: rate / 100, pause: int(float32(rate) * (0.05 + breath))}
}

func (g *gate) add(s []float32) []float32 {
	const quiet = 0.012
	g.in = append(g.in, s...)
	var out []float32
	for len(g.in) >= g.block {
		b := g.in[:g.block]
		g.in = g.in[g.block:]
		loud := false
		for _, v := range b {
			loud = loud || math.Abs(v) > quiet
		}
		if !loud {
			g.held = append(g.held, b...)
			continue
		}
		if h := g.held; !g.begun {
			out = append(out, h[max(0, len(h)-2*g.block):]...) // a soft beginning belongs to the word
		} else if len(h) > g.pause {
			out = append(append(out, h[:g.pause/2]...), h[len(h)-g.pause/2:]...)
		} else {
			out = append(out, h...)
		}
		g.begun, g.held = true, g.held[:0]
		out = append(out, b...)
	}
	return out
}

func (g *gate) end() []float32 {
	h := append(g.held, g.in...)
	g.held, g.in = nil, nil
	if !g.begun {
		return nil
	}
	return h[:min(len(h), 4*g.block)]
}

// stretcher is timeStretch for audio that comes in pieces.
type stretcher struct {
	rate                 float32
	win, hop, tol, pad   int
	window               []float32
	search               func(ref, x []float32) int
	x                    []float32 // padded in front
	k, prev, out, length int
	mix, weight          []float32 // from out on
}

func newStretcher(sampleRate int, rate float32) *stretcher {
	s := &stretcher{rate: rate, win: sampleRate * 30 / 1000, tol: sampleRate * 10 / 1000, prev: -1}
	s.hop, s.pad = s.win/2, s.tol+s.win
	s.x = make([]float32, s.pad)
	s.window = make([]float32, s.win)
	for i := range s.window {
		s.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float32(i)/float32(s.win))
	}
	s.search = makeShiftSearch(2*s.tol + s.win)
	return s
}

func (s *stretcher) add(in []float32, last bool) []float32 {
	if s.rate == 1 {
		return in
	}
	s.x = append(s.x, in...)
	s.length += len(in)
	total := 0
	if last {
		s.x = append(s.x, make([]float32, s.pad+2*s.win)...)
		total = int(float32(s.length) / s.rate)
	}
	for ; ; s.k++ {
		ta := int(float32(s.k) * float32(s.hop) * s.rate)
		if last && (s.k*s.hop >= total || ta >= s.length) {
			break
		}
		if !last && s.pad+ta+2*s.tol+2*s.win > len(s.x) {
			break
		}
		start := s.pad + ta
		if s.prev >= 0 {
			first := start - s.tol
			start = first + s.search(s.x[s.prev+s.hop:s.prev+s.hop+s.win], s.x[first:first+2*s.tol+s.win])
		}
		at := s.k*s.hop - s.out
		for len(s.mix) < at+s.win {
			s.mix, s.weight = append(s.mix, 0), append(s.weight, 0)
		}
		for i, w := range s.window {
			s.mix[at+i] += w * s.x[start+i]
			s.weight[at+i] += w
		}
		s.prev = start
	}
	ready := s.k*s.hop - s.out // nothing more is added before the next window
	if last {
		ready = total - s.out
	}
	ready = max(0, min(ready, len(s.mix)))
	out := make([]float32, ready)
	for i := range out {
		if out[i] = s.mix[i]; s.weight[i] > 1e-3 {
			out[i] /= s.weight[i]
		}
	}
	s.mix, s.weight, s.out = s.mix[ready:], s.weight[ready:], s.out+ready
	return out
}
