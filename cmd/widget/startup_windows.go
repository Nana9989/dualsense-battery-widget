//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	modAdvapi32        = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW  = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteValW  = modAdvapi32.NewProc("RegDeleteValueW")
	procRegCloseKey    = modAdvapi32.NewProc("RegCloseKey")
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyRead         = 0x20019
	keySetValue     = 0x0002
	regSZ           = 1

	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValName = `DualSenseBatteryWidget`
)

// isStartupEnabled checks whether the widget is registered under HKCU Run.
func isStartupEnabled() bool {
	subKey, _ := syscall.UTF16PtrFromString(runKeyPath)
	valName, _ := syscall.UTF16PtrFromString(runValName)

	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return false
	}
	defer procRegCloseKey.Call(hKey)

	var typ uint32
	var cbData uint32
	r, _, _ = procRegQueryValueW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&cbData)))
	return r == 0 && cbData > 0
}

// setStartupEnabled adds or removes the widget executable from Windows user startup.
func setStartupEnabled(enable bool) error {
	subKey, err := syscall.UTF16PtrFromString(runKeyPath)
	if err != nil {
		return err
	}
	valName, err := syscall.UTF16PtrFromString(runValName)
	if err != nil {
		return err
	}

	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keySetValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(hKey)

	if !enable {
		r, _, _ = procRegDeleteValW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		if r != 0 && r != 2 { // ERROR_FILE_NOT_FOUND is OK
			return syscall.Errno(r)
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := `"` + exePath + `" --background`
	u16, err := syscall.UTF16FromString(cmd)
	if err != nil {
		return err
	}
	byteLen := uint32(len(u16) * 2)
	r, _, _ = procRegSetValueW.Call(
		hKey,
		uintptr(unsafe.Pointer(valName)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(byteLen),
	)
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}
