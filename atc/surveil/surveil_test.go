package surveil

import (
	"testing"
	"time"
)

var start = time.Date(2027, 1, 10, 15, 0, 0, 0, time.UTC)

type sky struct {
	t     *testing.T
	y     *System
	now   time.Time
	fly   map[string]*Truth
	plans map[string]string
	wx    Weather
}

func newSky(t *testing.T) *sky {
	return &sky{t: t, y: New(Site{Lat: 37.5, Lon: -77.3, Elevation: 167}, 1), now: start, fly: map[string]*Truth{}, plans: map[string]string{}, wx: Weather{Visibility: 10}}
}

func (s *sky) add(cs, code string, lat float64) *Avionics {
	s.fly[cs] = &Truth{Callsign: cs, Lat: lat, Lon: -77.3, Altitude: 6000, Speed: 240, Course: 90, Airborne: true}
	v := &Avionics{Mode: Altitude, Encoder: true, ADSB: ADSBReady, Code: code, Assigned: code}
	s.y.Avionics[cs] = v
	s.plans[code] = cs
	return v
}

func (s *sky) run(n int) {
	for range n {
		s.now = s.now.Add(time.Second)
		var ts []Truth
		for _, a := range s.fly {
			a.Lat, a.Lon = move(a.Lat, a.Lon, a.Course, a.Speed/3600)
			ts = append(ts, *a)
		}
		s.y.Step(s.now, ts, s.plans, s.wx)
	}
}

func (s *sky) want(cs string, st State, notes ...string) *Track {
	s.t.Helper()
	t := s.y.TrackOf(cs)
	if t == nil || t.State != st {
		s.t.Fatalf("%s is %+v, want %s", cs, t, st)
	}
	for _, n := range notes {
		if !t.Has(n) {
			s.t.Errorf("%s lacks the note %s: %v", cs, n, t.Notes)
		}
	}
	return t
}

func TestCodes(t *testing.T) {
	s := newSky(t)
	a, b := s.add("UAL1", "1234", 37.8), s.add("DAL2", "4321", 37.2)
	s.run(20)
	tr := s.want("UAL1", Associated)
	if tr.Callsign != "UAL1" || tr.Altitude == nil || *tr.Altitude != 6000 || len(tr.Notes) != 0 {
		t.Fatalf("%+v", tr)
	}
	// A wrong code: the track is unbroken, so that it is still known who it is.
	a.Code = "1243"
	s.run(20)
	if tr = s.want("UAL1", Associated, "wrong_code"); tr.Callsign != "UAL1" {
		t.Errorf("%+v", tr)
	}
	a.Code = "4321"
	s.run(20)
	s.want("UAL1", Associated, "wrong_code", "duplicate_code")
	if s.want("DAL2", Associated, "duplicate_code").Callsign != "DAL2" {
		t.Error("a duplicate took a flight plan away")
	}
	a.Code = "1234"
	a.Ident = s.now.Add(10 * time.Second)
	s.run(3)
	s.want("UAL1", Associated, "ident")
	b.Encoder = false
	s.run(12)
	if tr := s.want("DAL2", Associated, "no_altitude"); tr.Altitude != nil {
		t.Error("an altitude that nobody sent")
	}
}

func TestLostAndFound(t *testing.T) {
	s := newSky(t)
	a := s.add("UAL1", "1234", 37.9)
	s.run(20)
	id := s.want("UAL1", Associated).ID
	// Without a transponder there is the echo, which has no altitude.
	a.Failed = true
	s.run(40)
	tr := s.want("UAL1", Associated)
	if tr.Altitude != nil || tr.Code != "" || tr.Callsign != "UAL1" {
		t.Errorf("an echo: %+v", tr)
	}
	// Below the horizon there is nothing. The track goes on as it went, while
	// the aircraft turns: the display must not know.
	s.fly["UAL1"].NoPrimary = true
	s.fly["UAL1"].Course = 270
	s.run(25)
	tr = s.want("UAL1", Coasting)
	if tr.Lon < s.fly["UAL1"].Lon+0.03 {
		t.Errorf("a coasting track follows the aircraft: %.3f and %.3f", tr.Lon, s.fly["UAL1"].Lon)
	}
	s.run(20)
	if s.want("UAL1", Lost); len(s.y.Tracks()) != 0 {
		t.Error("a lost track is displayed")
	}
	a.Failed = false
	s.run(10)
	if tr = s.want("UAL1", Associated); tr.ID != id || len(s.y.Tracks()) != 1 {
		t.Errorf("found again as %d, was %d, %d tracks", tr.ID, id, len(s.y.Tracks()))
	}
}

func TestUnknown(t *testing.T) {
	s := newSky(t)
	a := s.add("UAL1", "1234", 37.7)
	a.Code = "5555"
	b := s.add("N1", "2345", 37.3)
	b.Mode = Off
	s.run(20)
	tr := s.want("UAL1", Unassociated)
	if tr.Callsign != "" || tr.Code != "5555" {
		t.Errorf("%+v", tr)
	}
	s.want("N1", Echo)
	if !s.y.Associate(tr.ID, "UAL1") {
		t.Fatal("cannot be identified")
	}
	s.run(5)
	s.want("UAL1", Associated, "wrong_code")
	// The code of somebody else's flight plan makes it that one, until the
	// code is put right.
	c := s.add("AAL3", "6666", 37.4)
	c.Code = "7777"
	s.plans["7777"] = "SWA7"
	s.run(5)
	if got := s.y.TrackOf("AAL3").Callsign; got != "SWA7" {
		t.Errorf("it is taken for %q", got)
	}
	c.Code = "6666"
	s.run(20)
	if got := s.y.TrackOf("AAL3").Callsign; got != "AAL3" {
		t.Errorf("after the right code it is %q", got)
	}
}
