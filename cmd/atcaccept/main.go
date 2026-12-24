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
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed matrix.json
var matrix []byte

type check struct {
	Claim string   `json:"claim"`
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
	report := b.String() + details.String()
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
