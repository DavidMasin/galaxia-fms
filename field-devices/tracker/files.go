// Package tracker holds the program that follows robots and balls on the field, and its 3D page. The camera program has
// it inside, puts it on the computer and runs it; see camera/tracker.go and README.md here.
package tracker

import "embed"

// Program is what the camera program puts on the computer: Python, the libraries it needs, and the games.
//
//go:embed field_tracker.py requirements.txt games
var Program embed.FS

// Web is the page.
//
//go:embed web
var Web embed.FS
