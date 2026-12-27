//go:build !windows

package main

import "errors"

const credentialName = "Galaxia signing key"

func keepPassword(name, password string) error {
	return errors.New("only Windows can keep the password")
}

func keptPassword(name string) string { return "" }

func forgetPassword(name string) {}
