package facility

import "testing"

// The displays show one solid line for each way to go, and nothing that comes
// and goes beside it.
func TestLinesAreCalm(t *testing.T) {
	for _, id := range []string{"KRIC", "KRDU"} {
		f, err := Builtin(id)
		if err != nil {
			t.Fatal(err)
		}
		var holds [][]Point
		for _, m := range f.Marks() {
			switch m.Purpose {
			case EdgeLine, EdgeDashed, Enhanced, Intermediate, Unpainted:
				t.Errorf("%s: a line of kind %q is drawn", id, m.Purpose)
			case HoldRunway:
				holds = append(holds, m.Line)
			}
		}
		for i, a := range holds {
			for _, b := range holds[:i] {
				if a[0].Lerp(a[1], .5).Dist(b[0].Lerp(b[1], .5)) < 14 {
					t.Errorf("%s: two hold lines at one place, %v", id, a[0])
				}
			}
		}
	}
}
