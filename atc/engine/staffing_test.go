package engine

import (
	"fmt"
	"testing"
	"time"

	"github.com/mmp/vice/atc/coord"
	"github.com/mmp/vice/atc/policy"
)

// TestStaffing: whoever is in charge suggests opening a position when one
// controller has too much, and nothing changes before somebody does it.
func TestStaffing(t *testing.T) {
	for _, n := range []int{2, 10} {
		s := session(t, richmond(t), "20", func(c *Config, a *Synthetic) {
			c.Player, c.Positions = me, []string{"RIC_GND", "RIC_DEL"}
			for i := range n {
				a.AddDeparture(fmt.Sprintf("SIM%d", 100+7*i), time.Duration(1+i/4)*time.Minute)
			}
		})
		s.Run(8 * time.Minute)
		if n < muchWork {
			if s.Suggested != nil {
				t.Errorf("%d aircraft: %s", n, s.Suggested.Text)
			}
			continue
		}
		if s.Suggested == nil {
			t.Fatalf("nothing is suggested with %v", s.load())
		}
		c := s.Suggested.Changes[0]
		if s.Board.Staff(c.Position) != me {
			t.Fatalf("%s was changed by itself", c.Position)
		}
		if _, err := s.Do(Input{Who: me, Role: policy.RoleController, Kind: DoReconfigure, Changes: []coord.Change{c}}); err != nil {
			t.Fatal(err)
		}
		s.Run(time.Minute)
		if s.Board.Staff(c.Position) == me || s.Suggested != nil {
			t.Errorf("%s is still with the player, or suggested again", c.Position)
		}
	}
}
