//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
)

var errOnlyWindows = errors.New("this program puts itself on Windows only. On this computer, give its adapter a second " +
	"address on the robot's network by hand, as the field's page http://10.0.100.5:8770/join says")

func dataFolder() string { return "/var/lib/galaxia-join" }

func interactive() error              { return errOnlyWindows }
func add(field, station string) error { return errOnlyWindows }
func change() error                   { return errOnlyWindows }
func remove() error                   { return errOnlyWindows }

func serve(folder, field string) error { return runInForeground(folder, field) }

func tell(err error) { fmt.Fprintln(os.Stderr, "galaxia-join:", err) }
