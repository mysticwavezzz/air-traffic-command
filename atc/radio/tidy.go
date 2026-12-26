package radio

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Recognizers write what is said in their own ways. These are the ones that
// have been seen to do harm, found by TestCorpus.
var (
	hyphened = regexp.MustCompile(`(\d)-(\d)`)
	// Niner comes out as 9er or as "9 or".
	niner  = regexp.MustCompile(`(?i)9[ -]?er(\d|\b)`)
	nineOr = regexp.MustCompile(`(?i)9,? or[-, ]*(\d|(?:zero|one|two|three|four|five|six|seven|eight|nine|niner)\b)`)
	nine2  = regexp.MustCompile(`(?i)\bnine(?:er|r)?,? (?:or|er),? (\d|zero|one|two|three|four|five|six|seven|eight|nine|niner)\b`)
	// Via is short and gets lost behind taxi.
	taxiVia = regexp.MustCompile(`(?i)\b(taxi)(?:ed)? (?:via|buyer|vire|vier|fire|wire|viar|by a|by the|bya|by|vi)\b`)
	glued   = regexp.MustCompile(`(?i)\b(cross|for|of|exit|to)-?runway\b`)
	across  = regexp.MustCompile(`(?i)\bacross runway\b`)
	souls   = regexp.MustCompile(`(?i)\bsays? (?:soul'?s?|sole'?s|solos) on board\b`)
	fixed   = regexp.MustCompile(`(?i)(\d),? (?:a |uh |and )?(correction)\b`)
	holds   = regexp.MustCompile(`(?i)\bhold positions\b`)
	short   = regexp.MustCompile(`(?i)\b(?:h(?:o|e)ld(?:s|ing)?|(?:f|g|b|c|t|s|p)?old|pulled) short(?:er|ly)?\b(?: over)?`)
	win     = regexp.MustCompile(`(?i)\bwin ?(\d)`)
	number  = regexp.MustCompile(`(?i)\brunway(\d)`)
	reback  = regexp.MustCompile(`(?i)\bre-?back\b|\bread-back\b`)
	// A readback that is incorrect must not become one that is correct. Where
	// it can be either, it is incorrect: a crew that was right only asks.
	incorrect = regexp.MustCompile(`(?i)\b(?:re\w{1,8}|read back),? (?:in|and|an|un|en)[ -]?correct\b|\bre\w{1,6}(?:ing|in|en) correct\b`)
	atThe     = regexp.MustCompile(`(?i)\b(runway \w+(?: (?:left|right|center))?),? (?:and|an|add) (\w+(?: \w+)?),? (cleared for|line up)`)
	atis      = regexp.MustCompile(`(?i)\b(current|the|say|information) (?:addies|addis|attis|adis|atus|artists|eighties)\b`)
	saves     = regexp.MustCompile(`(?i)\bsaves? (fuel|souls|intentions|your|position|heading|altitude|airspeed|again)\b`)
	clears    = regexp.MustCompile(`(?i)\bclear (touch and go|for the option|the option|stop and go|low approach)\b`)
	whole     = regexp.MustCompile(`(?i)\bwhole short\b`)
	stopAt    = regexp.MustCompile(`(?i)\bstop (?:your )?(?:climb|descent|descend) at\b`)
	headed    = regexp.MustCompile(`(?i)\brunway head(?:s|ed)?\b`)
	returned  = regexp.MustCompile(`(?i)\breturned to (the )?(gate|ramp|parking)\b`)
	apart     = regexp.MustCompile(`(?i)\b(that'?s?|that is|is|not|say) in correct\b`)
	push2     = regexp.MustCompile(`(?i)(\bnot |\bn't |)\bcleared? (?:the|to|for|a|for the|to the) push(?:back)?\b`)
	crosses   = regexp.MustCompile(`(?i)\bcleared? (?:to cross|across|a ?cross|to across|cross)\b`)
	// A heading has three digits and a speed at most three, so that one more
	// after a nine is the end of niner: 1900 is 190.
	heading9 = regexp.MustCompile(`(?i)\b(heading )(\d{4})\b`)
	knots9   = regexp.MustCompile(`(?i)\b(\d{4})( knots)`)
	// No instruction has four digits after a word like these but this one.
	squawks = regexp.MustCompile(`(?i)\b(?:sq[a-z]{1,6}|skw[a-z]{2,4}|swa[pbtc])[, ]*([0-7]{4,5}|(?:[0-7] ){3}[0-7])\b`)
	squawk9 = regexp.MustCompile(`(?i)\b(squawk )(\d{5})\b`)
)

// Tidy undoes what a recognizer is known to do to a controller's words. It
// never adds anything that was not said.
func Tidy(s string) string {
	s = strings.Join(strings.Fields(s), " ") // any kind of space
	for hyphened.MatchString(s) {
		s = hyphened.ReplaceAllString(s, "$1$2")
	}
	s = niner.ReplaceAllString(s, "9$1")
	for nineOr.MatchString(s) {
		s = nineOr.ReplaceAllString(s, "9$1")
	}
	s = nine2.ReplaceAllString(s, "nine $1")
	s = taxiVia.ReplaceAllString(s, "$1 via")
	s = glued.ReplaceAllString(s, "$1 runway")
	s = number.ReplaceAllString(s, "runway $1")
	s = across.ReplaceAllString(s, "cross runway")
	s = souls.ReplaceAllString(s, "say souls on board")
	s = fixed.ReplaceAllString(s, "$1 $2")
	s = holds.ReplaceAllString(s, "hold position")
	s = short.ReplaceAllString(s, "hold short")
	s = win.ReplaceAllString(s, "wind $1")
	s = reback.ReplaceAllString(s, "readback")
	s = incorrect.ReplaceAllString(s, "readback incorrect")
	s = atThe.ReplaceAllString(s, "$1 at $2 $3")
	s = atis.ReplaceAllString(s, "$1 atis")
	s = saves.ReplaceAllString(s, "say $1")
	s = clears.ReplaceAllString(s, "cleared $1")
	s = whole.ReplaceAllString(s, "hold short")
	s = stopAt.ReplaceAllString(s, "maintain")
	s = headed.ReplaceAllString(s, "runway heading")
	s = returned.ReplaceAllString(s, "return to $1$2")
	s = apart.ReplaceAllString(s, "$1 incorrect")
	s = push2.ReplaceAllStringFunc(s, func(x string) string {
		if strings.HasPrefix(strings.ToLower(x), "n") {
			return x // that it is not cleared
		}
		return "push approved"
	})
	s = crosses.ReplaceAllString(s, "cross")
	s = garble.ReplaceAllString(s, "readback correct")
	s = squawks.ReplaceAllString(s, "squawk $1")
	drop := func(re *regexp.Regexp, group int) {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			g := re.FindStringSubmatch(m)
			if d := withoutEr(g[group]); d != "" {
				return strings.Replace(m, g[group], d, 1)
			}
			return m
		})
	}
	drop(heading9, 2)
	drop(knots9, 1)
	drop(squawk9, 2)
	return s
}

// withoutEr takes out the one zero that follows a nine, or returns "" if there
// is none or more than one way to do it.
func withoutEr(digits string) string {
	out := ""
	for i := 1; i < len(digits); i++ {
		if digits[i-1] == '9' && digits[i] == '0' {
			d := digits[:i] + digits[i+1:]
			if out != "" && out != d {
				return ""
			}
			out = d
		}
	}
	return out
}

var flightNumber = regexp.MustCompile(`^(?:[^\d\s]+[\s,.]+){0,3}[^\d\s]*(\d{4,5})\b`)

// TidyFor is Tidy for a transmission to one of several aircraft. No flight has
// more than four digits; the fifth is the end of niner. So is one of four if no
// aircraft has a number like that.
func TidyFor(s string, roster []Station) string {
	s = Tidy(s)
	at := flightNumber.FindStringSubmatchIndex(s)
	if at == nil {
		return s
	}
	n := s[at[2]:at[3]]
	d := withoutEr(n)
	if d == "" || len(n) == 4 && slices.ContainsFunc(roster, func(st Station) bool { return hamming(n, st.number()) <= 1 }) {
		return s
	}
	return s[:at[2]] + d + s[at[3]:]
}

var called = regexp.MustCompile(`^(?:[^\d\s]+[\s,.]+){0,3}[^\d\s]*\d{1,5}\b`)

// Shown is what a controller said the way it is shown in the transcript: once
// it is known who was called, that name stands there and not what the
// recognizer made of it.
func Shown(s, name string) string {
	s = Tidy(s)
	if name == "" || strings.Contains(strings.ToLower(s), strings.ToLower(name)) {
		return s
	}
	if at := called.FindStringIndex(s); at != nil {
		return name + s[at[1]:]
	}
	return s
}

// Spoken reports whether a radar controller can have said the commands, which
// another interpreter has made of a transmission: the aircraft has to have
// been called by its number, and every number in them has to have been said.
func Spoken(s, callsign, telephony, commands string) bool {
	ws := words(s)
	score, _ := matchStation(ws, Station{callsign, telephony})
	if c := counted(ws); c != nil {
		n, _ := matchStation(c, Station{callsign, telephony})
		score = max(score, n)
	}
	if m := misheard(ws, []Station{{callsign, telephony}}); m.Callsign != "" {
		score = 1
	}
	if score < 0.6 {
		return false
	}
	said := amounts(ws)
	for _, c := range strings.Fields(commands) {
		if len(c) < 2 {
			continue
		}
		n, err := strconv.Atoi(c[1:])
		if err != nil {
			continue // names of fixes and approaches
		}
		ok := true
		switch c[0] {
		case 'H', 'L', 'R', 'S', 'M':
			ok = slices.Contains(said, n) || c[0] != 'S' && n == 360 && slices.Contains(said, 0)
		case 'C', 'D', 'A':
			ok = slices.Contains(said, n) || slices.Contains(said, n*100)
		}
		if !ok {
			return false
		}
	}
	return true
}

// amounts lists every number in a transmission: each run of digits, and those
// that are said with thousands and hundreds. A run counts with every end cut
// off as well, because the flight number may come right before it.
func amounts(ws []word) []int {
	var out []int
	for i := 0; i < len(ws); i++ {
		if !ws[i].digit {
			continue
		}
		j := i
		run := ""
		for j < len(ws) && ws[j].digit {
			run += ws[j].text
			j++
		}
		read := func(k int, most int) (int, int) {
			v, from := 0, k
			for k < len(ws) && ws[k].digit && k < from+most {
				v = v*10 + int(ws[k].text[0]-'0')
				k++
			}
			return v, k
		}
		v, _ := strconv.Atoi(run)
		total, k, amount := 0, j, false
		if k < len(ws) && ws[k].text == "thousand" {
			total, amount = v*1000, true
			v, k = read(k+1, 3)
		}
		if k < len(ws) && ws[k].text == "hundred" {
			total, amount = total+v*100, true
			v, k = read(k+1, 2)
			total += v
		}
		if amount {
			out = append(out, total)
		}
		for from := range run {
			n, _ := strconv.Atoi(run[from:])
			out = append(out, n)
		}
		i = max(j, min(k, len(ws))) - 1
	}
	return out
}
