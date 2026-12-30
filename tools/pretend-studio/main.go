// Command pretend-studio stands in for DogLog's doglog command, to try "Open in DogLog Studio" without Studio:
//
//	go build -o /tmp/bin/doglog ./tools/pretend-studio
//	PATH=/tmp/bin:$PATH PRETEND_STUDIO=/tmp/studio.json galaxia-camera receive ...
//
// The file has what the pretended Studio shows and everything that it was asked. On Windows call it doglog-studio.exe,
// beside a folder bin with an empty doglog.cmd that is in the PATH.
package main

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/studiolink/pretend"
	"os"
)

func main() {
	if os.Getenv(pretend.Variable) == "" {
		fmt.Fprintln(os.Stderr, "Set "+pretend.Variable+" to the file that keeps the pretended Studio")
		os.Exit(2)
	}
	os.Exit(pretend.Main())
}
