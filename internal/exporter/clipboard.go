package exporter

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"

	xdraw "golang.org/x/image/draw"
)

type ClipboardFormat string

const (
	ClipboardPNG  ClipboardFormat = "png"
	ClipboardJPEG ClipboardFormat = "jpeg"
)

type ClipboardOptions struct {
	Format       ClipboardFormat
	JPEGQuality  int
	ScalePercent int
}

// clipboardPayload pairs the encoded file bytes, published under a registered
// format name that Office and browsers read verbatim, with the pixels for the
// CF_DIBV5 fallback that every other Windows app understands.
type clipboardPayload struct {
	formatName string
	encoded    []byte
	pixels     *image.RGBA
}

func CopyImage(img image.Image, opts ClipboardOptions) error {
	payload, err := encodeClipboard(img, opts)
	if err != nil {
		return err
	}
	return writeClipboard(payload)
}

func ScaledSize(size image.Point, percent int) image.Point {
	if percent <= 0 || percent >= 100 {
		return size
	}
	scale := func(v int) int {
		return max(1, int(math.Round(float64(v)*float64(percent)/100)))
	}
	return image.Pt(scale(size.X), scale(size.Y))
}

func encodeClipboard(img image.Image, opts ClipboardOptions) (clipboardPayload, error) {
	if img == nil {
		return clipboardPayload{}, fmt.Errorf("image is nil")
	}
	pixels := scaleImage(img, opts.ScalePercent)
	var buf bytes.Buffer
	if opts.Format == ClipboardJPEG {
		pixels = flattenOnWhite(pixels)
		if err := jpeg.Encode(&buf, pixels, &jpeg.Options{Quality: opts.JPEGQuality}); err != nil {
			return clipboardPayload{}, fmt.Errorf("encode jpeg: %w", err)
		}
		return clipboardPayload{formatName: "JFIF", encoded: buf.Bytes(), pixels: pixels}, nil
	}
	if err := png.Encode(&buf, pixels); err != nil {
		return clipboardPayload{}, fmt.Errorf("encode png: %w", err)
	}
	return clipboardPayload{formatName: "PNG", encoded: buf.Bytes(), pixels: pixels}, nil
}

func scaleImage(img image.Image, percent int) *image.RGBA {
	bounds := img.Bounds()
	size := ScaledSize(bounds.Size(), percent)
	if size == bounds.Size() {
		if rgba, ok := img.(*image.RGBA); ok && bounds.Min == (image.Point{}) {
			return rgba
		}
		dst := image.NewRGBA(image.Rectangle{Max: size})
		draw.Draw(dst, dst.Bounds(), img, bounds.Min, draw.Src)
		return dst
	}
	dst := image.NewRGBA(image.Rectangle{Max: size})
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, xdraw.Src, nil)
	return dst
}

func flattenOnWhite(img image.Image) *image.RGBA {
	background := image.NewRGBA(image.Rectangle{Max: img.Bounds().Size()})
	draw.Draw(background, background.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(background, background.Bounds(), img, img.Bounds().Min, draw.Over)
	return background
}

const dibV5HeaderSize = 124

func dibV5Size(img *image.RGBA) int {
	size := img.Bounds().Size()
	return dibV5HeaderSize + 4*size.X*size.Y
}

// writeDIBV5 emits a bottom-up 32bpp BGRA bitmap row by row so the caller can
// stream it straight into clipboard memory without a second full-size copy.
func writeDIBV5(w io.WriterAt, img *image.RGBA) error {
	size := img.Bounds().Size()
	header := struct {
		Size                                       uint32
		Width, Height                              int32
		Planes, BitCount                           uint16
		Compression, SizeImage                     uint32
		XPelsPerMeter, YPelsPerMeter               int32
		ClrUsed, ClrImportant                      uint32
		RedMask, GreenMask, BlueMask, AlphaMask    uint32
		CSType                                     uint32
		Endpoints                                  [36]byte
		GammaRed, GammaGreen, GammaBlue            uint32
		Intent, ProfileData, ProfileSize, Reserved uint32
	}{
		Size:      dibV5HeaderSize,
		Width:     int32(size.X),
		Height:    int32(size.Y),
		Planes:    1,
		BitCount:  32,
		SizeImage: uint32(4 * size.X * size.Y),
		RedMask:   0x00ff0000,
		GreenMask: 0x0000ff00,
		BlueMask:  0x000000ff,
		AlphaMask: 0xff000000,
		CSType:    0x73524742, // LCS_sRGB
		Intent:    4,          // LCS_GM_IMAGES
	}
	var hdr bytes.Buffer
	if err := binary.Write(&hdr, binary.LittleEndian, header); err != nil {
		return err
	}
	if _, err := w.WriteAt(hdr.Bytes(), 0); err != nil {
		return err
	}
	row := make([]byte, 4*size.X)
	for y := range size.Y {
		src := img.Pix[(size.Y-1-y)*img.Stride:]
		for x := range size.X {
			i := 4 * x
			row[i], row[i+1], row[i+2], row[i+3] = src[i+2], src[i+1], src[i], src[i+3]
		}
		if _, err := w.WriteAt(row, int64(dibV5HeaderSize+y*len(row))); err != nil {
			return err
		}
	}
	return nil
}
