package camera

import (
	"errors"
	"golang.org/x/sys/windows"
	"strings"
	"syscall"
	"unsafe"
)

// This speaks to DirectShow, as ffmpeg does when it opens the camera, but only about the settings: it takes no picture.
var (
	deviceEnumeratorClass = windows.GUID{Data1: 0x62be5d10, Data2: 0x60eb, Data3: 0x11d0,
		Data4: [8]byte{0xbd, 0x3b, 0x00, 0xa0, 0xc9, 0x11, 0xce, 0x86}}
	createDeviceEnumerator = windows.GUID{Data1: 0x29840822, Data2: 0x5b84, Data3: 0x11d0,
		Data4: [8]byte{0xbd, 0x3b, 0x00, 0xa0, 0xc9, 0x11, 0xce, 0x86}}
	videoInputs = windows.GUID{Data1: 0x860bb310, Data2: 0x5d01, Data3: 0x11d0,
		Data4: [8]byte{0xbd, 0x3b, 0x00, 0xa0, 0xc9, 0x11, 0xce, 0x86}}
	baseFilter = windows.GUID{Data1: 0x56a86895, Data2: 0x0ad4, Data3: 0x11ce,
		Data4: [8]byte{0xb0, 0x3a, 0x00, 0x20, 0xaf, 0x0b, 0xa7, 0x70}}
	cameraControl = windows.GUID{Data1: 0xc6e13370, Data2: 0x30ac, Data3: 0x11d0,
		Data4: [8]byte{0xa1, 0x8c, 0x00, 0xa0, 0xc9, 0x11, 0x89, 0x56}}
	videoProcAmp = windows.GUID{Data1: 0xc6e13360, Data2: 0x30ac, Data3: 0x11d0,
		Data4: [8]byte{0xa1, 0x8c, 0x00, 0xa0, 0xc9, 0x11, 0x89, 0x56}}

	createInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
)

// comObject is a COM object: the first thing in it is the table of its methods.
type comObject struct{ methods *[32]uintptr }

const (
	// Places in the tables.
	queryInterface  = 0
	release         = 2
	enumeratorClass = 3 // ICreateDevEnum.CreateClassEnumerator
	enumeratorNext  = 3 // IEnumMoniker.Next
	bindToObject    = 8 // IMoniker
	displayName     = 20
	controlRange    = 3 // IAMCameraControl and IAMVideoProcAmp have the same three.
	controlSet      = 4
	controlGet      = 5

	setAutomatic = 1
	setManual    = 2
)

func (object *comObject) call(method int, arguments ...uintptr) error {
	result, _, _ := syscall.SyscallN(object.methods[method], append([]uintptr{uintptr(unsafe.Pointer(object))},
		arguments...)...)
	if result != 0 {
		// S_FALSE, which says that there is nothing more, is no success here either.
		return windows.Errno(result)
	}
	return nil
}

func (object *comObject) release() {
	if object != nil {
		_, _, _ = syscall.SyscallN(object.methods[release], uintptr(unsafe.Pointer(object)))
	}
}

func (object *comObject) as(id *windows.GUID) *comObject {
	var other *comObject
	if object.call(queryInterface, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&other))) != nil {
		return nil
	}
	return other
}

// windowsControl is one setting: which of the two interfaces has it, and its number there.
var windowsControls = []struct {
	name     string
	amp      bool
	property uintptr
}{
	{controlExposure, false, 4},
	{controlFocus, false, 6},
	{controlWhite, true, 7},
	{controlGain, true, 9},
}

type windowsCamera struct{ camera, amp *comObject }

func openCameraControls(id string) (cameraControls, error) {
	// Fails when the thread was set up in another way before, and then works all the same.
	_ = windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	filter, err := findFilter(id)
	if err != nil {
		windows.CoUninitialize()
		return nil, err
	}
	defer filter.release()
	return &windowsCamera{filter.as(&cameraControl), filter.as(&videoProcAmp)}, nil
}

// eachCamera goes through the cameras until use says that it is done. A camera's name is the one that ffmpeg gives as the
// alternative name.
func eachCamera(use func(name string, moniker *comObject) bool) error {
	var devices, cameras *comObject
	const inProcess = 1
	if result, _, _ := createInstance.Call(uintptr(unsafe.Pointer(&deviceEnumeratorClass)), 0, inProcess,
		uintptr(unsafe.Pointer(&createDeviceEnumerator)), uintptr(unsafe.Pointer(&devices))); result != 0 {
		return windows.Errno(result)
	}
	defer devices.release()
	if devices.call(enumeratorClass, uintptr(unsafe.Pointer(&videoInputs)), uintptr(unsafe.Pointer(&cameras)), 0) != nil ||
		cameras == nil {
		return nil // There are none.
	}
	defer cameras.release()
	for {
		var moniker *comObject
		if cameras.call(enumeratorNext, 1, uintptr(unsafe.Pointer(&moniker)), 0) != nil {
			return nil
		}
		var text *uint16
		name := ""
		if moniker.call(displayName, 0, 0, uintptr(unsafe.Pointer(&text))) == nil {
			name = strings.ReplaceAll(windows.UTF16PtrToString(text), ":", "_")
			windows.CoTaskMemFree(unsafe.Pointer(text))
		}
		done := use(name, moniker)
		moniker.release()
		if done {
			return nil
		}
	}
}

func findFilter(id string) (*comObject, error) {
	var filter *comObject
	err := errors.New("the camera is not there")
	if failed := eachCamera(func(name string, moniker *comObject) bool {
		if !strings.EqualFold(name, id) {
			return false
		}
		err = moniker.call(bindToObject, 0, 0, uintptr(unsafe.Pointer(&baseFilter)), uintptr(unsafe.Pointer(&filter)))
		return true
	}); failed != nil {
		return nil, failed
	}
	return filter, err
}

func (camera *windowsCamera) close() {
	camera.camera.release()
	camera.amp.release()
	windows.CoUninitialize()
}

func (camera *windowsCamera) read() Controls {
	controls := Controls{}
	for _, one := range windowsControls {
		var value, flags int32
		if object := camera.with(one.amp); object != nil && object.call(controlGet, one.property,
			uintptr(unsafe.Pointer(&value)), uintptr(unsafe.Pointer(&flags))) == nil {
			controls[one.name] = int(value)
		}
	}
	return controls
}

func (camera *windowsCamera) with(amp bool) *comObject {
	if amp {
		return camera.amp
	}
	return camera.camera
}

func (camera *windowsCamera) lock(controls Controls) error {
	var problems []error
	for _, one := range windowsControls {
		value, wanted := controls[one.name]
		if object := camera.with(one.amp); wanted && object != nil {
			if err := object.call(controlSet, one.property, uintptr(int32(value)), setManual); err != nil {
				problems = append(problems, errors.New("the camera did not keep its "+one.name+": "+err.Error()))
			}
		}
	}
	return errors.Join(problems...)
}

func (camera *windowsCamera) unlock() error {
	done := false
	for _, one := range windowsControls {
		object := camera.with(one.amp)
		if object == nil {
			continue
		}
		var least, most, step, usual, can int32
		if object.call(controlRange, one.property, uintptr(unsafe.Pointer(&least)), uintptr(unsafe.Pointer(&most)),
			uintptr(unsafe.Pointer(&step)), uintptr(unsafe.Pointer(&usual)), uintptr(unsafe.Pointer(&can))) != nil {
			continue
		}
		flags := uintptr(setManual) // Back to what it is made with, where it cannot choose.
		if can&setAutomatic != 0 {
			flags = setAutomatic
		}
		done = object.call(controlSet, one.property, uintptr(usual), flags) == nil || done
	}
	if !done {
		return errNoControls
	}
	return nil
}
