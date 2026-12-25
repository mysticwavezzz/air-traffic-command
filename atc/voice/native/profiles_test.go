//go:build cgo

package native

import (
	"encoding/binary"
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

// said are transmissions that the voices are heard back with.
var said = []string{
	"Richmond Ground, Endeavor three eight two, ready to taxi with information bravo.",
	"Cleared to land runway three four, Citrus one four seven.",
	"Taxi via alpha, hold short of runway two, Brickyard nine zero one.",
	"Climb and maintain one zero thousand, heading two seven zero, Delta five one eight.",
}

// TestProfiles has every voice say the same things, clear and by radio, and
// the recognizer write them down. It takes minutes and runs only if
// ATC_PROFILES is set, to a folder for the samples or to 1. ATC_PART is n/m to
// do one part of them.
func TestProfiles(t *testing.T) {
	dir := os.Getenv("ATC_PROFILES")
	if dir == "" {
		t.Skip("ATC_PROFILES is not set")
	}
	t.Chdir("../../..")
	rec, err := Recognizer()
	if err != nil {
		t.Skip(err)
	}
	syn, err := Synthesizer(log.New(false, "error", t.TempDir()), OutputRate, false)
	if err != nil {
		t.Skip(err)
	}
	part, of := 0, 1
	if p := os.Getenv("ATC_PART"); p != "" {
		fmt.Sscanf(p, "%d/%d", &part, &of)
	}
	for i, v := range voice.Profiles() {
		if i%of != part || os.Getenv("ATC_BLENDS") != "" && !slices.ContainsFunc(callsign.Blends, func(b callsign.Blend) bool { return b.Name == v }) {
			continue
		}
		missed, words, took, long := 0, 0, time.Duration(0), 0.0
		for j, text := range said {
			var pcm []int16
			began := time.Now()
			st := voice.StyleFor("SIM" + v)
			st.Voice, st.Plain = v, j%2 == 0
			if err := syn.(voice.Streamer).Stream([]string{text}, st, func(p []int16) error { pcm = append(pcm, p...); return nil }); err != nil {
				t.Fatal(v, err)
			}
			took += time.Since(began)
			long += float64(len(pcm)) / OutputRate
			if dir != "1" && j == 0 {
				wav(t, filepath.Join(dir, v+".wav"), pcm)
			}
			got, err := rec.Recognize(down(pcm))
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Fields(plainWords(text))
			missed += distance(want, strings.Fields(plainWords(got)))
			words += len(want)
		}
		t.Logf("%-12s %2d of %d words wrong, %.2f times real time", v, missed, words, took.Seconds()/long)
		if missed*4 > words {
			t.Errorf("%s is hard to understand", v)
		}
	}
}

var number = strings.NewReplacer("0", " zero ", "1", " one ", "2", " two ", "3", " three ", "4", " four ", "5", " five ", "6", " six ", "7", " seven ", "8", " eight ", "9", " nine ")

func plainWords(s string) string {
	s = strings.ToLower(strings.NewReplacer("10,000", "one zero thousand", "10000", "one zero thousand").Replace(s))
	return strings.Join(strings.FieldsFunc(number.Replace(s), func(r rune) bool { return r < 'a' || r > 'z' }), " ")
}

func distance(a, b []string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		last := row[0]
		row[0] = i + 1
		for j := range b {
			c := last
			if a[i] != b[j] {
				c++
			}
			last, row[j+1] = row[j+1], min(c, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}

// down is audio at the recognizer's rate.
func down(pcm []int16) []int16 {
	out := make([]int16, len(pcm)*voice.Rate/OutputRate)
	for i := range out {
		x := float64(i) * OutputRate / voice.Rate
		k := int(x)
		f := x - float64(k)
		out[i] = int16(math.Round(float64(pcm[k])*(1-f) + float64(pcm[min(k+1, len(pcm)-1)])*f))
	}
	return out
}

func wav(t *testing.T, path string, pcm []int16) {
	b := make([]byte, 44+2*len(pcm))
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	for at, v := range map[int]uint32{16: 16, 24: OutputRate, 28: 2 * OutputRate, 40: uint32(2 * len(pcm))} {
		binary.LittleEndian.PutUint32(b[at:], v)
	}
	for at, v := range map[int]uint16{20: 1, 22: 1, 32: 2, 34: 16} {
		binary.LittleEndian.PutUint16(b[at:], v)
	}
	copy(b[36:], "data")
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(v))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
