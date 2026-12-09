//go:build windows

package main

import (
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"
)

// A fake synchronous COM vtable. Both the object and vtable are pinned for
// the test, because the test passes an interface address as foreign memory.
// The out parameters, in contrast, must be kept alive by comCall itself.
func TestCapabilityProbe(t *testing.T) {
	for _, tc := range []struct {
		name      string
		callback  func(uintptr, uintptr, int32) uintptr
		wantOK    bool
		calls     int32
		wantError string
	}{
		{"normal", func(c, s uintptr, _ int32) uintptr {
			runtime.GC()
			*(*int32)(unsafe.Pointer(c)) = 12
			*(*int32)(unsafe.Pointer(s)) = 128
			return 0
		}, true, 1, ""},
		{"zero then valid", func(c, s uintptr, n int32) uintptr {
			if n < 2 {
				*(*int32)(unsafe.Pointer(c)) = 0
				*(*int32)(unsafe.Pointer(s)) = 0
			} else {
				*(*int32)(unsafe.Pointer(c)) = 12
				*(*int32)(unsafe.Pointer(s)) = 128
			}
			return 0
		}, true, 2, ""},
		{"unwritten", func(c, s uintptr, _ int32) uintptr { return 0 }, false, 3, "count=-1 capBytes=-1"},
		{"false success", func(c, s uintptr, _ int32) uintptr {
			*(*int32)(unsafe.Pointer(c)) = 12
			*(*int32)(unsafe.Pointer(s)) = 128
			return 1
		}, false, 3, "HRESULT=0x00000001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			table := new([6]uintptr)
			table[5] = syscall.NewCallback(func(self, c, s uintptr) uintptr { return tc.callback(c, s, calls.Add(1)) })
			obj := &struct{ vtable *[6]uintptr }{table}
			var pin runtime.Pinner
			pin.Pin(obj)
			pin.Pin(table)
			defer pin.Unpin()
			n, size, err := dsProbeCapabilities(uintptr(unsafe.Pointer(obj)), "fake test")
			if tc.wantOK {
				if err != nil || n != 12 || size != 128 {
					t.Fatalf("count=%d size=%d err=%v", n, size, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("unexpected err=%v", err)
			}
			if calls.Load() != tc.calls {
				t.Fatalf("calls=%d want=%d", calls.Load(), tc.calls)
			}
			runtime.KeepAlive(obj)
		})
	}
}

// Exercise x64 SIZE-by-value, capability index, output parameters and the
// allocator ownership contract without a physical camera. Windows runtime only.
func TestFrameRateListCOM(t *testing.T) {
	table := new([9]uintptr)
	base := dsStreamMode{Index: 7, Width: 640, Height: 480, Subtype: "YUY2"}
	var gotPin, gotIndex, gotSize uintptr
	alloc := ole32.NewProc("CoTaskMemAlloc")
	table[8] = syscall.NewCallback(func(self, pin, index, size, count, list uintptr) uintptr {
		gotPin, gotIndex, gotSize = pin, index, size
		ptr, _, _ := alloc.Call(16)
		if ptr == 0 {
			return 0x8007000e
		}
		rates := unsafe.Slice((*int64)(unsafe.Pointer(ptr)), 2)
		rates[0], rates[1] = 333333, 666667
		*(*int32)(unsafe.Pointer(count)) = 2
		*(*uintptr)(unsafe.Pointer(list)) = ptr
		return 0
	})
	obj := &struct{ vtable *[9]uintptr }{table}
	var pin runtime.Pinner
	pin.Pin(obj)
	pin.Pin(table)
	defer pin.Unpin()
	rates := dsFrameRateList(uintptr(unsafe.Pointer(obj)), 123, base)
	if gotPin != 123 || gotIndex != 7 || uint64(gotSize) != uint64(640)|uint64(480)<<32 || len(rates) != 2 || rates[0] != 333333 || rates[1] != 666667 {
		t.Fatalf("ABI or list mismatch: %d %d %x %v", gotPin, gotIndex, gotSize, rates)
	}
	table[8] = syscall.NewCallback(func(self, pin, index, size, count, list uintptr) uintptr { return 0x80004001 })
	if got := dsFrameRateList(uintptr(unsafe.Pointer(obj)), 123, base); len(got) != 0 {
		t.Fatal(got)
	}
	runtime.KeepAlive(obj)
}
