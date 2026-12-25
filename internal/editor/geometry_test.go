package editor

import "testing"

func TestRectNormalize(t *testing.T) {
	rect := NewRect(Point{X: 20, Y: 30}, Point{X: 5, Y: 10})

	if rect.Min != (Point{X: 5, Y: 10}) || rect.Max != (Point{X: 20, Y: 30}) {
		t.Fatalf("unexpected normalized rect: %#v", rect)
	}

	if rect.Width() != 15 || rect.Height() != 20 {
		t.Fatalf("unexpected size: %dx%d", rect.Width(), rect.Height())
	}
}

func TestRectEmpty(t *testing.T) {
	if !NewRect(Point{X: 1, Y: 1}, Point{X: 1, Y: 10}).Empty() {
		t.Fatal("zero width rect should be empty")
	}
}

func TestArrowKeepsItsShapeAtAnyWidth(t *testing.T) {
	for _, length := range []int{40, 100, 200, 600} {
		for _, width := range []float64{1, 3, 12, 40, 100} {
			stroke, head := ArrowShape(Point{}, Point{X: length}, width)
			if stroke > width || stroke <= 0 {
				t.Fatalf("length %d width %v: stroke %v", length, width, stroke)
			}
			if head < stroke*2 || head > float64(length)*0.6 && head > 16 {
				t.Fatalf("length %d width %v: head %v does not stand out from stroke %v", length, width, head, stroke)
			}
		}
	}
	if stroke, _ := ArrowShape(Point{}, Point{X: 600}, 100); stroke != 100 {
		t.Fatalf("a long arrow should use the full width, got %v", stroke)
	}
}
