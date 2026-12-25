package engine

import (
	"fmt"
	"regexp"

	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/order"
	"github.com/mmp/vice/atc/radio"
)

// ATIS is one version of the recorded information that crews listen to before
// they call. A version is never changed: another observation, other runways or
// a closure make a new one with the next letter (7110.65 2-9-2).
type ATIS struct {
	Letter   string    `json:"letter"`
	At       time.Time `json:"at"`       // when it was recorded
	Observed time.Time `json:"observed"` // when the weather was
	Weather  Weather   `json:"weather"`
	Landing  []string  `json:"landing"`
	Leaving  []string  `json:"departing"`
	Approach string    `json:"approach"` // visual or instrument
	Notices  []string  `json:"notices,omitempty"`
	Why      string    `json:"why"` // it was made
	Text     string    `json:"text"`
	Made     bool      `json:"made_up,omitempty"` // no observation exists for the time
}

// Information returns the ATIS on the air, or nil at a facility without one.
func (s *Session) Information() *ATIS {
	if len(s.Broadcasts) == 0 {
		return nil
	}
	return &s.Broadcasts[len(s.Broadcasts)-1]
}

// information records a new version when something in it has changed.
func (s *Session) information() {
	if len(s.F.Runways) == 0 {
		return
	}
	w := s.Air.Weather()
	n := ATIS{At: s.Now(), Observed: w.Observed, Weather: w, Made: w.Fallback, Approach: "visual"}
	if n.Observed.IsZero() {
		n.Observed = s.Now().Truncate(time.Hour)
	}
	if w.CeilingFt > 0 && w.CeilingFt < 3000 || w.Visibility > 0 && w.Visibility < 5 {
		n.Approach = "instrument"
	}
	if s.landing != "" {
		n.Landing = strings.Split(s.landing, ",")
	}
	for _, fl := range s.F.Flows {
		if fl.ID == s.flow {
			n.Leaving = s.open(fl.Departures)
		}
	}
	for _, r := range s.F.Runways {
		if why := s.Surf.Closed(r.ID); why != "" {
			n.Notices = append(n.Notices, "runway "+r.ID+" closed")
		}
	}
	for _, tw := range s.F.Taxiways() {
		if s.Surf.Closed(tw) != "" {
			n.Notices = append(n.Notices, "taxiway "+tw+" closed")
		}
	}
	slices.Sort(n.Notices)
	if w.WindKnots >= 25 || w.Gust >= 30 {
		n.Notices = append(n.Notices, "strong surface winds")
	}
	switch old := s.Information(); {
	case old == nil:
		n.Why, n.Letter = "first", string(rune('A'+s.stable(s.F.ID, "atis")%26))
	default:
		switch {
		case !slices.Equal(old.Landing, n.Landing) || !slices.Equal(old.Leaving, n.Leaving):
			n.Why = "runways"
		case !slices.Equal(old.Notices, n.Notices):
			n.Why = "airport conditions"
		case !w.Fallback && old.Weather.METAR != w.METAR:
			n.Why = "weather"
		default:
			return
		}
		n.Letter = string(rune('A' + (old.Letter[0]-'A'+1)%26))
	}
	n.Text = s.reads(n)
	s.Broadcasts = append(s.Broadcasts, n)
	s.log("atis.recorded", event.SourceSystem, "", s.F.ID, map[string]string{"letter": n.Letter, "why": n.Why, "text": n.Text})
}

// reads is a version as it is spoken, in the order of 7110.65 2-9-3.
func (s *Session) reads(n ATIS) string {
	w, name := n.Weather, strings.TrimSuffix(s.F.Name, " Airport")
	if p := s.F.PositionOf("tower"); p != nil {
		name = strings.TrimSuffix(p.RadioName, " Tower")
	}
	ps := []string{name + " airport information " + order.Spell(n.Letter), n.Observed.UTC().Format("1504") + " zulu"}
	if n.Made {
		ps = append(ps, "weather observation not available, wind calm")
	} else {
		ps = append(ps, "wind "+w.Spoken(s.F.MagVarWest))
		if w.Visibility > 5 && (w.CeilingFt == 0 || w.CeilingFt > 5000) {
			ps = append(ps, "the weather is better than five thousand and five")
		} else {
			ps = append(ps, "visibility "+strings.TrimSuffix(strconv.FormatFloat(w.Visibility, 'f', -1, 64), ".0"))
			if w.CeilingFt > 0 {
				ps = append(ps, fmt.Sprintf("ceiling %d", w.CeilingFt))
			}
		}
		if w.Temperature != nil {
			ps = append(ps, "temperature "+strconv.Itoa(*w.Temperature))
		}
		if w.Dewpoint != nil {
			ps = append(ps, "dew point "+strconv.Itoa(*w.Dewpoint))
		}
	}
	ps = append(ps, "altimeter "+w.Setting())
	if len(n.Landing) > 0 {
		ps = append(ps, n.Approach+" approaches in use", "landing runway "+strings.Join(n.Landing, " and runway "))
	}
	if len(n.Leaving) > 0 {
		ps = append(ps, "departing runway "+strings.Join(n.Leaving, " and runway "))
	}
	ps = append(ps, n.Notices...)
	return strings.Join(ps, ", ") + ", advise on initial contact you have information " + order.Spell(n.Letter)
}

// Setting is the altimeter setting as it is written, such as 30.12.
func (w Weather) Setting() string {
	if w.Altimeter == 0 {
		return "29.92"
	}
	return fmt.Sprintf("%.2f", w.Altimeter)
}

// tunesIn has a crew tune to the ATIS: before its first call, and again now and
// then if the letter has changed since. Not every crew notices that it has.
func (s *Session) tunesIn(f *Flight) {
	now := s.Information()
	if now == nil {
		return
	}
	c := &f.Crew
	switch {
	case c.ATIS == "":
		if v := s.view(f); !v.Ready && !v.Copies && v.Phase != "final" {
			return
		}
		// Somebody who listened a few minutes ago may have the one before.
		if n := len(s.Broadcasts); n > 1 && s.Now().Sub(now.At) < time.Duration(1+s.stable(f.Callsign, "atis")%4)*time.Minute {
			now = &s.Broadcasts[n-2]
		}
		if s.Cfg.ErrorRate > 0 && s.of(f.Callsign, "no atis") < 0.02*s.Cfg.ErrorRate {
			c.ATIS = "none"
			return
		}
	case f.getting != "" && s.Now().After(f.gets):
		c.ATIS, f.getting = order.Spell(f.getting), ""
		return
	case f.getting != "" || c.ATIS == order.Spell(now.Letter):
		return
	default:
		again := time.Duration(4+20*s.of(f.Callsign, "listens again")) * time.Minute
		if s.Now().Sub(now.At) < again || f.Phase == Final {
			return
		}
	}
	c.ATIS = order.Spell(now.Letter)
}

// informs reports which information a controller should give a crew: nil if it
// has said on the radio that it has the current one, or has been told.
func (s *Session) informs(f *Flight) *order.Order {
	now := s.Information()
	if now == nil || f.HasATIS == now.Letter || f.HasATIS == "" && f.Crew.Asks == 0 && f.Request == "" {
		return nil
	}
	return &order.Order{Kind: order.Information, Text: now.Letter, Altimeter: now.Weather.Setting()}
}

// ownLetter puts the letter of the recording that a crew in the air has
// listened to in the place of the one that the airborne simulation gives it.
// Who listened just before a new one came has the one before.
func (s *Session) ownLetter(callsign, text string) string {
	n := len(s.Broadcasts)
	if n == 0 {
		return text
	}
	now := s.Broadcasts[n-1]
	if n > 1 && s.Now().Sub(now.At) < time.Duration(3+12*s.of(callsign, "listened"))*time.Minute {
		now = s.Broadcasts[n-2]
	}
	return airLetter.ReplaceAllString(text, "information "+order.Spell(now.Letter))
}

var airLetter = regexp.MustCompile(`\binformation [A-Z]\b`)

// instructed has a crew take in that another letter is current. It listens to it
// when there is a minute.
func (s *Session) instructed(f *Flight, o order.Order) {
	if o.Text == "" {
		return
	}
	f.HasATIS, f.Crew.SaidATIS = o.Text, order.Spell(o.Text)
	if f.Crew.ATIS != order.Spell(o.Text) {
		f.getting, f.gets = o.Text, s.Now().Add(time.Duration(35+s.stable(f.Callsign, "gets")%50)*time.Second)
	}
}

// saidATIS notes the letter a crew gave on the radio, which is all that a
// controller knows of what it has listened to.
func (s *Session) saidATIS(f *Flight, t radio.Transmission) {
	_, l, ok := strings.Cut(t.Text, "information ")
	if !ok {
		return
	}
	l, _, _ = strings.Cut(l, " ")
	for i := range 26 {
		if letter := string(rune('A' + i)); order.Spell(letter) == strings.Trim(l, ",.") {
			f.HasATIS = letter
		}
	}
}
