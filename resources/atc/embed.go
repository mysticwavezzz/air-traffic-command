// Package atcres embeds the facility data and the traffic counts that Air Traffic Command ships.
package atcres

import "embed"

//go:embed facilities traffic local charts
var FS embed.FS
