// speech/tts/live_test.go
// SPDX: GPL-3.0-only

package tts

import (
	"testing"

	"github.com/mmp/vice/math"
)

// In pieces the stretch gives what it gives in one.
func TestStretcherInPieces(t *testing.T) {
	in := make([]float32, 24000)
	for i := range in {
		in[i] = 0.4*math.Sin(float32(i)*0.05) + 0.2*math.Sin(float32(i)*0.013)
	}
	for _, rate := range []float32{0.9, 1.15, 1.4} {
		want := timeStretch(in, 24000, rate)
		for _, n := range []int{100, 1920, 24000} {
			s := newStretcher(24000, rate)
			var got []float32
			for i := 0; i < len(in); i += n {
				got = append(got, s.add(in[i:min(len(in), i+n)], false)...)
			}
			got = append(got, s.add(nil, true)...)
			if d := len(got) - len(want); d < -400 || d > 400 {
				t.Fatalf("rate %v in %d: %d samples, not %d", rate, n, len(got), len(want))
			}
			for i := range min(len(got), len(want)) - 1000 {
				if math.Abs(got[i]-want[i]) > 1e-3 {
					t.Fatalf("rate %v in %d: sample %d is %v, not %v", rate, n, i, got[i], want[i])
				}
			}
		}
	}
}

func TestGateShortensPauses(t *testing.T) {
	word, quiet := make([]float32, 2400), make([]float32, 24000)
	for i := range word {
		word[i] = 0.5
	}
	g := newGate(24000, 0.05)
	n := 0
	for _, s := range [][]float32{quiet, word, quiet, word, quiet[:480], word, quiet} {
		for i := 0; i < len(s); i += 1000 {
			n += len(g.add(s[i:min(len(s), i+1000)]))
		}
	}
	n += len(g.end())
	// Three words, 20 ms before them, a pause of 100 ms, one of 20 ms that is left alone, and 40 ms after.
	if want := 3*2400 + 480 + 2400 + 480 + 960; math.Abs(n-want) > 720 {
		t.Errorf("%d samples are left, not about %d", n, want)
	}
}

func TestLiveIsOneTransmission(t *testing.T) {
	var out []int16
	calls := 0
	l := NewLive(24000, 24000, Style{Speed: 1.2, Pitch: 1.03, Seed: 7}, func(p []int16) error { out = append(out, p...); calls++; return nil })
	for range 20 {
		s := make([]float32, 1920)
		for i := range s {
			s[i] = 0.3 * math.Sin(float32(i)*0.06)
		}
		if err := l.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	if calls < 5 {
		t.Errorf("only %d pieces before the end", calls)
	}
	if err := l.End(); err != nil {
		t.Fatal(err)
	}
	if s := float64(len(out)) / 24000; s < 1.25 || s > 1.55 {
		t.Errorf("1.6 s of speech took %.2f s at 1.2 times the pace", s)
	}
}
