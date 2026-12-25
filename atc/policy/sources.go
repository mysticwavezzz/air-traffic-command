package policy

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Source is a publication that rules are taken from, in one edition. The
// registry keeps what was read, when it applies and what is missing, so that
// nothing is graded against a text nobody has seen.
type Source struct {
	ID         string    `json:"id"`
	Publisher  string    `json:"publisher"`
	Title      string    `json:"title"`
	Edition    string    `json:"edition"`
	Effective  time.Time `json:"effective,omitzero"`
	Until      time.Time `json:"until,omitzero"` // superseded; zero while current as far as is known
	Read       time.Time `json:"read,omitzero"`  // when it was looked at for this game; zero if it was not
	URL        string    `json:"url"`
	Modes      []Mode    `json:"modes,omitempty"`      // where it applies; empty for all
	Facilities []string  `json:"facilities,omitempty"` // empty for all
	Status     Status    `json:"status"`
	Limits     string    `json:"limits,omitempty"`
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// Sources is the registry of publications.
var Sources = []Source{
	{ID: "7110.65CC", Publisher: "FAA", Title: "Order JO 7110.65, Air Traffic Control", Edition: "CC", Effective: date(2026, 12, 24), Read: date(2026, 12, 25), URL: orderURL,
		Status: Verified, Limits: "Only the paragraphs cited by the rules were read."},
	{ID: "7110.65BB", Publisher: "FAA", Title: "Order JO 7110.65, Air Traffic Control", Edition: "BB", Effective: date(2025, 2, 20), Until: date(2026, 12, 24), Read: date(2026, 12, 25),
		URL:    "https://www.faa.gov/documentLibrary/media/Order/7110.65BB_Basic_dtd_2-20-25.pdf",
		Status: Verified, Limits: "The basic edition was read for the paragraphs cited by the rules and compared with edition CC. Its changes 1 and 2 were not found; a paragraph that reads alike in BB and CC is taken to have read so in between."},
	{ID: "7210.3FF", Publisher: "FAA", Title: "Order JO 7210.3, Facility Operation and Administration", Edition: "FF", Effective: date(2026, 12, 24), Read: date(2026, 12, 25),
		URL:    "https://www.faa.gov/air_traffic/publications/atpubs/foa_html/index.html",
		Status: Verified, Limits: "Read: chapter 2 section 6 (watch supervision) and 10-1-6 (selecting active runways). It applies to facilities the FAA operates."},
	{ID: "7210.3EE", Publisher: "FAA", Title: "Order JO 7210.3, Facility Operation and Administration", Edition: "EE", Effective: date(2025, 2, 20), Until: date(2026, 12, 24), Read: date(2026, 12, 25),
		URL:    "https://www.faa.gov/documentLibrary/media/Order/7210.3EE_Basic_dtd_2-20-25.pdf",
		Status: Verified, Limits: "The same paragraphs of the basic edition were read; its changes were not found. It asks for 8 or 9 hours off between shifts where edition FF asks for 10; schedules here keep 10."},
	{ID: "ric-chart", Publisher: "FAA", Title: "Richmond International airport diagram and instrument procedures", Edition: "as listed in DATA_MANIFEST.json", URL: "https://www.faa.gov/air_traffic/flight_info/aeronav/digital_products/dtpp/",
		Facilities: []string{"KRIC"}, Status: Simplified, Limits: "Taxiways, hold lines and stands were digitized from the diagram and are approximate."},
	{ID: "vzdc-ric", Publisher: "vZDC (virtual)", Title: "Richmond ATCT standard operating procedures", URL: vzdcURL, Modes: []Mode{Virtual}, Facilities: []string{"KRIC"}, Status: Unverified,
		Limits: "It could not be downloaded. Nothing in the game follows it and nobody is graded by it."},
	{ID: "vzdc-zdc", Publisher: "vZDC (virtual)", Title: "Washington ARTCC sector procedures and letters of agreement", URL: vzdcURL, Modes: []Mode{Virtual}, Facilities: []string{"ZDC32", "ZDC36", "ZDC37", "ZDC52", "ZDCA1"}, Status: Unverified,
		Limits: "They could not be downloaded. Which sector comes next is approximate."},
	{ID: "gcap", Publisher: "VATSIM (virtual)", Title: "Global Controller Administration Policy", URL: "https://vatsim.net/docs/policy/global-controller-administration-policy", Modes: []Mode{Virtual}, Status: Unverified,
		Limits: "It could not be read. The virtual career is made up and awards nothing that the network recognizes."},
	{ID: "game", Publisher: "Air Traffic Command", Title: "Rules of this game", Edition: "1", Effective: date(2025, 7, 1), Read: date(2026, 12, 25), Status: GameRule},
}

// SourceOf returns the publication of a rule.
func SourceOf(r Rule) *Source {
	id := map[string]string{order65: "7110.65CC", order7210: "7210.3FF", "vZDC RIC SOP": "vzdc-ric", "VATSIM GCAP": "gcap", "Air Traffic Command": "game"}[r.Source]
	if i := slices.IndexFunc(Sources, func(s Source) bool { return s.ID == id }); i >= 0 {
		return &Sources[i]
	}
	return nil
}

// InForce says how a source stands to a date in the simulation.
func (s Source) InForce(at time.Time) (bool, string) {
	switch {
	case s.Read.IsZero():
		return false, "this publication was not read"
	case !s.Effective.IsZero() && at.Before(s.Effective):
		return false, "edition " + s.Edition + " took effect on " + s.Effective.Format("January 2, 2006") + ", after the simulated date; the edition before it was not read"
	case !s.Until.IsZero() && !at.Before(s.Until):
		return false, "a later edition has replaced it"
	}
	return true, ""
}

// Applying lists the sources for a mode and a facility.
func Applying(m Mode, facility string) []Source {
	out := slices.DeleteFunc(slices.Clone(Sources), func(s Source) bool {
		return len(s.Modes) > 0 && !slices.Contains(s.Modes, m) || len(s.Facilities) > 0 && facility != "" && !slices.Contains(s.Facilities, facility)
	})
	slices.SortStableFunc(out, func(a, b Source) int { return cmp.Compare(strings.ToLower(a.Publisher), strings.ToLower(b.Publisher)) })
	return out
}

// Gradable reports whether somebody may be graded by a rule: its text was
// read, or the game made it.
func (r Rule) Gradable() bool { return r.Status != Unverified }
