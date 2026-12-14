//go:build windows

package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSanitizeAndZoomLimit(t *testing.T) {
	s := sanitizeSettings(savedSettings{Schema: 1, CaptureDelay: 99, MinOpacity: 5, ZoomLimit: 40, Opacity: 0, WindowStyle: 4})
	if s.CaptureDelay != 5 || s.MinOpacity != 20 || s.ZoomLimit != 10 || s.WindowStyle != 0 {
		t.Fatalf("bad defaults: %+v", s)
	}
	if maxCropForZoom(640, 10) != 288 || maxCropForZoom(640, 5) != 256 || maxCropForZoom(640, 3) != 213 {
		t.Fatal("crop cap incorrect")
	}
}
func TestMigrateLegacySettingsAndKeepSchemaOne(t *testing.T) {
	b := []byte(`{"schema":1,"camera":"OBS Virtual Camera [DirectShow Auto]","auto_resolution":true,"client_width":640,"client_height":470}`)
	s, err := decodeSettings(b)
	if err != nil || s.Schema != 1 || s.Camera.Name != "OBS Virtual Camera" || s.Camera.Backend != "directshow" || s.Resolution.Width != 0 {
		t.Fatalf("legacy migration: %+v, %v", s, err)
	}
	b = []byte(`{"schema":1,"camera":"USB Camera","auto_resolution":false,"resolution_width":1280,"resolution_height":720,"resolution_fps":30,"client_width":640,"client_height":470}`)
	s, err = decodeSettings(b)
	if err != nil || s.Schema != 1 || s.Resolution.Width != 1280 || s.Camera.Backend != "mediafoundation" {
		t.Fatalf("legacy manual: %+v, %v", s, err)
	}
}

func TestResetDefaultsAndSchemaOne(t *testing.T) {
	d := defaultSettings()
	if d.Schema != 1 || d.Camera.Name != "" || d.Camera.ID != "" ||
		d.Resolution.Width != 0 || d.Resolution.Height != 0 ||
		d.ClientX != 170 || d.ClientY != 120 ||
		d.ClientWidth != 640 || d.ClientHeight != 480 ||
		d.WindowStyle != styleNormal || d.PictureMode != pictureAltStretch || d.ScalingQuality != scalingModerate ||
		!d.AlwaysOnTop || d.Opacity != 255 || d.MinOpacity != 20 ||
		d.CaptureDelay != 5 || d.ZoomLimit != 10 || d.Crop != 0 || d.FlipH || d.FlipV {
		t.Fatalf("reset default settings changed unexpectedly: %+v", d)
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	s, err := decodeSettings(b)
	if err != nil || !reflect.DeepEqual(s, d) {
		t.Fatalf("reset defaults JSON round-trip failed: got=%+v, want=%+v, err=%v", s, d, err)
	}
}

func TestDelayedSourceSettingsMigration(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"schema":1}`, captureSourceImage},
		{`{"schema":1,"delayed_capture_source":"screen"}`, captureSourceScreen},
		{`{"schema":1,"delayed_capture_source":"bad"}`, captureSourceImage},
	} {
		s, err := decodeSettings([]byte(tc.raw))
		if err != nil || s.DelayedCaptureSource != tc.want {
			t.Fatalf("%s got %+v error=%v", tc.raw, s, err)
		}
	}
	if defaultSettings().DelayedCaptureSource != captureSourceImage {
		t.Fatal("default source must be camera image")
	}
}

func TestScalingQualitySettingsMigration(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want scalingQuality
	}{
		{`{"schema":1}`, scalingModerate},
		{`{"schema":1,"scaling_quality":"fast"}`, scalingFast},
		{`{"schema":1,"scaling_quality":"moderate"}`, scalingModerate},
		{`{"schema":1,"scaling_quality":"high"}`, scalingHigh},
		{`{"schema":1,"scaling_quality":"bad"}`, scalingModerate},
	} {
		s, err := decodeSettings([]byte(tc.raw))
		if err != nil || s.ScalingQuality != tc.want {
			t.Fatalf("%s got %+v error=%v", tc.raw, s, err)
		}
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeSettings(data)
		if err != nil || got.ScalingQuality != tc.want {
			t.Fatalf("roundtrip %s got %+v error=%v", tc.raw, got, err)
		}
	}
}

func TestMinimumOpacitySettingsRoundTrip(t *testing.T) {
	for _, tc := range []struct{ min, alpha, wantMin, wantAlpha int }{{1, 1, 1, 1}, {1, 6, 1, 6}, {1, 255, 1, 255}, {10, 1, 10, 26}, {20, 1, 20, 51}, {30, 1, 30, 77}, {1, 0, 1, 255}, {1, 256, 1, 255}, {0, 1, 20, 51}} {
		s := defaultSettings()
		s.MinOpacity, s.Opacity = tc.min, tc.alpha
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeSettings(data)
		if err != nil || got.MinOpacity != tc.wantMin || got.Opacity != tc.wantAlpha {
			t.Errorf("min=%d alpha=%d: got min=%d alpha=%d, err=%v; want min=%d alpha=%d", tc.min, tc.alpha, got.MinOpacity, got.Opacity, err, tc.wantMin, tc.wantAlpha)
		}
	}
}
