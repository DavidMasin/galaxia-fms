package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"unsafe"
)

// An sdCard is a disk this computer can write a card image to: an SD card in a reader, or a USB drive.
type sdCard struct {
	// What the disk is called to the operating system: the disk's number on Windows, its device elsewhere.
	id      string
	model   string
	size    int64
	letters string
}

func (d sdCard) String() string {
	text := fmt.Sprintf("%s (%.1f GB)", d.model, float64(d.size)/1e9)
	if d.letters != "" {
		text += ", drive " + d.letters
	}
	return text
}

// The first part of the image holds the partition table. It is written last, so that the computer finds no
// partitions on the card, and mounts none, while the rest is written.
const (
	flashChunk = 4 << 20
	flashHead  = 1 << 20
)

// alignedBuffer returns a buffer that starts on a 4096 byte boundary, which writing straight to a disk needs.
func alignedBuffer(size int) []byte {
	raw := make([]byte, size+4096)
	offset := int((4096 - uintptr(unsafe.Pointer(&raw[0]))%4096) % 4096)
	return raw[offset : offset+size]
}

// writeImage writes the image file to the disk, which is open for reading and writing, and reads it back to
// see that every byte arrived.
func writeImage(target *os.File, imagePath string) error {
	image, err := os.Open(imagePath)
	if err != nil {
		return err
	}
	defer image.Close()
	info, err := image.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	buffer := alignedBuffer(flashChunk)
	// The tail of the image that does not fill a sector is written as a whole sector, padded with zeros.
	piece := func(at int64, length int64) ([]byte, error) {
		block := buffer[:(length+511)/512*512]
		clear(block)
		_, err := image.ReadAt(block[:length], at)
		if err == io.EOF {
			err = nil
		}
		return block, err
	}

	fmt.Println("Writing the card ...")
	shown := int64(-1)
	write := func(at int64, length int64) error {
		block, err := piece(at, length)
		if err != nil {
			return err
		}
		if _, err := target.WriteAt(block, at); err != nil {
			return fmt.Errorf("writing the card at %d MB: %w", at>>20, err)
		}
		if percent := (at + length) * 100 / size; percent != shown {
			shown = percent
			fmt.Printf("\r  %d%%", percent)
		}
		return nil
	}
	for at := int64(flashHead); at < size; at += flashChunk {
		if err := write(at, min(flashChunk, size-at)); err != nil {
			return err
		}
	}
	if err := write(0, min(flashHead, size)); err != nil {
		return err
	}
	fmt.Println()
	if err := target.Sync(); err != nil {
		return fmt.Errorf("finishing the write: %w", err)
	}

	fmt.Println("Checking what was written ...")
	written := alignedBuffer(flashChunk)
	shown = -1
	for at := int64(0); at < size; at += flashChunk {
		length := min(flashChunk, size-at)
		block, err := piece(at, length)
		if err != nil {
			return err
		}
		back := written[:len(block)]
		if _, err := target.ReadAt(back, at); err != nil && err != io.EOF {
			return fmt.Errorf("reading the card back at %d MB: %w", at>>20, err)
		}
		if !bytes.Equal(block[:length], back[:length]) {
			return errors.New("the card does not hold what was written to it at " + fmt.Sprint(at>>20) +
				" MB: the card or the reader is faulty, try another card")
		}
		if percent := (at + length) * 100 / size; percent != shown {
			shown = percent
			fmt.Printf("\r  %d%%", percent)
		}
	}
	fmt.Println()
	return nil
}
