package world

// Fixture is a small made-up network, for tests and for worlds without
// airport data.
func Fixture() Network {
	n := Network{Home: "TEST", Daily: 40, Airports: map[string]Airport{
		"TEST": {"TEST", "Test Field", 37.5, -77.3}, "ALFA": {"ALFA", "Alfa", 33.6, -84.4}, "BRVO": {"BRVO", "Bravo", 40.6, -73.8},
		"CHRL": {"CHRL", "Charlie", 41.9, -87.9}, "DLTA": {"DLTA", "Delta", 32.9, -97.0}, "ECHO": {"ECHO", "Echo", 39.9, -104.7},
		"FXTR": {"FXTR", "Foxtrot", 25.8, -80.3}, "GOLF": {"GOLF", "Golf", 42.4, -71.0}}}
	for _, al := range []string{"SIM", "ZZA", "N"} {
		for _, id := range []string{"ALFA", "BRVO", "CHRL", "DLTA", "FXTR"} {
			n.In = append(n.In, Link{al, id, []string{"B738", "E75L"}, 1})
			n.Out = append(n.Out, Link{al, id, []string{"B738", "E75L"}, 1})
		}
		n.Out = append(n.Out, Link{al, "GOLF", []string{"E75L"}, 1}, Link{al, "ECHO", []string{"B738"}, 1})
	}
	return n
}
