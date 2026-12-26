package windows

import "image"

// outlineGeometry lays out a region outline. The border is inside rect so that a
// full-screen region still shows it. The label sits in the region's corner, or
// next to a region too small to hold it, and stays on the monitor.
func outlineGeometry(rect image.Rectangle, label image.Point, monitor image.Rectangle, thickness int) (window, inner, labelRect image.Rectangle) {
	inner = rect.Inset(min(thickness, min(rect.Dx(), rect.Dy())/2))
	at := rect.Min
	if label.X > inner.Dx() || label.Y > inner.Dy()/2 {
		at.Y = rect.Min.Y - label.Y - thickness
		if at.Y < monitor.Min.Y {
			at.Y = rect.Max.Y + thickness
		}
	}
	at.X = max(monitor.Min.X, min(at.X, monitor.Max.X-label.X))
	at.Y = max(monitor.Min.Y, min(at.Y, monitor.Max.Y-label.Y))
	labelRect = image.Rectangle{Min: at, Max: at.Add(label)}
	return rect.Union(labelRect), inner, labelRect
}
