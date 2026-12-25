package viceair

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/mmp/vice/atc/facility"
)

// needed shows VICE its resources without the scenarios of facilities that
// are not in this game. With the whole country, they take 0.9 GB of memory and
// most of the time that the program needs to start.
type needed struct {
	fs.StatFS
	files map[string]bool // of the scenarios
}

var owner = regexp.MustCompile(`"(?:tracon|artcc)"\s*:\s*"([A-Z0-9]+)"`)

// only finds the scenario files of the VICE facilities that ours are in. VICE
// checks all files of one together, so that it needs every one of them.
func only(all fs.StatFS) (fs.StatFS, error) {
	var names []string
	for _, id := range facility.Builtins() {
		f, err := facility.Builtin(id)
		if err != nil {
			return nil, err
		}
		names = append(names, f.Airspace.Tracon)
	}
	n := needed{all, map[string]bool{}}
	es, err := fs.ReadDir(all, "scenarios")
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := fs.ReadFile(all, "scenarios/"+e.Name())
		if err != nil {
			return nil, err
		}
		if m := owner.FindSubmatch(b); m != nil && slices.Contains(names, string(m[1])) {
			n.files[e.Name()] = true
		}
	}
	return n, nil
}

func (n needed) ReadDir(name string) ([]fs.DirEntry, error) {
	es, err := fs.ReadDir(n.StatFS, name)
	switch name {
	case "scenarios":
		es = slices.DeleteFunc(es, func(e fs.DirEntry) bool { return !n.files[e.Name()] })
	case "briefs": // VICE's own introductions, which this game does not show
		es = nil
	}
	return es, err
}
