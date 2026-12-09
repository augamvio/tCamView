package main

// frameRect uses pixel coordinates; geometry is independent of Windows APIs.
const (
	pictureZoom       = 0
	pictureStretch    = 1
	pictureCenter     = 2
	pictureAltStretch = 3
)

type frameRect struct{ X, Y, W, H int }
type frameGeometry struct{ Src, Dst frameRect }

func renderGeometry(srcW, srcH, dstW, dstH, mode, crop int) frameGeometry {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 {
		return frameGeometry{}
	}
	if crop < 0 {
		crop = 0
	}
	// Original C# tCamView increased cropSize by 5 source-image pixels.
	// Limit the crop so the visible image never becomes zero-sized.
	if crop > srcW*45/100 {
		crop = srcW * 45 / 100
	}
	sx, sy := crop, crop*srcH/srcW
	sw, sh := srcW-2*sx, srcH-2*sy
	if sw < 1 {
		sw = 1
	}
	if sh < 1 {
		sh = 1
	}
	src := frameRect{sx, sy, sw, sh}
	dst := frameRect{0, 0, dstW, dstH}
	switch mode {
	case pictureZoom:
		if int64(sw)*int64(dstH) > int64(sh)*int64(dstW) {
			dst.H = dstW * sh / sw
			dst.Y = (dstH - dst.H) / 2
		} else {
			dst.W = dstH * sw / sh
			dst.X = (dstW - dst.W) / 2
		}
	case pictureCenter:
		// The original application scales a cropped image back to native size
		// in Center mode, so cropping still feels like zooming in.
		logicalW, logicalH := sw, sh
		if crop > 0 {
			logicalW, logicalH = srcW, srcH
		}
		if logicalW > dstW {
			off := (logicalW - dstW) / 2
			src.X += off * src.W / logicalW
			src.W = dstW * src.W / logicalW
			dst.W = dstW
		} else {
			dst.X = (dstW - logicalW) / 2
			dst.W = logicalW
		}
		if logicalH > dstH {
			off := (logicalH - dstH) / 2
			src.Y += off * src.H / logicalH
			src.H = dstH * src.H / logicalH
			dst.H = dstH
		} else {
			dst.Y = (dstH - logicalH) / 2
			dst.H = logicalH
		}
	case pictureAltStretch:
		if int64(sw)*int64(dstH) > int64(sh)*int64(dstW) {
			wantW := sh * dstW / dstH
			if wantW < 1 {
				wantW = 1
			}
			src.X += (sw - wantW) / 2
			src.W = wantW
		} else {
			wantH := sw * dstH / dstW
			if wantH < 1 {
				wantH = 1
			}
			src.Y += (sh - wantH) / 2
			src.H = wantH
		}
	case pictureStretch: // nonuniform scale
	}
	return frameGeometry{Src: src, Dst: dst}
}
