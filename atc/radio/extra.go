package radio

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mmp/vice/atc/order"
)

// What a controller says that is no clearance: about a readback, about other
// traffic, questions, and the things that people say to each other. Most of
// it changes nothing that the aircraft does, but none of it may keep the rest
// of a transmission from being understood.

// How a correction or a question about a readback is said.
var (
	wrongSaid = []string{"readback is incorrect", "readback incorrect", "readback not correct", "readback is not correct", "readback was incorrect", "readback is wrong", "readback wrong",
		"incorrect readback", "wrong readback", "bad readback", "that is incorrect", "thats incorrect", "that was incorrect", "that is not correct", "thats not correct", "that is wrong", "thats wrong",
		"that was wrong", "not correct", "incorrect", "i say again", "negative that is incorrect", "negative thats incorrect"}
	againSaid = []string{"readback all of the", "readback all the", "readback all", "readback the", "readback your", "readback that", "readback", "say again your readback", "say your readback again", "say again the readback",
		"i need a full readback", "need a full readback", "need a readback", "i need a readback", "full readback", "complete your readback", "finish your readback", "i did not get", "i didnt get", "i did not hear", "i didnt hear", "i did not copy", "i didnt copy",
		"you did not readback", "you didnt readback", "you did not say", "you didnt say", "you missed", "you forgot", "you left out", "i missed"}
	rightSaid = []string{"readback correct", "readback is correct", "your readback is correct", "good readback", "that is correct", "thats correct", "that is all correct", "that is affirmative",
		"thats affirmative", "affirmative thats correct", "correct", "affirm", "yes sir", "yes maam", "yes"}
	// items are what can be missing from a readback, and what they are called.
	items = []struct {
		said []string
		name string
	}{
		{[]string{"hold short instructions", "hold short instruction", "hold short clearance", "holding instructions", "hold short"}, "hold short"},
		{[]string{"squawk code", "transponder code", "squawk", "code", "transponder"}, "squawk"},
		{[]string{"departure frequency", "frequency"}, "frequency"},
		{[]string{"runway assignment", "runway number", "runway"}, "runway"},
		{[]string{"taxi route", "taxi instructions", "taxi clearance", "route", "taxiways", "taxi"}, "route"},
		{[]string{"initial altitude", "altitude"}, "altitude"},
		{[]string{"heading"}, "heading"},
		{[]string{"clearance", "instructions", "last part", "last", "everything", "end", "first part", "rest", "part"}, "everything"},
	}
	courtesies = []string{"good morning", "good afternoon", "good evening", "good night", "good day", "have a good flight", "have a safe flight", "have a nice flight", "have a great flight",
		"have a good 1", "have a good day", "have a nice day", "have a great day", "have a good night", "have a good evening", "have a safe 1", "safe flight", "safe travels", "thank you very much", "thank you", "thanks for the help",
		"thanks for your help", "thanks", "sorry about that", "sorry about the delay", "sorry for the delay", "sorry", "appreciate it", "appreciate the help", "appreciate your patience", "youre welcome", "you are welcome",
		"no problem", "no worries", "see you", "so long", "bye", "welcome to richmond", "welcome to norfolk", "welcome to washington", "welcome to raleigh", "welcome back", "welcome", "nice job", "great job", "good job", "hello", "howdy", "hi"}
	quick = []string{"expedite", "without delay", "no delay please", "no delay", "immediately", "expedite your taxi", "as fast as you can", "keep it moving", "keep your speed up", "best speed", "quickly"}
)

// corrective reads the values that somebody gives to put a readback right:
// "negative, squawk four two three one", "readback incorrect, hold short of
// runway one six".
func (p *parser) corrective() bool {
	if p.fix == nil {
		return false
	}
	switch {
	case p.take("it is", "its", "it should be", "should be", "that is", "thats", "that was", "you are", "youre", "you will", "will be", "will", "make that", "i said", "again", "it"):
	case p.take("not"): // "runway two, not two zero"
		p.take("runway", "taxiway", "squawk", "heading")
		for p.i < len(p.ws) && (p.ws[p.i].digit || p.ws[p.i].letter != "" || p.ws[p.i].text == "point") {
			p.i++
		}
	case p.take("departure frequency is", "departure frequency", "frequency is", "frequency"):
		if f := p.frequency(); f != "" && channelled(f) {
			p.fix.Frequency, p.fixed = f, true
		} else {
			p.fail("frequency not heard")
		}
	case p.take("squawk is", "squawking", "code is", "code"):
		p.fix.Squawk, p.fixed = p.code(), true
	case p.take("altitude is", "initial altitude is", "climb and maintain", "maintain"):
		if a := p.altitude(); a > 0 {
			p.fix.Altitude, p.fixed = a, true
		} else {
			p.fail("altitude not heard")
		}
	case p.take("via", "taxi via"):
		var o order.Order
		p.route(&o)
		p.fix.Via, p.fixed = o.Via, true
		p.fix.Cross, p.fix.HoldShort = append(p.fix.Cross, o.Cross...), append(p.fix.HoldShort, o.HoldShort...)
	case p.i < len(p.ws) && p.ws[p.i].digit && p.digits() == 4:
		p.fix.Squawk, p.fixed = p.code(), true
	case p.i < len(p.ws) && p.ws[p.i].digit && p.digits() == 3 && p.has(p.i+3, "point"):
		if f := p.frequency(); f != "" && channelled(f) {
			p.fix.Frequency, p.fixed = f, true
		} else {
			p.fail("no such frequency")
		}
	default:
		return false
	}
	return true
}

// puts settles what a transmission about a readback was: the values alone, or
// the whole of an instruction once more.
func (p *parser) puts() {
	if p.fix == nil || p.err != "" {
		return
	}
	for _, t := range p.shorts {
		p.orders = append(p.orders, order.Order{Kind: order.HoldShort, At: t})
	}
	p.shorts = nil
	if p.runway != "" {
		p.fix.Runway, p.fix.At, p.fixed = p.runway, p.at, true
		p.runway, p.at = "", ""
	}
	if p.fix.Runway != "" && len(p.fix.Via) > 0 {
		p.orders = append(p.orders, order.Order{Kind: order.Taxi, Runway: p.fix.Runway, At: p.fix.At, Via: p.fix.Via, HoldShort: p.fix.HoldShort, Cross: p.fix.Cross})
	}
	var rest []order.Order
	for _, o := range p.orders {
		switch {
		case o.Kind == order.Transponder && o.Squawk != "" && o.Text == "":
			p.fix.Squawk, p.fixed = o.Squawk, true
		case o.Kind == order.HoldShort && o.Runway != "":
			p.fix.HoldShort, p.fixed = append(p.fix.HoldShort, o.Runway), true
		default:
			rest = append(rest, o)
		}
	}
	whole := slices.ContainsFunc(rest, func(o order.Order) bool { return !o.Aside() })
	if whole { // it was all said again; what stood alone goes with it
		return
	}
	if len(rest) > 0 && !p.fixed && (p.fix.Text == "negative" || p.fix.Kind == order.ReadBack) {
		p.orders = rest // "negative, stand by"
		return
	}
	if p.fix.Kind == order.ReadBack && !p.fixed && p.fix.Text == "" {
		p.fail("verify what?")
	}
	p.orders = append([]order.Order{*p.fix}, rest...)
}

// extra takes what is no clearance. It returns false if something else comes
// next.
func (p *parser) extra() bool {
	first := p.i == p.from
	switch {
	case p.corrective():

	case p.take("i have an amendment to your clearance", "amendment to your clearance", "amendment to clearance", "amend your clearance", "change to your clearance", "revision to your clearance", "revised clearance", "correction to your clearance", "there is a change to your clearance"):
		if p.i >= len(p.ws) || p.has(p.i, "advise") || p.has(p.i, "when") || p.has(p.i, "ready") { // "advise when ready to copy"
			p.i = len(p.ws)
			p.add(order.Order{Kind: order.Say, Text: "copy"})
			break
		}
		p.fix = &order.Order{Kind: order.ReadBack}
	case p.take("hold for release", "youre released in", "you are released in", "release in", "expect release in", "expect release"):
		p.take("expect further clearance", "expect release", "expect further", "expect")
		p.take("in", "at", "approximately", "about")
		n := p.number(4)
		p.take("minutes", "minute", "zulu", "minute delay", "minutes delay")
		o := order.Order{Kind: order.StandBy, Text: "hold for release"}
		if m, _ := strconv.Atoi(n); m > 0 && len(n) < 3 {
			o.Text = fmt.Sprintf("expect %d minutes", m)
		}
		p.add(o)
	case p.take("traffic no factor", "traffic is no factor", "traffic no longer a factor", "that traffic is no factor", "no factor"):
		p.remark("no factor")
	case p.take("stop altitude squawk", "stop altitude", "stop squawk", "stop mode charlie"):
		p.remark("stop altitude squawk")
	case p.take("make short approach", "short approach approved", "short approach"):
		p.remark("short approach")
	case p.take("reduce to final approach speed", "slow to final approach speed", "final approach speed", "reduce to your final approach speed", "slowest practical speed", "minimum approach speed", "reduce speed to minimum"):
		p.remark("final approach speed")
	case p.take("do you have the runway in sight", "do you have the runway", "runway in sight", "do you have the field in sight", "do you have the field", "do you have the airport in sight", "do you see the runway"):
		p.add(order.Order{Kind: order.Say, Text: "field"})
	case p.take("verify you have the current atis", "verify you have the atis", "do you have the current atis", "do you have the atis", "do you have current information", "confirm you have the current atis", "confirm you have the atis", "which atis do you have", "what atis do you have", "say atis",
		"verify you have the current information", "do you have the current information", "do you have the weather", "do you have the current weather", "verify you have the weather", "verify you have current information"):
		p.add(order.Order{Kind: order.Say, Text: "atis"})
	// About a readback.
	case p.take(rightSaid...):
		p.add(order.Order{Kind: order.ReadbackCorrect})
	case p.take(wrongSaid...), first && p.take("negative"), first && p.has(p.i, "wrong") && p.take("wrong"):
		if p.fix == nil {
			p.fix = &order.Order{Kind: order.ReadbackIncorrect}
			if p.ws[p.i-1].text == "negative" {
				p.fix.Text = "negative"
			}
		} else if p.fix.Kind == order.ReadbackIncorrect {
			p.fix.Text = "" // "negative, that is incorrect"
		}
	case p.has(p.i, "verify", "you", "have", "information"), p.has(p.i, "confirm", "you", "have", "information"),
		p.has(p.i, "verify", "altitude"), p.has(p.i, "verify", "your", "altitude"):
		return false
	case p.take("verify", "confirm"):
		p.take("you will be", "you will", "youll be", "youll", "you are", "youre", "you have", "you", "that is")
		if p.i >= len(p.ws) {
			p.fail("verify what?")
			break
		}
		p.fix = &order.Order{Kind: order.ReadBack}
		if p.has(p.i, "ready") {
			p.fix = nil
			return p.extra()
		}
		if n := p.item(); n != "" && p.i >= len(p.ws) {
			p.fix.Text = n
		} else if n != "" { // the value follows, which its name goes with
			for p.i > 0 && !p.has(p.i-1, "verify") && !p.has(p.i-1, "confirm") {
				p.i--
			}
			p.take("you will be", "you will", "youll be", "youll", "you are", "youre", "you have", "you", "that is")
		}
	case p.take(againSaid...):
		p.fix = nil
		o := order.Order{Kind: order.ReadBack, Text: "everything"}
		p.take("to", "the", "your", "all", "back")
		if n := p.item(); n != "" {
			o.Text = n
		}
		for p.i < len(p.ws) && (filler[p.ws[p.i].text] || slices.Contains([]string{"back", "again", "part", "instructions", "readback", "in", "me", "that"}, p.ws[p.i].text)) {
			p.i++
		}
		p.add(o)
	case p.has(p.i, "say", "again") && p.i+2 < len(p.ws):
		p.i += 2
		p.take("your", "the")
		if n := p.item(); n != "" {
			p.add(order.Order{Kind: order.ReadBack, Text: n})
		} else {
			p.add(order.Order{Kind: order.SayAgain})
			if p.take("all after", "all before", "everything after") {
				p.i = len(p.ws)
			}
			p.take("please")
		}

	// Taking back what was said.
	case first && p.has(p.i, "disregard"):
		p.i = len(p.ws)
		p.add(order.Order{Kind: order.Disregard})

	// Other traffic.
	case !p.has(p.i, "let", "me") && p.take("give way to", "yield to", "give way", "yield", "pass behind", "wait for", "let"):
		p.traffics("give way")
	case p.take("follow", "you will follow", "youll follow", "you are following", "youre following", "taxi behind", "behind", "after"):
		p.traffics("follow")
	case p.take("do you have the traffic in sight", "do you have that traffic in sight", "do you have traffic in sight", "do you have him in sight", "do you have them in sight", "do you have it in sight", "do you see the traffic", "do you see that traffic", "do you see him",
		"do you see them", "do you have the traffic", "do you have that traffic", "report traffic in sight", "report the traffic in sight", "report that traffic in sight", "traffic in sight"):
		if n := len(p.orders); n > 0 && p.orders[n-1].Traffic != "" {
			break // the crew says so when it is told of the traffic
		}
		if n := len(p.orders); n == 0 || p.orders[n-1].Kind != order.Traffic {
			p.add(order.Order{Kind: order.Traffic, Traffic: p.traffic})
			p.traffic = ""
		}
	case p.take("caution wake turbulence", "caution the wake turbulence", "wake turbulence", "caution wake"):
		start := p.i // "from the departing heavy Boeing 767"
		for p.i < len(p.ws) && !p.instructionNext() {
			p.i++
		}
		p.remark(strings.TrimSpace("caution wake turbulence " + said(p.ws[start:p.i])))
	case p.take("caution jet blast", "caution the jet blast", "caution birds", "caution"):
		start := p.i
		for p.i < len(p.ws) && !p.instructionNext() {
			p.i++
		}
		p.remark(strings.TrimSpace("caution " + said(p.ws[start:p.i])))
	case p.take("low altitude alert", "terrain alert"):
		p.i = len(p.ws)
		p.add(order.Order{Kind: order.Say, Text: "check altitude"})

	// Questions and small talk.
	case p.take("radio check", "how do you hear me", "how do you hear", "how do you read me", "how do you read", "do you read me", "do you read", "do you hear me", "how copy", "do you copy", "are you there", "are you with me", "are you still there", "are you up", "are you on frequency", "are you on"):
		if !slices.ContainsFunc(p.orders, func(o order.Order) bool { return o.Kind == order.RadioCheck }) {
			p.add(order.Order{Kind: order.RadioCheck})
		}
	case p.take("i read you loud and clear", "read you loud and clear", "loud and clear", "read you five by five", "five by five", "i hear you fine", "hear you fine", "got you loud and clear", "i hear you", "i read you", "copy that", "copied", "copy", "understood"):
		p.remark("loud and clear")
	case p.take("radar contact"):
		start := p.i // where: "five miles west of Richmond"
		for p.i < len(p.ws) && !p.instructionNext() && !slices.Contains([]string{"climb", "descend", "maintain", "proceed", "turn", "fly"}, p.ws[p.i].text) {
			p.i++
		}
		p.remark(strings.TrimSpace("radar contact " + said(p.ws[start:p.i])))
	case p.asks():
	case p.reports():
	case p.take(quick...):
		if !slices.ContainsFunc(p.orders, func(o order.Order) bool { return o.Kind == order.Expedite }) {
			p.add(order.Order{Kind: order.Expedite})
		}
	case p.take(courtesies...):
		p.polite = true

	// Other ways to say what there is a word for.
	case p.take("just hold right there", "hold right there", "just hold there", "hold there", "hold it there", "hold it right there", "hold your position", "hold in position", "hold in place", "stay there", "stay where you are", "just hold position", "stop there", "stop right there", "stop taxiing", "stop taxi", "stop immediately", "hold up", "wait there"):
		p.take("for a second", "for a minute", "for a moment", "for me", "for traffic", "for now")
		p.add(order.Order{Kind: order.HoldPosition})
	case p.take("give me a second", "give me a minute", "give me a moment", "just a second", "just a moment", "1 moment", "1 second", "ill get back to you", "i will get back to you", "ill be right with you", "ill be with you shortly", "ill call you back", "i will call you back", "hang on"):
		p.add(order.Order{Kind: order.StandBy})
	case p.has(p.i, "give", "me") && p.i+3 < len(p.ws) && p.ws[p.i+2].digit:
		p.i += 2
		n := p.number(2)
		if p.take("more minutes", "minutes", "minute") {
			p.add(order.Order{Kind: order.StandBy, Text: "expect " + n + " minutes"})
		} else {
			p.fail("give me what?")
		}
	case p.take("you can push back", "you can push", "go ahead and push back", "go ahead and push", "cleared to push back", "cleared to pushback", "cleared to push", "cleared for pushback", "cleared for push back", "cleared for push", "clear to push", "push is approved", "pushback is approved",
		"push back is approved", "push back at your discretion", "pushback at your discretion", "start and push approved", "startup and push approved", "start up and pushback approved", "startup and pushback approved", "approved to push", "approved for pushback", "approved for push", "okay to push"):
		p.take("whenever you are ready", "whenever youre ready", "whenever ready", "when you are ready", "when youre ready", "when ready", "at your discretion", "when able")
		p.take("and start", "and start up")
		p.add(order.Order{Kind: order.Push, Tail: p.tail()})
	case p.take("start up approved", "startup approved", "engine start approved", "start approved", "start up at your discretion", "start at your discretion", "start engines at your discretion"):
		p.remark("start approved")
	case p.has(p.i, "cleared", "to", "taxi"), p.has(p.i, "clear", "to", "taxi"):
		p.i += 2 // the taxi follows
	case p.take("cleared to cross", "clear to cross"):
		p.i-- // the crossing follows
	case p.take("progressive taxi", "go ahead and", "you can go ahead and", "you can", "you may", "id like you to", "i need you to", "i want you to", "im going to have you", "im gonna have you", "ill have you", "would you", "could you", "can you please", "okay", "ok", "alright", "all right", "when able", "if able", "when youre able", "when you are able", "at your convenience",
		"lets", "just", "actually", "also", "sir", "maam", "captain", "yeah", "well", "so", "but", "from there", "after that", "shortly", "when youre ready", "when you are ready", "when ready", "whenever youre ready", "for you"):
	case p.take("go ahead with your request", "go ahead", "say your request", "say request", "say what you need", "what can i do for you", "what do you need", "how can i help"):
		p.add(order.Order{Kind: order.Say, Text: "request"})
	case p.take("taxi back to the gate", "taxi back to your gate", "taxi back to gate", "taxi back to parking", "taxi back to the ramp", "return to the gate", "return to your gate", "return to parking", "taxi to your parking", "taxi to the parking", "proceed to the gate", "proceed to parking", "taxi to your stand"):
		o := order.Order{Kind: order.TaxiPark}
		p.route(&o)
		p.add(o)
	case p.take("cleared for the option", "cleared the option", "clear for the option", "cleared for option"):
		p.option("option")
	case p.take("cleared touch and go", "cleared for touch and go", "cleared for a touch and go", "cleared for the touch and go", "cleared stop and go", "cleared for stop and go"):
		p.option("touch and go")
	case p.take("cleared low approach", "cleared for low approach", "cleared for a low approach", "low approach approved", "cleared for the low approach"):
		p.option("low approach")
	case p.exits():
	case p.take("radar service terminated", "radar services terminated", "frequency change approved", "change to advisory frequency approved", "squawk vfr"):
		p.remark("frequency change approved")
	case p.take("continue holding", "continue to hold", "continue holding short"):
		p.add(order.Order{Kind: order.StandBy})
	default:
		return false
	}
	return true
}

// item takes the name of a part of a readback.
func (p *parser) item() string {
	for _, it := range items {
		if p.take(it.said...) {
			return it.name
		}
	}
	return ""
}

func (p *parser) option(what string) {
	r, _ := p.useRunway("clearance")
	p.add(order.Order{Kind: order.Land, Runway: r, Wind: p.wind, Sequence: p.seq, Text: what})
	p.wind = ""
}

// remark is something that the crew only takes note of.
func (p *parser) remark(text string) {
	p.add(order.Order{Kind: order.Remark, Text: text})
}

// traffics reads who is to be followed or waited for.
func (p *parser) traffics(how string) {
	start := p.i
	for p.i < len(p.ws) && (p.i == start || !p.instructionNext() && !p.has(p.i, "then")) {
		p.i++
	}
	ws := p.ws[start:p.i]
	for len(ws) > 0 && slices.Contains([]string{"and", "then", "to"}, ws[len(ws)-1].text) {
		ws = ws[:len(ws)-1]
	}
	who := said(ws)
	who = strings.TrimPrefix(who, "the ")
	if who == "" {
		p.fail("%s whom?", how)
		return
	}
	p.add(order.Order{Kind: order.GiveWay, Text: how, Traffic: who})
}

// said puts words together again, with the digits of a number in one.
func said(ws []word) string {
	var b strings.Builder
	for i, w := range ws {
		if i > 0 && !(w.digit && ws[i-1].digit) {
			b.WriteByte(' ')
		}
		b.WriteString(w.text)
	}
	return b.String()
}

// asks reads a question to the crew.
func (p *parser) asks() bool {
	ask := func(what string) bool {
		p.add(order.Order{Kind: order.Say, Text: what})
		return true
	}
	more := func(phrases ...string) bool { // the second half of "say souls and fuel"
		return len(p.orders) > 0 && p.orders[len(p.orders)-1].Kind == order.Say && p.take(phrases...)
	}
	switch {
	case more("fuel remaining in minutes", "fuel remaining in time", "fuel remaining", "fuel on board", "your fuel", "fuel"):
		p.take("in minutes", "in time", "in hours")
		return ask("fuel")
	case more("number of souls on board", "souls on board", "souls", "people on board"):
		return ask("souls")
	case more("intentions"):
		return ask("intentions")
	case more("remaining", "on board"):
		return true
	case p.take("how much fuel do you have", "how much fuel", "whats your fuel", "what is your fuel"):
		p.take("remaining", "on board", "left")
		return ask("fuel")
	case p.take("how many souls on board", "how many souls", "how many people on board", "how many on board"):
		return ask("souls")
	case p.take("say your position", "say position", "say your location", "say location", "say present position", "where are you", "whats your position", "what is your position", "report your position", "report position"):
		p.take("now", "at", "right now")
		return ask("position")
	case p.take("are you ready for an immediate departure", "are you ready for an immediate", "are you ready for immediate departure", "are you ready for immediate takeoff", "are you ready for an immediate takeoff", "ready for an immediate departure", "ready for immediate departure", "ready for an immediate"):
		return ask("ready")
	case p.take("are you ready to copy", "ready to copy your clearance", "advise ready to copy", "advise when ready to copy", "ready to copy", "let me know when ready to copy"):
		p.take("your clearance", "clearance", "a clearance", "a phone number", "a number", "the number", "an amendment", "amendment", "a new route", "a reroute")
		return ask("copy")
	case p.take("how long until youre ready", "how long until you are ready", "how long until ready", "how long till youre ready", "how much longer", "how much time do you need", "when will you be ready", "say when youll be ready", "say ready time", "say time ready", "are you ready", "verify ready", "youre ready", "ready"):
		p.take("to", "for")
		p.take("push back", "pushback", "push", "taxi", "go", "departure", "takeoff", "depart", "start", "the departure")
		p.take("yet", "now")
		return ask("ready")
	case p.take("are you able to accept", "are you able to take", "are you able to use", "are you able", "can you accept", "can you take", "can you use", "can you do", "can you make", "able", "would you like", "would you accept"):
		p.take("an", "a", "the")
		p.take("intersection departure", "intersection", "departure")
		o := order.Order{Kind: order.Say, Text: "able"}
		switch {
		case p.take("runway"):
			p.runwayName()
			o.Runway, o.At = p.runway, p.at
			p.runway, p.at = "", ""
		case p.take("at", "from"):
			if o.At = p.taxiway(); o.At == "" {
				p.fail("able to do what?")
			}
			p.take("intersection")
			if p.take("runway", "for runway", "on runway") {
				p.runwayName()
				o.Runway, p.runway = p.runway, ""
			}
		case slices.Contains([]string{"intersection", "departure"}, p.ws[p.i-1].text):
		case p.take("immediate departure", "immediate takeoff", "immediate", "expedite", "line up and wait"):
		default:
			p.fail("able to do what?")
		}
		p.add(o)
		return true
	case p.take("how is the ride", "hows the ride", "how is your ride", "hows your ride", "hows the ride there", "say ride conditions", "say your ride conditions", "say ride", "say your ride", "any turbulence", "ride report", "how are the rides", "how is it up there"):
		p.take("up there", "so far", "there", "at", "conditions")
		return ask("ride")
	case p.take("any weather deviations needed", "any deviations needed", "do you need any deviations", "do you need any deviation", "do you need to deviate", "do you need a deviation", "need any deviations", "are you going to need any deviations", "any weather ahead", "will you need to deviate"):
		p.take("for weather", "around weather")
		return ask("deviation")
	case p.take("advise intentions", "advise your intentions", "say your intentions", "say intentions", "what are your intentions", "whats your plan", "what would you like to do", "what do you want to do"):
		return ask("intentions")
	case p.take("say your destination", "say destination", "whats your destination", "what is your destination", "where are you going"):
		return ask("destination")
	case p.take("say your aircraft type", "say aircraft type", "say your type", "say type aircraft", "say type", "what type aircraft are you", "what type are you", "what kind of aircraft are you"):
		return ask("type")
	case p.take("say your callsign", "say callsign", "say your call sign", "say call sign", "say your full callsign", "say your full call sign"):
		return ask("callsign")
	case p.take("say your heading", "say heading", "say your present heading", "say present heading"):
		return ask("heading")
	case p.take("say your airspeed", "say airspeed", "say your speed", "say speed", "say your indicated airspeed", "say indicated airspeed"):
		return ask("speed")
	case p.take("say your parking", "say your ramp", "where are you parking", "where are you parked", "whats your gate", "what is your gate", "what gate are you going to", "what gate are you at", "what gate", "which gate"):
		return ask("gate")
	case p.take("is everything okay", "is everything all right", "are you okay", "is everything ok", "do you need assistance", "do you require assistance", "do you need any assistance", "say nature of your emergency", "say nature of emergency", "say the nature of your emergency", "are you declaring an emergency"):
		return ask("trouble")
	case p.take("say reason for the go around", "say reason for go around", "say reason", "why did you go around", "say the reason"):
		return ask("reason")
	}
	return false
}

// reports reads what a crew is to call for: "advise when ready to taxi".
func (p *parser) reports() bool {
	if p.has(p.i, "advise", "you", "contact") || p.has(p.i, "advise", "you", "have") || p.has(p.i, "advise", "when", "you", "have", "information") {
		return false
	}
	if !p.take("advise me when", "advise when", "advise if", "advise", "call me back when", "call me when", "call back when", "call when", "call me back", "call me", "let me know when", "let me know if", "let me know", "report", "say when", "give me a call when", "give us a call when") {
		return false
	}
	p.take("you are", "youre", "you", "are", "your")
	what := ""
	if p.take("ready") {
		what = "ready"
		p.take("to", "for", "with")
		switch {
		case p.take("push back", "pushback", "push"):
			what = "ready to push"
		case p.take("taxi"):
			what = "ready to taxi"
		case p.take("copy"):
			p.take("a phone number", "a number", "your clearance", "clearance", "an amendment", "a new route")
			p.add(order.Order{Kind: order.Say, Text: "copy"})
			return true
		case p.take("the departure", "departure", "takeoff", "depart", "go"):
			what = "ready for departure"
		}
	} else {
		start := p.i
		for p.i < len(p.ws) && (!p.instructionNext() || p.has(p.i, "runway")) {
			p.i++
		}
		if what = said(p.ws[start:p.i]); what == "" {
			p.fail("report what?")
			return true
		}
	}
	p.add(order.Order{Kind: order.Report, Text: what})
	return true
}

// exits reads a way off the runway that is not named.
func (p *parser) exits() bool {
	turn := p.i
	if !p.take("turn left", "turn right", "exit left", "exit right", "exit", "take", "turn off", "make", "next", "first available", "clear the runway", "clear of the runway", "vacate the runway", "vacate", "get off the runway") {
		return false
	}
	side := p.ws[p.i-1].text
	was := p.ws[p.i-1].text
	p.take("off", "at", "on", "the")
	p.take("the")
	switch {
	case p.take("next taxiway", "next available taxiway", "next available", "next exit", "next left", "next right", "next 1", "first available taxiway", "first available", "first taxiway", "first left", "first right", "nearest taxiway", "when able", "when youre able", "the runway"):
	case was == "runway" || was == "vacate":
	case (was == "left" || was == "right") && p.has(turn, "exit") && (p.i >= len(p.ws) || p.ws[p.i].letter == "" && !p.has(p.i, "taxiway")),
		(was == "left" || was == "right") && (p.i >= len(p.ws) || p.instructionNext()):
	case was == "next" && p.take("taxiway", "left", "right"):
	default:
		p.i = turn
		return false
	}
	p.take("on the left", "on the right", "when able", "available", "to the left", "to the right", "taxiway")
	o := order.Order{Kind: order.Exit}
	if side == "left" || side == "right" {
		o.Tail = side
	}
	p.add(o)
	return true
}

// deviation reads the number that a crew is to call, after the station. A
// radio frequency has fewer digits.
func (p *parser) deviation() string {
	n := ""
	for i := p.i; i < len(p.ws); i++ {
		if w := p.ws[i]; w.digit {
			n += w.text
		} else if n != "" && !filler[w.text] && !slices.Contains([]string{"area", "code", "number"}, w.text) {
			break
		}
	}
	switch len(n) {
	case 7:
		return n[:3] + "-" + n[3:]
	case 10:
		return n[:3] + "-" + n[3:6] + "-" + n[6:]
	}
	return ""
}

// station is what the crew is to call about a deviation: "Richmond Tower".
func (p *parser) station() string {
	var w []string
	for _, x := range p.ws[p.i:] {
		if x.digit || slices.Contains([]string{"at", "phone", "telephone", "the", "this", "number", "area", "when", "after", "by", "on", "for"}, x.text) {
			break
		}
		w = append(w, strings.ToUpper(x.text[:1])+x.text[1:])
	}
	if len(w) == 0 || len(w) > 3 {
		return ""
	}
	return strings.Join(w, " ")
}

// brasher reads the notice of a possible pilot deviation.
func (p *parser) brasher() {
	o := order.Order{Kind: order.PilotDeviation}
	for p.i < len(p.ws) {
		if p.take("contact", "call") {
			o.Position, o.Text = p.station(), p.deviation()
			break
		}
		if n := p.deviation(); p.ws[p.i].digit && n != "" {
			o.Text = n
			break
		}
		p.i++
	}
	p.i = len(p.ws)
	p.add(o)
}

// wide are the ways to call everybody who listens.
var wide = regexp2("all aircraft on this frequency", "all aircraft on frequency", "attention all aircraft", "all aircraft", "all stations", "attention everyone", "everyone", "everybody", "all traffic")

func regexp2(names ...string) [][]string {
	var out [][]string
	for _, n := range names {
		out = append(out, strings.Fields(n))
	}
	return out
}

// Everybody reads a transmission to all who listen, or to somebody whose call
// was not made out. known is false if it is to one aircraft.
func Everybody(s string, ctx Context) (r Result, known bool) {
	ws := words(Tidy(s))
	for _, n := range wide {
		if len(ws) < len(n) || !slices.EqualFunc(n, ws[:len(n)], func(a string, b word) bool { return a == b.text }) {
			continue
		}
		p := parser{ws: ws[len(n):], ctx: ctx}
		p.run()
		r = Result{Status: OK, Confidence: 1, Orders: p.orders}
		if p.err != "" || len(p.skipped) > 2 && len(p.orders) == 0 {
			r.Orders = nil // they have heard it, whatever it was
		}
		for _, o := range r.Orders {
			if !o.Aside() && o.Kind != order.Information && o.Kind != order.StandBy && o.Kind != order.HoldPosition {
				return Result{Status: Clarify, Reason: "that has to be said to one aircraft"}, true
			}
		}
		return r, true
	}
	t := " " + strings.Join(text(ws), " ") + " "
	for _, q := range []string{" aircraft calling ", " station calling ", " last aircraft ", " last caller ", " last calling ", " who was that ", " who called ", " who is calling ", " whos calling ", " last call say again ", " blocked say again ", " you were blocked ", " two at once "} {
		if strings.HasPrefix(t, q) || strings.Contains(t, q) && len(ws) < 9 {
			return Result{Status: OK, Confidence: 1, Orders: []order.Order{{Kind: order.SayAgain}}}, true
		}
	}
	return r, false
}

var aboutReadback = func() [][]string {
	var out [][]string
	for _, l := range [][]string{wrongSaid, {"negative"}} {
		for _, s := range l {
			out = append(out, strings.Fields(s))
		}
	}
	return out
}()

// Level reads the altitude in "climb and maintain five thousand", and which way
// it is to be reached. It returns 0 if there is none.
func Level(s string) (way string, feet int) {
	p := parser{ws: words(Tidy(s))}
	for ; p.i < len(p.ws); p.i++ {
		if w := p.ws[p.i].text; w == "climb" || w == "descend" {
			p.i++
			p.take("and maintain", "and", "to and maintain", "to", "maintain", "at pilots discretion maintain", "via")
			p.take("maintain")
			return w, p.altitude()
		}
	}
	return "", 0
}

// Plain takes out of a radar instruction what was said about the readback
// before it, and what is only said to be friendly, neither of which the
// airborne simulation knows. at is where the name of the aircraft ends.
func Plain(s string, roster []Station) string {
	ws := words(TidyFor(s, roster))
	m := address(ws, roster)
	if m.Callsign == "" {
		return s
	}
	i, n := m.used, 0
	for again := true; again; {
		again = false
		for _, f := range aboutReadback {
			if i+n+len(f) <= len(ws) && slices.EqualFunc(f, ws[i+n:i+n+len(f)], func(a string, b word) bool { return a == b.text }) {
				n += len(f)
				again = true
				break
			}
		}
	}
	// Where the aircraft is, "four miles from the final fix", is for the crew only.
	for j := i + n; j < min(len(ws), i+n+3); j++ {
		if t := ws[j].text; (t == "miles" || t == "mile") && j > i+n && ws[j-1].digit {
			for k := j; k < min(len(ws), j+8); k++ {
				if slices.Contains([]string{"turn", "fly", "maintain", "cleared", "cross", "descend", "reduce", "proceed"}, ws[k].text) {
					n = k - i
					break
				}
			}
		}
	}
	if n == 0 || i+n >= len(ws) {
		return s
	}
	var st Station
	for _, x := range roster {
		if x.Callsign == m.Callsign {
			st = x
		}
	}
	name := st.Callsign
	if st.Telephony != "" {
		name = st.Telephony + " " + st.number()
	}
	return fmt.Sprintf("%s %s", name, said(ws[i+n:]))
}

// holds has the aircraft stay where it is. Saying it twice is saying it once.
func (p *parser) holds() {
	for _, o := range p.orders {
		if o.Kind == order.HoldPosition || o.Kind == order.HoldShort {
			return
		}
	}
	p.add(order.Order{Kind: order.HoldPosition})
}

// denies reads what an aircraft must not do. It is never taken for leave to do
// it: what follows is turned into the order to stay clear, or it is not
// understood at all.
func (p *parser) denies() bool {
	from := p.i
	if !p.take("you are not cleared", "you're not cleared", "youre not cleared", "not cleared", "i have not cleared you", "have not cleared you", "i did not clear you", "did not clear you",
		"you are not authorized", "not authorized", "you do not have clearance", "do not have clearance", "no clearance", "do not", "don't", "dont", "you are not", "are not", "not") {
		return false
	}
	p.take("to")
	p.take("for")
	switch {
	case p.take("cross runway", "cross", "enter runway", "enter", "go onto runway", "line up and wait runway", "line up on runway", "line up runway", "line up and wait", "line up"):
		r, ok := p.runwayID()
		if !ok && p.runway != "" {
			r, ok = p.runway, true
		}
		if ok {
			p.add(order.Order{Kind: order.HoldShort, Runway: r})
		} else {
			p.holds()
		}
		p.take("yet")
	case p.take("takeoff", "take off", "push back", "pushback", "push", "taxi", "move", "start", "go"):
		p.take("yet", "clearance")
		p.holds()
	default:
		p.i = from
		p.fail("not understood: %s", strings.Join(text(p.ws[from:]), " "))
	}
	return true
}
