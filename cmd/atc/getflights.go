package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mmp/vice/util"
)

// getFlights downloads the records of real flights that the airports of a test
// package need. They come from VICE's own repository and are not in the package,
// for nobody says where VICE has each of them from. A file named flights.json
// in the resources lists them; without it there is nothing to do.
func getFlights() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return fetchFlights(ctx, filepath.Dir(util.GetResourcePath("traffic")))
}

func fetchFlights(ctx context.Context, resources string) error {
	b, err := os.ReadFile(filepath.Join(resources, "flights.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	var l struct {
		Base  string `json:"base_url"`
		Files []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
		} `json:"files"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return err
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	told := false
	for i, f := range l.Files {
		rel := strings.TrimPrefix(f.Path, "resources/")
		if !filepath.IsLocal(rel) {
			return fmt.Errorf("%s: not a file of the game", f.Path)
		}
		to := filepath.Join(resources, filepath.FromSlash(rel))
		if st, err := os.Stat(to); err == nil && st.Size() == f.Size {
			continue
		}
		if !told {
			fmt.Println("Downloading the records of real flights that these airports need, once, from\n  " + l.Base)
			told = true
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.Base+f.Path, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, f.Size+1))
		resp.Body.Close()
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		if resp.StatusCode != http.StatusOK || hex.EncodeToString(sum[:]) != f.SHA256 {
			return fmt.Errorf("%s: what came is not the right file (%s)", f.Path, resp.Status)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to+".part", data, 0o644); err != nil {
			return err
		}
		if err := os.Rename(to+".part", to); err != nil {
			return err
		}
		fmt.Printf("  %d of %d, checked\n", i+1, len(l.Files))
	}
	return nil
}
