package main

import "testing"

func TestRepresentativeFormats(t *testing.T) {
	modes := []videoFormat{
		{NativeIndex: 0, Width: 640, Height: 480, FPS: 5},
		{NativeIndex: 1, Width: 160, Height: 90, FPS: 60},
		{NativeIndex: 2, Width: 640, Height: 480, FPS: 20},
		{NativeIndex: 3, Width: 640, Height: 480, FPS: 60},
		{NativeIndex: 4, Width: 1280, Height: 720, FPS: 15},
		{NativeIndex: 5, Width: 1280, Height: 720, FPS: 30},
		{NativeIndex: 6, Width: 1280, Height: 720, FPS: 60},
	}
	out := representativeFormats(modes)
	if len(out) != 2 {
		t.Fatalf("want 2 compact resolutions; got %+v", out)
	}
	if out[0].NativeIndex != 5 || out[1].NativeIndex != 2 {
		t.Fatalf("want HD 30fps and VGA 20fps (not 60fps); got %+v", out)
	}
}
func TestRepresentativeFormatsLowResOnly(t *testing.T) {
	out := representativeFormats([]videoFormat{{NativeIndex: 1, Width: 160, Height: 90, FPS: 5}, {NativeIndex: 2, Width: 160, Height: 90, FPS: 10}})
	if len(out) != 1 || out[0].NativeIndex != 2 {
		t.Fatalf("must retain available small mode: %+v", out)
	}
}
func TestRepresentativeFormatsMissingFPS(t *testing.T) {
	out := representativeFormats([]videoFormat{{NativeIndex: 1, Width: 640, Height: 480}, {NativeIndex: 2, Width: 640, Height: 480, FPS: 30}})
	if len(out) != 1 || out[0].NativeIndex != 2 {
		t.Fatalf("unexpected mode %+v", out)
	}
}

func TestNativeSubtypeLabel(t *testing.T) {
	if got := nativeSubtypeLabel(0x47504A4D); got != "MJPG" {
		t.Fatalf("got %q", got)
	}
	if got := nativeSubtypeLabel(0x32595559); got != "YUY2" {
		t.Fatalf("got %q", got)
	}
	if got := nativeSubtypeLabel(0x16); got != "0x00000016" {
		t.Fatalf("got %q", got)
	}
}
