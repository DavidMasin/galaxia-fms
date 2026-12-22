package main

import (
	"bytes"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"path/filepath"
	"unsafe"
)

// The kernel's GPIO character device, version 2 of its interface (linux/gpio.h).
const (
	gpioGetChipInfo   = 0x8044b401
	gpioV2GetLine     = 0xc250b407
	gpioV2SetValues   = 0xc010b40f
	gpioFlagActiveLow = 1 << 1
	gpioFlagOutput    = 1 << 3
)

type gpioChipInfo struct {
	name  [32]byte
	label [32]byte
	lines uint32
}

type gpioLineRequest struct {
	offsets  [64]uint32
	consumer [32]byte
	// The line configuration. Its attributes (240 bytes) stay empty: an output starts out off.
	flags           uint64
	attributeCount  uint32
	configPadding   [5]uint32
	attributes      [30]uint64
	lineCount       uint32
	eventBufferSize uint32
	padding         [5]uint32
	fd              int32
}

type gpioLineValues struct {
	bits uint64
	mask uint64
}

type gpioLine struct {
	fd int
}

func gpioCall(fd int, request uintptr, argument unsafe.Pointer) error {
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, uintptr(argument)); errno != 0 {
		return errno
	}
	return nil
}

// openLamp takes a pin of the Raspberry Pi's 40-pin header, named by its GPIO number, as an output.
func openLamp(pin int, activeLow bool) (lamp, error) {
	chip, err := openHeaderChip()
	if err != nil {
		return nil, err
	}
	defer unix.Close(chip)
	request := gpioLineRequest{lineCount: 1, flags: gpioFlagOutput}
	request.offsets[0] = uint32(pin)
	copy(request.consumer[:], "galaxia-rsl")
	if activeLow {
		request.flags |= gpioFlagActiveLow
	}
	if err := gpioCall(chip, gpioV2GetLine, unsafe.Pointer(&request)); err != nil {
		if errors.Is(err, unix.EBUSY) {
			return nil, fmt.Errorf("GPIO %d is already in use by something else", pin)
		}
		return nil, fmt.Errorf("cannot use GPIO %d: %w", pin, err)
	}
	return gpioLine{fd: int(request.fd)}, nil
}

// openHeaderChip finds the GPIO chip that the header's pins are on. Its number differs between kernels, its label
// does not: pinctrl-rp1 on a Pi 5, pinctrl-bcm2711 on a Pi 4.
func openHeaderChip() (int, error) {
	paths, _ := filepath.Glob("/dev/gpiochip*")
	var lastErr error
	for _, path := range paths {
		fd, err := unix.Open(path, unix.O_RDWR|unix.O_CLOEXEC, 0)
		if err != nil {
			lastErr = err
			continue
		}
		var info gpioChipInfo
		if err := gpioCall(fd, gpioGetChipInfo, unsafe.Pointer(&info)); err == nil {
			label, _, _ := bytes.Cut(info.label[:], []byte{0})
			switch string(label) {
			case "pinctrl-rp1", "pinctrl-bcm2711":
				return fd, nil
			}
		}
		unix.Close(fd)
	}
	if lastErr != nil {
		return 0, fmt.Errorf("cannot open the Raspberry Pi's GPIO pins: %w", lastErr)
	}
	return 0, errors.New("the Raspberry Pi's GPIO pins are not here")
}

func (l gpioLine) Set(on bool) error {
	values := gpioLineValues{mask: 1}
	if on {
		values.bits = 1
	}
	return gpioCall(l.fd, gpioV2SetValues, unsafe.Pointer(&values))
}

func (l gpioLine) Close() error {
	return unix.Close(l.fd)
}
