//go:build speech && cgo

package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/mmp/vice/log"

	"github.com/mmp/vice/atc/callsign"
	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/ui"
	"github.com/mmp/vice/atc/voice"
	"github.com/mmp/vice/atc/voice/native"
)

// speaks tells whether this program can use the speech models.
const speaks = true

// speech loads VICE's recognizer and voices for the displays.
func speech(logs string) func() (ui.Models, error) {
	return func() (ui.Models, error) {
		m := ui.Models{Rate: native.OutputRate}
		rec, err := native.Recognizer()
		if err != nil {
			return m, missing(err)
		}
		m.Recognizer = rec
		syn, err := native.Synthesizer(log.New(false, "warn", logs), native.OutputRate, false)
		if err != nil {
			return m, missing(err)
		}
		m.Synthesizer = syn
		return m, nil
	}
}

func missing(err error) error {
	return fmt.Errorf("%w. They can be downloaded in the settings", err)
}

// speechtest has a synthetic voice say something and the recognizer listen,
// to show that both work on this computer.
func speechtest(logs, phrase string) error {
	if phrase == "" {
		phrase = "United nine thirty one, runway two, taxi via alpha, uniform four."
	}
	rec, err := native.Recognizer()
	if err != nil {
		return missing(err)
	}
	say, err := native.Synthesizer(log.New(false, "warn", logs), voice.Rate, true)
	if err != nil {
		return missing(err)
	}
	began := time.Now()
	audio, err := say.Speak(phrase, "am_michael", 1)
	if err != nil {
		return err
	}
	spoke := time.Since(began)
	began = time.Now()
	text, err := rec.Recognize(audio)
	if err != nil {
		return err
	}
	fmt.Printf("said:  %s\nheard: %s\nsynthesized in %v, recognized in %v\n", phrase, text, spoke.Round(time.Millisecond), time.Since(began).Round(time.Millisecond))
	if strings.TrimSpace(text) == "" {
		return errors.New("nothing was recognized")
	}
	return nil
}

// synthesize makes a controller's voice for tests of the microphone. Each
// line names a file and, after a tab, what to say into it: 16 bit samples at
// the microphone's rate.
func synthesize(logs string) error {
	say, err := native.Synthesizer(log.New(false, "warn", logs), voice.Rate, true)
	if err != nil {
		return missing(err)
	}
	fmt.Println("ready")
	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		file, words, ok := strings.Cut(lines.Text(), "\t")
		if !ok {
			continue
		}
		audio, err := say.Speak(voice.Speakable(words), "am_michael", 1)
		if err != nil {
			return err
		}
		b := make([]byte, 2*len(audio))
		for i, v := range audio {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
		}
		if err := os.WriteFile(file, b, 0o600); err != nil {
			return err
		}
		fmt.Println(file)
	}
	return lines.Err()
}

// measureNames writes the table of how airlines' names are pronounced, by
// having every voice say them and the recognizer listen. With codes it
// measures only those and keeps the rest of the table.
func measureNames(env *game.Env, logs, file string, codes []string) error {
	rec, err := native.Recognizer()
	if err != nil {
		return missing(err)
	}
	say, err := native.Synthesizer(log.New(false, "warn", logs), voice.Rate, true)
	if err != nil {
		return missing(err)
	}
	all, err := env.Airlines()
	if err != nil {
		return err
	}
	var ns, keep []callsign.Name
	if len(codes) > 0 {
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &keep); err != nil {
			return err
		}
	}
	var others []string
	for _, n := range all {
		others = append(others, n.Telephony)
		if len(codes) == 0 || slices.Contains(codes, n.ICAO) {
			keep = slices.DeleteFunc(keep, func(k callsign.Name) bool { return k.ICAO == n.ICAO })
			ns = append(ns, n)
		}
	}
	if ns, err = native.Measure(rec, say, voice.Voices, ns, others, os.Stdout); err != nil {
		return err
	}
	ns = append(ns, keep...)
	slices.SortFunc(ns, func(a, b callsign.Name) int { return strings.Compare(a.ICAO, b.ICAO) })
	b, err := json.MarshalIndent(ns, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(b, '\n'), 0o644)
}
