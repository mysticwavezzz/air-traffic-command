// Package event is the append-only record that every other atc package
// writes to. Replays, debriefs, news and the operational log are all derived
// from it, so nothing they report can disagree with what happened.
package event

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Source says who or what caused an event.
type Source string

const (
	SourceSim    Source = "sim"
	SourcePlayer Source = "player"
	SourceAI     Source = "ai"
	SourceWorld  Source = "world"
	SourceSystem Source = "system"
)

// Event is one immutable observation. Seq orders events; Time is simulation
// time, never the wall clock.
type Event struct {
	Seq    uint64            `json:"seq"`
	Time   time.Time         `json:"time"`
	Type   string            `json:"type"`
	Source Source            `json:"source"`
	Actor  string            `json:"actor,omitempty"`
	Entity string            `json:"entity,omitempty"`
	Data   map[string]string `json:"data,omitempty"`
	Causes []uint64          `json:"causes,omitempty"`
}

func (e Event) String() string {
	b, _ := json.Marshal(e.Data)
	return fmt.Sprintf("#%d %s %s %s %s %s", e.Seq, e.Time.UTC().Format("15:04:05Z"), e.Type, e.Actor, e.Entity, b)
}

// Log is an ordered, hash-chained list of events. It is not safe for
// concurrent use; the engine owns it.
type Log struct {
	events []Event
	next   uint64
	chain  [32]byte
	sinks  []func(Event)
}

func NewLog() *Log { return &Log{next: 1} }

// Resume continues a log whose earlier events are stored elsewhere.
func Resume(next uint64, digest string) (*Log, error) {
	l := &Log{next: next}
	b, err := hex.DecodeString(digest)
	if err != nil || len(b) != len(l.chain) {
		return nil, fmt.Errorf("event log digest %q is malformed", digest)
	}
	copy(l.chain[:], b)
	return l, nil
}

// OnAppend registers a function called with each event as it is added.
func (l *Log) OnAppend(f func(Event)) { l.sinks = append(l.sinks, f) }

// Append assigns the event its sequence number and adds it.
func (l *Log) Append(e Event) Event {
	e.Seq, l.next = l.next, l.next+1
	e.Time = e.Time.UTC()
	l.chain = link(l.chain, e)
	l.events = append(l.events, e)
	for _, f := range l.sinks {
		f(e)
	}
	return e
}

func link(prev [32]byte, e Event) [32]byte {
	b, err := json.Marshal(e) // map keys are sorted, so this is canonical
	if err != nil {
		panic(err) // strings, numbers and times always encode
	}
	return sha256.Sum256(append(prev[:], b...))
}

// Digest identifies the whole history: two runs with equal digests had
// identical events in identical order.
func (l *Log) Digest() string { return hex.EncodeToString(l.chain[:]) }

func (l *Log) Next() uint64 { return l.next }
func (l *Log) Len() int     { return len(l.events) }

// All returns the events held in memory. The caller must not change them.
func (l *Log) All() []Event { return l.events }

// Since returns the events after seq.
func (l *Log) Since(seq uint64) []Event {
	i, _ := slices.BinarySearchFunc(l.events, seq+1, func(e Event, s uint64) int {
		switch {
		case e.Seq < s:
			return -1
		case e.Seq > s:
			return 1
		}
		return 0
	})
	return l.events[i:]
}

// Get returns the event numbered seq.
func (l *Log) Get(seq uint64) (Event, bool) {
	if es := l.Since(seq - 1); seq > 0 && len(es) > 0 && es[0].Seq == seq {
		return es[0], true
	}
	return Event{}, false
}

// Verify recomputes the chain over events that begin a log and returns its
// digest, or an error naming the first gap in the sequence.
func Verify(events []Event) (string, error) {
	var c [32]byte
	for i, e := range events {
		if e.Seq != uint64(i+1) {
			return "", fmt.Errorf("event %d has sequence number %d", i+1, e.Seq)
		}
		c = link(c, e)
	}
	return hex.EncodeToString(c[:]), nil
}
