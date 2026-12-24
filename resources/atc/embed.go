// Package atcres embeds the facility data that Air Traffic Command ships.
package atcres

import "embed"

//go:embed facilities
var FS embed.FS
