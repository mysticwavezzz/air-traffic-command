package event

import (
	"testing"
	"time"
)

func TestLog(t *testing.T) {
	l := NewLog()
	var seen []uint64
	l.OnAppend(func(e Event) { seen = append(seen, e.Seq) })
	for i := range 5 {
		l.Append(Event{Time: time.Unix(int64(i), 0), Type: "a", Source: SourceSim})
	}
	if len(seen) != 5 || l.Next() != 6 || l.Len() != 5 {
		t.Fatalf("%v %d %d", seen, l.Next(), l.Len())
	}
	if d, err := Verify(l.All()); err != nil || d != l.Digest() {
		t.Errorf("%s %v", d, err)
	}
	if _, err := Verify(l.All()[1:]); err == nil {
		t.Error("a missing event was not noticed")
	}
	if es := l.Since(3); len(es) != 2 || es[0].Seq != 4 {
		t.Errorf("%v", es)
	}
	if _, ok := l.Get(9); ok {
		t.Error("there is no event 9")
	}

	r, err := Resume(l.Next(), l.Digest())
	if err != nil {
		t.Fatal(err)
	}
	e := Event{Time: time.Unix(9, 0), Type: "b"}
	r.Append(e)
	l.Append(e)
	if r.Digest() != l.Digest() {
		t.Error("a resumed log goes on differently")
	}
	if e, ok := r.Get(6); !ok || e.Type != "b" {
		t.Error("the resumed log lost its event")
	}
	if _, err := Resume(1, "zz"); err == nil {
		t.Error("a malformed digest was accepted")
	}
}
