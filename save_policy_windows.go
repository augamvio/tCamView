//go:build windows

package main

import (
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"
)

var waitSavePolicyMutex = kernel32.NewProc("WaitForSingleObject")

func policyPath() (string, error) {
	p, e := settingsPath()
	if e != nil {
		return "", e
	}
	return filepath.Join(filepath.Dir(p), "save-policy.json"), nil
}
func currentSavePolicy() (savePolicy, error) {
	p, e := policyPath()
	if e != nil {
		return savePolicy{}, e
	}
	return readSavePolicy(p)
}

// Serialize policy changes, reset, and disk commits across viewers.
// Keep the mutex name stable across releases sharing the same settings.
func withSavePolicyLock(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	name := strPtr(`Local\tCamView_SavePolicy`)
	h, _, e := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if h == 0 {
		return fmt.Errorf("save policy mutex: %v", e)
	}
	defer procCloseHandle.Call(h)
	r, _, e := waitSavePolicyMutex.Call(h, 1200)
	if r != 0 && r != 0x80 {
		return fmt.Errorf("save policy lock unavailable: %v (0x%X)", e, r)
	}
	defer procReleaseMutex.Call(h)
	return fn()
}
func toggleSavePolicy() error {
	return withSavePolicyLock(func() error {
		path, e := policyPath()
		if e != nil {
			return e
		}
		p, e := readSavePolicy(path)
		if e != nil {
			return e
		}
		p.Enabled = !p.Enabled
		return writeSavePolicy(path, p)
	})
}
func savePermitted() bool { p, e := currentSavePolicy(); return e == nil && p.permits(app.saveEpoch) }
func commitVerifiedModes(dir string, m verifiedModes, own *cameraReservation) {
	if len(m) == 0 {
		return
	}
	e := withSavePolicyLock(func() error {
		p, e := currentSavePolicy()
		if e != nil {
			return e
		}
		if !p.permits(app.saveEpoch) {
			if debugEnabled {
				log.Print("PROFILE SAVE SKIPPED: policy OFF or reset epoch changed")
			}
			return nil
		}
		for _, v := range m {
			var err error
			var committed, changed bool
			for i := 0; i < 2; i++ {
				committed, changed, err = saveVerifiedCameraMode(dir, v)
				if err == nil {
					break
				}
				if i == 0 {
					time.Sleep(75 * time.Millisecond)
				}
			}
			if err != nil {
				log.Printf("PROFILE SAVE FAILED: device=%q %v", v.Device.name, err)
				continue
			}
			if committed {
				if changed {
					app.profileCommitChanged.Store(true)
				}
				clearCommittedPending(dir, v, own)
				if debugEnabled {
					log.Printf("PROFILE SAVED: device=%q %s %dx%d %.3ffps changed=%t", v.Device.name, v.Mode.Subtype, v.Mode.Width, v.Mode.Height, v.Mode.FPS, changed)
				}
			} else if debugEnabled {
				log.Printf("PROFILE SAVE SKIPPED: newer observation retained for %q", v.Device.name)
			}
		}
		return nil
	})
	if e != nil {
		log.Printf("PROFILE SAVE FAILED: %v", e)
	}
}

// When a failed saved mode was bypassed, keep its safety marker until a
// replacement is actually persisted. Never clear another viewer's attempt.
func clearCommittedPending(dir string, v verifiedMode, own *cameraReservation) {
	if v.PendingStamp.IsZero() {
		return
	}
	if own == nil || own.handle == 0 || own.key != cameraReservationName(v.Device) {
		res, busy, e := claimCameraReservation(v.Device)
		if e != nil || busy {
			return
		}
		defer res.release()
	}
	if pendingStamp(dir, v.Device).Equal(v.PendingStamp) {
		if e := clearCameraModePending(dir, v.Device); e != nil {
			log.Printf("PROFILE JOURNAL CLEAR FAILED: %v", e)
		}
	}
}
