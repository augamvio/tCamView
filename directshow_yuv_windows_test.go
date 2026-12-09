//go:build windows

package main

import "testing"

func TestNativeOBSSubtypes(t *testing.T) {
	for _, pair := range []struct {
		name string
		got  guid
		want uint32
	}{
		{"NV12", guidDSNV12, 0x3231564e}, {"YUY2", guidDSYUY2, 0x32595559}, {"I420", guidDSI420, 0x30323449},
	} {
		if pair.got.A != pair.want {
			t.Errorf("%s FOURCC: got %#08x", pair.name, pair.got.A)
		}
	}
}
func TestYUVFrameConversions(t *testing.T) {
	type caseData struct {
		name string
		src  []byte
		run  func([]byte, []byte, int, int) bool
	}
	tests := []caseData{
		{"NV12", []byte{16, 235, 81, 145, 128, 128}, convertNV12ToBGRA},
		{"I420", []byte{16, 235, 81, 145, 128, 128}, convertI420ToBGRA},
		{"YUY2", []byte{16, 128, 235, 128, 81, 128, 145, 128}, convertYUY2ToBGRA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dst := make([]byte, 2*2*4)
			if !tt.run(dst, tt.src, 2, 2) {
				t.Fatal("conversion returned false")
			}
			if dst[0] != 0 || dst[1] != 0 || dst[2] != 0 || dst[3] != 255 {
				t.Fatalf("pixel 0 should be black opaque, got %v", dst[:4])
			}
			if dst[4] < 250 || dst[5] < 250 || dst[6] < 250 || dst[7] != 255 {
				t.Fatalf("pixel 1 should be white opaque, got %v", dst[4:8])
			}
		})
	}
}
func TestRejectShortYUVFrames(t *testing.T) {
	out := make([]byte, 16)
	for _, conv := range []func([]byte, []byte, int, int) bool{convertNV12ToBGRA, convertI420ToBGRA, convertYUY2ToBGRA} {
		if conv(out, []byte{1, 2}, 2, 2) {
			t.Error("accepted short frame")
		}
	}
}
