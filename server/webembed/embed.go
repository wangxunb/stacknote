package webembed

import "embed"

// Dist contains the production frontend copied by build-release.sh.
//
//go:embed all:dist
var Dist embed.FS
