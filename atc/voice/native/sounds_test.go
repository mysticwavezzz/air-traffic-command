//go:build cgo

package native

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmp/vice/log"

	"github.com/mmp/vice/atc/voice"
)

// TestSounds writes one conversation as it is heard over the radio, over the
// telephone, with another transmission on top of it, and clear, for somebody
// to listen to: ATC_SOUNDS=DIR. The numbers in it have to be recognized
// through the radio and the telephone, or the effect is too strong.
func TestSounds(t *testing.T) {
	dir := os.Getenv("ATC_SOUNDS")
	if dir == "" {
		t.Skip("set ATC_SOUNDS to a directory")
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
	s := voice.NewSpeaker(syn)
	defer s.Close()
	const text = "Richmond Tower, Delta 1482, 8 mile final runway 16, information kilo"
	for _, x := range []struct {
		name string
		tone voice.Tone
		how  voice.Sound
		part string // what has to be heard
	}{
		{"clear", voice.Calm, voice.Sound{Clear: true}, "1482"}, {"radio", voice.Calm, voice.Sound{}, "1482"},
		{"radio-weak-effect", voice.Calm, voice.Sound{Effect: 0.2}, "1482"}, {"radio-strong-effect", voice.Calm, voice.Sound{Effect: 1}, "1482"},
		{"radio-busy-crew", voice.Busy, voice.Sound{}, "1482"}, {"telephone", voice.Calm, voice.Sound{Phone: true}, "1482"},
		{"radio-blocked", voice.Calm, voice.Sound{Blocked: true}, ""},
	} {
		a, err := s.StreamAs("DAL1482", text, x.tone, x.how)
		if err != nil {
			t.Fatal(err)
		}
		pcm, err := a.All()
		if err != nil {
			t.Fatal(err)
		}
		wav(t, filepath.Join(dir, "sound-"+x.name+".wav"), pcm)
		got, err := rec.Recognize(down(pcm))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%-20s %q", x.name, got)
		if !strings.Contains(strings.ReplaceAll(got, " ", ""), x.part) {
			t.Errorf("%s: %s cannot be heard", x.name, x.part)
		}
	}
}
