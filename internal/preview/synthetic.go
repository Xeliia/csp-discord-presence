package preview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// SyntheticPNG generates a small, recognizable 256x256 PNG test image in memory
// for verifying Supabase Storage upload, signed URL delivery, Discord caching,
// and cleanup without capturing real artwork.
func SyntheticPNG() ([]byte, error) {
	const size = 256
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Crisp border frame
			if x < 12 || x >= size-12 || y < 12 || y >= size-12 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
				continue
			}

			// Centered rounded-feel diamond emblem so Discord renders a clear test mark
			dx := x - size/2
			dy := y - size/2
			if dx < 0 {
				dx = -dx
			}
			if dy < 0 {
				dy = -dy
			}
			if dx+dy < 64 {
				img.SetNRGBA(x, y, color.NRGBA{R: 245, G: 196, B: 81, A: 255})
				continue
			}

			// Smooth dark slate-to-teal gradient background
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(24 + x/6),
				G: uint8(42 + y/3),
				B: uint8(96 + (x+y)/6),
				A: 255,
			})
		}
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
