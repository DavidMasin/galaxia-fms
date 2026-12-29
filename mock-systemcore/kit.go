// Package mocksystemcore holds the kit that makes a Raspberry Pi 5 with the SystemCore image a robot controller
// for this field (see README.md), and packs it for galaxia-sc-setup to put on an SD card.
package mocksystemcore

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"io/fs"
	"strings"
	"time"
)

//go:embed install.sh firstboot.sh galaxia-systemcore.conf ca-certificates.crt README.md sbin systemd
var files embed.FS

// FirstBoot is the script that installs the kit when a prepared card starts for the first time.
func FirstBoot() []byte {
	script, _ := files.ReadFile("firstboot.sh")
	return unixLines(script)
}

// File is one file of the kit, such as sbin/galaxia-sc-access, for the field app to put on a robot.
func File(name string) ([]byte, error) {
	content, err := files.ReadFile(name)
	return unixLines(content), err
}

// Archive packs the kit as a .tar.gz laid out the way install.sh expects, with agent, the voltage program built
// for the Pi, as bin/galaxia-sc-agent.
func Archive(agent []byte) ([]byte, error) {
	var packed bytes.Buffer
	compressor := gzip.NewWriter(&packed)
	archive := tar.NewWriter(compressor)
	add := func(name string, content []byte, mode int64) error {
		header := &tar.Header{Name: name, Mode: mode, Size: int64(len(content)), ModTime: time.Now()}
		if err := archive.WriteHeader(header); err != nil {
			return err
		}
		_, err := archive.Write(content)
		return err
	}
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		mode := int64(0o644)
		if strings.HasSuffix(path, ".sh") || strings.HasPrefix(path, "sbin/") {
			mode = 0o755
		}
		return add(path, unixLines(content), mode)
	})
	if err != nil {
		return nil, err
	}
	if err := add("bin/galaxia-sc-agent", agent, 0o755); err != nil {
		return nil, err
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	if err := compressor.Close(); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}

// A checkout on Windows can hold these files with CRLF line ends, which a shell on the Pi cannot run.
func unixLines(content []byte) []byte {
	return bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
}
