//go:build windows

package main

import (
	"fmt"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestMappingRoundTrip(t *testing.T) {
	name := fmt.Sprintf(`Local\tCamView_Test_%d_%d`, os.Getpid(), time.Now().UnixNano())
	writer, e := newIPCMapping(name, 24, true)
	if e != nil {
		t.Fatal(e)
	}
	defer writer.close()
	reader, e := newIPCMapping(name, 24, false)
	if e != nil {
		t.Fatal(e)
	}
	defer reader.close()
	for i := range writer.data {
		writer.data[i] = byte(i + 1)
	}
	for i, v := range reader.data {
		if v != byte(i+1) {
			t.Fatalf("byte %d = %d", i, v)
		}
	}
}
func TestWin64Layouts(t *testing.T) {
	if unsafe.Sizeof(resetShellInfo{}) != 112 {
		t.Fatal("incorrect SHELLEXECUTEINFOW layout")
	}
	if unsafe.Offsetof(resetShellInfo{}.Process) != 104 {
		t.Fatal("incorrect hProcess offset")
	}
	if n, e := frameSize(1920, 1080); e != nil || n != 8294400 {
		t.Fatalf("frame %d %v", n, e)
	}
	if _, e := frameSize(8193, 1080); e == nil {
		t.Fatal("oversized frame accepted")
	}
}
func TestNoSameNameFallbackWithMissingID(t *testing.T) {
	devices := []dshowMoniker{{name: "LifeCam", id: "other"}}
	if i := resolveDShowMoniker(devices, 0, cameraPreference{Name: "LifeCam", ID: "missing"}); i != -1 {
		t.Fatal("wrong device selected")
	}
}
