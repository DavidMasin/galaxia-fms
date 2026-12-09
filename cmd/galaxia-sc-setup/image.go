package main

import (
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"github.com/ulikunitz/xz"
	"io"
	"os"
	"strings"
)

// copyImage writes the disk image in source to target, unpacking a .xz, .gz or .zip on the way. The source is
// never changed.
func copyImage(source string, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	var image io.Reader = in
	switch lower := strings.ToLower(source); {
	case strings.HasSuffix(lower, ".xz"):
		if image, err = xz.NewReader(in); err != nil {
			return fmt.Errorf("%s does not unpack: %w", source, err)
		}
	case strings.HasSuffix(lower, ".gz"):
		if image, err = gzip.NewReader(in); err != nil {
			return fmt.Errorf("%s does not unpack: %w", source, err)
		}
	case strings.HasSuffix(lower, ".zip"):
		archive, err := zip.OpenReader(source)
		if err != nil {
			return fmt.Errorf("%s does not unpack: %w", source, err)
		}
		defer archive.Close()
		// The image is the big file in there.
		var biggest *zip.File
		for _, file := range archive.File {
			if biggest == nil || file.UncompressedSize64 > biggest.UncompressedSize64 {
				biggest = file
			}
		}
		if biggest == nil {
			return fmt.Errorf("%s is empty", source)
		}
		inside, err := biggest.Open()
		if err != nil {
			return err
		}
		defer inside.Close()
		image = inside
	}
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, image); err != nil {
		out.Close()
		os.Remove(target)
		return fmt.Errorf("copying the image: %w", err)
	}
	return out.Close()
}

// A partition of a disk image: its number as Linux counts them (0 for an image that is one bare volume) and
// where it starts, in bytes.
type partition struct {
	number int
	start  int64
}

// partitions lists the primary partitions of a disk image from its partition table. The image itself comes
// first, for one that is a bare volume.
func partitions(image io.ReaderAt) []partition {
	starts := []partition{{0, 0}}
	first := make([]byte, 512)
	if _, err := image.ReadAt(first, 0); err != nil || first[510] != 0x55 || first[511] != 0xaa {
		return starts
	}
	protective := false
	for i := 0; i < 4; i++ {
		entry := first[446+16*i:]
		kind, start := entry[4], int64(le.Uint32(entry[8:]))
		if kind == 0xee {
			protective = true
		} else if kind != 0 && start > 0 {
			starts = append(starts, partition{i + 1, start * 512})
		}
	}
	if !protective {
		return starts
	}
	// A GPT disk: the real table follows, with sectors of 512 or 4096 bytes.
	for _, sector := range []int64{512, 4096} {
		header := make([]byte, 92)
		if _, err := image.ReadAt(header, sector); err != nil || string(header[:8]) != "EFI PART" {
			continue
		}
		at := int64(le.Uint64(header[72:])) * sector
		count, size := int64(le.Uint32(header[80:])), int64(le.Uint32(header[84:]))
		if size < 128 || size > 4096 || count > 256 {
			continue
		}
		for i := int64(0); i < count; i++ {
			entry := make([]byte, size)
			if _, err := image.ReadAt(entry, at+i*size); err != nil {
				break
			}
			if start := int64(le.Uint64(entry[32:])); start > 0 {
				starts = append(starts, partition{int(i) + 1, start * sector})
			}
		}
	}
	return starts
}

// openImage opens the boot partition of a disk image for changing: the FAT partition that holds cmdline.txt.
func openImage(path string) (*imageVolume, error) {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range partitions(file) {
		fat, err := openFat(file, part.start)
		if err != nil {
			continue
		}
		// An image with two systems to switch between has a boot partition for each, and the first is the one
		// a new card starts from.
		if entry, err := fat.find(fat.root(), "cmdline.txt"); err == nil && entry != nil {
			return &imageVolume{file: file, fat: fat, number: part.number}, nil
		}
	}
	file.Close()
	return nil, errors.New("no Raspberry Pi boot partition in this image: none of its partitions is a FAT volume " +
		"with cmdline.txt")
}
