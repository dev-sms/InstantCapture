package windows

import (
	"image"
	"testing"
)

func TestOutlineGeometryKeepsBorderAndLabelVisible(t *testing.T) {
	monitor := image.Rect(-1920, 0, 0, 1080)
	label := image.Pt(180, 30)
	for name, rect := range map[string]image.Rectangle{
		"normal":           image.Rect(-1500, 200, -900, 600),
		"whole monitor":    monitor,
		"tiny":             image.Rect(-1000, 500, -980, 510),
		"tiny, top right":  image.Rect(-20, 0, 0, 10),
		"tiny, bottom":     image.Rect(-1920, 1070, -1900, 1080),
		"single pixel row": image.Rect(-1000, 500, -500, 501),
	} {
		window, inner, tag := outlineGeometry(rect, label, monitor, 3)
		if !tag.In(monitor) || tag.Size() != label {
			t.Errorf("%s: label %v leaves the monitor", name, tag)
		}
		if !rect.In(window) || !tag.In(window) || !inner.In(rect) {
			t.Errorf("%s: window=%v inner=%v", name, window, inner)
		}
		if rect.Dx() < label.X && tag.Overlaps(rect) {
			t.Errorf("%s: label %v hides the region %v", name, tag, rect)
		}
	}
}
