//go:build cgo

package native

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mmp/vice/log"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/atc/voice"
)

// TestSpokenShift has a synthetic controller speak instructions into the
// push-to-talk microphone. They go through the real recognizer and are
// carried out by a session, whose pilots answer in synthetic voices. It takes
// a minute and needs the models, so it only runs with ATC_VOICE set.
func TestSpokenShift(t *testing.T) {
	if os.Getenv("ATC_VOICE") == "" {
		t.Skip("set ATC_VOICE=1 to run it; it needs VICE's speech models")
	}
	t.Chdir("../../..") // where the resources are
	rec, err := Recognizer()
	if err != nil {
		t.Fatal(err)
	}
	say, err := Synthesizer(log.New(false, "error", t.TempDir()), voice.Rate, true)
	if err != nil {
		t.Fatal(err)
	}
	env, err := game.NewEnv(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "saves.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	g, err := game.Create(env, st, game.Options{ID: "v", Name: "Voice", Player: "Pat", Mode: policy.Virtual, Seed: 5, Start: time.Date(2025, 10, 6, 13, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	s, err := g.Begin(game.ShiftOptions{Kind: game.Practice, Positions: []string{"RIC_TWR"}, TopDown: true, Rate: 30, Length: 2 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	who := s.Player
	mic := voice.NewMic(rec)
	speaker := voice.NewSpeaker(&synthesizer{}) // the pilots, with the sound of a radio
	var pilots []string
	var took, speaking []time.Duration
	said, right, wrong, asked := 0, 0, 0, 0
	next := time.Time{}
	voices := []string{"am_michael", "af_sarah", "bm_george", "af_nova"}
	const want = 30
	for range 7200 {
		if said >= want {
			break
		}
		if !s.Now().Before(next) {
			if in := s.Advise(who); in != nil {
				next = s.Now().Add(4 * time.Second)
				if in.Kind == engine.DoSay {
					said++
					began := time.Now()
					pcm, err := say.Speak(voice.Speakable(in.Text), voices[said%len(voices)], 0)
					if err != nil {
						t.Fatal(err)
					}
					speaking = append(speaking, time.Since(began))
					if err := mic.Press(); err != nil {
						t.Fatal(err)
					}
					mic.Feed(pcm)
					h := <-mic.Release()
					if h.Err != nil {
						t.Fatal(h.Err)
					}
					took = append(took, h.Took)
					typed := s.Interpret(who, in.Text, 0)
					heard := s.Interpret(who, h.Text, h.Confidence)
					switch {
					case heard.Status != radio.OK:
						asked++
						t.Logf("say again: %q was heard as %q: %s", in.Text, h.Text, heard.Reason)
					case heard.Callsign != typed.Callsign || !same(typed, heard):
						wrong++
						t.Logf("wrong: %q was heard as %q", in.Text, h.Text)
					default:
						right++
						in.Text, in.Heard = h.Text, h.Confidence
					}
				}
				if _, err := s.Act(*in); err != nil {
					t.Logf("%+v: %v", in, err)
				}
			}
		}
		s.Step()
		if len(pilots) < 3 {
			speaker.Follow(s.Channels, []string{"RIC_GND"})
		}
		select {
		case c := <-speaker.Clips():
			pilots = append(pilots, c.Transmission.Text)
			if c.Err != nil || len(c.Audio) < voice.Rate/4 {
				t.Errorf("%q: %d samples, %v", c.Transmission.Text, len(c.Audio), c.Err)
			}
		default:
		}
	}
	speaker.Close()
	slices.Sort(took)
	slices.Sort(speaking)
	p := func(ds []time.Duration, q float64) time.Duration {
		return ds[int(q*float64(len(ds)-1))].Round(time.Millisecond)
	}
	t.Logf("%d instructions spoken: %d understood as meant, %d to be repeated, %d misunderstood", said, right, asked, wrong)
	t.Logf("from release to text: median %v, 95%% %v; synthesis: median %v, 95%% %v", p(took, .5), p(took, .95), p(speaking, .5), p(speaking, .95))
	t.Logf("heard from pilots: %q", pilots)
	if len(pilots) == 0 {
		t.Error("no pilot was heard")
	}
	if right*10 < said*7 {
		t.Error("too little is understood")
	}
	if wrong*20 > said {
		t.Error("too much is misunderstood without a question")
	}
	if s.Metrics().Departures+s.Metrics().Arrivals == 0 {
		t.Error("no traffic")
	}
}

// same compares what two readings of an instruction ask for, leaving out the
// parts that change nothing, such as wind.
func same(a, b radio.Result) bool {
	if len(a.Orders) != len(b.Orders) {
		return false
	}
	for i := range a.Orders {
		x, y := a.Orders[i], b.Orders[i]
		if x.Kind != y.Kind || x.Runway != y.Runway || !slices.Equal(x.Via, y.Via) || !slices.Equal(x.HoldShort, y.HoldShort) || x.Squawk != y.Squawk ||
			x.Altitude != y.Altitude || x.At != y.At || x.Position != y.Position || x.Kind == order.Radar && x.Text != y.Text ||
			x.Frequency != "" && y.Frequency != "" && x.Frequency != y.Frequency {
			return false
		}
	}
	return true
}
