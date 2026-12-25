package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmp/vice/atc/store"
)

func TestPrefs(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	type q = struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	s := &Server{st: st}
	if _, err := s.prefer(q{"PCT_RIC", json.RawMessage(`{"range":30}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.prefer(q{"x", json.RawMessage(`"` + strings.Repeat("a", prefsMax) + `"`)}); err == nil {
		t.Error("there is no limit")
	}
	s = &Server{st: st} // the program is started again
	v, _ := s.prefs(none{})
	if b, _ := json.Marshal(v); !strings.Contains(string(b), `"range":30`) {
		t.Errorf("forgotten: %s", b)
	}
	if err := os.WriteFile(s.prefsFile(), []byte("{dam"), 0o644); err != nil {
		t.Fatal(err)
	}
	s = &Server{st: st}
	if v, err := s.prefs(none{}); err != nil || len(v.(map[string]json.RawMessage)) != 0 {
		t.Error("a damaged file: ", v, err)
	}
}
