package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"instantcapture/internal/coords"
	"instantcapture/internal/editor"
	"instantcapture/internal/exporter"
	"instantcapture/internal/workflow"
)

func (u *windowUI) layoutTextToolButton(gtx layout.Context) layout.Dimensions {
	dims := u.iconToolButton(gtx, &u.textButton, editor.ToolText)
	u.layoutTextPopover(gtx, dims, false)
	return dims
}

// layoutTextPopover draws the text style controls next to their tool button.
func (u *windowUI) layoutTextPopover(gtx layout.Context, dims layout.Dimensions, above bool) {
	if !u.textEditing {
		return
	}
	recording := op.Record(gtx.Ops)
	width := gtx.Dp(unit.Dp(430))
	popoverGTX := gtx
	height := gtx.Dp(unit.Dp(94))
	textScale := textControlsScale(gtx.Metric)
	expanded := textScale > 1.25
	if expanded {
		height = max(height, gtx.Dp(unit.Dp(16))+4*(gtx.Dp(unit.Dp(16))+gtx.Sp(unit.Sp(11)))+3*gtx.Dp(unit.Dp(5)))
	}
	if u.textFontDropdownOpen {
		dropdownHeight := max(gtx.Dp(unit.Dp(174)), gtx.Dp(unit.Dp(82))+5*gtx.Sp(unit.Sp(12)))
		height += dropdownHeight
	}
	popoverGTX.Constraints = layout.Exact(image.Pt(width, height))
	y := dims.Size.Y + gtx.Dp(unit.Dp(8))
	if above {
		y = -height - gtx.Dp(unit.Dp(12))
	}
	offset := op.Offset(image.Pt(-(width-dims.Size.X)/2, y)).Push(gtx.Ops)
	u.layoutTextToolControls(popoverGTX, above)
	offset.Pop()
	op.Defer(gtx.Ops, recording.Stop())
}

func (u *windowUI) layoutTextToolControls(gtx layout.Context, above bool) layout.Dimensions {
	if !u.textEditing {
		return layout.Dimensions{}
	}
	size := gtx.Constraints.Max
	background := color.NRGBA{R: 30, G: 30, B: 36, A: 252}
	edge, tip := float32(0), float32(-7)
	if above {
		edge, tip = float32(size.Y), float32(size.Y+7)
	}
	var pointerPath clip.Path
	pointerPath.Begin(gtx.Ops)
	pointerPath.MoveTo(f32.Pt(float32(size.X/2-7), edge))
	pointerPath.LineTo(f32.Pt(float32(size.X/2), tip))
	pointerPath.LineTo(f32.Pt(float32(size.X/2+7), edge))
	pointerPath.LineTo(f32.Pt(float32(size.X/2-7), edge))
	paint.FillShape(gtx.Ops, background, clip.Outline{Path: pointerPath.End()}.Op())
	paint.FillShape(gtx.Ops, background, clip.RRect{Rect: image.Rectangle{Max: size}, SE: 12, SW: 12, NW: 12, NE: 12}.Op(gtx.Ops))
	drawIconRect(gtx.Ops, image.Rectangle{Max: size}.Inset(1), color.NRGBA{R: 255, G: 255, B: 255, A: 32}, 1)
	button := func(clickable *widget.Clickable, label string, active bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			style := toggleButton(u.theme, clickable, label, active)
			style.TextSize = unit.Sp(11)
			style.Inset = layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(9), Right: unit.Dp(9)}
			return style.Layout(gtx)
		}
	}
	chip := func(clickable *widget.Clickable, label string, rgba [4]uint8) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.layoutColorChip(gtx, clickable, label, rgba) }
	}
	return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		expanded := textControlsScale(gtx.Metric) > 1.25
		rows := make([]layout.FlexChild, 0, 4)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(button(&u.textFontButton, textFontFamilyLabel(u.textEditingStyle.FontFamily)+" ▾", u.textFontDropdownOpen)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := material.Body2(u.theme, "크기")
					label.TextSize = unit.Sp(11)
					label.Color = color.NRGBA{R: 205, G: 205, B: 214, A: 255}
					return label.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutTextSizeInput(gtx) }),
			}
			if !expanded {
				children = append(children,
					layout.Rigid(button(&u.textBoldButton, "B", u.selectedTextBold())),
					layout.Rigid(button(&u.textAlignButton, textAlignmentLabel(u.textEditingStyle.Alignment), false)),
					layout.Rigid(chip(&u.textColorButton, "글자", u.textEditingStyle.ColorRGBA)),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(5))}.Layout(gtx, children...)
		}))
		if expanded {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(5))}.Layout(gtx,
					layout.Rigid(button(&u.textBoldButton, "B", u.selectedTextBold())),
					layout.Rigid(button(&u.textAlignButton, textAlignmentLabel(u.textEditingStyle.Alignment), false)),
					layout.Rigid(chip(&u.textColorButton, "글자", u.textEditingStyle.ColorRGBA)),
				)
			}))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(button(&u.textBackgroundButton, "배경 "+onOff(u.textEditingStyle.BackgroundEnabled), u.textEditingStyle.BackgroundEnabled)),
				layout.Rigid(chip(&u.textBackgroundColorButton, "배경", u.textEditingStyle.BackgroundRGBA)),
				layout.Rigid(button(&u.textBackgroundAlphaButton, textBackgroundAlphaLabel(u.textEditingStyle.BackgroundRGBA[3]), u.textEditingStyle.BackgroundRGBA[3] == 255)),
			}
			if !expanded {
				children = append(children,
					layout.Rigid(button(&u.textBorderButton, "외곽선 "+onOff(u.textEditingStyle.BorderEnabled), u.textEditingStyle.BorderEnabled)),
					layout.Rigid(chip(&u.textBorderColorButton, "외곽선", u.textEditingStyle.BorderRGBA)),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(5))}.Layout(gtx, children...)
		}))
		if expanded {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(5))}.Layout(gtx,
					layout.Rigid(button(&u.textBorderButton, "외곽선 "+onOff(u.textEditingStyle.BorderEnabled), u.textEditingStyle.BorderEnabled)),
					layout.Rigid(chip(&u.textBorderColorButton, "외곽선", u.textEditingStyle.BorderRGBA)),
				)
			}))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !u.textFontDropdownOpen {
				return layout.Dimensions{}
			}
			return u.layoutTextFontDropdown(gtx)
		}))
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(5))}.Layout(gtx, rows...)
	})
}

func textControlsScale(metric unit.Metric) float32 {
	if metric.PxPerDp <= 0 || metric.PxPerSp <= 0 {
		return 1
	}
	return metric.PxPerSp / metric.PxPerDp
}

func textFontFamilies() []editor.TextFontFamily {
	return []editor.TextFontFamily{editor.TextFontMalgun, editor.TextFontGulim, editor.TextFontDotum, editor.TextFontBatang, editor.TextFontGungsuh}
}

func textBackgroundAlphaLabel(alpha uint8) string {
	if alpha == 255 {
		return "불투명"
	}
	return "반투명 50%"
}

func (u *windowUI) toggleTextBackgroundAlpha() {
	u.pushTextEditUndo(u.captureTextEditSnapshot())
	u.textEditingStyle.BackgroundEnabled = true
	if u.textEditingStyle.BackgroundRGBA[3] == 255 {
		u.textEditingStyle.BackgroundRGBA[3] = textBackgroundTranslucent
		u.status = "텍스트 배경: 반투명 50%"
		return
	}
	u.textEditingStyle.BackgroundRGBA[3] = 255
	u.status = "텍스트 배경: 불투명"
}

func textFontFamilyLabel(family editor.TextFontFamily) string {
	switch editor.NormalizeTextFontFamily(family) {
	case editor.TextFontGulim:
		return "굴림"
	case editor.TextFontDotum:
		return "돋움"
	case editor.TextFontBatang:
		return "바탕"
	case editor.TextFontGungsuh:
		return "궁서"
	default:
		return "맑은 고딕"
	}
}

func (u *windowUI) layoutTextFontDropdown(gtx layout.Context) layout.Dimensions {
	items := textFontFamilies()
	children := make([]layout.FlexChild, 0, len(items))
	for i, family := range items {
		i, family := i, family
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			style := toggleButton(u.theme, &u.textFontItems[i], textFontFamilyLabel(family), editor.NormalizeTextFontFamily(u.textEditingStyle.FontFamily) == family)
			style.TextSize = unit.Sp(12)
			style.Inset = layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(10), Right: unit.Dp(10)}
			return style.Layout(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(3))}.Layout(gtx, children...)
}

func (u *windowUI) layoutTextSizeInput(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Dp(unit.Dp(48)), gtx.Dp(unit.Dp(34)))
	gtx.Constraints = layout.Exact(size)
	_, valid := parseTextFontSize(u.textSizeEditor.Text())
	border := color.NRGBA{R: 82, G: 82, B: 92, A: 255}
	if !valid {
		border = color.NRGBA{R: 239, G: 68, B: 68, A: 255}
	}
	paint.FillShape(gtx.Ops, color.NRGBA{R: 18, G: 18, B: 22, A: 255}, clip.RRect{Rect: image.Rectangle{Max: size}, SE: 8, SW: 8, NW: 8, NE: 8}.Op(gtx.Ops))
	drawIconRect(gtx.Ops, image.Rectangle{Max: size}.Inset(1), border, 1)
	inputArea := clip.RRect{Rect: image.Rectangle{Max: size}, SE: 8, SW: 8, NW: 8, NE: 8}.Push(gtx.Ops)
	pointer.CursorText.Add(gtx.Ops)
	event.Op(gtx.Ops, &u.textSizeEditor)
	inputArea.Pop()
	dims := layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(5), Left: unit.Dp(7), Right: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		style := material.Editor(u.theme, &u.textSizeEditor, "32")
		style.TextSize = unit.Sp(12)
		style.Color = color.NRGBA{R: 245, G: 245, B: 248, A: 255}
		return style.Layout(gtx)
	})
	u.applyTextSizeInput()
	return dims
}

func (u *windowUI) configureTextSizeEditor() {
	u.textSizeEditor = widget.Editor{SingleLine: true, MaxLen: 3, Filter: "0123456789", InputHint: key.HintNumeric}
}

func parseTextFontSize(value string) (float64, bool) {
	size, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || size < 1 || size > 512 {
		return 0, false
	}
	return float64(size), true
}

func (u *windowUI) applyTextSizeInput() bool {
	size, ok := parseTextFontSize(u.textSizeEditor.Text())
	if ok && size != u.textEditingStyle.FontSize {
		u.pushTextEditUndo(u.captureTextEditSnapshot())
		u.textEditingStyle.FontSize = size
		u.status = fmt.Sprintf("텍스트 크기: %.0fpx", size)
	}
	return ok
}

func (u *windowUI) selectedTextBold() bool {
	textValue := u.textEditor.Text()
	start, end := u.textEditor.Selection()
	if start > end {
		start, end = end, start
	}
	if start == end {
		if start > 0 {
			start--
		}
		return editor.BoldAtRuneOffset(textValue, u.textEditingStyle.Bold, u.textEditingRuns, start)
	}
	for i := start; i < end; i++ {
		if !editor.BoldAtRuneOffset(textValue, u.textEditingStyle.Bold, u.textEditingRuns, i) {
			return false
		}
	}
	return true
}

func (u *windowUI) layoutTextEditor(gtx layout.Context, viewport coords.Viewport) {
	if !u.textEditing {
		return
	}
	u.handleTextTransformEvents(gtx, viewport)
	viewRect := textEditorViewRect(u.textEditingRect, viewport)
	if viewRect.Empty() {
		return
	}
	u.handleTextCaretPointer(gtx, viewport, viewRect)
	textLayout, layoutErr := u.textEditingLayout()
	defer op.Offset(viewRect.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(viewRect.Size())
	drawIconRect(gtx.Ops, image.Rectangle{Max: viewRect.Size()}.Inset(1), color.NRGBA{R: 56, G: 189, B: 248, A: 255}, 1)
	if !u.colorPickerOpen && u.textEditorNeedsFocus {
		gtx.Execute(key.FocusCmd{Tag: &u.textEditor})
		u.textEditorNeedsFocus = false
	}
	u.textEditor.Alignment = gioTextAlignment(u.textEditingStyle.Alignment)
	padding := max(0, int(math.Round(editor.EffectiveTextPadding(u.textEditingStyle)*viewport.Scale)))
	innerSize := viewRect.Size().Sub(image.Pt(padding*2, padding*2))
	if innerSize.X < 1 {
		innerSize.X = 1
	}
	if innerSize.Y < 1 {
		innerSize.Y = 1
	}
	innerOffset := op.Offset(image.Pt(padding, padding)).Push(gtx.Ops)
	innerGTX := gtx
	innerGTX.Constraints = layout.Exact(innerSize)
	style := material.Editor(u.theme, &u.textEditor, "텍스트를 입력하세요")
	style.Font.Typeface = font.Typeface(string(editor.EffectiveRichTextFontFamily(u.textEditingStyle, u.textEditingRuns)) + ", Malgun Gothic, sans-serif")
	style.Color = color.NRGBA{}
	style.HintColor = color.NRGBA{R: 100, G: 116, B: 139, A: 230}
	// The editor only takes input; selection and caret are drawn from the
	// render layout below so they line up with the visible text.
	style.SelectionColor = color.NRGBA{}
	pxPerSp := gtx.Metric.PxPerSp
	if pxPerSp <= 0 {
		pxPerSp = 1
	}
	textSize := float32(u.textEditingStyle.FontSize * viewport.Scale / float64(pxPerSp))
	lineHeight := textSize * float32(editor.EffectiveTextLineHeight(u.textEditingStyle))
	if layoutErr == nil {
		lineHeight = float32(textLayout.LineHeight * viewport.Scale / float64(pxPerSp))
	}
	style.TextSize = unit.Sp(maxFloat32(textSize, 1))
	style.LineHeight = unit.Sp(maxFloat32(lineHeight, 1))
	style.LineHeightScale = 1
	pass := pointer.PassOp{}.Push(innerGTX.Ops)
	style.Layout(innerGTX)
	pass.Pop()
	innerOffset.Pop()
	caretArea := clip.Rect{Max: viewRect.Size()}.Push(gtx.Ops)
	pointer.CursorText.Add(gtx.Ops)
	event.Op(gtx.Ops, &u.textCaretTag)
	caretArea.Pop()
	if layoutErr == nil && gtx.Focused(&u.textEditor) {
		u.drawTextSelectionAndCaret(gtx, textLayout, viewport, viewRect)
	}
	u.layoutTextTransformHandles(gtx, viewRect, viewport)
}

func textEditorBackground(textColor [4]uint8) color.NRGBA {
	luminance := 0.2126*float64(textColor[0]) + 0.7152*float64(textColor[1]) + 0.0722*float64(textColor[2])
	if luminance < 110 {
		return color.NRGBA{R: 248, G: 250, B: 252, A: 62}
	}
	return color.NRGBA{R: 15, G: 23, B: 42, A: 68}
}

func textEditingPreviewStyle(style editor.TextStyle) editor.TextStyle {
	if style.BackgroundEnabled {
		return style
	}
	background := textEditorBackground(style.ColorRGBA)
	style.BackgroundEnabled = true
	style.BackgroundRGBA = [4]uint8{background.R, background.G, background.B, background.A}
	return style
}

func (u *windowUI) layoutTextTransformHandles(gtx layout.Context, viewRect image.Rectangle, viewport coords.Viewport) {
	localRect := image.Rectangle{Max: viewRect.Size()}
	move, resize := textTransformHandleGeometry(localRect, gtx.Dp(unit.Dp(16)), gtx.Dp(unit.Dp(14)), gtx.Dp(unit.Dp(34)))
	u.layoutTextTransformHandle(gtx, move, &u.textMoveTag, pointer.CursorGrab, true)
	u.layoutTextTransformHandle(gtx, resize, &u.textResizeTag, pointer.CursorSouthEastResize, false)
	if u.textTransforming {
		preview := textEditorViewRect(u.textTransformPreviewRect, viewport)
		preview.Min = preview.Min.Sub(viewRect.Min)
		preview.Max = preview.Max.Sub(viewRect.Min)
		drawIconRect(gtx.Ops, preview, color.NRGBA{R: 14, G: 165, B: 233, A: 230}, 2)
	}
}

func centeredSquare(center image.Point, side int) image.Rectangle {
	side = max(1, side)
	minPoint := image.Pt(center.X-side/2, center.Y-side/2)
	return image.Rectangle{Min: minPoint, Max: minPoint.Add(image.Pt(side, side))}
}

func textTransformHandleGeometry(rect image.Rectangle, moveVisual, resizeVisual, hitSize int) (textHandleGeometry, textHandleGeometry) {
	moveCenter := image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y)
	resizeCenter := rect.Max
	hitSize = max(hitSize, moveVisual, resizeVisual)
	move := textHandleGeometry{Visual: centeredSquare(moveCenter, moveVisual), Hit: centeredSquare(moveCenter, hitSize)}
	resize := textHandleGeometry{Visual: centeredSquare(resizeCenter, resizeVisual), Hit: centeredSquare(resizeCenter, hitSize)}
	if move.Hit.Overlaps(resize.Hit) {
		dx := absInt(moveCenter.X - resizeCenter.X)
		dy := absInt(moveCenter.Y - resizeCenter.Y)
		if dy >= dx {
			boundary := (moveCenter.Y + resizeCenter.Y) / 2
			if moveCenter.Y <= resizeCenter.Y {
				boundary = max(boundary, moveCenter.Y+1)
				boundary = min(boundary, resizeCenter.Y)
				move.Hit.Max.Y = min(move.Hit.Max.Y, boundary)
				resize.Hit.Min.Y = max(resize.Hit.Min.Y, boundary)
			} else {
				boundary = min(boundary, moveCenter.Y)
				boundary = max(boundary, resizeCenter.Y+1)
				move.Hit.Min.Y = max(move.Hit.Min.Y, boundary)
				resize.Hit.Max.Y = min(resize.Hit.Max.Y, boundary)
			}
		} else {
			boundary := (moveCenter.X + resizeCenter.X) / 2
			if moveCenter.X <= resizeCenter.X {
				boundary = max(boundary, moveCenter.X+1)
				boundary = min(boundary, resizeCenter.X)
				move.Hit.Max.X = min(move.Hit.Max.X, boundary)
				resize.Hit.Min.X = max(resize.Hit.Min.X, boundary)
			} else {
				boundary = min(boundary, moveCenter.X)
				boundary = max(boundary, resizeCenter.X+1)
				move.Hit.Min.X = max(move.Hit.Min.X, boundary)
				resize.Hit.Max.X = min(resize.Hit.Max.X, boundary)
			}
		}
	}
	return move, resize
}

func textTransformHandlesContain(point f32.Point, viewRect image.Rectangle, moveVisual, resizeVisual, hitSize int) bool {
	if viewRect.Empty() {
		return false
	}
	localPoint := f32.Pt(point.X-float32(viewRect.Min.X), point.Y-float32(viewRect.Min.Y))
	move, resize := textTransformHandleGeometry(image.Rectangle{Max: viewRect.Size()}, moveVisual, resizeVisual, hitSize)
	return floatPointInRect(localPoint, move.Hit) || floatPointInRect(localPoint, resize.Hit)
}

func floatPointInRect(point f32.Point, rect image.Rectangle) bool {
	return point.X >= float32(rect.Min.X) && point.X < float32(rect.Max.X) && point.Y >= float32(rect.Min.Y) && point.Y < float32(rect.Max.Y)
}

func (u *windowUI) layoutTextTransformHandle(gtx layout.Context, geometry textHandleGeometry, tag event.Tag, cursor pointer.Cursor, move bool) {
	area := clip.Rect(geometry.Hit).Push(gtx.Ops)
	cursor.Add(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
	fill := color.NRGBA{R: 14, G: 165, B: 233, A: 255}
	paint.FillShape(gtx.Ops, fill, clip.Ellipse(geometry.Visual).Op(gtx.Ops))
	center := f32.Pt(float32(geometry.Visual.Min.X+geometry.Visual.Dx()/2), float32(geometry.Visual.Min.Y+geometry.Visual.Dy()/2))
	if move {
		drawIconLine(gtx.Ops, f32.Pt(center.X-4, center.Y), f32.Pt(center.X+4, center.Y), color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 1.5)
		drawIconLine(gtx.Ops, f32.Pt(center.X, center.Y-4), f32.Pt(center.X, center.Y+4), color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 1.5)
	} else {
		drawIconLine(gtx.Ops, f32.Pt(center.X-3, center.Y+3), f32.Pt(center.X+3, center.Y-3), color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 1.5)
	}
}

func (u *windowUI) layoutActiveTextTransformCursor(gtx layout.Context, size image.Point) {
	if !u.textTransforming {
		return
	}
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	if u.textTransformMode == textTransformMove {
		pointer.CursorGrabbing.Add(gtx.Ops)
	} else {
		pointer.CursorSouthEastResize.Add(gtx.Ops)
	}
	area.Pop()
}

func (u *windowUI) handleTextTransformEvents(gtx layout.Context, viewport coords.Viewport) {
	u.handleTextTransformTag(gtx, viewport, &u.textMoveTag, textTransformMove)
	u.handleTextTransformTag(gtx, viewport, &u.textResizeTag, textTransformResize)
}

func (u *windowUI) handleTextTransformTag(gtx layout.Context, viewport coords.Viewport, tag event.Tag, mode textTransformMode) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			u.textTransforming = true
			u.textTransformMode = mode
			u.textTransformStart = pe.Position
			u.textTransformStartScale = viewport.Scale
			u.textTransformStartRect = u.textEditingRect.Normalize()
			u.textTransformPreviewRect = u.textTransformStartRect
			gtx.Execute(pointer.GrabCmd{Tag: tag, ID: pe.PointerID})
		case pointer.Drag, pointer.Release:
			if !u.textTransforming || u.textTransformMode != mode {
				continue
			}
			delta := textTransformSourceDelta(u.textTransformStart, pe.Position, u.textTransformStartScale)
			preview := transformTextRect(u.textTransformStartRect, delta, mode, viewport.Source)
			if mode == textTransformResize {
				command := u.textEditingCommand()
				command.Rect = preview
				preview = fitTextRect(command, viewport.Source)
			}
			u.textTransformPreviewRect = preview
			if pe.Kind == pointer.Release {
				if u.textEditingRect != u.textTransformPreviewRect {
					u.pushTextEditUndo(u.captureTextEditSnapshot())
				}
				u.textEditingRect = u.textTransformPreviewRect
				u.textTransforming = false
				u.textTransformMode = textTransformNone
				u.status = "텍스트 상자를 조정했습니다."
			}
		case pointer.Cancel:
			u.textTransforming = false
			u.textTransformMode = textTransformNone
		}
	}
}

func textTransformSourceDelta(start, current f32.Point, scale float64) editor.Point {
	if scale <= 0 {
		scale = 1
	}
	return editor.Point{
		X: int(math.Round(float64(current.X-start.X) / scale)),
		Y: int(math.Round(float64(current.Y-start.Y) / scale)),
	}
}

func transformTextRect(rect editor.Rect, delta editor.Point, mode textTransformMode, bounds image.Rectangle) editor.Rect {
	r := rect.Normalize().ImageRect()
	switch mode {
	case textTransformMove:
		x := min(max(bounds.Min.X, r.Min.X+delta.X), bounds.Max.X-r.Dx())
		y := min(max(bounds.Min.Y, r.Min.Y+delta.Y), bounds.Max.Y-r.Dy())
		r = image.Rect(x, y, x+r.Dx(), y+r.Dy())
	case textTransformResize:
		maxX := min(bounds.Max.X, max(r.Min.X+48, r.Max.X+delta.X))
		maxY := min(bounds.Max.Y, max(r.Min.Y+32, r.Max.Y+delta.Y))
		r.Max = image.Pt(maxX, maxY)
	}
	return rectToEditorRect(r)
}

func textEditorViewRect(rect editor.Rect, viewport coords.Viewport) image.Rectangle {
	r := rect.Normalize().ImageRect()
	return image.Rectangle{Min: viewport.SourceToView(r.Min), Max: viewport.SourceToView(r.Max)}.Canon()
}

func gioTextAlignment(alignment editor.TextAlignment) text.Alignment {
	switch alignment {
	case editor.TextAlignCenter:
		return text.Middle
	case editor.TextAlignRight:
		return text.End
	default:
		return text.Start
	}
}

func maxFloat32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func (u *windowUI) handleTextEditingKeys(gtx layout.Context) {
	u.handleTextCaretKeys(gtx)
	u.handleRichTextShortcuts(gtx)
	u.handleTextSizeAdjustments(gtx)
	u.syncTextEditorEvents(gtx)
	u.flushTextSizeEditorEvents(gtx)
	u.applyTextSizeInput()
	filters := []event.Filter{
		key.Filter{Focus: &u.textEditor, Name: key.NameEscape},
		key.Filter{Focus: &u.textEditor, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &u.textEditor, Name: key.NameEnter, Required: key.ModShortcut},
		key.Filter{Focus: &u.textSizeEditor, Name: key.NameEscape},
		key.Filter{Focus: &u.textSizeEditor, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &u.textSizeEditor, Name: key.NameEnter, Required: key.ModShortcut},
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if ke.Name == key.NameEscape {
			u.cancelTextEditing("텍스트 편집을 취소했습니다.")
			u.hideForEscape()
			return
		}
		if ke.Modifiers.Contain(key.ModShortcut) {
			u.commitTextEditing()
			return
		}
	}
}

func (u *windowUI) handleRichTextShortcuts(gtx layout.Context) {
	filters := []event.Filter{
		key.Filter{Focus: &u.textEditor, Name: "B", Required: key.ModShortcut},
		key.Filter{Focus: &u.textEditor, Name: "b", Required: key.ModShortcut},
		key.Filter{Focus: &u.textEditor, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Focus: &u.textEditor, Name: "z", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Focus: &u.textEditor, Name: "Y", Required: key.ModShortcut},
		key.Filter{Focus: &u.textEditor, Name: "y", Required: key.ModShortcut},
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch strings.ToUpper(string(ke.Name)) {
		case "B":
			u.toggleSelectedTextBold()
		case "Z":
			if ke.Modifiers.Contain(key.ModShift) {
				u.redoTextEdit()
			} else {
				u.undoTextEdit()
			}
		case "Y":
			u.redoTextEdit()
		}
	}
}

func (u *windowUI) handleTextSizeAdjustments(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &u.textSizeEditor, Name: key.NameUpArrow, Optional: key.ModShift},
			key.Filter{Focus: &u.textSizeEditor, Name: key.NameDownArrow, Optional: key.ModShift},
		)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		delta := 1
		if ke.Name == key.NameDownArrow {
			delta = -1
		}
		if ke.Modifiers.Contain(key.ModShift) {
			delta *= 10
		}
		u.adjustTextFontSize(delta)
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.textSizeEditor, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1000000, Max: 1000000}})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok || pe.Scroll.Y == 0 {
			continue
		}
		u.applyTextSizeWheel(pe.Scroll.Y)
	}
}

func (u *windowUI) applyTextSizeWheel(scrollY float32) {
	u.textSizeWheel += scrollY
	for math.Abs(float64(u.textSizeWheel)) >= 40 {
		delta := 1
		if u.textSizeWheel > 0 {
			delta = -1
			u.textSizeWheel -= 40
		} else {
			u.textSizeWheel += 40
		}
		u.adjustTextFontSize(delta)
	}
}

func (u *windowUI) adjustTextFontSize(delta int) {
	current := int(math.Round(u.textEditingStyle.FontSize))
	if parsed, ok := parseTextFontSize(u.textSizeEditor.Text()); ok {
		current = int(math.Round(parsed))
	}
	current = max(1, min(512, current+delta))
	if float64(current) != u.textEditingStyle.FontSize {
		u.pushTextEditUndo(u.captureTextEditSnapshot())
	}
	u.textSizeEditor.SetText(strconv.Itoa(current))
	u.textSizeEditor.SetCaret(u.textSizeEditor.Len(), u.textSizeEditor.Len())
	u.textEditingStyle.FontSize = float64(current)
	u.status = fmt.Sprintf("텍스트 크기: %dpx", current)
}

func (u *windowUI) syncTextEditorEvents(gtx layout.Context) {
	before := u.captureTextEditSnapshot()
	changed := false
	for {
		ev, ok := u.textEditor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); ok {
			changed = true
		}
	}
	if caret, _ := u.textEditor.Selection(); changed || caret != before.SelectionStart {
		u.textCaret.place(caret, false)
	}
	if !changed || before.Text == u.textEditor.Text() {
		return
	}
	changeStart, oldEnd, newEnd := changedTextRange(before.Text, u.textEditor.Text())
	if !u.textEditCoalescing || changeStart != u.textEditCoalesceStart || oldEnd != u.textEditCoalesceEnd {
		u.pushTextEditUndo(before)
	}
	u.textEditCoalescing = true
	u.textEditCoalesceStart = changeStart
	u.textEditCoalesceEnd = newEnd
	newCaret, _ := u.textEditor.Selection()
	u.textEditingRuns = editor.TransformTextRunsForEdit(before.Text, u.textEditor.Text(), u.textEditingStyle.Bold, before.Runs, before.SelectionStart, before.SelectionEnd, newCaret)
}

func changedTextRange(oldText, newText string) (start, oldEnd, newEnd int) {
	oldRunes := []rune(oldText)
	newRunes := []rune(newText)
	for start < len(oldRunes) && start < len(newRunes) && oldRunes[start] == newRunes[start] {
		start++
	}
	oldEnd = len(oldRunes)
	newEnd = len(newRunes)
	for oldEnd > start && newEnd > start && oldRunes[oldEnd-1] == newRunes[newEnd-1] {
		oldEnd--
		newEnd--
	}
	return start, oldEnd, newEnd
}

func (u *windowUI) captureTextEditSnapshot() textEditSnapshot {
	start, end := u.textEditor.Selection()
	return textEditSnapshot{Text: u.textEditor.Text(), Runs: append([]editor.TextRun(nil), u.textEditingRuns...), Style: u.textEditingStyle, Rect: u.textEditingRect, SelectionStart: start, SelectionEnd: end}
}

func (u *windowUI) pushTextEditUndo(snapshot textEditSnapshot) {
	u.textEditCoalescing = false
	u.textEditUndo = append(u.textEditUndo, snapshot)
	if len(u.textEditUndo) > workflow.MaxEditHistoryEntries {
		u.textEditUndo = append([]textEditSnapshot(nil), u.textEditUndo[len(u.textEditUndo)-workflow.MaxEditHistoryEntries:]...)
	}
	u.textEditRedo = nil
}

func (u *windowUI) restoreTextEditSnapshot(snapshot textEditSnapshot) {
	u.textEditCoalescing = false
	u.textEditor.SetText(snapshot.Text)
	u.textEditor.SetCaret(snapshot.SelectionStart, snapshot.SelectionEnd)
	u.textEditingRuns = append([]editor.TextRun(nil), snapshot.Runs...)
	u.textEditingStyle = snapshot.Style
	u.textEditingRect = snapshot.Rect
	u.textSizeEditor.SetText(strconv.Itoa(int(math.Round(snapshot.Style.FontSize))))
	u.textEditorNeedsFocus = true
}

func (u *windowUI) undoTextEdit() {
	if len(u.textEditUndo) == 0 {
		u.status = "텍스트에서 실행 취소할 항목이 없습니다."
		return
	}
	current := u.captureTextEditSnapshot()
	previous := u.textEditUndo[len(u.textEditUndo)-1]
	u.textEditUndo = u.textEditUndo[:len(u.textEditUndo)-1]
	u.textEditRedo = append(u.textEditRedo, current)
	u.restoreTextEditSnapshot(previous)
	u.status = "텍스트 편집을 실행 취소했습니다."
}

func (u *windowUI) redoTextEdit() {
	if len(u.textEditRedo) == 0 {
		u.status = "텍스트에서 다시 실행할 항목이 없습니다."
		return
	}
	current := u.captureTextEditSnapshot()
	next := u.textEditRedo[len(u.textEditRedo)-1]
	u.textEditRedo = u.textEditRedo[:len(u.textEditRedo)-1]
	u.textEditUndo = append(u.textEditUndo, current)
	u.restoreTextEditSnapshot(next)
	u.status = "텍스트 편집을 다시 실행했습니다."
}

func (u *windowUI) toggleSelectedTextBold() bool {
	start, end := u.textEditor.Selection()
	if start == end {
		u.status = "굵게 적용할 텍스트를 선택하세요."
		return false
	}
	u.pushTextEditUndo(u.captureTextEditSnapshot())
	u.textEditingRuns = editor.ToggleBoldTextRuns(u.textEditor.Text(), u.textEditingStyle.Bold, u.textEditingRuns, start, end)
	u.textEditor.SetCaret(start, end)
	u.textEditorNeedsFocus = true
	u.status = "선택 영역의 굵기를 변경했습니다."
	return true
}

func (u *windowUI) flushTextSizeEditorEvents(gtx layout.Context) {
	for {
		if _, ok := u.textSizeEditor.Update(gtx); !ok {
			return
		}
	}
}

func (u *windowUI) beginTextEditing(annotation editor.Annotation) {
	u.resetTextPreview()
	u.textEditor = widget.Editor{MaxLen: 4000, WrapPolicy: text.WrapGraphemes}
	u.textEditor.SetText(annotation.Text)
	u.textEditor.SetCaret(u.textEditor.Len(), u.textEditor.Len())
	u.configureTextSizeEditor()
	u.textSizeEditor.SetText(strconv.Itoa(int(math.Round(annotation.TextStyle.FontSize))))
	u.textEditing = true
	u.textEditingID = annotation.ID
	u.textEditingRect = annotation.Rect.Normalize()
	u.textEditingStyle = annotation.TextStyle
	u.textEditingStyle.FontFamily = editor.NormalizeTextFontFamily(u.textEditingStyle.FontFamily)
	u.textEditingRuns = editor.CanonicalizeTextRuns(annotation.Text, u.textEditingStyle.Bold, annotation.TextRuns)
	u.textEditUndo = nil
	u.textEditRedo = nil
	u.textEditCoalescing = false
	u.textSizeWheel = 0
	u.textCaret = textCaretState{}
	u.textLayout = textLayoutCache{}
	u.textEditorNeedsFocus = true
	u.textFontDropdownOpen = false
	u.dragging = false
	u.status = "텍스트를 편집합니다. Ctrl+Enter로 완료, Esc로 취소합니다."
}

// defaultTextStyle is the style new text boxes start with.
func (u *windowUI) defaultTextStyle() editor.TextStyle {
	style := editor.DefaultTextStyle()
	if u.appConfig.TextSize > 0 {
		style.FontSize = float64(u.appConfig.TextSize)
	}
	if u.appConfig.TextColor != "" {
		style.ColorRGBA = strokeColor(u.appConfig.TextColor)
	}
	return style
}

func (u *windowUI) beginNewTextEditing(start, end editor.Point, bounds image.Rectangle) {
	rect := newTextEditingRect(start, end, bounds)
	style := u.defaultTextStyle()
	u.beginTextEditing(editor.Annotation{Tool: editor.ToolText, Rect: rect, TextStyle: style})
}

func newTextEditingRect(start, end editor.Point, bounds image.Rectangle) editor.Rect {
	r := editor.NewRect(start, end).Normalize().ImageRect()
	if r.Dx() < 12 && r.Dy() < 12 {
		width := min(320, bounds.Dx())
		height := min(140, bounds.Dy())
		x := min(max(bounds.Min.X, start.X), bounds.Max.X-width)
		y := min(max(bounds.Min.Y, start.Y), bounds.Max.Y-height)
		r = image.Rect(x, y, x+width, y+height)
	} else {
		minWidth := min(120, bounds.Dx())
		minHeight := min(64, bounds.Dy())
		if r.Dx() < minWidth {
			r.Max.X = r.Min.X + minWidth
		}
		if r.Dy() < minHeight {
			r.Max.Y = r.Min.Y + minHeight
		}
		r = r.Intersect(bounds)
	}
	return rectToEditorRect(r)
}

func (u *windowUI) textAnnotationAt(point editor.Point) (editor.Annotation, bool) {
	if u.controller == nil || u.controller.Editor == nil {
		return editor.Annotation{}, false
	}
	p := image.Pt(point.X, point.Y)
	for i := len(u.controller.Editor.Annotations) - 1; i >= 0; i-- {
		annotation := u.controller.Editor.Annotations[i]
		if annotation.Tool == editor.ToolText && p.In(annotation.Rect.Normalize().ImageRect()) {
			return annotation, true
		}
	}
	return editor.Annotation{}, false
}

func (u *windowUI) commitTextEditing() bool {
	if !u.textEditing {
		return true
	}
	if !u.applyTextSizeInput() {
		u.status = "글자 크기는 1부터 512 사이의 숫자로 입력하세요."
		u.showToastDetail("글자 크기 입력 오류", u.status)
		return false
	}
	value := u.textEditor.Text()
	view := u.captureCanvasView()
	changed := false
	var err error
	if strings.TrimSpace(value) == "" {
		if u.textEditingID != "" {
			changed, err = u.controller.RemoveTextAnnotation(u.textEditingID)
		}
	} else if u.textEditingID == "" {
		_, err = u.controller.AddRichTextAnnotation(value, u.textEditingRuns, u.textEditingRect, u.textEditingStyle)
		changed = err == nil
	} else {
		changed, err = u.controller.UpdateRichTextAnnotation(u.textEditingID, value, u.textEditingRuns, u.textEditingRect, u.textEditingStyle)
	}
	if err != nil {
		u.status = "텍스트 편집 실패: " + err.Error()
		u.showToastDetail("텍스트 편집 실패", err.Error())
		return false
	}
	u.resetTextEditing()
	if !changed {
		u.status = "텍스트 편집을 종료했습니다."
		return true
	}
	u.recordControllerEdit(view, view)
	if u.autoCopyPending {
		u.autoCopyPending = false
		u.status = "텍스트를 적용하고 클립보드에 복사하는 중입니다."
		u.copyImageAsync(func(err error) {
			if err != nil {
				u.status = "텍스트를 적용했습니다. 자동 복사 실패: " + err.Error()
				u.showToast("자동 복사 실패")
				return
			}
			u.status = "텍스트를 적용하고 클립보드에 복사했습니다."
			u.showToast("첫 텍스트 후 복사 완료")
		})
		return true
	}
	u.status = "텍스트를 적용했습니다."
	return true
}

func (u *windowUI) cancelTextEditing(status string) {
	if !u.textEditing {
		return
	}
	u.resetTextEditing()
	u.status = status
}

func (u *windowUI) resetTextEditing() {
	u.resetTextPreview()
	u.textEditing = false
	u.textEditingID = ""
	u.textEditingRect = editor.Rect{}
	u.textEditingStyle = editor.TextStyle{}
	u.textEditingRuns = nil
	u.textEditUndo = nil
	u.textEditRedo = nil
	u.textEditCoalescing = false
	u.textSizeWheel = 0
	u.textCaret = textCaretState{}
	u.textLayout = textLayoutCache{}
	u.textEditor = widget.Editor{MaxLen: 4000, WrapPolicy: text.WrapGraphemes}
	u.configureTextSizeEditor()
	u.textEditorNeedsFocus = false
	u.textFontDropdownOpen = false
	u.textTransforming = false
	u.textTransformMode = textTransformNone
}

func (u *windowUI) resetTextPreview() {
	u.textPreview = textPreviewCache{}
}

func (u *windowUI) prepareTextPreview(command editor.RenderCommand, view textLayerView) (bool, error) {
	if u.cropDragging || !u.textPreviewFastPathEligible() {
		return false, nil
	}
	if u.textPreview.base == nil {
		var base *image.RGBA
		var err error
		if u.textEditingID == "" {
			base, err = u.controller.PreviewImage()
		} else {
			base, err = u.controller.PreviewImageWithoutAnnotation(u.textEditingID)
		}
		if err != nil {
			return true, err
		}
		u.textPreview.base = base
		u.textPreview.baseOp = u.canvasImageOperation(base)
	}
	if !u.textPreview.layerValid || u.textPreview.layerView != view || !sameTextPreviewCommand(u.textPreview.layerKey, command) {
		u.textPreview.layer = nil
		u.textPreview.layerOp = paint.ImageOp{}
		if !view.Bounds.Empty() {
			layer, err := exporter.RenderTextLayerTransformed(command, view.Transform, view.Bounds.Size())
			if err != nil {
				return true, err
			}
			u.textPreview.layer = layer
			u.textPreview.layerOp = paint.NewImageOp(layer)
		}
		u.textPreview.layerView = view
		u.textPreview.layerKey = command
		u.textPreview.layerKey.TextRuns = append([]editor.TextRun(nil), command.TextRuns...)
		u.textPreview.layerValid = true
	}
	return true, nil
}

func (u *windowUI) textPreviewFastPathEligible() bool {
	if u.controller == nil || u.controller.Editor == nil {
		return false
	}
	if u.textEditingID == "" {
		return true
	}
	annotations := u.controller.Editor.Annotations
	return len(annotations) > 0 && annotations[len(annotations)-1].ID == u.textEditingID
}

func sameTextPreviewCommand(a, b editor.RenderCommand) bool {
	return a.Tool == b.Tool &&
		a.Rect == b.Rect &&
		a.Text == b.Text &&
		a.TextStyle == b.TextStyle &&
		slices.Equal(a.TextRuns, b.TextRuns)
}
