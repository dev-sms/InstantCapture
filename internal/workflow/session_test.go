package workflow

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"instantcapture/internal/editor"
)

func solidSnapshot(origin image.Point, size image.Point, c color.RGBA) CaptureSnapshot {
	img := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	return CaptureSnapshot{VirtualScreen: image.Rectangle{Min: origin, Max: origin.Add(size)}, Image: img}
}

func TestFreeformCaptureErasesColorOutsideSelection(t *testing.T) {
	c := NewController(nil)
	if err := c.BeginCaptureFromSnapshot(solidSnapshot(image.Point{}, image.Pt(100, 100), color.RGBA{40, 90, 160, 255})); err != nil {
		t.Fatal(err)
	}
	polygon := []image.Point{{50, 0}, {99, 99}, {0, 99}}
	if err := c.CommitFreeformSelection(image.Rect(0, 0, 100, 100), polygon); err != nil {
		t.Fatal(err)
	}
	if got := c.CapturedImage.(*image.RGBA).RGBAAt(2, 2); got != (color.RGBA{}) {
		t.Fatalf("outside pixel = %v, want fully erased", got)
	}

	path := filepath.Join(t.TempDir(), "capture.jpg")
	if err := c.SaveImage(path); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := jpeg.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := img.At(2, 2).RGBA(); r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Fatalf("JPEG outside pixel = %d,%d,%d, want white", r>>8, g>>8, b>>8)
	}
}

func TestDiscardedCaptureRestoresInterruptedEdit(t *testing.T) {
	c := NewController(nil)
	if err := c.BeginCaptureFromSnapshot(solidSnapshot(image.Pt(-50, 10), image.Pt(100, 100), color.RGBA{1, 2, 3, 255})); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitImageSelection(image.Rect(10, 10, 90, 90)); err != nil {
		t.Fatal(err)
	}
	rect := editor.Rect{Min: editor.Point{X: 1, Y: 1}, Max: editor.Point{X: 50, Y: 50}}
	if err := c.AddAnnotation(editor.ToolRectangle, nil, rect); err != nil {
		t.Fatal(err)
	}
	img, screen, session := c.CapturedImage, c.VirtualScreen, c.SessionID()

	if err := c.BeginCaptureFromSnapshot(solidSnapshot(image.Point{}, image.Pt(30, 30), color.RGBA{9, 9, 9, 255})); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitImageSelection(image.Rect(200, 200, 210, 210)); err == nil {
		t.Fatal("selection outside the screen should fail")
	}
	c.DiscardSelectionCapture()

	if c.Mode != ModeEditing || c.CapturedImage != img || c.VirtualScreen != screen || len(c.Editor.Annotations) != 1 {
		t.Fatalf("mode=%v screen=%v annotations=%d", c.Mode, c.VirtualScreen, len(c.Editor.Annotations))
	}
	if c.SessionID() != session {
		t.Fatal("restoring the same edit must keep its session ID")
	}
	if !c.UndoEdit() || len(c.Editor.Annotations) != 0 || !c.RedoEdit() || len(c.Editor.Annotations) != 1 {
		t.Fatal("undo history was not restored")
	}
}

func TestCommittedCaptureReplacesInterruptedEdit(t *testing.T) {
	c := NewController(nil)
	if err := c.CommitImportedImage(image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	session := c.SessionID()
	if err := c.BeginCaptureFromSnapshot(solidSnapshot(image.Point{}, image.Pt(30, 30), color.RGBA{9, 9, 9, 255})); err != nil {
		t.Fatal(err)
	}
	if err := c.CommitFullScreenSelection(); err != nil {
		t.Fatal(err)
	}
	if !c.HasSuspendedSession() || c.SessionID() == session {
		t.Fatal("a committed capture should be a new session over the interrupted edit")
	}
	c.KeepCapture()
	c.DiscardSelectionCapture()
	if got := c.CapturedImage.Bounds().Size(); got != image.Pt(30, 30) {
		t.Fatalf("image after late discard = %v", got)
	}
}
