// Package docs holds the guides that Galaxia FMS shows by itself, so that they can be read at a field without internet.
package docs

import "embed"

// Handbook is the handbook for a field evening and its pictures.
//
//go:embed handbook.md images/handbook
var Handbook embed.FS
