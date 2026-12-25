package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"instantcapture/internal/editor"
)

func drawRoundedOutline(ops *op.Ops, rect image.Rectangle, radius int, c color.NRGBA) {
	path := clip.RRect{Rect: rect, SE: radius, SW: radius, NW: radius, NE: radius}.Path(ops)
	paint.FillShape(ops, c, clip.Stroke{Path: path, Width: 1}.Op())
}

func highlighterColor(name string) [4]uint8 {
	if name == "" {
		name = "Yellow"
	}
	return strokeColor(name)
}

func (u *windowUI) applyStrokeStyle() {
	u.controller.AnnotationStyle = editor.StrokeStyle{
		ColorRGBA: strokeColor(u.appConfig.StrokeColor),
		Width:     float64(u.appConfig.StrokeWidth),
	}
	highlight := highlighterColor(u.appConfig.HighlighterColor)
	highlight[3] = uint8(u.appConfig.HighlighterAlpha)
	u.controller.HighlighterStyle = editor.StrokeStyle{
		ColorRGBA: highlight,
		Width:     float64(u.appConfig.HighlighterWidth),
	}
	u.controller.MosaicStyle = editor.StrokeStyle{Width: float64(u.appConfig.MosaicWidth)}
	u.controller.MosaicBlockSize = u.appConfig.MosaicBlockSize
	u.controller.SetOutputBorder(u.appConfig.OutputBorderEnabled, u.appConfig.OutputBorderWidth, strokeColor(u.appConfig.OutputBorderColor))
}

func hsvColor(h, s, v float64) [4]uint8 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return [4]uint8{uint8(math.Round((r + m) * 255)), uint8(math.Round((g + m) * 255)), uint8(math.Round((b + m) * 255)), 255}
}

func strokeColor(name string) [4]uint8 {
	if strings.HasPrefix(name, "#") && len(name) == 7 {
		if r, errR := strconv.ParseUint(name[1:3], 16, 8); errR == nil {
			if g, errG := strconv.ParseUint(name[3:5], 16, 8); errG == nil {
				if b, errB := strconv.ParseUint(name[5:7], 16, 8); errB == nil {
					return [4]uint8{uint8(r), uint8(g), uint8(b), 255}
				}
			}
		}
	}
	switch name {
	case "Black":
		return [4]uint8{0, 0, 0, 255}
	case "Cyan":
		return [4]uint8{34, 211, 238, 255}
	case "Orange":
		return [4]uint8{249, 115, 22, 255}
	case "Rose":
		return [4]uint8{244, 63, 94, 255}
	case "Yellow":
		return [4]uint8{250, 204, 21, 255}
	case "Lime":
		return [4]uint8{132, 204, 22, 255}
	case "Green":
		return [4]uint8{34, 197, 94, 255}
	case "Emerald":
		return [4]uint8{16, 185, 129, 255}
	case "Teal":
		return [4]uint8{20, 184, 166, 255}
	case "Sky":
		return [4]uint8{14, 165, 233, 255}
	case "Blue":
		return [4]uint8{59, 130, 246, 255}
	case "Indigo":
		return [4]uint8{99, 102, 241, 255}
	case "Violet":
		return [4]uint8{139, 92, 246, 255}
	case "Fuchsia":
		return [4]uint8{217, 70, 239, 255}
	case "Gray":
		return [4]uint8{148, 163, 184, 255}
	case "Slate":
		return [4]uint8{51, 65, 85, 255}
	case "White":
		return [4]uint8{255, 255, 255, 255}
	default:
		return [4]uint8{255, 64, 64, 255}
	}
}

func rgbName(rgba [4]uint8) string {
	return fmt.Sprintf("#%02X%02X%02X", rgba[0], rgba[1], rgba[2])
}
