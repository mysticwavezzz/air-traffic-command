package world

// airlineNames are the names of the airlines in VICE's list that fly here. In
// the news they are written out; on the radio and on strips they are codes.
var airlineNames = map[string]string{
	"AAL": "American Airlines",
	"AAY": "Allegiant Air",
	"ABX": "ABX Air",
	"AFR": "Air France",
	"ASA": "Alaska Airlines",
	"ASH": "Mesa Airlines",
	"ATN": "Air Transport International",
	"AWI": "Air Wisconsin",
	"BAW": "British Airways",
	"CCA": "Air China",
	"CNS": "Cobalt Air",
	"CPZ": "Compass Airlines",
	"CSB": "21-Air",
	"CXK": "ATP Flight School",
	"DAL": "Delta Air Lines",
	"DLH": "Deutsche Lufthansa",
	"EDV": "Endeavor Air",
	"EIN": "Aer Lingus",
	"EJA": "NetJets",
	"ENY": "Envoy Air",
	"FDX": "FedEx Express",
	"FFT": "Frontier Airlines",
	"GJS": "GoJet Airlines",
	"GTI": "Atlas Air",
	"ICE": "Icelandair",
	"JBU": "JetBlue",
	"JIA": "PSA Airlines",
	"JRE": "FlyExclusive",
	"JZA": "Jazz Aviation",
	"KAP": "Cape Air",
	"KLM": "Koninklijke Luchtvaart Maatschappij",
	"LXJ": "Flexjet",
	"MXY": "Breeze Airways",
	"NKS": "Spirit Airlines",
	"PDT": "Piedmont Airlines",
	"POE": "Porter Airlines",
	"QTR": "Qatar Airways",
	"QXE": "Horizon Air",
	"RPA": "Republic Airlines",
	"SCX": "Sun Country Airlines",
	"SIL": "Silver Airways",
	"SKW": "SkyWest",
	"SWA": "Southwest Airlines",
	"TAP": "TAP Portugal",
	"THY": "Turkish Airlines",
	"TWY": "Solarius Aviation",
	"UAL": "United Airlines",
	"UCA": "CommuteAir",
	"UPS": "UPS Airlines",
	"VIR": "Virgin Atlantic Airways",
	"VJA": "JETSELECT DBA VISTA AMERICA",
	"VOI": "Volaris",
	"VTE": "Contour Airlines",
	"WUP": "Wheels up Private Jets",
}

func airlineName(code string) string {
	if n := airlineNames[code]; n != "" {
		return n
	}
	return code
}
