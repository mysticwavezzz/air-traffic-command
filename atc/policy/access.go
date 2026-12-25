package policy

import (
	"fmt"
	"slices"
)

// Mode is a career, or practice outside of one.
type Mode string

const (
	Virtual      Mode = "virtual"      // a volunteer on a simulated network
	Professional Mode = "professional" // an employee of a simulated agency
	Sandbox      Mode = "sandbox"      // everything open, nothing counts
)

// Role is what somebody may do in a session.
type Role string

const (
	RoleController Role = "controller"
	RoleInstructor Role = "instructor"
	RoleSupervisor Role = "supervisor"
	RoleObserver   Role = "observer"
)

// Adapter is how a mode decides who may work what. The two careers share the
// simulation and differ only here.
type Adapter interface {
	Mode() Mode
	// Ladder lists the qualifications in the order they are earned.
	Ladder() []Qualification
	// TopDown reports whether a position includes the unstaffed ones under
	// it.
	TopDown() bool
	// MayWork returns why a controller with these qualifications may not
	// work a kind of position, or nil.
	MayWork(held []string, kind string) error
}

// Qualification lets its holder work positions of some kinds. Names are of
// this game's own; they are not ratings or certificates of any real body.
type Qualification struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Kinds    []string `json:"kinds"`
	Requires []string `json:"requires,omitempty"` // other qualifications
	Lessons  []string `json:"lessons"`
	Check    string   `json:"check"` // the practical exercise
	Hours    float64  `json:"hours"` // simulated hours on position beforehand
	// Like is the step it is modeled on, for the virtual career.
	Like string `json:"like,omitempty"`
}

type ladder struct {
	mode    Mode
	quals   []Qualification
	topDown bool
}

func (l ladder) Mode() Mode              { return l.mode }
func (l ladder) Ladder() []Qualification { return l.quals }
func (l ladder) TopDown() bool           { return l.topDown }

func (l ladder) MayWork(held []string, kind string) error {
	if l.mode == Sandbox {
		return nil
	}
	for _, q := range l.quals {
		if slices.Contains(q.Kinds, kind) {
			if slices.Contains(held, q.ID) {
				return nil
			}
			return fmt.Errorf("the %s position needs %q, which has not been earned; it is open in the sandbox", kind, q.Title)
		}
	}
	return fmt.Errorf("no qualification covers %s", kind)
}

// For returns the policy of a mode.
func For(m Mode) (Adapter, error) {
	switch m {
	case Virtual:
		// A few broad steps, each including all below it, as in the rule
		// "gcap-ratings". Names and requirements are the game's own.
		return ladder{Virtual, []Qualification{
			{ID: "v-ground", Title: "Simulated Ground Student", Kinds: []string{"delivery", "ground"},
				Lessons: []string{"orientation", "radio", "clearance", "ground"}, Check: "ground-basic",
				Like: "Developing Controller (S1), which on the network takes a written examination only"},
			{ID: "v-tower", Title: "Simulated Tower Student", Kinds: []string{"tower"}, Requires: []string{"v-ground"},
				Lessons: []string{"tower", "sequencing"}, Check: "tower-basic", Hours: 1,
				Like: "Aerodrome Controller (S2)"},
			{ID: "v-approach", Title: "Simulated Radar Student", Kinds: []string{"approach"}, Requires: []string{"v-tower"},
				Lessons: []string{"radar", "coordination", "degraded", "exceptions"}, Check: "approach-basic", Hours: 2,
				Like: "Terminal Controller (S3)"},
			{ID: "v-center", Title: "Simulated Enroute Student", Kinds: []string{"center"}, Requires: []string{"v-approach"},
				Lessons: []string{"enroute"}, Check: "center-basic", Hours: 3,
				Like: "Enroute Controller (C1), with the endorsement that Washington Center needs there"},
		}, true}, nil
	case Professional:
		// Each position is certified by itself.
		return ladder{Professional, []Qualification{
			{ID: "p-delivery", Title: "Simulated Clearance Delivery Certification", Kinds: []string{"delivery"},
				Lessons: []string{"orientation", "radio", "clearance"}, Check: "delivery-basic"},
			{ID: "p-ground", Title: "Simulated Ground Control Certification", Kinds: []string{"ground"}, Requires: []string{"p-delivery"},
				Lessons: []string{"ground", "coordination"}, Check: "ground-basic", Hours: 0.5},
			{ID: "p-tower", Title: "Simulated Local Control Certification", Kinds: []string{"tower"}, Requires: []string{"p-ground"},
				Lessons: []string{"tower", "sequencing", "exceptions"}, Check: "tower-basic", Hours: 1.5},
			{ID: "p-approach", Title: "Simulated Terminal Radar Certification", Kinds: []string{"approach"}, Requires: []string{"p-tower"},
				Lessons: []string{"radar", "degraded"}, Check: "approach-basic", Hours: 3},
			{ID: "p-center", Title: "Simulated Enroute Radar Certification", Kinds: []string{"center"}, Requires: []string{"p-approach"},
				Lessons: []string{"enroute"}, Check: "center-basic", Hours: 5},
			{ID: "p-supervisor", Title: "Simulated Supervisor", Kinds: []string{"supervisor"}, Requires: []string{"p-tower"},
				Lessons: []string{"supervision"}, Check: "tower-basic", Hours: 5},
			{ID: "p-charge", Title: "Simulated Controller-in-Charge", Kinds: []string{"in_charge"}, Requires: []string{"p-tower"},
				Lessons: []string{"supervision"}, Hours: 2.5},
		}, false}, nil
	case Sandbox:
		return ladder{mode: Sandbox, topDown: true}, nil
	}
	return nil, fmt.Errorf("unknown mode %q", m)
}

// MayCommand returns why somebody in a role may not give instructions to
// aircraft, or nil.
func MayCommand(r Role) error {
	switch r {
	case RoleController, RoleInstructor:
		return nil
	case RoleObserver:
		return fmt.Errorf("observers cannot give instructions")
	}
	return fmt.Errorf("a %s cannot give instructions to aircraft", r)
}
