package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func accentButton(th *material.Theme, button *widget.Clickable, text string) material.ButtonStyle {
	style := material.Button(th, button, text)
	style.Background = barAccent
	style.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	style.TextSize = unit.Sp(13)
	style.CornerRadius = unit.Dp(9)
	style.Inset = layout.Inset{Top: unit.Dp(9), Bottom: unit.Dp(9), Left: unit.Dp(16), Right: unit.Dp(16)}
	return style
}

func neutralButton(th *material.Theme, button *widget.Clickable, text string) material.ButtonStyle {
	style := material.Button(th, button, text)
	style.Background = barHover
	style.Color = barText
	style.TextSize = unit.Sp(13)
	style.CornerRadius = unit.Dp(9)
	style.Inset = layout.Inset{Top: unit.Dp(9), Bottom: unit.Dp(9), Left: unit.Dp(14), Right: unit.Dp(14)}
	return style
}

func toggleButton(th *material.Theme, button *widget.Clickable, text string, enabled bool) material.ButtonStyle {
	style := neutralButton(th, button, text)
	if enabled {
		style.Background = barAccent
	}
	return style
}

func enabledWidget(gtx layout.Context, enabled bool, widget layout.Widget) layout.Dimensions {
	if !enabled {
		gtx = gtx.Disabled()
	}
	return widget(gtx)
}

func drawIconRect(ops *op.Ops, rect image.Rectangle, c color.NRGBA, width float32) {
	points := []f32.Point{
		f32.Pt(float32(rect.Min.X), float32(rect.Min.Y)),
		f32.Pt(float32(rect.Max.X), float32(rect.Min.Y)),
		f32.Pt(float32(rect.Max.X), float32(rect.Max.Y)),
		f32.Pt(float32(rect.Min.X), float32(rect.Max.Y)),
		f32.Pt(float32(rect.Min.X), float32(rect.Min.Y)),
	}
	drawIconPolyline(ops, points, c, width)
}

func drawIconLine(ops *op.Ops, from, to f32.Point, c color.NRGBA, width float32) {
	drawIconPolyline(ops, []f32.Point{from, to}, c, width)
}

func drawIconPolyline(ops *op.Ops, points []f32.Point, c color.NRGBA, width float32) {
	if len(points) < 2 {
		return
	}
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(points[0])
	for _, point := range points[1:] {
		path.LineTo(point)
	}
	paint.FillShape(ops, c, clip.Stroke{Path: path.End(), Width: width}.Op())
}
