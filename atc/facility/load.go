package facility

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	atcres "github.com/mmp/vice/resources/atc"
)

// more are the airports of a directory that somebody asked for, which do not
// ship with the program.
var more struct {
	sync.Mutex
	dir  string
	ids  []string
	over bool
}

// Extend adds the registered airports of a directory, for trying them out.
// Each is a subdirectory with a facility.json, as the airport tool makes them.
// An airport that ships with the program stays as it is, unless over is set.
// Call it before anything else is loaded.
func Extend(dir string, over bool, only ...string) error {
	es, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var ids []string
	for _, e := range es {
		id := e.Name()
		if _, err := os.Stat(filepath.Join(dir, id, "facility.json")); err != nil || len(only) > 0 && !slices.Contains(only, id) {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return fmt.Errorf("no registered airport is in %s", dir)
	}
	more.Lock()
	defer more.Unlock()
	more.dir, more.ids, more.over = dir, ids, over
	return nil
}

// Extra returns the directory of an airport that does not ship with the
// program, or "".
func Extra(id string) string {
	more.Lock()
	defer more.Unlock()
	id = strings.ToUpper(id)
	if !slices.Contains(more.ids, id) || !more.over && slices.Contains(shipped(), id) {
		return ""
	}
	return filepath.Join(more.dir, id)
}

func shipped() []string {
	es, _ := atcres.FS.ReadDir("facilities")
	var ids []string
	for _, e := range es {
		ids = append(ids, strings.ToUpper(strings.TrimSuffix(e.Name(), ".json")))
	}
	return ids
}

// Builtins lists the facilities that ship with the program, and those that
// were added.
func Builtins() []string {
	ids := shipped()
	more.Lock()
	defer more.Unlock()
	for _, id := range more.ids {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Builtin loads a facility that ships with the program, such as "KRIC".
func Builtin(id string) (*Facility, error) {
	if dir := Extra(id); dir != "" {
		b, err := os.ReadFile(filepath.Join(dir, "facility.json"))
		if err != nil {
			return nil, err
		}
		return Load(bytes.NewReader(b))
	}
	b, err := atcres.FS.ReadFile("facilities/" + strings.ToLower(id) + ".json")
	if err != nil {
		return nil, err
	}
	f, err := Load(bytes.NewReader(b))
	if err == nil {
		f.local = local(id)
	}
	return f, err
}
