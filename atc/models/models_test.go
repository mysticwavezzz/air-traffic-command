package models

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// archive is "folder/a.txt" with 5000 letters x and "folder/junk/b" in a tar.bz2.
const archive = "QlpoOTFBWSZTWfxdjVMAAGjboNnAQAH/AAwAdx2eQACACAggAJVCUkMgADR6gAAklGp6mJhGjQ0YnkeqPlK04YgktIoBd4SLDwMU0XFBFJDAMs41NYNS9gg4wgBBViEGitL4YFZUPcTOkEV4zg1M4PykTOCZ7JlI7l+7jl+6QYVISXMQMkH4u5IpwoSH4uxqmA=="

func TestGet(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(archive)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	Retry = time.Millisecond
	broken, requests := 2, 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if broken > 0 { // the connection is lost half way
			broken--
			half := min(len(data), len(data)/2)
			if r.Header.Get("Range") != "" {
				http.Error(w, "busy", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Length", "100000")
			_, _ = w.Write(data[:half])
			return
		}
		http.ServeContent(w, r, "x", time.Time{}, bytes.NewReader(data))
	}))
	defer s.Close()
	dir := filepath.Join(t.TempDir(), "a folder", "modèles")
	m := Model{Folder: "folder", Title: "test", URL: s.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Wants: []string{"a.txt"}, Skips: []string{"junk"}}
	seen := int64(0)
	if err := Get(t.Context(), dir, m, func(_ Model, n int64) { seen = n }); err != nil {
		t.Fatal(err)
	}
	if !Installed(dir, m) || seen != m.Size || requests != 3 {
		t.Errorf("installed %v, %d of %d bytes, %d requests", Installed(dir, m), seen, m.Size, requests)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "folder", "a.txt")); string(b) != strings.Repeat("x", 5000) {
		t.Errorf("a.txt has %d bytes", len(b))
	}
	if _, err := os.Stat(filepath.Join(dir, "folder", "junk")); err == nil {
		t.Error("what is of no use was unpacked")
	}
	if es, _ := os.ReadDir(dir); len(es) != 1 {
		t.Errorf("something was left behind: %v", es)
	}

	bad := m
	bad.Folder, bad.SHA256 = "bad", strings.Repeat("0", 64)
	if err := Get(t.Context(), dir, bad, nil); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("a file with another hash: %v", err)
	}
	if Installed(dir, bad) {
		t.Error("a damaged model was installed")
	}
	off := m
	off.Folder = "off"
	s.Close()
	if err := Get(t.Context(), dir, off, nil); err == nil || Installed(dir, off) {
		t.Errorf("without a network: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Get(ctx, dir, off, nil); err == nil {
		t.Error("a cancelled download succeeded")
	}
}

func TestGetFiles(t *testing.T) {
	files := map[string]string{"/v1/a.bin": strings.Repeat("a", 3000), "/v1/voices/b.bin": "bb"}
	asked := map[string]int{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path]++
		http.ServeContent(w, r, "x", time.Time{}, strings.NewReader(files[r.URL.Path]))
	}))
	defer s.Close()
	Retry = time.Millisecond
	file := func(p string) File {
		h := sha256.Sum256([]byte(files["/v1/"+p]))
		return File{p, hex.EncodeToString(h[:]), int64(len(files["/v1/"+p]))}
	}
	dir := t.TempDir()
	m := Model{Folder: "m", Title: "test", URL: s.URL + "/v1/", Size: 3002, Files: []File{file("a.bin"), file("voices/b.bin")}}
	good := m.Files[1].SHA256
	m.Files[1].SHA256 = strings.Repeat("0", 64)
	if err := Get(t.Context(), dir, m, nil); err == nil || !strings.Contains(err.Error(), "damaged") || Installed(dir, m) {
		t.Fatalf("a damaged file: %v", err)
	}
	m.Files[1].SHA256 = good
	var seen int64
	if err := Get(t.Context(), dir, m, func(_ Model, n int64) { seen = n }); err != nil {
		t.Fatal(err)
	}
	if !Installed(dir, m) || seen != m.Size || asked["/v1/a.bin"] != 1 {
		t.Errorf("installed %v, %d bytes, the good file was got %d times", Installed(dir, m), seen, asked["/v1/a.bin"])
	}
	if es, _ := os.ReadDir(dir); len(es) != 1 {
		t.Errorf("something was left behind: %v", es)
	}
}

// What the list says a model takes is what its files take.
func TestSizes(t *testing.T) {
	for _, m := range All {
		var n int64
		for _, f := range m.Files {
			n += f.Size
		}
		if len(m.Files) > 0 && n != m.Size {
			t.Errorf("%s: %d bytes, not %d", m.Title, n, m.Size)
		}
	}
}
