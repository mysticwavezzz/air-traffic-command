package voice

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mmp/vice/atc/radio"
)

type fake struct {
	text  string
	wait  chan struct{}
	saw   []int16
	calls atomic.Int32
}

func (f *fake) Recognize(a []int16) (string, error) {
	f.calls.Add(1)
	f.saw = a
	if f.wait != nil {
		<-f.wait
	}
	return f.text, nil
}

func second() []int16 {
	a := make([]int16, Rate)
	for i := range a {
		a[i] = 7
	}
	return a
}

func TestPushToTalk(t *testing.T) {
	f := &fake{text: " delta one twenty three contact tower "}
	m := NewMic(f)
	m.Feed(second()) // not transmitting
	if err := m.Press(); err != nil || !m.Down() || m.Press() == nil {
		t.Fatal(err)
	}
	m.Feed(second())
	m.Feed(second())
	h := <-m.Release()
	if h.Text != "delta one twenty three contact tower" || h.Audio != 2*time.Second || h.Confidence < radio.MinConfidence || h.Err != nil {
		t.Errorf("%+v", h)
	}
	m.Wait()
	if len(f.saw) != 2*Rate || slices.ContainsFunc(f.saw, func(s int16) bool { return s != 0 }) {
		t.Error("audio from outside the transmission was used, or it was not wiped")
	}

	// A slip of the finger, and a change of mind.
	_ = m.Press()
	m.Feed(second()[:1000])
	if h := <-m.Release(); !h.Cancelled || f.calls.Load() != 1 {
		t.Errorf("%+v", h)
	}
	_ = m.Press()
	m.Feed(second())
	m.Cancel()
	if h := <-m.Release(); h.Err == nil {
		t.Error("a cancelled transmission was sent")
	}
}

func TestSlowRecognition(t *testing.T) {
	f := &fake{text: "x", wait: make(chan struct{})}
	m := NewMic(f)
	m.timeout = 50 * time.Millisecond
	_ = m.Press()
	m.Feed(second())
	first := m.Release()
	_ = m.Press()
	m.Feed(second())
	if h := <-m.Release(); h.Err == nil {
		t.Error("work piles up")
	}
	if h := <-first; h.Err == nil || h.Text != "" {
		t.Errorf("no timeout: %+v", h)
	}
	close(f.wait)
	m.Wait()

	f = &fake{text: "x", wait: make(chan struct{})}
	m = NewMic(f)
	_ = m.Press()
	m.Feed(second())
	got := m.Release()
	m.Cancel()
	if h := <-got; !h.Cancelled || h.Text != "" {
		t.Errorf("%+v", h)
	}
	close(f.wait)
}

func TestNothingInstalled(t *testing.T) {
	m := NewMic(nil)
	if m.Available() || !errors.Is(m.Press(), ErrNoModel) {
		t.Error("a microphone without a recognizer")
	}
	s := NewSpeaker(nil)
	s.Say(radio.Transmission{Text: "x"})
	if _, ok := <-s.Clips(); ok {
		t.Error("audio out of nowhere")
	}
	s.Close()
}

func TestPlausible(t *testing.T) {
	if plausible("delta one", 12*time.Second) >= radio.MinConfidence || plausible("a b c d e f g h i j k l", time.Second) >= radio.MinConfidence || plausible("", time.Second) != 0 {
		t.Error("an implausible text is trusted")
	}
}

func TestCut(t *testing.T) {
	talk := func(seconds, silence float64) []int16 {
		a := make([]int16, int((seconds+silence)*Rate))
		for i := range int(seconds * Rate) {
			a[i] = int16(8000 * math.Sin(float64(i)/20) * math.Abs(math.Sin(float64(i)/3000)))
		}
		return a
	}
	if cut(talk(2, 0.2)) || !cut(talk(2.12, 0)) {
		t.Error("whether somebody had finished was not heard")
	}
	if !number("Piedmont 1752 fly heading 125.") || !number("heading one four") || number("line up and wait") || number("") {
		t.Error("a number at the end was not seen")
	}
}

type syn struct {
	calls atomic.Int32
	gate  chan struct{}
}

func (s *syn) Speak(text, voice string, seed uint32) ([]int16, error) {
	s.calls.Add(1)
	if s.gate != nil {
		<-s.gate
	}
	return []int16{1, 2, 3}, nil
}

func TestSpeaker(t *testing.T) {
	y := &syn{}
	s := NewSpeaker(y)
	for range 3 {
		s.Say(radio.Transmission{From: "A1", Text: "ready"})
		if c := <-s.Clips(); c.Err != nil || len(c.Audio) != 3 {
			t.Errorf("%+v", c)
		}
	}
	if y.calls.Load() != 1 {
		t.Errorf("the same words were synthesized %d times", y.calls.Load())
	}
	s.Close()

	y = &syn{gate: make(chan struct{})}
	s = NewSpeaker(y)
	began := time.Now()
	for i := range 100 {
		s.Say(radio.Transmission{ID: i, From: "A1", Text: string(rune('a' + i%26))})
	}
	if time.Since(began) > time.Second {
		t.Error("speaking holds up the simulation")
	}
	close(y.gate)
	go s.Close()
	last := -1
	for c := range s.Clips() {
		if c.Transmission.ID < last {
			t.Error("out of order")
		}
		last = c.Transmission.ID
	}
	if last != 99 || s.Dropped < 80 {
		t.Errorf("last %d, dropped %d", last, s.Dropped)
	}
}

func TestFollow(t *testing.T) {
	s := NewSpeaker(&syn{})
	pilot := &radio.Transmission{From: "A1", Speaker: radio.PilotReadback, Text: "roger", Start: time.Unix(1, 0)}
	chs := map[string]*radio.Channel{"T": {Current: pilot}, "G": {Current: &radio.Transmission{Speaker: radio.Controller, Text: "x", Start: time.Unix(1, 0)}}}
	for range 3 {
		s.Follow(chs, []string{"T", "G", "D"})
	}
	go s.Close()
	n := 0
	for c := range s.Clips() {
		if n++; c.Transmission.Text != "roger" {
			t.Errorf("heard %+v", c.Transmission)
		}
	}
	if n != 1 {
		t.Errorf("heard %d times", n)
	}
}

func TestSpeakable(t *testing.T) {
	for in, want := range map[string]string{
		"Sim 229, cleared to zebra airport, maintain 5000, departure frequency 126.75, squawk 4600": "Sim two two niner, cleared to zebra airport, maintain five thousand, departure frequency one two six point seven five, squawk four six zero zero",
		"runway 16, taxi via A, M10, hold short of runway 2":                                        "runway one six, taxi via alfa, mike one zero, hold short of runway two",
		"KALLI7 departure, squawk 4600":                                                             "kalli seven departure, squawk four six zero zero",
		"LUCYL6 departure":                                                                          "lima uniform charlie yankee lima six departure",
		"IFR clearance, leaving FL194":                                                              "I F R clearance, leaving flight level one niner four",
		"GRACO":                                                                                     "golf romeo alfa charlie oscar",
		"climb to 12500":                                                                            "climb to one two thousand five hundred",
		"Sim 1, a B738 on a 5 mile final":                                                           "Sim one, a bravo seven three eight on a five mile final",
		"cleared straight in I L S runway 2 approach":                                               "cleared straight in I L S runway two approach",
		"cleared I L S, L D eigh, taxi via I, L, S":                                                 "cleared I L S, L D eigh, taxi via india, lima, sierra",
		"climb and maintain 11,000":                                                                 "climb and maintain one one thousand",
		"leaving 9,200 for 17,300":                                                                  "leaving niner thousand two hundred for one seven thousand three hundred",
		"altimeter 30.13":                                                                           "altimeter three zero one three",
		"runway 34L, wind 340 at 12":                                                                "runway three four left, wind three four zero at one two",
	} {
		if got := Speakable(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// broken is a model that fails, first in one way and then in another.
type broken struct{ fails int }

func (b *broken) Speak(text, voice string, seed uint32) ([]int16, error) {
	switch b.fails++; b.fails {
	case 1:
		return nil, errors.New("the model is gone")
	case 2:
		panic("index out of range")
	}
	return []int16{1}, nil
}

// TestVoicesFail: voices that fail say so, take nothing else down, and are
// tried again.
func TestVoicesFail(t *testing.T) {
	s := NewSpeaker(&broken{})
	defer s.Close()
	for i, want := range []bool{false, false, true} {
		pcm, err := s.Speak("DAL1", "good morning")
		if (err == nil) != want || want != (len(pcm) > 0) {
			t.Errorf("try %d: %d samples, %v", i+1, len(pcm), err)
		}
		time.Sleep(20 * time.Millisecond) // it is forgotten after it is reported
	}
}

type styled struct {
	syn
	mu sync.Mutex
	as []Style
}

func (s *styled) Stream(parts []string, st Style, emit func([]int16) error) error {
	s.mu.Lock()
	s.as = append(s.as, st)
	s.mu.Unlock()
	return emit([]int16{1})
}

// TestTones checks that somebody in a hurry sounds different but is the same
// person, and that a telephone does not sound like a radio.
func TestTones(t *testing.T) {
	x := &styled{}
	s := NewSpeaker(x)
	defer s.Close()
	for _, c := range []struct {
		tone  Tone
		plain bool
	}{{Calm, false}, {Busy, false}, {Urgent, false}, {Calm, true}, {Calm, false}} {
		a, err := s.StreamAs("JIA1", "ready for taxi", c.tone, Sound{Clear: c.plain})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.All(); err != nil {
			t.Fatal(err)
		}
	}
	if len(x.as) != 4 {
		t.Fatalf("made %d times, and not once for each tone and once for the telephone", len(x.as))
	}
	calm, busy, urgent, phone := x.as[0], x.as[1], x.as[2], x.as[3]
	if busy.Speed <= calm.Speed || urgent.Speed <= busy.Speed || urgent.Pitch <= calm.Pitch || !phone.Plain || calm.Plain {
		t.Errorf("%+v", x.as)
	}
	for _, st := range x.as {
		if st.Voice != calm.Voice || st.Seed != calm.Seed {
			t.Errorf("another voice: %+v and %+v", calm, st)
		}
	}
}

// slow makes a second of sound at a time until it is told that nobody
// listens.
type slow struct{ made chan int }

func (s slow) Speak(string, string, uint32) ([]int16, error) { return nil, nil }
func (s slow) Stream(_ []string, _ Style, emit func([]int16) error) error {
	for i := range 1000 {
		if err := emit(make([]int16, 10)); err != nil {
			s.made <- i
			return err
		}
		time.Sleep(time.Millisecond)
	}
	s.made <- 1000
	return nil
}

// TestUnheard: a voice stops being made when the last listener has gone, and
// is made anew for the next one.
func TestUnheard(t *testing.T) {
	syn := slow{make(chan int, 2)}
	s := NewSpeaker(syn)
	defer s.Close()
	a, err := s.StreamAs("AAL1", "hello", Calm, Sound{})
	if err != nil {
		t.Fatal(err)
	}
	one, leave := context.WithCancel(t.Context())
	two, last := context.WithCancel(t.Context())
	a.Join(one)
	a.Join(two)
	leave()
	time.Sleep(20 * time.Millisecond)
	if pcm, err := a.Next(0); err != nil || len(pcm) == 0 {
		t.Fatal("it stopped for one who still listens", err)
	}
	last()
	if n := <-syn.made; n >= 1000 {
		t.Error("it was made to the end for nobody")
	}
	b, _ := s.StreamAs("AAL1", "hello", Calm, Sound{})
	b.Join(t.Context())
	if pcm, err := b.Next(0); err != nil || len(pcm) == 0 {
		t.Error("the next listener hears nothing:", err)
	}
}

// TestStationsDiffer checks that stations nobody has told the speaker about do
// not all sound like one person, and that each keeps its voice.
func TestStationsDiffer(t *testing.T) {
	x := &styled{}
	s := NewSpeaker(x)
	defer s.Close()
	who := []string{"DAL265", "JBU4337", "UAL3019", "SWA2891", "AAL4158", "RPA4073", "UPS3116", "PCT_RIC"}
	for range 2 {
		for _, w := range who {
			a, err := s.StreamAs(w, "good morning", Calm, Sound{})
			if err == nil {
				_, err = a.All()
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	seeds := map[uint32]bool{}
	for _, st := range x.as {
		seeds[st.Seed] = true
	}
	if len(seeds) != len(who) {
		t.Errorf("%d stations have %d voices", len(who), len(seeds))
	}
}
