//go:build linux || darwin

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/join"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// On a Mac and on Linux the program is started in a terminal, and says there what it does. What differs between the two is
// in service_linux.go and service_darwin.go.

const page = "http://" + join.PageAddress + "/"

func serve(folder, field string) error { return runInForeground(folder, field) }

func tell(err error) { fmt.Fprintln(os.Stderr, "Galaxia Join: "+err.Error()+".") }

func say(text string) { fmt.Println(text) }

func isRoot() bool { return os.Geteuid() == 0 }

// asRoot starts this program again as root, for which the system asks for the password in this terminal.
func asRoot(arguments ...string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	command := exec.Command("sudo", append([]string{"--", self}, arguments...)...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	var ended *exec.ExitError
	if err = command.Run(); errors.As(err, &ended) {
		return errors.New("that did not work. This program needs an administrator's password, since it gives this computer " +
			"an address on the robot's network")
	} else if err != nil {
		return fmt.Errorf("start this again as root: %w", err)
	}
	return nil
}

func installed() bool {
	_, err := os.Stat(programPath())
	return err == nil
}

// interactive is what somebody gets who types the program's name. The page is opened from here and not by root's part.
func interactive() error {
	self, _ := os.Executable()
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	if self != programPath() || !pageAnswers() {
		if installed() {
			say("Galaxia Join is on this computer already. This copy takes its place, and you compare the code again.")
		} else {
			say("This puts Galaxia Join on this computer. It gives the computer an address on the robot's network while it is " +
				"at the field, and nothing else. It asks for your password.")
		}
		if err := asRoot("add"); err != nil {
			return err
		}
	}
	if !waitForPage(20 * time.Second) {
		return errors.New("it did not start on this computer: " + whereItSays)
	}
	status := look()
	for try := 0; try < 8 && status.Code == "" && status.Problem == ""; try++ {
		time.Sleep(500 * time.Millisecond)
		status = look()
	}
	switch {
	case status.State == join.In && status.Confirmed:
		say("This computer was let in.")
	case status.Code != "":
		say("This computer's code is " + status.Code + ". Read it to whoever runs the field. When they see the same one and " +
			"let this computer in, press \"Yes, the same code\" on the page.")
	case status.Problem != "":
		say(status.Problem)
	}
	say("Its page: " + page + "\nTo take it off this computer, press \"Take it off this computer\" there.")
	openPage()
	return nil
}

func look() (status join.Status) {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	if response, err := client.Get(page + "api/status"); err == nil {
		defer response.Body.Close()
		_ = json.NewDecoder(response.Body).Decode(&status)
	}
	return status
}

func change() error { return interactive() }

func add(field, station string) error {
	if !isRoot() {
		arguments := []string{"add"}
		if field != "" {
			arguments = append(arguments, "-field", field)
		}
		if station != "" {
			arguments = append(arguments, "-station", station)
		}
		return asRoot(arguments...)
	}
	if err := serviceFits(); err != nil {
		return err
	}
	if err := stopService(); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if self != programPath() {
		if err = copyProgram(self, programPath()); err != nil {
			return err
		}
	}
	// Its key is in here, for root alone.
	if err = os.MkdirAll(dataFolder(), 0o700); err == nil {
		err = os.Chmod(dataFolder(), 0o700)
	}
	if err != nil {
		return err
	}
	if err = join.Prepare(dataFolder(), field, station); err != nil {
		return err
	}
	return startService()
}

func remove() error {
	if !isRoot() {
		return asRoot("remove")
	}
	if err := stopService(); err != nil {
		return err
	}
	if _, missing := os.Stat(dataFolder()); missing == nil {
		// It gives the address back when it stops, but not when it was ended by force.
		if err := join.Clear(dataFolder(), join.NewAddresses()); err != nil {
			return err
		}
	}
	if err := errors.Join(forgetService(), removeFiles()); err != nil {
		return err
	}
	say("Galaxia Join is gone from this computer.")
	return nil
}

func removeFiles() error {
	return errors.Join(os.RemoveAll(dataFolder()), os.RemoveAll(programPath()), removeFolders())
}

// takeSelfOff is for the service itself, whose page was asked for it. A program that runs can be deleted here. One that was
// started by hand, from another folder, leaves everything alone.
func takeSelfOff(folder string) error {
	if folder != dataFolder() || !installed() {
		return nil
	}
	if err := removeFiles(); err != nil {
		return err
	}
	return forgetService()
}

// copyProgram puts the program beside its old place first, since one that runs cannot be written over.
func copyProgram(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	if err = errors.Join(err, target.Close(), os.Chmod(to+".new", 0o755)); err != nil {
		return err
	}
	return os.Rename(to+".new", to)
}

func run(name string, arguments ...string) error {
	output, err := exec.Command(name, arguments...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %s (%w)", name, strings.Join(arguments, " "),
			strings.Join(strings.Fields(string(output)), " "), err)
	}
	return nil
}
