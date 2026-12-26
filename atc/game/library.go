package game

import (
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/policy"
)

// The library finds what there is on file for a question in words: rules, and
// what the instructors say in their lessons. A word counts for more the fewer
// texts have it, and a text is as good as the share of the question that it
// covers. Nothing here is made up: what is not covered is not answered.

// The shares of a question from which a text answers it, and from which it is
// worth a look.
const (
	answers = 0.52
	near    = 0.25
)

// passage is something that an instructor says in a lesson.
type passage struct {
	Module string
	Text   string
	Rules  []string
	words  map[string]float64
}

var plainWords = strings.Fields("the and for what when how why does should with this that from are was can you your have has who which where about into tell give show explain mean did not but they them there then than its out get got will would could want need know way kind sort use used say said make our here aircraft airplane plane happens happen between two")

// same are words for the same thing.
var same = map[string]string{"squawk": "beacon", "transponder": "beacon", "code": "beacon", "apart": "separation", "separat": "separation", "distance": "separation", "spacing": "separation", "initial": "first", "wrong": "incorrect", "error": "incorrect", "mistake": "incorrect", "readback": "readback", "repeat": "readback", "takeoff": "departure", "depart": "departure", "arrival": "arrival", "arriv": "arrival", "land": "landing", "pdc": "digital", "datalink": "digital", "letter": "atis", "handoff": "handoff", "transfer": "handoff", "height": "altitude", "identify": "identification", "identifi": "identification", "taxiing": "taxi", "turbulence": "wake", "runway": "runway"}

// keys are the words of a text that say what it is about.
func keys(text string) []string {
	text = strings.NewReplacer("read back", "readback", "data link", "datalink", "hand off", "handoff", "take off", "takeoff", "hot spot", "hotspot").Replace(strings.ToLower(text))
	var out []string
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
		if len(w) < 3 || slices.Contains(plainWords, w) {
			continue
		}
		if s := same[w]; s != "" {
			w = s
		} else {
			for _, end := range []string{"ing", "ed", "es", "s", "e"} {
				if s := strings.TrimSuffix(w, end); s != w && len(s) > 2 {
					w = s
					break
				}
			}
			if s := same[w]; s != "" {
				w = s
			}
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// weigh notes the words of a text, those of its title above the rest.
func weigh(into map[string]float64, text string, by float64) {
	for _, k := range keys(text) {
		into[k] = max(into[k], by)
	}
}

var lessons = sync.OnceValue(func() (ps []passage) {
	for i := range academy.The.Modules {
		m := &academy.The.Modules[i]
		for _, s := range m.Steps {
			p := passage{Module: m.ID, Text: s.Say, words: map[string]float64{}}
			for _, a := range s.Do {
				if a.Tool == "show_reference_card" && a.Args["rule"] != "" {
					p.Rules = append(p.Rules, a.Args["rule"])
				}
			}
			weigh(p.words, s.Say, 1)
			weigh(p.words, m.Title, 0.5)
			ps = append(ps, p)
		}
	}
	return ps
})

// find puts the texts in order of how much of a query they cover, with that
// share. rare is how much each word of the query counts.
func rank(query []string, texts []map[string]float64) (order []int, share []float64) {
	rare, all := map[string]float64{}, 0.0
	for _, k := range query {
		n := 0
		for _, t := range texts {
			if t[k] > 0 {
				n++
			}
		}
		rare[k] = math.Log(float64(len(texts)+1)/float64(n+1)) + 0.3
		all += rare[k]
	}
	share = make([]float64, len(texts))
	for i, t := range texts {
		for _, k := range query {
			share[i] += rare[k] * t[k] / max(all, 1e-9)
		}
		order = append(order, i)
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case share[a] > share[b]:
			return -1
		case share[a] < share[b]:
			return 1
		}
		return 0
	})
	return order, share
}

// Found is a rule with the share of a question that it covers.
type Found struct {
	policy.Rule
	Share float64
}

// Lookup finds rules for a question in words. Those that do not apply at the
// facility or the time are left out.
func Lookup(query string, mode policy.Mode, facility string, at time.Time) []policy.Rule {
	var rs []policy.Rule
	for _, f := range Find(query, mode, facility, at) {
		rs = append(rs, f.Rule)
	}
	return rs
}

// Find is Lookup with how good each of them is.
func Find(query string, mode policy.Mode, facility string, at time.Time) []Found {
	var rs []policy.Rule
	var texts []map[string]float64
	for _, r := range policy.Search("", "", "", mode) {
		if o := policy.SourceOf(r); o != nil && facility != "" && len(o.Facilities) > 0 && !slices.Contains(o.Facilities, facility) {
			continue
		}
		as, ok, _ := r.On(at)
		if !ok {
			continue
		}
		w := map[string]float64{}
		weigh(w, as.Summary, 0.8)
		weigh(w, strings.Join(r.Topics, " "), 0.9)
		weigh(w, as.Title+" "+strings.ReplaceAll(r.ID, "-", " "), 1.1)
		rs, texts = append(rs, r), append(texts, w)
	}
	order, share := rank(keys(query), texts)
	var out []Found
	for _, i := range order[:min(5, len(order))] {
		if share[i] >= near {
			out = append(out, Found{rs[i], share[i]})
		}
	}
	return out
}

// taught finds what is said in the lessons about a question, first in the one
// that is going on.
func taught(query, module string) (ps []passage, best float64) {
	var texts []map[string]float64
	all := lessons()
	for _, p := range all {
		texts = append(texts, p.words)
	}
	order, share := rank(keys(query), texts)
	for i, p := range all {
		if p.Module == module {
			share[i] *= 1.15
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if share[a] > share[b] {
			return -1
		} else if share[a] < share[b] {
			return 1
		}
		return 0
	})
	for _, i := range order[:min(3, len(order))] {
		if share[i] >= near {
			ps = append(ps, all[i])
		}
	}
	if len(order) > 0 {
		best = share[order[0]]
	}
	return ps, best
}

// apart is a passage of a lesson without a first sentence that points at
// something on the screen, which makes no sense away from there.
func apart(text string) string {
	first, rest, ok := strings.Cut(text, ". ")
	if ok && len(rest) > 40 && slices.Contains([]string{"This", "Here", "Up", "And", "Now", "There", "Look"}, strings.Fields(first)[0]) {
		return rest
	}
	return text
}
