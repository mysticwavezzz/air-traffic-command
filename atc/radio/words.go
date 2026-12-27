// Package radio turns what is said on a frequency into typed orders and
// models who can be heard when. It never acts on an aircraft: an
// interpretation that is uncertain comes back as a question.
package radio

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/mmp/vice/atc/callsign"
)

var numberWords = map[string]string{
	"zero": "0", "oh": "0", "one": "1", "won": "1", "wun": "1", "two": "2", "too": "2", "three": "3", "tree": "3",
	"four": "4", "fower": "4", "five": "5", "fife": "5", "six": "6", "seven": "7", "eight": "8", "ate": "8",
	"nine": "9", "niner": "9", "ten": "10", "eleven": "11", "twelve": "12", "thirteen": "13", "fourteen": "14",
	"fifteen": "15", "sixteen": "16", "seventeen": "17", "eighteen": "18", "nineteen": "19",
}

var tens = map[string]string{"twenty": "2", "thirty": "3", "forty": "4", "fifty": "5", "sixty": "6", "seventy": "7",
	"eighty": "8", "ninety": "9"}

var letterWords = map[string]string{
	"alpha": "A", "alfa": "A", "bravo": "B", "charlie": "C", "delta": "D", "echo": "E", "foxtrot": "F", "golf": "G",
	"hotel": "H", "india": "I", "juliet": "J", "juliett": "J", "kilo": "K", "lima": "L", "mike": "M", "november": "N",
	"oscar": "O", "papa": "P", "quebec": "Q", "romeo": "R", "sierra": "S", "tango": "T", "uniform": "U", "victor": "V",
	"whiskey": "W", "whisky": "W", "xray": "X", "yankee": "Y", "zulu": "Z",
}

// word is a token of a transmission. Digits are single; a letter spelled
// phonetically, or written alone, has letter set as well.
type word struct {
	text   string
	letter string
	digit  bool
	apart  bool // a comma stands before this letter and after another one
}

// words splits a transmission into tokens. Numbers become single digits
// however they are said or written: "eleven thirty two", "1132" and "one one
// three two" are the same.
func words(s string) []word {
	var fields []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			fields = append(fields, cur.String())
			cur.Reset()
		}
	}
	rs := []rune(strings.ReplaceAll(strings.ToLower(s), "x-ray", "xray"))
	for i, r := range rs {
		switch {
		case unicode.IsDigit(r):
			// "U4" is a letter and a number, but "4th" stays apart too.
			if cur.Len() > 0 && !unicode.IsDigit(rs[i-1]) {
				flush()
			}
			cur.WriteRune(r)
		case unicode.IsLetter(r):
			if cur.Len() > 0 && i > 0 && unicode.IsDigit(rs[i-1]) {
				flush()
			}
			cur.WriteRune(r)
		case r == '.' && i > 0 && i+1 < len(rs) && unicode.IsDigit(rs[i-1]) && unicode.IsDigit(rs[i+1]):
			flush()
			fields = append(fields, "point")
		case r == '\'':
		case r == ',':
			flush()
			if n := len(fields); n > 0 && (letterWords[fields[n-1]] != "" || len(fields[n-1]) == 1 && unicode.IsLetter(rune(fields[n-1][0]))) {
				fields = append(fields, ",")
			}
		default:
			flush()
		}
	}
	flush()

	// The letters at the end of a written registration, N345AB, are letters.
	for i := 2; i < len(fields); i++ {
		if fields[i-2] == "n" && fields[i-1][0] >= '0' && fields[i-1][0] <= '9' && len(fields[i]) == 2 &&
			strings.Contains(strings.ToLower(s), "n"+fields[i-1]+fields[i]) {
			fields = slices.Replace(fields, i, i+1, fields[i][:1], fields[i][1:])
		}
	}

	var out []word
	digits := func(d string) {
		for _, c := range d {
			out = append(out, word{text: string(c), digit: true})
		}
	}
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if f == "," {
			continue
		}
		if f[0] >= '0' && f[0] <= '9' {
			digits(f)
		} else if d, ok := tens[f]; ok {
			// "thirty two" is 32, "thirty" alone is 30.
			if i+1 < len(fields) {
				if u, ok := numberWords[fields[i+1]]; ok && len(u) == 1 && u != "0" {
					digits(d + u)
					i++
					continue
				}
			}
			digits(d + "0")
		} else if d, ok := numberWords[f]; ok && !(f == "too" || f == "won" || f == "ate") {
			digits(d)
		} else if f == "decimal" {
			out = append(out, word{text: "point"})
		} else if l, ok := letterWords[f]; ok {
			out = append(out, word{text: f, letter: l, apart: i > 0 && fields[i-1] == ","})
		} else if len(f) == 1 {
			out = append(out, word{text: f, letter: strings.ToUpper(f), apart: i > 0 && fields[i-1] == ","})
		} else {
			if f == "maintained" { // what the recognizer writes for "maintain" now and then
				f = "maintain"
			}
			out = append(out, word{text: f})
		}
	}
	return out
}

func text(ws []word) []string {
	t := make([]string, len(ws))
	for i, w := range ws {
		t[i] = w.text
	}
	return t
}

// Station is an aircraft that could be called.
type Station struct {
	Callsign  string // "PDT4821"
	Telephony string // "piedmont"; empty for a registration
}

// number returns what follows the operator in a callsign.
func (s Station) number() string {
	return strings.TrimLeftFunc(s.Callsign, unicode.IsLetter)
}

// Match is who a transmission is addressed to.
type Match struct {
	Callsign   string
	Confidence float64
	Candidates []string // the stations it could be, if there is no single one
	used       int
}

// address finds the aircraft called at the start of a transmission.
func address(ws []word, roster []Station) Match {
	type cand struct {
		cs    string
		score float64
		used  int
	}
	var cs []cand
	// "JetBlue 5029, four miles from KAYLA": the distance is no part of the
	// number, though nothing that is heard divides them.
	for i := 2; i < len(ws) && i < 9; i++ {
		if (ws[i].text == "miles" || ws[i].text == "mile") && ws[i-1].digit && ws[i-2].digit {
			n := i - 1
			if ws[n].text == "0" && n > 2 {
				n-- // "one zero miles"
			}
			if m := address(ws[:n], roster); m.Callsign != "" && m.Confidence > 0.9 {
				return m
			}
		}
	}
	for _, st := range roster {
		if score, used := matchStation(ws, st); score > 0 {
			cs = append(cs, cand{st.Callsign, score, used})
		}
	}
	if len(cs) == 0 {
		return misheard(ws, roster)
	}
	slices.SortFunc(cs, func(a, b cand) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		return strings.Compare(a.cs, b.cs)
	})
	best := cs[0]
	// Another station nearly as good makes the call ambiguous.
	var close []string
	for _, c := range cs {
		if c.score > best.score-0.15 || best.score < 0.69 && c.score > 0.4 {
			close = append(close, c.cs)
		}
	}
	if len(close) > 1 {
		slices.Sort(close)
		return Match{Confidence: best.score / float64(len(close)), Candidates: close, used: best.used}
	}
	return Match{Callsign: best.cs, Confidence: best.score, used: best.used}
}

// opening are words that begin an instruction, so that the number after them
// is not a flight's.
var opening = map[string]bool{"runway": true, "maintain": true, "climb": true, "descend": true, "turn": true, "fly": true, "heading": true, "left": true,
	"right": true, "contact": true, "taxi": true, "cross": true, "hold": true, "wind": true, "squawk": true, "cleared": true, "line": true, "reduce": true,
	"increase": true, "speed": true, "altimeter": true, "gate": true, "expect": true, "traffic": true, "caution": true, "and": true, "monitor": true}

// counted writes a flight number that was said as an amount, "two thousand nine
// hundred" or "twenty nine hundred", as its digits. It returns nil if there is
// none at the start.
func counted(ws []word) []word {
	n := 0
	for n < len(ws) && n <= 2 && !ws[n].digit {
		if opening[ws[n].text] {
			return nil
		}
		n++
	}
	i := n
	digits := func() int {
		v, from := 0, i
		for ; i < len(ws) && ws[i].digit && i < from+2; i++ {
			v = v*10 + int(ws[i].text[0]-'0')
		}
		return v
	}
	unit := func(u string) bool {
		if i < len(ws) && ws[i].text == u {
			i++
			return true
		}
		return false
	}
	total, v := 0, digits()
	named := false
	if v > 0 && unit("thousand") {
		total, named = v*1000, true
		v = digits()
	}
	if v > 0 && unit("hundred") {
		total, named = total+v*100, true
		v = digits()
	}
	if total += v; !named || total > 9999 || i < len(ws) && ws[i].digit {
		return nil
	}
	out := slices.Clone(ws[:n])
	for _, c := range strconv.Itoa(total) {
		out = append(out, word{text: string(c), digit: true})
	}
	return append(out, ws[i:]...)
}

// misheard finds the aircraft when the name of the airline makes no sense but
// the whole flight number is there. Speech recognition gets names wrong far
// more often than digits. The name must not be another airline's on the
// frequency, and no other flight may have nearly the same number, unless what
// was said is a good deal more like the one name than the other; then it is
// better to ask.
func misheard(ws []word, roster []Station) Match {
	n := 0
	for n < len(ws) && n <= 2 && !ws[n].digit {
		and := ws[0].text == "and"                                                               // "and by" is how Envoy may come out
		if opening[ws[n].text] && !(n == 0 && and) && (n == 0 || and || ws[n].text != "speed") { // Goodspeed is an airline
			return Match{}
		}
		n++
	}
	if n == 0 || n > 2 || n == 1 && ws[0].text == "and" {
		return Match{}
	}
	name := strings.Join(text(ws[:n]), " ")
	var said strings.Builder
	end := n
	for ; end < len(ws) && ws[end].digit; end++ {
		said.WriteString(ws[end].text)
	}
	m := Match{Confidence: 0.65, used: end}
	like := func(st Station) float64 {
		best := similarity(name, strings.ToLower(st.Telephony))
		for _, a := range callsign.Aliases(st.Telephony) {
			best = max(best, similarity(name, strings.ToLower(a)))
		}
		return best
	}
	sure, near := 0.0, -1.0 // how much the names are like what was said
	for _, st := range roster {
		if st.Telephony == "" {
			continue
		}
		if strings.EqualFold(st.Telephony, name) {
			return Match{}
		}
		switch d := hamming(said.String(), st.number()); {
		case d == 0 && end-n >= 3 && m.Callsign == "":
			m.Callsign, sure = st.Callsign, like(st)
		case d <= 1:
			near = max(near, like(st))
		}
	}
	if m.Callsign == "" || near > sure-0.2 {
		return Match{}
	}
	return m
}

// swallowed reports whether a number is what was said but for one of two equal
// digits in a row, which a recognizer runs together: 366 for 3666.
func swallowed(said, number string) bool {
	if len(said) < 3 || len(said) != len(number)-1 {
		return false
	}
	for i := 1; i < len(number); i++ {
		if number[i] == number[i-1] && number[:i]+number[i+1:] == said {
			return true
		}
	}
	return false
}

// matchStation scores how well the first words of a transmission call a
// station, and says how many of them do.
func matchStation(ws []word, st Station) (float64, int) {
	number := st.number()
	prefix := strings.ToLower(strings.TrimSuffix(st.Callsign, number))
	op, used := 0.0, 0

	names := [][]string{strings.Fields(strings.ToLower(st.Telephony)), {prefix}}
	for _, a := range callsign.Aliases(st.Telephony) {
		names = append(names, strings.Fields(strings.ReplaceAll(strings.ToLower(a), "-", " ")))
	}
	for k, n := range names {
		if len(n) == 0 || n[0] == "" || len(ws) < len(n) {
			continue
		}
		score := 1.0
		if k >= 2 {
			score = 0.95 // an alias; the name itself is better
		}
		for i, w := range n {
			if k >= 2 && ws[i].text != w {
				score = 0
				break
			}
			score = min(score, similarity(ws[i].text, w))
		}
		if score > op {
			op, used = score, len(n)
		}
	}
	// A registration or an ICAO prefix may be spelled out.
	if used == 0 || op < 1 {
		i := 0
		for i < len(prefix) && i < len(ws) && ws[i].letter == strings.ToUpper(prefix[i:i+1]) {
			i++
		}
		if prefix != "" && i == len(prefix) {
			op, used = 1, i
		}
	}
	if op < 0.7 {
		op, used = 0, 0
	}

	// The flight number: digits, then letters for a registration.
	said, n := "", used
	for n < len(ws) && len(said) < len(number) && (ws[n].digit || ws[n].letter != "" && said != "") {
		c := ws[n].letter
		if ws[n].digit {
			c = ws[n].text
		}
		if !ws[n].digit && (len(said) >= len(number) || number[len(said)] != c[0]) {
			break // the start of the instruction, like taxiway A
		}
		said += c
		n++
	}
	extra := n < len(ws) && ws[n].digit
	switch {
	case said == "":
		if op >= 0.9 {
			return 0.35, used // only the airline
		}
		return 0, 0
	case said == number && !extra:
		if op == 0 {
			return 0.65, n // "4821, ...": accepted if nobody else has it
		}
		return 0.4 + 0.6*op, n
	case op > 0 && len(said) >= 2 && strings.HasSuffix(number, said) && !extra:
		return 0.7 * op, n // abbreviated to the last digits
	case op >= 0.95 && !extra && swallowed(said, number):
		return 0.66 * op, n
	case op > 0 && hamming(said, number) <= 1:
		return 0.45 * op, n
	case op > 0:
		return 0.2, n
	}
	return 0, 0
}

// hamming counts differing digits; strings of different lengths differ in
// the missing ones too.
func hamming(a, b string) int {
	if len(a) > len(b) {
		a, b = b, a
	}
	d := len(b) - len(a)
	for i := range len(a) {
		if a[i] != b[i] {
			d++
		}
	}
	return d
}

// similarity is 1 for equal words and falls with their edit distance.
func similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	if len(a) < 4 || len(b) < 4 {
		return 0
	}
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diag := prev[0]
		prev[0] = i
		for j := 1; j <= len(b); j++ {
			c := diag
			if a[i-1] != b[j-1] {
				c++
			}
			diag = prev[j]
			prev[j] = min(c, prev[j]+1, prev[j-1]+1)
		}
	}
	return 1 - float64(prev[len(b)])/float64(max(len(a), len(b)))
}
