// Package policy holds the rules the simulation checks and who may work what.
// Rules are paraphrased and cite their source; one that could not be checked
// against its source says so and is never presented as fact.
package policy

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type Status string

const (
	Verified   Status = "verified"   // read in the cited edition
	Simplified Status = "simplified" // verified, but the check here is narrower than the rule
	Unverified Status = "unverified" // the source could not be read; for reference only
	GameRule   Status = "game"       // made up for this game
)

type Rule struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Source   string   `json:"source"`
	Section  string   `json:"section,omitempty"`
	Edition  string   `json:"edition,omitempty"`
	URL      string   `json:"url,omitempty"`
	Summary  string   `json:"summary"`
	Topics   []string `json:"topics"`
	Modes    []Mode   `json:"modes,omitempty"` // empty for all
	Status   Status   `json:"status"`
	Severity Severity `json:"severity,omitempty"`
	Enforced bool     `json:"enforced"` // whether the simulation checks it
}

type Severity int

const (
	Info Severity = iota
	Advisory
	Minor
	Major
)

func (s Severity) String() string { return [...]string{"info", "advisory", "minor", "major"}[s] }

const (
	orderURL  = "https://www.faa.gov/regulations_policies/orders_notices/index.cfm/go/document.current/documentNumber/7110.65"
	order65   = "FAA Order JO 7110.65"
	order7210 = "FAA Order JO 7210.3"
	edition   = "CC, effective 2026-12-24"

	// Documents of volunteers on a simulated network. They count only in the
	// virtual career.
	vzdcRIC      = "vZDC Richmond ATCT SOP"
	vzdcRDU      = "vZDC Raleigh-Durham ATCT and TRACON SOP"
	aim          = "FAA Aeronautical Information Manual"
	vzdcPCT      = "vZDC Potomac TRACON SOP"
	vzdcZDC      = "vZDC Washington ARTCC SOP"
	vzdcTraining = "vZDC training policy"
	gcap         = "VATSIM GCAP"
)

// local is a rule of the virtual network, for the virtual career. Its edition
// and link are those of its source.
func local(source, id, title, section, summary string, st Status, sev Severity, enforced bool, topics ...string) Rule {
	r := Rule{ID: id, Title: title, Source: source, Section: section, Summary: summary, Topics: topics, Modes: []Mode{Virtual}, Status: st, Severity: sev, Enforced: enforced}
	if s := SourceOf(r); s != nil {
		r.Edition, r.URL = s.Edition+", effective "+s.Effective.Format("2006-01-02"), s.URL
	}
	return r
}

func faa(id, title, section, summary string, st Status, sev Severity, enforced bool, topics ...string) Rule {
	return Rule{ID: id, Title: title, Source: order65, Section: section, Edition: edition, URL: orderURL,
		Summary: summary, Topics: topics, Status: st, Severity: sev, Enforced: enforced}
}

// adm is a rule of the order on how facilities are run.
func adm(id, title, section, summary string, st Status, sev Severity, enforced bool, topics ...string) Rule {
	r := faa(id, title, section, summary, st, sev, enforced, topics...)
	r.Source, r.Edition, r.URL = order7210, "FF, effective 2026-12-24", "https://www.faa.gov/air_traffic/publications/atpubs/foa_html/chap2_section_6.html"
	return r
}

// Rules is the registry.
var Rules = []Rule{
	faa("vehicle-runway", "Vehicles on runways", "3-1-3, 3-7-1",
		"A vehicle goes onto a runway only when the controller says so, with the tower's agreement, and nobody lands or departs until it has reported clear.",
		Simplified, Major, true, "ground", "tower", "runway"),
	faa("flow-time", "Departure times of traffic management", "4-3-4",
		"A flight with an expect departure clearance time takes off no more than five minutes before and five minutes after it.",
		Simplified, Minor, true, "tower", "ground", "coordination"),
	faa("taxi-route", "Taxi clearances name the runway and route", "3-7-2",
		"A taxi clearance gives the departure runway, or the point to taxi to, and the route. It does not authorize crossing or entering any runway on the way.",
		Verified, Minor, true, "ground", "taxi"),
	faa("cross-explicit", "Every runway crossing needs its own clearance", "3-7-2",
		"An aircraft needs an explicit clearance for each runway it crosses, normally given one runway at a time.",
		Verified, Major, true, "ground", "runway"),
	faa("cross-traffic", "Runway crossings and other traffic", "3-7-2",
		"A crossing is not cleared in front of an arrival or departure that would be in conflict with it.",
		Simplified, Major, true, "ground", "tower", "runway"),
	faa("atis", "Crews have the current information", "2-9-2",
		"A new ATIS is recorded for every official weather report and for any other change that matters, such as the runways. A controller makes sure that a crew has the current one: it asks a crew that does not say which it has, and tells one that has an old one that another is current.",
		Verified, Info, true, "radio", "ground", "delivery", "weather"),
	faa("readback", "Readbacks are checked", "2-4-3",
		"The controller makes sure that what a pilot reads back is correct, and corrects it if it is not.", Verified, Minor, true, "radio", "readback"),
	faa("readback-hold-short", "Hold short instructions are read back", "2-4-3",
		"The controller makes sure that what a pilot reads back is right, and obtains a readback of every instruction to hold short of a runway.",
		Verified, Minor, true, "radio", "ground", "tower"),
	faa("luaw", "Line up and wait", "3-9-4",
		"Line up and wait is for a departure whose takeoff clearance should follow within about 90 seconds. Without safety logic it is not used while an arrival is cleared to land on the same runway, and the aircraft concerned are told of each other.",
		Simplified, Minor, true, "tower", "runway"),
	faa("same-runway-dep", "Same-runway separation behind a departure", "3-9-6",
		"A departure does not begin its roll until the one ahead has crossed the runway end or turned away, or is airborne and 3,000, 4,500 or 6,000 ft ahead depending on the categories of the two.",
		Verified, Major, true, "tower", "separation"),
	faa("same-runway-arr", "Same-runway separation behind an arrival", "3-9-6, 3-10-3",
		"A departure does not begin its roll, and an arrival does not cross the threshold, until an arrival ahead is clear of the runway. The daylight distance exceptions are not modeled.",
		Simplified, Major, true, "tower", "separation"),
	faa("wake-dep", "Wake turbulence behind a departure", "3-9-6",
		"Behind a category A aircraft 3 minutes; behind B or D 2 minutes; E through I behind C 2 minutes; I behind E 2 minutes. Before December 24, 2026 it went by weight: behind a super 3 minutes, behind a heavy 2, and a small aircraft 2 behind a Boeing 757.",
		Verified, Major, true, "tower", "separation", "wake"),
	faa("takeoff-phrase", "Takeoff clearance", "3-9-10",
		"The clearance states the runway, and the intersection if it is not a full-length departure, and is given only when all runways on the way have been crossed.",
		Verified, Minor, true, "tower"),
	faa("cancel-takeoff", "Cancelling a takeoff clearance", "3-9-11",
		"A takeoff clearance is cancelled if circumstances require it, before the aircraft starts its roll.",
		Verified, Info, false, "tower"),
	faa("landing-clearance", "Landing clearance", "3-10-5",
		"The runway is stated first. Without safety logic an arrival is not cleared to land while another aircraft is lined up and waiting on the runway.",
		Simplified, Minor, true, "tower"),
	faa("safety-alert", "Safety alerts", "2-1-6",
		"A controller aware of an aircraft in unsafe proximity to terrain, obstructions or other aircraft issues an alert at once.",
		Verified, Major, false, "radar", "tower"),
	faa("handoff", "Handoffs", "5-4-5, 5-4-6",
		"The handoff is complete before the aircraft enters the next airspace, and nothing about it changes after acceptance without the receiving controller's approval.",
		Verified, Minor, true, "radar", "coordination"),
	faa("sector-boundary", "Staying out of the next sector until it agrees", "5-4-5, 5-4-9",
		"An aircraft does not go into airspace that somebody else controls before the handoff is complete, or something else has been coordinated.",
		Verified, Minor, true, "radar", "coordination", "enroute"),
	faa("handoff-first", "Handoff before the frequency change", "2-1-15, 5-4-5",
		"The next controller has accepted the aircraft before its crew is told to call there.",
		Verified, Minor, true, "radar", "radio", "coordination", "enroute"),
	faa("comm-transfer", "Communications transfer", "2-1-17",
		"The pilot is told whom to contact and on what frequency; some frequencies may be left out.",
		Verified, Info, true, "radio", "coordination"),
	faa("relief", "Position relief", "2-1-24, Appendix A",
		"The controller being relieved briefs the one taking over from a checklist, and the relief is recorded.",
		Verified, Minor, true, "coordination", "relief"),
	faa("ifr-clearance", "Departure clearance items", "4-3-2",
		"The clearance limit, the departure procedure and route, the altitude, the departure frequency and the beacon code.",
		Verified, Minor, true, "clearance"),
	faa("pilot-deviation", "Possible pilot deviation", "2-1-27",
		"When it is practical, the pilot is told of a possible deviation and given a number to call.",
		Verified, Info, false, "deviation"),
	faa("radar-separation", "Radar separation", "5-5-4, 5-5-7, 5-8-3",
		"The minimum distance between aircraft identified on radar in the terminal area is 3 miles, or more for wake turbulence, unless they have 1,000 ft between them, or have passed and are on courses at least 15 degrees apart. Between two that leave the same runway one after the other, 1 mile is enough if their courses part by at least 15 degrees at once and there is no wake turbulence to keep away from.",
		Simplified, Major, true, "radar", "separation"),
	faa("duty-priority", "What comes first", "2-1-2",
		"Separating aircraft and issuing safety alerts come before everything else. Which of several things is done first is a matter of judgment, by what is most critical for safety.",
		Verified, Info, false, "general"),
	faa("first-served", "First come, first served", "2-1-4",
		"Service is given in the order it is asked for as far as circumstances permit. An aircraft in distress has the right of way over all others.",
		Verified, Info, false, "general", "emergency"),
	faa("message-format", "How a transmission is put together", "2-4-8, 2-4-9",
		"On first contact: the aircraft, the facility, the message. After that the facility may be left out. Callsigns that sound alike are never shortened.",
		Verified, Info, false, "radio"),
	faa("numbers", "Saying numbers", "2-4-17",
		"Altitudes are given as digits of the thousands and hundreds: one one thousand, niner hundred. Other numbers are said digit by digit.",
		Verified, Info, false, "radio"),
	faa("weather-duty", "Knowing the weather", "2-6-1",
		"A controller learns the weather that matters when coming on duty and stays aware of it.",
		Verified, Info, false, "general", "relief"),
	faa("no-conditional", "No conditional crossings", "3-7-1",
		"An instruction to enter or cross a runway is not made to depend on an arrival or a departure passing first.",
		Verified, Info, false, "ground", "tower", "runway"),
	faa("radar-identification", "Radar identification first", "5-3-1",
		"Radar service is given only to aircraft that have been identified on radar, and identification is kept up.",
		Verified, Info, false, "radar"),
	faa("vectoring", "Vectors", "5-6-1, 5-6-2",
		"Aircraft are vectored for separation, safety, noise, an operational advantage or on request, at or above the minimum vectoring altitude. A vector names a heading, or a number of degrees and the direction to turn.",
		Verified, Info, false, "radar"),
	faa("speed-control", "Speed adjustments", "5-7-1",
		"As few as needed, and no alternating increases and decreases. With two aircraft in trail the one behind slows first. None is given inside the final approach fix or five miles from the runway, whichever is closer.",
		Verified, Info, false, "radar"),
	faa("final-vectors", "Vectors to final", "5-9-1",
		"Arrivals join the final approach course at least two miles outside the approach gate, or at the gate in good weather, and not above the glideslope. Aircraft on opposite base legs are kept 1,000 ft apart until another separation exists.",
		Verified, Info, false, "radar"),
	faa("approach-clearance", "Arrival instructions", "5-9-4",
		"Before the gate, an arrival is given its position, a vector to join the course if it needs one, and the approach clearance once it is established or has an altitude to keep until it is.",
		Verified, Info, false, "radar"),
	faa("visual-separation", "Visual separation", "7-2-1",
		"It may be used when other separation exists before and after, and the weather lets the aircraft stay in sight.",
		Verified, Info, false, "tower", "separation"),
	faa("emergency", "Recognizing an emergency", "10-1-1, 10-2-1",
		"Mayday means distress and pan-pan urgency, but a situation that seems to be one is handled as one without the words. The first things to learn are who and what the aircraft is, what is wrong and what the pilot wants.",
		Verified, Info, false, "emergency"),
	faa("lost-comm", "Losing contact with an aircraft", "10-4-4",
		"The controller tries every appropriate means to get in touch again. The pilot can be expected to set transponder code 7600 and to do what the regulations say.",
		Verified, Info, false, "emergency", "radio"),
	adm("in-charge", "Who is in charge", "2-6-2",
		"Somebody supervises every shift. Without a supervisor one fully qualified controller is designated controller-in-charge. Working traffic at the same time is for quiet periods.",
		Verified, Info, false, "supervision", "relief"),
	adm("combining", "Combining positions", "2-6-6",
		"Positions are combined as activity and qualifications allow. Other functions are not combined at local control except when there is much less traffic than usual.",
		Verified, Advisory, true, "supervision", "tower"),
	adm("luaw-combined", "No line up and wait at a combined tower position", "2-6-6",
		"While local control is combined with any other position, line up and wait is not used.",
		Verified, Minor, true, "tower", "runway"),
	adm("rest", "Rest between shifts", "2-6-8",
		"No more than 10 operational hours in a shift, at least 10 hours off after one and 12 around a midnight shift, and no more than six shifts in a row.",
		Simplified, Info, true, "supervision"),
	adm("active-runway", "Choosing the runway in use", "10-1-6",
		"The tower supervisor or controller-in-charge chooses it, by wind, weather, traffic and airport conditions. Tailwind and crosswind come before delay and noise. Chasing every change of the wind does harm.",
		Simplified, Info, true, "tower", "supervision"),
	local(vzdcRIC, "vzdc-ric-release", "Releases stop after a go-around", "5-2-3, 5-3-1",
		"Richmond departures are released by themselves. After a missed approach or a go-around the tower tells Potomac at once, and departures wait for a release until Potomac gives the automatic ones back. A departure from a runway outside the configuration in use needs a release as well, which is not checked here.",
		Simplified, Minor, true, "tower", "coordination", "local"),
	local(vzdcRIC, "vzdc-ric-config", "Runway configurations", "2-2-1 to 2-2-4",
		"North uses runways 2 and 34 and south 16 and 20, for departures and arrivals alike. Another choice is possible for weather or traffic if Potomac knows of it. When the configuration changes, Potomac hears which departure is the last, and nobody else leaves without a release until it is done.",
		Verified, Info, false, "tower", "ground", "local"),
	local(vzdcRIC, "vzdc-ric-clearance", "Clearances out of Richmond", "3-1-2 to 3-2-1",
		"IFR departures get a departure procedure and transition that fit their route, and climb via it; without one, vectors to the first fix, 3,000 feet first and the filed altitude ten minutes after departure. VFR flights with flight following stay at or below 2,500. Short flights keep low: to Baltimore 11,000 for jets and 7,000 or 9,000 for others, to Dulles or National 10,000 and 6,000 or 8,000, to Norfolk 7,000 or 9,000.",
		Verified, Info, false, "delivery", "clearance", "local"),
	local(vzdcRIC, "vzdc-ric-ground", "Taxiing at Richmond", "4-1-2 to 4-2-3",
		"No runway may be crossed without agreement with the tower, or the aircraft goes to the tower's frequency for it. Departures for runway 16 from the west side hold short of runway 20, which the tower has them cross with the takeoff clearance. Pushbacks onto taxiway A are approved with the direction of the tail.",
		Verified, Info, false, "ground", "taxi", "runway", "local"),
	local(vzdcRIC, "vzdc-ric-tower", "Local control at Richmond", "5-1-1 to 5-3-2",
		"The tower has the air within 5 miles, up to 2,000 or 3,000 feet depending on the place. Aircraft on a departure procedure get no heading. Line up and wait is authorized. A go-around climbs to 3,000 feet on runway heading, and arrivals go to ground once they are clear of the runway.",
		Verified, Info, false, "tower", "local"),
	faa("flight-direction", "Altitudes by direction of flight", "4-5-2, 4-5-3",
		"From 3,000 feet above the ground up to flight level 410, courses from 0 through 179 degrees magnetic get odd thousands and those from 180 through 359 even ones. Above that the levels are odd and 4,000 feet apart, from 450 eastbound and 430 westbound. There are exceptions for traffic, weather and one-way routes.",
		Simplified, Minor, true, "delivery", "clearance", "flightplan"),
	faa("rvsm", "Reduced vertical separation", "2-3-8, table 2-3-10",
		"The equipment suffix says what an aircraft can do. L, Z, W, H and O are approved for reduced vertical separation; L, Z, G and I among others have area navigation. An aircraft without that approval stays out of flight levels 290 to 410.",
		Simplified, Minor, true, "delivery", "clearance", "flightplan"),
	faa("amend-clearance", "Amending a clearance", "4-2-5",
		"A change of route is given by saying which part changes and to what, by giving the change and that the rest of the route is unchanged, or by giving the whole route. Altitude restrictions that still apply are said again.",
		Verified, Info, false, "delivery", "clearance", "flightplan"),
	{ID: "vfr-altitude", Title: "VFR cruising altitudes", Source: aim, Section: "3-1-5, table 3-1-2", Edition: "as published on December 26, 2026", URL: "https://www.faa.gov/air_traffic/publications/atpubs/aim_html/chap3_section_1.html",
		Summary: "More than 3,000 feet above the ground, a VFR flight cruises at an odd thousand plus 500 feet on a magnetic course from 0 through 179, and at an even thousand plus 500 from 180 through 359.",
		Status:  Simplified, Severity: Info, Enforced: true, Topics: []string{"delivery", "vfr", "flightplan"}},
	local(vzdcRDU, "vzdc-rdu-clearance", "Clearances out of Raleigh-Durham", "3-1-1, 3-1-2, 3-2-1, 3-2-2",
		"Delivery reviews every flight plan before it is cleared and amends what is wrong. A departure gets the procedure that fits its route best, or vectors to the first fix. Jets are first cleared to 6,000 feet, turboprops to 3,000 and others to 2,000, and all are told to expect their filed altitude ten minutes after departure.",
		Verified, Minor, true, "delivery", "clearance", "flightplan", "local"),
	local(vzdcRDU, "vzdc-rdu-vfr", "VFR departures from Raleigh-Durham", "3-1-4",
		"A pilot who wants flight following gives a destination, the type and an altitude, and gets a beacon code, a departure frequency and an altitude to stay at or below: the same as an IFR departure of its kind. One that stays in the pattern gets a code and no restriction. Entering a VFR flight plan is encouraged.",
		Verified, Minor, true, "delivery", "vfr", "flightplan", "local"),
	local(vzdcRDU, "vzdc-rdu-pdc", "Digital clearances at Raleigh-Durham", "3-1-3",
		"Clearances go out as text by the tower data link service unless voice serves better. A change after that is given by voice, so that a crew never holds two texts that differ.",
		Simplified, Info, false, "delivery", "clearance", "local"),
	local(vzdcRDU, "vzdc-rdu-frequency", "Which departure controller", "3-1-5, 3-2-1",
		"Departures over BEXGO, LWOOD, OXFRD and SHPRD call the north sector on 132.35, those over HOOKZ, HURIC and ROZBO the south sector on 125.3. With vectors it depends on the side of the extended centerline of runway 5/23. When one controller has every sector, all call 124.95.",
		Verified, Minor, false, "delivery", "clearance", "local"),
	local(vzdcRDU, "vzdc-rdu-ground", "Ground control at Raleigh-Durham", "4-1-1 to 4-2-9",
		"No runway is crossed without word from the tower, or the aircraft goes to the tower's frequency for it. A departure gets the runway nearest to where it is parked unless something else was agreed. Pushbacks from Terminal 1 onto taxiway A need ground's approval, with the way the tail is to point; the ramp at Terminal 2 has its own control. Every aircraft that taxis has the current information.",
		Verified, Info, false, "ground", "taxi", "runway", "local"),
	local(vzdcRDU, "vzdc-rdu-tower", "Local control at Raleigh-Durham", "5-1-1 to 5-3-4",
		"The tower has the air within 5 miles up to 2,000 feet. A takeoff clearance gives a heading. Westbound, jets fly runway heading for the north sector and 210 for the south; eastbound, 035 for the north and runway heading for the south. Turboprops and small aircraft have more to choose from. The tower sees the departure on its display before it sends it to departure control. Before an arrival goes to ground it has crossed any other runway that is in use.",
		Verified, Info, false, "tower", "local"),
	local(vzdcRDU, "vzdc-rdu-release", "Releases at Raleigh-Durham", "5-2-1 to 5-2-4",
		"Departures are released by themselves on the standard headings. That ends with a go-around, a runway that is not in the configuration, or when approach takes it back; each departure then needs a release by voice with the callsign, the runway and the heading. A go-around climbs to 4,000 feet in a jet and 2,000 in others, on a standard heading.",
		Simplified, Minor, true, "tower", "coordination", "local"),
	local(vzdcRDU, "vzdc-rdu-departure", "Departure control at Raleigh-Durham", "6-1-1 to 6-3-6",
		"Six sectors combine down to one on 124.95. Jets are not turned before 3,000 feet or some miles out. Jets climb to 12,000 feet, turboprops southbound over Fayetteville to 11,000. North and northeast departures go to Washington sector 20 on their way over BEXGO and OXFRD, those over HOOKZ, HURIC and ROZBO to sector 9, before the boundary.",
		Verified, Info, false, "approach", "departure", "radar", "local"),
	local(vzdcRDU, "vzdc-rdu-approach", "Approach control at Raleigh-Durham", "7-1-1 to 7-3-4",
		"Whoever talks to an arrival first gives it the approach to expect; below a ceiling of 2,100 feet or 3 miles of visibility that is an instrument approach. Feeders bring arrivals to final at 6,000 feet and 210 knots, with height between aircraft on opposite base legs. Arrivals for 23L and 5R join the final at 3,000 feet inside 10 miles, those for 23R and 5L at 2,200, and higher farther out. They go to the tower 5 miles out at the latest.",
		Verified, Info, false, "approach", "arrival", "radar", "local"),
	local(vzdcTraining, "vzdc-training-path", "The order of training", "2-1 to 2-6, 3-1",
		"An observer learns the basics and passes a first examination, which is not a rating. The first stage is taught at Raleigh-Durham on delivery and ground, the second there on the tower, the third on its approach control, first departures and arrivals each and then both. The fourth is Washington Center. Each stage has written work, sessions with a mentor and a check by an instructor who did not teach it.",
		Simplified, Info, false, "career", "training"),
	local(vzdcTraining, "vzdc-written", "Written examinations", "5-2-2",
		"80 percent passes.", Verified, Info, false, "career", "training"),
	local(vzdcTraining, "vzdc-solo", "Solo endorsements", "3-3",
		"A student who is ready may work a position alone for 30 days before the check, after at least three sessions on it. It is extended by a session each time, to 45 days, and beyond only by the training administrator. One is active at a time, and none counts at events.",
		Verified, Info, false, "career", "training"),
	local(vzdcTraining, "vzdc-consolidation", "Twenty hours between ratings", "3-1-3",
		"The virtual center asks for 20 hours on the network at a level before the next. Hours in this game are not hours on a network, so here the time is shown and does not count for that.",
		Verified, Info, false, "career", "training"),
	local(vzdcPCT, "vzdc-pct-ric", "The approach sectors around Richmond", "3-2, 4-9 to 4-11",
		"The James River area is worked as one sector on 126.75, or split into a west feeder on 126.75, an east feeder on 126.4 and a final on 118.2. Feeders bring arrivals to final at 4,000 feet, or 3,000 from the north, on or near the base leg; final gives them to the tower cleared for the approach at or below 4,000. Departures climb to 10,000 or 12,000, or to a lower altitude they ask for.",
		Verified, Info, false, "approach", "radar", "local"),
	local(vzdcPCT, "vzdc-pct-points", "Point outs by the computer", "2-3-2",
		"A point out may be made on the display instead of by telephone if the scratchpad says where the aircraft goes and it is level, a departure climbing above the other sector, or an arrival descending to the runway.",
		Verified, Info, false, "approach", "coordination", "local"),
	local(vzdcZDC, "vzdc-zdc-split", "Splitting Washington Center", "1-3-2, 3-2, 3-3",
		"One controller works everything as sector 32, Gordonsville, on 133.725. The first split gives the south and east to sector 12, Brooke, on 126.875; Gordonsville keeps the arrivals to the Washington airports and the air over Potomac. The second gives the northeast to sector 19.",
		Verified, Info, false, "enroute", "local"),
	local(vzdcZDC, "vzdc-zdc-turns", "Control on contact", "2-5-2",
		"The sector that receives an aircraft may turn it up to 20 degrees either way once it calls. Changes of altitude wait for the boundary unless they were released.",
		Verified, Info, false, "enroute", "coordination", "local"),
	local(vzdcZDC, "vzdc-zdc-ric", "Arrivals for Richmond", "chapter 4, restrictions of each sector",
		"Between sectors, arrivals for Richmond are brought down before the boundary: from the south over NEAVL to flight level 240 or below, from the west over Montebello to flight level 270 and then 210, over Lynchburg to 250. Potomac takes those from the south at 11,000 and the others descending via their arrival.",
		Simplified, Info, false, "enroute", "local"),
	local(gcap, "gcap-ratings", "Ratings on the network", "4.1, 6.3, 8.5",
		"One rating each for delivery and ground, for tower, for approach and for center, earned in that order. The first takes a written examination, the others a practical one as well; 80 percent passes. The virtual career follows the same steps under names of its own and awards none of them.",
		Verified, Info, false, "career"),
	local(gcap, "gcap-topdown", "Covering the positions below", "4.6",
		"A controller also works the positions under theirs that nobody has opened. Whoever has too much to do may give that up, or take a smaller position.",
		Verified, Info, false, "career", "coordination"),
	local(vzdcTraining, "vzdc-endorsements", "Which positions need more than a rating", "3-5",
		"Richmond's tower, ground and delivery are open to anybody with the rating. The approach areas around Baltimore, Dulles and National, the towers there and Washington Center each need an endorsement of their own.",
		Verified, Info, false, "career", "local"),
	{ID: "game-topdown", Title: "Working positions below your own", Source: "Air Traffic Command",
		Summary: "In the virtual-network career, a controller also works the positions under theirs that nobody has opened. In the professional career each open position has its own controller.",
		Topics:  []string{"local", "coordination"}, Status: GameRule, Enforced: true},
	{ID: "game-runway-flow", Title: "Choosing runways", Source: "Air Traffic Command",
		Summary: "The runway configuration is the published one with the most headwind; under 5 knots the current one stays.",
		Topics:  []string{"local", "tower"}, Status: GameRule, Enforced: true},
}

// ByID returns a rule, or nil.
func ByID(id string) *Rule {
	if i := slices.IndexFunc(Rules, func(r Rule) bool { return r.ID == id }); i >= 0 {
		return &Rules[i]
	}
	return nil
}

// Search returns the rules that contain every word of the query and match
// the filters, which are ignored when empty.
func Search(query, topic string, status Status, mode Mode) []Rule {
	var found []Rule
	for _, r := range Rules {
		all := strings.ToLower(strings.Join([]string{r.ID, r.Title, r.Source, r.Section, r.Summary, strings.Join(r.Topics, " ")}, " "))
		if !slices.ContainsFunc(strings.Fields(strings.ToLower(query)), func(w string) bool { return !strings.Contains(all, w) }) &&
			(topic == "" || slices.Contains(r.Topics, topic)) && (status == "" || r.Status == status) &&
			(mode == "" || len(r.Modes) == 0 || slices.Contains(r.Modes, mode)) {
			found = append(found, r)
		}
	}
	return found
}

// Finding is a rule that a situation goes against.
type Finding struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Text     string   `json:"text"`
}

func finding(id, format string, a ...any) Finding {
	return Finding{id, ByID(id).Severity, fmt.Sprintf(format, a...)}
}

// SRS is a same-runway separation category (3-9-6).
type SRS int

// SRSFor returns the category from an aircraft's engines and weight.
func SRSFor(piston bool, engines int, weightLB float64) SRS {
	switch {
	case weightLB > 12500 || !piston:
		return 3
	case engines > 1:
		return 2
	}
	return 1
}

// DepartureDistance is how far ahead an airborne departure has to be before
// the next one may roll.
func DepartureDistance(ahead, behind SRS) float64 {
	switch {
	case ahead >= 3 || behind >= 3:
		return 6000
	case behind == 2:
		return 4500
	}
	return 3000
}

// WakeInterval is how long after a departure's takeoff roll the next from
// the same runway has to wait, by wake category.
func WakeInterval(ahead, behind string) time.Duration {
	if ahead == "" || behind == "" {
		return 0
	}
	switch b := behind[0]; ahead[0] {
	case 'A':
		if b != 'A' {
			return 3 * time.Minute
		}
	case 'B', 'D':
		if b != 'A' {
			return 2 * time.Minute
		}
	case 'C':
		if b >= 'E' {
			return 2 * time.Minute
		}
	case 'E':
		if b == 'I' {
			return 2 * time.Minute
		}
	}
	return 0
}

// Departed is an aircraft that has taken off from a runway.
type Departed struct {
	Callsign   string
	CWT        string
	SRS        SRS
	RollStart  time.Time
	Airborne   bool
	Distance   float64 // feet between it and where the next one starts its roll
	CrossedEnd bool
}

// Arriving is an aircraft on final.
type Arriving struct {
	Callsign string
	Seconds  float64 // to the threshold
	Cleared  bool
}

// Runway is what a tower controller can see of a runway, for the checks.
type Runway struct {
	ID       string
	Now      time.Time
	Last     *Departed  // the last departure from it or a runway that conflicts with it
	Occupied []string   // aircraft on it other than the one concerned
	LinedUp  []string   // those of them lined up and waiting
	Arrivals []Arriving // to it or a runway that conflicts with it, nearest first
}

// rollTime is how long a departure needs to start rolling and leave the
// runway's threshold area; an arrival closer than that is in conflict.
const rollTime = 55.0

// ByCategory is when the wake intervals behind departures began to go by wake
// category, with edition CC of the order. Before that they went by weight.
var ByCategory = date(2026, 12, 24)

// WakeIntervalAt is WakeInterval as the order had it on a date.
func WakeIntervalAt(at time.Time, ahead, behind string) time.Duration {
	if !at.Before(ByCategory) || ahead == "" || behind == "" {
		return WakeInterval(ahead, behind)
	}
	switch b := behind[0]; ahead[0] {
	case 'A': // a super
		if b != 'A' {
			return 3 * time.Minute
		}
	case 'B', 'C', 'D': // a heavy
		if b != 'A' {
			return 2 * time.Minute
		}
	case 'E': // a Boeing 757
		if b >= 'H' { // small
			return 2 * time.Minute
		}
	}
	return 0
}

// CheckTakeoff returns what is wrong with clearing an aircraft for takeoff.
func CheckTakeoff(r Runway, cwt string, srs SRS) []Finding {
	var fs []Finding
	if len(r.Occupied) > 0 {
		fs = append(fs, finding("same-runway-arr", "runway %s is occupied by %s", r.ID, strings.Join(r.Occupied, ", ")))
	}
	if d := r.Last; d != nil {
		if !d.CrossedEnd && (!d.Airborne || d.Distance < DepartureDistance(d.SRS, srs)) {
			fs = append(fs, finding("same-runway-dep", "%s has not crossed the runway end and is not %.0f ft ahead", d.Callsign, DepartureDistance(d.SRS, srs)))
		}
		if w := WakeIntervalAt(r.Now, d.CWT, cwt); r.Now.Sub(d.RollStart) < w {
			fs = append(fs, finding("wake-dep", "%s, category %s, departed %.0f seconds ago; category %s waits %.0f minutes",
				d.Callsign, d.CWT, r.Now.Sub(d.RollStart).Seconds(), cwt, w.Minutes()))
		}
	}
	if len(r.Arrivals) > 0 && r.Arrivals[0].Seconds < rollTime {
		fs = append(fs, finding("same-runway-arr", "%s is %.0f seconds from the runway", r.Arrivals[0].Callsign, r.Arrivals[0].Seconds))
	}
	return fs
}

// CheckLineUp returns what is wrong with having an aircraft line up and wait.
func CheckLineUp(r Runway, trafficGiven bool) []Finding {
	var fs []Finding
	if len(r.LinedUp) > 0 {
		fs = append(fs, finding("luaw", "%s is already lined up on runway %s", strings.Join(r.LinedUp, ", "), r.ID))
	}
	for _, a := range r.Arrivals {
		if a.Cleared {
			fs = append(fs, finding("luaw", "%s is cleared to land on runway %s", a.Callsign, r.ID))
		} else if a.Seconds < 120 && !trafficGiven {
			fs = append(fs, Finding{"luaw", Advisory, fmt.Sprintf("no traffic information about %s", a.Callsign)})
		}
	}
	return fs
}

// CheckLanding returns what is wrong with a landing clearance.
func CheckLanding(r Runway, seconds float64) []Finding {
	var fs []Finding
	if len(r.LinedUp) > 0 {
		fs = append(fs, finding("landing-clearance", "%s is lined up and waiting on runway %s", strings.Join(r.LinedUp, ", "), r.ID))
	}
	if len(r.Occupied) > len(r.LinedUp) && seconds < 25 {
		fs = append(fs, finding("same-runway-arr", "runway %s is occupied by %s", r.ID, strings.Join(r.Occupied, ", ")))
	}
	return fs
}

// crossTime is how long an aircraft needs to cross a runway from a hold line.
const crossTime = 35.0

// CheckCrossing returns what is wrong with a runway crossing.
func CheckCrossing(r Runway, rolling bool) []Finding {
	var fs []Finding
	if rolling {
		fs = append(fs, finding("cross-traffic", "a departure is rolling on runway %s", r.ID))
	}
	if len(r.Arrivals) > 0 && r.Arrivals[0].Seconds < crossTime+10 {
		fs = append(fs, finding("cross-traffic", "%s is %.0f seconds from runway %s", r.Arrivals[0].Callsign, r.Arrivals[0].Seconds, r.ID))
	}
	return fs
}
