package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/ground"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/radio"
)

// Input is something a person did. A session's inputs and its configuration
// reproduce it exactly.
type Input struct {
	Tick int         `json:"tick"`
	Who  string      `json:"who"`
	Role policy.Role `json:"role"`
	Kind string      `json:"kind"`

	Callsign string  `json:"callsign,omitempty"`
	Text     string  `json:"text,omitempty"`
	Heard    float64 `json:"heard,omitempty"` // confidence of the speech recognizer; 0 for text
	// Second is what a second hearing made of it, if neither made sense. It is
	// only kept for the record.
	Second string        `json:"second,omitempty"`
	Orders []order.Order `json:"orders,omitempty"`
	Wait   bool          `json:"wait,omitempty"` // transmit when nobody else is talking, not at once
	// Spoken is for how many seconds the key was held to say Text, and Ago how
	// long ago it was let go; recognizing the words takes time, during which
	// the crew was already thinking.
	Spoken  float64        `json:"spoken,omitempty"`
	Ago     float64        `json:"ago,omitempty"`
	To      string         `json:"to,omitempty"`   // a position or a person
	From    string         `json:"from,omitempty"` // a position
	ID      int            `json:"id,omitempty"`   // a call or a relief
	Item    int            `json:"item,omitempty"`
	Topic   coord.Topic    `json:"topic,omitempty"`
	Outcome string         `json:"outcome,omitempty"`
	Changes []coord.Change `json:"changes,omitempty"`
}

// Kinds of input.
const (
	DoSay          = "say"           // Text as spoken or typed
	DoKeyDown      = "key_down"      // the microphone's key is pressed: the frequency is taken
	DoKeyUp        = "key_up"        // it is let go and nothing came of it, with Text as the reason
	DoInstruct     = "instruct"      // Orders to Callsign
	DoHandoff      = "handoff"       // offer Callsign To
	DoAccept       = "accept"        // the handoff of Callsign
	DoReject       = "reject"        // with Text as the reason
	DoRecall       = "recall"        //
	DoReconfigure  = "reconfigure"   // Changes
	DoRing         = "ring"          // From, To, Topic, Callsign as the subject, Text
	DoAnswer       = "answer"        // call ID
	DoHold         = "hold"          //
	DoUnhold       = "unhold"        //
	DoTalk         = "talk"          // Text
	DoKeep         = "keep"          // ID: the key is still held down on that call
	DoHangUp       = "hang_up"       // Outcome and Text
	DoRelief       = "relief"        // To takes From
	DoAck          = "ack"           // Item of relief ID
	DoFinishRelief = "finish_relief" // relief ID
	DoCombine      = "combine"       // From into To, after a briefing
	DoSplit        = "split"         // From is opened again, for To or an AI controller, after a briefing
	DoDropRelief   = "drop_relief"   // relief ID: it does not take place
	DoAmend        = "amend"         // the flight plan of Callsign: To is the field, Text what it is to be, Outcome why
	DoDigital      = "digital"       // sends Callsign its clearance as text
	DoReroute      = "reroute"       // an exercise has the center change a plan
	DoClose        = "close"         // To, a runway pair or a taxiway, because of Text
	DoReopen       = "reopen"
	DoIdentify     = "identify"     // track ID is Callsign
	DoPushControl  = "push_control" // Outcome: on or off
	DoFault        = "fault"        // To, a part of the avionics of Callsign, stops working; for exercises
	DoSignOn       = "sign_on"      // the player starts on the positions To, with commas, or as something else if it is empty
	DoRunways      = "runways"      // To, a configuration, or "" to let the wind decide
)

// Output is what an input led to right away.
type Output struct {
	Result    *radio.Result    `json:"result,omitempty"`
	Clearance *order.Clearance `json:"clearance,omitempty"`
	Handoff   *coord.Handoff   `json:"handoff,omitempty"`
	Call      *coord.Call      `json:"call,omitempty"`
	Relief    *coord.Relief    `json:"relief,omitempty"`
}

var ErrReadOnly = errors.New("observers can only watch")

// Do carries out an input and records it. An input that is refused changes
// nothing, but it is recorded too, because the refusal is part of what
// happened.
func (s *Session) Do(in Input) (Output, error) {
	in.Tick = s.metrics.Ticks
	s.Inputs = append(s.Inputs, in)
	if in.Role == policy.RoleObserver {
		s.log("command.rejected", event.SourcePlayer, in.Who, in.Callsign, map[string]string{"kind": in.Kind, "reason": ErrReadOnly.Error()})
		return Output{}, ErrReadOnly
	}
	s.second = in.Second
	s.waits, s.spoken, s.ago = in.Wait, seconds(in.Spoken), seconds(min(max(in.Ago, 0), 10))
	out, err := s.do2(in)
	s.waits, s.spoken, s.ago = false, 0, 0
	if err != nil && in.Kind != DoSay && in.Kind != DoInstruct {
		s.log("command.rejected", s.sourceOf(in.Who), in.Who, in.Callsign, map[string]string{"kind": in.Kind, "reason": err.Error()})
	}
	return out, err
}

func (s *Session) do2(in Input) (out Output, err error) {
	now, manager := s.Now(), in.Role == policy.RoleSupervisor || in.Role == policy.RoleInstructor || s.Cfg.InCharge && in.Who == s.Cfg.Player
	switch in.Kind {
	case DoKeyDown:
		s.key(in.Who, true)
	case DoKeyUp:
		s.key(in.Who, false)
		if in.Text != "" {
			// Not a mistake of anybody's: the microphone or the recognizer failed.
			s.log("radio.unheard", s.sourceOf(in.Who), in.Who, "", map[string]string{"reason": in.Text})
		}
	case DoSay:
		s.key(in.Who, false)
		var r radio.Result
		r, out.Clearance, err = s.Say(in.Who, in.Role, in.Text, in.Heard)
		out.Result = &r
	case DoIdentify:
		if s.Seen(in.Callsign) != nil && s.Eyes.Avionics[in.Callsign] != nil {
			return out, fmt.Errorf("%s has a track already", in.Callsign)
		}
		if !s.Eyes.Associate(in.ID, in.Callsign) {
			return out, fmt.Errorf("there is no track %d", in.ID)
		}
		s.log("track.identified", s.sourceOf(in.Who), in.Who, in.Callsign, map[string]string{"track": itoa(in.ID)})
	case DoInstruct:
		out.Clearance, err = s.Instruct(in.Who, in.Role, in.Callsign, slices.Clone(in.Orders), in.Text)
	case DoHandoff:
		if in.To == Center {
			// The next sector may be one of ours, worked by somebody else.
			if t, ok := s.Air.Target(in.Callsign); ok && s.sectored() && t.Ours {
				if to := s.nextSector(t, 12*time.Minute); to != "" && s.Board.Staff(to) != in.Who {
					out.Handoff, err = s.Board.Offer(in.Who, in.Callsign, to, now)
					return out, err
				}
			}
			return out, s.toCenter(in)
		}
		out.Handoff, err = s.Board.Offer(in.Who, in.Callsign, in.To, now)
	case DoAccept:
		if s.Board.Pending(in.Callsign) == nil && slices.Contains(s.Air.Offered(), in.Callsign) {
			return out, s.fromCenter(in)
		}
		err = s.Board.Accept(in.Who, in.Callsign)
	case DoReject:
		err = s.Board.Reject(in.Who, in.Callsign, in.Text)
	case DoRecall:
		err = s.Board.Recall(in.Who, in.Callsign)
	case DoReconfigure:
		if err = s.mayReconfigure(in, manager); err == nil {
			err = s.Board.Reconfigure(in.Changes)
		}
		if err == nil && s.combined() && s.busy() {
			s.find(policy.Finding{Rule: "combining", Severity: policy.Advisory, Text: "other functions were combined at local control in busy traffic"}, in.Who, s.position("tower"), "", 0)
		}
	case DoRing:
		if s.Board.Staff(in.From) != in.Who && !manager {
			return out, fmt.Errorf("%w: you do not work %s", coord.ErrNotOwner, in.From)
		}
		if s.Board.Staff(s.Board.Working(in.To)) == in.Who {
			return out, fmt.Errorf("you are working %s yourself", in.To)
		}
		out.Call, err = s.Board.Ring(in.From, in.To, in.Topic, in.Callsign, in.Text, now)
	case DoAnswer:
		err = s.Board.Answer(in.ID, in.Who, now)
	case DoHold, DoUnhold:
		err = s.Board.Hold(in.ID, in.Who, in.Kind == DoHold, now)
	case DoTalk:
		err = s.Board.Say(in.ID, in.Who, in.Text, now)
	case DoKeep:
		err = s.Board.Keep(in.ID, in.Who, now)
	case DoHangUp:
		if err = s.Board.Resolve(in.ID, in.Who, in.Outcome, in.Text, now); err == nil {
			s.resolved(in.ID)
		}
	case DoRelief:
		if s.Board.Staff(in.From) != in.Who && in.To != in.Who && !manager {
			return out, fmt.Errorf("%w: %s", coord.ErrNotOwner, in.From)
		}
		out.Relief, err = s.Board.StartRelief(in.From, in.To, s.Briefing(in.From), now)
	case DoCombine, DoSplit:
		if st := s.Board.Staff(in.From); !manager && st != in.Who && !strings.HasPrefix(st, AI) {
			return out, fmt.Errorf("%w: %s works %s", coord.ErrNotOwner, st, in.From)
		}
		if in.Kind == DoCombine {
			if !manager && s.Board.Staff(in.To) != in.Who {
				return out, fmt.Errorf("%w: %s", coord.ErrNotOwner, in.To)
			}
			out.Relief, err = s.Board.StartCombining(in.From, in.To, s.Briefing(in.From), now)
			return out, err
		}
		if p := s.Board.Positions[in.From]; p == nil || p.Into == "" {
			return out, fmt.Errorf("%w: %s is not combined with another position", coord.ErrState, in.From)
		}
		out.Relief, err = s.Board.StartRelief(in.From, cmpOr(in.To, AI+in.From), s.Briefing(in.From), now)
	case DoDropRelief:
		err = s.Board.DropRelief(in.ID)
	case DoAck:
		err = s.Board.AckRelief(in.ID, in.Item)
	case DoFinishRelief:
		err = s.Board.FinishRelief(in.ID, now)
	case DoPushControl:
		if !manager && s.Board.Staff(s.position("ground")) != in.Who {
			return out, fmt.Errorf("%w: whoever is in charge or works ground decides on pushbacks", coord.ErrNotOwner)
		}
		s.controlPushes(in.Who, in.Outcome == "on")
	case DoAmend:
		err = s.amends(in)
	case DoDigital:
		err = s.digital(in)
	case DoReroute:
		if !manager {
			return out, fmt.Errorf("%w: only an exercise does that", coord.ErrNotOwner)
		}
		err = s.rerouted(in.Callsign)
	case DoFault:
		if !manager {
			return out, fmt.Errorf("%w: only an exercise does that", coord.ErrNotOwner)
		}
		err = s.fault(in.Callsign, in.To)
	case DoSignOn:
		s.begins()
		if in.To != "" {
			err = s.takesOver(in.Who, strings.Split(in.To, ","))
		}
	case DoRunways:
		if tw := s.position("tower"); !manager && s.Board.Staff(tw) != in.Who {
			return out, fmt.Errorf("%w: whoever is in charge or works the tower chooses the runways", coord.ErrNotOwner)
		}
		err = s.decide(in)
	case DoClose, DoReopen:
		if !manager && s.Board.Staff(s.position("tower")) != in.Who && s.Board.Staff(s.position("ground")) != in.Who {
			return out, fmt.Errorf("%w: whoever is in charge or works on the field closes and opens it", coord.ErrNotOwner)
		}
		if r, _ := s.F.Runway(in.To); r != nil {
			in.To = r.ID
		} else if !slices.Contains(s.F.Taxiways(), in.To) {
			return out, fmt.Errorf("no runway or taxiway %q", in.To)
		}
		if in.Kind == DoReopen {
			in.Text = ""
		} else if in.Text == "" {
			return out, errors.New("a closure needs a reason")
		}
		s.Surf.Close(in.To, in.Text)
		s.chooseFlow()
		s.log("field."+in.Kind, s.sourceOf(in.Who), in.Who, in.To, map[string]string{"reason": in.Text})
	default:
		err = fmt.Errorf("unknown input %q", in.Kind)
	}
	return out, err
}

// Center is what the facilities around are called as the receiver of a
// handoff.
const Center = "CENTER"

// toCenter hands an aircraft to the facility that it goes to next.
func (s *Session) toCenter(in Input) error {
	if err := s.radarOnly(in.Who, in.Callsign); err != nil {
		return err
	}
	to, err := s.Air.HandOff(in.Callsign)
	if err == nil {
		s.log("handoff.offered", s.sourceOf(in.Who), in.Who, in.Callsign, map[string]string{"from": s.radarOf(in.Callsign), "to": to})
	}
	return err
}

// fromCenter takes an aircraft that another facility offers.
func (s *Session) fromCenter(in Input) error {
	if err := s.radarOnly(in.Who, in.Callsign); err != nil {
		return err
	}
	err := s.Air.Accept(in.Callsign)
	if err == nil {
		s.log("handoff.accepted", s.sourceOf(in.Who), in.Who, in.Callsign, map[string]string{"to": s.radarOf(in.Callsign)})
	}
	return err
}

func (s *Session) radarOnly(who, callsign string) error {
	if p := s.radarOf(callsign); p == "" || s.Board.Staff(p) != who {
		return fmt.Errorf("%w: that is for the radar controller", coord.ErrNotOwner)
	}
	return nil
}

// mayReconfigure lets controllers change the positions that they or nobody
// but an AI controller work.
func (s *Session) mayReconfigure(in Input, manager bool) error {
	if manager {
		return nil
	}
	for _, c := range in.Changes {
		if st := s.Board.Staff(c.Position); st != in.Who && !strings.HasPrefix(st, AI) {
			return fmt.Errorf("%w: %s works %s", coord.ErrNotOwner, st, c.Position)
		}
		if c.Staff != "" && c.Staff != in.Who && !strings.HasPrefix(c.Staff, AI) {
			return fmt.Errorf("%w: %s has to take the position themselves", coord.ErrNotOwner, c.Staff)
		}
	}
	return nil
}

// busy is more traffic on the runways than one controller should have next
// to something else.
func (s *Session) busy() bool {
	n := 0
	for _, f := range s.Flights() {
		if f.Phase == Final || f.Phase == Surface {
			n++
		}
	}
	return n >= 6
}

// Briefing prepares the position relief checklist for a position from what
// is going on.
func (s *Session) Briefing(position string) []coord.BriefItem {
	w := s.Air.Weather()
	items := []coord.BriefItem{
		{Topic: "Weather", Text: w.METAR},
		{Topic: "Runways", Text: "configuration " + s.flow},
	}
	if s.chosen != "" {
		items[1].Text += ", chosen by hand"
	}
	if a := s.Information(); a != nil {
		items[0].Text = "information " + a.Letter + ", " + w.METAR
	}
	var closed []string
	for _, n := range slices.Concat(s.pairs(), s.F.Taxiways()) {
		if why := s.Surf.Closed(n); why != "" {
			closed = append(closed, n+" ("+why+")")
		}
	}
	items = append(items, coord.BriefItem{Topic: "Closures", Text: cmpOr(strings.Join(closed, ", "), "none")})
	var comb []string
	for _, id := range s.Board.IDs() {
		if id != position && s.Board.Working(id) == position {
			comb = append(comb, id)
		}
	}
	items = append(items, coord.BriefItem{Topic: "Positions combined here", Text: cmpOr(strings.Join(comb, ", "), "none")})
	var tr []string
	for _, f := range s.Flights() {
		o := s.Board.Owners[f.Callsign]
		if o == "" || s.Board.Working(o) != position {
			continue
		}
		t := f.Callsign + " " + string(f.Phase)
		if a := s.Surf.Get(f.Callsign); a != nil {
			t = f.Callsign + " " + strings.ReplaceAll(string(a.Phase), "_", " ")
		}
		if f.Request != "" {
			t += ", waiting for " + strings.ReplaceAll(string(f.Request), "_", " ") + " since " + f.RequestAt.UTC().Format("1504")
			switch {
			case f.Crew.Number > 0:
				t += ", told number " + itoa(f.Crew.Number)
			case !f.Crew.Stood.IsZero():
				t += ", told to stand by"
			}
		}
		if !f.Approved.IsZero() {
			t += ", push approved, waiting for " + strings.TrimSuffix(strings.TrimPrefix(f.Waits, "no "), " free")
		}
		if a := s.Surf.Get(f.Callsign); a != nil && a.Phase == ground.HoldShort && a.Leg+1 < len(a.Path) {
			t += " of runway " + s.holdingFor(a)
		} else if n := len(f.Clearances); n > 0 && a != nil && a.Phase == ground.Taxiing && f.Runway != "" && f.Departure {
			t += " to runway " + f.Runway
		}
		if h := s.Board.Pending(f.Callsign); h != nil {
			t += ", handoff to " + h.To + " " + string(h.State)
		}
		tr = append(tr, t)
	}
	if slices.Contains(s.radars, s.Board.Working(position)) {
		for _, t := range s.Air.Targets() {
			if t.Ours && t.Airborne && s.sectored() && s.radarOf(t.Callsign) == position {
				tr = append(tr, fmt.Sprintf("%s %s to %s at %s", t.Callsign, t.Type, t.Dest, level(t.Altitude)))
			}
		}
	}
	items = append(items, coord.BriefItem{Topic: "Traffic", Text: cmpOr(strings.Join(tr, "; "), "none")})
	var calls []string
	for _, c := range s.Board.Calls {
		if (c.State == coord.Ringing || c.State == coord.Talking || c.State == coord.OnHold) &&
			(s.Board.Working(c.To) == position || s.Board.Working(c.From) == position) {
			calls = append(calls, fmt.Sprintf("%s to %s about %s", c.From, c.To, c.Topic))
		}
	}
	items = append(items, coord.BriefItem{Topic: "Coordination", Text: cmpOr(strings.Join(calls, "; "), "none")})
	return append(items, coord.BriefItem{Topic: "Restrictions and flow", Text: cmpOr(strings.Join(s.restrictions(), "; "), "none")})
}

// restrictions lists what holds the traffic back at present.
func (s *Session) restrictions() []string {
	var rs []string
	if s.PushControl {
		rs = append(rs, "ground approves every pushback")
	}
	if s.spaced {
		rs = append(rs, fmt.Sprintf("approach gives %d miles between arrivals", roomy))
	}
	if s.Stopped() {
		rs = append(rs, "departures need a release after "+s.stopped.callsign+" went around")
	}
	var held []string
	for _, f := range s.Flights() {
		if a := s.Surf.Get(f.Callsign); f.Managed && f.Departure && a != nil && a.Phase == ground.AtStand {
			held = append(held, f.Callsign+" to "+f.Dest+" off at "+slotText(f.Slot))
		}
	}
	if len(held) > 0 {
		rs = append(rs, "under a flow program: "+strings.Join(held, ", "))
	}
	rs = append(rs, s.flows()...)
	if s.shortTugs > 0 {
		rs = append(rs, fmt.Sprintf("%d tug out of service", s.shortTugs))
	}
	return rs
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Session) pairs() []string {
	var ps []string
	for _, r := range s.F.Runways {
		ps = append(ps, r.ID)
	}
	return ps
}

// Digest summarizes everything that matters about the state of the session.
// Two sessions with equal digests are in the same state and got there by the
// same events.
func (s *Session) Digest() string {
	h := sha256.New()
	e := json.NewEncoder(h)
	must(e.Encode(s.Now().UTC().Format(time.RFC3339)))
	for _, f := range s.Flights() {
		must(e.Encode(f))
	}
	for _, a := range s.Surf.All() {
		must(e.Encode(a))
		must(e.Encode([]float64{a.P.X, a.P.Y}))
	}
	for _, c := range s.Cockpits() {
		must(e.Encode(c))
	}
	must(e.Encode(s.Deviations))
	must(e.Encode(s.Board))
	must(e.Encode(s.Air.Targets()))
	must(e.Encode(s.Log.Digest()))
	return hex.EncodeToString(h.Sum(nil))
}

// Metrics returns the counters.
func (s *Session) Metrics() *Metrics { return &s.metrics }

// Flow returns the runway configuration in use.
func (s *Session) Flow() string { return s.flow }

// Replay runs a new session through recorded inputs until a tick. watch, if
// not nil, is called after every tick and stops the replay by returning
// false.
func Replay(cfg Config, inputs []Input, until int, watch func(*Session) bool) (*Session, error) {
	s, err := New(cfg)
	if err != nil {
		return nil, err
	}
	s.advance(inputs, until, watch)
	return s, nil
}

// Continue goes on with recorded inputs until a tick. The session must have
// come from the same recording.
func (s *Session) Continue(inputs []Input, until int) { s.advance(inputs, until, nil) }

func (s *Session) advance(inputs []Input, until int, watch func(*Session) bool) {
	i := min(len(s.Inputs), len(inputs)) // those before have been carried out
	for {
		for ; i < len(inputs) && inputs[i].Tick <= s.metrics.Ticks; i++ {
			_, _ = s.Do(inputs[i]) // refusals repeat as well
		}
		if s.metrics.Ticks >= until {
			return
		}
		s.Step()
		if watch != nil && !watch(s) {
			return
		}
	}
}
