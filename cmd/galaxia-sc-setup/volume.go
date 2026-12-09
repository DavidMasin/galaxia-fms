package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A volume is the boot partition of a Raspberry Pi's SD card: a drive or folder of this computer when the card
// is plugged in, or the partition inside an image file.
type volume interface {
	ReadFile(name string) ([]byte, error)
	// WriteFile takes a name in the root or one folder down ("galaxia/setup.txt") and makes the folder.
	WriteFile(name string, content []byte) error
	// Number is the partition's number on the card as Linux counts them, or 0 when that is not known.
	Number() int
	Close() error
}

type folderVolume struct {
	root string
}

func (v folderVolume) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(v.root, filepath.FromSlash(name)))
}

func (v folderVolume) WriteFile(name string, content []byte) error {
	path := filepath.Join(v.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

func (v folderVolume) Number() int {
	return 0
}

func (v folderVolume) Close() error {
	return nil
}

// imageVolume is the boot partition inside an image file.
type imageVolume struct {
	file   *os.File
	fat    *fatVolume
	number int
}

func (v *imageVolume) Number() int {
	return v.number
}

func (v *imageVolume) folder(name string, make bool) (fatFolder, string, error) {
	folder, file, nested := strings.Cut(name, "/")
	if !nested {
		return v.fat.root(), name, nil
	}
	if strings.Contains(file, "/") {
		return fatFolder{}, "", fmt.Errorf("%s is more than one folder down", name)
	}
	if make {
		found, err := v.fat.makeFolder(folder)
		return found, file, err
	}
	entry, err := v.fat.find(v.fat.root(), folder)
	if err != nil {
		return fatFolder{}, "", err
	}
	if entry == nil || !entry.directory {
		return fatFolder{}, "", fmt.Errorf("%s is not on the boot partition", name)
	}
	return fatFolder{first: entry.first}, file, nil
}

func (v *imageVolume) ReadFile(name string) ([]byte, error) {
	folder, file, err := v.folder(name, false)
	if err != nil {
		return nil, err
	}
	return v.fat.read(folder, file)
}

func (v *imageVolume) WriteFile(name string, content []byte) error {
	folder, file, err := v.folder(name, true)
	if err != nil {
		return err
	}
	return v.fat.write(folder, file, content)
}

func (v *imageVolume) Close() error {
	return errors.Join(v.fat.flush(), v.file.Sync(), v.file.Close())
}
