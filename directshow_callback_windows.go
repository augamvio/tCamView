//go:build windows

package main

// DirectShow ISampleGrabberCB implementation, CGO-free.
// This receives samples as the graph delivers them instead of repeatedly
// calling GetCurrentBuffer(), which returns VFW_E_WRONG_STATE when no sample
// has reached the filter. A working graph may still deliver no callbacks;
// the diagnostic distinguishes that case from a retrieval race.

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	iidDShowSampleGrabberCB = guid{0x0579154a, 0x2b53, 0x4994, [8]byte{0xb0, 0xd0, 0xe7, 0x73, 0x14, 0x8e, 0xff, 0x85}}
	iidUnknown              = guid{0x00000000, 0x0000, 0x0000, [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	dsCallbackTable         = dsCallbackVTable{
		queryInterface: syscall.NewCallback(dsCallbackQI),
		addRef:         syscall.NewCallback(dsCallbackAddRef),
		release:        syscall.NewCallback(dsCallbackRelease),
		sampleCB:       syscall.NewCallback(dsCallbackSampleCB),
		bufferCB:       syscall.NewCallback(dsCallbackBufferCB),
	}
)

type dsCallbackVTable struct{ queryInterface, addRef, release, sampleCB, bufferCB uintptr }

type dsSampleCallback struct {
	vtable     *dsCallbackVTable // must be the first field (COM interface pointer)
	refCount   atomic.Int32
	mu         sync.Mutex
	frame      []byte // latest complete buffer, owned by callback until swapped by worker
	received   uint64
	invalid    uint64
	lastLength int
	maxBytes   int
}

func newDShowCallback(maxBytes int) *dsSampleCallback {
	cb := &dsSampleCallback{vtable: &dsCallbackTable, maxBytes: maxBytes}
	cb.refCount.Store(1)
	return cb
}
func dsCallbackQI(self, riid, out uintptr) uintptr {
	if out == 0 {
		return 0x80004003
	}
	*(*uintptr)(unsafe.Pointer(out)) = 0
	if riid == 0 {
		return 0x80004003
	}
	wanted := *(*guid)(unsafe.Pointer(riid))
	if wanted != iidUnknown && wanted != iidDShowSampleGrabberCB {
		return 0x80004002
	}
	*(*uintptr)(unsafe.Pointer(out)) = self
	dsCallbackAddRef(self)
	return 0
}
func dsCallbackAddRef(self uintptr) uintptr {
	cb := (*dsSampleCallback)(unsafe.Pointer(self))
	return uintptr(cb.refCount.Add(1))
}
func dsCallbackRelease(self uintptr) uintptr {
	cb := (*dsSampleCallback)(unsafe.Pointer(self))
	n := cb.refCount.Add(-1)
	if n < 0 {
		cb.refCount.Store(0)
		return 0
	}
	return uintptr(n)
}
func dsCallbackSampleCB(self, timeArg, sample uintptr) uintptr { return 0 }

// `timeArg` occupies the 2nd COM parameter register (double, not used).
// Only the byte pointer and length are read, and the source memory is copied
// before the callback returns.
func dsCallbackBufferCB(self, timeArg, ptr, length uintptr) uintptr {
	if self == 0 || ptr == 0 || length == 0 {
		return 0
	}
	cb := (*dsSampleCallback)(unsafe.Pointer(self))
	n := int(int32(length))
	if n <= 0 || n > cb.maxBytes {
		cb.mu.Lock()
		cb.invalid++
		cb.lastLength = n
		cb.mu.Unlock()
		return 0
	}
	cb.mu.Lock()
	if cap(cb.frame) < n {
		cb.frame = make([]byte, n)
	} else {
		cb.frame = cb.frame[:n]
	}
	copy(cb.frame, unsafe.Slice((*byte)(unsafe.Pointer(ptr)), n))
	cb.received++
	cb.lastLength = n
	cb.mu.Unlock()
	return 0
}

func (cb *dsSampleCallback) pop(lastSeen *uint64, scratch *[]byte) ([]byte, uint64, uint64, int) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	count, invalid, lastLength := cb.received, cb.invalid, cb.lastLength
	if count == *lastSeen {
		return nil, count, invalid, lastLength
	}
	*lastSeen = count
	// Swap reusable buffers so the capture callback can immediately proceed.
	frame := cb.frame
	cb.frame = (*scratch)[:0]
	*scratch = frame
	return frame, count, invalid, lastLength
}
