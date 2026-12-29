// The kits' firmware, built by firmware/build.py and carried inside the program that loads it.

package kits

import (
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
)

//go:embed firmware/images
var imageFiles embed.FS

// Image is one piece of the firmware and where it goes in a board's flash. The board's settings and its password to the
// FMS lie between the pieces, so loading new firmware keeps them.
type Image struct {
	Name   string `json:"name"`
	Offset uint32 `json:"offset"`
	Size   int    `json:"size"`
	Sum    string `json:"sha256"`
	Data   []byte `json:"-"`
}

// Firmware returns the version and the pieces of the firmware for the original ESP32.
func Firmware() (version string, images []Image, err error) {
	const folder = "firmware/images/"
	data, err := imageFiles.ReadFile(folder + "images.json")
	if err != nil {
		return "", nil, err
	}
	var list struct {
		Version string  `json:"version"`
		Files   []Image `json:"files"`
	}
	if err = json.Unmarshal(data, &list); err != nil {
		return "", nil, err
	}
	for i := range list.Files {
		image := &list.Files[i]
		if image.Data, err = readImage(folder + image.Name); err != nil {
			return "", nil, err
		}
		if sum := sha256.Sum256(image.Data); hex.EncodeToString(sum[:]) != image.Sum {
			return "", nil, fmt.Errorf("the firmware in this program is damaged (%s)", image.Name)
		}
	}
	return list.Version, list.Files, nil
}

func readImage(name string) ([]byte, error) {
	if data, err := imageFiles.ReadFile(name); err == nil {
		return data, nil
	}
	packed, err := imageFiles.Open(name + ".gz")
	if err != nil {
		return nil, err
	}
	defer packed.Close()
	reader, err := gzip.NewReader(packed)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(reader)
}
