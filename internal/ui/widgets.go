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

	"instantcapture/internal/editor"
)

func accentButton(th *material.Theme, button *widget.Clickable, text string) material.ButtonStyle {
	style := material.Button(th, button, text)
	style.Background = color.NRGBA{R: 10, G: 132, B: 255, A: 255}
	style.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	style.TextSize = unit.Sp(13)
	style.CornerRadius = unit.Dp(11)
	style.Inset = layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(16), Right: unit.Dp(16)}
	return style
}

func neutralButton(th *material.Theme, button *widget.Clickable, text string) material.ButtonStyle {
	style := material.Button(th, button, text)
	style.Background = color.NRGBA{R: 48, G: 48, B: 54, A: 255}
	style.Color = color.NRGBA{R: 245, G: 245, B: 247, A: 255}
	style.TextSize = unit.Sp(13)
	style.CornerRadius = unit.Dp(11)
	style.Inset = layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(14), Right: unit.Dp(14)}
	return style
}

func disabledButton(th *material.Theme, button *widget.Clickable, text string) material.ButtonStyle {
	style := neutralButton(th, button, text)
	style.Background = color.NRGBA{R: 36, G: 36, B: 41, A: 255}
	style.Color = color.NRGBA{R: 110, G: 110, B: 120, A: 255}
	return style
}

func toggleButton(th *material.Theme, button *widget.Clickable, text string, enabled bool) material.ButtonStyle {
	style := neutralButton(th, button, text)
	if enabled {
		style.Background = color.NRGBA{R: 36, G: 92, B: 154, A: 255}
	}
	return style
}

func enabledWidget(gtx layout.Context, enabled bool, widget layout.Widget) layout.Dimensions {
	if !enabled {
		gtx = gtx.Disabled()
	}
	return widget(gtx)
}

func layoutStatusPill(gtx layout.Context, th *material.Theme, text string) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dims := layout.Inset{Top: unit.Dp(7), Bottom: unit.Dp(7), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		label := material.Body2(th, text)
		label.TextSize = unit.Sp(12)
		label.Color = color.NRGBA{R: 205, G: 205, B: 214, A: 255}
		return label.Layout(gtx)
	})
	content := recording.Stop()
	paint.FillShape(gtx.Ops, color.NRGBA{R: 39, G: 39, B: 45, A: 255}, clip.RRect{Rect: image.Rectangle{Max: dims.Size}, SE: 10, SW: 10, NW: 10, NE: 10}.Op(gtx.Ops))
	content.Add(gtx.Ops)
	return dims
}

func drawToolShortcutLabel(gtx layout.Context, th *material.Theme, shortcut string, size image.Point, c color.NRGBA) {
	recording := op.Record(gtx.Ops)
	label := material.Label(th, unit.Sp(8), shortcut)
	label.Color = c
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max = size
	dims := label.Layout(gtx)
	call := recording.Stop()
	offset := op.Offset(image.Pt((size.X-dims.Size.X)/2, size.Y-dims.Size.Y-1)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

func drawToolIcon(ops *op.Ops, tool editor.Tool, size image.Point, c color.NRGBA) {
	cx := float32(size.X) / 2
	cy := float32(size.Y) / 2
	switch tool {
	case editor.ToolRectangle:
		drawIconRect(ops, image.Rect(int(cx-11), int(cy-8), int(cx+11), int(cy+8)), c, 2.5)
	case editor.ToolTriangle:
		drawIconPolyline(ops, []f32.Point{
			f32.Pt(cx, cy-11),
			f32.Pt(cx+12, cy+9),
			f32.Pt(cx-12, cy+9),
			f32.Pt(cx, cy-11),
		}, c, 2.5)
	case editor.ToolCircle:
		path := clip.Ellipse(image.Rect(int(cx-11), int(cy-10), int(cx+11), int(cy+10))).Path(ops)
		paint.FillShape(ops, c, clip.Stroke{Path: path, Width: 2.5}.Op())
	case editor.ToolPen:
		drawIconLine(ops, f32.Pt(cx-11, cy+9), f32.Pt(cx+9, cy-11), c, 3)
		drawIconLine(ops, f32.Pt(cx+5, cy-12), f32.Pt(cx+11, cy-6), c, 3)
	case editor.ToolArrow:
		drawIconLine(ops, f32.Pt(cx-12, cy+8), f32.Pt(cx+11, cy-8), c, 3)
		drawIconLine(ops, f32.Pt(cx+11, cy-8), f32.Pt(cx+4, cy-9), c, 3)
		drawIconLine(ops, f32.Pt(cx+11, cy-8), f32.Pt(cx+8, cy-1), c, 3)
	case editor.ToolLine:
		drawIconLine(ops, f32.Pt(cx-12, cy+8), f32.Pt(cx+12, cy-8), c, 3)
	case editor.ToolMosaic:
		block := 7
		startX, startY := int(cx)-11, int(cy)-11
		for row := 0; row < 3; row++ {
			for col := 0; col < 3; col++ {
				shade := c
				if (row+col)%2 == 0 {
					shade.A = 115
				}
				rect := image.Rect(startX+col*block, startY+row*block, startX+(col+1)*block-1, startY+(row+1)*block-1)
				paint.FillShape(ops, shade, clip.Rect(rect).Op())
			}
		}
	case editor.ToolHighlight:
		drawIconLine(ops, f32.Pt(cx-12, cy+6), f32.Pt(cx+12, cy+6), color.NRGBA{R: 250, G: 204, B: 21, A: 255}, 7)
		drawIconLine(ops, f32.Pt(cx-9, cy-6), f32.Pt(cx+7, cy-10), c, 3)
	case editor.ToolText:
		drawIconLine(ops, f32.Pt(cx-10, cy-10), f32.Pt(cx+10, cy-10), c, 2.5)
		drawIconLine(ops, f32.Pt(cx, cy-10), f32.Pt(cx, cy+10), c, 2.5)
		drawIconLine(ops, f32.Pt(cx-6, cy+10), f32.Pt(cx+6, cy+10), c, 2.5)
	}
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
