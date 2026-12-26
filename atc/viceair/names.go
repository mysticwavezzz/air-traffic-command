package viceair

import (
	"slices"
	"strings"
	"unicode"

	"github.com/mmp/vice/aviation/db"
	"github.com/mmp/vice/math"
	"github.com/mmp/vice/speech"
)

// A controller may name any fix that is near, not only those on an aircraft's
// route. Speech is matched loosely against the few on the route; a name from
// everywhere around has to be said exactly, or one airport too many would be
// heard into a mumble.

const nameable = 150 // nautical miles; the crews do not go direct to anything farther

type place struct {
	id    string
	words []string
	at    math.Point2LL
}

func plainWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

var phonetic = strings.Fields("alpha bravo charlie delta echo foxtrot golf hotel india juliett kilo lima mike november oscar papa quebec romeo sierra tango uniform victor whiskey xray yankee zulu")

// spelledOut is an identifier letter by letter, as one says it that nobody
// knows how to pronounce.
func spelledOut(id string) []string {
	var ws []string
	for _, r := range strings.ToLower(id) {
		if r < 'a' || r > 'z' {
			return nil
		}
		ws = append(ws, phonetic[r-'a'])
	}
	return ws
}

// places are the fixes around the facility by the first word of their names.
func (a *Air) places() map[string][]place {
	if a.named != nil {
		return a.named
	}
	a.named = map[string][]place{}
	ap, ok := db.DB.Airports[a.airport]
	if !ok {
		return a.named
	}
	add := func(id string, at math.Point2LL, names ...[]string) {
		if math.NMDistance2LL(ap.Location, at) > 3*nameable { // a center's sectors are large
			return
		}
		for _, ws := range names {
			if len(ws) > 0 {
				a.named[ws[0]] = append(a.named[ws[0]], place{id, ws, at})
			}
		}
	}
	for id, n := range db.DB.Navaids {
		if len(id) == 3 {
			add(id, n.Location, plainWords(n.Name), plainWords(speech.GetFixTelephony(id)), spelledOut(id))
		}
	}
	for id, f := range db.DB.Fixes {
		if len(id) == 5 && !f.CNF {
			add(id, f.Location, plainWords(speech.GetFixTelephony(id)), []string{strings.ToLower(id)}, spelledOut(id))
		}
	}
	return a.named
}

// namedNear returns the fixes that are named in a transmission and that an
// aircraft at p can go to. Two of the same name are told apart by which is
// nearer, if one is much nearer.
func (a *Air) namedNear(text string, p math.Point2LL) []string {
	ws := plainWords(strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(text), "x-ray", "xray"), "juliet ", "juliett "))
	at := slices.IndexFunc(ws, func(w string) bool { return w == "direct" || w == "cross" || w == "hold" || w == "proceed" })
	if at < 0 {
		return nil
	}
	var out []string
	for i := at; i < len(ws); i++ {
		best, second := place{}, float32(nameable)
		dist, long := float32(nameable), 0
		for _, x := range a.places()[ws[i]] {
			if i+len(x.words) > len(ws) || !slices.Equal(ws[i:i+len(x.words)], x.words) || len(x.words) < long {
				continue
			}
			d := math.NMDistance2LL(p, x.at)
			if len(x.words) > long {
				best, dist, second, long = place{}, nameable, nameable, len(x.words)
			}
			if x.id == best.id {
				continue
			}
			if d < dist {
				best, dist, second = x, d, dist
			} else {
				second = min(second, d)
			}
		}
		if best.id != "" && (second >= nameable || second > 2*dist) {
			out = append(out, best.id)
			i += len(best.words) - 1
		}
	}
	return out
}
