//go:build !windows && !linux && !darwin

package main

import (
	"errors"
	"fmt"
	"os"
)

var errOther = errors.New("this program is for Windows, Mac and Linux. On this computer, give its adapter a second " +
	"address on the robot's network by hand, as the field's page http://10.0.100.5:8770/join says")

func dataFolder() string { return "/var/lib/galaxia-join" }

func interactive() error              { return errOther }
func add(field, station string) error { return errOther }
func change() error                   { return errOther }
func remove() error                   { return errOther }
func takeSelfOff(string) error        { return nil }

func serve(folder, field string) error { return runInForeground(folder, field) }

func tell(err error) { fmt.Fprintln(os.Stderr, "galaxia-join:", err) }
