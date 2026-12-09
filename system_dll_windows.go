//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

// kernel32.dll is already loaded by Windows and is a system DLL registered by
// Go's syscall package. Bootstrap only the system-directory query with it.
var systemDirectoryProc = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")

func windowsSystemDirectory() (string, error) {
	var buf [32768]uint16
	n, _, err := systemDirectoryProc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return "", fmt.Errorf("GetSystemDirectoryW failed: %v", err)
	}
	dir := syscall.UTF16ToString(buf[:n])
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("Windows system directory is not absolute")
	}
	return dir, nil
}

// Use absolute paths for explicitly loaded Windows DLLs, without changing
// process-wide DLL search settings used by installed DirectShow filters.
func newSystemDLL(name string) *syscall.LazyDLL {
	dir, err := windowsSystemDirectory()
	if err != nil {
		panic(err)
	}
	if filepath.Base(name) != name || name == "" {
		panic("invalid system DLL name")
	}
	return syscall.NewLazyDLL(filepath.Join(dir, name))
}
