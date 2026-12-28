// Command atc runs Air Traffic Command: with its displays in a browser, or
// from typed commands. It also checks itself and measures how fast it is.
//
// Simulation only. Not for real-world ATC, flight planning or certification.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/mmp/vice/atc/academy"
	"github.com/mmp/vice/atc/console"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/facility"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/llm"
	"github.com/mmp/vice/atc/policy"
	"github.com/mmp/vice/atc/store"
	"github.com/mmp/vice/atc/ui"
	"github.com/mmp/vice/atc/world"
	"github.com/mmp/vice/util"
)

const usage = `usage: atc [flags] command

  ui                   show the controller's displays in a browser on this computer;
                       this is what happens without a command
  play                 read commands from the standard input ("help" lists them)
  selftest             start, work a shift, save, replay and compare
  get-flights          download the flight records that a test package lists
  get-speech [all]     download the speech models, about 800 MB; with all, the
                       recognizer to fall back on as well
  speechtest [TEXT]    say something with a synthetic voice and recognize it
  synthesize           make a synthetic controller's voice, for tests
  measure-names FILE [CODE...]
                       have the voices say airlines' names and write down which
                       are understood (atc/callsign/names.json)
  import-traffic FILE...
                       take how often routes are flown from monthly files of the
                       on-time table of transtats.bts.gov, for new saves
  bench [SECONDS]      measure the simulation with about 25 and 100 aircraft
  export SAVE FILE     write a save to a file
  import FILE [ID]     read a save from a file
  check-saves          look for damage in the file of saves

Simulation only. Not for real-world ATC, flight planning or certification.

`

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	saves := flag.String("saves", filepath.Join(dir, "AirTrafficCommand", "saves.db"), "the file of saves")
	llmURL := flag.String("llm", "", "chat completions address of a language model on this computer; off if empty")
	llmModel := flag.String("llm-model", "local", "its name")
	llmTimeout := flag.Duration("llm-timeout", 10*time.Second, "how long to wait for its answer before the scripted one is used")
	llmCloud := flag.Bool("llm-cloud", false, "allow -llm to be an https address that is not on this computer; what you ask the instructor and what is on the screen then goes there. A key is read from ATC_LLM_KEY")
	airports := flag.String("airports", "", "a directory of registered airports to try out, besides those of the game; see docs/AIRPORT_TOOL.md")
	over := flag.Bool("airports-over", false, "let -airports take the place of airports of the game with the same name")
	port := flag.Int("port", 0, "for the displays; any free one if 0")
	browser := flag.Bool("browser", true, "open the displays in the browser")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage); flag.PrintDefaults() }
	flag.Parse()
	args := flag.Args()
	if *airports != "" {
		if err := facility.Extend(*airports, *over); err != nil {
			fmt.Fprintln(os.Stderr, "atc:", err)
			os.Exit(1)
		}
	}
	if len(args) == 0 {
		args = []string{"ui"}
	}
	show := func(env *game.Env, st *store.Store, logs string) error {
		return display(env, st, logs, *port, *browser)
	}
	if err := run(*saves, llm.Config{Enabled: *llmURL != "", URL: *llmURL, Model: *llmModel, Timeout: *llmTimeout, Cloud: *llmCloud, Key: os.Getenv("ATC_LLM_KEY")}, args, show); err != nil {
		fmt.Fprintln(os.Stderr, "atc:", err)
		os.Exit(1)
	}
}

func run(saves string, model llm.Config, args []string, show func(*game.Env, *store.Store, string) error) error {
	if _, err := util.FindResources(); err != nil {
		return err
	}
	if args[0] == "get-flights" {
		return getFlights()
	}
	if args[0] == "get-speech" {
		return getSpeech(len(args) > 1 && args[1] == "all")
	}
	logs, err := os.MkdirTemp("", "atc-log")
	if err != nil {
		return err
	}
	defer os.RemoveAll(logs)
	env, err := game.NewEnv(logs)
	if err != nil {
		return err
	}
	if env.LLM, err = llm.New(model); err != nil {
		return err
	}
	switch args[0] {
	case "selftest":
		return selftest(env, logs)
	case "bench":
		return bench(env, args[1:])
	case "speechtest":
		return speechtest(logs, strings.Join(args[1:], " "))
	case "synthesize":
		return synthesize(logs)
	case "measure-names":
		if len(args) < 2 {
			return errors.New("measure-names FILE [CODE...]")
		}
		return measureNames(env, logs, args[1], args[2:])
	}

	if err := os.MkdirAll(filepath.Dir(saves), 0o755); err != nil {
		return err
	}
	records := filepath.Join(filepath.Dir(saves), "traffic.json")
	if args[0] == "import-traffic" {
		if len(args) < 2 {
			return errors.New("import-traffic FILE...")
		}
		h, err := env.ImportTraffic(args[1:])
		if err != nil {
			return err
		}
		fmt.Println(h)
		return h.Write(records)
	}
	if env.History, err = world.ReadHistory(records, env.Facility.ID); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "atc: the imported traffic is not used:", err)
		}
		if env.History, err = env.ShippedTraffic(); err != nil {
			return err
		}
	}
	st, err := store.Open(saves)
	if err != nil {
		return explain(saves, err)
	}
	defer st.Close()
	if name, err := st.Keep(game.App); err != nil {
		return fmt.Errorf("the careers could not be copied before this version uses them, so nothing was changed: %w", err)
	} else if name != "" {
		fmt.Fprintln(os.Stderr, "atc: a copy of the careers as the earlier version left them is in", name)
	}
	switch {
	case args[0] == "ui" && len(args) == 1:
		return show(env, st, logs)
	case args[0] == "play":
		c := &console.Console{Env: env, St: st, Out: os.Stdout}
		return c.Run(os.Stdin)
	case args[0] == "export" && len(args) == 3:
		return export(st, args[1], args[2])
	case args[0] == "import" && (len(args) == 2 || len(args) == 3):
		return load(st, args[1:])
	case args[0] == "check-saves":
		if err := st.Integrity(); err != nil {
			return explain(saves, err)
		}
		ss, err := st.List()
		if err != nil {
			return explain(saves, err)
		}
		for _, s := range ss {
			if _, err := game.Open(env, st, s.ID); err != nil {
				return fmt.Errorf("save %s: %w", s.ID, err)
			}
			fmt.Printf("%s: good\n", s.ID)
		}
		return nil
	}
	flag.Usage()
	return errors.New("unknown command")
}

// display serves the interface until the program is told to stop.
func display(env *game.Env, st *store.Store, logs string, port int, browser bool) error {
	s, err := ui.New(env, st)
	if err != nil {
		return err
	}
	l, address, err := s.Listen(port)
	if err != nil {
		return err
	}
	if speaks {
		s.ModelDir = util.GetResourcePath("models")
	}
	s.Speech(speech(logs))
	fmt.Printf("Air Traffic Command. Simulation only.\n\nOpen this address in a browser on this computer:\n\n  %s\n\nFor watching only:\n\n  %s\n\nIt works until this window is closed or Ctrl+C is pressed. The game is saved then.\n", address, s.Observer())
	if browser {
		if err := openBrowser(address); err != nil {
			fmt.Println("\nThe browser could not be opened:", err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return s.Serve(ctx, l)
}

func openBrowser(address string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	case "darwin":
		c = exec.Command("open", address)
	default:
		c = exec.Command("xdg-open", address)
	}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

// explain adds what the player can do about a file that cannot be read.
func explain(path string, err error) error {
	switch {
	case errors.Is(err, store.ErrNewer):
		return fmt.Errorf("%w\nThe saves were written by a newer version of this program. Nothing was changed. Use that version, or give another file with -saves", err)
	case errors.Is(err, store.ErrCorrupt):
		return fmt.Errorf("%w\nThe file %s is damaged and was left as it is. Backups made before upgrades end in .bak; one of them, or an exported save, can be used with -saves or import", err, path)
	}
	return err
}

func selftest(env *game.Env, dir string) error {
	step := func(name string, f func() error) error {
		began := time.Now()
		if err := f(); err != nil {
			fmt.Printf("FAIL %s: %v\n", name, err)
			return fmt.Errorf("%s failed", name)
		}
		fmt.Printf("ok   %-46s %6.1f s\n", name, time.Since(began).Seconds())
		return nil
	}
	path := filepath.Join(dir, "selftest.db")
	var st *store.Store
	var g *game.Game
	var r *game.Record
	defer func() {
		if st != nil {
			st.Close()
		}
	}()
	for _, x := range []struct {
		name string
		f    func() error
	}{
		{"start with no save and no network", func() (err error) {
			if st, err = store.Open(path); err != nil {
				return err
			}
			g, err = game.Create(env, st, game.Options{ID: "t", Name: "Self-test", Mode: policy.Sandbox, Seed: 5})
			return err
		}},
		{"work ground and delivery for 20 minutes", func() error {
			s, err := g.Begin(game.ShiftOptions{Positions: []string{"RIC_GND", "RIC_DEL"}, Length: 30 * time.Minute})
			if err != nil {
				return err
			}
			var bad error
			s.Autoplay(20*time.Minute, func(in *engine.Input, err error) {
				if err != nil && bad == nil {
					bad = fmt.Errorf("%q: %w", in.Text, err)
				}
			})
			return bad
		}},
		{"save in the middle, close and resume", func() (err error) {
			want := g.Shift.Digest()
			if err = g.Store(); err != nil {
				return err
			}
			if err = st.Close(); err != nil {
				return err
			}
			if st, err = store.Open(path); err != nil {
				return err
			}
			if g, err = game.Open(env, st, "t"); err != nil {
				return err
			}
			if err = g.Resume(); err == nil && g.Shift.Digest() != want {
				err = errors.New("the shift is different")
			}
			return err
		}},
		{"finish and assess the shift", func() (err error) {
			g.Shift.Autoplay(10*time.Minute, nil)
			if r, err = g.End(); err == nil && r.Report.Instructions == 0 {
				err = errors.New("no instruction was given")
			}
			return err
		}},
		{"replay it and compare every event", func() error {
			d, err := g.Debrief(r.Setup.ID)
			if err != nil {
				return err
			}
			return d.Player.Verify(r.Digest)
		}},
		{"watch an instructor correct a plan at Raleigh", func() error {
			l, err := g.Teach("del-chart", academy.Demonstration)
			if err != nil {
				return err
			}
			// Somebody who presses Next at every step. The clock stands until then.
			for range 3000 {
				if len(l.Did) > 0 {
					break
				}
				if l.Walk == nil || l.Walk.Waits == "next" {
					l.Forward()
				}
				if p := l.Paused(); p == nil || !*p {
					g.Shift.Step()
				}
				l.Tick()
			}
			if !slices.ContainsFunc(g.Shift.Flights(), func(f *engine.Flight) bool { return len(f.Amended) > 0 }) {
				return errors.New("no plan was corrected")
			}
			_, err = g.Conclude("")
			return err
		}},
		{"work a few minutes at every other facility", func() error {
			for _, f := range slices.Concat(env.Sectors, env.Airports) {
				p := f.PositionOf("center")
				if !f.Airspace.Enroute {
					p = f.PositionOf("tower")
				}
				s, err := g.Begin(game.ShiftOptions{Kind: game.Practice, Positions: []string{p.ID}, Length: 10 * time.Minute})
				if err != nil {
					return fmt.Errorf("%s: %w", f.ID, err)
				}
				s.Autoplay(5*time.Minute, nil)
				if len(s.Air.Targets()) == 0 {
					return fmt.Errorf("%s: no traffic", f.ID)
				}
				if err := g.Abandon(); err != nil {
					return err
				}
			}
			return nil
		}},
		{"run the world for a day", func() error {
			if _, err := g.Leave(24 * time.Hour); err != nil {
				return err
			}
			return g.World.Check()
		}},
	} {
		if err := step(x.name, x.f); err != nil {
			return err
		}
	}
	return nil
}

func percentile(ds []time.Duration, p float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	ds = slices.Clone(ds)
	slices.Sort(ds)
	return ds[min(len(ds)-1, int(p*float64(len(ds))))]
}

func bench(env *game.Env, args []string) error {
	secs := 1800
	if len(args) > 0 {
		if _, err := fmt.Sscan(args[0], &secs); err != nil || secs < 60 {
			return errors.New("bench takes a number of seconds, at least 60")
		}
	}
	dir, err := os.MkdirTemp("", "atc-bench")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	st, err := store.Open(filepath.Join(dir, "bench.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	g, err := game.Create(env, st, game.Options{ID: "b", Name: "Benchmark", Mode: policy.Sandbox, Seed: 1})
	if err != nil {
		return err
	}
	fmt.Printf("%-9s %10s %10s %10s %10s %12s %14s %14s %9s\n", "aircraft", "tick p50", "tick p95", "tick p99", "tick max", "x real time", "text p50", "text p95", "heap")
	for _, rate := range []int{28, 52, 212} {
		s, err := g.Begin(game.ShiftOptions{Kind: game.Practice, Positions: []string{"RIC_GND", "RIC_DEL"}, Rate: rate, Length: time.Duration(secs) * time.Second, Calm: true})
		if err != nil {
			return err
		}
		m := s.Metrics()
		m.KeepTickTime = true
		n, samples := 0, 0
		var text []time.Duration
		next := time.Time{}
		began := time.Now()
		for i := range secs {
			if !s.Now().Before(next) {
				if in := s.Advise(s.Player); in != nil {
					t := time.Now()
					if _, err := s.Act(*in); err != nil {
						return err
					}
					if in.Kind == engine.DoSay {
						text = append(text, time.Since(t))
					}
					next = s.Now().Add(4 * time.Second)
				}
			}
			s.Step()
			if i%60 == 0 {
				all := map[string]bool{}
				for _, t := range s.Air.Targets() {
					all[t.Callsign] = true
				}
				for _, a := range s.Surf.All() {
					all[a.Callsign] = true
				}
				n, samples = n+len(all), samples+1
			}
		}
		speed := float64(secs) / time.Since(began).Seconds()
		var mem runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&mem)
		ts := m.TickTime
		us := func(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000) }
		fmt.Printf("%-9d %10s %10s %10s %10s %12.0f %14s %14s %6d MB\n", n/samples, us(percentile(ts, .5)), us(percentile(ts, .95)), us(percentile(ts, .99)), us(slices.Max(ts)),
			speed, us(percentile(text, .5)), us(percentile(text, .95)), mem.HeapAlloc>>20)
		if err := g.Abandon(); err != nil {
			return err
		}
	}
	fmt.Println("\nA tick is one simulated second; in real time there is one a second. The text time is from the typed line to the issued clearance.")

	// The world goes on in the background: airlines, crews, weather, staff.
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	began, days, quarter := time.Now(), 30, []time.Duration{}
	for range days * 24 * 4 {
		t := time.Now()
		g.World.Advance(g.World.Now.Add(15 * time.Minute))
		quarter = append(quarter, time.Since(t))
	}
	took := time.Since(began)
	runtime.GC()
	runtime.ReadMemStats(&m1)
	fmt.Printf("\nThe world of %d airports for %d days: %.0f ms a day; a quarter of an hour of it: p95 %.2f ms, max %.2f ms; heap %d MB, %d MB more than before\n",
		len(g.World.Net.Airports), days, took.Seconds()*1000/float64(days), percentile(quarter, .95).Seconds()*1000, slices.Max(quarter).Seconds()*1000,
		m1.HeapAlloc>>20, max(0, int64(m1.HeapAlloc)-int64(m0.HeapAlloc))>>20)
	fmt.Printf("Garbage collection: %d runs, %.1f ms of pauses in all, the longest of the last 256 %.2f ms\n", m1.NumGC, float64(m1.PauseTotalNs)/1e6, float64(slices.Max(m1.PauseNs[:]))/1e6)
	fmt.Printf("On %d processors, %s/%s\n", runtime.NumCPU(), runtime.GOOS, runtime.GOARCH)
	return nil
}

func export(st *store.Store, id, file string) error {
	x, err := st.Export(id)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if err := errors.Join(json.NewEncoder(f).Encode(x), f.Close()); err != nil {
		return err
	}
	fmt.Printf("%s was written to %s\n", id, file)
	return nil
}

func load(st *store.Store, a []string) error {
	f, err := os.Open(a[0])
	if err != nil {
		return err
	}
	defer f.Close()
	x := &store.Export{}
	if err := json.NewDecoder(io.LimitReader(f, 1<<31)).Decode(x); err != nil {
		return fmt.Errorf("%s is not an exported save: %w", a[0], err)
	}
	id := x.Save.ID
	if len(a) > 1 {
		id = a[1]
	}
	if err := st.Import(x, id); err != nil {
		return err
	}
	fmt.Printf("save %s was imported\n", id)
	return nil
}
