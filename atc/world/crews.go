package world

import (
	"hash/fnv"
	"math"
	"math/rand/v2"
	"time"

	"github.com/mmp/vice/atc/pilot"
)

// Traits are a crew's character. They follow from who it is, so it is the same
// people every time their name comes up, and nothing more has to be kept. What
// changes is how well they know the home airport.
func (w *World) Traits(c *Crew) pilot.Traits {
	h := fnv.New64a()
	h.Write([]byte(c.ID))
	t := pilot.NewTraits(rand.New(rand.NewPCG(w.Seed, h.Sum64())))
	t.Familiar = math.Min(1, 0.15+0.55*t.Familiar+0.08*float64(c.Visits))
	return t
}

// local is the hour of the day at an airport by the sun.
func (w *World) local(id string, at time.Time) float64 {
	at = at.UTC()
	h := float64(at.Hour()) + float64(at.Minute())/60 + math.Round(w.Net.Airports[id].Lon/15)
	return math.Mod(h+24, 24)
}

// Fatigue is how tired a crew is, from 0 to 1: from the length of its duty so
// far, and more in the small hours. It is an estimate of the game's, not a
// model of any rule.
func (w *World) Fatigue(c *Crew, at time.Time) float64 {
	f := 0.0
	if !c.Start.IsZero() {
		f = (at.Sub(c.Start).Hours() - 5) / 9
	}
	if h := w.local(w.Net.Home, at); h >= 2 && h < 6 {
		f += 0.25
	}
	return math.Max(0, math.Min(1, f))
}
