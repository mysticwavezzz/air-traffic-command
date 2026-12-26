package ground

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"
)

// Aircraft push, taxi out and come in on the same ramps, at random but the
// same way for a seed. None may come close to another, and none may be stuck.
func TestRamps(t *testing.T) {
	// Nobody comes head-on on the taxiway; that is for ground control to see to.
	t.Run("KRIC", func(t *testing.T) { t.Parallel(); ramps(t, "KRIC", []string{"A_V", "A_A2"}, "A_A4") })
	t.Run("KORF", func(t *testing.T) { t.Parallel(); ramps(t, "KORF", []string{"C_E", "C_N"}, "C_K") })
	t.Run("KORF north", func(t *testing.T) { t.Parallel(); ramps(t, "KORF", []string{"C_K", "C_B"}, "C_E") })
	t.Run("KRDU", func(t *testing.T) { t.Parallel(); ramps(t, "KRDU", []string{"F_C", "F_B5"}, "F_T1") })
	t.Run("KRDU north", func(t *testing.T) { t.Parallel(); ramps(t, "KRDU", []string{"F_T1", "B_B2"}, "F_C") })
}

// seeds is how many random days each ramp is tried on.
var seeds = flag.Int("ramp-seeds", 40, "random days on each ramp")

func ramps(t *testing.T, field string, entries []string, out string) {
	for seed := range uint64(*seeds) {
		r := newRig(t, field)
		rng := rand.New(rand.NewPCG(seed, 1))
		var stands []string
		for _, n := range r.F.Nodes {
			if n.Kind == "parking" && n.Area == "terminal" {
				stands = append(stands, n.ID)
			}
		}
		rng.Shuffle(len(stands), func(i, j int) { stands[i], stands[j] = stands[j], stands[i] })
		type job struct {
			cs, stand string
			in        bool
			at        time.Duration
		}
		var jobs []job
		types := map[string]string{}
		for i, st := range stands[:12] {
			// The wings of two large ones would touch on some stands.
			typ := "B738"
			for _, o := range stands[:12] {
				if o != st && !fits(typ, typ, r.F.Node(o).P.Dist(r.F.Node(st).P)) || r.F.Built(r.F.Node(st).P, 60) {
					typ = "CRJ9"
				}
			}
			types["X"+string(rune('A'+i))] = typ
			jobs = append(jobs, job{cs: "X" + string(rune('A'+i)), stand: st, in: i >= 7, at: time.Duration(rng.IntN(240)) * time.Second})
		}
		for _, j := range jobs[:7] {
			_, err := r.Park(j.cs, types[j.cs], "F", j.stand)
			r.must(err)
		}
		start, done := r.Now, map[string]bool{}
		begun := map[string]bool{}

		closest, pair := 1e9, ""
		for r.Now.Sub(start) < 40*time.Minute && len(done) < len(jobs) {
			for _, j := range jobs {
				a := r.Get(j.cs)
				switch {
				case done[j.cs]:
				case a == nil && r.Now.Sub(start) >= j.at && !begun[j.cs]:
					from := entries[rng.IntN(len(entries))]
					free := true
					for _, o := range r.All() {
						free = free && o.P.Dist(r.F.Node(from).P) > 400
					}
					if !free {
						continue
					}
					begun[j.cs] = true
					r.must(r.Restore(Aircraft{Callsign: j.cs, Type: types[j.cs], Phase: Stationary, Path: []string{from}, PhaseSince: r.Now}))
					way, err := FindRoute(r.F, from, j.stand, Options{})
					r.must(err)
					r.Get(j.cs).Heading = r.F.HeadingOn(from, way.Nodes[1], 0)
					_, err = r.Taxi(j.cs, j.stand, Options{})
					r.must(err)
				case a == nil:
				case a.Phase == AtStand && !j.in && !begun[j.cs] && r.Now.Sub(start) >= j.at:
					begun[j.cs] = true
					if r.PushTo(j.cs, out) != nil {
						begun[j.cs] = false
					}
				case a.Phase == Pushed && r.Now.Sub(a.PhaseSince) > 40*time.Second:
					_, err := r.Taxi(j.cs, out, Options{})
					r.must(err)
				case a.Phase == AtStand && j.in && begun[j.cs]:
					done[j.cs] = true
				case !j.in && a.Node() == out:
					done[j.cs] = true
					r.Remove(j.cs)
				}
			}
			r.Step(time.Second)
			all := r.All()
			for i, a := range all {
				for _, o := range all[:i] {
					if a.Path == nil || o.Path == nil || a.Phase == Pushing && a.Along == 0 || o.Phase == Pushing && o.Along == 0 || a.Phase == AtStand || o.Phase == AtStand {
						continue // how far apart stands are is up to the drawing
					}
					d := a.P.Dist(o.P)
					if d < closest {
						closest, pair = d, fmt.Sprint(r.Now.Sub(start), "\n", brief(a), "\n", brief(o))
					}
				}
			}
		}
		if closest < 60 {
			t.Errorf("seed %d: %.0f ft apart after %s", seed, closest, pair)
		}
		around := 0
		for _, n := range r.log {
			if n.Type == "surface.marshalled_around" {
				around++
			}
		}
		if len(done) < len(jobs) {
			for _, a := range r.All() {
				t.Log(brief(a))
			}
			t.Errorf("seed %d: only %d of %d got where they were going", seed, len(done), len(jobs))
		}
		if seed < 5 || t.Failed() {
			t.Logf("seed %d: all moved in %s, never closer than %.0f ft, %d marshalled around another", seed, r.Now.Sub(start), closest, around)
		}
	}
}

func brief(a *Aircraft) string {
	return fmt.Sprintf("%s %s %s at (%.0f %.0f) heading %.0f, leg %d along %.0f lag %.0f aside %.0f around %q speed %.0f, %s %s, boxes %v, %v", a.Callsign, a.Type, a.Phase, a.P.X, a.P.Y, a.Heading,
		a.Leg, a.Along, a.Lag, a.Aside, a.Around, a.Speed, a.Blocked, a.BlockedBy, a.Boxes, a.Path)
}
