package tts

import (
	"os"
	"path/filepath"

	"github.com/mmp/vice/atc/callsign"
)

// lexicons gives the dictionaries for a model, ours first: of two entries for
// a word the synthesizer takes the one it reads first.
func lexicons(modelDir string) string {
	theirs := modelDir + "/lexicon-us-en.txt"
	dirs := []string{modelDir}
	if d, err := os.UserCacheDir(); err == nil {
		dirs = append(dirs, filepath.Join(d, "air-traffic-command")) // if the program's own folder is read-only
	}
	for _, dir := range dirs {
		path := filepath.Join(dir, "lexicon-atc.txt")
		if b, err := os.ReadFile(path); err == nil && string(b) == callsign.Lexicon {
			return path + "," + theirs
		}
		if os.MkdirAll(dir, 0o755) == nil && os.WriteFile(path, []byte(callsign.Lexicon), 0o644) == nil {
			return path + "," + theirs
		}
	}
	return theirs
}
