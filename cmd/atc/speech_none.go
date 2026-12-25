//go:build !speech || !cgo

package main

import (
	"errors"

	"github.com/mmp/vice/atc/game"
	"github.com/mmp/vice/atc/ui"
)

var errNoSpeech = errors.New("this program was built without speech (build with -tags speech)")

const speaks = false

func speech(string) func() (ui.Models, error) {
	return func() (ui.Models, error) { return ui.Models{}, errNoSpeech }
}

func speechtest(string, string) error { return errNoSpeech }

func synthesize(string) error { return errNoSpeech }

func measureNames(*game.Env, string, string, []string) error { return errNoSpeech }
