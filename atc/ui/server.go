// Package ui is the graphical interface. It serves the controller's displays
// to a browser on the same computer, and nothing to anybody else: it listens
// on the loopback address only and wants a token with every request.
//
// The server owns the game. It steps the shift by the clock, sends every
// open window the state after each step, and passes on what the windows ask
// for one at a time. What a controller says into the microphone it turns
// into words and hands to the shift; what is said to them it speaks. Audio
// stays in memory until it has been used and is never stored. The windows hold no state that matters: closing or
// reloading one changes nothing, and several can each show a position.
package ui

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/resources/atc/imagery"
)

//go:embed web
var files embed.FS

// Rates are how fast a shift can go, in simulated seconds per second.
var Rates = []int{0, 1, 2, 4, 8}

// saveEvery is how often a shift in progress is saved.
const saveEvery = 2 * time.Minute

// Server is the interface to one file of saves.
type Server struct {
	seen map[string]string // the last known phase of aircraft on the ground

	env   *game.Env
	st    *store.Store
	token string
	guest string // the token of those who only watch
	host  string // what the browser has to call it

	mu      sync.Mutex // guards the rest
	g       *game.Game
	rate    int
	before  int                // the rate that a pause of the instructor's interrupted
	asking  context.CancelFunc // stops the question that a language model is busy with
	office  int                // counts changes outside of the shift
	saved   time.Time
	trouble string // the last thing that went wrong by itself
	chart   *chart
	liked   map[string]json.RawMessage // see prefs.go
	subs    map[chan []byte]bool
	last    []byte
	taught  int // the revision of the lesson that was sent last

	samples []sample // see diagnostics.go
	sampled time.Time
	slowest time.Duration

	voice speech
	load  func() (Models, error)
	setup setup

	// ModelDir is where the speech models are, or "" if this program cannot
	// use them.
	ModelDir string
}

// New returns a server that is not yet listening.
func New(env *game.Env, st *store.Store) (*Server, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	o := make([]byte, 16)
	if _, err := rand.Read(o); err != nil {
		return nil, err
	}
	return &Server{env: env, st: st, token: hex.EncodeToString(b), guest: hex.EncodeToString(o), subs: map[chan []byte]bool{}}, nil
}

// Listen opens a port on the loopback address, a free one if port is 0, and
// returns the address to open in a browser.
func (s *Server) Listen(port int) (net.Listener, string, error) {
	l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, "", err
	}
	s.host = l.Addr().String()
	return l, "http://" + s.host + "/?token=" + s.token, nil
}

// Observer is the address for somebody who only watches. It works on this
// computer like the other, and nothing can be changed through it.
func (s *Server) Observer() string { return "http://" + s.host + "/?token=" + s.guest + "#/work" }

// Serve works until ctx is done. It saves what is open before it returns.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	hs := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	hs.BaseContext = func(net.Listener) context.Context { return ctx }
	done := make(chan struct{})
	go func() {
		s.run(ctx)
		close(done)
	}()
	go func() {
		<-ctx.Done()
		c, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		_ = hs.Shutdown(c)
	}()
	err := hs.Serve(l)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	cancel()
	<-done
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.g != nil {
		err = errors.Join(err, s.g.Store())
		s.g = nil
	}
	return err
}

// run steps the shift by the clock.
func (s *Server) run(ctx context.Context) {
	const beat = 25 * time.Millisecond
	t := time.NewTicker(beat)
	defer t.Stop()
	var owed float64 // simulated seconds
	var sent time.Time
	was := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		dt := min(now.Sub(was).Seconds(), 1) // after a suspend it goes on where it was
		was = now
		s.mu.Lock()
		if s.g == nil || s.g.Shift == nil || s.rate == 0 {
			owed = 0
			if s.g != nil && s.g.Shift != nil && s.g.Lesson != nil && s.g.Lesson.Walk != nil {
				s.g.Lesson.Watch() // the student may do something while the clock stands
				s.clockwork()
			}
			if s.g != nil && s.g.Lesson != nil && s.g.Lesson.Revision != s.taught {
				s.publish()
			}
			s.mu.Unlock()
			continue
		}
		owed += dt * float64(s.rate)
		stepped, took := false, time.Duration(0)
		for owed >= 1 && time.Since(now) < 200*time.Millisecond {
			t := time.Now()
			s.g.Shift.Step()
			if l := s.g.Lesson; l != nil {
				l.Tick()
				if s.clockwork(); s.g.Shift.Over() {
					s.rate = 0 // the instructor stops it there
				}
				if s.rate == 0 {
					owed = 0
				}
			}
			took = max(took, time.Since(t))
			owed--
			stepped = true
		}
		owed = min(owed, 1) // a slow computer slows time down
		if stepped {
			s.watch(took)
			s.prepare()
		}
		if stepped && time.Since(sent) >= 200*time.Millisecond {
			s.publish()
			sent = time.Now()
		}
		if time.Since(s.saved) > saveEvery {
			s.save()
		}
		s.mu.Unlock()
	}
}

// save stores the game. The shift goes on if it cannot be done, and the
// player is told.
func (s *Server) save() {
	s.saved, s.trouble = time.Now(), ""
	if err := s.g.Store(); err != nil {
		s.trouble = "The shift could not be saved: " + err.Error()
	}
}

// publish sends the state to every window. One that is slow gets the latest
// only.
func (s *Server) publish() {
	b, err := json.Marshal(s.snapshot())
	if err != nil {
		b, _ = json.Marshal(map[string]string{"error": err.Error()})
	}
	s.last = b
	if s.g != nil && s.g.Lesson != nil {
		s.taught = s.g.Lesson.Revision
	}
	for c := range s.subs {
		select {
		case <-c:
		default:
		}
		c <- b
	}
}

// Handler answers the browser.
func (s *Server) Handler() http.Handler {
	web, err := fs.Sub(files, "web")
	if err != nil {
		panic(err)
	}
	static := http.FileServerFS(web)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/stream", s.stream)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("GET /api/state", s.current)
	mux.HandleFunc("GET /api/contract", func(w http.ResponseWriter, _ *http.Request) { reply(w, http.StatusOK, contract()) })
	mux.HandleFunc("GET /api/diagnostics", s.diagnostics)
	mux.HandleFunc("POST /api/{verb}", s.call)
	mux.HandleFunc("POST /api/radio", s.transmit)
	mux.HandleFunc("POST /api/keep", s.keyHeld)
	mux.HandleFunc("POST /api/key", s.key)
	mux.HandleFunc("POST /api/speak", s.speak)
	mux.HandleFunc("POST /api/voices", s.voices)
	mux.HandleFunc("POST /api/tell", s.tell)
	mux.HandleFunc("POST /api/ask", s.ask)
	mux.HandleFunc("POST /api/instructor_voice", s.instructorVoice)
	mux.HandleFunc("GET /charts/{facility}/{id}", s.chartPicture)
	photos := http.StripPrefix("/imagery/", http.FileServerFS(imagery.FS))
	mux.HandleFunc("GET /imagery/{at}/{rest...}", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, ".webp") {
			w.Header().Set("Cache-Control", "private, max-age=86400") // they are part of the program
		}
		if dir := facility.Extra(r.PathValue("at")); dir != "" {
			http.StripPrefix("/imagery/"+r.PathValue("at")+"/", http.FileServerFS(os.DirFS(filepath.Join(dir, "imagery")))).ServeHTTP(w, r)
			return
		}
		photos.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		static.ServeHTTP(w, r)
	})
	// The version is part of the address. Without one it is the present one,
	// which is what the pages that come with the program use.
	return s.guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ATC-API-Version", strconv.Itoa(APIVersion))
		if p, ok := strings.CutPrefix(r.URL.Path, fmt.Sprintf("/api/v%d/", APIVersion)); ok {
			r = r.Clone(r.Context())
			r.URL.Path = "/api/" + p
		}
		mux.ServeHTTP(w, r)
	}))
}

const (
	cookie      = "atc_token"
	guestCookie = "atc_watch" // so that watching does not lock the player out of the same browser
)

// guard turns away everybody but the browser that was given the address:
// other computers cannot connect, and other sites open in the same browser
// have neither the token nor the right host name.
func (s *Server) guard(next http.Handler) http.Handler {
	same := func(got string) bool { return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1 }
	guest := func(got string) bool { return subtle.ConstantTimeCompare([]byte(got), []byte(s.guest)) == 1 }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; media-src 'self' blob:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if r.Host != s.host {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+s.host {
			http.Error(w, "unknown origin", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("token"); t != "" && r.Method == http.MethodGet {
			if !same(t) && !guest(t) {
				http.Error(w, "this address is from an earlier start of the program", http.StatusForbidden)
				return
			}
			// Take it out of the address, which ends up in the history.
			name := cookie
			if guest(t) {
				name = guestCookie
			}
			http.SetCookie(w, &http.Cookie{Name: name, Value: t, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			q := r.URL.Query()
			q.Del("token")
			to := url.URL{Path: "/", RawQuery: q.Encode()}
			http.Redirect(w, r, to.String(), http.StatusSeeOther)
			return
		}
		c, err := r.Cookie(cookie)
		if err != nil || !same(c.Value) {
			c, err = r.Cookie(guestCookie)
		}
		if err != nil || !same(c.Value) && !guest(c.Value) {
			http.Error(w, "Open the address that the program printed when it started.", http.StatusForbidden)
			return
		}
		if guest(c.Value) {
			if r.Method != http.MethodGet && !slices.Contains(mayWatch, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]) {
				refuse(w, http.StatusForbidden, "read_only", errObserver)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), watcher{}, true))
		}
		next.ServeHTTP(w, r)
	})
}

// stream sends the state as server-sent events.
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "cannot stream", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	c := make(chan []byte, 1)
	s.mu.Lock()
	s.subs[c] = true
	s.publish()
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, c)
		s.mu.Unlock()
	}()
	alive := time.NewTicker(15 * time.Second)
	defer alive.Stop()
	for {
		var b []byte
		select {
		case <-r.Context().Done():
			return
		case b = <-c:
			b = bytes.Join([][]byte{[]byte("data: "), b, []byte("\n\n")}, nil)
		case <-alive.C:
			b = []byte(": still here\n\n")
		}
		if _, err := w.Write(b); err != nil {
			return
		}
		fl.Flush()
	}
}

// call does what a window asks for.
func (s *Server) call(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, code string, err error) { refuse(w, status, code, err) }
	v, ok := verbs[r.PathValue("verb")]
	if !ok {
		fail(http.StatusNotFound, "unknown_request", errors.New("no such request"))
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(http.StatusUnsupportedMediaType, "not_json", errors.New("not JSON"))
		return
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	var body json.RawMessage
	if err := d.Decode(&body); err != nil {
		fail(http.StatusBadRequest, "not_json", err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case v.need >= needGame && s.g == nil:
		fail(http.StatusConflict, "no_save", errors.New("no save is open"))
		return
	case v.need == needLesson && s.g.Lesson == nil:
		fail(http.StatusConflict, "no_lesson", errNoLesson)
		return
	case v.need >= needShift && s.g.Shift == nil:
		fail(http.StatusConflict, "no_shift", errors.New("no shift is going on"))
		return
	}
	out, err := v.do(s, body)
	var bad badRequest
	switch {
	case errors.As(err, &bad):
		fail(http.StatusBadRequest, "invalid", err)
		return
	case err != nil:
		fail(http.StatusUnprocessableEntity, "failed", err)
	default:
		reply(w, http.StatusOK, out)
	}
	if v.changes {
		if v.need < needLesson {
			s.office++
		}
		s.publish()
	}
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type badRequest struct{ error }

func (b badRequest) Unwrap() error { return b.error }

const (
	needNothing = iota
	needGame
	needLesson
	needShift
)

type verb struct {
	need    int
	changes bool
	do      func(*Server, json.RawMessage) (any, error)
	takes   reflect.Type
}

// on makes a verb from a function that takes its request decoded.
func on[T any](need int, changes bool, f func(*Server, T) (any, error)) verb {
	return verb{need, changes, func(s *Server, b json.RawMessage) (any, error) {
		var q T
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if err := d.Decode(&q); err != nil {
			return nil, badRequest{err}
		}
		return f(s, q)
	}, reflect.TypeFor[T]()}
}
