package ui

import (
	"image"
	"image/color"
	"testing"
)

func TestResizeImageSmoothBlendsNeighbours(t *testing.T) {
	src := image.NewRGBA(image.Rect(5, 5, 7, 6))
	src.SetRGBA(5, 5, color.RGBA{A: 255})
	src.SetRGBA(6, 5, color.RGBA{R: 200, G: 200, B: 200, A: 255})

	dst := resizeImageSmooth(src, 4, 2)
	if got := dst.Bounds(); got.Dx() != 4 || got.Dy() != 2 {
		t.Fatalf("size = %v, want 4x2", got)
	}
	for x, want := range []uint8{0, 50, 150, 200} {
		if r, _, _, _ := dst.At(x, 1).RGBA(); uint8(r>>8) != want {
			t.Fatalf("pixel %d = %d, want %d", x, uint8(r>>8), want)
		}
	}
}

func TestResizeImageSmoothAveragesWhenShrinking(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			value := uint8((x + y) % 2 * 200)
			src.SetRGBA(x, y, color.RGBA{R: value, G: value, B: value, A: 255})
		}
	}
	dst := resizeImageSmooth(src, 8, 8)
	for i := 0; i < len(dst.Pix); i += 4 {
		if value := dst.Pix[i]; value < 90 || value > 110 {
			t.Fatalf("pixel %d = %d, want about 100", i/4, value)
		}
	}
}

func TestDitherToPaletteAdaptsToDarkImages(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x / 4), G: uint8(y / 4), B: uint8(20 + x/2 + y/2), A: 255})
		}
	}
	dst := ditherToPalette(src, 256)
	if len(dst.Palette) > 256 {
		t.Fatalf("palette has %d colors", len(dst.Palette))
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			want, got := src.RGBAAt(x, y), dst.At(x, y).(color.RGBA)
			for _, d := range []int{int(want.R) - int(got.R), int(want.G) - int(got.G), int(want.B) - int(got.B)} {
				if d < -12 || d > 12 {
					t.Fatalf("pixel %d,%d = %v, want close to %v", x, y, got, want)
				}
			}
		}
	}
}

func TestDitherToPaletteKeepsSingleColor(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 3))
	want := color.RGBA{R: 10, G: 20, B: 30, A: 255}
	for i := range 9 {
		src.SetRGBA(i%3, i/3, want)
	}
	if got := ditherToPalette(src, 256).At(1, 1); got != want {
		t.Fatalf("color = %v, want %v", got, want)
	}
}
