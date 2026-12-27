// galaxia-setup installs Galaxia's programs on a Windows computer, and then stays there to start the version in use, to
// change it for the Update button, and to uninstall. Built with a package inside (see payload/README.md) it is the
// setup program that people download: galaxia-field-setup.exe for the field computer, galaxia-ds-setup.exe for a
// driver station computer. See docs/installing.md, and package update for how an installation looks.
package main

import (
	"archive/zip"
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/update"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

//go:embed payload
var payload embed.FS

const windowTitle = "Galaxia Setup"

// goBackTitle is in the Start menu for the day when the program with the Go back button does not start.
const goBackTitle = "Galaxia - go back to the version before"

// atSignIn is how Windows starts it for the user who signs in.
const atSignIn = "-at-sign-in"

func main() {
	arguments := os.Args[1:]
	command := ""
	if len(arguments) > 0 && arguments[0] != "" && arguments[0][0] != '-' {
		command, arguments = arguments[0], arguments[1:]
	}
	var err error
	switch command {
	case "":
		err = setup(arguments)
	case "start":
		err = start(arguments)
	case "switch":
		err = change()
	case "back":
		err = back(len(arguments) > 0 && arguments[0] == "-quiet")
	case "uninstall":
		err = uninstall(len(arguments) > 0 && arguments[0] == "-quiet")
	default:
		err = fmt.Errorf("there is no command %q", command)
	}
	if err != nil {
		log.Print(err)
		fmt.Fprintln(os.Stderr, err)
		if !quiet {
			showMessage(windowTitle, sentence(err.Error()), true)
		}
		os.Exit(1)
	}
}

// quiet keeps message boxes away, for an installation without questions.
var quiet bool

// here is the installation this program is the galaxia-setup of.
func here() (*update.Installation, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	installation, err := update.Open(filepath.Dir(exe))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("Galaxia is not installed in this folder: run the setup program from the release")
	}
	return installation, err
}

// start starts a program of the version in use: "start field", "start fms" or "start ds".
func start(arguments []string) error {
	installation, err := here()
	if err != nil {
		return err
	}
	name, rest := installation.Kind.App(), arguments
	if len(rest) > 0 {
		name, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 && rest[0] == atSignIn {
		rest = rest[1:]
		if name == "field" && installation.StartFms {
			rest = append(rest, "-with-fms")
		}
	}
	if _, err = installation.Start(name, rest...); err != nil {
		return fmt.Errorf("Galaxia does not start: %w. Run the setup program of this version again, which repairs it, or "+
			"use \"%s\" in the Start menu. Your settings and data stay", err, goBackTitle)
	}
	return nil
}

// change carries out the change of version that the Update button prepared.
func change() error {
	installation, err := here()
	if err != nil {
		return err
	}
	desktop.StartLog(filepath.Join(installation.Root(), "switch.log"))
	plan, err := installation.ReadPlan()
	if err != nil {
		return fmt.Errorf("there is no change of version to make: %w", err)
	}
	if err = openFirewall(installation, plan.To); err != nil {
		log.Print(err) // Windows then asks, as it does without a rule.
	}
	result := installation.Switch(plan)
	if err = openFirewall(installation, ""); err != nil {
		log.Print(err)
	}
	if result.Ok || len(plan.Programs) > 0 && plan.Programs[len(plan.Programs)-1].Answers() {
		return nil // The program is back and tells it itself.
	}
	return errors.New(result.Message)
}

// back goes back to the version before, for when the program with the button for it does not start any more.
func back(withoutQuestions bool) error {
	quiet = withoutQuestions
	installation, err := here()
	if err != nil {
		return err
	}
	if installation.Previous == "" {
		return fmt.Errorf("there is no earlier version on this computer: %s is the first", installation.Current)
	}
	if installation.Kind == update.FieldPc && !quiet {
		if started, err := asAdministrator([]string{"back"}); started || err != nil {
			return err
		}
	}
	job := &Job{release: &update.Release{Kind: installation.Kind}}
	if open := job.open(); len(open) > 0 {
		return fmt.Errorf("%s runs now: press Go back there, under Version and updates, or close it first",
			strings.Join(open, " and "))
	}
	if !quiet && !ask(windowTitle, fmt.Sprintf("Go back from Galaxia %s to %s?\n\nSettings and data stay as they are "+
		"now, and a copy of them is made first.", installation.Current, installation.Previous)) {
		return nil
	}
	desktop.StartLog(filepath.Join(installation.Root(), "switch.log"))
	if result := installation.Switch(update.Plan{To: installation.Previous}); !result.Ok {
		return errors.New(result.Message)
	}
	if quiet {
		return nil
	}
	return start(nil)
}

// carried is the package inside this program, or nil.
func carried() (*zip.Reader, error) {
	data, err := payload.ReadFile("payload/package.zip")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return zip.NewReader(bytes.NewReader(data), int64(len(data)))
}

func setup(arguments []string) error {
	archive, err := carried()
	if err != nil {
		return err
	}
	if archive == nil {
		return start(nil) // The installed one, double-clicked.
	}
	release, err := update.ReadPackage(archive)
	if err != nil {
		return err
	}
	job := newJob(archive, release)
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	flags.BoolVar(&quiet, "quiet", false, "Install without a window and without questions")
	flags.StringVar(&job.Root, "root", job.Root, "The folder for the programs")
	flags.StringVar(&job.Data, "data", job.Data, "The folder for settings and data")
	flags.StringVar(&job.From, "from", "", "A folder to take settings and data along from")
	flags.BoolVar(&job.AtSignIn, "at-sign-in", true, "Start when somebody signs in to Windows")
	flags.BoolVar(&job.StartFms, "start-fms", true, "Then start Galaxia FMS too, if the field is in FMS mode")
	flags.BoolVar(&job.Open, "open", true, "Start the program after installing")
	flags.StringVar(&job.user, "user", job.user, "The Windows user it is for, as a security identifier")
	flags.StringVar(&job.home, "home", job.home, "That user's folder, where older copies are looked for")
	if err = flags.Parse(arguments); err != nil {
		quiet = true // Said on the command line already.
		return err
	}
	if !validUser(job.user) || !filepath.IsAbs(job.Root) || !filepath.IsAbs(job.Data) {
		return errors.New("the user or a folder does not read")
	}
	if release.Kind == update.FieldPc {
		again := append(arguments, "-user="+job.user, "-home="+job.home)
		if started, err := asAdministrator(again); started || err != nil {
			return err
		}
	}
	if quiet {
		if err = job.run(); err == nil {
			fmt.Println(job.outcome())
		}
		return err
	}
	return showSetup(job)
}
