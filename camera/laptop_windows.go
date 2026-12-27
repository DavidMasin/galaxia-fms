package camera

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var getSystemPowerStatus = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

func hasBattery() bool {
	var status struct {
		acLine, batteryFlag, percent, saver uint8
		seconds, fullSeconds                uint32
	}
	if ok, _, _ := getSystemPowerStatus.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return false
	}
	const noBattery, unknown = 128, 255
	return status.batteryFlag != unknown && status.batteryFlag&noBattery == 0
}
