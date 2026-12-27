package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"unsafe"
)

// credentialName is what the password is called in Windows' Credential Manager.
const credentialName = "Galaxia signing key"

var (
	advapi     = windows.NewLazySystemDLL("advapi32.dll")
	credWrite  = advapi.NewProc("CredWriteW")
	credRead   = advapi.NewProc("CredReadW")
	credFree   = advapi.NewProc("CredFree")
	credDelete = advapi.NewProc("CredDeleteW")
)

const (
	genericCredential = 1
	keptOnThisPc      = 2 // Never sent to the user's other computers.
)

// credential is CREDENTIALW.
type credential struct {
	flags, kind             uint32
	target, comment         *uint16
	lastWritten             windows.Filetime
	size                    uint32
	blob                    *byte
	persist, attributeCount uint32
	attributes              uintptr
	alias, user             *uint16
}

// keepPassword gives the password to Windows, which encrypts it for this user. It is kept as Windows' own programs
// write text, so that Credential Manager can show it to its owner.
func keepPassword(name, password string) error {
	target, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	user, _ := windows.UTF16PtrFromString("galaxia-sign")
	text, err := windows.UTF16FromString(password)
	if err != nil || len(text) < 2 {
		return errors.New("there is no password to keep")
	}
	kept := credential{kind: genericCredential, target: target, user: user, persist: keptOnThisPc,
		size: uint32(2 * (len(text) - 1)), blob: (*byte)(unsafe.Pointer(&text[0]))}
	if done, _, err := credWrite.Call(uintptr(unsafe.Pointer(&kept)), 0); done == 0 {
		return err
	}
	return nil
}

// keptPassword returns the password Windows keeps, or "".
func keptPassword(name string) string {
	target, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	var kept *credential
	done, _, _ := credRead.Call(uintptr(unsafe.Pointer(target)), genericCredential, 0, uintptr(unsafe.Pointer(&kept)))
	if done == 0 || kept == nil {
		return ""
	}
	defer credFree.Call(uintptr(unsafe.Pointer(kept)))
	if kept.blob == nil || kept.size < 2 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(kept.blob)), kept.size/2))
}

func forgetPassword(name string) {
	if target, err := windows.UTF16PtrFromString(name); err == nil {
		_, _, _ = credDelete.Call(uintptr(unsafe.Pointer(target)), genericCredential, 0)
	}
}
