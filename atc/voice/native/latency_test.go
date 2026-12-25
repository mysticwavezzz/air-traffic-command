//go:build cgo

package native

import (
	"fmt"
	"os"
	"runtime"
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

// TestLatencyMany is the long measurement: a hundred ordinary calls with the
// models warm, then long clearances, and the same with other work on the
// computer, each with new words so that nothing is ready beforehand. The
// first call of all, for which the models are loaded, is told apart.
func TestLatencyMany(t *testing.T) {
	if os.Getenv("ATC_VOICE") == "" {
		t.Skip("set ATC_VOICE=1 to run it; it needs VICE's speech models")
	}
	t.Chdir("../../..")
	began := time.Now()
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
	type took struct{ text, sound, all, audio time.Duration }
	call := func(who, said, answer string) took {
		pcm, err := syn.Speak(voice.Speakable(said), "am_michael", 0)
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
		r := took{text: time.Since(began)}
		a, err := speaker.Stream(who, answer)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Next(0); err != nil {
			t.Fatal(err)
		}
		r.sound = time.Since(began)
		out, err := a.All()
		if err != nil {
			t.Fatal(err)
		}
		r.all, r.audio = time.Since(began), time.Duration(len(out))*time.Second/voice.Rate
		return r
	}
	first := call("DAL1", "Delta 1, radio check", "loud and clear, Delta 1")
	t.Logf("cold: %.1f s from nothing loaded to the first sound, of which the call took %.2f s", time.Since(began).Seconds()-first.all.Seconds()+first.sound.Seconds(), first.sound.Seconds())

	airlines := []struct{ id, name string }{{"DAL", "Delta"}, {"AAL", "American"}, {"UAL", "United"}, {"SWA", "Southwest"}, {"JBU", "Jetblue"}, {"FDX", "Fedex"}, {"SKW", "Skywest"}, {"UPS", "UPS"}}
	ordinary := func(i int) (string, string, string) {
		a, n := airlines[i%len(airlines)], 211+37*i
		who, me := fmt.Sprintf("%s%d", a.id, n), fmt.Sprintf("%s %d", a.name, n)
		hdg, alt := 10*(1+i%36), 1000*(2+i%9)
		switch i % 5 {
		case 0:
			return who, fmt.Sprintf("%s, turn left heading %03d", me, hdg), fmt.Sprintf("left heading %03d, %s", hdg, me)
		case 1:
			return who, fmt.Sprintf("%s, descend and maintain %d", me, alt), fmt.Sprintf("down to %d, %s", alt, me)
		case 2:
			return who, me + ", runway 16, cleared for takeoff", "runway 16, cleared for takeoff, " + me
		case 3:
			return who, me + ", contact ground 121.9", "ground 121.9, " + me
		}
		return who, me + ", runway 20, cleared to land", "runway 20, cleared to land, " + me
	}
	long := func(i int) (string, string, string) {
		a, n := airlines[i%len(airlines)], 1203+41*i
		who, me := fmt.Sprintf("%s%d", a.id, n), fmt.Sprintf("%s %d", a.name, n)
		s := fmt.Sprintf("cleared to Atlanta airport, Richmond 1 departure, then as filed, maintain 5,000, departure frequency 126.4, squawk %d%d%d%d", 1+i%6, i%8, (i*3)%8, (i*5)%8)
		return who, me + ", " + s, s + ", " + me
	}
	run := func(name string, n int, of func(int) (string, string, string)) {
		var text, sound, all []time.Duration
		var made, heard time.Duration
		for i := range n {
			c := call(of(i))
			text, sound, all = append(text, c.text), append(sound, c.sound), append(all, c.all)
			made, heard = made+c.all-c.text, heard+c.audio
		}
		show := func(what string, ds []time.Duration) string {
			slices.Sort(ds)
			at := func(p float64) float64 { return ds[int(p*float64(len(ds)-1)+0.5)].Seconds() }
			return fmt.Sprintf("%s p50 %.2f p95 %.2f p99 %.2f", what, at(0.5), at(0.95), at(0.99))
		}
		t.Logf("%s, %d calls, seconds from letting go: %s; %s; %s; synthesis takes %.2f of the time it plays", name, n,
			show("recognized", text), show("first sound", sound), show("last sound", all), made.Seconds()/heard.Seconds())
	}
	run("ordinary", 100, ordinary)
	run("long clearances", 15, long)
	stop := make(chan bool)
	for range 2 { // about what the simulation at its highest speed and another program take
		go func() {
			x := 1.0
			for {
				select {
				case <-stop:
					return
				default:
					for range 100000 {
						x = x*1.0000001 + 1e-9
					}
				}
			}
		}()
	}
	run("with two cores busy", 15, func(i int) (string, string, string) { return ordinary(i + 100) })
	close(stop)
	if b, err := os.ReadFile("/proc/self/status"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "VmHWM") || strings.HasPrefix(l, "VmRSS") {
				t.Log(strings.Join(strings.Fields(l), " "))
			}
		}
	}
	t.Logf("%d processors, %s/%s; no graphics card is used", runtime.NumCPU(), runtime.GOOS, runtime.GOARCH)
}
