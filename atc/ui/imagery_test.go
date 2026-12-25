package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/mmp/vice/resources/atc/imagery"
)

// The photographs of the Tower Cab come from the program itself, all that
// the index names are there, and nobody without the token sees them.
func TestImagery(t *testing.T) {
	w := open(t)
	get := func(path string) (*http.Response, []byte) {
		r, err := w.c.Get(w.url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r, b
	}
	for _, at := range []string{"kric", "korf"} {
		r, b := get("/imagery/" + at + "/index.json")
		var index struct {
			Size   int
			Levels []struct {
				Ft    float64
				Tiles [][2]int
			}
			Credit string
		}
		if err := json.Unmarshal(b, &index); r.StatusCode != 200 || err != nil || index.Size != 512 || len(index.Levels) != 5 || index.Credit == "" {
			t.Fatalf("%s: %s %v %s", at, r.Status, err, b)
		}
		for l, v := range index.Levels {
			for _, i := range v.Tiles {
				if _, err := imagery.FS.Open(fmt.Sprintf("%s/%d/%d_%d.webp", at, l, i[0], i[1])); err != nil {
					t.Error(err)
				}
			}
		}
		if r, b := get("/imagery/" + at + "/0/0_0.webp"); r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/webp" || string(b[8:12]) != "WEBP" {
			t.Errorf("%s: %s %s", at, r.Status, r.Header.Get("Content-Type"))
		}
	}
	for _, path := range []string{"/imagery/kric/", "/imagery/kric/0/", "/imagery/kric/0/999_999.webp", "/imagery/embed.go"} {
		if r, _ := get(path); r.StatusCode != 404 {
			t.Errorf("%s: %s", path, r.Status)
		}
	}
	if r, err := http.Get(w.url + "/imagery/kric/index.json"); err != nil || r.StatusCode == 200 {
		t.Error("the photograph is shown without the token", err)
	}
}
