//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestDirectShowPinAndFilterInfoLayoutX64(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("x64 layout only")
	}
	if got := unsafe.Sizeof(dsFilterInfo{}); got != 264 {
		t.Fatalf("FILTER_INFO size: got %d want 264", got)
	}
	if got := unsafe.Sizeof(dsPinInfo{}); got != 272 {
		t.Fatalf("PIN_INFO size: got %d want 272", got)
	}
}
