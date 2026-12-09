package main

import (
	"math/rand"
	"testing"
)

// byte-exact v2.9 reference implementation, kept in tests only.
func convertNV12ScalarReference(dst, src []byte, w, h int) bool {
	if !yuvValidate(dst, src, w, h, w*h*3/2) {
		return false
	}
	hd := h >= 720
	ySize := w * h
	for row := 0; row < h; row++ {
		uvLine := ySize + (row/2)*w
		yLine := row * w
		oLine := row * w * 4
		for x := 0; x < w; x += 2 {
			uv := uvLine + x
			u, v := int(src[uv]), int(src[uv+1])
			putYUV(dst, oLine+4*x, int(src[yLine+x]), u, v, hd)
			putYUV(dst, oLine+4*(x+1), int(src[yLine+x+1]), u, v, hd)
		}
	}
	return true
}

// The optimized 2x2 NV12 routine must produce byte-exactly the same image
// as the previous scalar implementation, including black/white and clipping.
func TestOptimizedNV12MatchesScalar(t *testing.T) {
	for _, dims := range [][2]int{{2, 2}, {4, 4}, {32, 12}, {128, 720}, {64, 1080}} {
		w, h := dims[0], dims[1]
		rng := rand.New(rand.NewSource(int64(w*10000 + h)))
		input := make([]byte, w*h*3/2)
		for i := range input {
			input[i] = byte(rng.Intn(256))
		}
		got := make([]byte, w*h*4)
		want := make([]byte, w*h*4)
		if !convertNV12ToBGRA(got, input, w, h) {
			t.Fatalf("failed size %dx%d", w, h)
		}
		if !convertNV12ScalarReference(want, input, w, h) {
			t.Fatal("scalar failed")
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("different pixel at %dx%d byte %d: got %d expected %d", w, h, i, got[i], want[i])
			}
		}
	}
}
func BenchmarkNV12ToBGRA1080p(b *testing.B) {
	const w, h = 1920, 1080
	input := make([]byte, w*h*3/2)
	output := make([]byte, w*h*4)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		if !convertNV12ToBGRA(output, input, w, h) {
			b.Fatal("conversion failed")
		}
	}
}

func BenchmarkNV12Scalar1080p(b *testing.B) {
	const w, h = 1920, 1080
	input := make([]byte, w*h*3/2)
	output := make([]byte, w*h*4)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		if !convertNV12ScalarReference(output, input, w, h) {
			b.Fatal("scalar failed")
		}
	}
}
