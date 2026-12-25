package career

import "testing"

// TestCoach: mistakes bring a subject up, good sessions and its lesson let it
// go again, and none of it touches a qualification.
func TestCoach(t *testing.T) {
	p, _ := New("p", "P", "virtual", now)
	if len(p.Weak()) != 0 {
		t.Fatal("weak before the first session")
	}
	p.Learn("S1", []Observed{{Subject: "ground", Score: 55, Faults: 2}, {Subject: "radio", Score: 95}, {Subject: "nonsense", Faults: 9}})
	w := p.Weak()
	if len(w) != 1 || w[0].Subject != "ground" || w[0].Sessions[0] != "S1" {
		t.Fatalf("%+v", w)
	}
	p.Recommend("radio", "DEV-0001", now)
	p.Recommend("radio", "DEV-0002", now)
	if w = p.Weak(); len(w) != 2 || w[0].Subject != "radio" || w[0].Why != "recommended after DEV-0001" {
		t.Fatalf("%+v", w)
	}
	var right []int
	for _, q := range FindLesson("radio").Quiz {
		right = append(right, q.Answer)
	}
	if _, err := p.Answer("radio", right, now); err != nil {
		t.Fatal(err)
	}
	for range 8 {
		p.Learn("S2", []Observed{{Subject: "ground", Score: 96}})
	}
	if w = p.Weak(); len(w) != 0 {
		t.Fatalf("still %+v", w)
	}
	if len(p.Held) != 0 {
		t.Error("the coach gave a qualification")
	}
}
