//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

const enableVirtualTerminalProcessing = 0x0004

// enableVT turns on ANSI escape processing for a console handle. Windows
// Terminal and PowerShell 7 already have it; classic conhost needs this.
// It returns false if the handle is not a console or the mode cannot be set,
// in which case gdrn prints plain text.
func enableVT(f *os.File) bool {
	k := syscall.NewLazyDLL("kernel32.dll")
	get, set := k.NewProc("GetConsoleMode"), k.NewProc("SetConsoleMode")
	var mode uint32
	if r, _, _ := get.Call(f.Fd(), uintptr(unsafe.Pointer(&mode))); r == 0 {
		return false
	}
	if mode&enableVirtualTerminalProcessing != 0 {
		return true
	}
	r, _, _ := set.Call(f.Fd(), uintptr(mode|enableVirtualTerminalProcessing))
	return r != 0
}
