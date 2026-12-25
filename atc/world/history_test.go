package world

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHistory: the importer sums up flights of the home airport from the
// published format, in CSV or zip, and keeps no single flight; a file with
// other columns, or a damaged result, is refused.
func TestHistory(t *testing.T) {
	const head = `"Year","FlightDate","IATA_CODE_Reporting_Airline","Tail_Number","Origin","Dest","CRSDepTime","CRSArrTime","TaxiOut","TaxiIn","ArrDelay","Cancelled","Diverted",` + "\n"
	rows := head
	for range 30 {
		rows += `2025,2025-06-02,"DL","N1","RIC","ATL","0600","0745",14.00,8.00,-3.00,0.00,0.00,` + "\n"
	}
	rows += `2025,2025-06-01,"AA","N2","CLT","RIC","2230","2359",20.00,5.00,31.00,0.00,0.00,` + "\n" +
		`2025,2025-06-03,"AA","N2","CLT","RIC","2230","2400",,,,1.00,0.00,` + "\n" +
		`2025,2025-06-03,"AA","N3","CLT","ATL","1000","1100",20.00,5.00,0.00,0.00,0.00,` + "\n"
	dir := t.TempDir()
	csv, zipped := filepath.Join(dir, "a b é.csv"), filepath.Join(dir, "x.zip")
	if err := os.WriteFile(csv, []byte(rows), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(zipped)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	e, _ := z.Create("table.csv")
	_, _ = e.Write([]byte(rows))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	known := func(iata string) string { return "K" + iata }
	var hs []*History
	for _, name := range []string{csv, zipped} {
		h, err := ImportHistory("KRIC", []string{name}, known)
		if err != nil {
			t.Fatal(err)
		}
		if h.Flights != 32 || h.From != "2025-06-01" || h.To != "2025-06-03" || h.Cancelled != 1 || h.Late != 1 || h.Out[6] != 30 || h.In[23] != 1 || h.In[0] != 1 || h.TaxiOut != 14 || len(h.Links) != 2 {
			t.Errorf("%s: %+v", name, h)
		}
		hs = append(hs, h)
	}
	n := Network{Home: "KRIC", Out: []Link{{Airline: "DAL", Other: "KATL"}, {Airline: "UAL", Other: "KIAD"}}}
	hs[0].Weigh(&n)
	if n.Out[0].Weight <= 50*n.Out[1].Weight || n.Out[1].Weight != 1 || !strings.Contains(n.Traffic, "made up") {
		t.Errorf("%+v", n)
	}
	name := filepath.Join(dir, "traffic.json")
	if err := hs[0].Write(name); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(name)
	if strings.Contains(string(b), "N1") {
		t.Error("a single flight's tail number is in the file")
	}
	if _, err := ReadHistory(name, "KRIC"); err != nil {
		t.Error(err)
	}
	if _, err := ReadHistory(name, "KORF"); err == nil {
		t.Error("another airport's data are used")
	}
	_ = os.WriteFile(name, []byte(strings.Replace(string(b), `"out": 30`, `"out": 31`, 1)), 0o600)
	if _, err := ReadHistory(name, "KRIC"); err == nil {
		t.Error("damaged data are used")
	}
	for what, files := range map[string][]string{"twice": {csv, csv}, "missing": {filepath.Join(dir, "none")}} {
		if _, err := ImportHistory("KRIC", files, known); err == nil {
			t.Errorf("%s is accepted", what)
		}
	}
	_ = os.WriteFile(csv, []byte("a,b\n1,2\n"), 0o600)
	if _, err := ImportHistory("KRIC", []string{csv}, known); err == nil {
		t.Error("another table is accepted")
	}
}
