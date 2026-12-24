package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mmp/vice/atc/event"
)

func open(t *testing.T) *Store {
	s, err := Open(filepath.Join(t.TempDir(), "a file?.atc"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Create(Save{ID: "S1", Name: "One", Mode: "virtual"}); err != nil {
		t.Fatal(err)
	}
	return s
}

func events(n int) *event.Log {
	l := event.NewLog()
	for i := range n {
		l.Append(event.Event{Time: time.Unix(int64(i), 0), Type: "t", Source: event.SourceSim, Entity: []string{"A", "B"}[i%2], Data: map[string]string{"i": "x"}})
	}
	return l
}

func TestRoundTrip(t *testing.T) {
	s := open(t)
	l := events(10)
	type doc struct{ A, B int }
	if err := s.Write("S1", Batch{Docs: []Doc{{"world", "", doc{1, 2}}}, Events: map[string][]event.Event{"w": l.All()[:4]}, App: "x"}); err != nil {
		t.Fatal(err)
	}
	// Writing the same events again adds only the new ones.
	if err := s.Write("S1", Batch{Docs: []Doc{{"world", "", doc{3, 4}}}, Events: map[string][]event.Event{"w": l.All()}}); err != nil {
		t.Fatal(err)
	}
	var d doc
	if err := s.Read("S1", "world", "", &d); err != nil || d != (doc{3, 4}) {
		t.Errorf("%v %v", d, err)
	}
	if err := s.Read("S1", "world", "other", &d); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
	es, err := s.Events("S1", Query{Stream: "w"})
	if err != nil || !reflect.DeepEqual(es, l.All()) {
		t.Errorf("%v %v", es, err)
	}
	if es, _ := s.Events("S1", Query{Stream: "w", After: 3, Entity: "B", Limit: 2}); len(es) != 2 || es[0].Seq != 4 || es[1].Seq != 6 {
		t.Errorf("%v", es)
	}
	if err := s.Verify("S1", "w", l.Digest()); err != nil {
		t.Error(err)
	}

	x, err := s.Export("S1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(x)
	var y Export
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatal(err)
	}
	if err := s.Import(&y, "S2"); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify("S2", "w", l.Digest()); err != nil {
		t.Error(err)
	}
	if ls, _ := s.List(); len(ls) != 2 {
		t.Errorf("%v", ls)
	}
	if err := s.Delete("S1"); err != nil {
		t.Fatal(err)
	}
	if es, _ := s.Events("S1", Query{Stream: "w"}); len(es) != 0 {
		t.Error("events of a deleted save are left")
	}
	if err := s.Write("S1", Batch{}); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}

func TestAllOrNothing(t *testing.T) {
	s := open(t)
	l := events(5)
	err := s.Write("S1", Batch{Docs: []Doc{{"world", "", 1}}, Events: map[string][]event.Event{"w": l.All()[2:]}}) // 1 and 2 are missing
	if err == nil {
		t.Fatal("a gap was accepted")
	}
	var v int
	if err := s.Read("S1", "world", "", &v); !errors.Is(err, ErrNotFound) {
		t.Error("half of a batch was written")
	}
}

func TestDamageIsReported(t *testing.T) {
	s := open(t)
	l := events(300)
	if err := s.Write("S1", Batch{Docs: []Doc{{"world", "", "x"}}, Events: map[string][]event.Event{"w": l.All()}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE doc SET data = CAST('\"y\"' AS BLOB)"); err != nil {
		t.Fatal(err)
	}
	var v string
	if err := s.Read("S1", "world", "", &v); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a changed document was read: %v", err)
	}
	if _, err := s.db.Exec("UPDATE event SET data = CAST(replace(CAST(data AS TEXT), 'x', 'y') AS BLOB) WHERE seq = 3"); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify("S1", "w", l.Digest()); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a changed event was not noticed: %v", err)
	}
	s.Close()

	b, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 4096; i < len(b); i += 7 {
		b[i] ^= 0x5a
	}
	if err := os.WriteFile(s.path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(s.path); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a damaged file: %v", err)
	}
	if err := os.WriteFile(s.path, []byte("this is some other kind of file, and rather long at that, so that it is read as one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(s.path); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a text file: %v", err)
	}
}

func TestMigrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.atc")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{migrations[0], "PRAGMA user_version = 1", "INSERT INTO save VALUES ('S', 'Old', 'virtual', 1, 1)"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get("S"); err != nil || v.Name != "Old" {
		t.Errorf("%v %v", v, err)
	}
	if _, err := os.Stat(path + ".v1.bak"); err != nil {
		t.Error("no backup was made before the upgrade")
	}
	if _, err := s.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(path); !errors.Is(err, ErrNewer) {
		t.Errorf("a file from the future: %v", err)
	}
}

func TestBackup(t *testing.T) {
	s := open(t)
	p := filepath.Join(t.TempDir(), "b.atc")
	if err := s.Backup(p); err != nil {
		t.Fatal(err)
	}
	b, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := b.Get("S1"); err != nil {
		t.Error(err)
	}
}
