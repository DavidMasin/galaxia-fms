package camera

import (
	"errors"
	"golang.org/x/sys/unix"
	"unsafe"
)

// The numbers are from linux/v4l2-controls.h and linux/videodev2.h.
const (
	getControl = 0xc008561b // VIDIOC_G_CTRL
	setControl = 0xc008561c // VIDIOC_S_CTRL
)

// linuxControl is one setting, and the switch that lets the camera choose it.
type linuxControl struct {
	name       string
	value      uint32
	automatic  uint32
	on, manual int32
}

// The switch comes before the value: a camera refuses a value that it chooses itself.
var linuxControls = []linuxControl{
	{controlExposure, 0x009a0902, 0x009a0901, 3, 1}, // Aperture priority: webcams have no other way of choosing.
	{controlFocus, 0x009a090a, 0x009a090c, 1, 0},
	{controlWhite, 0x0098091a, 0x0098090c, 1, 0},
	{controlGain, 0x00980913, 0, 0, 0}, // It goes with the exposure.
}

type linuxCamera int

func openCameraControls(id string) (cameraControls, error) {
	file, err := unix.Open(id, unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	return linuxCamera(file), err
}

func (camera linuxCamera) close() { _ = unix.Close(int(camera)) }

func (camera linuxCamera) call(request uint, id uint32, value int32) (int32, error) {
	control := struct {
		id    uint32
		value int32
	}{id, value}
	_, _, failed := unix.Syscall(unix.SYS_IOCTL, uintptr(camera), uintptr(request), uintptr(unsafe.Pointer(&control)))
	if failed != 0 {
		return 0, failed
	}
	return control.value, nil
}

func (camera linuxCamera) read() Controls {
	controls := Controls{}
	for _, one := range linuxControls {
		if value, err := camera.call(getControl, one.value, 0); err == nil {
			controls[one.name] = int(value)
		}
	}
	return controls
}

func (camera linuxCamera) lock(controls Controls) error {
	var problems []error
	for _, one := range linuxControls {
		value, wanted := controls[one.name]
		if !wanted {
			continue
		}
		if one.automatic != 0 {
			// One without the switch has nothing to turn off.
			_, _ = camera.call(setControl, one.automatic, one.manual)
		}
		if _, err := camera.call(setControl, one.value, int32(value)); err != nil {
			problems = append(problems, errors.New("the camera did not keep its "+one.name+": "+err.Error()))
		}
	}
	return errors.Join(problems...)
}

func (camera linuxCamera) unlock() error {
	done := false
	for _, one := range linuxControls {
		if one.automatic != 0 {
			_, err := camera.call(setControl, one.automatic, one.on)
			done = done || err == nil
		}
	}
	if !done {
		return errNoControls
	}
	return nil
}
