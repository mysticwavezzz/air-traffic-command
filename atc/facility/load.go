package facility

import (
	"bytes"
	"strings"

	atcres "github.com/mmp/vice/resources/atc"
)

// Builtins lists the facilities that ship with the program.
func Builtins() []string {
	es, _ := atcres.FS.ReadDir("facilities")
	var ids []string
	for _, e := range es {
		ids = append(ids, strings.ToUpper(strings.TrimSuffix(e.Name(), ".json")))
	}
	return ids
}

// Builtin loads a facility that ships with the program, such as "KRIC".
func Builtin(id string) (*Facility, error) {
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
