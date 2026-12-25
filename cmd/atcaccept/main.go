// atcaccept runs the acceptance matrix in matrix.json and writes what
// happened as a table. A row passes only if something was run for it and all
// of that passed; what cannot be run here is listed as skipped.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mmp/vice/atc/models"
)

//go:embed matrix.json
var matrix []byte

type check struct {
	Claim string   `json:"claim"`
	IDs   []string `json:"ids,omitempty"` // of the owner's acceptance list
	Pkgs  []string `json:"pkgs"`
	Test  string   `json:"test"` // alternatives separated by |; all tests if empty
	Run   []string `json:"run"`  // a command instead of tests
	Env   []string `json:"env"`
	Needs []string `json:"needs"` // files without which it is skipped
	Alone bool     `json:"alone"` // measures time, so nothing else may run
	Show  bool     `json:"show"`  // the output belongs in the report

	status, note, output string
	took                 time.Duration
}

type row struct {
	Area    string   `json:"area"`
	Checks  []*check `json:"checks"`
	Skipped []string `json:"skipped"`
}

func (c *check) command() *exec.Cmd {
	args := c.Run
	if len(args) == 0 {
		args = []string{"go", "test", "-count=1", "-json"}
		if c.Test != "" {
			args = append(args, "-run", "^("+c.Test+")$")
		}
		args = append(args, c.Pkgs...)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), c.Env...)
	return cmd
}

var logLine = regexp.MustCompile(`^\s+\w+_test\.go:\d+: `)

func (c *check) do() {
	for _, f := range c.Needs {
		if _, err := os.Stat(f); err != nil {
			c.status, c.note = "skipped", f+" is missing"
			return
		}
	}
	began := time.Now()
	out, err := c.command().CombinedOutput()
	c.took = time.Since(began)
	c.status, c.output = "passed", string(out)
	if err != nil {
		c.status = "failed"
	}
	if len(c.Run) > 0 {
		return
	}
	passed, failed, skipped := 0, 0, 0
	var text strings.Builder
	for line := range bytes.Lines(out) {
		var ev struct{ Action, Test, Output string }
		if json.Unmarshal(line, &ev) != nil {
			text.Write(line)
			continue
		}
		if ev.Action == "output" && (logLine.MatchString(ev.Output) || strings.Contains(ev.Output, "FAIL")) {
			text.WriteString(ev.Output)
		}
		if ev.Test == "" || strings.Contains(ev.Test, "/") {
			continue
		}
		switch ev.Action {
		case "pass":
			passed++
		case "fail":
			failed++
		case "skip":
			skipped++
		}
	}
	c.output = text.String()
	c.note = fmt.Sprintf("%d tests", passed)
	if failed > 0 {
		c.note += fmt.Sprintf(", %d failed", failed)
	}
	if skipped > 0 {
		c.note += fmt.Sprintf(", %d skipped", skipped)
	}
	if c.status == "passed" && passed == 0 {
		c.status, c.note = "failed", "no such test"
	}
}

func (c *check) how() string {
	if len(c.Run) > 0 {
		var w []string
		for _, a := range c.Run {
			if strings.Contains(a, " ") {
				a = `"` + a + `"`
			}
			w = append(w, a)
		}
		return strings.Join(w, " ")
	}
	s := strings.Join(c.Pkgs, " ")
	if c.Test != "" {
		s += " " + strings.ReplaceAll(c.Test, "|", ", ")
	}
	return s
}

func (r *row) status() string {
	n := map[string]int{}
	for _, c := range r.Checks {
		n[c.status]++
	}
	switch {
	case n["failed"] > 0:
		return "FAILED"
	case n["passed"] == 0:
		return "skipped"
	case n["skipped"]+len(r.Skipped) > 0:
		return "passed in part"
	}
	return "passed"
}

// computer says what the checks ran on and what was checked.
func computer() string {
	say := func(name string, args ...string) string {
		out, err := exec.Command(name, args...).Output()
		if err != nil {
			return "unknown"
		}
		return strings.TrimSpace(string(out))
	}
	field := func(file, key string) string {
		b, _ := os.ReadFile(file)
		for line := range strings.Lines(string(b)) {
			if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == key {
				return strings.TrimSpace(v)
			}
		}
		return "unknown"
	}
	commit := say("git", "rev-parse", "HEAD")
	if say("git", "status", "--porcelain", "--ignore-submodules") != "" {
		commit += ", with changes that are not committed"
	}
	s := fmt.Sprintf("Commit %s, %s. %s, %d processors, %s of memory, no graphics card. %s; %s.\n\n", commit, time.Now().UTC().Format("2006-01-02 15:04 UTC"),
		field("/proc/cpuinfo", "model name"), runtime.NumCPU(), field("/proc/meminfo", "MemTotal"), say("go", "version"), say("uname", "-sr"))
	for _, m := range models.All {
		have := "installed"
		if !models.Installed("resources/models", m) {
			have = "not installed"
		}
		s += fmt.Sprintf("- %s: %s, archive sha256 %s\n", m.Title, have, m.SHA256)
	}
	return s + "\n"
}

// byID gives the result for each number of the owner's list.
func byID(rows []*row) string {
	of := map[string][]*check{}
	for _, r := range rows {
		for _, c := range r.Checks {
			for _, id := range c.IDs {
				of[id] = append(of[id], c)
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n| Number | Result | Checked by |\n|---|---|---|\n")
	for _, id := range slices.Sorted(maps.Keys(of)) {
		x, how := row{Checks: of[id]}, []string{}
		for _, c := range x.Checks {
			how = append(how, "`"+c.how()+"`")
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", id, x.status(), strings.Join(how, "; "))
	}
	return b.String()
}

func main() {
	out := flag.String("o", "", "write the table to this file as well")
	only := flag.String("only", "", "run only this row")
	flag.Parse()
	var rows []*row
	if err := json.Unmarshal(matrix, &rows); err != nil {
		fmt.Fprintln(os.Stderr, "atcaccept:", err)
		os.Exit(2)
	}
	if *only != "" {
		rows = slices.DeleteFunc(rows, func(r *row) bool { return !strings.EqualFold(r.Area, *only) })
	}

	// Two at a time, as each already uses several processors; then what
	// measures time.
	var wg sync.WaitGroup
	slots := make(chan bool, 2)
	each := func(alone bool, f func(*check)) {
		for _, r := range rows {
			for _, c := range r.Checks {
				if c.Alone == alone {
					f(c)
				}
			}
		}
	}
	each(false, func(c *check) {
		wg.Go(func() {
			slots <- true
			c.do()
			<-slots
			fmt.Fprintf(os.Stderr, "%-8s %6.1f s  %s\n", c.status, c.took.Seconds(), c.how())
		})
	})
	wg.Wait()
	each(true, func(c *check) {
		c.do()
		fmt.Fprintf(os.Stderr, "%-8s %6.1f s  %s\n", c.status, c.took.Seconds(), c.how())
	})

	var b, details strings.Builder
	fmt.Fprintf(&b, "| Area | Result |\n|---|---|\n")
	failed := false
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %s |\n", r.Area, r.status())
		failed = failed || r.status() == "FAILED"
		fmt.Fprintf(&details, "\n### %s: %s\n\n", r.Area, r.status())
		for _, c := range r.Checks {
			note := c.note
			if note != "" {
				note += ", "
			}
			fmt.Fprintf(&details, "- **%s**: %s. `%s` (%s%.1f s)\n", c.status, c.Claim, c.how(), note, c.took.Seconds())
			if c.Show || c.status == "failed" {
				o := strings.TrimSpace(c.output)
				if len(o) > 6000 {
					o = "…" + o[len(o)-6000:]
				}
				fmt.Fprintf(&details, "\n```\n%s\n```\n\n", o)
			}
		}
		for _, s := range r.Skipped {
			fmt.Fprintf(&details, "- **skipped**: %s.\n", s)
		}
	}
	report := computer() + b.String() + byID(rows) + details.String()
	fmt.Print(report)
	if *out != "" {
		if err := os.WriteFile(*out, []byte(report), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "atcaccept:", err)
			os.Exit(2)
		}
	}
	if failed {
		os.Exit(1)
	}
}
