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

// Model is an archive with a folder of the same name in it, or some files.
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
	// Files are what the model consists of, if it is not an archive. URL is then
	// where they are, and SHA256 empty.
	Files []File
}

// File is a file of a model.
type File struct {
	Path   string
	SHA256 string
	Size   int64
}

// complete marks a folder that has been unpacked wholly.
const complete = ".complete"

// Pocket is the folder of the voices of Pocket TTS.
const Pocket = "pocket-tts-english-2026-10"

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
		Folder:  Pocket,
		Title:   "voices: Kyutai Pocket TTS, English",
		License: "CC-BY-4.0; six of the voices CC0",
		Credit:  "Kyutai; speakers of the VCTK corpus and Alba MacKenna (CC BY 4.0), donated voices and LibriVox readers (CC0)",
		URL:     "https://huggingface.co/kyutai/pocket-tts-without-voice-cloning/resolve/0fc18535ef60b43603130f82832a2b6dbbe6b04b/languages/english_2026-10/",
		Size:    338552072,
		Files: []File{
			{"model.safetensors", "4c56cbd171c63e8a26ea61f5d48b8a0cd8f3c51f4652c0ab9a19bfcced8c931d", 219029196},
			{"tokenizer.json", "f498428e1eafee50492f7be13dc9bfafcfc12e508cd0eb1b01c92ecd5d8c6687", 245020},
			{"embeddings/alba.safetensors", "5850f417028fb2bf6de31e5e395e56ee7a21ac0e52ef31aebd4a6a2847d72e9c", 6244152},
			{"embeddings/anna.safetensors", "626a19a37e3cbf5cac1e6893748c3f0dd2081b26b1ce787ae0deb42cb1ddb7f6", 7620408},
			{"embeddings/azelma.safetensors", "3073cbb90cd659fbfe15aa38449ddd4588c6d6c1a1de64fa36422bbb95f96b4e", 7178040},
			{"embeddings/bill_boerst.safetensors", "a4510681c5ca6ac978b9fee83fc8a0d6569f7627b380caab0c5d23c53e4c0607", 6539064},
			{"embeddings/caro_davy.safetensors", "90309a130521328aa79f33b5ccc6008ba26163f621967455c0ed5c7b9e2854fd", 5064504},
			{"embeddings/charles.safetensors", "007c66f069aa3a564139974e5d4e1e1902ae95d91e76963bee64f4309a75cf8f", 6195000},
			{"embeddings/eponine.safetensors", "ea923ff050147966af1c7ebd0978fd16f099ead813dfcd1fd2f927d709307f50", 6932280},
			{"embeddings/eve.safetensors", "4444e6c2671a068ce385bba95fa6dd079e6432e51979ad1bfccd48d618363412", 6145848},
			{"embeddings/fantine.safetensors", "2c3cde0d2324a9bf4d77dc28f9bfb9fe78e8e1f8c29a412f035fb4855b09fda3", 6440760},
			{"embeddings/george.safetensors", "566330f66e20f95efd4fbea1e399e26dd84cf8e3ab1606e0114604e473dbc9fd", 5900088},
			{"embeddings/jane.safetensors", "f802b7b0ce91578dc5448e1cdf4827695e64a34cc6b2f95989dc335082522887", 7325496},
			{"embeddings/javert.safetensors", "2bfe465c053195e9650cbdee889de3c941971ced3f2c69f71ad3e91cde202948", 6145848},
			{"embeddings/marius.safetensors", "05621a1fa88bfe110063dd6fd206d0262891e374a36a04edc309317e961f14c9", 6244152},
			{"embeddings/mary.safetensors", "fc75f7c7cefa8c0b1957ac564037dfaac053dd067ceeffff27982f87314b5a35", 5949240},
			{"embeddings/michael.safetensors", "9f6538650ed3b664ab847d05244f51f04db22ce7ea00e2b285f51d91d6308ce0", 7128888},
			{"embeddings/paul.safetensors", "940ebd4c051aec0a9f7802f5ba36f3265be68029f5ae01c4b1322d50cfb4e03d", 6833976},
			{"embeddings/peter_yearsley.safetensors", "f0eb3f23bb8e2ce5203a27ee4369ebeba07eda564cecebd84ccbdb4d9507cbca", 3639088},
			{"embeddings/stuart_bell.safetensors", "5f1131db588c711127179a65f9eaaeb23b1ff0f5d460352e066c447858abdeb8", 5064504},
			{"embeddings/vera.safetensors", "fe136ebb9c88b65803e73ab8fc04fcc7faaa5aa790559bdab3d2382826eea44a", 6686520},
		},
	},
	{
		Folder:  "kokoro-multi-lang-v1_0",
		Title:   "voices to fall back on: Kokoro 82M v1.0",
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
	wants := append([]string{complete}, m.Wants...)
	for _, f := range m.Files {
		wants = append(wants, filepath.FromSlash(f.Path))
	}
	for _, f := range wants {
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
	if len(m.Files) > 0 {
		return getFiles(ctx, dir, m, progress)
	}
	part := filepath.Join(dir, m.Folder+".part")
	if err := fetch(ctx, part, m, progress); err != nil {
		return err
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

// fetch downloads what m.URL is to a file, and goes on where it stopped.
func fetch(ctx context.Context, part string, m Model, progress Progress) error {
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
	return nil
}

// getFiles gets a model file by file, into a folder that takes its real name
// when all of them are there.
func getFiles(ctx context.Context, dir string, m Model, progress Progress) error {
	tmp, before := filepath.Join(dir, m.Folder+".part"), int64(0)
	for _, f := range m.Files {
		to := filepath.Join(tmp, filepath.FromSlash(f.Path))
		one := Model{Title: m.Title, URL: m.URL + f.Path, SHA256: f.SHA256, Size: f.Size}
		if _, err := os.Stat(to); err != nil {
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return err
			}
			if err := fetch(ctx, to+".part", one, func(_ Model, n int64) {
				if progress != nil {
					progress(m, before+n)
				}
			}); err != nil {
				return err
			}
			if err := check(to+".part", one); err != nil {
				os.Remove(to + ".part")
				return err
			}
			if err := os.Rename(to+".part", to); err != nil {
				return err
			}
		}
		before += f.Size
	}
	if err := os.WriteFile(filepath.Join(tmp, complete), []byte(m.URL+"\n"), 0o644); err != nil {
		return err
	}
	to := filepath.Join(dir, m.Folder)
	if err := os.RemoveAll(to); err != nil { // an unfinished one
		return err
	}
	return os.Rename(tmp, to)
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
