package replay

import (
	"errors"
	"testing"
	"time"

	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
)

func config() (engine.Config, error) {
	f, err := facility.Builtin("KRIC")
	return engine.Config{Facility: f, Seed: 3, ErrorRate: 1, Air: func() engine.Air {
		a := engine.NewSynthetic(time.Date(2025, 12, 1, 12, 0, 0, 0, time.UTC), 3, "16")
		a.Interval, a.Max = 90*time.Second, 30
		return a
	}()}, err
}

func TestTape(t *testing.T) {
	cfg, err := config()
	if err != nil {
		t.Fatal(err)
	}
	s, err := engine.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var r Recording
	r.Record(s)
	for range 1800 {
		s.Step()
		r.Record(s)
	}
	if len(r.Frames) != 1800/Every+1 {
		t.Errorf("%d frames", len(r.Frames))
	}
	b, err := r.Pack()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d bytes for 30 minutes", len(b))
	q, err := Unpack(b)
	if err != nil {
		t.Fatal(err)
	}
	if f, _ := q.At(1002); f.Tick != 1002 || len(f.Marks) == 0 {
		t.Errorf("%+v", f)
	}
	if f, _ := q.At(99999); f.Tick != 1800 {
		t.Errorf("past the end: %d", f.Tick)
	}
	if f, _ := q.At(-5); f.Tick != 0 {
		t.Errorf("before the start: %d", f.Tick)
	}
	if _, ok := new(Recording).At(3); ok {
		t.Error("a picture out of nothing")
	}
	if _, err := Unpack(b[:len(b)/2]); err == nil {
		t.Error("half a recording was read")
	}

	// Between frames an aircraft is between its places, also across north.
	x := Recording{Frames: []Frame{{Tick: 0, Marks: []Mark{{Callsign: "A", Lat: 1, Heading: 350}}}, {Tick: 10, Marks: []Mark{{Callsign: "A", Lat: 2, Heading: 10}}}}}
	if f, _ := x.At(5); f.Marks[0].Lat != 1.5 || f.Marks[0].Heading != 0 {
		t.Errorf("%+v", f.Marks)
	}

	p := Player{Make: config, Ticks: 1800}
	if err := p.Verify(s.Digest()); err != nil {
		t.Error(err)
	}
	if err := p.Verify("another"); !errors.Is(err, ErrDifferent) {
		t.Error(err)
	}
	ms := Timeline(s.Start, s.Log.All(), "", "flight")
	if len(ms) == 0 {
		t.Fatal("nothing on the timeline")
	}
	at, err := p.Seek(ms[0].Tick)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := at.Log.Get(ms[0].Seq); !ok || !e.Time.Equal(ms[0].At) {
		t.Error("the moment is not where the timeline says")
	}
	for _, m := range Timeline(s.Start, s.Log.All(), ms[0].About) {
		if m.About != ms[0].About && m.Kind != "radio" {
			t.Errorf("%+v is about something else", m)
		}
	}
}
