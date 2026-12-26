// Package secrets says where Galaxia's programs keep what nobody else may read, such as a token or a certificate's key.
// It is a folder of the user of this computer and not Galaxia's own, which the field app can share on the network.
package secrets

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Base replaces the user's folder in tests.
var Base string

// Folder returns the folder, and makes it if it is not there. What it holds is for the same user only.
func Folder() (string, error) {
	base := Base
	if base == "" {
		var err error
		if runtime.GOOS == "windows" {
			// %LOCALAPPDATA%, which only this user and the computer's administrators can open.
			base, err = os.UserCacheDir()
			base = filepath.Join(base, "Galaxia")
		} else {
			base, err = os.UserConfigDir()
			base = filepath.Join(base, "galaxia")
		}
		if err != nil {
			return "", err
		}
	}
	folder := filepath.Join(base, "private")
	return folder, os.MkdirAll(folder, 0o700)
}

// FieldAppTokenPath is the file with the API token the FMS leaves for the field app. fmsFolder is where the FMS keeps
// its database: the real field and the simulated one may both be on a computer, each with its own.
func FieldAppTokenPath(fmsFolder string) (string, error) {
	folder, err := Folder()
	if err != nil {
		return "", err
	}
	if fmsFolder, err = filepath.Abs(fmsFolder); err != nil {
		return "", err
	}
	// The two programs may have been started by different spellings of the same folder.
	if real, err := filepath.EvalSymlinks(fmsFolder); err == nil {
		fmsFolder = real
	}
	if runtime.GOOS == "windows" {
		fmsFolder = strings.ToLower(fmsFolder)
	}
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(fmsFolder))
	return filepath.Join(folder, fmt.Sprintf("field-app-%016x.token", hash.Sum64())), nil
}

// Write replaces a file in the folder, readable by this user only.
func Write(path string, data []byte) error {
	// Written anew, so that its permissions are these and not those of an older file.
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// shareHolding returns the name of the share whose folder holds the path, or "". shares are folders by the name they
// are shared as.
func shareHolding(shares map[string]string, path string) string {
	normal := func(path string) string {
		return strings.TrimRight(strings.ToLower(strings.ReplaceAll(path, "/", `\`)), `\`) + `\`
	}
	found := ""
	for name, folder := range shares {
		if folder != "" && strings.HasPrefix(normal(path), normal(folder)) && (found == "" || name < found) {
			found = name
		}
	}
	return found
}
