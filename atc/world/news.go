package world

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Item is an entry of the bulletin. Everything in it comes from events, which
// Sources lists.
type Item struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Scope     string    `json:"scope"` // local or national
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Sources   []uint64  `json:"sources"`
	Simulated bool      `json:"simulated"` // always; it is shown with the item
	Read      bool      `json:"read,omitempty"`
}

func (w *World) post(title, text, scope string, sources ...uint64) {
	n := 1
	if k := len(w.Bulletin); k > 0 {
		fmt.Sscanf(w.Bulletin[k-1].ID, "NEWS-%d", &n)
		n++
	}
	w.Bulletin = append(w.Bulletin, &Item{ID: fmt.Sprintf("NEWS-%d", n), At: w.Now, Scope: scope, Title: title, Text: text, Sources: sources, Simulated: true})
	if len(w.Bulletin) > 200 {
		w.Bulletin = w.Bulletin[len(w.Bulletin)-200:]
	}
}

// Stats sums up the schedule over a period.
type Stats struct {
	Flown     int     `json:"flown"`
	Late      int     `json:"late"` // 15 minutes or more
	Cancelled int     `json:"cancelled"`
	Diverted  int     `json:"diverted"`
	OnTime    float64 `json:"on_time"` // share of those flown
}

// Stats counts the legs that ended in a period, all of them or those of one
// airport.
func (w *World) Stats(from, to time.Time, airport string) Stats {
	var s Stats
	for _, l := range w.Legs {
		if airport != "" && l.From != airport && l.To != airport {
			continue
		}
		at := l.EstIn
		if l.Status == Cancelled {
			at = l.SchedOut
		}
		if !l.done() || at.Before(from) || !at.Before(to) {
			continue
		}
		if l.Status == Cancelled {
			s.Cancelled++
			continue
		}
		s.Flown++
		if l.Diverted != "" {
			s.Diverted++
		}
		if l.Delay() >= 15*time.Minute {
			s.Late++
		}
	}
	if s.Flown > 0 {
		s.OnTime = math.Round(float64(s.Flown-s.Late)/float64(s.Flown)*1000) / 1000
	}
	return s
}

// hourly publishes the daily summary at noon UTC.
func (w *World) hourly() {
	if w.Now.Hour() != 12 || len(w.Days) < 2 {
		return
	}
	from := w.Now.Add(-24 * time.Hour)
	all, home := w.Stats(from, w.Now, ""), w.Stats(from, w.Now, w.Net.Home)
	src := []uint64{}
	worst := ""
	sev := 0
	for _, t := range w.Troubles {
		if t.Event != 0 && t.To.After(from) {
			src = append(src, t.Event)
			if t.Severity > sev {
				worst, sev = t.Text, t.Severity
			}
		}
	}
	e := w.log("bulletin.daily", "", map[string]string{"flown": fmt.Sprint(all.Flown), "late": fmt.Sprint(all.Late), "cancelled": fmt.Sprint(all.Cancelled),
		"diverted": fmt.Sprint(all.Diverted)}, src...)
	text := fmt.Sprintf("In the last 24 hours the simulated airlines flew %d flights, %.0f%% of them on time. %d were cancelled and %d diverted.",
		all.Flown, all.OnTime*100, all.Cancelled, all.Diverted)
	if worst != "" {
		text += " The biggest cause of delay was " + worst + "."
	}
	text += fmt.Sprintf(" %s handled %d flights, %.0f%% on time.", w.Net.Airports[w.Net.Home].Name, home.Flown, home.OnTime*100)
	w.post("National summary for "+from.Format("January 2"), text, "national", append([]uint64{e.Seq}, src...)...)
}

// Mark sets items read or unread.
func (w *World) Mark(read bool, ids ...string) {
	for _, it := range w.Bulletin {
		if slices.Contains(ids, it.ID) {
			it.Read = read
		}
	}
}

// Summary tells what went on while nobody was there.
type Summary struct {
	Asked     time.Duration `json:"asked"`
	Processed time.Duration `json:"processed"`
	Capped    bool          `json:"capped"`
	From      time.Time     `json:"from"`
	To        time.Time     `json:"to"`
	Stats     Stats         `json:"stats"`
	Home      Stats         `json:"home"`
	Items     []*Item       `json:"items"`
	Text      string        `json:"text"`
}

// DefaultCap is how much of an absence the world goes on for.
const DefaultCap = 24 * time.Hour

// CatchUp runs the world for the time somebody was away, but not for longer
// than limit; beyond that it stood still. Nothing in it is held against the
// player.
func (w *World) CatchUp(away, limit time.Duration) Summary {
	if limit <= 0 {
		limit = DefaultCap
	}
	s := Summary{Asked: max(0, away), From: w.Now}
	s.Processed = min(s.Asked, limit).Truncate(Tick)
	s.Capped = s.Asked > limit
	head := w.Log.Next()
	w.Advance(w.Now.Add(s.Processed))
	s.To = w.Now
	s.Stats, s.Home = w.Stats(s.From, s.To, ""), w.Stats(s.From, s.To, w.Net.Home)
	for _, it := range w.Bulletin {
		if it.At.After(s.From) {
			s.Items = append(s.Items, it)
		}
	}
	s.Text = fmt.Sprintf("While you were away %s of simulated time went by: %d flights flew, %d were cancelled.", hours(s.Processed), s.Stats.Flown, s.Stats.Cancelled)
	if s.Capped {
		s.Text += fmt.Sprintf(" You were gone for %s; the world paused after %s. Your record is not affected.", hours(s.Asked), hours(limit))
	}
	w.log("world.caught_up", "", map[string]string{"asked": hours(s.Asked), "processed": hours(s.Processed)}, func() []uint64 {
		if n := w.Log.Next(); n > head {
			return []uint64{n - 1}
		}
		return nil
	}()...)
	return s
}

func hours(d time.Duration) string { return fmt.Sprintf("%.4g h", d.Hours()) }
