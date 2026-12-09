//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const synchronizeAccess = 0x00100000

var procOpenMutexW = kernel32.NewProc("OpenMutexW")

// Reserved objects are intentionally owned by the camera worker's locked OS
// thread. No CGO or device-driver-specific API is needed. The object vanishes
// automatically if the owning process terminates unexpectedly.
type cameraReservation struct {
	key    string
	handle uintptr
}

func (r *cameraReservation) release() {
	if r.handle != 0 {
		procReleaseMutex.Call(r.handle)
		procCloseHandle.Call(r.handle)
		r.handle = 0
		r.key = ""
	}
}

func isCameraReservedByOther(device cameraSource, own *cameraReservation) bool {
	key := cameraReservationName(device)
	if own != nil && own.handle != 0 && own.key == key {
		return false
	}
	name := strPtr(key)
	h, _, _ := procOpenMutexW.Call(synchronizeAccess, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if h == 0 {
		return false
	}
	procCloseHandle.Call(h)
	return true
}

// claimCameraReservation is best-effort. If another viewer already reserves
// this source, it is still possible to open it explicitly (or as a last-resort
// automatic fallback) for drivers such as OBS that support multiple consumers.
func claimCameraReservation(device cameraSource) (reservation cameraReservation, busy bool, err error) {
	key := cameraReservationName(device)
	name := strPtr(key)
	h, _, lastErr := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if h == 0 {
		return cameraReservation{}, false, fmt.Errorf("CreateMutexW(%s): %v", device.name, lastErr)
	}
	if lastErr == syscall.Errno(183) { // ERROR_ALREADY_EXISTS; not owned here
		procCloseHandle.Call(h)
		return cameraReservation{}, true, nil
	}
	return cameraReservation{key: key, handle: h}, false, nil
}
