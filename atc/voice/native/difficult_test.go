//go:build cgo

package native

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/log"

	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/voice"
)

// read is what the engine does with a transmission on the surface.
func read(text string, c radio.Context) radio.Result {
	if r, all := radio.Everybody(text, c); all {
		return r
	}
	return radio.Parse(text, c)
}

// TestDifficultSpoken has voices say the difficult calls of the radio package,
// some with noise, and compares what comes of them with what comes of the same
// words written down. Whatever is not understood has to be asked about.
func TestDifficultSpoken(t *testing.T) { spokenFile(t, "difficult.txt", "") }

// TestPhrasesSpoken does the same with everything that is said at a tower.
// ATC_PART=1/3 takes every third of them, beginning with the first.
func TestPhrasesSpoken(t *testing.T) { spokenFile(t, "phrases.txt", "Delta twelve forty, ") }

func spokenFile(t *testing.T, file, to string) {
	if os.Getenv("ATC_VOICE") == "" {
		t.Skip("set ATC_VOICE=1 to run it; it needs the speech models")
	}
	t.Chdir("../../..")
	b, err := os.ReadFile("atc/radio/testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := Recognizer()
	if err != nil {
		t.Fatal(err)
	}
	say, err := Kokoro(log.New(false, "error", t.TempDir()), voice.Rate, true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := radio.Context{Stations: []radio.Station{{Callsign: "DAL1240", Telephony: "Delta"}, {Callsign: "EDV382", Telephony: "Endeavor"}, {Callsign: "EDV383", Telephony: "Endeavor"}, {Callsign: "SKW5120", Telephony: "Skywest"}},
		Runways: []string{"2", "20", "16", "34"}, Taxiways: []string{"A", "C", "E", "U", "U1", "V"}}
	mic := voice.NewMic(rec)
	mic.Understood = func(text string, sure float64) bool {
		c := ctx
		c.Heard = sure
		return read(text, c).Status == radio.OK
	}
	part, of := 1, 1
	_, _ = fmt.Sscanf(os.Getenv("ATC_PART"), "%d/%d", &part, &of)
	line := 0
	voices, r := []string{"am_michael", "af_sarah", "bm_george", "af_nova", "am_adam"}, rand.New(rand.NewPCG(3, 9))
	right, asked, wrong, both := 0, 0, 0, 0
	var took []time.Duration
	n := 0
	for l := range strings.Lines(string(b)) {
		if strings.Contains(l, "# As a recognizer has written it") {
			break // not as anybody says it
		}
		text, _, ok := strings.Cut(strings.TrimSpace(l), " | ")
		if !ok || l[0] == '#' {
			continue
		}
		if line++; line%of != part%of {
			continue
		}
		if _, all := radio.Everybody(text, ctx); !all {
			text = to + text
		}
		pcm, err := say.Speak(text, voices[n%len(voices)], 0)
		if err != nil {
			t.Fatal(err)
		}
		if n++; n%2 == 0 {
			for i := range pcm {
				pcm[i] = int16(max(-32768, min(32767, float64(pcm[i])+r.NormFloat64()*0.02*32767)))
			}
		}
		_ = mic.Press()
		mic.Feed(pcm)
		h := <-mic.Release()
		mic.Wait()
		took = append(took, h.Took)
		c := ctx
		c.Heard = 0.95
		want := read(text, c)
		c.Heard = max(h.Confidence, 0.01)
		got := read(h.Text, c)
		switch {
		case got.Status != radio.OK && want.Status != radio.OK:
			both++
		case got.Status != radio.OK, got.Callsign == "" && len(got.Orders) == 0: // or it was to all, and nobody makes anything of it
			asked++
			t.Logf("say again: %q was heard as %q: %s", text, h.Text, got.Reason)
		case want.Status == radio.OK && got.Callsign == want.Callsign && same(want, got):
			right++
		case len(got.Orders) == 1 && got.Orders[0].Kind == order.SayAgain && len(want.Orders) == 1 && want.Orders[0].Kind == order.ReadBack:
			asked++ // it says everything again, not only that item
		default:
			wrong++
			t.Errorf("WRONG: %q was heard as %q: %+v", text, h.Text, got)
		}
	}
	t.Logf("%d calls: %d right, %d rightly asked about, %d asked again, %d wrong; release to text p50 %v, p95 %v", n, right, both, asked, wrong, percentile(took, .5), percentile(took, .95))
}
