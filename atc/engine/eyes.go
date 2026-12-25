package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
	"github.com/mmp/vice/atc/surveil"
)

// newEyes sets up the sensors at the facility.
func newEyes(f *facility.Facility, seed uint64) *surveil.System {
	return surveil.New(surveil.Site{Lat: f.RefLat, Lon: f.RefLon, Elevation: f.ElevationFt, Enroute: f.Airspace.Enroute}, seed)
}

// of is a number from 0 to 1 that belongs to an aircraft and a purpose.
func (s *Session) of(callsign, what string) float64 {
	return float64(s.stable(callsign, what)%100000) / 100000
}

// small reports whether a type is one of those with one or two piston engines.
func small(typ string) bool {
	for _, p := range []string{"C1", "P28", "SR2", "BE3", "BE5", "BE7", "DA4", "DA2", "PA", "M20", "C2"} {
		if strings.HasPrefix(typ, p) && !strings.HasPrefix(typ, "C208") && !strings.HasPrefix(typ, "C25") && !strings.HasPrefix(typ, "PAY") {
			return true
		}
	}
	return false
}

// avionics returns what an aircraft carries, and fits it out the first time.
// What can go wrong is drawn from the aircraft's own numbers.
func (s *Session) avionics(callsign, typ string, flying bool, assigned string) *surveil.Avionics {
	if v := s.Eyes.Avionics[callsign]; v != nil {
		if v.Assigned == "" && assigned != "" {
			v.Assigned = assigned
		}
		return v
	}
	v := &surveil.Avionics{Mode: surveil.Standby, ADSB: surveil.ADSBReady, Encoder: true}
	if small(typ) && s.of(callsign, "adsb") < 0.08 {
		v.ADSB = surveil.NoADSB
	}
	if flying {
		v.Mode, v.Code, v.Assigned = surveil.Altitude, assigned, assigned
		if s.Cfg.ErrorRate > 0 && assigned != "1200" && s.of(callsign, "code") < 0.004*s.Cfg.ErrorRate {
			v.Code = swapped(assigned)
		}
	}
	if r := s.of(callsign, "fault"); s.Cfg.ErrorRate > 0 {
		switch {
		case r < 0.0015:
			v.Failed, v.Fault = true, "the transponder has failed"
		case r < 0.004:
			v.Failed, v.Fault, v.Resets = true, "the transponder has stopped", true
		case r < 0.0075:
			v.Encoder, v.Fault, v.Resets = false, "no altitude is reported", s.of(callsign, "resets") < 0.5
		case r < 0.0105 && v.ADSB == surveil.ADSBReady:
			v.ADSB, v.Fault = surveil.ADSBFailed, "the broadcast has failed"
		}
	}
	s.Eyes.Avionics[callsign] = v
	return v
}

// Faulty returns an aircraft in the air for which an exercise can have
// something go wrong: one that somebody at a position works, that is not yet
// about to land, and whose equipment works. It is "" if there is none now.
func (s *Session) Faulty(who string) string {
	best, most := "", -1.0
	for _, t := range s.Air.Targets() {
		v := s.Eyes.Avionics[t.Callsign]
		if !t.Ours || !t.Airborne || v == nil || v.Fault != "" || !v.Transmits() || v.Code != v.Assigned || v.Assigned == "" || t.Altitude < 3500 || s.Board.Staff(s.radarOf(t.Callsign)) != who {
			continue
		}
		if o := s.of(t.Callsign, "exercise"); o > most {
			best, most = t.Callsign, o
		}
	}
	return best
}

// fault has a part of an aircraft's avionics stop working. Each is one that
// the crew can put right when it is asked to.
func (s *Session) fault(callsign, what string) error {
	v := s.Eyes.Avionics[callsign]
	if v == nil {
		return fmt.Errorf("no aircraft %q", callsign)
	}
	switch what {
	case "transponder":
		v.Failed, v.Fault, v.Resets = true, "the transponder has stopped", true
	case "altitude":
		v.Encoder, v.Fault, v.Resets = false, "no altitude is reported", true
	case "code":
		v.Code = swapped(v.Code)
	default:
		return fmt.Errorf("nothing called %q can fail", what)
	}
	s.log("avionics.fault", event.SourceSystem, "", callsign, map[string]string{"what": what})
	return nil
}

// swapped is a code with two neighboring digits the wrong way round.
func swapped(code string) string {
	b := []byte(code)
	for i := len(b) - 2; i >= 0; i-- {
		if b[i] != b[i+1] {
			b[i], b[i+1] = b[i+1], b[i]
			break
		}
	}
	return string(b)
}

// transponders has the crews on the ground see to theirs: it is on, with
// altitude, from the push until the aircraft is parked again (AIM 4-1-20).
func (s *Session) transponders() {
	for _, f := range s.Flights() {
		a := s.Surf.Get(f.Callsign)
		if a == nil {
			continue
		}
		v := s.avionics(f.Callsign, f.Type, f.Phase != Preflight && !f.Departure, f.Filed.Squawk)
		if f.Departure && f.Crew.Squawk != "" && v.Assigned != f.Crew.Squawk {
			v.Assigned, v.Code = f.Crew.Squawk, f.Crew.Squawk
			if s.Cfg.ErrorRate > 0 && s.of(f.Callsign, "dials") < 0.012*s.Cfg.ErrorRate {
				v.Code = swapped(v.Code)
			}
		}
		if v.Mode == surveil.NoTransponder {
			continue
		}
		switch {
		case a.Phase == ground.AtStand && s.Now().Sub(a.PhaseSince) > 20*time.Second && f.Phase != Preflight:
			v.Mode = surveil.Standby
		case f.Departure && a.Phase != ground.AtStand && v.Mode == surveil.Standby && !s.told[f.Callsign]:
			forgot := s.Cfg.ErrorRate > 0 && s.of(f.Callsign, "forgets") < 0.03*s.Cfg.ErrorRate
			if !forgot || a.Phase == ground.LinedUp && s.of(f.Callsign, "checks") < 0.9 || a.Phase == ground.Rolling {
				v.Mode = surveil.Altitude
			}
		}
	}
}

// watch has the sensors look at everything there is.
func (s *Session) watch() {
	s.transponders()
	w := s.Air.Weather()
	wx := surveil.Weather{Visibility: w.Visibility, Ceiling: float64(w.CeilingFt)}
	if wx.Visibility <= 0 {
		wx.Visibility = 10
	}
	plans, seen := map[string]string{}, map[string]bool{}
	var all []surveil.Truth
	for _, a := range s.Surf.All() {
		f := s.flights[a.Callsign]
		if f == nil {
			continue
		}
		if t, ok := s.Air.Target(a.Callsign); a.External && ok && t.Airborne {
			continue
		}
		seen[a.Callsign] = true
		if f.Filed.Squawk != "" {
			plans[f.Filed.Squawk] = a.Callsign
		} else if v := s.Eyes.Avionics[a.Callsign]; v != nil && v.Assigned != "" {
			plans[v.Assigned] = a.Callsign
		}
		lat, lon := s.F.Unproject(a.P)
		all = append(all, surveil.Truth{Callsign: a.Callsign, Lat: lat, Lon: lon, Altitude: s.F.ElevationFt, Speed: a.Speed / 1.68781, Course: a.Heading,
			Light: small(a.Type), Parked: a.Phase == ground.AtStand, Known: true})
	}
	for _, t := range s.Air.Targets() {
		if !t.Airborne || seen[t.Callsign] {
			if t.Code != "" {
				plans[t.Code] = t.Callsign
			}
			continue
		}
		seen[t.Callsign] = true
		if t.Code != "" && t.Code != "1200" {
			plans[t.Code] = t.Callsign
		}
		s.avionics(t.Callsign, t.Type, true, t.Code)
		all = append(all, surveil.Truth{Callsign: t.Callsign, Lat: t.Lat, Lon: t.Lon, Altitude: t.Altitude, Speed: t.Speed, Course: t.Heading - s.F.MagVarWest,
			Airborne: true, Light: small(t.Type)})
	}
	s.Eyes.Step(s.Now(), all, plans, wx)
	if s.metrics.Ticks%60 == 0 {
		for cs := range s.Eyes.Avionics {
			if !seen[cs] && s.flights[cs] == nil {
				s.Eyes.Forget(cs)
			}
		}
	}
	for _, t := range s.Eyes.Tracks() {
		s.notes(t)
	}
}

// notes records when something about a track changes that a controller could
// see, so that a review can tell what was to be seen from what was so.
func (s *Session) notes(t *surveil.Track) {
	now := string(t.State) + " " + strings.Join(t.Notes, " ")
	if was, ok := s.noted[t.ID]; ok && was == now {
		return
	}
	old := s.noted[t.ID]
	s.noted[t.ID] = now
	plain := func(x string) bool {
		return x == "" || strings.HasPrefix(x, "associated ") && !strings.ContainsAny(strings.ReplaceAll(strings.TrimPrefix(x, "associated "), "ident", ""), "_")
	}
	if plain(old) && plain(now) || !t.Airborne && t.State == surveil.Unassociated {
		return
	}
	who := t.Callsign
	if who == "" {
		who = "track " + itoa(t.ID)
	}
	s.log("surveillance.track", event.SourceSim, "", who, map[string]string{"track": itoa(t.ID), "state": string(t.State), "notes": strings.Join(t.Notes, " "), "code": t.Code})
}

// Seen is the track that a flight has on the displays, or nil if no controller
// knows which it is.
func (s *Session) Seen(callsign string) *surveil.Track { return s.Eyes.Find(callsign) }

// transpond has a crew set its transponder as it was told to. It returns false
// if the transmission was about something else.
func (s *Session) transpond(t radio.Transmission) bool {
	if len(t.Orders) == 0 || t.Orders[0].Kind != order.Transponder {
		return false
	}
	f := s.flights[t.To]
	var cl *order.Clearance
	if f != nil {
		cl = f.clearance(t.Ref)
	}
	v := s.Eyes.Avionics[t.To]
	if t.Blocked || v == nil || f != nil && s.Now().Before(f.LostTill) {
		if cl != nil {
			cl.Exec, cl.Readback, cl.Reason = order.Lost, order.ReadbackNone, "not heard"
		}
		return true
	}
	name := CallName(t.To, "")
	if x, ok := s.Air.Target(t.To); ok {
		name = CallName(t.To, x.Telephony)
	}
	if f != nil {
		name = f.said()
	}
	var said []string
	for _, o := range t.Orders {
		if o.Kind != order.Transponder {
			continue
		}
		s.told[t.To] = true
		for _, need := range []string{"code", "wrong", "altitude"} {
			s.asked2[t.To+need] = s.Now()
		}
		if o.Squawk != "" {
			set := o.Squawk
			if s.Cfg.ErrorRate > 0 && s.rng.Float64() < 0.006*s.Cfg.ErrorRate {
				set = swapped(set)
			}
			v.Code, v.Assigned = set, o.Squawk
			said = append(said, "squawk "+o.Squawk)
		}
		switch o.Text {
		case "ident":
			if v.Transmits() {
				v.Ident = s.Now().Add(16 * time.Second)
			}
			said = append(said, "ident")
		case "reset":
			v.Reset()
			said = append(said, "resetting the transponder")
			if v.Failed {
				said = append(said, "it doesn't seem to come back")
			}
		case "standby":
			v.Mode = surveil.Standby
			said = append(said, "transponder to standby")
		case "altitude":
			if v.Mode != surveil.NoTransponder {
				v.Mode = surveil.Altitude
			}
			said = append(said, "transponder is on with altitude")
			if !v.Encoder {
				said[len(said)-1] = "we have altitude on, it may be failed"
			}
		case "say altitude", "verify altitude":
			x, ok := s.Air.Target(t.To)
			if !ok {
				said = append(said, "on the ground")
			} else {
				said = append(said, feetSaid(x.Altitude))
			}
		case "":
			if v.Mode != surveil.NoTransponder {
				v.Mode = surveil.Altitude
			}
		}
	}
	if cl != nil {
		cl.Exec, cl.Readback = order.Active, order.ReadbackOK
	}
	s.log("avionics.set", event.SourceSim, "", t.To, map[string]string{"code": v.Code, "mode": string(v.Mode), "assigned": v.Assigned})
	s.Channels[t.Channel].Add(radio.Transmission{Speaker: radio.PilotReadback, From: t.To, To: t.From, Text: strings.Join(said, ", ") + ", " + name,
		NotUntil: s.Now().Add(2*time.Second - s.ago)})
	return true
}

func feetSaid(alt float64) string {
	n := int(math.Round(alt/100)) * 100
	if n >= 18000 {
		return "flight level " + itoa(n/100)
	}
	return itoa(n)
}

// checksCodes has an AI controller put a transponder right that is off, wrong
// or silent, going by what its display shows.
func (s *Session) checksCodes(who, pos string) bool {
	radar := s.job(pos) == "approach"
	ask := func(cs, need string, o order.Order) bool {
		key := cs + need
		if at, ok := s.asked2[key]; ok && s.Now().Sub(at) < 90*time.Second || s.asks2[key] >= 3 {
			return false
		}
		if s.advise == nil {
			s.asked2[key] = s.Now()
			s.asks2[key]++
		}
		if f := s.flights[cs]; f != nil && s.Board.Owners[cs] == pos {
			return s.tell(who, f, o)
		}
		t, ok := s.Air.Target(cs)
		if !ok {
			return false
		}
		os := []order.Order{o}
		text := order.Written.Transmission(CallName(cs, t.Telephony), os)
		if s.advise != nil {
			s.advise.Kind, s.advise.Callsign, s.advise.Orders, s.advise.Text = DoInstruct, cs, os, text
			return true
		}
		if _, err := s.Instruct(who, policy.RoleController, cs, os, text); err != nil {
			return false
		}
		s.aiBusy[who] = s.Now().Add(radio.Duration(text) + 2*time.Second)
		return true
	}
	check := func(cs, assigned string) bool {
		t := s.Seen(cs)
		switch {
		case t == nil:
			if radar && s.astrayFor(cs) < 20*time.Second {
				return false
			}
			return ask(cs, "code", order.Order{Kind: order.Transponder, Squawk: assigned, Text: "reset"})
		case t.Has("wrong_code") && assigned != "":
			return ask(cs, "wrong", order.Order{Kind: order.Transponder, Squawk: assigned})
		case t.Has("no_altitude") && t.Code != "" && radar:
			return ask(cs, "altitude", order.Order{Kind: order.Transponder, Text: "altitude"})
		case t.Has("no_altitude") && radar && t.State == surveil.Associated:
			return ask(cs, "silent", order.Order{Kind: order.Transponder, Squawk: assigned, Text: "reset"})
		}
		return false
	}
	if radar {
		for _, t := range s.Air.Targets() {
			if t.Ours && t.Airborne && !t.VFR && s.radarOf(t.Callsign) == pos && t.Code != "" && check(t.Callsign, t.Code) {
				return true
			}
		}
		return false
	}
	for _, f := range s.mine(pos) {
		a := s.Surf.Get(f.Callsign)
		if a == nil || !f.Departure || f.Filed.Squawk == "" || a.Phase == ground.AtStand || a.Phase == ground.Pushing || a.Phase == ground.Rolling || s.Now().Sub(a.PhaseSince) < 15*time.Second {
			continue
		}
		if t := s.Seen(f.Callsign); t != nil && !t.Has("wrong_code") {
			continue // the display has it
		}
		if check(f.Callsign, f.Filed.Squawk) {
			return true
		}
	}
	return false
}

// astrayFor is for how long nobody has known which track an aircraft is.
func (s *Session) astrayFor(cs string) time.Duration {
	if s.Seen(cs) != nil {
		delete(s.unseen, cs)
		return 0
	}
	if s.unseen[cs].IsZero() {
		s.unseen[cs] = s.Now()
	}
	return s.Now().Sub(s.unseen[cs])
}

// known says which aircraft an AI radar controller can work: those it can tell
// apart on its display. The rest it has to identify first.
func (s *Session) known(mine func(string) bool) func(string) bool {
	return func(cs string) bool {
		if mine != nil && !mine(cs) {
			return false
		}
		return s.Seen(cs) != nil || s.astrayFor(cs) < 20*time.Second
	}
}
func itoa(n int) string { return strconv.Itoa(n) }

// Silent reports whether it is known that a flight does not answer: somebody
// has called it since it went silent.
func (s *Session) Silent(f *Flight) bool {
	n := len(f.Clearances)
	return s.Now().Before(f.LostTill) && n > 0 && f.Clearances[n-1].Exec == order.Lost
}

// Astray reports whether a crew has taken another way than it was told to and
// nobody has noticed yet.
func (s *Session) Astray(callsign string) bool {
	for _, d := range s.Deviations {
		if d.Callsign == callsign && d.Kind == "taxi" && !d.Notified && s.Now().Sub(d.At) < 10*time.Minute {
			return true
		}
	}
	return false
}
