// Package coord records who works each position and who is responsible for
// each aircraft. There is always exactly one owner: a handoff moves an
// aircraft only when it has been accepted and the pilot told to change
// frequency.
package coord

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

var (
	ErrNoPosition = errors.New("no such position")
	ErrNoFlight   = errors.New("no such flight")
	ErrNotOwner   = errors.New("the position is not responsible for the aircraft")
	ErrPending    = errors.New("a handoff is already in progress")
	ErrNoHandoff  = errors.New("no such handoff")
	ErrState      = errors.New("not possible now")
	ErrInvalid    = errors.New("invalid change")
)

// Position is a control position. If Into is set, it is combined into that
// one, whose controller works it.
type Position struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Staff string `json:"staff,omitempty"` // who is signed on; empty if combined
	Into  string `json:"into,omitempty"`
}

type HandoffState string

const (
	Offered  HandoffState = "offered"
	Accepted HandoffState = "accepted"
	Complete HandoffState = "complete"
	Rejected HandoffState = "rejected"
	Recalled HandoffState = "recalled"
	Expired  HandoffState = "expired"
)

type Handoff struct {
	ID       int          `json:"id"`
	Callsign string       `json:"callsign"`
	From     string       `json:"from"`
	To       string       `json:"to"`
	State    HandoffState `json:"state"`
	At       time.Time    `json:"at"`
	Reason   string       `json:"reason,omitempty"`
}

func (h *Handoff) open() bool { return h.State == Offered || h.State == Accepted }

// Notice is something that changed.
type Notice struct {
	Type   string
	Entity string
	Data   map[string]string
}

// Board is the state of a facility's positions. The zero value is not ready;
// use New.
type Board struct {
	Positions map[string]*Position `json:"positions"`
	Owners    map[string]string    `json:"owners"` // callsign -> position
	Handoffs  []*Handoff           `json:"handoffs"`
	Calls     []*Call              `json:"calls"`
	Reliefs   []*Relief            `json:"reliefs"`
	NextID    int                  `json:"next_id"`

	Notify func(Notice) `json:"-"`
}

func New(positions []Position, notify func(Notice)) *Board {
	b := &Board{Positions: map[string]*Position{}, Owners: map[string]string{}, NextID: 1, Notify: notify}
	if notify == nil {
		b.Notify = func(Notice) {}
	}
	for _, p := range positions {
		b.Positions[p.ID] = &p
	}
	return b
}

func (b *Board) notify(typ, entity string, kv ...string) {
	d := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		d[kv[i]] = kv[i+1]
	}
	b.Notify(Notice{typ, entity, d})
}

func (b *Board) id() int { b.NextID++; return b.NextID - 1 }

// Working returns the position that works p: p itself, or the one it is
// combined into.
func (b *Board) Working(p string) string {
	for range len(b.Positions) {
		q := b.Positions[p]
		if q == nil || q.Into == "" {
			return p
		}
		p = q.Into
	}
	return p
}

// Staff returns who works a position.
func (b *Board) Staff(p string) string {
	if q := b.Positions[b.Working(p)]; q != nil {
		return q.Staff
	}
	return ""
}

// Works lists the positions somebody works, sorted.
func (b *Board) Works(staff string) []string {
	var ps []string
	for id := range b.Positions {
		if staff != "" && b.Staff(id) == staff {
			ps = append(ps, id)
		}
	}
	slices.Sort(ps)
	return ps
}

// Assume makes a position responsible for an aircraft that has no owner.
func (b *Board) Assume(callsign, position string) error {
	if b.Positions[position] == nil {
		return fmt.Errorf("%w: %s", ErrNoPosition, position)
	}
	if o := b.Owners[callsign]; o != "" {
		return fmt.Errorf("%w: %s has %s", ErrState, o, callsign)
	}
	b.Owners[callsign] = position
	b.notify("ownership.assumed", callsign, "position", position)
	return nil
}

// Drop forgets an aircraft that has left.
func (b *Board) Drop(callsign string) {
	if h := b.Pending(callsign); h != nil {
		h.State, h.Reason = Expired, "the flight ended"
	}
	delete(b.Owners, callsign)
}

// MayIssue returns why somebody may not instruct an aircraft, or nil.
func (b *Board) MayIssue(staff, callsign string) error {
	o := b.Owners[callsign]
	if o == "" {
		return fmt.Errorf("%w: %s", ErrNoFlight, callsign)
	}
	if staff == "" || b.Staff(o) != staff {
		return fmt.Errorf("%w: %s is with %s", ErrNotOwner, callsign, b.Working(o))
	}
	return nil
}

// Pending returns the handoff in progress for an aircraft, or nil.
func (b *Board) Pending(callsign string) *Handoff {
	for _, h := range b.Handoffs {
		if h.Callsign == callsign && h.open() {
			return h
		}
	}
	return nil
}

// Offer starts a handoff.
func (b *Board) Offer(staff, callsign, to string, now time.Time) (*Handoff, error) {
	if err := b.MayIssue(staff, callsign); err != nil {
		return nil, err
	}
	from := b.Owners[callsign]
	if b.Positions[to] == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoPosition, to)
	}
	if to == from {
		return nil, fmt.Errorf("%w: %s already has %s", ErrState, to, callsign)
	}
	if b.Pending(callsign) != nil {
		return nil, ErrPending
	}
	h := &Handoff{ID: b.id(), Callsign: callsign, From: from, To: to, State: Offered, At: now}
	b.Handoffs = append(b.Handoffs, h)
	b.notify("handoff.offered", callsign, "from", from, "to", to)
	if b.Staff(to) == staff {
		// Nobody has to ask themselves.
		h.State = Accepted
		b.notify("handoff.accepted", callsign, "from", from, "to", to, "combined", "true")
	}
	return h, nil
}

func (b *Board) offered(callsign string, st HandoffState) (*Handoff, error) {
	h := b.Pending(callsign)
	if h == nil {
		return nil, fmt.Errorf("%w for %s", ErrNoHandoff, callsign)
	}
	if h.State != st {
		return nil, fmt.Errorf("%w: the handoff is %s", ErrState, h.State)
	}
	return h, nil
}

// Accept takes a handoff that was offered. The aircraft stays with the
// offering position until communications are transferred.
func (b *Board) Accept(staff, callsign string) error {
	h, err := b.offered(callsign, Offered)
	if err != nil {
		return err
	}
	if staff == "" || b.Staff(h.To) != staff {
		return fmt.Errorf("%w: the handoff is to %s", ErrNotOwner, h.To)
	}
	h.State = Accepted
	b.notify("handoff.accepted", callsign, "from", h.From, "to", h.To)
	return nil
}

// Reject declines a handoff that was offered.
func (b *Board) Reject(staff, callsign, reason string) error {
	h, err := b.offered(callsign, Offered)
	if err != nil {
		return err
	}
	if staff == "" || b.Staff(h.To) != staff {
		return fmt.Errorf("%w: the handoff is to %s", ErrNotOwner, h.To)
	}
	h.State, h.Reason = Rejected, reason
	b.notify("handoff.rejected", callsign, "from", h.From, "to", h.To, "reason", reason)
	return nil
}

// Recall withdraws a handoff before communications are transferred.
func (b *Board) Recall(staff, callsign string) error {
	h := b.Pending(callsign)
	if h == nil {
		return fmt.Errorf("%w for %s", ErrNoHandoff, callsign)
	}
	if staff == "" || b.Staff(h.From) != staff {
		return ErrNotOwner
	}
	h.State = Recalled
	b.notify("handoff.recalled", callsign, "from", h.From, "to", h.To)
	return nil
}

// Transfer completes an accepted handoff once the pilot has been told to
// change frequency. Only now does the aircraft change owners.
func (b *Board) Transfer(staff, callsign string) error {
	h, err := b.offered(callsign, Accepted)
	if err != nil {
		return err
	}
	if staff == "" || b.Staff(h.From) != staff {
		return ErrNotOwner
	}
	h.State = Complete
	b.Owners[callsign] = h.To
	b.notify("ownership.transferred", callsign, "from", h.From, "to", h.To)
	return nil
}

// Pass moves an aircraft between two positions that the same person works.
func (b *Board) Pass(callsign, to string) error {
	from := b.Owners[callsign]
	if from == "" || b.Positions[to] == nil || b.Staff(from) != b.Staff(to) {
		return fmt.Errorf("%w: %s cannot pass %s to %s", ErrState, from, callsign, to)
	}
	b.Owners[callsign] = to
	b.notify("ownership.transferred", callsign, "from", from, "to", to, "combined", "true")
	return nil
}

// ExpireAfter returns handoffs nobody answered to whoever offered them.
func (b *Board) ExpireAfter(d time.Duration, now time.Time) {
	for _, h := range b.Handoffs {
		if h.State == Offered && now.Sub(h.At) > d {
			h.State, h.Reason = Expired, "no answer"
			b.notify("handoff.expired", h.Callsign, "from", h.From, "to", h.To)
		}
	}
	// Keep what is open and a short history.
	if n := len(b.Handoffs); n > 200 {
		b.Handoffs = slices.DeleteFunc(b.Handoffs[:n-100:n-100], func(h *Handoff) bool { return !h.open() })
	}
}

// Change is one step of a reconfiguration: open Position for Staff, or, if
// Into is set, combine it into that position.
type Change struct {
	Position string `json:"position"`
	Staff    string `json:"staff,omitempty"`
	Into     string `json:"into,omitempty"`
}

// Reconfigure opens, combines and splits positions. Either every change takes
// effect or, if the result would leave a position without a controller, none
// does.
func (b *Board) Reconfigure(changes []Change) error {
	next := map[string]*Position{}
	for id, p := range b.Positions {
		q := *p
		next[id] = &q
	}
	for _, c := range changes {
		p := next[c.Position]
		if p == nil {
			return fmt.Errorf("%w: %s", ErrNoPosition, c.Position)
		}
		if (c.Staff == "") == (c.Into == "") {
			return fmt.Errorf("%w: %s needs a controller or a position to combine into", ErrInvalid, c.Position)
		}
		if c.Into != "" && next[c.Into] == nil {
			return fmt.Errorf("%w: %s", ErrNoPosition, c.Into)
		}
		p.Staff, p.Into = c.Staff, c.Into
	}
	for _, id := range slices.Sorted(maps.Keys(next)) { // the same one is named every time
		q := id
		for range len(next) {
			if next[q].Into == "" {
				break
			}
			q = next[q].Into
		}
		if next[q].Into != "" {
			return fmt.Errorf("%w: %s is combined in a circle", ErrInvalid, id)
		}
		if next[q].Staff == "" {
			return fmt.Errorf("%w: nobody would work %s", ErrInvalid, id)
		}
	}
	b.Positions = next
	for _, c := range changes {
		if c.Into != "" {
			b.notify("position.combined", c.Position, "into", c.Into)
		} else {
			b.notify("position.opened", c.Position, "staff", c.Staff)
		}
	}
	return nil
}

// IDs returns the positions in order.
func (b *Board) IDs() []string { return slices.Sorted(maps.Keys(b.Positions)) }
