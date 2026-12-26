// Package review looks back at sessions: it assesses how somebody worked and
// follows up on events. It reads nothing but the recorded events, so that
// everything it says can be traced to them.
package review

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/policy"
)

// Nature says what kind of statement something is, because a broken rule, a
// slow answer and bad luck are different things.
type Nature string

const (
	Rule      Nature = "rule"      // a rule of the book or the game
	Craft     Nature = "craft"     // how well something was done
	Outcome   Nature = "outcome"   // what came of it, which may be chance
	Uncertain Nature = "uncertain" // the simulation cannot tell well
)

// Part is one aspect of an assessment.
type Part struct {
	Name     string   `json:"name"`
	Score    int      `json:"score"`
	Weight   int      `json:"weight"`
	Text     string   `json:"text"`
	Evidence []uint64 `json:"evidence,omitempty"` // events
}

// Advice is something to do better, or that was done well.
type Advice struct {
	Text     string   `json:"text"`
	Nature   Nature   `json:"nature"`
	Good     bool     `json:"good,omitempty"`
	Rule     string   `json:"rule,omitempty"`
	Lesson   string   `json:"lesson,omitempty"`
	Evidence []uint64 `json:"evidence,omitempty"`
}

// Report is an assessment of one person in one session.
type Report struct {
	Who          string        `json:"who"`
	From         time.Time     `json:"from"`
	To           time.Time     `json:"to"`
	Score        int           `json:"score"`
	Rated        bool          `json:"rated"` // whether there was enough to go by
	Parts        []Part        `json:"parts"`
	Advice       []Advice      `json:"advice"`
	Instructions int           `json:"instructions"`
	Aircraft     int           `json:"aircraft"`
	Requests     int           `json:"requests"`
	Answer       time.Duration `json:"answer"` // median
	Major        int           `json:"major"`
	Minor        int           `json:"minor"`
	Noted        int           `json:"noted,omitempty"`    // that nobody is held to
	Misheard     int           `json:"misheard,omitempty"` // by the recognizer
	// Rules is what applied on the day.
	Rules policy.Snapshot `json:"rules,omitzero"`
}

// lessonFor names the lesson that covers a rule.
var lessonFor = map[string]string{
	"taxi-route": "ground", "cross-explicit": "ground", "cross-traffic": "ground", "readback-hold-short": "radio", "readback": "radio",
	"luaw": "tower", "same-runway-dep": "tower", "same-runway-arr": "tower", "wake-dep": "tower", "landing-clearance": "tower", "takeoff-phrase": "tower",
	"handoff": "coordination", "relief": "coordination", "ifr-clearance": "clearance", "radar-separation": "radar",
	"vehicle-runway": "ground", "flow-time": "coordination",
}

// LessonFor returns the lesson that covers a rule, or "".
func LessonFor(rule string) string { return lessonFor[rule] }

// prompt lists what pilots ask for, and whether the answer can be expected
// soon. When an aircraft may use a runway depends on the traffic.
var prompt = map[string]bool{"clearance": true, "push": true, "taxi": true, "parking": true, "progress": true, "takeoff": false, "crossing": false, "landing": false}

// Assess judges what somebody did in the events of a session.
func Assess(events []event.Event, who string) Report {
	r := Report{Who: who}
	if len(events) == 0 {
		return r
	}
	r.From, r.To = events[0].Time, events[len(events)-1].Time

	mine := map[string]bool{} // positions
	aircraft := map[string]bool{}
	type ask struct {
		at  time.Time
		seq uint64
	}
	asked := map[string]ask{}
	var waits []time.Duration
	var slow, misheard, unclear, errs, missed, rings, answered, expired []uint64
	var findings []event.Event
	issued := map[string]string{} // clearance -> who
	ringing := map[string]time.Time{}
	var pickup []time.Duration
	for _, e := range events {
		switch e.Type {
		case "shift.begins":
			r.From = e.Time
		case "position.opened":
			mine[e.Entity] = e.Data["staff"] == who
		case "position.combined":
			mine[e.Entity] = mine[e.Data["into"]]
		case "relief.complete":
			mine[e.Entity] = e.Data["on"] == who
		case "radio.transmission":
			if soon, ok := prompt[e.Data["ref"]]; ok && mine[e.Entity] {
				r.Requests++
				if _, ok := asked[e.Actor]; !ok && soon {
					asked[e.Actor] = ask{e.Time, e.Seq}
				}
			}
		case "clearance.issued", "clearance.digital", "radar.command":
			if e.Actor != who && !(e.Type == "radar.command" && mine[e.Actor]) {
				continue
			}
			if e.Type == "clearance.issued" {
				r.Instructions++
				issued[e.Data["id"]] = who
			}
			aircraft[e.Entity] = true
			if a, ok := asked[e.Entity]; ok {
				w := e.Time.Sub(a.at)
				waits = append(waits, w)
				if w > 90*time.Second {
					slow = append(slow, a.seq)
				}
				delete(asked, e.Entity)
			}
		case "flight.ended", "ownership.transferred":
			delete(asked, e.Entity)
		case "radio.unclear":
			// What the recognizer itself was not sure of is not the player's
			// mistake, and is told apart.
			if h, err := strconv.ParseFloat(e.Data["heard"], 64); e.Actor == who && err == nil && h > 0 && h < unsure {
				misheard = append(misheard, e.Seq)
			} else if e.Actor == who {
				unclear = append(unclear, e.Seq)
			}
		case "radio.unheard":
			if e.Actor == who {
				misheard = append(misheard, e.Seq)
			}
		case "radio.readback_error":
			if issued[e.Data["id"]] == who {
				errs = append(errs, e.Seq)
			}
		case "rule.finding":
			if e.Actor == who && e.Data["ungraded"] != "" {
				r.Noted++
			} else if e.Actor == who {
				findings = append(findings, e)
				if strings.HasPrefix(e.Data["rule"], "readback") {
					missed = append(missed, e.Seq)
				}
			}
		case "phone.ringing":
			if mine[e.Data["to"]] {
				rings = append(rings, e.Seq)
				ringing[e.Entity] = e.Time
			}
		case "phone.talking":
			if t, ok := ringing[e.Entity]; ok {
				answered = append(answered, e.Seq)
				pickup = append(pickup, e.Time.Sub(t))
				delete(ringing, e.Entity)
			}
		case "handoff.expired":
			if mine[e.Data["to"]] {
				expired = append(expired, e.Seq)
			}
		}
	}
	r.Aircraft = len(aircraft)

	// Safety.
	p := Part{Name: "safety", Score: 100, Weight: 45}
	seen := map[string]bool{}
	for _, e := range findings {
		p.Evidence = append(p.Evidence, e.Seq)
		switch e.Data["severity"] {
		case policy.Major.String():
			r.Major++
			p.Score -= 35
		case policy.Minor.String():
			r.Minor++
			p.Score -= 10
		case policy.Advisory.String():
			p.Score -= 3
		}
		if id := e.Data["rule"]; !seen[id] {
			seen[id] = true
			a := Advice{Text: e.Data["text"], Nature: Rule, Rule: id, Lesson: lessonFor[id], Evidence: evidence(findings, id)}
			if len(a.Evidence) > 1 {
				a.Text = fmt.Sprintf("%s (%d times)", a.Text, len(a.Evidence))
			}
			if ru := policy.ByID(id); ru != nil {
				a.Text = ru.Title + ": " + a.Text
				if ru.Status == policy.Simplified {
					a.Nature = Uncertain
					a.Text += ". The simulation applies a simplified form of this rule"
				}
			}
			r.Advice = append(r.Advice, a)
		}
	}
	p.Score = max(0, p.Score)
	p.Text = fmt.Sprintf("%d major and %d minor findings", r.Major, r.Minor)
	if len(findings) == 0 {
		p.Text = "no rule was broken"
		if r.Instructions >= 10 {
			r.Advice = append(r.Advice, Advice{Text: "Every aircraft was kept apart.", Nature: Outcome, Good: true})
		}
	}
	r.Parts = append(r.Parts, p)

	// Communication.
	if n := r.Instructions + len(unclear); n >= 3 {
		p := Part{Name: "communication", Weight: 20, Evidence: append(slices.Clone(unclear), missed...)}
		p.Score = clamp(100 - 120*float64(len(unclear))/float64(n) - 25*float64(len(missed)))
		p.Text = fmt.Sprintf("%d of %d transmissions were not understood; %d of %d wrong readbacks were let through", len(unclear), n, len(missed), max(len(errs), len(missed)))
		r.Parts = append(r.Parts, p)
		if float64(len(unclear)) > 0.25*float64(n) {
			r.Advice = append(r.Advice, Advice{Text: "Many transmissions were not understood. Say callsign, then instruction, in the usual words.", Nature: Uncertain, Lesson: "radio", Evidence: unclear})
		}
		if len(errs) > 0 && len(missed) == 0 {
			r.Advice = append(r.Advice, Advice{Text: "Wrong readbacks were caught.", Nature: Craft, Good: true, Evidence: errs})
		}
	}

	if len(misheard) > 1 {
		r.Misheard = len(misheard)
		r.Advice = append(r.Advice, Advice{Text: fmt.Sprintf("The speech recognizer missed or was unsure of %d transmissions. They are not counted. If it happens often, check the microphone and hold the key a moment longer.", len(misheard)), Nature: Uncertain, Evidence: misheard})
	}

	// Service.
	for cs, a := range asked { // still waiting at the end
		if w := r.To.Sub(a.at); w > 90*time.Second {
			waits, slow = append(waits, w), append(slow, a.seq)
			_ = cs
		}
	}
	if len(waits) >= 2 {
		slices.Sort(waits)
		slices.Sort(slow)
		r.Answer = waits[len(waits)/2]
		p := Part{Name: "service", Weight: 25, Evidence: slow}
		p.Score = clamp(100 - max(0, r.Answer.Seconds()-25)*0.8 - 60*float64(len(slow))/float64(len(waits)))
		p.Text = fmt.Sprintf("pilots waited %d seconds in the middle of the range; %d of %d waited over 90", int(r.Answer.Seconds()), len(slow), len(waits))
		r.Parts = append(r.Parts, p)
		switch {
		case len(slow)*3 > len(waits):
			r.Advice = append(r.Advice, Advice{Text: "Many pilots waited long for an answer. \"Stand by\" costs a second and stops them from asking again.", Nature: Craft, Lesson: "radio", Evidence: slow})
		case p.Score >= 90:
			r.Advice = append(r.Advice, Advice{Text: "Pilots got their answers quickly.", Nature: Craft, Good: true})
		}
	}

	// Coordination.
	if n := len(rings) + len(expired); n > 0 {
		p := Part{Name: "coordination", Weight: 10, Evidence: expired}
		late := 0
		for _, d := range pickup {
			if d > 20*time.Second {
				late++
			}
		}
		p.Score = clamp(100 - 100*(float64(len(rings)-len(answered)+len(expired))+0.4*float64(late))/float64(n))
		p.Text = fmt.Sprintf("%d of %d calls were answered; %d handoffs were left waiting", len(answered), len(rings), len(expired))
		r.Parts = append(r.Parts, p)
		if p.Score < 70 {
			r.Advice = append(r.Advice, Advice{Text: "Colleagues waited for you on the phone or with handoffs.", Nature: Craft, Lesson: "coordination", Evidence: append(slices.Clone(rings), expired...)})
		}
	}

	sum, weight := 0, 0
	for _, p := range r.Parts {
		sum, weight = sum+p.Score*p.Weight, weight+p.Weight
	}
	r.Score = sum / weight
	r.Rated = r.Instructions >= 5
	if !r.Rated {
		r.Advice = append(r.Advice, Advice{Text: "There was too little traffic to say much.", Nature: Uncertain})
	}
	return r
}

func evidence(es []event.Event, rule string) []uint64 {
	var out []uint64
	for _, e := range es {
		if e.Data["rule"] == rule {
			out = append(out, e.Seq)
		}
	}
	return out
}

func clamp(x float64) int { return int(math.Round(max(0, min(100, x)))) }

// Exercise is a practical check.
type Exercise struct {
	ID       string        `json:"id"`
	Kind     string        `json:"kind"` // of position
	Length   time.Duration `json:"length"`
	Traffic  int           `json:"traffic"`  // flights an hour
	Aircraft int           `json:"aircraft"` // at least this many handled
	Score    int           `json:"score"`    // to pass
}

var exercises = []Exercise{
	{"delivery-basic", "delivery", 25 * time.Minute, 20, 3, 75},
	{"ground-basic", "ground", 30 * time.Minute, 20, 4, 75},
	{"tower-basic", "tower", 30 * time.Minute, 20, 5, 75},
	{"approach-basic", "approach", 40 * time.Minute, 16, 5, 75},
	{"center-basic", "center", 40 * time.Minute, 0, 8, 75},
}

// ExerciseFor returns a check by its ID, or nil.
func ExerciseFor(id string) *Exercise {
	if i := slices.IndexFunc(exercises, func(x Exercise) bool { return x.ID == id }); i >= 0 {
		return &exercises[i]
	}
	return nil
}

// Grade says whether a report passes a check, and if not why.
func (x Exercise) Grade(r Report) (bool, []string) {
	var why []string
	if r.Major > 0 {
		why = append(why, fmt.Sprintf("%d major safety findings", r.Major))
	}
	if r.Score < x.Score {
		weak := slices.MinFunc(r.Parts, func(a, b Part) int { return a.Score - b.Score })
		why = append(why, fmt.Sprintf("%d points of the %d needed, least for %s: %s", r.Score, x.Score, weak.Name, weak.Text))
	}
	if r.Aircraft < x.Aircraft {
		why = append(why, fmt.Sprintf("only %d aircraft were handled, %d are needed", r.Aircraft, x.Aircraft))
	}
	return len(why) == 0, why
}

// Text renders a report for reading.
func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Assessment of %s, %s to %s UTC: %d points\n", r.Who, r.From.Format("15:04"), r.To.Format("15:04"), r.Score)
	for _, p := range r.Parts {
		fmt.Fprintf(&b, "  %-14s %3d  %s\n", p.Name, p.Score, p.Text)
	}
	for _, a := range r.Advice {
		mark := "-"
		if a.Good {
			mark = "+"
		}
		fmt.Fprintf(&b, "  %s %s [%s]", mark, a.Text, a.Nature)
		if len(a.Evidence) > 0 {
			fmt.Fprintf(&b, " (events %v)", a.Evidence)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
