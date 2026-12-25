// Package models gets the speech models, which are not part of the program.
// It is the only package that uses the internet, and does so only when the
// player asks for it. Every file is one that its project publishes under a
// license that allows this use, and is checked against the hash given here.
package models

import (
	"archive/tar"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Model is an archive with a folder of the same name in it.
type Model struct {
	Folder  string
	Title   string
	License string
	Credit  string
	URL     string
	SHA256  string
	Size    int64
	Wants   []string // the files that have to be there
	Skips   []string // folders of the archive that are of no use here
	// Optional models are only got if they are asked for.
	Optional bool
}

// complete marks a folder that has been unpacked wholly.
const complete = ".complete"

// All lists the models.
var All = []Model{
	{
		Folder:  "sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8",
		Title:   "speech recognition: NVIDIA Parakeet TDT 0.6B v2",
		License: "CC-BY-4.0",
		Credit:  "NVIDIA; converted to ONNX and to 8 bits by the sherpa-onnx project",
		URL:     "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8.tar.bz2",
		SHA256:  "624433efdbb37737d72289eb1fe3e192c0adbb7b4a66dab2df99025bd96f887a",
		Size:    482424266,
		Wants:   []string{"encoder.int8.onnx", "encoder.int8.weights", "decoder.int8.onnx", "joiner.int8.onnx", "tokens.txt"},
		Skips:   []string{"test_wavs"},
	},
	{
		Folder:  "kokoro-multi-lang-v1_0",
		Title:   "voices: Kokoro 82M v1.0",
		License: "Apache-2.0",
		Credit:  "hexgrad; converted to ONNX by the sherpa-onnx project",
		URL:     "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/kokoro-multi-lang-v1_0.tar.bz2",
		SHA256:  "60703707bc05ccd48d60e1eb723f38b07d6e474795a0b6a588d7220400e0f7a4",
		Size:    349886476,
		Wants:   []string{"model.onnx", "voices.bin", "tokens.txt", "lexicon-us-en.txt", "espeak-ng-data"},
	},
	{
		Folder:   "sherpa-onnx-whisper-base.en",
		Title:    "speech recognition to fall back on: OpenAI Whisper base.en",
		License:  "MIT",
		Credit:   "OpenAI; converted to ONNX by the sherpa-onnx project",
		URL:      "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/sherpa-onnx-whisper-base.en.tar.bz2",
		SHA256:   "475bc7052ce299c007f6d5d5407ba8601f819a2867f6eecee510ed17df581542",
		Size:     208576005,
		Wants:    []string{"base.en-encoder.int8.onnx", "base.en-decoder.int8.onnx", "base.en-tokens.txt"},
		Skips:    []string{"test_wavs", "base.en-encoder.onnx", "base.en-decoder.onnx"},
		Optional: true,
	},
}

// Installed reports whether a model is there and whole.
func Installed(dir string, m Model) bool {
	for _, f := range append([]string{complete}, m.Wants...) {
		if _, err := os.Stat(filepath.Join(dir, m.Folder, f)); err != nil {
			return false
		}
	}
	return true
}

// Missing lists the models that have to be got, and how much that is.
func Missing(dir string) (ms []Model, bytes int64) {
	for _, m := range All {
		if !m.Optional && !Installed(dir, m) {
			ms, bytes = append(ms, m), bytes+m.Size
		}
	}
	return ms, bytes
}

// Progress is called now and then with how much of a model has been got.
type Progress func(m Model, got int64)

// Get downloads and unpacks a model. A download that was interrupted goes on
// where it stopped. A model that is there already is left alone.
func Get(ctx context.Context, dir string, m Model, progress Progress) error {
	if Installed(dir, m) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	part := filepath.Join(dir, m.Folder+".part")
	var err error
	for try := range 4 {
		if try > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(Retry << (try - 1)):
			}
		}
		if err = download(ctx, part, m, progress); err == nil || ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("%s was not downloaded: %w. What has arrived is kept; try again to go on from there", m.Title, err)
	}
	if err := check(part, m); err != nil {
		os.Remove(part)
		return err
	}
	tmp := filepath.Join(dir, m.Folder+".new")
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := unpack(part, tmp, m); err != nil {
		return fmt.Errorf("%s was not unpacked: %w", m.Title, err)
	}
	for _, f := range m.Wants {
		if _, err := os.Stat(filepath.Join(tmp, f)); err != nil {
			return fmt.Errorf("%s: %s is not in the archive", m.Title, f)
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, complete), []byte(m.SHA256+"\n"), 0o644); err != nil {
		return err
	}
	to := filepath.Join(dir, m.Folder)
	if err := os.RemoveAll(to); err != nil { // an unfinished one
		return err
	}
	if err := os.Rename(tmp, to); err != nil {
		return err
	}
	return os.Remove(part)
}

// Retry is how long Get waits before its second try. It doubles after that.
var Retry = 2 * time.Second

func download(ctx context.Context, part string, m Model, progress Progress) error {
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	at, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if at > m.Size {
		at = 0
	}
	if at == m.Size {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL, nil)
	if err != nil {
		return err
	}
	if at > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", at))
	}
	r, err := client.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	switch r.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK:
		at = 0 // the server starts from the beginning
	default:
		return fmt.Errorf("the server says %s", r.Status)
	}
	if err := f.Truncate(at); err != nil {
		return err
	}
	if _, err := f.Seek(at, io.SeekStart); err != nil {
		return err
	}
	b := make([]byte, 1<<18)
	last := time.Time{}
	for {
		n, err := r.Body.Read(b)
		if at += int64(n); at > m.Size {
			return errors.New("the file is longer than it should be")
		}
		if _, werr := f.Write(b[:n]); werr != nil {
			return werr
		}
		if progress != nil && (time.Since(last) > 200*time.Millisecond || err != nil) {
			last = time.Now()
			progress(m, at)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if at < m.Size {
		return io.ErrUnexpectedEOF
	}
	return f.Close()
}

// client gives up on a server that does not answer, not on a slow download.
var client = &http.Client{Transport: func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	return t
}()}

func check(path string, m Model) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != m.SHA256 {
		return fmt.Errorf("%s arrived damaged (sha256 %s) and was deleted; try again", m.Title, got)
	}
	return nil
}

// unpack writes the archive's folder to a new one. Nothing is written outside
// of it.
func unpack(archive, to string, m Model) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer root.Close()
	r := tar.NewReader(bzip2.NewReader(f))
	for {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		_, name, _ := strings.Cut(strings.TrimPrefix(h.Name, "./"), "/")
		name = strings.TrimSuffix(name, "/")
		first, _, _ := strings.Cut(name, "/")
		if name == "" || skipped(m, first) {
			continue
		}
		if !fs.ValidPath(name) {
			return fmt.Errorf("a file is called %q", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(name, 0o755)
		case tar.TypeReg:
			if i := strings.LastIndex(name, "/"); i > 0 {
				if err := root.MkdirAll(name[:i], 0o755); err != nil {
					return err
				}
			}
			var o *os.File
			if o, err = root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
				_, err = io.Copy(o, r)
				err = errors.Join(err, o.Close())
			}
		}
		if err != nil {
			return err
		}
	}
}

func skipped(m Model, name string) bool {
	for _, s := range m.Skips {
		if s == name {
			return true
		}
	}
	return false
}
