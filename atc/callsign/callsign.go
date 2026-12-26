// Package callsign keeps apart the four things that are easily taken for one:
//
//   - the identity of a flight, RPA3879, which never changes and is what every
//     other package uses;
//   - its telephony, "Brickyard", which is what people say and read;
//   - its pronunciation: how a synthetic voice has to be given the name for it
//     to come out right, and which voices can say it at all;
//   - its aliases: what a speech recognizer writes when it hears the name.
//
// The last two are measured, not guessed: "atc measure-names" has every voice
// say each name and the recognizer write down what it hears, and writes
// names.json from that. Only identities and telephony are ever shown.
package callsign

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
)

// Name is what was measured about an airline's telephony.
type Name struct {
	ICAO      string `json:"icao"`
	Telephony string `json:"telephony"`
	// Say is how it is written for the voices, if not as it is.
	Say string `json:"say,omitempty"`
	// Voices are those that a listener understood, the best first. If it is
	// empty, none was.
	Voices []string `json:"voices"`
	// Tried is how many voices were measured.
	Tried int `json:"tried"`
	// Aliases are what the recognizer wrote instead, where that can only be
	// this airline.
	Aliases []string `json:"aliases,omitempty"`
}

// Lexicon says how to pronounce names that the synthesizer's dictionary does
// not have: airlines, places and procedures. One word to a line, followed by
// its sounds in the notation of that dictionary.
//
//go:embed lexicon.txt
var Lexicon string

//go:embed names.json
var data []byte

var names = func() map[string]*Name {
	var ns []*Name
	if err := json.Unmarshal(data, &ns); err != nil {
		panic(err)
	}
	m := map[string]*Name{}
	for _, n := range ns {
		m[strings.ToLower(n.Telephony)] = n
	}
	return m
}()

var codes = func() map[string]*Name {
	m := map[string]*Name{}
	for _, n := range names {
		m[n.ICAO] = n
	}
	return m
}()

// All returns every airline that was measured, by code.
func All() []Name {
	ns := make([]Name, 0, len(names))
	for _, n := range names {
		ns = append(ns, *n)
	}
	slices.SortFunc(ns, func(a, b Name) int { return strings.Compare(a.ICAO, b.ICAO) })
	return ns
}

// Lookup returns what was measured about a telephony name, or nil.
func Lookup(telephony string) *Name { return names[strings.ToLower(telephony)] }

// Aliases returns what a recognizer may write for a telephony name.
func Aliases(telephony string) []string {
	if n := Lookup(telephony); n != nil {
		return n.Aliases
	}
	return nil
}

// ByICAO returns what was measured about an airline, or nil.
func ByICAO(code string) *Name { return codes[code] }

// written is how airlines' names are written, where capitals at the beginning
// of the words are not enough. This is the only place that says so.
var written = map[string]string{"jetblue": "JetBlue", "flexjet": "FlexJet", "execjet": "ExecJet", "fedex": "FedEx", "skywest": "SkyWest", "ups": "UPS", "netjets": "NetJets"}

// Display is how an airline's telephony is written, for captions, strips and
// transcripts alike.
func Display(code, telephony string) string {
	t := strings.ToLower(strings.TrimSpace(telephony))
	if w := written[t]; w != "" {
		return w
	}
	ws := strings.Fields(t)
	for i, w := range ws {
		if strings.EqualFold(w, code) {
			ws[i] = strings.ToUpper(w) // it says its letters
			continue
		}
		ws[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(ws, " ")
}

// Prefix is the operator's code of a callsign, RPA of RPA3879.
func Prefix(callsign string) string {
	return callsign[:len(callsign)-len(strings.TrimLeft(callsign, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"))]
}
