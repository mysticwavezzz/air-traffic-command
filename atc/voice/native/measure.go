//go:build cgo

package native

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/voice"
)

// Alternatives are other ways to write a name for the voices, tried when it is
// not understood as it is.
var Alternatives = map[string][]string{
	"brickyard": {"brick yard", "Brick-yard"}, "endeavor": {"endeavour", "en-devver", "indever"}, "allegiant": {"allegient", "uh-leejent"},
	"jazz": {"jaz", "Jazz,"}, "waterski": {"water ski", "water-ski"}, "airshuttle": {"air shuttle"}, "air shuttle": {"airshuttle"},
	"kalitta": {"kuh-litta", "kalita"}, "connie": {"connee", "conny"}, "skyhawk": {"sky hawk"}, "ups": {"U P S", "you pee ess"},
	"exojet": {"exo jet", "exo-jet"}, "moxy": {"moxie"}, "tamarack": {"tammerack"}, "execjet": {"exec jet", "execk jet"}, "giant": {"giant,"},
	"brex": {"brecks", "breks"}, "breeze": {"breez"}, "mesa": {"maysa"}, "candler": {"candeler"}, "jetspeed": {"jet speed"},
	"redwood": {"red wood"}, "lindbergh": {"lindberg"}, "speedbird": {"speed bird"}, "skywest": {"sky west"}, "jetblue": {"jet blue"},
	"wingtip": {"wing tip"}, "bluestreak": {"blue streak"}, "commutair": {"commute air"}, "envoy": {"on-voy", "enn-voy"},
}

// key is a name without anything that cannot be heard.
func key(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, spelled.Replace(strings.ToLower(s)))
}

// spelled undoes other spellings of names that are said the same way.
var spelled = strings.NewReplacer("endeavour", "endeavor", "moxie", "moxy", "lindberg ", "lindbergh ")

var spoken = []string{"three", "3"}

// heardName is what was written down before the flight number.
func heardName(text string) string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(text)) {
		w = strings.Trim(w, ".,;:?!-")
		if w == "" {
			continue
		}
		if slices.Contains(spoken, w) || unicode.IsDigit(rune(w[0])) {
			return strings.Join(out, " ")
		}
		if i := strings.IndexFunc(w, unicode.IsDigit); i > 0 {
			return strings.Join(append(out, w[:i]), " ")
		}
		out = append(out, w)
	}
	return ""
}

// Measure has the voices say names and the recognizer write down what it
// hears. others are the names of all other airlines, which an alias may not be
// taken for. say has to leave out the sound of a radio.
func Measure(rec voice.Recognizer, say voice.Synthesizer, voices []string, ns []callsign.Name, others []string, progress io.Writer) ([]callsign.Name, error) {
	taken := map[string]bool{}
	for _, o := range others {
		taken[key(o)] = true
	}
	owner := map[string]string{} // alias -> name
	for i := range ns {
		n := &ns[i]
		n.Voices, n.Aliases, n.Say, n.Tried = nil, nil, "", len(voices)
		want := key(n.Telephony)
		heardAs := map[string]int{}
		best := -1
		for _, form := range append([]string{n.Telephony}, Alternatives[strings.ToLower(n.Telephony)]...) {
			var good []string
			for _, v := range voices {
				pcm, err := say.Speak(form+" three eight two, pushback approved.", v, 0)
				if err != nil {
					return nil, err
				}
				text, err := rec.Recognize(pcm)
				if err != nil {
					return nil, err
				}
				h := heardName(text)
				if key(h) == want {
					good = append(good, v)
				} else if h != "" {
					heardAs[h]++
				}
			}
			if len(good) > best {
				if best = len(good); form != n.Telephony {
					n.Say = form
				}
				n.Voices = good
			}
			if len(good)*3 >= len(voices)*2 {
				break
			}
		}
		for h := range heardAs {
			k := key(h)
			if len(k) < 4 || taken[k] || len(strings.Fields(h)) > len(strings.Fields(n.Telephony))+1 {
				continue
			}
			if o, ok := owner[k]; ok && o != n.Telephony {
				owner[k] = "" // two airlines sound like this
				continue
			}
			owner[k] = n.Telephony
			n.Aliases = append(n.Aliases, h)
		}
		slices.SortFunc(n.Aliases, func(a, b string) int { return cmp.Or(heardAs[b]-heardAs[a], strings.Compare(a, b)) })
		fmt.Fprintf(progress, "%-4s %-16s %2d of %d voices as %q; otherwise heard as %v\n", n.ICAO, n.Telephony, len(n.Voices), len(voices), cmp.Or(n.Say, n.Telephony), heardAs)
	}
	for i := range ns {
		ns[i].Aliases = slices.DeleteFunc(ns[i].Aliases, func(a string) bool { return owner[key(a)] != ns[i].Telephony })
	}
	slices.SortFunc(ns, func(a, b callsign.Name) int { return strings.Compare(a.ICAO, b.ICAO) })
	return ns, nil
}
