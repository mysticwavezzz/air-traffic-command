package ui

import (
	"strings"
	"testing"
)

// TestTell: explanations come without a language model, from what is on
// file, and an observer does not get them.
func TestTell(t *testing.T) {
	w := open(t)
	if _, m := w.try("v2/tell", `{"what":"progress"}`); m["code"] != "no_save" {
		t.Errorf("%v", m)
	}
	w.do("create", `{"name":"Test","mode":"professional","seed":7}`)
	m := w.do("v2/tell", `{"what":"rule","id":"luaw"}`)
	said, _ := m["said"].(map[string]any)
	if text, _ := said["text"].(string); !strings.Contains(text, "7110.65") || said["fallback"] != true || !strings.Contains(text, "took effect") {
		t.Errorf("%v", m)
	}
	if _, m := w.try("v2/tell", `{"what":"rule","id":"none"}`); m["code"] != "not_found" {
		t.Errorf("%v", m)
	}
	r, err := w.watching().Post(w.url+"/api/v2/tell", "application/json", strings.NewReader(`{"what":"progress"}`))
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 403 {
		t.Errorf("an observer was told: %d", r.StatusCode)
	}
}
