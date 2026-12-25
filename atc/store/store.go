// Package store keeps saves in one SQLite file: what each save consists of as
// documents, and its events, which are only ever added to.
//
// Everything that belongs together is written in one transaction, so a crash
// leaves the state before it or the state after it. Documents carry a hash
// and events a chain of them; a file that was damaged is reported as such and
// not played on from.
package store

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the database driver

	"github.com/mmp/vice/atc/event"
)

// migrations bring a file from one version to the next. They are never
// changed once released, only added to.
var migrations = []string{
	// 1
	`CREATE TABLE save (
		id TEXT PRIMARY KEY, name TEXT NOT NULL, mode TEXT NOT NULL,
		created INTEGER NOT NULL, updated INTEGER NOT NULL) STRICT;
	CREATE TABLE doc (
		save TEXT NOT NULL REFERENCES save(id) ON DELETE CASCADE,
		kind TEXT NOT NULL, id TEXT NOT NULL, data BLOB NOT NULL, sha256 TEXT NOT NULL,
		PRIMARY KEY (save, kind, id)) STRICT;
	CREATE TABLE event (
		save TEXT NOT NULL REFERENCES save(id) ON DELETE CASCADE,
		stream TEXT NOT NULL, seq INTEGER NOT NULL, time INTEGER NOT NULL,
		type TEXT NOT NULL, entity TEXT NOT NULL, data BLOB NOT NULL,
		PRIMARY KEY (save, stream, seq)) STRICT, WITHOUT ROWID;`,
	// 2
	`CREATE INDEX event_entity ON event (save, entity, stream, seq);
	ALTER TABLE save ADD COLUMN app TEXT NOT NULL DEFAULT '';`,
}

// Version is the format this program writes.
func Version() int { return len(migrations) }

var (
	ErrNewer    = errors.New("the file was written by a newer version of this program")
	ErrCorrupt  = errors.New("the file is damaged")
	ErrNotFound = errors.New("not found")
)

// Store is an open file. It is safe for concurrent use.
type Store struct {
	db   *sql.DB
	path string
	now  func() time.Time
}

// Open opens a file or makes a new one. An older file is copied to a backup
// beside it before it is brought up to date.
func Open(path string) (*Store, error) {
	_, statErr := os.Stat(path)
	fresh := os.IsNotExist(statErr)
	db, err := sql.Open("sqlite", "file:"+strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)+
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, path: path, now: time.Now}
	if err := s.prepare(fresh); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) prepare(fresh bool) error {
	if err := s.Integrity(); err != nil {
		return err
	}
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return damaged(err)
	}
	switch {
	case v > len(migrations):
		return fmt.Errorf("%w: %s has version %d, this program reads up to %d", ErrNewer, s.path, v, len(migrations))
	case v == len(migrations):
		return nil
	case v > 0 && !fresh:
		if err := s.Backup(fmt.Sprintf("%s.v%d.bak", s.path, v)); err != nil {
			return fmt.Errorf("backup before the upgrade: %w", err)
		}
	}
	for ; v < len(migrations); v++ {
		err := s.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(migrations[v]); err != nil {
				return err
			}
			_, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("upgrade to version %d: %w", v+1, err)
		}
	}
	return nil
}

// Integrity has SQLite check the file.
func (s *Store) Integrity() error {
	var r string
	if err := s.db.QueryRow("PRAGMA quick_check(1)").Scan(&r); err != nil {
		return damaged(err)
	}
	if r != "ok" {
		return fmt.Errorf("%w: %s", ErrCorrupt, r)
	}
	return nil
}

func damaged(err error) error {
	for _, m := range []string{"malformed", "not a database", "corrupt"} {
		if strings.Contains(err.Error(), m) {
			return fmt.Errorf("%w: %w", ErrCorrupt, err)
		}
	}
	return err
}

func (s *Store) Close() error { return s.db.Close() }
func (s *Store) Path() string { return s.path }

// Backup writes a copy to a new file.
func (s *Store) Backup(path string) error {
	tmp := path + ".tmp"
	_ = os.Remove(tmp) // of a backup that did not finish
	if _, err := s.db.Exec("VACUUM INTO ?", tmp); err != nil {
		return damaged(err)
	}
	return os.Rename(tmp, path)
}

// Keep makes a copy of the file before a program that is not the one that wrote
// it last changes anything in it. There is one copy for each program that
// wrote it; it is never overwritten. It returns the copy's name, or "".
func (s *Store) Keep(app string) (string, error) {
	saves, err := s.List()
	if err != nil {
		return "", err
	}
	for _, v := range saves {
		if v.App == app {
			continue
		}
		was := strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
				return r
			}
			return '-'
		}, v.App)
		name := s.path + ".from-" + cmp.Or(was, "unknown") + ".bak"
		if _, err := os.Stat(name); err == nil {
			continue
		}
		return name, s.Backup(name)
	}
	return "", nil
}

func (s *Store) tx(f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return damaged(err)
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback()
		return damaged(err)
	}
	return damagedNil(tx.Commit())
}

func damagedNil(err error) error {
	if err == nil {
		return nil
	}
	return damaged(err)
}

// Save is an entry of the list of saves.
type Save struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Mode    string    `json:"mode"`
	Created time.Time `json:"created"` // by the wall clock
	Updated time.Time `json:"updated"`
	App     string    `json:"app,omitempty"` // that wrote it last
}

// Create adds a save.
func (s *Store) Create(v Save) error {
	if v.ID == "" || v.Name == "" || v.Mode == "" {
		return errors.New("a save needs an ID, a name and a mode")
	}
	now := s.now().UnixMilli()
	_, err := s.db.Exec("INSERT INTO save (id, name, mode, created, updated, app) VALUES (?, ?, ?, ?, ?, ?)", v.ID, v.Name, v.Mode, now, now, v.App)
	return damagedNil(err)
}

// List returns the saves, the last played first.
func (s *Store) List() ([]Save, error) {
	rows, err := s.db.Query("SELECT id, name, mode, created, updated, app FROM save ORDER BY updated DESC, id")
	if err != nil {
		return nil, damaged(err)
	}
	defer rows.Close()
	var out []Save
	for rows.Next() {
		var v Save
		var c, u int64
		if err := rows.Scan(&v.ID, &v.Name, &v.Mode, &c, &u, &v.App); err != nil {
			return nil, damaged(err)
		}
		v.Created, v.Updated = time.UnixMilli(c).UTC(), time.UnixMilli(u).UTC()
		out = append(out, v)
	}
	return out, damagedNil(rows.Err())
}

// Get returns one entry of the list.
func (s *Store) Get(id string) (Save, error) {
	l, err := s.List()
	for _, v := range l {
		if v.ID == id {
			return v, nil
		}
	}
	if err == nil {
		err = fmt.Errorf("save %s: %w", id, ErrNotFound)
	}
	return Save{}, err
}

// Delete removes a save and everything in it.
func (s *Store) Delete(id string) error {
	r, err := s.db.Exec("DELETE FROM save WHERE id = ?", id)
	if err != nil {
		return damaged(err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fmt.Errorf("save %s: %w", id, ErrNotFound)
	}
	return nil
}

// Batch is what is written together.
type Batch struct {
	Docs   []Doc
	Events map[string][]event.Event // by stream
	App    string
}

// Doc is a part of a save, as JSON.
type Doc struct {
	Kind, ID string
	Value    any
}

// Write writes a batch: all of it or nothing. Events that are there already
// must be the same.
func (s *Store) Write(save string, b Batch) error {
	return s.tx(func(tx *sql.Tx) error {
		r, err := tx.Exec("UPDATE save SET updated = max(updated, ?), app = ? WHERE id = ?", s.now().UnixMilli(), b.App, save)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return fmt.Errorf("save %s: %w", save, ErrNotFound)
		}
		for _, d := range b.Docs {
			data, err := json.Marshal(d.Value)
			if err != nil {
				return fmt.Errorf("%s %s: %w", d.Kind, d.ID, err)
			}
			if _, err := tx.Exec("INSERT INTO doc (save, kind, id, data, sha256) VALUES (?, ?, ?, ?, ?) "+
				"ON CONFLICT DO UPDATE SET data = excluded.data, sha256 = excluded.sha256", save, d.Kind, d.ID, data, hash(data)); err != nil {
				return err
			}
		}
		ins, err := tx.Prepare("INSERT INTO event (save, stream, seq, time, type, entity, data) VALUES (?, ?, ?, ?, ?, ?, ?)")
		if err != nil {
			return err
		}
		defer ins.Close()
		for stream, es := range b.Events {
			var last sql.NullInt64
			if err := tx.QueryRow("SELECT max(seq) FROM event WHERE save = ? AND stream = ?", save, stream).Scan(&last); err != nil {
				return err
			}
			for _, e := range es {
				if int64(e.Seq) <= last.Int64 {
					continue
				}
				if int64(e.Seq) != last.Int64+1 {
					return fmt.Errorf("events of %s: %d follows %d", stream, e.Seq, last.Int64)
				}
				last.Int64++
				data, err := json.Marshal(e)
				if err != nil {
					return err
				}
				if _, err := ins.Exec(save, stream, e.Seq, e.Time.UnixMilli(), e.Type, e.Entity, data); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Read reads a document into v.
func (s *Store) Read(save, kind, id string, v any) error {
	var data []byte
	var sum string
	err := s.db.QueryRow("SELECT data, sha256 FROM doc WHERE save = ? AND kind = ? AND id = ?", save, kind, id).Scan(&data, &sum)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("%s %s of save %s: %w", kind, id, save, ErrNotFound)
	case err != nil:
		return damaged(err)
	case hash(data) != sum:
		return fmt.Errorf("%w: %s %s of save %s does not match its hash", ErrCorrupt, kind, id, save)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: %s %s of save %s: %w", ErrCorrupt, kind, id, save, err)
	}
	return nil
}

// Docs lists the documents of a kind.
func (s *Store) Docs(save, kind string) ([]string, error) {
	rows, err := s.db.Query("SELECT id FROM doc WHERE save = ? AND kind = ? ORDER BY id", save, kind)
	if err != nil {
		return nil, damaged(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, damaged(err)
		}
		out = append(out, id)
	}
	return out, damagedNil(rows.Err())
}

// Query picks events.
type Query struct {
	Stream string
	After  uint64
	Entity string // if set
	Limit  int    // if above 0
}

// Events returns events in order.
func (s *Store) Events(save string, q Query) ([]event.Event, error) {
	sq := "SELECT data FROM event WHERE save = ? AND stream = ? AND seq > ?"
	args := []any{save, q.Stream, q.After}
	if q.Entity != "" {
		sq += " AND entity = ?"
		args = append(args, q.Entity)
	}
	sq += " ORDER BY seq"
	if q.Limit > 0 {
		sq += " LIMIT ?"
		args = append(args, q.Limit)
	}
	rows, err := s.db.Query(sq, args...)
	if err != nil {
		return nil, damaged(err)
	}
	defer rows.Close()
	var out []event.Event
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, damaged(err)
		}
		var e event.Event
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, fmt.Errorf("%w: event of %s: %w", ErrCorrupt, q.Stream, err)
		}
		out = append(out, e)
	}
	return out, damagedNil(rows.Err())
}

// Verify reads all events of a stream and compares their chain with a digest.
func (s *Store) Verify(save, stream, digest string) error {
	es, err := s.Events(save, Query{Stream: stream})
	if err != nil {
		return err
	}
	d, err := event.Verify(es)
	if err != nil {
		return fmt.Errorf("%w: events of %s: %w", ErrCorrupt, stream, err)
	}
	if d != digest {
		return fmt.Errorf("%w: the events of %s are not those that were recorded", ErrCorrupt, stream)
	}
	return nil
}

// Export is a save as one JSON value.
type Export struct {
	Format  int                                   `json:"format"`
	Save    Save                                  `json:"save"`
	Docs    map[string]map[string]json.RawMessage `json:"docs"`
	Streams map[string][]event.Event              `json:"streams"`
}

// Export reads a whole save, to be kept elsewhere or moved.
func (s *Store) Export(id string) (*Export, error) {
	v, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	x := &Export{Format: Version(), Save: v, Docs: map[string]map[string]json.RawMessage{}, Streams: map[string][]event.Event{}}
	kinds, err := s.strings("SELECT DISTINCT kind FROM doc WHERE save = ? ORDER BY kind", id)
	if err != nil {
		return nil, err
	}
	for _, k := range kinds {
		x.Docs[k] = map[string]json.RawMessage{}
		ids, err := s.Docs(id, k)
		if err != nil {
			return nil, err
		}
		for _, d := range ids {
			var raw json.RawMessage
			if err := s.Read(id, k, d, &raw); err != nil {
				return nil, err
			}
			x.Docs[k][d] = raw
		}
	}
	streams, err := s.strings("SELECT DISTINCT stream FROM event WHERE save = ? ORDER BY stream", id)
	if err != nil {
		return nil, err
	}
	for _, st := range streams {
		if x.Streams[st], err = s.Events(id, Query{Stream: st}); err != nil {
			return nil, err
		}
	}
	return x, nil
}

func (s *Store) strings(q string, args ...any) ([]string, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, damaged(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, damaged(err)
		}
		out = append(out, v)
	}
	return out, damagedNil(rows.Err())
}

// Import adds a save that was exported, under a new ID.
func (s *Store) Import(x *Export, id string) error {
	if x.Format > Version() {
		return ErrNewer
	}
	v := x.Save
	v.ID = id
	if err := s.Create(v); err != nil {
		return err
	}
	b := Batch{Events: x.Streams, App: v.App}
	for k, m := range x.Docs {
		for d, raw := range m {
			b.Docs = append(b.Docs, Doc{k, d, raw})
		}
	}
	if err := s.Write(id, b); err != nil {
		_ = s.Delete(id)
		return err
	}
	return nil
}
