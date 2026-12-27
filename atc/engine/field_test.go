package engine

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/radio"
)

type airline struct{ prefix string }

func (airline) Tick(time.Time)                                     {}
func (airline) Departure(f *Flight)                                { f.Area = "terminal" }
func (airline) Arrival(f *Flight)                                  { f.Area = "terminal" }
func (airline) Pushed(*Flight, time.Time)                          {}
func (airline) Took(*Flight, time.Time)                            {}
func (airline) Returned(*Flight, string, time.Duration, time.Time) {}
func (airline) Parked(*Flight, time.Time)                          {}
func (airline) Diverted(string, string, string, time.Time)         {}

func happened(s *Session, kind string) (es []event.Event) {
	for _, e := range s.Log.All() {
		if e.Type == kind {
			es = append(es, e)
		}
	}
	return es
}

func heard(s *Session, words string) func() bool {
	return func() bool {
		return slices.ContainsFunc(s.Radio, func(t radio.Transmission) bool { return strings.Contains(t.Text, words) && !t.End.After(s.Now()) })
	}
}

// The computer's ground controller lets a vehicle work between arrivals, and
// nobody lands or departs while it is on the runway.
func TestVehiclesShareTheRunway(t *testing.T) {
	for _, snow := range []bool{false, true} {
		s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
			c.Field, c.Ramp = true, true
			a.Interval, a.Max = 150*time.Second, 40
			if snow {
				a.Wx = &Weather{METAR: "KRIC 101854Z 20006KT 2SM -SN OVC012 M02/M03 A2992", WindDir: 200, WindKnots: 6, Visibility: 2, CeilingFt: 1200}
			}
		})
		if !snow {
			s.sends("OPS1", "Operations 1", inspection, "2/20", 0)
		}
		for range 100 * 60 {
			s.Step()
			for _, v := range s.Vehicles() {
				for _, a := range s.Surf.All() {
					if v.State == "on" && (a.Phase == ground.Landing || a.Phase == ground.Rolling) && strings.Contains("/"+v.Runway+"/", "/"+a.Runway+"/") {
						t.Fatalf("%s: %s and %s are on the runway", s.Now(), a.Callsign, v.ID)
					}
				}
			}
		}
		n := len(happened(s, "vehicle.clear"))
		t.Logf("snow %v: %d told, %d clear, %d done, %d departures, %d arrivals, %d went around", snow, len(happened(s, "vehicle.told")), n, len(happened(s, "vehicle.done")), s.Metrics().Departures, s.Metrics().Arrivals, len(happened(s, "flight.go_around")))
		if n == 0 {
			for _, tr := range s.Radio {
				if tr.Ref == "vehicle" || tr.To == "OPS1" || tr.To == "SNOW1" {
					t.Log(tr.Start.Format("15:04:05"), tr.From, tr.Text)
				}
			}
			t.Error("no vehicle finished anything")
		}
	}
}

// A vehicle that was sent onto the runway just as an aircraft was lined up
// gives way. Each waited for the other to go, and everybody behind them.
func TestVehicleGivesWayToOneLinedUp(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Field = true
		a.AddDeparture("SIM201", 0)
	})
	f := func() *Flight { return s.Flight("SIM201") }
	until(t, s, "the departure to be at the runway", 40*time.Minute, func() bool {
		return f() != nil && s.Surf.Get("SIM201") != nil && s.Surf.Get("SIM201").Phase == ground.HoldShort && s.holdingFor(s.Surf.Get("SIM201")) == f().Runway
	})
	s.sends("OPS1", "Operations 1", inspection, "2/20", 0)
	v := s.vehicles[0]
	v.State, v.Since = "driving", s.Now()
	if err := s.Surf.Authorize("SIM201", "20", ground.LineUp); err != nil {
		t.Fatal(err)
	}
	until(t, s, "the departure to leave", 10*time.Minute, func() bool { return s.Metrics().Departures == 1 })
}

func TestPlayerWorksAVehicle(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Field = true
		c.Player, c.Positions = me, []string{"RIC_TWR"}
		a.AddArrival("SIM102", 12)
	})
	s.sends("OPS1", "Operations 1", inspection, "2/20", 0)
	until(t, s, "the vehicle to ask", 30*time.Second, heard(s, "request to proceed"))
	say(t, s, "operations one hold short of runway two zero")
	until(t, s, "readback", 30*time.Second, heard(s, "holding short of runway 2, Operations 1"))
	if r := s.Interpret(me, "operations one turn left heading two seven zero", 1); r.Status == radio.OK {
		t.Error("a vehicle was given a heading")
	}
	if r := s.Interpret(me, "operations one proceed on runway one six", 1); r.Status == radio.OK {
		t.Error("it was sent to a runway that it did not ask for")
	}
	say(t, s, "sim one zero two runway two zero cleared to land")
	until(t, s, "landing", 8*time.Minute, func() bool { return s.Metrics().Arrivals == 1 && len(s.Surf.Occupants("2/20")) == 0 })
	say(t, s, "operations one proceed on runway two zero report clear")
	until(t, s, "on the runway", time.Minute, func() bool { return len(s.Surf.Occupants("2/20")) == 1 })
	say(t, s, "operations one exit the runway")
	until(t, s, "clear", time.Minute, heard(s, "is clear of runway 2"))
	if len(s.Surf.Occupants("2/20")) != 0 {
		t.Error("it said that it was clear and was not")
	}
	for _, f := range s.Findings {
		if f.Rule == "vehicle-runway" {
			t.Errorf("faulted: %+v", f)
		}
	}
}

// When all of an airline's gates are taken, the crew says so and waits, and it
// parks in the end.
func TestGateConflict(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Ramp, c.World = true, airline{}
		for i := range 9 {
			a.AddDeparture(fmt.Sprintf("SIM%d", 101+2*i), time.Duration(14+4*i)*time.Minute)
		}
		for i := range 4 {
			a.AddArrival(fmt.Sprintf("SIM%d", 102+2*i), float64(5+5*i))
		}
	})
	until(t, s, "everybody parks", 70*time.Minute, func() bool {
		return s.Metrics().Arrivals == 4 && len(happened(s, "surface.at_stand"))+len(happened(s, "flight.parked")) >= 4
	})
	for _, tr := range s.Radio {
		if strings.Contains(tr.Text, "gate") && !strings.Contains(tr.Text, "clearance") {
			t.Log(tr.Start.Format("15:04:05"), tr.From, tr.Text)
		}
	}
	if len(happened(s, "gate.conflict")) == 0 || len(happened(s, "gate.assigned")) == 0 || !heard(s, "is still occupied")() {
		t.Errorf("%d conflicts, %d assigned", len(happened(s, "gate.conflict")), len(happened(s, "gate.assigned")))
	}
}

// A flight under a flow program says its time and does not leave before it.
func TestDepartureTime(t *testing.T) {
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		c.Ramp = true
		a.AddDeparture("SIM101", time.Minute)
	})
	f := s.Flight("SIM101")
	f.Slot = s.Now().Add(35 * time.Minute)
	until(t, s, "takeoff", 60*time.Minute, func() bool { return s.Metrics().Departures == 1 })
	if !heard(s, "wheels up time is "+slotText(f.Slot))() {
		t.Error("it did not say its time")
	}
	if d := s.Now().Sub(f.Slot); d < -window || d > window {
		t.Errorf("it took off %v from its time", d)
	}
}

// Rough air is asked about, and an AI controller answers.
func TestRideRequests(t *testing.T) {
	if order.Vehicle == "" {
		t.Fatal()
	}
	s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
		a.Wx = &Weather{WindDir: 200, WindKnots: 24, Gust: 38, Visibility: 10}
	})
	n := 0
	for alt := 9000; alt < 40000; alt += 1000 {
		if s.rough(Target{Altitude: float64(alt)}) {
			n++
		}
	}
	t.Logf("rough at %d of 31 altitudes", n)
}
