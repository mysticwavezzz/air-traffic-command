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
	{ID: "vzdc-ric", Publisher: "vZDC (virtual)", Title: "Richmond ATCT standard operating procedures, 7110.65B", Edition: "B", Effective: date(2024, 7, 5), Read: date(2026, 12, 25),
		URL: "https://vzdc.org/publications/cm0vt1br204d6orsjkx3h38gx", Modes: []Mode{Virtual}, Facilities: []string{"KRIC"}, Status: Verified,
		Limits: "All of it was read. The two pictures of the tower's airspace were not measured."},
	{ID: "vzdc-rdu", Publisher: "vZDC (virtual)", Title: "Raleigh-Durham ATCT and TRACON standard operating procedures, P-01F", Edition: "P-01F", Effective: date(2026, 1, 21), Read: date(2026, 12, 26),
		URL: "https://vzdc.org/publications/downloads", Modes: []Mode{Virtual}, Facilities: []string{"KRDU"}, Status: Verified,
		Limits: "All of it was read. The pictures of the airspace were not measured. Here one controller works the whole approach control, where the procedures have up to six."},
	{ID: "rdu-chart", Publisher: "FAA", Title: "Raleigh-Durham International airport diagram and instrument procedures, AL-516", Edition: "cycle 2613", Effective: date(2026, 12, 24), Until: date(2027, 1, 21), Read: date(2026, 12, 26),
		URL: "https://aeronav.faa.gov/d-tpp/2613/", Facilities: []string{"KRDU"}, Status: Verified,
		Limits: "The charts are included as pictures for training. They hold for one cycle of 28 days and are not for real flight. Taxiways, hold lines and stands of the airport here were read off the diagram and are approximate."},
	{ID: "aim", Publisher: "FAA", Title: "Aeronautical Information Manual", Edition: "as published on December 26, 2026", Effective: date(2025, 1, 1), Read: date(2026, 12, 26),
		URL: "https://www.faa.gov/air_traffic/publications/atpubs/aim_html/", Status: Verified, Limits: "Only the table of VFR cruising altitudes was read. It has been the same for decades; the date here is only how far back this game uses it."},
	{ID: "vzdc-pct", Publisher: "vZDC (virtual)", Title: "Potomac TRACON standard operating procedures, P-01G", Edition: "P-01G", Effective: date(2025, 12, 18), Read: date(2026, 12, 25),
		URL: "https://vzdc.org/publications/cmcmd6vsw0000mo019zfvwd8c", Modes: []Mode{Virtual}, Facilities: []string{"KRIC"}, Status: Verified,
		Limits: "Read: chapter 2 sections 1, 3 and 6, the James River area (chapter 3 section 2) and its sectors 2L, 2F and 2P. Here one controller works the whole area."},
	{ID: "vzdc-zdc", Publisher: "vZDC (virtual)", Title: "Washington ARTCC standard operating procedures, P-01J", Edition: "P-01J", Effective: date(2026, 6, 3), Read: date(2026, 12, 25),
		URL: "https://vzdc.org/publications/cmavmveof01vao201wtuj76ro", Modes: []Mode{Virtual}, Facilities: []string{"ZDC32", "ZDC36", "ZDC37", "ZDC52", "ZDCA1"}, Status: Simplified,
		Limits: "Read: areas and frequencies, coordination, the two- and three-way splits and the crossing restrictions for Richmond. The letters of agreement were not read. Sector outlines and the next sector are approximate here."},
	{ID: "vzdc-training", Publisher: "vZDC (virtual)", Title: "Training policy, A-02G", Edition: "A-02G", Effective: date(2026, 11, 12), Read: date(2026, 12, 25),
		URL: "https://vzdc.org/publications/cmfhl7qfn004kjs01kg2ha9zp", Modes: []Mode{Virtual}, Status: Verified,
		Limits: "Read: the order of training, endorsements and solo endorsements. Lessons here are this game's own."},
	{ID: "gcap", Publisher: "VATSIM (virtual)", Title: "Global Controller Administration Policy", Edition: "2.0", Effective: date(2026, 8, 15), Read: date(2026, 12, 25),
		URL: "https://vatsim.net/docs/policy/global-controller-administration-policy", Modes: []Mode{Virtual}, Status: Verified,
		Limits: "The effective date is the one in the name of the document; its text dates the policy itself from March 1, 2024. The virtual career is modeled on it and awards nothing that the network recognizes."},
	{ID: "game", Publisher: "Air Traffic Command", Title: "Rules of this game", Edition: "1", Effective: date(2025, 7, 1), Read: date(2026, 12, 25), Status: GameRule},
}

// SourceOf returns the publication of a rule.
func SourceOf(r Rule) *Source {
	id := map[string]string{order65: "7110.65CC", order7210: "7210.3FF", vzdcRIC: "vzdc-ric", vzdcRDU: "vzdc-rdu", aim: "aim", vzdcPCT: "vzdc-pct", vzdcZDC: "vzdc-zdc",
		vzdcTraining: "vzdc-training", gcap: "gcap", "Air Traffic Command": "game"}[r.Source]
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
