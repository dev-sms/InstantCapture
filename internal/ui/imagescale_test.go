package ui

import (
	"image"
	"image/color"
	"testing"
)

func TestBoxDownsampleAveragesBlocksAndPartialEdges(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 5, 3))
	for y := range 3 {
		for x := range 5 {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x * 40), G: uint8(y * 50), B: 7, A: 255})
		}
	}
	got := boxDownsampleRGBA(src, 2)
	if got.Bounds().Size() != image.Pt(3, 2) {
		t.Fatalf("size = %v, want 3x2", got.Bounds().Size())
	}
	checks := map[image.Point]color.RGBA{
		{0, 0}: {R: 20, G: 25, B: 7, A: 255},  // x 0,40 · y 0,50
		{2, 0}: {R: 160, G: 25, B: 7, A: 255}, // partial column x=4
		{1, 1}: {R: 100, G: 100, B: 7, A: 255},
		{2, 1}: {R: 160, G: 100, B: 7, A: 255}, // partial corner
	}
	for p, want := range checks {
		if c := got.RGBAAt(p.X, p.Y); c != want {
			t.Fatalf("pixel %v = %v, want %v", p, c, want)
		}
	}
}

func TestBoxDownsampleKeepsThinLinesVisible(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 400, 40))
	for y := range 40 {
		src.SetRGBA(201, y, color.RGBA{A: 255})
	}
	got := boxDownsampleRGBA(src, 4)
	if got.RGBAAt(50, 5).A == 0 {
		t.Fatal("a 1px line must still contribute to the reduced image")
	}
}

func TestBoxDownsampleSubImage(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	src.SetRGBA(4, 4, color.RGBA{R: 255, A: 255})
	sub := src.SubImage(image.Rect(4, 4, 8, 8)).(*image.RGBA)
	got := boxDownsampleRGBA(sub, 4)
	if c := got.RGBAAt(0, 0); c.R != 16 || c.A != 16 {
		t.Fatalf("sub-image corner = %v, want one of 16 pixels lit", c)
	}
}

func TestBoxDownsampleNRGBAIgnoresHiddenColor(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 0})
	got := boxDownsampleNRGBA(src, 2).RGBAAt(0, 0)
	if want := (color.RGBA{R: 128, A: 128}); got != want {
		t.Fatalf("pixel = %v, want premultiplied %v", got, want)
	}
}

func TestCanvasMipFactor(t *testing.T) {
	for _, tc := range []struct {
		scale float64
		want  int
	}{{1, 1}, {0.75, 1}, {0.5, 2}, {0.34, 2}, {0.33, 3}, {0.01, maxCanvasMipFactor}} {
		if got := canvasMipFactor(tc.scale); got != tc.want {
			t.Fatalf("canvasMipFactor(%v) = %d, want %d", tc.scale, got, tc.want)
		}
	}
}

func TestCanvasMipOperationCachesPerImageAndFactor(t *testing.T) {
	u := &windowUI{}
	img := image.NewRGBA(image.Rect(0, 0, 100, 60))
	if _, _, ok := u.canvasMipOperation(img, 0.8); ok {
		t.Fatal("no mip needed above half size")
	}
	_, factor, ok := u.canvasMipOperation(img, 0.4)
	if !ok || factor != 2 || u.canvasMip.img.Bounds().Size() != image.Pt(50, 30) {
		t.Fatalf("factor %v ok %v size %v", factor, ok, u.canvasMip.img.Bounds().Size())
	}
	first := u.canvasMip.img
	u.canvasMipOperation(img, 0.45)
	if u.canvasMip.img != first {
		t.Fatal("same image and factor should reuse the reduced copy")
	}
	u.releaseTransientImageCaches()
	if u.canvasMip.img != nil || u.canvasMip.src != nil {
		t.Fatal("hiding must release the reduced copy and its source reference")
	}
}

func TestCanvasUpscaleFactor(t *testing.T) {
	small := image.Pt(649, 547)
	for _, tc := range []struct {
		scale float64
		want  int
	}{{0.8, 1}, {1, 1}, {2, 1}, {1.37, 2}, {2.5, 3}} {
		if got := canvasUpscaleFactor(tc.scale, small); got != tc.want {
			t.Fatalf("canvasUpscaleFactor(%v) = %d, want %d", tc.scale, got, tc.want)
		}
	}
	if got := canvasUpscaleFactor(1.5, image.Pt(3840, 2160)); got != 1 {
		t.Fatalf("oversized enlargement = %d, want fallback 1", got)
	}
}

func TestCanvasMipOperationEnlargesFractionalZoomWithSharpBlocks(t *testing.T) {
	u := &windowUI{}
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.SetRGBA(1, 0, color.RGBA{R: 255, A: 255})
	_, drawScale, ok := u.canvasMipOperation(img, 1.6)
	if !ok || drawScale != 0.5 {
		t.Fatalf("drawScale %v ok %v, want 0.5 true", drawScale, ok)
	}
	got := u.canvasMip.img
	if got.Bounds().Size() != image.Pt(6, 4) {
		t.Fatalf("enlarged size = %v", got.Bounds().Size())
	}
	for y := range 4 {
		for x := range 6 {
			want := color.RGBA{}
			if x/2 == 1 && y/2 == 0 {
				want = color.RGBA{R: 255, A: 255}
			}
			if c := got.RGBAAt(x, y); c != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, c, want)
			}
		}
	}
	if _, _, ok := u.canvasMipOperation(img, 2); ok {
		t.Fatal("integer zoom draws the source directly with nearest sampling")
	}
}

func TestNearestUpscaleSubImage(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	src.SetRGBA(2, 2, color.RGBA{G: 255, A: 255})
	got := nearestUpscaleRGBA(src.SubImage(image.Rect(2, 2, 4, 4)).(*image.RGBA), 3)
	if got.Bounds().Size() != image.Pt(6, 6) || got.RGBAAt(2, 2).G != 255 || got.RGBAAt(3, 3).G != 0 {
		t.Fatalf("sub-image enlargement wrong: size %v", got.Bounds().Size())
	}
}

func TestResizeHighQualityFitsBounds(t *testing.T) {
	big := resizeHighQuality(image.NewRGBA(image.Rect(0, 0, 3840, 2160)), image.Pt(320, 320))
	if big.Bounds().Size() != image.Pt(320, 180) {
		t.Fatalf("size = %v", big.Bounds().Size())
	}
	small := resizeHighQuality(image.NewNRGBA(image.Rect(0, 0, 50, 40)), image.Pt(320, 320))
	if small.Bounds().Size() != image.Pt(320, 256) {
		t.Fatalf("small size = %v", small.Bounds().Size())
	}
}

func TestResizeHighQualityEnlargesSmallSourceAsSharpBlocks(t *testing.T) {
	ring := color.NRGBA{R: 0x95, G: 0x86, B: 0x3A, A: 255}
	yellow := color.NRGBA{R: 0xFF, G: 0xEC, B: 0x01, A: 255}
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			c := ring
			if x >= 1 && x <= 2 && y >= 1 && y <= 2 {
				c = yellow
			}
			src.SetNRGBA(x, y, c)
		}
	}
	rgba := func(c color.NRGBA) color.RGBA { return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A} }

	got := resizeHighQuality(src, image.Pt(194, 181))
	if got.Bounds().Size() != image.Pt(181, 181) {
		t.Fatalf("size = %v, want 181x181", got.Bounds().Size())
	}
	// Each source pixel spans about 45 output pixels; a bilinear stretch would
	// blend across that whole span, sharp blocks only at the seam.
	for _, x := range []int{2, 40, 141, 178} {
		if c := got.RGBAAt(x, 70); c != rgba(ring) {
			t.Fatalf("ring pixel (%d,70) = %v, want %v", x, c, ring)
		}
	}
	for _, x := range []int{50, 90, 130} {
		if c := got.RGBAAt(x, 70); c != rgba(yellow) {
			t.Fatalf("yellow pixel (%d,70) = %v, want %v", x, c, yellow)
		}
	}

	exact := resizeHighQuality(src, image.Pt(184, 184))
	for y := range 184 {
		for x := range 184 {
			if c, want := exact.RGBAAt(x, y), rgba(src.NRGBAAt(x/46, y/46)); c != want {
				t.Fatalf("whole-number enlargement pixel (%d,%d) = %v, want %v", x, y, c, want)
			}
		}
	}
}

func BenchmarkBoxDownsample4K(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 3840, 2160))
	for b.Loop() {
		boxDownsampleRGBA(src, 2)
	}
}

func BenchmarkResizeHighQuality4KToHover(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 3840, 2160))
	for b.Loop() {
		resizeHighQuality(src, image.Pt(1080, 720))
	}
}

func BenchmarkResizeHighQualityRGBA4KToHover(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 3840, 2160))
	for b.Loop() {
		resizeHighQuality(src, image.Pt(1080, 720))
	}
}

func BenchmarkResizeHighQuality4KToThumb(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 3840, 2160))
	for b.Loop() {
		resizeHighQuality(src, image.Pt(192, 156))
	}
}
