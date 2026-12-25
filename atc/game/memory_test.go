package game

import (
	"runtime"
	"testing"
	"time"

	"github.com/mmp/vice/atc/policy"
)

// TestMemory keeps the program from loading the whole country's airspace
// again, which took 0.95 GB.
func TestMemory(t *testing.T) {
	g, _ := start(t, policy.Sandbox)
	s, err := g.Begin(ShiftOptions{Kind: Practice, Positions: []string{"RIC_TWR"}, Length: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	s.Run(10 * time.Minute)
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("%d MB in use", m.HeapAlloc>>20)
	if m.HeapAlloc > 400<<20 {
		t.Errorf("%d MB in use", m.HeapAlloc>>20)
	}
}
