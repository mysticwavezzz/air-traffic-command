package viceair

import (
	"bufio"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/engine"
	"github.com/mmp/vice/atc/voice"
)

// TestEveryWordHasAPronunciation listens to what is said in shifts with both
// runway directions and at a center sector, and checks that no word is left
// to the synthesizer to guess at: each is in its dictionary or in ours.
func TestEveryWordHasAPronunciation(t *testing.T) {
	const dictionary = "../../resources/models/kokoro-multi-lang-v1_0/lexicon-us-en.txt"
	f, err := os.Open(dictionary)
	if err != nil {
		t.Skip("the voices are not installed")
	}
	defer f.Close()
	known := map[string]bool{}
	for sc := bufio.NewScanner(f); sc.Scan(); {
		w, _, _ := strings.Cut(sc.Text(), " ")
		known[w] = true
	}
	for line := range strings.Lines(callsign.Lexicon) {
		w, _, _ := strings.Cut(line, " ")
		known[w] = true
	}
	missing := map[string]string{}
	hear := func(who, text string) {
		for _, w := range strings.FieldsFunc(strings.ToLower(voice.Pronounced(who, voice.Speakable(text))), func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }) {
			if w = strings.Trim(w, "'"); len(w) > 1 && !known[w] {
				missing[w] = text
			}
		}
	}
	for _, n := range callsign.All() {
		hear("", n.Telephony+" one two three")
	}
	for i, flow := range []string{"north", "south"} {
		s := shift(t, Richmond(days[flow], uint64(4+i)), 14, engine.Config{Seed: 7})
		for range 5400 {
			s.Step()
			for _, x := range s.Radio[max(0, len(s.Radio)-6):] {
				hear(x.From, x.Text)
			}
		}
	}
	var out []string
	for w, text := range missing {
		out = append(out, w+" in "+text)
	}
	slices.Sort(out)
	for _, o := range out {
		t.Errorf("nobody has said how to pronounce %s", o)
	}
}
