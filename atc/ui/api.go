package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/career"
	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/event"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/llm"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/replay"
	"github.com/mmp/vice/atc/review"
	"github.com/mmp/vice/atc/store"
)

// APIVersion is of the contract between the program and whatever shows it.
// Within a version, fields and requests are added but never removed or given
// another meaning. The contract is served at /api/v2/contract.
const APIVersion = 2

// codes name the reasons for a refusal, for programs. The text next to a
// code is for people and may change.
var codes = []struct {
	err  error
	code string
}{
	{career.ErrLocked, "locked"}, {career.ErrBad, "invalid"}, {game.ErrBusy, "shift_in_progress"}, {game.ErrPending, "shift_pending"},
	{review.ErrState, "wrong_state"}, {coord.ErrState, "wrong_state"}, {coord.ErrNotOwner, "not_yours"}, {coord.ErrNoPosition, "not_found"},
	{coord.ErrNoFlight, "not_found"}, {coord.ErrNoHandoff, "not_found"}, {coord.ErrPending, "wrong_state"}, {coord.ErrInvalid, "invalid"},
	{engine.ErrReadOnly, "read_only"}, {replay.ErrDifferent, "replay_differs"}, {store.ErrNotFound, "not_found"}, {store.ErrCorrupt, "save_damaged"},
	{store.ErrNewer, "save_newer"}, {errObserver, "read_only"}, {errHidden, "hidden"}, {errSpoken, "spoken_only"},
	{errNoLesson, "no_lesson"}, {academy.ErrExam, "examination"}, {academy.ErrLocked, "locked"}, {academy.ErrBad, "invalid"},
}

var (
	errObserver = errors.New("this address is for watching only")
	errHidden   = errors.New("only an instructor or a supervisor can see this")
	errSpoken   = errors.New("that is said on the radio or the telephone")
)

// problem is the answer to a request that was refused.
type problem struct {
	Error string `json:"error"` // for people
	Code  string `json:"code"`  // for programs
}

func refuse(w http.ResponseWriter, status int, code string, err error) {
	for _, c := range codes {
		if errors.Is(err, c.err) {
			code = c.code
			break
		}
	}
	reply(w, status, problem{err.Error(), code})
}

// watcher marks the requests that come with the observer's token.
type watcher struct{}

func watches(r *http.Request) bool { return r.Context().Value(watcher{}) != nil }

// mayWatch are the requests that an observer can make: what is on the
// displays, and none of what concerns the player's career.
var mayWatch = []string{"facility", "chart", "map", "library", "scenarios"}

// secret are events that the people in the simulation do not notice when
// they happen. They come out in the debriefing.
var secret = []string{"pilot.deviation", "radio.readback_error", "radio.readback_missed", "radio.no_answer", "avionics.set", "avionics.fault", "pilot.decision", "clearance.accepted"}

// withheld takes out of an entry what the exercise knows and the controller has
// to find: which mistakes a flight plan has.
func withheld(e event.Event) event.Event {
	if e.Data["case"] == "" && e.Data["issues"] == "" {
		return e
	}
	e.Data = maps.Clone(e.Data)
	delete(e.Data, "case")
	delete(e.Data, "issues")
	return e
}

// events sends what is entered in the log of the shift, or of the world
// outside of one, as it happens. after or the header Last-Event-ID say where
// to go on; types, separated by commas, which kinds to send, by the start of
// their name.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		refuse(w, http.StatusInternalServerError, "internal", errors.New("cannot stream"))
		return
	}
	q := r.URL.Query()
	stream, after := "", uint64(0)
	from := q.Get("after")
	if h := r.Header.Get("Last-Event-ID"); h != "" {
		stream, from, _ = strings.Cut(h, ":")
	}
	if from != "" {
		n, err := strconv.ParseUint(from, 10, 64)
		if err != nil {
			refuse(w, http.StatusBadRequest, "invalid", errors.New("after is not a number"))
			return
		}
		after = n
	}
	var types []string
	if t := q.Get("types"); t != "" {
		types = strings.Split(t, ",")
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	fl.Flush()
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	quiet := time.Now()
	for {
		var b bytes.Buffer
		s.mu.Lock()
		var log *event.Log
		id := ""
		switch {
		case s.g == nil:
		case s.g.Shift != nil:
			log, id = s.g.Shift.Log, s.g.Shift.ID
		case s.g.World != nil && !watches(r):
			log, id = s.g.World.Log, "world"
		}
		if log != nil {
			if stream != id {
				if stream != "" {
					after = 0
				}
				stream = id
			}
			for _, e := range log.Since(after) {
				after = e.Seq
				if slices.Contains(secret, e.Type) || len(types) > 0 && !slices.ContainsFunc(types, func(t string) bool { return strings.HasPrefix(e.Type, t) }) {
					continue
				}
				d, _ := json.Marshal(withheld(e))
				fmt.Fprintf(&b, "id: %s:%d\nevent: %s\ndata: %s\n\n", stream, e.Seq, e.Type, d)
				if b.Len() > 1<<20 {
					break // the rest with the next beat
				}
			}
		}
		s.mu.Unlock()
		if b.Len() == 0 && time.Since(quiet) > 15*time.Second {
			b.WriteString(": still here\n\n")
		}
		if b.Len() > 0 {
			quiet = time.Now()
			if _, err := w.Write(b.Bytes()); err != nil {
				return
			}
			fl.Flush()
		}
		select {
		case <-r.Context().Done():
			return
		case <-t.C:
		}
	}
}

// current answers with the state once, for whoever does not want a stream.
func (s *Server) current(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reply(w, http.StatusOK, s.snapshot())
}

// tell explains something in words. A language model may take seconds for
// it, and nothing else waits meanwhile.
func (s *Server) tell(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		refuse(w, http.StatusUnsupportedMediaType, "not_json", errors.New("not JSON"))
		return
	}
	var q struct {
		What string `json:"what"`
		ID   string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q); err != nil {
		refuse(w, http.StatusBadRequest, "not_json", err)
		return
	}
	s.mu.Lock()
	if s.g == nil {
		s.mu.Unlock()
		refuse(w, http.StatusConflict, "no_save", errors.New("no save is open"))
		return
	}
	t, err := s.g.Tell(q.What, q.ID)
	s.mu.Unlock()
	if err != nil {
		refuse(w, http.StatusUnprocessableEntity, "invalid", err)
		return
	}
	reply(w, http.StatusOK, struct {
		game.Told
		Said llm.Text `json:"said"`
	}{t, s.env.Word(r.Context(), t)})
}

// cockpits shows what goes on in the flight decks. Controllers do not know
// that, so it is for instructors, supervisors and the sandbox.
func (s *Server) cockpits(none) (any, error) {
	g := s.g.Shift
	if g.Role != policy.RoleInstructor && g.Role != policy.RoleSupervisor && g.Mode != policy.Sandbox {
		return nil, errHidden
	}
	return map[string]any{"cockpits": g.Cockpits(), "deviations": g.Deviations}, nil
}

// metrics are for finding out how well the program runs.
func (s *Server) metrics(none) (any, error) {
	type wait struct {
		Recognized float64 `json:"recognized_s"`
		Answered   float64 `json:"answered_s"`
	}
	v := struct {
		*engine.Metrics
		Flights int    `json:"flights"`
		Waits   []wait `json:"voice"` // from letting go of the key
		Windows int    `json:"windows"`
	}{Metrics: s.g.Shift.Metrics(), Flights: len(s.g.Shift.Flights()), Waits: []wait{}, Windows: len(s.subs)}
	for _, l := range s.voice.latency {
		v.Waits = append(v.Waits, wait{round(l.Recognized.Seconds(), 3), round(l.Answered.Seconds(), 3)})
	}
	return v, nil
}

// contract describes every request and the state, taken from the program
// itself so that it cannot be out of date.
func contract() any {
	type request struct {
		Path    string `json:"path"`
		Needs   string `json:"needs"` // nothing, a save, a lesson or a shift
		Changes bool   `json:"changes"`
		Observe bool   `json:"observer"`
		Body    any    `json:"body"`
	}
	rs := []request{}
	for name, v := range verbs {
		rs = append(rs, request{"POST /api/v2/" + name, []string{"nothing", "save", "lesson", "shift"}[v.need], v.changes, slices.Contains(mayWatch, name), shape(v.takes, nil)})
	}
	slices.SortFunc(rs, func(a, b request) int { return strings.Compare(a.Path, b.Path) })
	cs := []string{"invalid", "unknown_request", "no_save", "no_shift", "not_json", "failed", "internal", "forbidden", "no_speech", "too_long"}
	for _, c := range codes {
		cs = append(cs, c.code)
	}
	slices.Sort(cs)
	return map[string]any{
		"version":  APIVersion,
		"requests": rs,
		"errors":   map[string]any{"body": shape(reflect.TypeFor[problem](), nil), "codes": slices.Compact(cs)},
		"streams": []map[string]any{
			{"path": "GET /api/v2/stream", "observer": true, "about": "the whole state after every change, as server-sent events", "data": shape(reflect.TypeFor[state](), nil)},
			{"path": "GET /api/v2/events?after=&types=", "observer": true, "about": "entries of the log as they are made; the id is session:number and can be sent back as Last-Event-ID", "data": shape(reflect.TypeFor[event.Event](), nil)},
		},
		"state": "GET /api/v2/state",
		"tell": map[string]any{"path": "POST /api/v2/tell", "about": "an explanation in words; what is debrief, inquiry, bulletin, rule, lesson, progress or question, id which one or the question itself; said.text is to be shown, text is what it was made from",
			"body": map[string]string{"what": "string", "id": "string"}},
		"audio": []map[string]any{
			{"path": "POST /api/v2/key?down=1|0", "about": "the key of the microphone is pressed, or let go without a word"},
			{"path": "POST /api/v2/radio?call=", "about": "what was said while the key was down: 16 bit little-endian mono samples at 16 kHz, application/octet-stream; call is a telephone call"},
			{"path": "POST /api/v2/keep?call=", "about": "the key is still down on that telephone call"},
			{"path": "POST /api/v2/instructor_voice?session=", "about": "what was said to the instructor while their own key was down, in the same form; it never reaches the radio", "answer": shape(reflect.TypeFor[spokenTo](), nil)},
			{"path": "POST /api/v2/speak", "about": "the voice for a caption, as 16 kHz samples while they are made", "body": map[string]string{"who": "string", "text": "string"}},
		},
		"ask":     map[string]any{"path": "POST /api/v2/ask", "about": "the same in writing", "body": map[string]string{"text": "string"}, "answer": shape(reflect.TypeFor[spokenTo](), nil)},
		"charts":  "GET /charts/{facility}/{id}, as WebP",
		"actions": buttons,
	}
}

// shape writes out a type the way it looks in JSON.
func shape(t reflect.Type, seen []reflect.Type) any {
	switch t {
	case reflect.TypeFor[time.Time]():
		return "time"
	case reflect.TypeFor[time.Duration]():
		return "nanoseconds"
	case reflect.TypeFor[json.RawMessage]():
		return "json"
	case nil:
		return nil
	}
	if slices.Contains(seen, t) {
		return "…"
	}
	seen = append(slices.Clone(seen), t)
	switch t.Kind() {
	case reflect.Pointer:
		return shape(t.Elem(), seen)
	case reflect.Slice, reflect.Array:
		return []any{shape(t.Elem(), seen)}
	case reflect.Map:
		return map[string]any{"*": shape(t.Elem(), seen)}
	case reflect.Struct:
		m := map[string]any{}
		for f := range t.Fields() {
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" || !f.IsExported() && !f.Anonymous {
				continue
			}
			s := shape(f.Type, seen)
			if f.Anonymous && name == "" {
				if in, ok := s.(map[string]any); ok {
					for k, v := range in {
						m[k] = v
					}
				}
				continue
			}
			if name == "" {
				name = f.Name
			}
			if strings.HasPrefix(opts, "omit") {
				name += "?"
			}
			m[name] = s
		}
		return m
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Interface:
		return "any"
	}
	return "integer"
}
