package world

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Trouble is something that slows traffic down for a while. Its severity is
// 1 for delays, 2 for long ones and 3 for airports that are closed.
type Trouble struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"` // weather, observed, staffing, equipment
	Text     string    `json:"text"`
	Airport  string    `json:"airport,omitempty"` // only this one
	Lat      float64   `json:"lat,omitempty"`     // or all within a radius
	Lon      float64   `json:"lon,omitempty"`
	Radius   float64   `json:"radius_nm,omitempty"`
	Airline  string    `json:"airline,omitempty"` // or all flights of one airline
	Major    bool      `json:"major,omitempty"`   // news for the whole country
	Severity int       `json:"severity"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Event    uint64    `json:"event,omitempty"` // that says it began
	Over     bool      `json:"over,omitempty"`
}

func (w *World) covers(t *Trouble, airport string) bool {
	if t.Airline != "" {
		return false
	}
	if t.Airport != "" {
		return t.Airport == airport
	}
	a := w.Net.Airports[airport]
	return miles(t.Lat, t.Lon, a.Lat, a.Lon) <= t.Radius
}

// severity is how much trouble an airport is in, and the event that says so.
func (w *World) severity(airport string) (int, uint64) {
	s, cause := 0, uint64(0)
	for _, t := range w.Troubles {
		if t.Event == 0 || t.Over || t.Severity <= s || !w.covers(t, airport) {
			continue
		}
		if t.Kind == "weather" && w.Net.Observed != nil {
			if _, _, ok := w.Net.Observed(airport, w.Now); ok {
				continue // it is known what the weather was
			}
		}
		s, cause = t.Severity, t.Event
	}
	return s, cause
}

// weather makes up the day's weather systems and other trouble.
func (w *World) weather() {
	if w.Quiet {
		return
	}
	r := w.rand("weather", w.Now.Unix())
	ids := sorted(w.Net.Airports)
	kinds := []string{"thunderstorms", "low ceilings", "strong wind"}
	switch w.Now.Month() {
	case time.December, time.January, time.February:
		kinds = []string{"snow", "low ceilings", "freezing rain", "strong wind"}
	case time.June, time.July, time.August:
		kinds = []string{"thunderstorms", "thunderstorms", "haze", "low ceilings"}
	}
	add := func(t *Trouble) {
		t.ID = fmt.Sprintf("TRB-%s-%d", w.Now.Format("060102"), len(w.Troubles)+1)
		w.Troubles = append(w.Troubles, t)
	}
	for range 1 + r.IntN(3) {
		a := w.Net.Airports[ids[r.IntN(len(ids))]]
		kind := kinds[r.IntN(len(kinds))]
		sev := 1 + r.IntN(2)
		if r.IntN(9) == 0 {
			sev = 3
		}
		from := w.Now.Add(time.Duration(r.IntN(20*60)) * time.Minute)
		hours := 3 + r.IntN(9)
		if sev == 3 {
			hours = 2 + r.IntN(4)
		}
		add(&Trouble{Kind: "weather", Text: kind + " around " + a.Name, Lat: a.Lat + r.Float64()*2 - 1, Lon: a.Lon + r.Float64()*2 - 1,
			Radius: float64(60 + r.IntN(220)), Severity: sev, From: from, To: from.Add(time.Duration(hours) * time.Hour)})
	}
	if r.IntN(3) == 0 {
		a := w.Net.Airports[ids[r.IntN(len(ids))]]
		from := w.Now.Add(time.Duration(180+r.IntN(15*60)) * time.Minute)
		add(&Trouble{Kind: "staffing", Airport: a.ID, Text: "short staffing at the " + a.Name + " facility", Severity: 1, From: from,
			To: from.Add(time.Duration(3+r.IntN(5)) * time.Hour)})
	}
	if r.IntN(6) == 0 {
		a := w.Net.Airports[ids[r.IntN(len(ids))]]
		from := w.Now.Add(time.Duration(120+r.IntN(17*60)) * time.Minute)
		what := []string{"a radar outage", "a radio outage", "an approach aid out of service"}[r.IntN(3)]
		add(&Trouble{Kind: "equipment", Airport: a.ID, Text: what + " at " + a.Name, Severity: 1 + r.IntN(2), From: from,
			To: from.Add(time.Duration(40+r.IntN(200)) * time.Minute)})
	}
}

// trouble begins and ends troubles as their time comes.
func (w *World) trouble() {
	if w.Now.Minute() == 0 && w.Net.Observed != nil {
		w.observe()
	}
	for _, t := range w.Troubles {
		data := func() map[string]string {
			return map[string]string{"kind": t.Kind, "text": t.Text, "severity": fmt.Sprint(t.Severity), "until": t.To.UTC().Format("15:04Z")}
		}
		if t.Event == 0 && !t.From.After(w.Now) {
			t.Event = w.log("trouble.began", t.ID, data()).Seq
			if (t.Major || t.Airport == w.Net.Home || t.Severity >= 2 && w.tally(t, w.Now, t.To).legs > 0) && w.worth(t) {
				w.post(headline(t), w.begins(t), w.scope(t), t.Event)
			}
		}
		// A trouble that takes most of a day is reported on once more.
		if t.Event != 0 && !t.Over && t.Severity >= 2 && t.To.Sub(t.From) >= 8*time.Hour && w.Now.Equal(t.From.Add(t.To.Sub(t.From)/2).Truncate(Tick)) && w.followed(t) && w.tally(t, t.From, w.Now).legs > 0 {
			w.post("Update: "+t.Text, w.goesOn(t), w.scope(t), t.Event)
		}
		if t.Event != 0 && !t.Over && !t.To.After(w.Now) {
			t.Over = true
			w.log("trouble.ended", t.ID, data(), t.Event)
			if t.Major || t.Severity >= 2 {
				w.after(t)
			}
		}
	}
}

// observe turns the recorded weather at the home airport into trouble.
func (w *World) observe() {
	home := w.Net.Home
	sev, text, ok := w.Net.Observed(home, w.Now)
	if !ok {
		return
	}
	i := slices.IndexFunc(w.Troubles, func(t *Trouble) bool { return t.Kind == "observed" && !t.Over })
	if i >= 0 && w.Troubles[i].Severity == sev {
		w.Troubles[i].To = w.Now.Add(2 * time.Hour)
		return
	}
	if i >= 0 {
		w.Troubles[i].To = w.Now
	}
	if sev > 0 {
		w.Troubles = append(w.Troubles, &Trouble{ID: "OBS-" + w.Now.Format("0601021504"), Kind: "observed", Airport: home, Text: text, Severity: sev,
			From: w.Now, To: w.Now.Add(2 * time.Hour)})
	}
}

func (w *World) scope(t *Trouble) string {
	if w.covers(t, w.Net.Home) {
		return "local"
	}
	return "national"
}

// headline says what an article about a trouble is about.
func headline(t *Trouble) string {
	what := map[int]string{1: "some delays", 2: "long delays", 3: "traffic stopped"}[t.Severity]
	if t.Airline != "" && t.Severity == 3 {
		what = "its flights held"
	}
	return strings.ToUpper(t.Text[:1]) + t.Text[1:] + ": " + what
}

// Rate is the severity of an observation by ceiling, visibility and wind.
func Rate(ceiling int, visibility float64, wind, gust int) (int, string) {
	switch {
	case ceiling < 200 || visibility < 0.5:
		return 3, "ceiling and visibility below minimums"
	case math.Max(float64(wind), float64(gust)) >= 45:
		return 3, "wind above limits"
	case ceiling < 600 || visibility < 2:
		return 2, "low ceiling and visibility"
	case ceiling < 1000 || visibility < 3 || gust >= 30:
		return 1, "marginal weather"
	}
	return 0, ""
}
