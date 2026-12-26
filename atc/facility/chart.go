package facility

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	atcres "github.com/mmp/vice/resources/atc"
)

// Chart is a page of the FAA's terminal procedures, as a picture and with the
// place of every word on it.
type Chart struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	File   string `json:"file"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Source string `json:"source"`
	SHA256 string `json:"source_sha256"`
	Words  []Word `json:"words"`
}

// Word is a word and its box, in shares of the width and height.
type Word struct {
	Text       string
	X, Y, W, H float64
}

func (w *Word) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&w.Text, &w.X, &w.Y, &w.W, &w.H})
}

// Charts are those of an airport for one cycle.
type Charts struct {
	Airport   string  `json:"airport"`
	Cycle     string  `json:"cycle"`
	Effective string  `json:"effective"`
	Until     string  `json:"until"`
	Publisher string  `json:"publisher"`
	License   string  `json:"license"`
	Charts    []Chart `json:"charts"`
}

var charts sync.Map // by facility

// ChartsOf returns the charts of a facility, or nil.
func ChartsOf(id string) *Charts {
	id = strings.ToLower(id)
	if c, ok := charts.Load(id); ok {
		return c.(*Charts)
	}
	var c *Charts
	if b, err := atcres.FS.ReadFile("charts/" + id + "/index.json"); err == nil {
		c = &Charts{}
		if err := json.Unmarshal(b, c); err != nil {
			panic(err)
		}
	}
	charts.Store(id, c)
	return c
}

// Picture returns the picture of a chart.
func (c *Charts) Picture(id string) ([]byte, error) {
	x := c.Get(id)
	if x == nil {
		return nil, fmt.Errorf("no chart %q", id)
	}
	return atcres.FS.ReadFile("charts/" + strings.ToLower(c.Airport) + "/" + x.File)
}

// All lists the charts there are.
func (c *Charts) All() []Chart {
	if c == nil {
		return nil
	}
	return c.Charts
}

// Get finds a chart by its ID.
func (c *Charts) Get(id string) *Chart {
	if c == nil {
		return nil
	}
	if i := slices.IndexFunc(c.Charts, func(x Chart) bool { return strings.EqualFold(x.ID, id) }); i >= 0 {
		return &c.Charts[i]
	}
	return nil
}

// numbers as they are said
var said = strings.NewReplacer("one", "1", "two", "2", "three", "3", "four", "4", "five", "5", "six", "6", "seven", "7", "eight", "8", "nine", "9", "niner", "9", "left", "L", "right", "R")

// Find looks a chart up by its ID, the name of a procedure in a flight plan,
// or words of its title.
func (c *Charts) Find(query string) *Chart {
	if c == nil {
		return nil
	}
	if x := c.Get(query); x != nil {
		return x
	}
	q := strings.Fields(strings.ToLower(query))
	best, n := (*Chart)(nil), 0
	for i := range c.Charts {
		x := &c.Charts[i]
		t := " " + strings.ToLower(x.Title+" "+x.ID+" "+said.Replace(strings.ToLower(x.Title))) + " "
		m := 0
		for _, w := range q {
			switch {
			case len(w) < 2 || slices.Contains([]string{"the", "chart", "for", "departure", "arrival", "runway", "approach", "show", "me"}, w):
			case strings.Contains(t, " "+w) || strings.Contains(t, " "+strings.TrimRight(w, "0123456789")) && len(w) > 4:
				m += 2
			}
			if len(w) > 2 && strings.Contains(t, w) {
				m++
			}
		}
		if m > n {
			best, n = x, m
		}
	}
	if n < 2 {
		return nil
	}
	return best
}

// Where finds words on a chart, the nth time that they stand there together,
// from 1, and returns the box around them.
func (c *Chart) Where(text string, nth int) (Word, bool) {
	want := strings.Fields(text)
	if len(want) == 0 {
		return Word{}, false
	}
	for i := range c.Words {
		ok := i+len(want) <= len(c.Words)
		for k := 0; ok && k < len(want); k++ {
			ok = strings.EqualFold(c.Words[i+k].Text, want[k])
		}
		if !ok {
			continue
		}
		if nth--; nth > 0 {
			continue
		}
		b := c.Words[i]
		x, y := b.X+b.W, b.Y+b.H
		for _, w := range c.Words[i+1 : i+len(want)] {
			b.X, b.Y = min(b.X, w.X), min(b.Y, w.Y)
			x, y = max(x, w.X+w.W), max(y, w.Y+w.H)
		}
		b.Text, b.W, b.H = text, x-b.X, y-b.Y
		return b, true
	}
	return Word{}, false
}
