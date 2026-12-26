//go:build cgo

package native

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/log"

	"github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/voice"
)

func pocketFor(t *testing.T, back bool) *pocket {
	t.Helper()
	t.Chdir("../../..")
	p, err := newPocket(log.New(false, "error", t.TempDir()), OutputRate, true, back)
	if err != nil {
		t.Skip(err)
	}
	return p
}

var pocketLines = []string{
	"Richmond Ground, Endeavor 382, ready to taxi with information bravo",
	"runway 16, taxi via A, U1, hold short of runway 20, Skywest 5120",
	"right heading 190, 2,000 until established, cleared ILS runway 16 approach, United 877",
	"squawk 4621, Brickyard 901",
}

// TestPocketVoices has every voice say four transmissions, writes down how
// fast it speaks, and has the recognizer listen. ATC_SAMPLES keeps the audio.
func TestPocketVoices(t *testing.T) {
	p := pocketFor(t, false)
	rec, err := Recognizer()
	if err != nil {
		t.Skip(err)
	}
	total, wrongs := 0, 0
	for _, v := range PocketVoices {
		var long float64
		wrong, words, heard := 0, 0, []string{}
		for i, text := range pocketLines {
			say := voice.Speakable(text)
			var pcm []int16
			st := voice.Style{Voice: v.Name, Speed: 1, Pitch: 1, Seed: 5}
			if err := p.Stream([]string{say}, st, func(s []int16) error { pcm = append(pcm, s...); return nil }); err != nil {
				t.Fatal(v.Name, err)
			}
			long += float64(len(pcm)) / OutputRate
			got, err := rec.Recognize(down(pcm))
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Fields(plainWords(say))
			if d := distance(want, strings.Fields(plainWords(voice.Speakable(got)))); d > 0 {
				wrong += d
				heard = append(heard, got)
			}
			words += len(want)
			if d := os.Getenv("ATC_SAMPLES"); d != "" {
				wav(t, filepath.Join(d, fmt.Sprintf("pocket-%s-%d.wav", v.Name, i)), pcm)
			}
		}
		t.Logf("%-15s %4.1f s  %2d of %d words  %s", v.Name, long, wrong, words, strings.Join(heard, " | "))
		if wrong > words/3 {
			t.Errorf("%s is not understood", v.Name)
		}
		total, wrongs = total+words, wrongs+wrong
	}
	t.Logf("%d of %d words are written differently", wrongs, total)
}

// A program that dies is started again, and if it cannot be, Kokoro speaks.
func TestPocketFails(t *testing.T) {
	p := pocketFor(t, true)
	say := func() (int, error) {
		n := 0
		return n, p.Stream([]string{"runway one six"}, voice.StyleFor("DAL12"), func(s []int16) error { n += len(s); return nil })
	}
	if _, err := say(); err != nil {
		t.Fatal(err)
	}
	_ = p.run.cmd.Process.Kill()
	if _, err := say(); err != nil {
		t.Errorf("after the program was killed: %v", err)
	}
	if p.both.Load() {
		t.Error("Kokoro was loaded, although the program only had to be started again")
	}
	if _, err := say(); err != nil || p.run == nil {
		t.Errorf("it did not start again: %v", err)
	}
	t.Setenv("ATC_VOICE_PROGRAM", filepath.Join(t.TempDir(), "nothing"))
	_ = p.run.cmd.Process.Kill()
	for range 5 {
		if _, err := say(); err != nil {
			t.Error(err)
		}
	}
	if p.failed != 3 {
		t.Errorf("it was started %d times", p.failed)
	}
	if !p.both.Load() {
		t.Error("Kokoro did not speak for it")
	}
	p.unload()
	if p.both.Load() || p.other() != nil {
		t.Error("Kokoro is still loaded")
	}
	if _, err := say(); err != nil || !p.both.Load() {
		t.Errorf("Kokoro was not loaded again: %v", err)
	}
}

// Stations keep their voices and share them only when there are too many.
func TestPocketCast(t *testing.T) {
	p := &pocket{cast: map[uint32]*role{}}
	kokoro := func() (n int) {
		for _, v := range has(p) {
			if !slices.ContainsFunc(PocketVoices, func(x PocketVoice) bool { return x.Name == v }) {
				n++
			}
		}
		return n
	}
	got, used := map[string]string{}, map[string]bool{}
	add := func(n int, airline string) {
		for range n {
			who := fmt.Sprint(airline, 100+len(got))
			got[who] = p.part(voice.StyleFor(who))
			used[got[who]] = true
		}
	}
	add(len(PocketVoices), "DAL")
	for _, v := range PocketVoices {
		if !used[v.Name] {
			t.Errorf("nobody has the voice %s", v.Name)
		}
	}
	p.both.Store(true)
	add(20, "DAL")
	if n := kokoro(); n == 0 || n > len(p.cast)/aside+1 {
		t.Errorf("Kokoro speaks for %d of %d stations", n, len(p.cast))
	}
	for who, v := range got {
		if p.part(voice.StyleFor(who)) != v {
			t.Errorf("%s has another voice", who)
		}
	}
	for _, r := range p.cast {
		if r.voice == "jane" {
			r.last = r.last.Add(-time.Hour)
		}
	}
	if v := p.part(voice.StyleFor("UAL1")); v != "jane" {
		t.Errorf("a new station has the voice %s and not the one that is free", v)
	}
	add(100, "UAL") // more than there are
	if n := kokoro(); n > len(p.cast)/aside+1 {
		t.Errorf("Kokoro speaks for %d of %d stations", n, len(p.cast))
	}
	for _, r := range p.cast {
		r.last = r.last.Add(-3 * time.Hour)
	}
	p.part(voice.StyleFor("AAL7"))
	if len(p.cast) != 1 {
		t.Errorf("%d stations are remembered after three hours", len(p.cast))
	}
}

func has(p *pocket) (vs []string) {
	for _, r := range p.cast {
		vs = append(vs, r.voice)
	}
	return vs
}

// TestMixed has stations with voices of both kinds speak, each in its own way,
// and compares pace and loudness of the two kinds.
func TestMixed(t *testing.T) {
	p := pocketFor(t, true)
	rec, err := Recognizer()
	if err != nil {
		t.Skip(err)
	}
	if _, err := p.fallback(); err != nil {
		t.Skip(err)
	}
	text := voice.Speakable("runway 16, taxi via A, U1, hold short of runway 20, Delta 1482")
	want := strings.Fields(plainWords(text))
	var long, loudness [2][]float64
	for i := range 32 {
		st := voice.StyleFor(fmt.Sprint("DAL", 1000+7*i))
		var pcm []int16
		if err := p.Stream(voice.Parts(text), st, func(s []int16) error { pcm = append(pcm, s...); return nil }); err != nil {
			t.Fatal(err)
		}
		name, kind := p.part(st), 1
		if slices.ContainsFunc(PocketVoices, func(v PocketVoice) bool { return v.Name == name }) {
			kind = 0
		}
		sum := 0.0
		for _, v := range pcm {
			sum += float64(v) * float64(v)
		}
		s, l := float64(len(pcm))/float64(p.rate), math.Sqrt(sum/float64(len(pcm)))/32768/float64(st.Level)
		long[kind], loudness[kind] = append(long[kind], s), append(loudness[kind], l)
		got, err := rec.Recognize(down(pcm))
		if err != nil {
			t.Fatal(err)
		}
		d := distance(want, strings.Fields(plainWords(voice.Speakable(got))))
		t.Logf("%-16s pace %.2f  %.1f s  level %.3f  %d of %d words wrong  %s", name, st.Speed, s, l, d, len(want), got)
		if d > len(want)/3 {
			t.Errorf("%s is not understood", name)
		}
	}
	for k, name := range []string{"Pocket TTS", "Kokoro"} {
		if len(long[k]) == 0 {
			t.Fatalf("no voice of %s was used", name)
		}
		t.Logf("%-10s %d voices, %.1f to %.1f s, mean %.1f s, level %.3f", name, len(long[k]), slices.Min(long[k]), slices.Max(long[k]), mean(long[k]), mean(loudness[k]))
	}
}

func mean(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}

// TestPocketNames has every voice say every airline's name the way the game
// has it said, and the recognizer listen: nobody may be left wondering who
// calls. It takes long, so ATC_NAMES=1/2 does the first half of the voices.
func TestPocketNames(t *testing.T) {
	var part, of int
	if _, err := fmt.Sscanf(os.Getenv("ATC_NAMES"), "%d/%d", &part, &of); err != nil {
		t.Skip("set ATC_NAMES=1/1 to test the names of airlines")
	}
	p := pocketFor(t, false)
	rec, err := Recognizer()
	if err != nil {
		t.Skip(err)
	}
	bad, all := map[string][]string{}, 0
	for i, v := range PocketVoices {
		if i%of != part-1 {
			continue
		}
		for _, n := range callsign.All() {
			words := voice.Speakable(n.Telephony + " 382, pushback approved")
			var pcm []int16
			st := voice.Style{Voice: v.Name, Speed: 1, Pitch: 1}
			if err := p.Stream([]string{voice.Pronounced(n.ICAO+"382", words)}, st, func(s []int16) error { pcm = append(pcm, s...); return nil }); err != nil {
				t.Fatal(err)
			}
			got, err := rec.Recognize(down(pcm))
			if err != nil {
				t.Fatal(err)
			}
			all++
			h := heardName(got)
			known := key(h) == key(n.Telephony)
			for _, a := range n.Aliases {
				known = known || key(a) == key(h)
			}
			if !known {
				bad[n.Telephony] = append(bad[n.Telephony], v.Name+": "+got)
			}
		}
	}
	wrong := 0
	for _, n := range callsign.All() {
		if b := bad[n.Telephony]; len(b) > 0 {
			wrong += len(b)
			t.Logf("%-16s %s", n.Telephony, strings.Join(b, " | "))
		}
	}
	t.Logf("%d of %d are heard as another name", wrong, all)
}

func TestPocketSpell(t *testing.T) {
	for in, want := range map[string]string{
		voice.Pronounced("AAY12", "Allegiant one two, runway two"):       "allegiant one two, runway two",
		voice.Pronounced("EJA7", "Richmond Tower, Execjet seven, final"): "Richmond Tower, Execk Jet seven, final",
		"runway one six, Delta four":                                     "runway one six, Delta four",
		"U P S four three, wind calm":                                    "U P S four three, wind calm",
	} {
		if got := pocketSpell(in); !strings.EqualFold(got, want) {
			t.Errorf("%q is spelled %q", in, got)
		}
	}
}
