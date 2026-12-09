//go:build windows

package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Schema 1 accepts compatible older JSON layouts through in-memory migration.
type savedSettings struct {
	Schema               int                  `json:"schema"`
	Camera               cameraPreference     `json:"camera"`
	Resolution           resolutionPreference `json:"resolution"`
	ClientX              int32                `json:"client_x"`
	ClientY              int32                `json:"client_y"`
	ClientWidth          int32                `json:"client_width"`
	ClientHeight         int32                `json:"client_height"`
	WindowStyle          int                  `json:"window_style"`
	PictureMode          int                  `json:"picture_mode"`
	ScalingQuality       scalingQuality       `json:"scaling_quality"`
	AlwaysOnTop          bool                 `json:"always_on_top"`
	Opacity              int                  `json:"opacity"`
	MinOpacity           int                  `json:"min_opacity"`
	CaptureDelay         int                  `json:"capture_delay"`
	DelayedCaptureSource string               `json:"delayed_capture_source"`
	ZoomLimit            int                  `json:"zoom_limit"`
	Crop                 int                  `json:"crop"`
	FlipH                bool                 `json:"flip_h"`
	FlipV                bool                 `json:"flip_v"`
}

func defaultSettings() savedSettings {
	return savedSettings{Schema: 1, ClientX: 170, ClientY: 120, ClientWidth: 640, ClientHeight: 480,
		WindowStyle: styleNormal, PictureMode: pictureAltStretch, ScalingQuality: scalingModerate, AlwaysOnTop: true,
		Opacity: 255, MinOpacity: 20, CaptureDelay: 5, DelayedCaptureSource: captureSourceImage, ZoomLimit: 10}
}

func sanitizeSettings(s savedSettings) savedSettings {
	d := defaultSettings()
	if s.Schema != 1 {
		return d
	}
	if s.ClientWidth < 160 || s.ClientWidth > 8000 {
		s.ClientWidth = d.ClientWidth
	}
	if s.ClientHeight < 100 || s.ClientHeight > 6000 {
		s.ClientHeight = d.ClientHeight
	}
	if s.ClientX < -15000 || s.ClientX > 15000 {
		s.ClientX = d.ClientX
	}
	if s.ClientY < -15000 || s.ClientY > 15000 {
		s.ClientY = d.ClientY
	}
	if s.WindowStyle < 0 || s.WindowStyle > styleFullscreen {
		s.WindowStyle = d.WindowStyle
	}
	// Do not relaunch into an OBS same-screen feedback loop.
	if s.WindowStyle == styleFullscreen {
		s.WindowStyle = styleNormal
	}
	if s.PictureMode < pictureZoom || s.PictureMode > pictureAltStretch {
		s.PictureMode = d.PictureMode
	}
	if s.MinOpacity != 10 && s.MinOpacity != 20 && s.MinOpacity != 30 {
		s.MinOpacity = d.MinOpacity
	}
	if s.Opacity < 1 || s.Opacity > 255 {
		s.Opacity = d.Opacity
	}
	if s.Opacity < (s.MinOpacity*255+50)/100 {
		s.Opacity = (s.MinOpacity*255 + 50) / 100
	}
	if s.CaptureDelay != 3 && s.CaptureDelay != 5 && s.CaptureDelay != 10 {
		s.CaptureDelay = d.CaptureDelay
	}
	s.DelayedCaptureSource = normalizeCaptureSource(s.DelayedCaptureSource)
	s.ScalingQuality = normalizeScalingQuality(s.ScalingQuality)
	if s.ZoomLimit != 3 && s.ZoomLimit != 5 && s.ZoomLimit != 10 {
		s.ZoomLimit = d.ZoomLimit
	}
	if s.Crop < 0 || s.Crop > 4000 {
		s.Crop = 0
	}
	if s.Resolution.Width < 0 || s.Resolution.Width > 8192 ||
		s.Resolution.Height < 0 || s.Resolution.Height > 8192 ||
		math.IsNaN(s.Resolution.FPS) || math.IsInf(s.Resolution.FPS, 0) ||
		s.Resolution.FPS < 0 || s.Resolution.FPS > 1000 {
		s.Resolution = resolutionPreference{}
	}
	if len(s.Camera.Name) > 256 {
		s.Camera.Name = ""
	}
	if len(s.Camera.ID) > 4096 {
		s.Camera.ID = ""
	}
	if s.Camera.Backend != "directshow" && s.Camera.Backend != "mediafoundation" {
		s.Camera.Backend = ""
	}
	return s
}

// decodeSettings accepts the older representation with camera as a string,
// auto_resolution, resolution_width, resolution_height and resolution_fps.
func decodeSettings(data []byte) (savedSettings, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return savedSettings{}, err
	}
	if cameraRaw := raw["camera"]; len(cameraRaw) > 0 && cameraRaw[0] == '"' {
		var old string
		if err := json.Unmarshal(cameraRaw, &old); err != nil {
			return savedSettings{}, err
		}
		old = strings.TrimSpace(old)
		backend := "mediafoundation"
		if strings.HasSuffix(old, " [DirectShow Auto]") {
			old = strings.TrimSuffix(old, " [DirectShow Auto]")
			backend = "directshow"
		}
		b, _ := json.Marshal(cameraPreference{Name: old, Backend: backend})
		raw["camera"] = b
	}
	if len(raw["resolution"]) == 0 {
		var legacy struct {
			AutoResolution bool    `json:"auto_resolution"`
			Width          int     `json:"resolution_width"`
			Height         int     `json:"resolution_height"`
			FPS            float64 `json:"resolution_fps"`
		}
		if err := json.Unmarshal(data, &legacy); err == nil && !legacy.AutoResolution {
			b, _ := json.Marshal(resolutionPreference{Width: legacy.Width, Height: legacy.Height, FPS: legacy.FPS})
			raw["resolution"] = b
		}
	}
	// Obsolete fields are omitted when the migrated value is saved.
	delete(raw, "auto_resolution")
	delete(raw, "resolution_width")
	delete(raw, "resolution_height")
	delete(raw, "resolution_fps")
	mapped, err := json.Marshal(raw)
	if err != nil {
		return savedSettings{}, err
	}
	var s savedSettings
	err = json.Unmarshal(mapped, &s)
	if err != nil {
		return savedSettings{}, err
	}
	return sanitizeSettings(s), nil
}

func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tCamView", "settings.json"), nil
}
func loadSettings() savedSettings {
	def := defaultSettings()
	p, err := settingsPath()
	if err != nil {
		return def
	}
	b, err := readBoundedFile(p, 65536)
	if err != nil || len(b) > 65536 {
		return def
	}
	s, err := decodeSettings(b)
	if err != nil {
		return def
	}
	return s
}
func saveSettings(s savedSettings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	s = sanitizeSettings(s)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Source-image horizontal crop; 10x corresponds to the 45%-per-side cap.
func maxCropForZoom(sourceWidth, zoomLimit int) int {
	if sourceWidth <= 0 {
		return 0
	}
	if zoomLimit < 1 {
		zoomLimit = 10
	}
	c := sourceWidth * (zoomLimit - 1) / (2 * zoomLimit)
	hard := sourceWidth * 45 / 100
	if c > hard {
		return hard
	}
	return c
}
