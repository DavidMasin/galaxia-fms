// Command standin is an ffmpeg and a galaxia-stream that do nothing, for field-devices/camera/test_start.ps1. Like the
// real galaxia-stream it ends when its input does.
package main

import (
	"io"
	"os"
)

func main() { _, _ = io.Copy(io.Discard, os.Stdin) }
