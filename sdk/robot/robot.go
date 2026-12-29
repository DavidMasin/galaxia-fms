// Package robot holds the library for robot code (docs/programming.md), so that a program of the field can hand it out.
package robot

import (
	"embed"
	"io/fs"
)

//go:embed java/galaxia/Field.java java/galaxia-build.gradle python/galaxia_field.py
var files embed.FS

// Files are what a robot project takes: java/galaxia/Field.java, java/galaxia-build.gradle and python/galaxia_field.py.
func Files() fs.FS { return files }
