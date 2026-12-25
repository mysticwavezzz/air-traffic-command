// Package imagery embeds the aerial photographs that the Tower Cab shows, cut
// into tiles by scripts/imagery/build.py. It is apart from the rest of the
// data so that only the program with a screen carries it.
package imagery

import "embed"

//go:embed kric korf
var FS embed.FS
