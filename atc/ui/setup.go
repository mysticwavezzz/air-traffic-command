package ui

import (
	"context"
	"errors"
	"slices"

	"github.com/mmp/vice/atc/models"
)

// The speech models are not in the package. They are got once, when somebody
// asks for it here; nothing else in the program uses the internet.

// setup is a download that goes on, or how the last one ended.
type setup struct {
	cancel context.CancelFunc
	model  string
	got    int64
	total  int64
	err    string
}

type speechModel struct {
	Title     string `json:"title"`
	License   string `json:"license"`
	Credit    string `json:"credit"`
	URL       string `json:"url"`
	Bytes     int64  `json:"bytes"`
	Optional  bool   `json:"optional,omitempty"`
	Installed bool   `json:"installed"`
}

func (s *Server) speechModels(none) (any, error) {
	v := struct {
		Built   bool          `json:"built"`
		Models  []speechModel `json:"models"`
		Getting bool          `json:"getting"`
		Model   string        `json:"model,omitempty"`
		Got     int64         `json:"got"`
		Total   int64         `json:"total"`
		Error   string        `json:"error,omitempty"`
	}{s.ModelDir != "", []speechModel{}, s.setup.cancel != nil, s.setup.model, s.setup.got, s.setup.total, s.setup.err}
	for _, m := range models.All {
		v.Models = append(v.Models, speechModel{m.Title, m.License, m.Credit, m.URL, m.Size, m.Optional, s.ModelDir != "" && models.Installed(s.ModelDir, m)})
	}
	return v, nil
}

func (s *Server) getSpeech(none) (any, error) {
	if s.ModelDir == "" {
		return nil, errors.New("this copy of the program was built without speech")
	}
	if s.setup.cancel != nil {
		return none{}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.setup = setup{cancel: cancel}
	dir, want := s.ModelDir, slices.DeleteFunc(slices.Clone(models.All), func(m models.Model) bool { return m.Optional || models.Installed(s.ModelDir, m) })
	go func() {
		defer cancel()
		var err error
		for _, m := range want {
			s.mu.Lock()
			s.setup.model, s.setup.got, s.setup.total = m.Title, 0, m.Size
			s.mu.Unlock()
			if err = models.Get(ctx, dir, m, func(_ models.Model, n int64) {
				s.mu.Lock()
				s.setup.got = n
				s.mu.Unlock()
			}); err != nil {
				break
			}
		}
		s.mu.Lock()
		s.setup = setup{}
		if err != nil && ctx.Err() == nil {
			s.setup.err = err.Error()
		}
		load := s.load
		s.mu.Unlock()
		if err == nil && load != nil {
			s.Speech(load)
		}
	}()
	return none{}, nil
}

func (s *Server) stopSpeech(none) (any, error) {
	if s.setup.cancel != nil {
		s.setup.cancel()
	}
	return none{}, nil
}
