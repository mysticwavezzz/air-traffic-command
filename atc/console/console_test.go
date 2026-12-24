package console

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/store"
)

// TestShiftByCommands plays through a shift with nothing but typed lines.
func TestShiftByCommands(t *testing.T) {
	env, err := game.NewEnv(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "saves.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	c := &Console{Env: env, St: st, Out: &out}
	do := func(line, want string) string {
		t.Helper()
		out.Reset()
		if err := c.Do(line); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		if !strings.Contains(out.String(), want) {
			t.Fatalf("%q gave %q, without %q", line, out.String(), want)
		}
		return out.String()
	}
	refuse := func(line string) {
		t.Helper()
		if err := c.Do(line); err == nil {
			t.Errorf("%q was accepted", line)
		}
	}

	refuse("offers") // no save is open
	refuse("new demo easy")
	do("new demo sandbox 42 A Demonstration", "")
	refuse("new demo sandbox") // it exists
	do("library hold short", "2-4-3")
	do("board 3", "")
	refuse("strips") // no shift
	do("shift RIC_GND+RIC_DEL 30 relief", "")
	refuse("shift RIC_TWR")
	if s := do("positions", "RIC_GND"); !strings.Contains(s, "RIC_TWR") {
		t.Error(s)
	}
	refuse("ack 99 all")
	refuse("ack x all")
	do("say NOBODY123 pushback approved", "nobody by that callsign")
	do("wait 30", "")
	do("auto 600", "")
	do("strips", "")
	do("save", "")

	// The program is closed and started again in the middle of the shift.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if c.St, err = store.Open(path); err != nil {
		t.Fatal(err)
	}
	defer func() { c.St.Close() }()
	c.G = nil
	do("saves", "demo")
	do("open demo", "")
	do("resume", "")
	do("auto 120", "")
	do("end", "")
	do("debrief S0001", "")
	do("seek S0001 300", "")
	do("verify S0001", "identical")
	do("news 3", "")
	refuse("nonsense")
	refuse("debrief S9999")
	do("help", "practice")
}
