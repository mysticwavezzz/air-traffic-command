package academy

import (
	"fmt"
	"slices"
	"strconv"
	"time"
)

// Mode is how a session is taught.
type Mode string

const (
	Classroom     Mode = "classroom"
	Demonstration Mode = "demonstration"
	Guided        Mode = "guided"
	Independent   Mode = "independent"
	Exam          Mode = "exam" // the value of examinations as well
)

func (m Mode) Valid() bool {
	return slices.Contains([]Mode{Classroom, Demonstration, Guided, Independent, Exam}, m)
}

// Call is a use of a tool. Whoever makes it, a script or a language model,
// says which state it was made for; one that comes too late is refused.
type Call struct {
	RequestID string            `json:"request_id"`
	SessionID string            `json:"session_id"`
	Revision  int               `json:"revision"`
	Actor     string            `json:"actor"` // script, model or student
	Mode      Mode              `json:"mode"`  // that it expects
	Tool      string            `json:"tool"`
	Args      map[string]string `json:"args,omitempty"`
}

// Result is what came of it.
type Result struct {
	RequestID string         `json:"request_id"`
	Status    string         `json:"status"` // success, refused or stale
	Reason    string         `json:"reason,omitempty"`
	Revision  int            `json:"revision"`
	Observed  map[string]any `json:"observed,omitempty"`
}

// tool says what one needs and where it may be used.
type tool struct {
	need  []string
	may   []string
	modes []Mode // empty for every mode but examinations
	reads bool   // it changes nothing
	model bool   // a language model may use it
}

var teaching = []Mode{Classroom, Demonstration, Guided, Independent}

// Tools is everything an instructor can do to the program. There is nothing
// else: no files, no network, no scripts, no commands to aircraft but what
// the scripted demonstration gives through the engine like anybody's.
var Tools = map[string]tool{
	"get_visible_state":        {reads: true, model: true},
	"get_lesson_context":       {reads: true, model: true},
	"get_trainee_competencies": {reads: true, model: true},
	"look_up_rule":             {need: []string{"query"}, reads: true, model: true},
	"find_chart":               {need: []string{"query"}, reads: true, model: true},
	"find_reference":           {need: []string{"query"}, reads: true, model: true},
	"open_chart":               {need: []string{"chart"}, may: []string{"facility"}, model: true},
	"open_reference":           {need: []string{"rule"}, model: true},
	"open_panel":               {need: []string{"panel"}, model: true},
	"select_flight":            {need: []string{"callsign"}, model: true},
	"scroll_to":                {need: []string{"element"}, model: true},
	"highlight_element":        {need: []string{"element"}, may: []string{"label", "callsign"}, model: true},
	"highlight_chart_region":   {need: []string{"chart"}, may: []string{"word", "x", "y", "w", "h", "label", "nth"}, model: true},
	"annotate_map":             {may: []string{"node", "taxiway", "runway", "callsign", "fix", "lat", "lon", "label", "shape", "to"}, model: true},
	"annotate_chart":           {need: []string{"chart"}, may: []string{"word", "x", "y", "w", "h", "label", "shape", "to", "nth"}, model: true},
	"clear_annotations":        {model: true},
	"save_annotation":          {may: []string{"text"}},
	"ask_question":             {need: []string{"question"}},
	"show_reference_card":      {need: []string{"rule"}, model: true},
	"start_demo":               {modes: []Mode{Demonstration, Guided}},
	"demonstrate_step":         {may: []string{"what"}, modes: []Mode{Demonstration, Guided}},
	"relinquish_control":       {modes: []Mode{Demonstration, Guided}},
	"request_pause":            {may: []string{"why"}, model: true},
	"resume":                   {model: true},
	"reset_exercise":           {},
	"rewind_to_checkpoint":     {need: []string{"checkpoint"}},
	"spawn_scenario_event":     {need: []string{"kind"}, may: []string{"what"}, modes: []Mode{Demonstration, Guided, Independent}},
	"request_roleplay":         {need: []string{"role"}, may: []string{"line"}},
	"conclude_session":         {may: []string{"why"}},
}

// Elements of the screen that can be pointed at. The page marks them with
// these names.
var Elements = []string{"strips", "strip", "plan", "plan-sid", "plan-route", "plan-cruise", "plan-initial", "plan-code", "plan-equip", "plan-rules", "plan-history", "plan-send", "plan-to", "plan-why", "plan-amend", "plan-newcode", "plan-pdc", "plan-steps", "map", "scope", "clock", "weather",
	"atis", "ptt", "captions", "phone", "lesson", "references", "runways", "tower", "charts", "handoff", "sectors"}

// Panels can be opened.
var Panels = []string{"plan", "charts", "references", "notes", "map", "scope", "strips"}

// Valid says whether a call could be carried out at all.
func Valid(a Act) error {
	t, ok := Tools[a.Tool]
	if !ok {
		return fmt.Errorf("there is no tool %q", a.Tool)
	}
	for _, n := range t.need {
		if a.Args[n] == "" {
			return fmt.Errorf("%s needs %s", a.Tool, n)
		}
	}
	for k, v := range a.Args {
		if !slices.Contains(t.need, k) && !slices.Contains(t.may, k) {
			return fmt.Errorf("%s has no argument %q", a.Tool, k)
		}
		if len(v) > 200 {
			return fmt.Errorf("%s: %s is too long", a.Tool, k)
		}
		if slices.Contains([]string{"x", "y", "w", "h"}, k) {
			if f, err := strconv.ParseFloat(v, 64); err != nil || f < 0 || f > 1 {
				return fmt.Errorf("%s: %s goes from 0 to 1", a.Tool, k)
			}
		}
	}
	if e := a.Args["element"]; e != "" && !slices.Contains(Elements, e) {
		return fmt.Errorf("there is no element %q", e)
	}
	if p := a.Args["panel"]; p != "" && !slices.Contains(Panels, p) {
		return fmt.Errorf("there is no panel %q", p)
	}
	if s := a.Args["shape"]; s != "" && !slices.Contains([]string{"circle", "box", "arrow", "line", "text", "pin"}, s) {
		return fmt.Errorf("there is no shape %q", s)
	}
	return nil
}

// ForModel lists the tools a language model may use.
func ForModel() []string {
	var ns []string
	for n, t := range Tools {
		if t.model {
			ns = append(ns, n)
		}
	}
	slices.Sort(ns)
	return ns
}

// Mark is an annotation: a place on a chart in shares of its width and
// height, a place on the earth, or an element of the screen.
type Mark struct {
	ID       int       `json:"id"`
	By       string    `json:"by"`    // instructor or student
	Layer    string    `json:"layer"` // chart, map or screen
	Shape    string    `json:"shape"` // circle, box, arrow, line, text, pin or stroke
	Chart    string    `json:"chart,omitempty"`
	X        float64   `json:"x,omitempty"`
	Y        float64   `json:"y,omitempty"`
	W        float64   `json:"w,omitempty"`
	H        float64   `json:"h,omitempty"`
	Lat      float64   `json:"lat,omitempty"`
	Lon      float64   `json:"lon,omitempty"`
	Callsign string    `json:"callsign,omitempty"` // it moves with this aircraft
	Element  string    `json:"element,omitempty"`
	Label    string    `json:"label,omitempty"`
	Points   []float64 `json:"points,omitempty"` // of a stroke: x and y in turn, or longitude and latitude
	At       time.Time `json:"at"`
}

// Desk is what is open in the instructor's part of the screen.
type Desk struct {
	Chart  string `json:"chart,omitempty"`
	Panel  string `json:"panel,omitempty"`
	Rule   string `json:"rule,omitempty"` // the card that is shown
	Flight string `json:"flight,omitempty"`
	Scroll string `json:"scroll,omitempty"`
}
