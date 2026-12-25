//go:build cgo

package native

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/log"
	"github.com/mmp/vice/speech/asr"
	"github.com/mmp/vice/util"

	"github.com/mmp/vice/atc/voice"
)

// TestEngines lets every recognizer that is installed hear the same calls.
func TestEngines(t *testing.T) {
	if os.Getenv("ATC_ENGINES") == "" {
		t.Skip("set ATC_ENGINES=1 to compare the recognizers")
	}
	t.Chdir("../../..")
	say, err := Synthesizer(log.New(false, "error", t.TempDir()), voice.Rate, true)
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{"Delta 1240, pushback approved", "UPS 4305, runway 16, cleared for takeoff", "Jetblue 612, turn left heading 270",
		"Southwest 318, descend and maintain 4,000", "Skywest 5120, runway 16, taxi via A, U1, hold short of runway 20",
		"United 877, 5 miles from the marker, turn right heading 190, maintain 2,000 until established, cleared ILS runway 16 approach",
		"Brickyard 4750, descend and maintain FL250", "Piedmont 1453, fly heading 225, descend and maintain 4,000, maintain 190 knots"}
	engines := map[string]func([]int16) (string, error){}
	if rec, err := Recognizer(); err == nil {
		engines["ggml"] = rec.Recognize
	}
	for name, k := range map[string]asr.Kind{"sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8": asr.Transducer, "sherpa-onnx-whisper-small.en": asr.Whisper, "sherpa-onnx-whisper-base.en": asr.Whisper} {
		for _, th := range []int{4} {
			m, err := asr.Load(util.GetResourcePath("models/"+name), k, th)
			if err != nil {
				t.Log(err)
				continue
			}
			engines[name] = func(a []int16) (string, error) {
				f := make([]float32, len(a))
				for i, v := range a {
					f[i] = float32(v) / 32768
				}
				s, p, err := m.Recognize(f)
				return fmt.Sprintf("%s (%.2f)", s, p), err
			}
		}
	}
	voices := []string{"am_michael", "af_sarah", "bm_george"}
	var clips [][]int16
	for i, l := range lines {
		pcm, err := say.Speak(voice.Speakable(l), voices[i%3], 0)
		if err != nil {
			t.Fatal(err)
		}
		clips = append(clips, pcm)
	}
	clips = append(clips, make([]int16, 32000))
	for name, rec := range engines {
		var took []time.Duration
		_, _ = rec(clips[0])
		for i, c := range clips {
			b := time.Now()
			s, err := rec(c)
			took = append(took, time.Since(b))
			l := "[silence]"
			if i < len(lines) {
				l = lines[i]
			}
			t.Logf("%-12.12s %4.0f ms of %4.1f s  %s\n      -> %s %v", name[max(0, len(name)-20):], took[i].Seconds()*1000, float64(len(c))/16000, l, s, err)
		}
		slices.Sort(took)
		t.Logf("%s median %v", name, took[len(took)/2])
	}
}
