// galaxia-cameras-setup.exe is the one file that puts the camera programs on a Windows computer. It carries the
// galaxia-cameras folder of a release, asks which computer this is, and then has galaxia-camera set itself up, as
// start-receiver.bat and start-camera.bat of that folder do. See docs/cameras.md.
package main

import (
	"archive/zip"
	"embed"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/camera"
	"io"
	"io/fs"
	"log"
	"os"
	"strings"
)

//go:embed payload
var payload embed.FS

// version is the release whose camera programs are inside, set by build_setup.sh.
var version = ""

const windowTitle = "Galaxia Cameras Setup"

func main() {
	if err := setup(); err != nil {
		log.Print(err)
		if !quiet {
			showMessage(windowTitle, sentence(err.Error()))
		}
		os.Exit(1)
	}
}

// quiet installs without a window and without questions.
var quiet bool

func setup() error {
	job := &Job{Programs: programsFolder(), settings: camera.SettingsFolder()}
	computer := ""
	flag.BoolVar(&quiet, "quiet", false, "Install without a window and without questions")
	flag.StringVar(&computer, "computer", "", "With -quiet: which computer this is, "+strings.Join(computers, ", "))
	flag.Parse()
	archive, err := carried()
	if err != nil {
		return err
	}
	job.archive = archive
	if !quiet {
		return showSetup(job)
	}
	if err = job.run(choices{Computer: computer}); err != nil {
		return err
	}
	fmt.Println(job.done.Text)
	if job.done.Warning != "" {
		fmt.Println(job.done.Warning)
	}
	return nil
}

// carried is the galaxia-cameras folder inside this program.
func carried() (*zip.Reader, error) {
	file, err := payload.Open("payload/package.zip")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("this setup program was built without the camera programs: take the one from the release")
	}
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	return zip.NewReader(file.(io.ReaderAt), info.Size())
}

func sentence(text string) string {
	if text == "" {
		return ""
	}
	text = strings.ToUpper(text[:1]) + text[1:]
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}
