package migrations

import "embed"

// Files contains the ordered MySQL migrations embedded in the single binary.
//
//go:embed *.sql
var Files embed.FS
