package main

import (
	"errors"
	"strings"
	"testing"
)

func TestCameraErrorExplanation(t *testing.T) {
	for _, tc := range []struct{ err, want string }{{"Run: HRESULT 0x800718CF", "USB bandwidth allocation failed"}, {"event 0xC00D3704", "Camera could not start streaming"}, {"no frames", "Camera connection or format change failed"}} {
		if !strings.HasPrefix(cameraErrorExplanation(errors.New(tc.err)), tc.want) {
			t.Fatal(tc)
		}
	}
}
