//go:build windows

package main

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	shellExecuteEx   = newSystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	waitResetProcess = kernel32.NewProc("WaitForSingleObject")
	exitResetProcess = kernel32.NewProc("GetExitCodeProcess")
)

// SHELLEXECUTEINFOW, Win64. SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC.
type resetShellInfo struct {
	Size, Mask                        uint32
	HWND                              uintptr
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance, IDList                  uintptr
	Class                             *uint16
	ClassKey                          uintptr
	HotKey                            uint32
	IconOrMonitor, Process            uintptr
}

var pendingReset = map[string]<-chan struct{}{}
var autoResetUsed = map[string]bool{}

// Serialize ordinary UI shutdown with the start of a system device restart.
// Keep the viewer and its reservation alive until the launched command exits.
var deviceResetMu sync.Mutex
var deviceResetActive bool

func beginDeviceResetLifetime() bool {
	deviceResetMu.Lock()
	defer deviceResetMu.Unlock()
	if app.closing.Load() || deviceResetActive {
		return false
	}
	deviceResetActive = true
	return true
}

func endDeviceResetLifetime() {
	deviceResetMu.Lock()
	deviceResetActive = false
	deviceResetMu.Unlock()
}

func beginViewerShutdown() (started, resetPending bool) {
	deviceResetMu.Lock()
	defer deviceResetMu.Unlock()
	if deviceResetActive {
		return false, true
	}
	return app.closing.CompareAndSwap(false, true), false
}

func resetStillRunning(key string) bool {
	if done, ok := pendingReset[key]; ok {
		select {
		case <-done:
			delete(pendingReset, key)
		default:
			return true
		}
	}
	return false
}
func resetGuard(key string) uintptr {
	s := strPtr(key)
	h, _, _ := procOpenMutexW.Call(synchronizeAccess, 0, uintptr(unsafe.Pointer(s)))
	runtime.KeepAlive(s)
	return h
}
func resetCameraDevice(device cameraSource, manual bool) error {
	id, ok := usbCaptureInstanceID(device.id)
	if !ok || !device.directShow || !manualCameraBlocked(device, true) {
		return errors.New("device restart supported only for an exact USB capture interface")
	}
	key := cameraReservationName(device)
	if captureStillExiting(key) || resetStillRunning(key) {
		return errors.New("previous camera operation has not exited; refusing overlapping reset")
	}
	if !manual && autoResetUsed[key] {
		return errors.New("automatic reset already attempted in this session")
	}
	select {
	case <-app.stopped:
		return errWorkerStopped
	default:
	}
	guard := resetGuard(key)
	if guard == 0 {
		return errors.New("camera reservation missing; refusing reset")
	}
	if !beginDeviceResetLifetime() {
		procCloseHandle.Call(guard)
		return errors.New("viewer closing or another device restart is pending")
	}
	autoResetUsed[key] = true
	// Keep a reference to the reservation for the entire UAC + command lifetime.
	done := make(chan struct{})
	result := make(chan error, 1)
	pendingReset[key] = done
	finishPhase := showDeviceResetPhase("Restarting camera device (UAC)...")
	defer finishPhase()
	setStatus("Camera recovery: approve Windows device restart (UAC)")
	if debugEnabled {
		log.Printf("DEVICE RESET REQUEST device=%q instance=%q manual=%t", device.name, id, manual)
	}
	go func() {
		defer close(done)
		defer endDeviceResetLifetime()
		defer procCloseHandle.Call(guard)
		result <- launchDeviceRestart(device.id)
	}()
	timer := time.NewTimer(60 * time.Second)
	defer timer.Stop()
	select {
	case err := <-result:
		if err != nil {
			return err
		}
		if debugEnabled {
			log.Printf("DEVICE RESET OK instance=%q", id)
		}
		setStatus("Camera device restarted; waiting for driver...")
		app.frameMu.Lock()
		app.cameraOperation = "Camera restarted; waiting for driver..."
		app.frameMu.Unlock()
		requestPaint()
		select {
		case <-time.After(2500 * time.Millisecond):
			return nil
		case <-app.stopped:
			return errWorkerStopped
		}
	case <-timer.C:
		return errors.New("device restart/UAC still pending; device not reopened")
	case <-app.stopped:
		return errWorkerStopped
	}
}

// Resolve a single, validated USB device restart without searching PATH.
func deviceRestartCommand(path string) (exe, params, dir string, err error) {
	id, ok := usbCaptureInstanceID(path)
	if !ok {
		return "", "", "", errors.New("invalid USB capture interface")
	}
	dir, err = windowsSystemDirectory()
	if err != nil {
		return "", "", "", err
	}
	exe = filepath.Join(dir, "pnputil.exe")
	if !filepath.IsAbs(exe) {
		return "", "", "", errors.New("system executable path is not absolute")
	}
	// ShellExecuteEx launches the executable directly, not cmd.exe. The ID
	// has already been restricted to one USB instance; escape as one argument.
	params = "/restart-device " + syscall.EscapeArg(id)
	return exe, params, dir, nil
}

// Elevate only the Windows system executable, never a user-writable copy of
// tCamView.exe. The caller retains the camera reservation until process exit.
func launchDeviceRestart(path string) error {
	exe, params, dir, err := deviceRestartCommand(path)
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, 2)
	if e := hresult(hr); e != nil {
		return e
	}
	defer procCoUninitialize.Call()
	info := resetShellInfo{Mask: 0x40 | 0x100, Verb: strPtr("runas"), File: strPtr(exe), Parameters: strPtr(params), Directory: strPtr(dir), Show: 0}
	info.Size = uint32(unsafe.Sizeof(info))
	r, _, e := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(info)
	if r == 0 {
		return fmt.Errorf("device reset elevation failed or declined: %v", e)
	}
	if info.Process == 0 {
		return errors.New("device restart did not return a process handle")
	}
	defer procCloseHandle.Call(info.Process)
	r, _, e = waitResetProcess.Call(info.Process, 0xffffffff)
	if r != 0 {
		return fmt.Errorf("waiting for device restart: %v", e)
	}
	var code uint32
	r, _, e = exitResetProcess.Call(info.Process, uintptr(unsafe.Pointer(&code)))
	if r == 0 {
		return fmt.Errorf("device restart exit code: %v", e)
	}
	if code != 0 {
		return fmt.Errorf("device restart failed (exit=%d)", code)
	}
	return nil
}

// Supersede the open watchdog while the elevated device restart is active. Its old
// timer checks the generation, so it cannot overwrite this recovery phase.
func showDeviceResetPhase(label string) func() {
	app.frameMu.Lock()
	app.cameraOperationID++
	id := app.cameraOperationID
	app.cameraOperation = label
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppStatus, 0, 0)
	}
	return func() {
		app.frameMu.Lock()
		if app.cameraOperationID == id {
			app.cameraOperation = ""
		}
		app.frameMu.Unlock()
		if app.hwnd != 0 {
			procPostMessage.Call(app.hwnd, wmAppStatus, 0, 0)
		}
	}
}
