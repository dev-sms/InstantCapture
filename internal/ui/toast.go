package ui

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func (u *windowUI) layoutToast(gtx layout.Context) {
	if u.toastMessage == "" || time.Now().After(u.toastUntil) {
		return
	}
	gtx.Execute(op.InvalidateCmd{At: u.toastUntil})
	detailed := u.toastTitle != "" && u.toastTitle != u.toastMessage
	toastSize := compactToastSize(gtx, detailed)
	width := toastSize.X
	height := toastSize.Y
	x := gtx.Constraints.Max.X - width - gtx.Dp(unit.Dp(12))
	if x < 0 {
		x = 0
	}
	y := gtx.Constraints.Max.Y - height - gtx.Dp(unit.Dp(48))
	if y < gtx.Dp(unit.Dp(8)) {
		y = gtx.Dp(unit.Dp(8))
	}
	if u.inplace.active {
		// The bar can sit in any bottom corner.
		x = (gtx.Constraints.Max.X - width) / 2
		y = gtx.Dp(unit.Dp(24))
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	rect := image.Rectangle{Max: image.Pt(width, height)}
	shadow := image.Rect(0, gtx.Dp(unit.Dp(3)), width, height+gtx.Dp(unit.Dp(3)))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0, G: 0, B: 0, A: 90}, clip.RRect{Rect: shadow, SE: 12, SW: 12, NW: 12, NE: 12}.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 38, G: 38, B: 44, A: 248}, clip.RRect{Rect: rect, SE: 11, SW: 11, NW: 11, NE: 11}.Op(gtx.Ops))
	accent := color.NRGBA{R: 10, G: 132, B: 255, A: 255}
	if toastIsError(u.toastTitle, u.toastMessage) {
		accent = color.NRGBA{R: 255, G: 69, B: 58, A: 255}
	}
	paint.FillShape(gtx.Ops, accent, clip.RRect{Rect: image.Rect(0, 0, gtx.Dp(unit.Dp(4)), height), SE: 2, SW: 2, NW: 2, NE: 2}.Op(gtx.Ops))
	layout.Inset{Top: unit.Dp(9), Bottom: unit.Dp(9), Left: unit.Dp(12), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width - gtx.Dp(unit.Dp(22))
		if !detailed {
			label := material.Body2(u.theme, u.toastMessage)
			label.TextSize = unit.Sp(12)
			label.MaxLines = 1
			label.Color = color.NRGBA{R: 245, G: 245, B: 247, A: 255}
			return label.Layout(gtx)
		}
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(2))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				label := material.Body2(u.theme, u.toastTitle)
				label.TextSize = unit.Sp(12)
				label.MaxLines = 1
				label.Color = color.NRGBA{R: 248, G: 248, B: 250, A: 255}
				return label.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				label := material.Body2(u.theme, u.toastMessage)
				label.TextSize = unit.Sp(10)
				label.MaxLines = 1
				label.Color = color.NRGBA{R: 180, G: 180, B: 190, A: 255}
				return label.Layout(gtx)
			}),
		)
	})
}

func compactToastSize(gtx layout.Context, detailed bool) image.Point {
	height := gtx.Dp(unit.Dp(44))
	if detailed {
		height = gtx.Dp(unit.Dp(64))
	}
	return image.Pt(min(gtx.Dp(unit.Dp(320)), gtx.Constraints.Max.X-gtx.Dp(unit.Dp(24))), height)
}

func (u *windowUI) showToast(message string) {
	u.toastTitle = ""
	u.toastMessage = message
	u.toastUntil = time.Now().Add(toastBriefDuration)
}

func (u *windowUI) showToastDetail(title, message string) {
	u.toastTitle = title
	u.toastMessage = message
	duration := toastDetailDuration
	if toastIsError(title, message) {
		duration = toastErrorDuration
	}
	u.toastUntil = time.Now().Add(duration)
}

func toastIsError(title, message string) bool {
	text := title + " " + message
	return strings.Contains(text, "실패") || strings.Contains(text, "오류")
}
