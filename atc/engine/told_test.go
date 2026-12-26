package engine

import "testing"

func TestToldHeading(t *testing.T) {
	c := &Cockpit{}
	for _, x := range []struct {
		commands string
		heading  int
	}{{"H090", 90}, {"L270 D40", 270}, {"R010", 10}, {"D50 S210", 10}, {"DHPW", 0}, {"L360", 360}, {"L20D", 0}} {
		if c.told(x.commands); c.ToldHeading != x.heading {
			t.Errorf("%s: %d is shown, not %d", x.commands, c.ToldHeading, x.heading)
		}
	}
	if c.Told != 5000 {
		t.Errorf("altitude %d", c.Told)
	}
}
