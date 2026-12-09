package main

const (
	captureSourceImage  = "image"
	captureSourceScreen = "screen"
)

func normalizeCaptureSource(s string) string {
	if s == captureSourceScreen {
		return s
	}
	return captureSourceImage
}
