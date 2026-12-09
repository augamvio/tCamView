package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"
)

func TestDIBBottomUpAndPadding(t *testing.T) {
	for _, w := range []int{1, 2, 3, 4, 5, 160, 424, 641, 1920} {
		h := 2
		p := make([]byte, w*h*4+32)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i := (y*w + x) * 4
				p[i] = byte(x)
				p[i+1] = byte(y + 1)
				p[i+2] = 0xab
				p[i+3] = 0xff
			}
		}
		d, e := buildClipboardDIB(p, w, h)
		if e != nil {
			t.Fatal(e)
		}
		stride := (w*3 + 3) &^ 3
		if len(d) != 40+stride*h || binary.LittleEndian.Uint32(d[20:24]) != uint32(stride*h) || binary.LittleEndian.Uint16(d[14:16]) != 24 || binary.LittleEndian.Uint32(d[16:20]) != 0 || binary.LittleEndian.Uint32(d[4:8]) != uint32(w) || binary.LittleEndian.Uint32(d[8:12]) != uint32(h) {
			t.Fatal(w, "bad header")
		}
		if !bytes.Equal(d[24:40], make([]byte, 16)) {
			t.Fatal("uninitialized header")
		}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i := 40 + y*stride + x*3
				if !bytes.Equal(d[i:i+3], []byte{byte(x), byte(h - y), 0xab}) {
					t.Fatal(w, x, y, "bad pixel")
				}
			}
			if !bytes.Equal(d[40+y*stride+w*3:40+(y+1)*stride], make([]byte, stride-w*3)) {
				t.Fatal("nonzero padding")
			}
		}
	}
	if _, e := buildClipboardDIB([]byte{1}, 1, 1); e == nil {
		t.Fatal("accepted short input")
	}
}
func TestModeHealth(t *testing.T) {
	start := time.Unix(100, 0)
	var h modeHealth
	if h.observe(start) {
		t.Fatal("first frame saved")
	}
	for i := 0; i < 20; i++ {
		if h.observe(start) {
			t.Fatal("same frame counted")
		}
	}
	for i := 1; i < 6; i++ {
		if h.observe(start.Add(time.Duration(i) * 500 * time.Millisecond)) {
			t.Fatal("saved too early")
		}
	}
	if !h.observe(start.Add(3 * time.Second)) {
		t.Fatal("stable stream not accepted")
	}
	if h.observe(start.Add(6 * time.Second)) {
		t.Fatal("gap should reset verification")
	}
}
func TestPendingJournal(t *testing.T) {
	dir := t.TempDir()
	a := cameraSource{name: "LifeCam", id: "USB#0811", directShow: true}
	b := cameraSource{name: "LifeCam", id: "USB#0772", directShow: true}
	m := resolutionPreference{Width: 320, Height: 240, FPS: 15, Subtype: "YUY2"}
	if e := saveCameraMode(dir, a, m); e != nil {
		t.Fatal(e)
	}
	if e := markCameraModePending(dir, a); e != nil {
		t.Fatal(e)
	}
	if !cameraModePending(dir, a) || cameraModePending(dir, b) {
		t.Fatal("not isolated")
	}
	if got, ok := loadCameraMode(dir, a); !ok || got != m {
		t.Fatal("lost last verified mode")
	}
	if e := clearCameraModePending(dir, a); e != nil {
		t.Fatal(e)
	}
	if cameraModePending(dir, a) {
		t.Fatal("journal not cleared")
	}
	if !isDShowServiceTimeout(errors.New("BindToObject: HRESULT 0x8007041D")) {
		t.Fatal("service error not recognized")
	}
}
