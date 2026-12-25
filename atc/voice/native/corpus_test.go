//go:build cgo

package native

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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

// rss is the memory of this process, models included, in megabytes.
func rss() int {
	b, _ := os.ReadFile("/proc/self/status")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "VmRSS:" {
			n, _ := strconv.Atoi(f[1])
			return n / 1024
		}
	}
	return 0
}

func percentile(ds []time.Duration, p float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(ds))
	return s[min(len(s)-1, int(math.Ceil(p*float64(len(s))))-1)].Round(10 * time.Millisecond)
}

// lines makes up routine calls to the aircraft that are on the frequency.
func lines(s *engine.Session, r *rand.Rand) []string {
	var out []string
	of := func(ss ...string) string { return ss[r.IntN(len(ss))] }
	tw := []string{"A", "U", "U1", "C", "E", "V"}
	for _, f := range s.Flights() {
		n := f.Said()
		rw := f.Runway
		if rw == "" {
			rw = of("2", "16", "20", "34")
		}
		if f.Phase == engine.Final {
			out = append(out, fmt.Sprintf("%s, wind %d0 at %d, runway %s, cleared to land", n, 10+r.IntN(26), 4+r.IntN(12), rw), n+", go around")
			continue
		}
		if s.Surf.Get(f.Callsign) == nil {
			continue
		}
		out = append(out, of(n+", pushback approved", n+", hold position", n+", continue taxi", n+", readback correct, contact ground 121.9"),
			fmt.Sprintf("%s, runway %s, taxi via %s, %s, hold short of runway %s", n, rw, of(tw...), of(tw...), of("2", "20", "16", "34")),
			fmt.Sprintf("%s, runway %s, cleared for takeoff", n, rw),
			fmt.Sprintf("%s, runway %s, line up and wait", n, rw),
			of(n+", contact tower 121.1", n+", contact departure 126.4", n+", contact ground 121.9"),
			fmt.Sprintf("%s, cross runway %s", n, of("2", "20", "16", "34")))
	}
	for _, t := range s.Air.Targets() {
		if !t.Ours || !t.Airborne {
			continue
		}
		n := engine.CallName(t.Callsign, t.Telephony)
		h := fmt.Sprintf("%03d", 10*(1+r.IntN(36)))
		out = append(out, fmt.Sprintf("%s, turn %s heading %s", n, of("left", "right"), h),
			fmt.Sprintf("%s, fly heading %s", n, h),
			fmt.Sprintf("%s, descend and maintain %d,000", n, 3+r.IntN(5)),
			fmt.Sprintf("%s, climb and maintain %d,000", n, 10+r.IntN(5)),
			fmt.Sprintf("%s, maintain %d knots", n, 170+10*r.IntN(8)))
	}
	return out
}

// TestCorpus has voices say far more instructions than TestSpokenShift, first
// plainly and then under difficulties, and checks that not one of them is
// taken for something else. What is not understood has to be asked about.
func TestCorpus(t *testing.T) {
	if os.Getenv("ATC_VOICE") == "" {
		t.Skip("set ATC_VOICE=1 to run it; it needs the speech models")
	}
	t.Chdir("../../..")
	before := rss()
	rec, err := Recognizer()
	if err != nil {
		t.Fatal(err)
	}
	listens := rss()
	say, err := Synthesizer(log.New(false, "error", t.TempDir()), voice.Rate, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("recognizer %s", rec.(recognizer).Name())
	env, err := game.NewEnv(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "saves.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	g, err := game.Create(env, st, game.Options{ID: "v", Name: "Voice", Player: "Pat", Mode: policy.Virtual, Seed: 11, Start: time.Date(2025, 10, 6, 13, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	s, err := g.Begin(game.ShiftOptions{Kind: game.Practice, Positions: []string{"RIC_DEL", "RIC_GND", "RIC_TWR", "PCT_RIC"}, Rate: 30, Length: 2 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	// The crews are asked for nothing, so a shift that others work gives a
	// frequency with all kinds of traffic on it.
	r := rand.New(rand.NewPCG(7, 1))
	who := s.Player
	mic := voice.NewMic(rec)
	mic.Understood = func(text string, sure float64) bool { return s.Interpret(who, text, sure).Status != radio.Clarify }
	voices := []string{"am_michael", "af_sarah", "bm_george", "af_nova", "am_puck", "bf_emma", "am_adam", "af_kore"}
	type tally struct {
		right, asked, wrong int
		took                []time.Duration
	}
	counts := map[string]*tally{}
	// An aircraft that has left the ground takes no ground instructions.
	sensible := func(l string) bool {
		r := s.Interpret(who, l, 0)
		air := strings.Contains(l, "heading") || strings.Contains(l, "knots") || strings.Contains(l, ",000")
		return r.Status == radio.OK && (r.Orders[0].Kind == order.Radar) == air
	}
	pool := func() []string {
		for range 1200 {
			if in := s.Advise(who); in != nil {
				_, _ = s.Act(*in)
			}
			s.Step()
		}
		ls := lines(s.Session, r)
		r.Shuffle(len(ls), func(i, j int) { ls[i], ls[j] = ls[j], ls[i] })
		return ls
	}
	hear := func(kind, line string, voiceName string, spoil func([]int16) []int16, cut bool) {
		c := counts[kind]
		if c == nil {
			c = &tally{}
			counts[kind] = c
		}
		pcm, err := say.Speak(voice.Speakable(line), voiceName, 0)
		if err != nil {
			t.Fatal(err)
		}
		if spoil != nil {
			pcm = spoil(pcm)
		}
		if err := mic.Press(); err != nil {
			t.Fatal(err)
		}
		mic.Feed(pcm)
		h := <-mic.Release()
		mic.Wait()
		if h.Err != nil {
			t.Fatal(h.Err)
		}
		c.took = append(c.took, h.Took)
		want, got := s.Interpret(who, line, 0), s.Interpret(who, h.Text, max(h.Confidence, 0.01))
		// A call that was cut off may be taken for what was said of it, but
		// never with a number that nobody said.
		partly := cut && got.Callsign == want.Callsign && len(got.Orders) <= len(want.Orders) && !contrary(want, got)
		switch {
		case got.Status != radio.OK:
			c.asked++
			t.Logf("%s: say again: %q was heard as %q (%.2f; before %q): %s", kind, line, h.Text, h.Confidence, h.Second, got.Reason)
		case got.Callsign == want.Callsign && same(want, got) || partly:
			c.right++
		default:
			c.wrong++
			t.Errorf("%s: WRONG: %q was heard as %q: %+v", kind, line, h.Text, got)
		}
	}
	noisy := func(level float64) func([]int16) []int16 {
		return func(a []int16) []int16 {
			for i := range a {
				a[i] = int16(max(-32768, min(32767, float64(a[i])+r.NormFloat64()*level*32767)))
			}
			return a
		}
	}
	routine, hard := 120, 40
	for n := 0; n < routine; {
		for _, l := range pool() {
			if n >= routine || n%25 == 24 {
				n++
				break
			}
			if sensible(l) {
				hear("routine", l, voices[n%len(voices)], nil, false)
				n++
			}
		}
	}
	n := -1
	for _, l := range slices.Concat(pool(), pool()) {
		if !sensible(l) {
			continue
		}
		if n++; n >= hard {
			break
		}
		v := voices[n%len(voices)]
		switch n % 4 {
		case 0:
			hear("noise", l, v, noisy(0.03), false)
		case 1:
			hear("quiet", l, v, func(a []int16) []int16 {
				for i := range a {
					a[i] /= 12
				}
				return a
			}, false)
		case 2:
			hear("cut off", l, v, func(a []int16) []int16 { return a[:len(a)*3/4] }, true)
		case 3:
			hear("hum", l, v, func(a []int16) []int16 {
				for i := range a {
					a[i] = int16(max(-32768, min(32767, float64(a[i])+1500*math.Sin(2*math.Pi*60*float64(i)/voice.Rate))))
				}
				return a
			}, false)
		}
	}
	// What is no instruction at all.
	for i, l := range []string{"[silence]", "[noise]", "good morning everybody", "what time is lunch today"} {
		pcm := make([]int16, 2*voice.Rate)
		if i == 1 {
			noisy(0.05)(pcm)
		} else if i > 1 {
			if pcm, err = say.Speak(l, voices[i], 0); err != nil {
				t.Fatal(err)
			}
		}
		_ = mic.Press()
		mic.Feed(pcm)
		h := <-mic.Release()
		mic.Wait()
		if got := s.Interpret(who, h.Text, max(h.Confidence, 0.01)); got.Status == radio.OK {
			t.Errorf("%s was heard as %q and taken for %+v", l, h.Text, got)
		}
	}
	for _, k := range []string{"routine", "noise", "quiet", "cut off", "hum"} {
		c := counts[k]
		t.Logf("%-8s %3d right, %2d asked again, %d wrong; release to text p50 %v, p95 %v, p99 %v", k, c.right, c.asked, c.wrong,
			percentile(c.took, .5), percentile(c.took, .95), percentile(c.took, .99))
	}
	t.Logf("memory: %d MB before, %d MB more to listen, %d MB in all", before, listens-before, rss())
	if c := counts["routine"]; c.asked*10 > c.right {
		t.Errorf("%d of %d routine calls had to be repeated", c.asked, c.right+c.asked)
	}
}

// contrary reports whether something was understood that was not said.
func contrary(want, got radio.Result) bool {
	for i, o := range got.Orders {
		w := want.Orders[i]
		if o.Kind != w.Kind || o.Runway != "" && o.Runway != w.Runway || o.Altitude != 0 && o.Altitude != w.Altitude ||
			o.Kind == "radar" && o.Text != w.Text || o.Frequency != "" && o.Frequency != w.Frequency {
			return true
		}
	}
	return false
}
