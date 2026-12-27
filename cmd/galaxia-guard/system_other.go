//go:build !windows && !linux

package main

import "errors"

var errSystem = errors.New("the guard works on Windows and Linux only")

func dataFolder() string               { return "galaxia-guard" }
func interactive() error               { return errSystem }
func install(string) error             { return errSystem }
func uninstall() error                 { return errSystem }
func serve(folder, field string) error { return runInForeground(folder, field) }
