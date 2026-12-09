package main

// Native DirectShow YUV formats -> top-down BGRA32 for GDI. No CGO/DLL.
// Studio video output generally uses limited-range YCbCr. HD frames use
// BT.709 matrix coefficients; SD frames use BT.601 coefficients.
func clamp8(x int) byte {
	if x < 0 {
		return 0
	}
	if x > 255 {
		return 255
	}
	return byte(x)
}
func putYUV(dst []byte, i int, yy, uu, vv int, highDef bool) {
	y := 298 * (yy - 16)
	if y < 0 {
		y = 0
	}
	u := uu - 128
	v := vv - 128
	var r, g, b int
	if highDef {
		r = (y + 459*v + 128) >> 8
		g = (y - 55*u - 136*v + 128) >> 8
		b = (y + 541*u + 128) >> 8
	} else {
		r = (y + 409*v + 128) >> 8
		g = (y - 100*u - 208*v + 128) >> 8
		b = (y + 516*u + 128) >> 8
	}
	dst[i], dst[i+1], dst[i+2], dst[i+3] = clamp8(b), clamp8(g), clamp8(r), 255
}
func yuvValidate(dst, src []byte, w, h, srcBytes int) bool {
	return w > 0 && h > 0 && w%2 == 0 && h%2 == 0 && w <= 8192 && h <= 8192 && len(dst) >= w*h*4 && len(src) >= srcBytes
}

// nv12ColorTerms calculates UV contributions once for a 2x2 luma block.
// The coefficients and rounding match putYUV exactly (BT.601/BT.709).
func nv12ColorTerms(uu, vv int, highDef bool) (blue, green, red int) {
	u, v := uu-128, vv-128
	if highDef {
		return 541 * u, -55*u - 136*v, 459 * v
	}
	return 516 * u, -100*u - 208*v, 409 * v
}

func putNV12Pixel(dst []byte, i int, luma byte, blue, green, red int) {
	y := 298 * (int(luma) - 16)
	if y < 0 {
		y = 0
	}
	dst[i], dst[i+1], dst[i+2], dst[i+3] =
		clamp8((y+blue+128)>>8), clamp8((y+green+128)>>8), clamp8((y+red+128)>>8), 255
}

// convertNV12ToBGRA performs one chroma calculation per four pixels instead
// of per pixel. It writes directly into the reusable output frame buffer.
func convertNV12ToBGRA(dst, src []byte, w, h int) bool {
	if !yuvValidate(dst, src, w, h, w*h*3/2) {
		return false
	}
	hd := h >= 720
	ySize := w * h
	for row := 0; row < h; row += 2 {
		y0 := row * w
		y1 := y0 + w
		uvLine := ySize + (row/2)*w
		o0 := y0 * 4
		o1 := y1 * 4
		for x := 0; x < w; x += 2 {
			blue, green, red := nv12ColorTerms(int(src[uvLine+x]), int(src[uvLine+x+1]), hd)
			pos := x * 4
			putNV12Pixel(dst, o0+pos, src[y0+x], blue, green, red)
			putNV12Pixel(dst, o0+pos+4, src[y0+x+1], blue, green, red)
			putNV12Pixel(dst, o1+pos, src[y1+x], blue, green, red)
			putNV12Pixel(dst, o1+pos+4, src[y1+x+1], blue, green, red)
		}
	}
	return true
}
func convertI420ToBGRA(dst, src []byte, w, h int) bool {
	if !yuvValidate(dst, src, w, h, w*h*3/2) {
		return false
	}
	hd := h >= 720
	ySize := w * h
	chromaSize := (w / 2) * (h / 2)
	uBase := ySize
	vBase := ySize + chromaSize
	for row := 0; row < h; row++ {
		yy := row * w
		uv := (row / 2) * (w / 2)
		output := row * w * 4
		for x := 0; x < w; x += 2 {
			u, v := int(src[uBase+uv+x/2]), int(src[vBase+uv+x/2])
			putYUV(dst, output+x*4, int(src[yy+x]), u, v, hd)
			putYUV(dst, output+(x+1)*4, int(src[yy+x+1]), u, v, hd)
		}
	}
	return true
}
func convertYUY2ToBGRA(dst, src []byte, w, h int) bool {
	stride := ((w*2 + 3) / 4) * 4
	if !yuvValidate(dst, src, w, h, stride*h) {
		return false
	}
	hd := h >= 720
	for row := 0; row < h; row++ {
		input := row * stride
		output := row * w * 4
		for x := 0; x < w; x += 2 {
			i := input + x*2
			y0, u, y1, v := int(src[i]), int(src[i+1]), int(src[i+2]), int(src[i+3])
			putYUV(dst, output+x*4, y0, u, v, hd)
			putYUV(dst, output+(x+1)*4, y1, u, v, hd)
		}
	}
	return true
}
