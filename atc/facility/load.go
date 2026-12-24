package facility

import (
	"bytes"
	"strings"

	atcres "github.com/mmp/vice/resources/atc"
)

// Builtin loads a facility that ships with the program, such as "KRIC".
func Builtin(id string) (*Facility, error) {
	b, err := atcres.FS.ReadFile("facilities/" + strings.ToLower(id) + ".json")
	if err != nil {
		return nil, err
	}
	return Load(bytes.NewReader(b))
}
