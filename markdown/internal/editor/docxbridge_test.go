package editor

import (
	"bytes"

	"image"
	"image/color"
	"image/png"

	"testing"
)

func countNonBackgroundPixels(t *testing.T, pngBytes []byte) (img image.Image, nonBg int) {
	t.Helper()
	decoded, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	b := decoded.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		t.Fatalf("invalid PNG dimensions: %v", b)
	}
	corner := color.NRGBAModel.Convert(decoded.At(b.Min.X, b.Min.Y)).(color.NRGBA)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			if c != corner {
				nonBg++
			}
		}
	}
	return decoded, nonBg
}
