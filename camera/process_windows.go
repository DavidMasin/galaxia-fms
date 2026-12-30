package camera

import (
	"golang.org/x/sys/windows"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

const createNoWindow = 0x08000000

// HideWindow keeps a console program from opening a window of its own when this one runs without any.
func HideWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// children is what Windows ends together with this program, however it ends. An ffmpeg that is left over holds its
// camera, and nothing else can open it then.
var children = sync.OnceValue(func() windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	// Only what asks to leave does: DogLog Studio, which a person goes on using when this program starts anew.
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE |
		windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return 0
	}
	return job
})

// startChild starts a program that ends when this one does.
func startChild(command *exec.Cmd) error {
	HideWindow(command)
	if err := command.Start(); err != nil {
		return err
	}
	if job := children(); job != 0 {
		process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false,
			uint32(command.Process.Pid))
		if err == nil {
			_ = windows.AssignProcessToJobObject(job, process)
			_ = windows.CloseHandle(process)
		}
	}
	return nil
}

// cameraInterfaces is the class of everything that shows up as a camera in Windows, KSCATEGORY_VIDEO_CAMERA.
var cameraInterfaces = windows.GUID{Data1: 0xe5323777, Data2: 0xf976, Data3: 0x4f5b,
	Data4: [8]byte{0x9b, 0x55, 0xb9, 0x46, 0x99, 0xc4, 0x6e, 0x44}}

// devicesMark changes when a camera is plugged in or pulled out. It is much cheaper than Devices, which starts ffmpeg.
func devicesMark() string {
	set, err := windows.SetupDiGetClassDevsEx(&cameraInterfaces, "", 0,
		windows.DIGCF_PRESENT|windows.DIGCF_DEVICEINTERFACE, 0, "")
	if err != nil {
		return ""
	}
	defer set.Close()
	mark := ""
	for i := 0; ; i++ {
		device, err := set.EnumDeviceInfo(i)
		if err != nil {
			return mark
		}
		if id, err := set.DeviceInstanceID(device); err == nil {
			mark += id + "\n"
		}
	}
}

// stepBack lets every other program on this computer go first; what this one starts does so too.
func stepBack() { _ = windows.SetPriorityClass(windows.CurrentProcess(), windows.IDLE_PRIORITY_CLASS) }
