// installer writes the package of one kind of computer from a folder with its programs. See build.sh.
package main

import (
	"errors"
	"flag"
	"github.com/DavidMasin/galaxia-fms/update"
	"log"
	"os"
)

func main() {
	kind := flag.String("kind", "", "field-pc or ds-pc")
	version := flag.String("version", "", "the version, such as 1.2.0")
	folder := flag.String("folder", "", "the folder with the programs")
	out := flag.String("out", "", "the package to write")
	flag.Parse()
	file, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err = errors.Join(update.MakePackage(*folder, update.Kind(*kind), *version, file), file.Close()); err != nil {
		log.Fatal(err)
	}
}
