// Galaxia Sign makes the key that Galaxia's releases are signed with, and signs a release. It runs on the computer of
// the one person who releases, and the key never leaves it: that is what makes the signature worth more than access to
// the GitHub account.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/update"
	"golang.org/x/term"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const shortestPassword = 10

func main() {
	home, _ := os.UserHomeDir()
	path := flag.String("key", filepath.Join(home, "Galaxia signing", "galaxia-signing-key.json"), "The key's file")
	tag := flag.String("release", "", "The release to sign, such as v1.2.0; the newest one if left out")
	keep := flag.Bool("keep-password", false, "Make the key with a password that Windows makes up and keeps, for "+
		"whoever is signed in to Windows as you")
	flag.Parse()
	err := run(*path, *tag, home, *keep)
	if err != nil {
		fmt.Printf("\nNot done: %v.\n", err)
	}
	fmt.Print("\nPress Enter to close.")
	_, _ = input.ReadString('\n')
	if err != nil {
		os.Exit(1)
	}
}

var input = bufio.NewReader(os.Stdin)

func ask(question string) (string, error) {
	fmt.Print(question)
	text, err := input.ReadString('\n')
	return strings.TrimSpace(text), err
}

// askPassword reads a password without showing it.
func askPassword(question string) (string, error) {
	fmt.Print(question)
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	return string(password), err
}

func run(path, tag, home string, keep bool) error {
	key, err := readKey(path)
	if errors.Is(err, os.ErrNotExist) {
		if keep {
			return firstTimeKept(path, credentialName)
		}
		return firstTime(path)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Your key: %s\nIts public half: %s\n\n", path, publicText(key.Public))
	known := false
	for _, one := range update.SigningKeys() {
		known = known || bytes.Equal(one, key.Public)
	}
	if !known {
		fmt.Print("This copy of galaxia-sign was built before your key was added to Galaxia. That is fine if you " +
			"added it since.\n\n")
	}
	fmt.Println("Looking at the release on GitHub...")
	found, err := findRelease(tag)
	if err != nil {
		return err
	}
	const day = "2 January 2006, 15:04"
	made := found.made
	fmt.Printf("\nRelease:   %s\nPublished: %s\nPage:      %s\n\nMade from: %s\nLast change: %s\nBy:        %s, %s\n"+
		"Look at it: %s\n\n", printable(found.Tag), found.Published.Local().Format(day), printable(found.Page),
		printable(made.Sha[:12]), made.title(), printable(made.Commit.Committer.Name),
		made.Commit.Committer.Date.Local().Format(day), printable(made.Page))
	fmt.Print("Sign it only if you made this release yourself and know this last change. Every computer with Galaxia " +
		"will trust it. If something is new to you, stop here and ask.\n\n")
	typed, err := ask("Type its version to go on (" + found.Tag + "): ")
	if err != nil || typed != found.Tag {
		return errors.New("the version was not typed, so nothing was signed")
	}
	private, err := key.open(keptPassword(credentialName))
	if err != nil {
		// Windows keeps none, or that of another key.
		password, err := askPassword("Password of your key: ")
		if err != nil {
			return err
		}
		if private, err = key.open(password); err != nil {
			return err
		}
	}
	folder := filepath.Join(home, "Downloads")
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		folder = home
	}
	file := filepath.Join(folder, update.SignatureFile)
	if err = os.WriteFile(file, update.Sign(private, found.checksums), 0o644); err != nil {
		return err
	}
	edit := "https://github.com/" + repository + "/releases/edit/" + found.Tag
	fmt.Printf("\nSigned. One step is left:\n  1. On the page that opens now, drag this file to the box for files:\n"+
		"     %s\n  2. Press Update release.\n\nThe page: %s\n", file, edit)
	if runtime.GOOS == "windows" {
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", edit).Start()
		_ = exec.Command("explorer", "/select,", file).Start()
	}
	return nil
}

// firstTimeKept makes a key with nothing to type: the password is made up here and given to Windows, and never shown.
func firstTimeKept(path, name string) error {
	if keptPassword(name) != "" {
		return fmt.Errorf("Windows keeps the password of another key already, under %q in Credential Manager: put "+
			"that key back instead of making a new one", name)
	}
	if err := keepPassword(name, rand.Text()); err != nil {
		return fmt.Errorf("Windows did not keep the password: %w", err)
	}
	// Read back, as the key is lost with a password that was not kept.
	password := keptPassword(name)
	if len(password) < shortestPassword {
		return errors.New("Windows did not keep the password")
	}
	public, err := makeKey(path, password)
	if err != nil {
		forgetPassword(name)
		return err
	}
	fmt.Printf("The signing key is ready: %s\n\nIts password is in Windows' Credential Manager, under Windows "+
		"Credentials, %q. It was not shown here.\n\nThe public line, which is not a secret:\n\n     %s\n", path, name,
		publicText(public))
	return nil
}

func firstTime(path string) error {
	fmt.Printf("There is no signing key here yet, so one is made now. It goes to\n  %s\n\n", path)
	fmt.Print("If you made one before, close this window and put your copy of it there instead.\n\n")
	password, err := askPassword(fmt.Sprintf("Choose a password for it (at least %d characters): ", shortestPassword))
	if err != nil {
		return err
	}
	if len([]rune(password)) < shortestPassword {
		return errors.New("the password is too short; start again")
	}
	again, err := askPassword("The same password again: ")
	if err != nil {
		return err
	}
	if again != password {
		return errors.New("the two passwords differ; start again")
	}
	public, err := makeKey(path, password)
	if err != nil {
		return err
	}
	fmt.Printf("\nYour key is ready.\n\n  1. Copy the file to a thumb drive that you keep:\n     %s\n"+
		"  2. Keep the password in a safe place. Nobody can recover it.\n"+
		"  3. Send Claude this line. It is the public half, so it is not a secret:\n\n     %s\n\n"+
		"Never send anyone the file or the password, and do not put them on GitHub.\n", path, publicText(public))
	return nil
}
