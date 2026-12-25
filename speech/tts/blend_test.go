package tts

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mmp/vice/atc/callsign"
)

// TestBlend makes a file of voices like the real one, which has one voice
// more than there are names for, and checks that the blends come into it and
// that the English voices stay as they were.
func TestBlend(t *testing.T) {
	n := len(kokoroVoiceNames) + 1
	src := make([]byte, n*voiceSize)
	for v := range n {
		for j := 0; j < voiceSize; j += 4 {
			binary.LittleEndian.PutUint32(src[v*voiceSize+j:], math.Float32bits(float32(v)+float32(j%64)/100))
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "voices.bin"), src, 0o600); err != nil {
		t.Fatal(err)
	}
	path := blend(dir)
	if filepath.Base(path) == "voices.bin" || !blended {
		t.Fatal("not blended: ", path)
	}
	got, err := os.ReadFile(path)
	if err != nil || len(got) != len(src) {
		t.Fatal(err, len(got))
	}
	if len(callsign.Blends) > len(slots()) {
		t.Fatalf("%d blends for %d places", len(callsign.Blends), len(slots()))
	}
	seen := map[int]string{}
	for _, b := range callsign.Blends {
		id := voiceID(b.Name)
		if seen[id] != "" || bytes.Equal(got[id*voiceSize:(id+1)*voiceSize], src[id*voiceSize:(id+1)*voiceSize]) {
			t.Errorf("%s has no place of its own", b.Name)
		}
		seen[id] = b.Name
	}
	for _, v := range []string{"am_adam", "af_bella", "bf_lily", "bm_lewis"} {
		id := voiceID(v)
		if !bytes.Equal(got[id*voiceSize:(id+1)*voiceSize], src[id*voiceSize:(id+1)*voiceSize]) {
			t.Errorf("%s was changed", v)
		}
	}
	if blend(dir) != path {
		t.Error("made again")
	}
}
