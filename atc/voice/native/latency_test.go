//go:build cgo

package native

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/log"

	"github.com/mmp/vice/atc/voice"
)

// TestLatency measures how long a controller waits, on a computer with nothing
// else to do: from letting go of the key to the words being recognized, and
// from there to the first sound of the pilot's answer and to the last of it.
// The answers are typical ones, spoken by the stations' own voices.
func TestLatency(t *testing.T) {
	if os.Getenv("ATC_VOICE") == "" {
		t.Skip("set ATC_VOICE=1 to run it; it needs VICE's speech models")
	}
	t.Chdir("../../..")
	rec, err := Recognizer()
	if err != nil {
		t.Fatal(err)
	}
	syn, err := Synthesizer(log.New(false, "error", t.TempDir()), voice.Rate, true)
	if err != nil {
		t.Fatal(err)
	}
	mic, speaker := voice.NewMic(rec), voice.NewSpeaker(syn)
	defer speaker.Close()
	lines := [][3]string{
		{"DAL1240", "Delta 1240, pushback approved", "push approved, Delta 1240"},
		{"AAL2210", "American 2210, contact tower 121.1", "tower 121.1, American 2210"},
		{"UPS4305", "UPS 4305, runway 16, cleared for takeoff", "runway 16, cleared for takeoff, UPS 4305"},
		{"JBU612", "Jetblue 612, turn left heading 270", "left heading 270, Jetblue 612"},
		{"SWA318", "Southwest 318, descend and maintain 4,000", "down to 4,000, Southwest 318"},
		{"SKW5120", "Skywest 5120, runway 16, taxi via A, U1, hold short of runway 20", "runway 16, taxi via A, U1, hold short of runway 20, Skywest 5120"},
		{"UAL877", "United 877, 5 miles from the marker, turn right heading 190, maintain 2,000 until established, cleared ILS runway 16 approach",
			"right heading 190, 2,000 until established, cleared ILS runway 16 approach, United 877"},
		{"FDX1402", "Fedex 1402, wind 180 at 8, runway 16, cleared to land", "runway 16, cleared to land, Fedex 1402"},
	}
	// The first use of each model loads it, and is not what is measured.
	if _, err := speaker.Speak("warm", "good morning"); err != nil {
		t.Fatal(err)
	}
	var text, first, whole, total []time.Duration
	for i, l := range lines {
		pcm, err := syn.Speak(voice.Speakable(l[1]), "am_michael", 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := mic.Press(); err != nil {
			t.Fatal(err)
		}
		mic.Feed(pcm)
		began := time.Now()
		h := <-mic.Release()
		if h.Err != nil {
			t.Fatal(h.Err)
		}
		heard := time.Since(began)
		if i == 0 {
			continue // warms up the recognizer
		}
		a, err := speaker.Stream(l[0], l[2])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Next(0); err != nil {
			t.Fatal(err)
		}
		sound := time.Since(began)
		if _, err := a.All(); err != nil {
			t.Fatal(err)
		}
		text, first, whole, total = append(text, heard), append(first, sound-heard), append(whole, time.Since(began)-heard), append(total, sound)
		t.Logf("%5.2fs text, %5.2fs first sound, %5.2fs release to sound: %s", heard.Seconds(), (sound - heard).Seconds(), sound.Seconds(), strings.TrimSpace(l[2]))
	}
	show := func(name string, ds []time.Duration) {
		slices.Sort(ds)
		t.Logf("%s: median %v, longest %v", name, ds[len(ds)/2].Round(10*time.Millisecond), ds[len(ds)-1].Round(10*time.Millisecond))
	}
	show("release to text", text)
	show("text to first sound", first)
	show("text to all of it", whole)
	show("release to first sound", total)
}
