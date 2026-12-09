//go:build windows

package main

import (
	"runtime"
	"unsafe"
)

func startupNotice(message string) {
	s, title := strPtr(message), strPtr("tCamView")
	procMessageBox.Call(0, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(title)), 0x30)
	runtime.KeepAlive(s)
	runtime.KeepAlive(title)
}

// All main/worker processes hold this non-owning mutex reference so
// setup and uninstall can refuse to modify files while a viewer is running.
func holdApplicationPresence() func() {
	name := strPtr(`Local\tCamView_Active`)
	h, _, _ := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	return func() {
		if h != 0 {
			procCloseHandle.Call(h)
		}
	}
}
