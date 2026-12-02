package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
)

// readCan listens on every CAN interface of this computer (the CAN HAT's buses and a CANivore alike) and calls
// found for each voltage a power distribution board reports. It returns when ctx ends or the socket fails.
func readCan(ctx context.Context, found func(volts float64, from string)) error {
	socket, err := unix.Socket(unix.AF_CAN, unix.SOCK_RAW, unix.CAN_RAW)
	if err != nil {
		return fmt.Errorf("cannot open a CAN socket: %w", err)
	}
	defer unix.Close(socket)
	// A CANivore's bus can carry CAN FD frames; without this they would not be delivered.
	unix.SetsockoptInt(socket, unix.SOL_CAN_RAW, unix.CAN_RAW_FD_FRAMES, 1)
	// Wake up twice a second to see whether it is time to stop.
	unix.SetsockoptTimeval(socket, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Usec: 500000})
	// Interface 0 is every CAN interface, including ones that appear later.
	if err := unix.Bind(socket, &unix.SockaddrCAN{Ifindex: 0}); err != nil {
		return fmt.Errorf("cannot listen for CAN frames: %w", err)
	}
	// A classic frame is 16 bytes and a CAN FD frame 72: the identifier, the length, padding, then the data.
	const classicFrame, fdFrame = 16, 72
	frame := make([]byte, fdFrame)
	for ctx.Err() == nil {
		n, err := unix.Read(socket, frame)
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		if n < classicFrame {
			continue
		}
		id := binary.NativeEndian.Uint32(frame[0:4])
		if id&unix.CAN_EFF_FLAG == 0 || id&(unix.CAN_RTR_FLAG|unix.CAN_ERR_FLAG) != 0 {
			continue
		}
		length := min(int(frame[4]), n-8)
		if volts, from, ok := voltageFromFrame(id&unix.CAN_EFF_MASK, frame[8:8+length]); ok {
			found(volts, from)
		}
	}
	return nil
}
