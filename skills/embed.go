// Package skills embeds a2h's agent skills so `a2h skills install` works
// from the binary alone. scripts/dist.sh leaves this file out of packages.
package skills

import "embed"

// FS holds the skill folders a2h ships.
//
//go:embed a2h-communicate a2h-setup
var FS embed.FS
