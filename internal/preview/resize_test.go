package preview

import (
	"bytes"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestEncodeThumbnailPNGAspectAndBounds(t *testing.T) {
	// Wide 1600x800 solid image -> should scale to 512x256.
	w, h := 1600, 800
	bgra := make([]byte, w*h*4)
	for i := 0; i < len(bgra); i += 4 {
		bgra[i] = 40    // B
		bgra[i+1] = 120 // G
		bgra[i+2] = 220 // R
		bgra[i+3] = 255
	}
	out, err := EncodeThumbnailPNG(bgra, w, h)
	if err != nil {
		t.Fatalf("EncodeThumbnailPNG wide failed: %v", err)
	}
	if len(out) > MaxImageBytes {
		t.Fatalf("wide PNG size %d > %d", len(out), MaxImageBytes)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 512 || img.Bounds().Dy() != 256 {
		t.Fatalf("got %dx%d, want 512x256", img.Bounds().Dx(), img.Bounds().Dy())
	}

	// Tall 400x1000 image -> should scale to 205x512.
	tw, th := 400, 1000
	tall := make([]byte, tw*th*4)
	outTall, err := EncodeThumbnailPNG(tall, tw, th)
	if err != nil {
		t.Fatalf("EncodeThumbnailPNG tall failed: %v", err)
	}
	imgTall, err := png.Decode(bytes.NewReader(outTall))
	if err != nil {
		t.Fatal(err)
	}
	if imgTall.Bounds().Dx() != 205 || imgTall.Bounds().Dy() != 512 {
		t.Fatalf("got %dx%d, want 205x512", imgTall.Bounds().Dx(), imgTall.Bounds().Dy())
	}
}

func TestEncodeThumbnailPNGStepDownHighEntropy(t *testing.T) {
	// Deterministic pseudo-random pixels that exceed 256 KiB at 512x512 so
	// EncodeThumbnailPNG must step down to a smaller maxSide cleanly.
	w, h := 600, 600
	bgra := make([]byte, w*h*4)
	var state uint32 = 0x12345678
	for i := 0; i < len(bgra); i += 4 {
		state = state*1664525 + 1013904223
		bgra[i] = byte(state)
		bgra[i+1] = byte(state >> 8)
		bgra[i+2] = byte(state >> 16)
		bgra[i+3] = 255
	}
	out, err := EncodeThumbnailPNG(bgra, w, h)
	if err != nil {
		t.Fatalf("EncodeThumbnailPNG step-down failed: %v", err)
	}
	if len(out) == 0 || len(out) > MaxImageBytes {
		t.Fatalf("unexpected PNG size %d (limit %d)", len(out), MaxImageBytes)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() >= 512 {
		t.Fatalf("expected step-down below 512px for incompressible noise, got %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestEncodeThumbnailPNGValidation(t *testing.T) {
	if _, err := EncodeThumbnailPNG(nil, 0, 10); err == nil {
		t.Fatal("expected error for non-positive dimensions")
	}
	if _, err := EncodeThumbnailPNG([]byte{1, 2, 3}, 10, 10); err == nil {
		t.Fatal("expected error for short buffer")
	}
}

func TestEncodeSnapshotJPEGAspectAndClamp(t *testing.T) {
	w, h := 1920, 1080
	bgra := make([]byte, w*h*4)
	for i := 0; i < len(bgra); i += 4 {
		bgra[i] = 30
		bgra[i+1] = 80
		bgra[i+2] = 200
		bgra[i+3] = 255
	}
	out, err := EncodeSnapshotJPEG(bgra, w, h, 1280)
	if err != nil {
		t.Fatalf("EncodeSnapshotJPEG failed: %v", err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("jpeg.Decode failed: %v", err)
	}
	if img.Bounds().Dx() != 1280 || img.Bounds().Dy() != 720 {
		t.Fatalf("got %dx%d, want 1280x720", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if _, err := EncodeSnapshotJPEG(nil, 0, 10, 1280); err == nil {
		t.Fatal("expected error for invalid dimensions")
	}
}

func benchmarkBGRA(w, h int) []byte {
	bgra := make([]byte, w*h*4)
	var state uint32 = 0x12345678
	for i := 0; i < len(bgra); i += 4 {
		state = state*1664525 + 1013904223
		bgra[i] = byte((i / 4) & 0xff)
		bgra[i+1] = byte(((i / 4) >> 4) & 0xff)
		bgra[i+2] = byte((state >> 20) & 0x3f)
		bgra[i+3] = 255
	}
	return bgra
}

func BenchmarkEncodeThumbnailPNG(b *testing.B) {
	bgra := benchmarkBGRA(1920, 1080)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out, err := EncodeThumbnailPNG(bgra, 1920, 1080)
		if err != nil {
			b.Fatal(err)
		}
		if len(out) == 0 {
			b.Fatal("empty png")
		}
	}
}

func BenchmarkEncodeSnapshotJPEG(b *testing.B) {
	bgra := benchmarkBGRA(1920, 1080)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out, err := EncodeSnapshotJPEG(bgra, 1920, 1080, 1280)
		if err != nil {
			b.Fatal(err)
		}
		if len(out) == 0 {
			b.Fatal("empty jpeg")
		}
	}
}
