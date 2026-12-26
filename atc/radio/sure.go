package radio

import (
	"regexp"
	"slices"
	"strings"

	"github.com/mmp/vice/atc/callsign"
)

var (
	marked = regexp.MustCompile(`(?i)\[[a-z _]+\]|<unk>|…|\.\.\.`)
	garble = regexp.MustCompile(`(?i)\bre\w{1,6} correct\b`)
)

// Doubt returns why an instruction to an aircraft in the air cannot be acted
// on as it stands, or "". It is for what an interpreter that fills in gaps
// must not see: a value that was cut off, that cannot be, or that is one of
// two. roster is who is on the frequency.
func Doubt(s string, roster []Station) string {
	if marked.MatchString(s) {
		return "not heard completely"
	}
	ws := words(s)
	at := func(i int, texts ...string) bool {
		for k, t := range texts {
			if i+k >= len(ws) || ws[i+k].text != t {
				return false
			}
		}
		return true
	}
	run := func(i int) string { // the digits that follow
		d := ""
		for ; i < len(ws) && ws[i].digit; i++ {
			d += ws[i].text
		}
		return d
	}
	for i := range ws {
		switch {
		case at(i, "heading"):
			if i > 0 && slices.Contains([]string{"present", "current", "say", "assigned", "runway"}, ws[i-1].text) {
				continue
			}
			if d := run(i + 1); !heading(d) || at(i+1+len(d), "hundred") || at(i+1+len(d), "thousand") {
				return "a heading has three digits"
			}
		case at(i, "maintain"), at(i, "direct"), at(i, "speed"), at(i, "level"):
			if i > 0 && slices.Contains([]string{"able", "normal", "forward", "approach", "published", "your", "minimum", "maximum", "best", "say", "assigned", "that", "indicated"}, ws[i-1].text) && ws[i].text != "maintain" {
				continue // "when able direct", "resume normal speed"
			}
			if i == len(ws)-1 {
				return "cut off after " + ws[i].text
			}
		case at(i, "or") && i > 0 && i+1 < len(ws) && (ws[i-1].digit || ws[i-1].text == "thousand" || ws[i-1].text == "hundred") &&
			(ws[i+1].digit || at(i+1, "flight", "level") || at(i+1, "maintain")):
			return "one or the other?"
		case at(i, "and") && i > 0 && i+1 < len(ws):
			// Two aircraft cannot be told something at once.
			for _, st := range roster {
				name := words(st.Telephony)
				if len(name) == 0 || i+1+len(name) > len(ws) || !slices.EqualFunc(name, ws[i+1:i+1+len(name)], func(a, b word) bool { return a.text == b.text }) {
					continue
				}
				if d := run(i + 1 + len(name)); d != "" && d == strings.TrimLeft(st.number(), "0") {
					return "one aircraft at a time"
				}
			}
		}
	}
	return ""
}

// CallsAnother reports whether a transmission begins with the name of an
// airline that is not the one with the given telephony. An aircraft with the
// same number does not answer to it.
func CallsAnother(s, telephony string) bool {
	ws := words(s)
	for _, n := range callsign.All() {
		name := words(n.Telephony)
		if len(name) == 0 || len(ws) <= len(name) || !ws[len(name)].digit || strings.EqualFold(n.Telephony, telephony) {
			continue
		}
		if slices.EqualFunc(name, ws[:len(name)], func(a, b word) bool { return a.text == b.text }) {
			return true
		}
	}
	return false
}

func heading(digits string) bool {
	return len(digits) == 3 && digits >= "001" && digits <= "360"
}

// channelled reports whether a frequency can exist: channels are 25 kHz
// apart, of which the last digit may be left out.
func channelled(f string) bool {
	_, d, ok := strings.Cut(f, ".")
	if !ok || len(d) == 0 || len(d) > 3 {
		return false
	}
	if len(d) == 1 {
		return true
	}
	switch d[1:] {
	case "0", "00", "2", "25", "5", "50", "7", "75":
		return true
	}
	return false
}
