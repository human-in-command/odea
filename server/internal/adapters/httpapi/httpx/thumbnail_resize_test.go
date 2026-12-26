package httpx

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

var benchmarkResizeSink image.Image

func testNRGBA(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*7 + y*13) % 256),
				G: uint8((x*11 + y*3) % 256),
				B: uint8((x*5 + y*17) % 256),
				A: uint8([]byte{0, 1, 64, 128, 254, 255}[(x+y)%6]),
			})
		}
	}
	return img
}

func testRGBA(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			a := uint8((x*7 + y*13) % 256)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(uint16(a) * uint16(x%17) / 16),
				G: uint8(uint16(a) * uint16(y%19) / 18),
				B: uint8(uint16(a) * uint16((x+y)%23) / 22),
				A: a,
			})
		}
	}
	return img
}

func testYCbCr(width, height int) *image.YCbCr {
	img := image.NewYCbCr(image.Rect(0, 0, width, height), image.YCbCrSubsampleRatio420)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			c := color.YCbCr{
				Y:  uint8((x*7 + y*13) % 256),
				Cb: uint8((x*11 + y*3) % 256),
				Cr: uint8((x*5 + y*17) % 256),
			}
			img.Y[img.YOffset(x, y)] = c.Y
			ci := img.COffset(x, y)
			img.Cb[ci] = c.Cb
			img.Cr[ci] = c.Cr
		}
	}
	return img
}

func thumbnailResizeDims(sw, sh, maxSide int) (dw, dh int) {
	if sw >= sh {
		dw = maxSide
		dh = max(1, sh*maxSide/sw)
	} else {
		dh = maxSide
		dw = max(1, sw*maxSide/sh)
	}
	return dw, dh
}

func genericResizeReference(src image.Image, maxSide int) *image.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := thumbnailResizeDims(sw, sh, maxSide)
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

func TestResizeImageMaxSideFastPathsMatchGeneric(t *testing.T) {
	tests := []struct {
		name string
		src  image.Image
		max  int
	}{
		{"nrgba", testNRGBA(640, 360), 200},
		{"rgba", testRGBA(640, 360), 200},
		{"ycbcr420", testYCbCr(640, 360), 200},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ResizeImageMaxSide(tc.src, tc.max)
			want := genericResizeReference(tc.src, tc.max)
			gotNRGBA, ok := got.(*image.NRGBA)
			if !ok {
				t.Fatalf("ResizeImageMaxSide returned %T, want *image.NRGBA", got)
			}
			if gotNRGBA.Bounds() != want.Bounds() {
				t.Fatalf("bounds = %v, want %v", gotNRGBA.Bounds(), want.Bounds())
			}
			if !bytes.Equal(gotNRGBA.Pix, want.Pix) {
				for i := range gotNRGBA.Pix {
					if gotNRGBA.Pix[i] != want.Pix[i] {
						pixel := (i / 4) * 4
						x := (pixel / 4) % gotNRGBA.Rect.Dx()
						y := pixel / (4 * gotNRGBA.Rect.Dx())
						t.Fatalf("first mismatch at (%d,%d): got %v want %v", x, y, gotNRGBA.Pix[pixel:pixel+4], want.Pix[pixel:pixel+4])
					}
				}
				t.Fatal("typed resize output differs from the generic At/Set reference")
			}
		})
	}
}

func BenchmarkResizeImageMaxSide(b *testing.B) {
	srcs := []struct {
		name string
		src  image.Image
	}{
		{"nrgba", testNRGBA(1920, 1080)},
		{"rgba", testRGBA(1920, 1080)},
		{"ycbcr420", testYCbCr(1920, 1080)},
	}
	for _, tc := range srcs {
		b.Run("typed/"+tc.name, func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchmarkResizeSink = ResizeImageMaxSide(tc.src, 480)
			}
		})
		b.Run("generic/"+tc.name, func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchmarkResizeSink = genericResizeReference(tc.src, 480)
			}
		})
	}
}
