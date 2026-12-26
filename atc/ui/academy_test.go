package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestClassroomPage(t *testing.T) {
	w := open(t)
	w.do("create", `{"name":"Test","mode":"virtual","seed":7}`)
	a := w.do("academy", `{}`)
	next := a["next"].(map[string]any)
	if next["course"] != "obs" || next["mode"] != "classroom" {
		t.Fatalf("the first suggestion is %v", next)
	}
	for _, c := range a["courses"].([]any) {
		c := c.(map[string]any)
		if c["id"] == "s1" && c["status"] != "locked" {
			t.Errorf("ground is %v for a beginner", c["status"])
		}
	}
	m := next["module"].(string)
	w.do("teach", fmt.Sprintf(`{"module":%q,"mode":"classroom"}`, m))
	l := w.now()["lesson"].(map[string]any)
	if l["step"].(float64) != 1 || l["saying"] != nil {
		t.Errorf("it begins with %v", l["step"])
	}
	// Nothing is spoken before the page shows what goes with it.
	w.do("instructor", fmt.Sprintf(`{"do":"shown","revision":%v}`, l["revision"]))
	if l = w.now()["lesson"].(map[string]any); l["saying"] == nil {
		t.Error("nothing is said after the page has drawn it")
	}
	w.do("ask", `{"text":"say again"}`)
	w.do("ask", `{"text":"What is a readback for?"}`)
	l = w.now()["lesson"].(map[string]any)
	if ls := l["lines"].([]any); !strings.Contains(fmt.Sprint(ls[len(ls)-1]), "instructor") || !strings.Contains(fmt.Sprint(ls[len(ls)-1]), "readback") {
		t.Errorf("a question was answered with %v", ls[len(ls)-1])
	}
	if code, _ := w.try("rate", `{"rate":1}`); code == 200 && l["exercise"] == nil {
		t.Error("a clock runs without a shift")
	}
	if d := w.do("instructor", `{"do":"end"}`); d["text"] == "" {
		t.Error("no word at the end")
	}
	if code, m := w.try("instructor", `{"do":"next"}`); code != 409 || m["code"] != "no_lesson" {
		t.Errorf("after the end: %d %v", code, m)
	}
	// The quiz of the module comes without its answers.
	x := w.do("academy_module", fmt.Sprintf(`{"id":%q}`, m))
	if q := fmt.Sprint(x["quiz"]); len(x["quiz"].([]any)) == 0 || strings.Contains(q, "answer") || strings.Contains(q, "why") {
		t.Errorf("quiz: %.300s", q)
	}
	if code, body := w.get("/charts/krdu/AD"); code != 200 || !strings.HasPrefix(body, "RIFF") {
		t.Errorf("the airport diagram: %d", code)
	}
	if code, _ := w.get("/charts/krdu/..%2findex.json"); code == 200 {
		t.Error("a file that is no chart was served")
	}
}

func TestPlansAtDelivery(t *testing.T) {
	w := open(t)
	w.do("create", `{"name":"Test","mode":"sandbox","seed":7}`)
	w.do("teach", `{"module":"del-plan","mode":"guided"}`)
	w.do("rate", `{"rate":8}`)
	var fs []any
	for range 100 {
		time.Sleep(100 * time.Millisecond)
		fs = w.now()["shift"].(map[string]any)["flights"].([]any)
		if len(fs) > 3 {
			break
		}
	}
	w.do("rate", `{"rate":0}`)
	_, body := w.get("/api/state")
	for _, s := range []string{`"case"`, `"issues"`} {
		if strings.Contains(body, s) {
			t.Errorf("the state has %s in it", s)
		}
	}
	for _, f := range fs {
		f := f.(map[string]any)
		if f["plan"] == nil {
			continue
		}
		cs := f["cs"].(string)
		w.do("act", fmt.Sprintf(`{"kind":"amend","callsign":%q,"to":"cruise","text":"24000","outcome":"a test"}`, cs))
		for _, g := range w.now()["shift"].(map[string]any)["flights"].([]any) {
			if g := g.(map[string]any); g["cs"] == cs {
				p := g["plan"].(map[string]any)
				if g["cruise"].(float64) != 24000 || len(p["amended"].([]any)) != 1 {
					t.Errorf("after the amendment: %v", p)
				}
			}
		}
		// The instructor takes the controls, and nothing gets through.
		w.do("instructor", `{"do":"give"}`)
		if code, m := w.try("act", fmt.Sprintf(`{"kind":"amend","callsign":%q,"to":"cruise","text":"25000"}`, cs)); code == 200 {
			t.Errorf("the student acted while the instructor had the controls: %v", m)
		}
		if code, _ := w.try("key?down=1", ``); code == 200 {
			t.Error("the radio was keyed while the instructor had the controls")
		}
		w.do("instructor", `{"do":"take"}`)
		w.do("act", fmt.Sprintf(`{"kind":"amend","callsign":%q,"to":"cruise","text":"25000"}`, cs))
		return
	}
	t.Fatal("no plan to look at")
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// now is what the windows are told.
func (w *window) now() map[string]any {
	w.t.Helper()
	code, body := w.get("/api/state")
	if code != 200 {
		w.t.Fatal(code, body)
	}
	return decode(w.t, body)
}

// TestNoNulls opens each lesson and each demonstration at its position and
// looks for lists that are null: the pages count on a list, also where
// nothing is in it.
func TestNoNulls(t *testing.T) {
	w := open(t)
	w.do("create", `{"name":"Test","mode":"sandbox","seed":7}`)
	found := map[string]string{}
	var walk func(where, path string, v any)
	walk = func(where, path string, v any) {
		switch v := v.(type) {
		case nil:
			found[path] = where
		case []any:
			for _, x := range v {
				walk(where, path+"[]", x)
			}
		case map[string]any:
			for k, x := range v {
				walk(where, path+"."+k, x)
			}
		}
	}
	for _, m := range []string{"del-plan", "gnd-taxi", "twr-departures", "dep-basics", "app-final", "s3-combined", "ctr-sector"} {
		for _, mode := range []string{"classroom", "guided"} {
			if code, a := w.try("teach", fmt.Sprintf(`{"module":%q,"mode":%q}`, m, mode)); code != 200 {
				t.Fatalf("%s %s: %v", m, mode, a)
			}
			walk(m+" "+mode, "", w.now())
			w.do("instructor", `{"do":"end"}`)
		}
	}
	may := map[string]bool{".shift.targets[].alt": true} // no transponder, no altitude
	for p, where := range found {
		if !may[p] {
			t.Errorf("%s is null in %s", p, where)
		}
	}
}
