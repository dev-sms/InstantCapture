package nativeoverlay

import (
	"context"
	"errors"
	"image"

	"instantcapture/internal/overlay"
)

var ErrUnavailable = errors.New("native overlay unavailable")

type Selection struct {
	Rect        image.Rectangle
	Polygon     []image.Point
	ScrollRange *ScrollRangeSelection
	// OpenEditor is set when the user right-clicked instead of selecting.
	OpenEditor bool
}

type ScrollRangeSelection struct {
	WindowRect           image.Rectangle
	CropRect             image.Rectangle
	ViewRect             image.Rectangle
	ScrollSteps          int
	ScrollPixels         int
	InitialScrollPercent *float64
	InitialScrollPoint   image.Point
	InitialWheelUnits    int
}

func SelectDetailed(ctx context.Context, img image.Image, options ...overlay.Options) (Selection, bool, error) {
	opt := overlay.NormalizeOptions(img.Bounds(), options...)
	selection, ok, err := selectNative(ctx, img, opt)
	if err == nil {
		return selection, ok, nil
	}
	if errors.Is(err, ErrUnavailable) {
		rect, ok, err := overlay.Select(ctx, img, opt)
		if errors.Is(err, overlay.ErrOpenEditor) {
			return Selection{OpenEditor: true}, false, nil
		}
		return Selection{Rect: rect}, ok, err
	}
	return selection, ok, err
}
