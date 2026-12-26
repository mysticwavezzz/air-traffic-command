package academy

import (
	"strconv"
	"testing"

	"github.com/mmp/vice/atc/facility"
)

// TestCurriculum follows every reference in the curriculum, and finds every
// word that a lesson points at on its chart.
func TestCurriculum(t *testing.T) {
	if err := The.Check(func(f, id string) bool { return facility.ChartsOf(f).Get(id) != nil }); err != nil {
		t.Error(err)
	}
	for _, m := range The.Modules {
		for i, s := range m.Steps {
			for _, a := range s.Do {
				if a.Args["word"] == "" {
					continue
				}
				n, _ := strconv.Atoi(a.Args["nth"])
				if _, ok := facility.ChartsOf(m.Facility).Get(a.Args["chart"]).Where(a.Args["word"], n); !ok {
					t.Errorf("%s, step %d: %q is not on %s", m.ID, i+1, a.Args["word"], a.Args["chart"])
				}
			}
			if len(s.Say) > 420 {
				t.Errorf("%s, step %d is too long to listen to: %d letters", m.ID, i+1, len(s.Say))
			}
		}
	}
	// An answer in the words of the right option counts, and of the others not.
	for _, q := range The.Questions {
		for i, o := range q.Options {
			if len(o) > 4 && q.Grade(-1, o) != (i == q.Answer) {
				t.Errorf("%s: %q was graded wrongly", q.ID, o)
			}
		}
	}
}
