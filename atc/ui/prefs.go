package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// How somebody likes the displays is kept in a file beside the saves. The
// browser cannot keep it: the port, and so the address, is another one every
// time. It is not a part of a save, and losing it loses nothing that counts.

// prefsMax is how much one display may keep, in bytes.
const prefsMax = 32 << 10

func (s *Server) prefsFile() string { return filepath.Join(filepath.Dir(s.st.Path()), "displays.json") }

func (s *Server) prefs(none) (any, error) {
	if s.liked == nil {
		s.liked = map[string]json.RawMessage{}
		if b, err := os.ReadFile(s.prefsFile()); err == nil && json.Unmarshal(b, &s.liked) != nil {
			s.liked = map[string]json.RawMessage{} // a damaged file is as good as none
		}
	}
	return s.liked, nil
}

func (s *Server) prefer(q struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}) (any, error) {
	if q.Key == "" || len(q.Key) > 40 || len(q.Value) > prefsMax {
		return nil, errors.New("this cannot be kept")
	}
	if _, err := s.prefs(none{}); err != nil {
		return nil, err
	}
	if _, ok := s.liked[q.Key]; !ok && len(s.liked) >= 40 {
		return nil, errors.New("too much is kept already")
	}
	if string(q.Value) == "null" || len(q.Value) == 0 {
		delete(s.liked, q.Key)
	} else {
		s.liked[q.Key] = q.Value
	}
	b, err := json.MarshalIndent(s.liked, "", " ")
	if err != nil {
		return nil, err
	}
	// Written whole or not at all.
	if err := os.WriteFile(s.prefsFile()+".new", b, 0o644); err != nil {
		return nil, err
	}
	return none{}, os.Rename(s.prefsFile()+".new", s.prefsFile())
}
