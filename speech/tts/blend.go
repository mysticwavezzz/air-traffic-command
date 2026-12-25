package tts

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/mmp/vice/atc/callsign"
)

// blended reports whether the voices that are loaded include the blends.
var blended bool

// voiceSize is the length of a voice in the file: 256 numbers for each of 510
// lengths of text. The file may hold more voices at its end than have names.
const voiceSize = 510 * 256 * 4

// slots are where in the file the blends go.
func slots() []int {
	var out []int
	for i, n := range kokoroVoiceNames {
		if n == "af_nicole" || n == "am_santa" || !slices.Contains([]string{"af", "am", "bf", "bm"}, n[:2]) {
			out = append(out, i)
		}
	}
	return out
}

// voiceID returns the place of a voice in the file that is loaded, or -1. A
// blend without its file is spoken by the first of its two voices.
func voiceID(name string) int {
	if i := slices.IndexFunc(callsign.Blends, func(b callsign.Blend) bool { return b.Name == name }); i >= 0 {
		if s := slots(); blended && i < len(s) {
			return s[i]
		}
		name = callsign.Blends[i].A
	}
	return slices.Index(kokoroVoiceNames, name)
}

// blend writes the file of voices with the blends in it, and returns its
// path, or that of the original if it cannot.
func blend(modelDir string) string {
	theirs := filepath.Join(modelDir, "voices.bin")
	src, err := os.ReadFile(theirs)
	if err != nil || len(src)%voiceSize != 0 || len(src) < voiceSize*len(kokoroVoiceNames) {
		return theirs
	}
	h := fnv.New32a()
	fmt.Fprint(h, callsign.Blends, len(src))
	h.Write(src[:4096])
	name := fmt.Sprintf("voices-atc-%08x.bin", h.Sum32())
	dirs := []string{modelDir}
	if d, err := os.UserCacheDir(); err == nil {
		dirs = append(dirs, filepath.Join(d, "air-traffic-command"))
	}
	for _, d := range dirs {
		if fi, err := os.Stat(filepath.Join(d, name)); err == nil && fi.Size() == int64(len(src)) {
			blended = true
			return filepath.Join(d, name)
		}
	}
	mix(src)
	for _, d := range dirs {
		path := filepath.Join(d, name)
		if os.MkdirAll(d, 0o755) != nil || os.WriteFile(path+".part", src, 0o644) != nil {
			continue
		}
		if os.Rename(path+".part", path) == nil {
			blended = true
			return path
		}
	}
	return theirs
}

func mix(b []byte) {
	const size = voiceSize
	at := func(name string) []byte { i := slices.Index(kokoroVoiceNames, name) * size; return b[i : i+size] }
	for i, s := range slots() {
		if i >= len(callsign.Blends) {
			break
		}
		x, y, m, to := at(callsign.Blends[i].A), at(callsign.Blends[i].B), callsign.Blends[i].Mix, b[s*size:(s+1)*size]
		for j := 0; j < size; j += 4 {
			p, q := math.Float32frombits(binary.LittleEndian.Uint32(x[j:])), math.Float32frombits(binary.LittleEndian.Uint32(y[j:]))
			binary.LittleEndian.PutUint32(to[j:], math.Float32bits(p+(q-p)*m))
		}
	}
}
