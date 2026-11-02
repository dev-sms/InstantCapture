package exporter

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

type bufferWriterAt []byte

func (b bufferWriterAt) WriteAt(data []byte, offset int64) (int, error) {
	return copy(b[offset:], data), nil
}

func clipboardTestImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 7), G: uint8(y * 11), B: 90, A: 255})
		}
	}
	return img
}

func TestEncodeClipboardPNGKeepsPixelsAndRegistersPNGFormat(t *testing.T) {
	src := clipboardTestImage(40, 30)
	src.SetRGBA(0, 0, color.RGBA{})
	payload, err := encodeClipboard(src, ClipboardOptions{Format: ClipboardPNG, ScalePercent: 100})
	if err != nil {
		t.Fatal(err)
	}
	if payload.formatName != "PNG" {
		t.Fatalf("format name = %q, want PNG", payload.formatName)
	}
	decoded, err := png.Decode(bytes.NewReader(payload.encoded))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Size() != src.Bounds().Size() {
		t.Fatalf("decoded size = %v", decoded.Bounds().Size())
	}
	if _, _, _, a := decoded.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("PNG copy lost transparency, alpha = %d", a)
	}
	if payload.pixels != src {
		t.Fatal("unscaled PNG copy should reuse the rendered image instead of duplicating it")
	}
}

func TestEncodeClipboardJPEGFlattensTransparencyOnWhite(t *testing.T) {
	src := clipboardTestImage(32, 32)
	for y := range 16 {
		for x := range 16 {
			src.SetRGBA(x, y, color.RGBA{})
		}
	}
	payload, err := encodeClipboard(src, ClipboardOptions{Format: ClipboardJPEG, JPEGQuality: 90, ScalePercent: 100})
	if err != nil {
		t.Fatal(err)
	}
	if payload.formatName != "JFIF" {
		t.Fatalf("format name = %q, want JFIF", payload.formatName)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(payload.encoded))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := decoded.At(4, 4).RGBA()
	if r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Fatalf("transparent area should become white, got %d %d %d", r>>8, g>>8, b>>8)
	}
	if got := payload.pixels.RGBAAt(4, 4); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("bitmap fallback should match the flattened JPEG source, got %v", got)
	}
}

func TestEncodeClipboardScalesBothEncodedAndBitmap(t *testing.T) {
	src := clipboardTestImage(200, 101)
	payload, err := encodeClipboard(src, ClipboardOptions{Format: ClipboardJPEG, JPEGQuality: 80, ScalePercent: 50})
	if err != nil {
		t.Fatal(err)
	}
	want := image.Pt(100, 51)
	if got := payload.pixels.Bounds().Size(); got != want {
		t.Fatalf("bitmap size = %v, want %v", got, want)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(payload.encoded))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != want.X || cfg.Height != want.Y {
		t.Fatalf("jpeg size = %dx%d, want %v", cfg.Width, cfg.Height, want)
	}
}

func TestScaledSize(t *testing.T) {
	cases := []struct {
		size    image.Point
		percent int
		want    image.Point
	}{
		{image.Pt(1682, 923), 100, image.Pt(1682, 923)},
		{image.Pt(1682, 923), 0, image.Pt(1682, 923)},
		{image.Pt(1682, 923), 50, image.Pt(841, 462)},
		{image.Pt(3, 3), 10, image.Pt(1, 1)},
	}
	for _, tc := range cases {
		if got := ScaledSize(tc.size, tc.percent); got != tc.want {
			t.Fatalf("ScaledSize(%v, %d) = %v, want %v", tc.size, tc.percent, got, tc.want)
		}
	}
}

func TestWriteDIBV5IsBottomUpBGRA(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	img.SetRGBA(1, 1, color.RGBA{R: 40, G: 50, B: 60, A: 255})
	buf := make(bufferWriterAt, dibV5Size(img))
	if err := writeDIBV5(buf, img); err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if le.Uint32(buf[0:]) != dibV5HeaderSize || int32(le.Uint32(buf[4:])) != 2 || int32(le.Uint32(buf[8:])) != 2 {
		t.Fatalf("unexpected header size/width/height: %v", buf[:12])
	}
	if le.Uint16(buf[14:]) != 32 {
		t.Fatalf("bit count = %d, want 32", le.Uint16(buf[14:]))
	}
	pixels := buf[dibV5HeaderSize:]
	// First stored row is the bottom image row; its second pixel is (1,1).
	if got := [4]byte(pixels[4:8]); got != [4]byte{60, 50, 40, 255} {
		t.Fatalf("bottom row pixel = %v", got)
	}
	// Second stored row is the top image row; its first pixel is (0,0).
	if got := [4]byte(pixels[8:12]); got != [4]byte{30, 20, 10, 255} {
		t.Fatalf("top row pixel = %v", got)
	}
}
