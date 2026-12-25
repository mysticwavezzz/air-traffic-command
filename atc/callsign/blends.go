package callsign

// Blend is a voice between two others. The model describes a voice by a list
// of numbers, and those halfway between two voices are a third person: other
// in timbre and melody, not only in pitch. Nobody's recording is imitated.
type Blend struct {
	Name string
	A, B string
	Mix  float32 // the share of B
}

// Blends take the places of the voices for other languages, and of two that
// are not for ordinary speech, in a copy of the model's file of voices.
var Blends = []Blend{
	{"am_01", "am_adam", "am_michael", 0.5}, {"am_02", "am_eric", "am_onyx", 0.5}, {"am_03", "am_fenrir", "am_echo", 0.45},
	{"am_04", "am_liam", "am_puck", 0.5}, {"am_05", "am_michael", "am_onyx", 0.5}, {"am_06", "am_puck", "am_eric", 0.45},
	{"am_07", "am_echo", "bm_george", 0.35}, {"am_08", "am_fenrir", "am_michael", 0.5}, {"am_09", "am_onyx", "bm_lewis", 0.35},
	{"am_10", "am_liam", "am_adam", 0.45}, {"am_11", "am_puck", "am_fenrir", 0.5}, {"am_12", "am_michael", "bm_daniel", 0.35},
	{"am_13", "am_eric", "am_liam", 0.5}, {"am_14", "am_echo", "am_michael", 0.45},
	{"bm_01", "bm_george", "bm_lewis", 0.5}, {"bm_02", "bm_daniel", "bm_fable", 0.5},
	{"af_01", "af_bella", "af_sarah", 0.5}, {"af_02", "af_heart", "af_nova", 0.5}, {"af_03", "af_kore", "af_alloy", 0.5},
	{"af_04", "af_aoede", "af_river", 0.45}, {"af_05", "af_jessica", "af_sky", 0.5}, {"af_06", "af_sarah", "bf_emma", 0.35},
	{"af_07", "af_nova", "af_kore", 0.45}, {"af_08", "af_bella", "af_aoede", 0.5}, {"af_09", "af_alloy", "bf_isabella", 0.35},
	{"bf_01", "bf_emma", "bf_isabella", 0.5}, {"bf_02", "bf_alice", "bf_lily", 0.5},
}
