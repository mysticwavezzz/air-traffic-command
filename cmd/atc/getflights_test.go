package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFetchFlights(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked++; fmt.Fprint(w, "flights") }))
	defer srv.Close()
	dir := t.TempDir()
	if err := fetchFlights(context.Background(), dir); err != nil {
		t.Fatal("without a list: ", err)
	}
	list := func(path, content string) {
		sum := sha256.Sum256([]byte(content))
		b := fmt.Sprintf(`{"base_url": %q, "files": [{"path": %q, "sha256": %q, "size": 7}]}`, srv.URL+"/", path, hex.EncodeToString(sum[:]))
		if err := os.WriteFile(filepath.Join(dir, "flights.json"), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list("resources/traffic/flights/A.flt", "flights")
	for range 2 {
		if err := fetchFlights(context.Background(), dir); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "traffic", "flights", "A.flt")); string(b) != "flights" || asked != 1 {
		t.Errorf("%q after %d downloads", b, asked)
	}
	list("resources/traffic/flights/B.flt", "another")
	if err := fetchFlights(context.Background(), dir); err == nil {
		t.Error("a wrong file was taken")
	}
	if _, err := os.Stat(filepath.Join(dir, "traffic", "flights", "B.flt")); err == nil {
		t.Error("a wrong file was kept")
	}
	list("resources/../../x", "flights")
	if err := fetchFlights(context.Background(), dir); err == nil {
		t.Error("a place outside of the game was taken")
	}
}
