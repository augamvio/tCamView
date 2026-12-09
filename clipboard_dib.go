package main

import (
	"encoding/binary"
	"errors"
)

// Windows CF_DIB: opaque, bottom-up, BI_RGB 24-bit BGR with DWORD-aligned rows.
// All header fields and row padding start at zero. Only logical pixels are used.
func buildClipboardDIB(pixels []byte, w, h int) ([]byte, error) {
	if w < 1 || h < 1 || w > 8192 || h > 8192 || len(pixels) < w*h*4 {
		return nil, errors.New("Invalid image dimensions or pixel buffer")
	}
	stride := (w*3 + 3) &^ 3
	size := stride * h
	b := make([]byte, 40+size)
	binary.LittleEndian.PutUint32(b[0:4], 40)
	binary.LittleEndian.PutUint32(b[4:8], uint32(w))
	binary.LittleEndian.PutUint32(b[8:12], uint32(h))
	binary.LittleEndian.PutUint16(b[12:14], 1)
	binary.LittleEndian.PutUint16(b[14:16], 24)
	binary.LittleEndian.PutUint32(b[20:24], uint32(size))
	for y := 0; y < h; y++ {
		src := pixels[(h-1-y)*w*4 : (h-y)*w*4]
		dst := b[40+y*stride : 40+(y+1)*stride]
		for x := 0; x < w; x++ {
			copy(dst[x*3:x*3+3], src[x*4:x*4+3])
		}
	}
	return b, nil
}
