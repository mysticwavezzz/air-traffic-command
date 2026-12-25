package ui

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mmp/vice/atc/models"
)

// folder is a tar.bz2 with "folder/a.txt" and "folder/junk/b".
const folder = "QlpoOTFBWSZTWfxdjVMAAGjboNnAQAH/AAwAdx2eQACACAggAJVCUkMgADR6gAAklGp6mJhGjQ0YnkeqPlK04YgktIoBd4SLDwMU0XFBFJDAMs41NYNS9gg4wgBBViEGitL4YFZUPcTOkEV4zg1M4PykTOCZ7JlI7l+7jl+6QYVISXMQMkH4u5IpwoSH4uxqmA=="

// TestGetSpeech gets the speech models from the settings page: over a line
// that fails, stopped halfway, and then to the end, after which they are used
// without a restart.
func TestGetSpeech(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(folder)
	if err != nil {
		t.Fatal(err)
	}
	const fails, hangs, works = 0, 1, 2
	var line atomic.Int32
	asked := make(chan struct{}, 100)
	site := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		switch line.Load() {
		case fails:
			http.Error(rw, "busy", http.StatusServiceUnavailable)
		case hangs:
			<-r.Context().Done()
		case works:
			http.ServeContent(rw, r, "x", time.Time{}, bytes.NewReader(data))
		}
	}))
	defer site.Close()
	sum := sha256.Sum256(data)
	all, wait := models.All, models.Retry
	defer func() { models.All, models.Retry = all, wait }()
	models.Retry = time.Millisecond
	models.All = []models.Model{{Folder: "folder", Title: "the test voices", License: "MIT", URL: site.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Wants: []string{"a.txt"}},
		{Folder: "other", Title: "not needed", URL: site.URL, Optional: true}}

	w := open(t)
	if code, _ := w.try("get_speech", "{}"); code == 200 {
		t.Error("a program without speech went to get the models")
	}
	w.s.ModelDir = t.TempDir()
	loaded := make(chan struct{}, 1)
	w.s.mu.Lock()
	w.s.load = func() (Models, error) { loaded <- struct{}{}; return Models{}, nil }
	w.s.mu.Unlock()
	ended := func() map[string]any {
		t.Helper()
		for range 500 {
			if v := w.do("speech", "{}"); v["getting"] == false {
				return v
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("it never ended")
		return nil
	}
	installed := func(v map[string]any, i int) bool { return v["models"].([]any)[i].(map[string]any)["installed"].(bool) }

	w.do("get_speech", "{}")
	if v := ended(); installed(v, 0) || v["error"] == nil || !strings.Contains(v["error"].(string), "try again") {
		t.Errorf("over a line that fails: %v", v)
	}
	line.Store(hangs)
	for len(asked) > 0 {
		<-asked
	}
	w.do("get_speech", "{}")
	<-asked
	if v := w.do("speech", "{}"); v["getting"] != true || v["model"] != "the test voices" {
		t.Errorf("while it goes on: %v", v)
	}
	w.do("stop_speech", "{}")
	if v := ended(); installed(v, 0) || v["error"] != nil {
		t.Errorf("stopped: %v", v)
	}
	if len(loaded) != 0 {
		t.Error("models that are not there were loaded")
	}
	line.Store(works)
	w.do("get_speech", "{}")
	if v := ended(); !installed(v, 0) || installed(v, 1) || v["error"] != nil {
		t.Errorf("in the end: %v", v)
	}
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Error("the models are there and are not used")
	}
}
