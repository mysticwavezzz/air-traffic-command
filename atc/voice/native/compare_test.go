//go:build cgo

package native

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/log"

	"github.com/mmp/vice/atc/voice"
)

// TestCompare has another synthesizer say what the installed one says, and
// compares how long both take to the first sound and to the last, and how
// well the recognizer understands them. ATC_COMPARE is the address of a
// pocket-tts server, which speaks with its default voice, and ATC_SAMPLES, if
// set, where the recordings go.
func TestCompare(t *testing.T) {
	at := os.Getenv("ATC_COMPARE")
	if at == "" {
		t.Skip("ATC_COMPARE is not set")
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
	lines := []string{
		"push approved, tail south, Delta 1240", "tower 121.1, American 2210", "runway 16, cleared for takeoff, UPS 4305", "left heading 270, Jetblue 612",
		"down to 4,000, Southwest 318", "runway 16, taxi via A, U1, hold short of runway 20, Skywest 5120",
		"right heading 190, 2,000 until established, cleared ILS runway 16 approach, United 877", "runway 16, cleared to land, Fedex 1402",
		"Richmond Clearance, Piedmont 1289, at terminal stand 2, IFR clearance with information charlie", "squawk 4621, Brickyard 901"}
	ours := []string{"am_michael", "af_sarah", "bm_george", "af_nova", "am_eric"}
	type sum struct {
		first, whole []time.Duration
		long         float64
		wrong, words int
	}
	var a, b sum
	add := func(s *sum, name string, i int, text string, pcm []int16, first, whole time.Duration) {
		got, err := rec.Recognize(down(pcm))
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Fields(plainWords(voice.Speakable(text)))
		s.wrong += distance(want, strings.Fields(plainWords(voice.Speakable(got))))
		s.words += len(want)
		s.first, s.whole, s.long = append(s.first, first), append(s.whole, whole), s.long+float64(len(pcm))/OutputRate
		t.Logf("%-8s %-60.60s | %s", name, text, got)
		if d := os.Getenv("ATC_SAMPLES"); d != "" {
			wav(t, filepath.Join(d, name+"-"+string(rune('0'+i))+".wav"), pcm)
		}
	}
	for i, text := range lines {
		say := voice.Speakable(text)
		st := voice.StyleFor("X")
		st.Voice, st.Plain, st.Speed = ours[i%len(ours)], true, 1
		var pcm []int16
		var first time.Duration
		began := time.Now()
		if err := syn.(voice.Streamer).Stream([]string{say}, st, func(p []int16) error {
			if first == 0 {
				first = time.Since(began)
			}
			pcm = append(pcm, p...)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if i > 0 { // the first loads things
			add(&a, "kokoro", i, text, pcm, first, time.Since(began))
		}

		began = time.Now()
		r, err := http.PostForm(at+"/tts", url.Values{"text": {say}})
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != http.StatusOK {
			m, _ := io.ReadAll(r.Body)
			t.Fatal(r.Status, string(m))
		}
		head := make([]byte, 44+960)
		if _, err := io.ReadFull(r.Body, head); err != nil {
			t.Fatal(err)
		}
		first = time.Since(began)
		rest, _ := io.ReadAll(r.Body)
		r.Body.Close()
		raw := append(head[44:], rest...)
		pcm = pcm[:0:0]
		for k := 0; k+1 < len(raw); k += 2 {
			pcm = append(pcm, int16(uint16(raw[k])|uint16(raw[k+1])<<8))
		}
		if i > 0 {
			add(&b, "pocket", i, text, pcm, first, time.Since(began))
		}
	}
	for _, x := range []struct {
		name string
		s    sum
	}{{"kokoro", a}, {"pocket", b}} {
		var all time.Duration
		for _, d := range x.s.whole {
			all += d
		}
		t.Logf("%s: first sound p50 %v, p95 %v; whole p50 %v; %.2f s of work for a second of speech; %d of %d words wrong", x.name,
			percentile(x.s.first, .5), percentile(x.s.first, .95), percentile(x.s.whole, .5), all.Seconds()/x.s.long, x.s.wrong, x.s.words)
	}
}
