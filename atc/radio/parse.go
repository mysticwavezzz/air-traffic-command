package radio

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mmp/vice/atc/order"
)

// MinConfidence is how sure an interpretation has to be before it is used.
const MinConfidence = 0.6

// Status is what to do with an interpretation.
type Status string

const (
	OK      Status = "ok"
	Clarify Status = "clarify" // ask; nothing has been decided
	Cancel  Status = "cancel"  // the controller took it back
)

// Result is the interpretation of one transmission.
type Result struct {
	// Ask is what the crew asks if it is not only to be said again.
	Ask        string        `json:"ask,omitempty"`
	Status     Status        `json:"status"`
	Callsign   string        `json:"callsign,omitempty"`
	Orders     []order.Order `json:"orders,omitempty"`
	Confidence float64       `json:"confidence"`
	Reason     string        `json:"reason,omitempty"`
	Candidates []string      `json:"candidates,omitempty"`
	// Rest is what was said after the callsign, for another interpreter to
	// try if this one did not understand it.
	Rest string `json:"rest,omitempty"`
	// Skipped are the words that nothing was made of.
	Skipped []string `json:"-"`
}

// Context is what the listener knows that helps to understand a call.
type Context struct {
	Stations []Station
	Taxiways []string
	// Meet reports whether one taxiway leads into another; nil if unknown.
	Meet    func(a, b string) bool
	Runways []string // ends, such as "2" and "34L"
	// Heard is how sure the speech recognizer was, from 0 to 1. Typed text
	// is certain; zero means that too.
	Heard float64
}

var filler = map[string]bool{"and": true, "the": true, "a": true, "to": true, "on": true, "please": true, "uh": true,
	"um": true, "er": true, "your": true, "you": true, "are": true, "is": true, "of": true, "at": true, "then": true,
	"now": true, "good": true, "day": true, "morning": true, "afternoon": true, "evening": true, "thanks": true,
	"thank": true, "sir": true, "maam": true, "for": true, "with": true, "ground": true, "tower": true,
	"richmond": true, "airport": true, "full": true, "length": true, "taxiway": true, "taxiways": true, "hello": true}

type parser struct {
	ws  []word
	i   int
	ctx Context
	// straight is set by "runway heading".
	straight bool
	orders   []order.Order
	skipped  []string
	err      string
	wind     string
	traffic  string
	runway   string // named before the instruction that uses it
	at       string
	seq      int
	roger    bool

	// Of a transmission about a readback: what was to be put right, whether
	// any value for it was said, and where the words begin.
	fix    *order.Order
	fixed  bool
	from   int
	via    string   // the taxiway of the route before this one
	shorts []string // taxiways that a taxi clearance says to hold short of
	polite bool     // "good morning", "thank you"
	yes    bool     // "affirmative"
}

// Parse interprets a controller's transmission.
func Parse(s string, ctx Context) Result {
	heard := ctx.Heard
	if heard == 0 {
		heard = 1
	}
	s = TidyFor(s, ctx.Stations)
	ws := lettered(words(s), ctx.Taxiways)
	if len(ws) > 3 && (ws[0].text == "good" && slices.Contains([]string{"morning", "afternoon", "evening", "day"}, ws[1].text) || ws[0].text == "hello") {
		if ws = ws[1:]; slices.Contains([]string{"morning", "afternoon", "evening", "day"}, ws[0].text) {
			ws = ws[1:]
		}
	}
	m := address(ws, ctx.Stations)
	if m.Confidence < MinConfidence {
		if c := counted(ws); c != nil {
			if n := address(c, ctx.Stations); n.Callsign != "" && n.Confidence > m.Confidence {
				ws, m = c, n
			}
		}
	}
	if m.Callsign == "" {
		r := Result{Status: Clarify, Confidence: m.Confidence * heard, Candidates: m.Candidates, Reason: "nobody by that callsign"}
		if len(m.Candidates) > 0 {
			r.Reason = "could be " + strings.Join(m.Candidates, " or ")
		}
		return r
	}
	conf := m.Confidence * heard
	r := Result{Callsign: m.Callsign, Confidence: conf, Rest: strings.Join(text(ws[m.used:]), " ")}
	if conf < MinConfidence {
		r.Status, r.Reason, r.Candidates = Clarify, "not sure who was called", []string{m.Callsign}
		return r
	}

	p := parser{ws: joined(ws[m.used:]), ctx: ctx}
	if i := slices.IndexFunc(p.ws, func(w word) bool { return w.text == "correction" }); i > 0 {
		if whole := mend(p.ws, i); whole != nil {
			p.ws = whole
		}
	}
	// What comes before "correction" is withdrawn.
	for i, w := range p.ws {
		switch w.text {
		case "correction":
			p.i = i + 1
		case "disregard":
			if i > 0 && (i == len(p.ws)-1 || p.has(i, "disregard", "that")) {
				r.Status, r.Reason = Cancel, "disregarded"
				return r
			}
		}
	}
	corrected := p.i > 0 || len(p.ws) > 0 && (p.ws[0].text == "negative")
	p.from = p.i
	p.run()
	corrected = corrected || p.fix != nil && p.fix.Kind == order.ReadbackIncorrect
	r.Skipped = p.skipped
	if len(p.orders) == 0 && len(p.skipped) == 0 && p.err == "" {
		switch {
		case p.yes:
			p.orders = []order.Order{{Kind: order.ReadbackCorrect, Text: "affirmative"}}
		case p.polite:
			said := "thanks"
			for _, w := range []string{"morning", "afternoon", "evening"} {
				if strings.HasPrefix(strings.Join(text(p.ws[p.from:]), " "), "good "+w) {
					said = "good " + w
				}
			}
			p.orders = []order.Order{{Kind: order.Remark, Text: said}}
		}
	}
	if p.roger && len(p.orders) == 0 && len(p.skipped) == 0 && p.err == "" {
		p.orders = []order.Order{{Kind: order.Roger}}
	}
	r.Orders = p.orders
	switch {
	case p.err != "":
		r.Status, r.Reason, r.Orders = Clarify, p.err, nil
	case len(p.orders) == 0:
		r.Status, r.Reason = Clarify, "no instruction recognized"
		r.Confidence = min(conf, 0.3)
	case len(p.skipped) > 2:
		r.Status, r.Orders = Clarify, nil
		r.Reason = "not understood: " + strings.Join(p.skipped, " ")
		r.Confidence = min(conf, 0.4)
	default:
		why := contradiction(p.orders)
		if why == "" {
			why = Doubt(s, ctx.Stations)
		}
		if why == "" && slices.ContainsFunc(p.skipped, func(w string) bool { return slices.Contains(grave, w) }) {
			why = "not understood: " + strings.Join(p.skipped, " ")
		}
		if why != "" {
			r.Status, r.Reason, r.Orders = Clarify, why, nil
			return r
		}
		r.Status = OK
		r.Orders[0].Correction = corrected
	}
	return r
}

// mend puts a correction of one item in the place of what it corrects: another
// route after "via", or other numbers after numbers. It returns nil if more
// than that was said again, which then stands by itself.
func mend(ws []word, at int) []word {
	before, after := ws[:at], ws[at+1:]
	if len(after) == 0 || slices.ContainsFunc(after, func(w word) bool { return w.text == "correction" }) {
		return nil
	}
	numeral := func(w word) bool { return w.digit || w.text == "point" || w.text == "decimal" }
	from := -1
	switch {
	case after[0].text == "via":
		for i, w := range before {
			if w.text == "via" {
				from = i
			}
		}
	case !slices.ContainsFunc(after, func(w word) bool { return !numeral(w) }):
		for from = len(before); from > 0 && numeral(before[from-1]); from-- {
		}
		if from == len(before) {
			from = -1
		}
	}
	if from < 0 {
		return nil
	}
	return append(slices.Clone(before[:from]), after...)
}

// grave are words that may not go missing from what is understood, however
// well the rest was: they are what keeps aircraft off a runway.
var grave = []string{"short", "hold", "cross", "stop", "cancel", "not", "negative", "abort", "unable"}

// goesOn are the words that may come after a "continue" that stands alone.
var goesOn = []string{"runway", "inbound", "number", "traffic", "wind", "expect", "straight", "caution", "you", "for"}

// onto are the words before a runway that somebody else is on.
var onto = []string{"on", "the", "departing", "crossing", "clearing", "vacating", "of", "from"}

// contradiction returns why the orders of one transmission cannot all be
// meant.
func contradiction(os []order.Order) string {
	has := func(k order.Kind) *order.Order {
		if i := slices.IndexFunc(os, func(o order.Order) bool { return o.Kind == k }); i >= 0 {
			return &os[i]
		}
		return nil
	}
	pairs := [][2]order.Kind{{order.Takeoff, order.LineUp}, {order.Takeoff, order.HoldPosition}, {order.Takeoff, order.HoldShort},
		{order.LineUp, order.HoldShort}, {order.Land, order.GoAround}, {order.Takeoff, order.CancelTakeoff}, {order.Continue, order.HoldPosition}}
	for _, p := range pairs {
		if has(p[0]) != nil && has(p[1]) != nil {
			return fmt.Sprintf("both %s and %s", strings.ReplaceAll(string(p[0]), "_", " "), strings.ReplaceAll(string(p[1]), "_", " "))
		}
	}
	for _, o := range os {
		for _, c := range o.Cross {
			if slices.Contains(o.HoldShort, c) {
				return "both cross and hold short of runway " + c
			}
		}
	}
	return ""
}

func (p *parser) has(i int, seq ...string) bool {
	if i+len(seq) > len(p.ws) {
		return false
	}
	for k, s := range seq {
		if p.ws[i+k].text != s {
			return false
		}
	}
	return true
}

// joined writes "read back" as one word, as it is in every phrase here.
func joined(ws []word) []word {
	var out []word
	for i := 0; i < len(ws); i++ {
		if i+1 < len(ws) && ws[i].text == "read" && ws[i+1].text == "back" {
			out = append(out, word{text: "readback"})
			i++
			continue
		}
		out = append(out, ws[i])
	}
	return out
}

// take consumes one of the given phrases if it comes next, the longest one.
func (p *parser) take(phrases ...string) bool {
	most := 0
	for _, ph := range phrases {
		if len(ph) > most && p.starts(ph) {
			if n := strings.Count(ph, " ") + 1; n > most {
				most = n
			}
		}
	}
	p.i += most
	return most > 0
}

// starts reports whether a phrase comes next.
func (p *parser) starts(ph string) bool {
	for i := p.i; ; i++ {
		w, rest, more := strings.Cut(ph, " ")
		if i >= len(p.ws) || p.ws[i].text != w {
			return false
		}
		if ph = rest; !more {
			return true
		}
	}
}

func (p *parser) skipFiller() {
	for p.i < len(p.ws) && filler[p.ws[p.i].text] {
		p.i++
	}
}

func (p *parser) add(o order.Order) { p.orders = append(p.orders, o) }

func (p *parser) fail(format string, a ...any) {
	if p.err == "" {
		p.err = fmt.Sprintf(format, a...)
	}
}

// useRunway returns the runway named for an instruction, before or after it.
func (p *parser) useRunway(what string) (string, string) {
	if p.runway == "" {
		p.skipFiller()
		if p.take("runway") {
			p.runwayName()
		}
	}
	r, at := p.runway, p.at
	p.runway, p.at = "", ""
	if r == "" {
		p.fail("%s without a runway", what)
	}
	return r, at
}

// runwayName reads a runway after the word itself, and an intersection.
func (p *parser) runwayName() {
	r, ok := p.runwayID()
	if !ok {
		return
	}
	p.runway, p.at = r, ""
	if p.take("full length") {
		return
	}
	save := p.i
	if p.take("at taxiway", "at") {
		if t := p.taxiway(); t != "" {
			p.at = t
			p.take("intersection")
			return
		}
		p.i = save
	}
}

func (p *parser) runwayID() (string, bool) {
	n := ""
	for p.i < len(p.ws) && p.ws[p.i].digit && len(n) < 2 {
		n += p.ws[p.i].text
		p.i++
	}
	n = strings.TrimLeft(n, "0")
	if n == "" {
		p.fail("runway number not heard")
		return "", false
	}
	for side, ph := range map[string][]string{"L": {"left", "l"}, "R": {"right", "r"}, "C": {"center", "c"}} {
		if slices.Contains(p.ctx.Runways, n+side) && p.take(ph...) {
			n += side
		}
	}
	if !slices.Contains(p.ctx.Runways, n) {
		if slices.Contains(p.ctx.Runways, n+"L") && slices.Contains(p.ctx.Runways, n+"R") {
			p.fail("runway %s left or right?", n)
			return "", false
		}
		p.fail("no runway %s", n)
		return "", false
	}
	return n, true
}

// lettered splits a taxiway of two letters that is written, "SG14", into them.
func lettered(ws []word, taxiways []string) []word {
	for i := 0; i < len(ws); i++ {
		w := strings.ToUpper(ws[i].text)
		if len(w) != 2 || ws[i].digit || ws[i].letter != "" || !slices.ContainsFunc(taxiways, func(t string) bool {
			return strings.HasPrefix(t, w) && strings.Trim(t[2:], "0123456789") == ""
		}) {
			continue
		}
		ws = slices.Replace(ws, i, i+1, word{text: strings.ToLower(w[:1]), letter: w[:1]}, word{text: strings.ToLower(w[1:]), letter: w[1:]})
		i++
	}
	return ws
}

// taxiway reads one taxiway name, preferring the longest that exists.
func (p *parser) taxiway() string {
	if p.i >= len(p.ws) || p.ws[p.i].letter == "" {
		return ""
	}
	// Some airports have names of two letters, such as SG14 at Atlanta. Where
	// one fits, it is taken before the letters by themselves, unless a comma
	// is between them or only the first by itself goes on from the last one:
	// "P3, S, S1" where there is an SS1 as well.
	if p.i+1 < len(p.ws) && p.ws[p.i+1].letter != "" && !(p.ws[p.i+1].apart && slices.Contains(p.ctx.Taxiways, p.ws[p.i].letter)) {
		name, end := p.ws[p.i].letter+p.ws[p.i+1].letter, p.i+2
		best, bestEnd := "", 0
		for digits := 0; ; digits++ {
			if slices.Contains(p.ctx.Taxiways, name) {
				best, bestEnd = name, end
			}
			if digits == 2 || end >= len(p.ws) || !p.ws[end].digit {
				break
			}
			name += p.ws[end].text
			end++
		}
		if one := p.ws[p.i].letter; best != "" && p.via != "" && p.ctx.Meet != nil && !p.ctx.Meet(p.via, best) &&
			slices.Contains(p.ctx.Taxiways, one) && p.ctx.Meet(p.via, one) {
			best = ""
		}
		if best != "" && end == bestEnd {
			p.i = end
			return best
		}
	}
	name, end, best, bestEnd := p.ws[p.i].letter, p.i+1, "", 0
	if slices.Contains(p.ctx.Taxiways, name) {
		best, bestEnd = name, end
	}
	for end < len(p.ws) && p.ws[end].digit && len(name) < 3 {
		name += p.ws[end].text
		end++
		if slices.Contains(p.ctx.Taxiways, name) {
			best, bestEnd = name, end
		}
	}
	if best == "" || end > bestEnd {
		// Taking "M3" for M because there is no M3 would be a guess.
		p.fail("no taxiway %s", name)
		p.i = end
		return ""
	}
	p.i = bestEnd
	return best
}

// route reads the taxiways and runway instructions of a taxi clearance.
func (p *parser) route(o *order.Order) {
	p.via = ""
	defer func() { p.via = "" }()
	for p.i < len(p.ws) && p.err == "" {
		switch {
		case p.take("cross runway", "crossing runway"):
			if r, ok := p.runwayID(); ok {
				o.Cross = append(o.Cross, r)
			}
		case p.take("hold short of runway", "hold short runway", "holding short of runway", "hold short of", "hold short", "short of runway", "short runway", "short of"):
			p.take("taxiway")
			if p.i < len(p.ws) && p.ws[p.i].letter != "" {
				if t := p.taxiway(); t != "" {
					p.shorts = append(p.shorts, t)
				}
			} else if r, ok := p.runwayID(); ok {
				o.HoldShort = append(o.HoldShort, r)
			}
		case p.ws[p.i].text == "a" && p.i+1 < len(p.ws) && !p.ws[p.i+1].digit && p.ws[p.i+1].letter == "" && !filler[p.ws[p.i+1].text] && len(o.Via) > 0:
			return
		case p.ws[p.i].letter != "":
			if t := p.taxiway(); t != "" {
				o.Via = append(o.Via, t)
				p.via = t
			}
		case p.take("via", "taxiway", "taxiways", "and", "then", "on"):
		case !filler[p.ws[p.i].text] && (p.has(p.i+1, "short", "of") || p.has(p.i+1, "short", "runway")): // "bowl short of runway two zero"
			p.i++
		default:
			if len(o.Via) == 0 && !p.instructionNext() && !filler[p.ws[p.i].text] {
				p.fail("the route was not heard")
			}
			return
		}
	}
}

// letter takes one letter of the alphabet as it is said.
func (p *parser) letter() string {
	if p.i < len(p.ws) && p.ws[p.i].letter != "" {
		p.i++
		return p.ws[p.i-1].letter
	}
	return ""
}

func (p *parser) number(max int) string {
	n := ""
	for p.i < len(p.ws) && p.ws[p.i].digit && len(n) < max {
		n += p.ws[p.i].text
		p.i++
	}
	return n
}

// frequency reads "121.9" in any of the ways it is said.
func (p *parser) frequency() string {
	save := p.i
	p.skipFiller()
	a := p.number(3)
	if len(a) != 3 || a[0] != '1' || !p.take("point") {
		p.i = save
		return ""
	}
	d := p.number(3)
	if len(d) == 3 && d[1:] == "05" && p.digits() == 0 {
		// There is no such channel. "Nine five" was heard as "nine oh five".
		d = d[:1] + "5"
	}
	return a + "." + channel(d)
}

// channel is what follows the point of a frequency. A zero at the end means
// nothing, and may be only the end of niner.
func channel(d string) string {
	if len(d) > 1 {
		return d[:1] + strings.TrimRight(d[1:], "0")
	}
	return d
}

func (p *parser) altitude() int {
	if p.take("flight level") {
		n, _ := strconv.Atoi(p.number(3))
		return n * 100
	}
	n := p.number(5)
	v, _ := strconv.Atoi(n)
	if p.take("thousand") {
		v *= 1000
		save := p.i
		if h, _ := strconv.Atoi(p.number(1)); h > 0 && p.take("hundred") {
			v += h * 100
		} else {
			p.i = save
		}
	} else if p.take("hundred") {
		v *= 100
	}
	return v
}

func (p *parser) run() {
	for p.i < len(p.ws) && p.err == "" {
		switch {
		case p.take("possible pilot deviation", "possible deviation", "pilot deviation"):
			p.brasher()
		case p.i == p.from && (p.has(p.i, "i", "have", "a", "number") || p.has(p.i, "i", "have", "a", "phone")):
			p.brasher()
		case p.extra():
		case p.take("approved as requested", "deviation approved", "deviations approved", "deviation right approved", "deviation left approved", "deviation right of course approved", "deviation left of course approved", "deviation left and right of course approved", "deviations right of course approved", "deviations left of course approved", "deviation right and left of course approved", "deviations left and right approved",
			"deviate left as needed", "deviate right as needed", "deviate as needed", "deviate as necessary", "deviations approved as needed", "deviate left and right as needed", "deviate right of course as needed", "deviate left of course as needed",
			"deviate left of course", "deviate right of course", "deviate left", "deviate right", "request approved", "cleared to deviate", "approved"):
			p.add(order.Order{Kind: order.Approve})
			p.i = len(p.ws) // how far and until when is up to the crew
		case p.take("expect"):
			from := p.i
			p.take("your push back", "your pushback", "your push", "push back", "pushback", "push", "your taxi", "taxi", "your clearance", "clearance", "a", "about")
			p.take("in about", "in approximately", "in another", "in", "about")
			n, _ := strconv.Atoi(p.number(3))
			if n > 0 && p.take("minutes", "minute", "more minutes", "minute delay") {
				p.add(order.Order{Kind: order.StandBy, Text: fmt.Sprintf("expect %d minutes", n)})
				p.take("delay")
			} else {
				p.i = from
				p.skipped = append(p.skipped, "expect")
			}
		case p.take("roger"):
			p.roger = true
		case p.take("affirmative"):
			p.yes = true
		case p.take("negative", "correction"):
		case p.take("disregard"):
		case p.take("wind"):
			start := p.i
			for p.i < len(p.ws) && (p.ws[p.i].digit || slices.Contains([]string{"at", "gust", "gusts", "gusting", "calm", "variable"}, p.ws[p.i].text)) {
				p.i++
			}
			// The runway's own number is not part of the wind.
			p.wind = windText(p.ws[start:p.i])
		case p.take("traffic"):
			// Anything up to the next instruction describes the traffic.
			start := p.i
			for p.i < len(p.ws) && (!p.instructionNext() || p.has(p.i, "runway") && p.i > start && slices.Contains(onto, p.ws[p.i-1].text)) {
				p.i++
			}
			p.traffic = "traffic " + strings.Join(text(p.ws[start:p.i]), " ")
			if n := len(p.orders); n > 0 {
				p.orders[n-1].Traffic, p.traffic = p.traffic, ""
			}
		case p.take("number"):
			p.seq, _ = strconv.Atoi(p.number(2))
			for p.i < len(p.ws) && !p.instructionNext() && p.ws[p.i].text != "runway" && p.ws[p.i].text != "wind" {
				p.i++ // "following a Boeing on two mile final"
			}

		case p.take("readback correct", "read back correct"):
			p.add(order.Order{Kind: order.ReadbackCorrect})
		case p.take("push back approved", "pushback approved", "push approved", "push and start approved",
			"pushback and start approved", "push at your discretion"):
			p.add(order.Order{Kind: order.Push, Tail: p.tail()})
		case p.take("cancel takeoff clearance", "cancel take off clearance", "cancel takeoff", "abort takeoff"):
			p.add(order.Order{Kind: order.CancelTakeoff})
		case p.take("cleared for immediate takeoff", "cleared for an immediate takeoff", "cleared immediate takeoff", "cleared for immediate take off", "cleared for takeoff", "cleared for take off", "cleared for departure", "clear for takeoff", "cleared takeoff", "cleared for the takeoff"):
			quick := p.ws[p.i-2].text == "immediate"
			r, at := p.useRunway("takeoff clearance")
			o := order.Order{Kind: order.Takeoff, Runway: r, At: at, Wind: p.wind}
			if n := len(p.orders); n > 0 && p.orders[n-1].Kind == order.Radar {
				o.Heading = p.orders[n-1].Heading
				p.orders = p.orders[:n-1]
			}
			if p.straight {
				o.Heading, o.Text = 0, order.RunwayHeading
			}
			p.add(o)
			p.wind = ""
			if quick {
				p.add(order.Order{Kind: order.Expedite})
			}
		case p.take("line up and wait", "lineup and wait", "line up wait", "position and hold"):
			r, at := p.useRunway("line up")
			if p.traffic == "" {
				start := p.i // "a Boeing 737 on a seven mile final"
				for p.i < len(p.ws) && !p.instructionNext() {
					p.i++
				}
				if strings.Contains(strings.Join(text(p.ws[start:p.i]), " "), "final") {
					p.traffic = "traffic " + strings.TrimPrefix(strings.Join(text(p.ws[start:p.i]), " "), "traffic ")
				} else {
					p.i = start
				}
			}
			p.add(order.Order{Kind: order.LineUp, Runway: r, At: at, Traffic: p.traffic})
			p.traffic = ""
		case p.take("cleared to land", "clear to land", "cleared for landing"):
			r, _ := p.useRunway("landing clearance")
			p.add(order.Order{Kind: order.Land, Runway: r, Wind: p.wind, Sequence: p.seq})
			p.wind = ""
		case p.take("maintain vfr", "maintain v f r", "remain vfr", "maintain victor foxtrot romeo", "proceed vfr", "vfr departure approved", "vfr"):
			p.visual()
		case p.take("cleared to", "clear to", "cleared"):
			p.clearance()
		case p.take("go around"):
			p.add(order.Order{Kind: order.GoAround})
		case len(p.orders) > 0 && p.orders[len(p.orders)-1].Kind == order.GoAround && p.take("climb and maintain", "climb maintain", "climb to", "maintain", "climb"):
			// The altitude goes with it: "go around, climb and maintain two thousand".
			if a := p.altitude(); a > 0 {
				p.orders[len(p.orders)-1].Altitude = a
			}
		case p.take("fly runway heading", "runway heading"):
			p.straight = true
		case p.take("fly heading", "turn left heading", "turn right heading"):
			h, _ := strconv.Atoi(p.number(3))
			p.add(order.Order{Kind: order.Radar, Heading: h, Text: fmt.Sprintf("H%03d", h)})
		case p.take("taxi to parking", "taxi to the ramp", "taxi to ramp", "taxi to the gate", "taxi to gate", "taxi to your gate",
			"taxi to the terminal", "taxi to stand", "taxi in"):
			o := order.Order{Kind: order.TaxiPark}
			p.route(&o)
			p.add(o)
		case p.take("continue taxi", "continue taxiing", "continue taxing", "continue your taxi", "continue the taxi", "resume taxi", "continue via"):
			p.add(order.Order{Kind: order.Continue})
		case p.take("continue approach"):
			p.add(order.Order{Kind: order.ContinueApch})
		case p.take("continue"):
			// What it is that goes on is one word, and one that is not
			// recognized must not turn a taxi into an approach.
			if p.i < len(p.ws) && !slices.Contains(goesOn, p.ws[p.i].text) && !filler[p.ws[p.i].text] {
				p.fail("continue what?")
				p.i++
				continue
			}
			p.add(order.Order{Kind: order.ContinueApch})
		case p.take("taxi"):
			p.skipFiller()
			p.take("out", "over", "back", "out to", "over to", "down to", "back to", "out to the", "over to the")
			if p.take("runway") {
				p.runwayName()
			}
			o := order.Order{Kind: order.Taxi, Runway: p.runway, At: p.at}
			p.runway, p.at = "", ""
			p.route(&o)
			if o.Runway == "" {
				p.fail("taxi without a destination")
			}
			p.add(o)
		case p.denies():
		case p.take("hold position", "stop"):
			p.holds()
		case p.take("hold short of runway", "hold short runway", "hold short of", "hold short", "short of runway", "short of"):
			p.shortOf()
		case p.take("cross runway", "cross"):
			if r, ok := p.runwayID(); ok {
				o := order.Order{Kind: order.Cross, Runway: r}
				if p.take("at") {
					o.At = p.taxiway()
				}
				p.add(o)
			}
		case p.take("turn left at", "turn right at", "turn left on", "turn right on", "exit at", "exit on", "exit left at",
			"exit right at", "next left at", "turn left", "turn right", "exit left on", "exit right on", "exit left", "exit right", "exit", "left on", "right on", "left at", "right at"):
			p.take("taxiway")
			if t := p.taxiway(); t != "" {
				p.add(order.Order{Kind: order.Exit, At: t})
			} else {
				p.fail("exit where?")
			}
		case p.take("contact", "monitor", "switch to"):
			p.contact()
		case p.take("say again"):
			p.add(order.Order{Kind: order.SayAgain})
		case p.take("say fuel remaining", "say your fuel remaining", "say remaining fuel", "say fuel"):
			p.add(order.Order{Kind: order.Say, Text: "fuel"})
			p.take("in minutes", "in time")
		case p.take("say souls on board", "say souls", "say number of souls on board", "say people on board"):
			p.add(order.Order{Kind: order.Say, Text: "souls"})
		case p.take("say intentions", "say your intentions", "what are your intentions"):
			p.add(order.Order{Kind: order.Say, Text: "intentions"})
		case p.take("say flight conditions", "say your flight conditions"):
			p.add(order.Order{Kind: order.Say, Text: "conditions"})
		case p.take("say gate number", "say your gate number", "say gate", "say parking"):
			p.add(order.Order{Kind: order.Say, Text: "gate"})
		case p.take("say information you have", "which information do you have", "what information do you have", "say atis", "which atis do you have"):
			p.add(order.Order{Kind: order.Say, Text: "atis"})
		case p.take("verify you have information", "confirm you have information", "do you have information", "advise you have information",
			"advise when you have information", "information", "atis information", "atis"):
			if l := p.letter(); l != "" {
				p.take("is now current", "is current", "now current", "current")
				p.add(order.Order{Kind: order.Information, Text: l})
			} else {
				p.skipped = append(p.skipped, "information")
			}
		case p.take("altimeter setting", "altimeter"):
			p.take("is", "now")
			n := p.number(4)
			if len(n) == 2 && p.take("point", "decimal") {
				n += p.number(2)
			}
			if len(n) == 4 && (n[:2] == "28" || n[:2] == "29" || n[:2] == "30" || n[:2] == "31") {
				if k := len(p.orders) - 1; k >= 0 && p.orders[k].Kind == order.Information && p.orders[k].Altimeter == "" {
					p.orders[k].Altimeter = n[:2] + "." + n[2:]
				} else {
					p.add(order.Order{Kind: order.Information, Altimeter: n[:2] + "." + n[2:]})
				}
			} else {
				p.fail("altimeter setting not heard")
			}
		case p.take("squawk ident", "ident"):
			p.add(order.Order{Kind: order.Transponder, Text: "ident"})
		case p.take("squawk altitude", "squawk mode charlie", "transponder on", "squawk normal", "turn on your transponder", "turn your transponder on", "check transponder on", "check your transponder", "check transponder"):
			p.add(order.Order{Kind: order.Transponder, Text: "altitude"})
		case p.take("squawk standby", "squawk stand by"):
			p.add(order.Order{Kind: order.Transponder, Text: "standby"})
		case p.take("reset transponder", "reset your transponder", "recycle transponder", "recycle your transponder", "cycle your transponder"):
			o := order.Order{Kind: order.Transponder, Text: "reset"}
			p.skipFiller()
			if p.take("squawk", "code") {
				o.Squawk = p.code()
			}
			p.add(o)
		case p.take("squawk", "squawking", "reset squawk", "change squawk to"):
			o := order.Order{Kind: order.Transponder, Squawk: p.code()}
			p.skipFiller()
			if p.take("ident") {
				o.Text = "ident"
			}
			p.add(o)
		case p.take("verify altitude", "verify your altitude", "say altitude", "say your altitude"):
			p.add(order.Order{Kind: order.Transponder, Text: "say altitude"})
		case p.take("stand by", "standby"):
			p.add(order.Order{Kind: order.StandBy})
		case p.take("unable"):
			p.add(order.Order{Kind: order.Unable})
			p.i = len(p.ws)
		case p.take("runway"):
			p.runwayName()
		case filler[p.ws[p.i].text]:
			p.i++
		default:
			p.skipped = append(p.skipped, p.ws[p.i].text)
			p.i++
		}
	}
	p.puts()
	for _, t := range p.shorts {
		p.add(order.Order{Kind: order.HoldShort, At: t})
	}
	if p.traffic != "" && p.err == "" {
		if n := len(p.orders); n > 0 {
			p.orders[n-1].Traffic = p.traffic
		} else {
			p.add(order.Order{Kind: order.Traffic, Traffic: p.traffic})
		}
	}
	// Whom to wait for comes after where to go, and how fast after both.
	slices.SortStableFunc(p.orders, func(a, b order.Order) int { return later(a) - later(b) })
	if p.seq > 0 && p.err == "" {
		// A place in the sequence is something to wait for. With a landing
		// clearance it is part of that.
		if i := slices.IndexFunc(p.orders, func(o order.Order) bool { return o.Kind == order.StandBy }); i >= 0 {
			p.orders[i].Sequence = p.seq
		} else if len(p.orders) == 0 && p.runway == "" {
			p.add(order.Order{Kind: order.StandBy, Sequence: p.seq})
		}
	}
	if p.wind != "" && p.err == "" && p.runway == "" && len(p.orders) == 0 {
		p.add(order.Order{Kind: order.Information, Wind: p.wind})
	}
	if p.runway != "" && p.err == "" && len(p.orders) == 0 {
		p.fail("runway %s, and then what?", p.runway)
	}
}

func later(o order.Order) int {
	switch o.Kind {
	case order.GiveWay:
		return 1
	case order.Expedite, order.Report:
		return 2
	case order.Remark:
		return 3
	}
	return 0
}

func windText(ws []word) string {
	var d string
	var out []string
	for _, w := range ws {
		if w.digit {
			d += w.text
			continue
		}
		if d != "" {
			out, d = append(out, d), ""
		}
		out = append(out, w.text)
	}
	if d != "" {
		out = append(out, d)
	}
	return strings.Join(out, " ")
}

// shortOf reads what is to be held short of: a runway or a taxiway.
func (p *parser) shortOf() {
	p.skipFiller()
	if p.i < len(p.ws) && p.ws[p.i].letter != "" {
		if t := p.taxiway(); t != "" {
			p.add(order.Order{Kind: order.HoldShort, At: t})
		}
	} else if r, ok := p.runwayID(); ok {
		p.add(order.Order{Kind: order.HoldShort, Runway: r})
	}
}

func (p *parser) instructionNext() bool {
	for _, s := range [][]string{{"runway"}, {"line", "up"}, {"cleared"}, {"hold"}, {"cross"}, {"contact"}, {"taxi"}, {"go", "around"}, {"wind"}, {"number"}, {"stand", "by"}, {"standby"}, {"expect"},
		{"give", "way"}, {"follow"}, {"behind"}, {"caution"}, {"continue"}, {"monitor"}, {"squawk"}, {"altimeter"}, {"fly"}, {"turn"}, {"advise"}, {"report"}, {"expedite"}, {"do", "you"},
		{"readback"}, {"push"}, {"pushback"}, {"exit"}, {"say"}, {"no", "delay"}, {"have", "a"}, {"thanks"}, {"thank"}} {
		if p.has(p.i, s...) {
			return true
		}
	}
	return false
}

func (p *parser) contact() {
	was := p.i // a telephone number has more digits than a frequency
	if st := p.station(); st != "" {
		p.i += len(strings.Fields(st))
		if n := p.deviation(); n != "" {
			p.i = len(p.ws)
			p.add(order.Order{Kind: order.PilotDeviation, Position: st, Text: n})
			return
		}
	}
	p.i = was
	o := order.Order{Kind: order.Contact}
	names := []struct{ said, pos string }{{"ground", "ground"}, {"tower", "tower"}, {"departure", "departure"}, {"approach", "approach"},
		{"clearance delivery", "clearance"}, {"clearance", "clearance"}, {"center", "center"}, {"potomac", "departure"}}
	for range 3 {
		for _, n := range names {
			if o.Position == "" && p.take(n.said) {
				o.Position = n.pos
			} else if o.Position != "" && p.take(n.said) {
				o.Position = n.pos // "potomac approach"
			}
		}
		if o.Position == "" && !p.take("richmond", "washington", "the") {
			break
		}
	}
	o.Frequency = p.frequency()
	if o.Position == "ground" && o.Frequency == "" && p.take("point") {
		// "Contact ground point niner" is 121.9 (7110.65 2-1-17b2(c)).
		o.Frequency = "121." + channel(p.number(3))
	}
	if o.Position == "" && o.Frequency == "" {
		p.fail("contact whom?")
		return
	}
	if o.Frequency != "" && !channelled(o.Frequency) {
		p.fail("no such frequency as %s", o.Frequency)
		return
	}
	p.add(o)
}

// visual reads what a VFR departure is told: "maintain VFR at or below two
// thousand, departure frequency ..., squawk ...".
func (p *parser) visual() {
	o := order.Order{Kind: order.ClearVFR}
	for p.i < len(p.ws) && p.err == "" {
		switch {
		case p.take("at or below", "at and below", "at or under", "not above", "maintain"):
			if a := p.altitude(); a > 0 {
				o.Altitude = a
			}
		case p.take("departure frequency", "departure on", "departure"):
			o.Frequency = p.frequency()
			p.wholeFrequency(o.Frequency)
		case p.take("squawk"):
			o.Squawk = p.code()
		case p.has(p.i, "contact"), p.has(p.i, "readback"):
			p.add(o)
			return
		default:
			p.i++
		}
	}
	p.add(o)
}

// clearance reads an IFR clearance after "cleared to".
func (p *parser) clearance() {
	o := order.Order{Kind: order.ClearIFR}
	var dest []string
	// "Cleared for kickoff" is a takeoff clearance that was not heard well.
	// An approach is the radar controller's to clear for.
	if p.has(p.i, "for") || p.has(p.i, "direct") || p.runway != "" || len(p.ws) > p.i && p.ws[p.i].text != "to" && slices.ContainsFunc(p.ws[p.i:], func(w word) bool { return w.text == "approach" }) &&
		slices.ContainsFunc(p.ws[p.i:min(p.i+2, len(p.ws))], func(w word) bool {
			return slices.Contains([]string{"ils", "visual", "rnav", "rnp", "gps", "localizer", "vor", "i", "r", "straight", "approach", "contact"}, w.text)
		}) {
		p.fail("cleared for what?")
		return
	}
	for p.i < len(p.ws) && !slices.Contains([]string{"airport", "via", "as", "then", "climb", "maintain", "squawk", "departure"}, p.ws[p.i].text) {
		dest = append(dest, p.ws[p.i].text)
		p.i++
	}
	o.Dest = strings.Join(dest, " ")
	if slices.Contains(dest, "runway") || slices.Contains(dest, "push") { // no place is called that
		p.fail("cleared for what?")
		return
	}
	for p.i < len(p.ws) && p.err == "" {
		switch {
		case p.take("climb and maintain", "maintain", "climb via sid", "climb via the sid"):
			if a := p.altitude(); a > 0 {
				o.Altitude = a
			}
		case p.take("expect"):
			for p.i < len(p.ws) && !slices.Contains([]string{"departure", "squawk", "maintain"}, p.ws[p.i].text) || p.i > 0 && p.i < len(p.ws) && p.ws[p.i-1].text == "after" {
				p.i++
			}
		case p.take("departure frequency", "departure on"):
			o.Frequency = p.frequency()
			p.wholeFrequency(o.Frequency)
		case p.take("departure"):
			if fq := p.frequency(); fq != "" {
				o.Frequency = fq
				p.wholeFrequency(fq)
			} else if o.Procedure == "" {
				o.Procedure = p.procedure()
			}
		case p.take("squawk"):
			if o.Squawk = p.number(4); len(o.Squawk) != 4 {
				p.fail("squawk code not heard")
			}
		case p.has(p.i, "contact") || p.has(p.i, "push"):
			p.add(o)
			return
		default:
			// The rest of the route is as filed. Four digits are no part of
			// one: they are the code, and the word before them was lost.
			if n := p.digits(); n == 4 && o.Squawk == "" {
				p.fail("squawk code not heard")
			} else {
				p.i += max(n, 1)
			}
		}
	}
	p.add(o)
}

// wholeFrequency asks again if more digits follow a frequency, or if there is
// none like it: then a code runs on from it, and the word between was lost.
func (p *parser) wholeFrequency(f string) {
	if f != "" && (!channelled(f) || p.digits() > 0) {
		p.fail("frequency and squawk code not heard apart")
	}
}

// code reads the four digits of a transponder code.
func (p *parser) code() string {
	p.skipFiller()
	c := p.number(4)
	if len(c) != 4 || strings.ContainsAny(c, "89") || p.digits() > 0 {
		p.fail("squawk code not heard")
	}
	return c
}

// digits counts the digits that come next.
func (p *parser) digits() int {
	n := 0
	for p.i+n < len(p.ws) && p.ws[p.i+n].digit {
		n++
	}
	return n
}

// procedure returns the name before the word "departure" that was just read,
// such as KALLI7. A name that is not a word is said in the phonetic alphabet,
// as lima uniform charlie yankee lima six, and is read back as its letters.
func (p *parser) procedure() string {
	i := p.i - 2
	number := ""
	for ; i >= 0 && p.ws[i].digit; i-- {
		number = p.ws[i].text + number
	}
	stem := ""
	for ; i >= 0 && p.ws[i].letter != ""; i-- {
		stem = p.ws[i].letter + stem
	}
	if stem == "" {
		if i < 0 || slices.Contains([]string{"airport", "via", "the", "then", "filed", "vectors", "heading"}, p.ws[i].text) {
			return ""
		}
		stem = strings.ToUpper(p.ws[i].text)
	}
	return stem + number
}

// tail reads where the tail is to point after a pushback: "tail south", "tail
// to the south", or "face north", which means the same.
func (p *parser) tail() string {
	compass := []string{"north", "northeast", "east", "southeast", "south", "southwest", "west", "northwest"}
	was := p.i
	p.take("onto alpha", "on to alpha", "onto the ramp")
	nose := false
	switch {
	case p.take("tail to the", "tail facing", "tail", "tale"):
	case p.take("nose to the", "nose", "facing", "face", "facing to the"):
		nose = true
	default:
		p.i = was
		return ""
	}
	for i := len(compass) - 1; i >= 0; i-- {
		c := compass[i]
		two := ""
		if len(c) > 5 {
			two = c[:5] + " " + c[5:]
		}
		if p.take(c) || two != "" && p.take(two) {
			if nose {
				c = compass[(i+4)%8]
			}
			return c
		}
	}
	p.i = was
	return ""
}
