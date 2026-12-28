package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// Uniform image implementing image.Image, without allocating an input raster.
type solidFixture struct{ size int }

func (s solidFixture) ColorModel() color.Model { return color.NRGBAModel }
func (s solidFixture) Bounds() image.Rectangle { return image.Rect(0, 0, s.size, s.size) }
func (s solidFixture) At(_, _ int) color.Color { return color.NRGBA{72, 122, 152, 255} }
func (s solidFixture) Opaque() bool            { return true }

func TestRC3LargeNativeImage(t *testing.T) {
	sizes := []int{4096}
	if os.Getenv("LCHUANG_STRESS_8K") == "1" {
		sizes = append(sizes, 8192)
	}
	for _, size := range sizes {
		t.Run(map[int]string{4096: "4K", 8192: "8K"}[size], func(t *testing.T) {
			var raw bytes.Buffer
			if e := png.Encode(&raw, solidFixture{size}); e != nil {
				t.Fatal(e)
			}
			in, im, e := decodeVerified(raw.Bytes())
			if e != nil {
				t.Fatal(e)
			}
			out, a, e := processVerifiedImage(in, im, Spec{Format: "png"}, RequestPlan{TargetWidth: size, TargetHeight: size})
			if e != nil || a.Width != size || a.Height != size || a.Transformed || !bytes.Equal(out, raw.Bytes()) {
				t.Fatal(a, e)
			}
		})
	}
}
