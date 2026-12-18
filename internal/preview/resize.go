package preview

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
)

var thumbnailSides = []int{512, 384, 256, 192, 128}

// EncodeThumbnailPNG downsamples top-down 32-bit BGRA pixels into a PNG that
// preserves aspect ratio and fits within MaxImageBytes.
func EncodeThumbnailPNG(bgra []byte, srcW, srcH int) ([]byte, error) {
	if srcW <= 0 || srcH <= 0 {
		return nil, errors.New("capture dimensions must be positive")
	}
	if len(bgra) < srcW*srcH*4 {
		return nil, fmt.Errorf("capture buffer too short: got %d, need %d", len(bgra), srcW*srcH*4)
	}

	defaultEnc := png.Encoder{CompressionLevel: png.DefaultCompression}
	bestEnc := png.Encoder{CompressionLevel: png.BestCompression}
	var buf bytes.Buffer
	for _, maxSide := range thumbnailSides {
		dstW, dstH := fitBounds(srcW, srcH, maxSide)
		img := downsampleBGRA(bgra, srcW, srcH, dstW, dstH)
		buf.Reset()
		if err := defaultEnc.Encode(&buf, img); err != nil {
			return nil, err
		}
		if buf.Len() <= MaxImageBytes {
			return bytes.Clone(buf.Bytes()), nil
		}
		buf.Reset()
		if err := bestEnc.Encode(&buf, img); err != nil {
			return nil, err
		}
		if buf.Len() <= MaxImageBytes {
			return bytes.Clone(buf.Bytes()), nil
		}
	}
	return nil, fmt.Errorf("thumbnail exceeds %d byte limit even at smallest size", MaxImageBytes)
}

// EncodeSnapshotJPEG downsamples top-down 32-bit BGRA pixels into a JPEG
// suitable for previewing Paint's full window inside the Settings UI.
func EncodeSnapshotJPEG(bgra []byte, srcW, srcH, maxSide int) ([]byte, error) {
	if srcW <= 0 || srcH <= 0 {
		return nil, errors.New("capture dimensions must be positive")
	}
	if len(bgra) < srcW*srcH*4 {
		return nil, fmt.Errorf("capture buffer too short: got %d, need %d", len(bgra), srcW*srcH*4)
	}
	if maxSide <= 0 {
		maxSide = 1280
	}
	dstW, dstH := fitBounds(srcW, srcH, maxSide)
	img := downsampleBGRA(bgra, srcW, srcH, dstW, dstH)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fitBounds(srcW, srcH, maxSide int) (int, int) {
	if srcW <= maxSide && srcH <= maxSide {
		return srcW, srcH
	}
	if srcW >= srcH {
		dstW := maxSide
		dstH := max(1, (srcH*maxSide+srcW/2)/srcW)
		return dstW, dstH
	}
	dstH := maxSide
	dstW := max(1, (srcW*maxSide+srcH/2)/srcH)
	return dstW, dstH
}

func downsampleBGRA(bgra []byte, srcW, srcH, dstW, dstH int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	srcStride := srcW * 4
	dstStride := img.Stride
	pix := img.Pix
	for dy := 0; dy < dstH; dy++ {
		sy0 := (dy * srcH) / dstH
		sy1 := ((dy + 1) * srcH) / dstH
		if sy1 <= sy0 {
			sy1 = min(srcH, sy0+1)
		}
		dstRow := dy * dstStride
		for dx := 0; dx < dstW; dx++ {
			sx0 := (dx * srcW) / dstW
			sx1 := ((dx + 1) * srcW) / dstW
			if sx1 <= sx0 {
				sx1 = min(srcW, sx0+1)
			}
			var rSum, gSum, bSum, count int
			for sy := sy0; sy < sy1; sy++ {
				rowOff := sy * srcStride
				end := rowOff + sx1*4
				for p := rowOff + sx0*4; p < end; p += 4 {
					_ = bgra[p+2]
					bSum += int(bgra[p])
					gSum += int(bgra[p+1])
					rSum += int(bgra[p+2])
					count++
				}
			}
			off := dstRow + dx*4
			_ = pix[off+3]
			pix[off] = uint8(rSum / count)
			pix[off+1] = uint8(gSum / count)
			pix[off+2] = uint8(bSum / count)
			pix[off+3] = 255
		}
	}
	return img
}
