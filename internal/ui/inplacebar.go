package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"instantcapture/internal/editor"
)

var (
	barBackground = color.NRGBA{R: 27, G: 29, B: 37, A: 255}
	barOutline    = color.NRGBA{R: 255, G: 255, B: 255, A: 28}
	barText       = color.NRGBA{R: 233, G: 234, B: 238, A: 255}
	barMuted      = color.NRGBA{R: 150, G: 155, B: 168, A: 255}
	barHover      = color.NRGBA{R: 46, G: 49, B: 60, A: 255}
	barActive     = color.NRGBA{R: 67, G: 71, B: 87, A: 255}
	barAccent     = color.NRGBA{R: 59, G: 130, B: 246, A: 255}
	barAccentOver = color.NRGBA{R: 37, G: 105, B: 220, A: 255}
)

func (u *windowUI) layoutInplace(gtx layout.Context, w *app.Window) layout.Dimensions {
	u.handleInplaceButtons(gtx)
	size := gtx.Constraints.Max
	u.layoutCanvas(gtx, w)
	if u.controller.CapturedImage != nil {
		source := image.Rectangle{Max: u.controller.CapturedImage.Bounds().Size()}
		viewport := u.inplaceViewport(source, image.Rectangle{Max: size})
		crop := u.controller.VisibleCropRect()
		if u.cropDragging && !u.cropPreviewRect.Empty() {
			crop = u.cropPreviewRect
		}
		view := image.Rectangle{Min: viewport.SourceToView(crop.Min), Max: viewport.SourceToView(crop.Max)}
		u.layoutInplaceSize(gtx, view, crop.Size())
		if !u.dragging && !u.cropDragging {
			u.layoutInplaceBar(gtx, view)
		}
	}
	u.layoutCropMagnifierOverlay(gtx, 0, 0)
	u.layoutInplaceMenu(gtx)
	u.layoutToast(gtx)
	u.layoutColorPickerModal(gtx)

	if action := u.inplace.pending; action != inplaceNone {
		u.inplace.pending = inplaceNone
		u.runInplaceAction(action)
		u.invalidate(w)
	}
	return layout.Dimensions{Size: size}
}

func (u *windowUI) handleInplaceButtons(gtx layout.Context) {
	in := &u.inplace
	for _, item := range []struct {
		button *widget.Clickable
		action inplaceAction
	}{
		{&in.doneButton, inplaceDone},
		{&in.copyOnlyButton, inplaceCopyOnly},
		{&in.saveButton, inplaceSave},
		{&in.windowButton, inplaceOpenEditor},
		{&in.closeButton, inplaceDiscard},
	} {
		for item.button.Clicked(gtx) {
			in.pending = item.action
		}
	}
	for in.colorButton.Clicked(gtx) {
		u.openColorPicker(u.inplaceColorTarget())
	}
	for in.undoButton.Clicked(gtx) {
		if u.commitTextEditing() {
			u.undoEdit()
		}
	}
	for i, item := range u.inplaceMenu() {
		for in.menuItems[i].Clicked(gtx) {
			in.menuOpen = false
			in.pending = item.action
		}
	}
}

// inplaceColorTarget makes the color button follow the active tool.
func (u *windowUI) inplaceColorTarget() string {
	switch {
	case u.textEditing:
		return colorTargetText
	case u.activeTool == editor.ToolText:
		return colorTargetTextDefault
	default:
		return colorTargetStroke
	}
}

func (u *windowUI) inplaceDoneLabel() string {
	if u.appConfig.AutoSave {
		return "복사·저장"
	}
	return "복사"
}

// inplaceBarOrigin places the bar under the selection, above it when there is
// no room, and inside its bottom edge when the selection fills the screen.
func inplaceBarOrigin(view image.Rectangle, bar, window image.Point, gap int) image.Point {
	y := view.Max.Y + gap
	if y+bar.Y+gap > window.Y {
		y = view.Min.Y - gap - bar.Y
	}
	if y < gap {
		y = window.Y - bar.Y - gap
	}
	return image.Pt(max(gap, min(view.Min.X, window.X-bar.X-gap)), y)
}

func (u *windowUI) layoutInplaceBar(gtx layout.Context, view image.Rectangle) {
	in := &u.inplace
	window := gtx.Constraints.Max
	gap := gtx.Dp(unit.Dp(12))
	hint := ""
	tool := func(button *widget.Clickable, kind editor.Tool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if button.Hovered() {
				hint = toolLabel(kind) + "  " + toolShortcutLabel(kind)
			}
			return barIconButton(gtx, button, toolLabel(kind), string(kind), u.activeTool == kind)
		})
	}
	action := func(button *widget.Clickable, label, shortcut, glyph string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if button.Hovered() {
				hint = label + "  " + shortcut
			}
			return barIconButton(gtx, button, label, glyph, false)
		})
	}
	mode := func(kind editor.Tool, button *widget.Clickable, label string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool != kind {
				return layout.Dimensions{}
			}
			return u.barTextButton(gtx, button, label, "", color.NRGBA{}, barHover, barMuted)
		})
	}
	// Room is judged before the bar is measured; its height is one button plus padding.
	popoverAbove := view.Max.Y+gap+gtx.Dp(unit.Dp(48+190)) > window.Y

	children := []layout.FlexChild{
		tool(&u.rectButton, u.shapeButtonTool()),
		tool(&u.penButton, editor.ToolPen),
		mode(editor.ToolPen, &u.penModeButton, penModeLabel(u.penMode)),
		tool(&u.arrowButton, editor.ToolArrow),
		tool(&u.mosaicButton, editor.ToolMosaic),
		mode(editor.ToolMosaic, &u.mosaicModeButton, mosaicModeLabel(u.mosaicMode)),
		tool(&u.highlightButton, editor.ToolHighlight),
		mode(editor.ToolHighlight, &u.highlightModeButton, drawingModeLabel(u.highlightStraight)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.textButton.Hovered() {
				hint = "텍스트  6"
			}
			dims := barIconButton(gtx, &u.textButton, "텍스트", string(editor.ToolText), u.activeTool == editor.ToolText)
			u.layoutTextPopover(gtx, dims, popoverAbove)
			return dims
		}),
		layout.Rigid(barSeparator),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if in.colorButton.Hovered() {
				hint = colorTargetTitle(u.inplaceColorTarget())
			}
			return u.barColorButton(gtx)
		}),
		action(&in.undoButton, "실행 취소", "Ctrl+Z", "undo"),
		layout.Rigid(barSeparator),
		action(&in.windowButton, "편집창에서 열기", "Ctrl+E", "window"),
		action(&in.closeButton, "저장하지 않고 닫기", "Esc", "close"),
	}
	if u.appConfig.AutoSave {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if in.copyOnlyButton.Hovered() {
				hint = "파일로 남기지 않고 복사  Shift+Enter"
			}
			return u.barTextButton(gtx, &in.copyOnlyButton, "복사만", "", barHover, barActive, barText)
		}))
	} else {
		children = append(children, action(&in.saveButton, "복사하고 저장", "Ctrl+S", "save"))
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.barTextButton(gtx, &in.doneButton, u.inplaceDoneLabel(), "Enter", barAccent, barAccentOver, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}),
	)

	barGTX := gtx
	barGTX.Constraints = layout.Constraints{Max: window}
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(6)).Layout(barGTX, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(2))}.Layout(gtx, children...)
	})
	content := macro.Stop()

	origin := inplaceBarOrigin(view, dims.Size, window, gap)
	in.bar = image.Rectangle{Min: origin, Max: origin.Add(dims.Size)}
	defer op.Offset(origin).Push(gtx.Ops).Pop()
	drawPanel(gtx, dims.Size, 14)
	// Swallow clicks between buttons so they do not start a drawing below.
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &in.barTag)
	pointer.CursorDefault.Add(gtx.Ops)
	area.Pop()
	content.Add(gtx.Ops)

	if hint != "" && !u.textEditing {
		u.layoutBarHint(gtx, hint, dims.Size, origin.Y > view.Min.Y && origin.Y+dims.Size.Y+gtx.Dp(unit.Dp(36)) < window.Y)
	}
}

func (u *windowUI) layoutBarHint(gtx layout.Context, text string, bar image.Point, below bool) {
	macro := op.Record(gtx.Ops)
	dims := u.pill(gtx, text)
	call := macro.Stop()
	y := bar.Y + gtx.Dp(unit.Dp(6))
	if !below {
		y = -dims.Size.Y - gtx.Dp(unit.Dp(6))
	}
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (u *windowUI) layoutInplaceSize(gtx layout.Context, view image.Rectangle, size image.Point) {
	macro := op.Record(gtx.Ops)
	dims := u.pill(gtx, fmt.Sprintf("%d × %d", size.X, size.Y))
	call := macro.Stop()
	gap := gtx.Dp(unit.Dp(6))
	y := view.Min.Y - dims.Size.Y - gap
	if y < 0 {
		y = view.Min.Y + gap
	}
	defer op.Offset(image.Pt(max(0, view.Min.X), y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (u *windowUI) pill(gtx layout.Context, text string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(9), Right: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		label := material.Label(u.theme, unit.Sp(12), text)
		label.Color = barText
		label.MaxLines = 1
		return label.Layout(gtx)
	})
	call := macro.Stop()
	fillRounded(gtx.Ops, dims.Size, gtx.Dp(unit.Dp(7)), barBackground)
	call.Add(gtx.Ops)
	return dims
}

type inplaceMenuItem struct {
	label, shortcut string
	action          inplaceAction
}

func (u *windowUI) inplaceMenu() []inplaceMenuItem {
	items := []inplaceMenuItem{{"복사하고 닫기", "Enter", inplaceDone}, {"복사하고 저장", "Ctrl+S", inplaceSave}}
	if u.appConfig.AutoSave {
		items = []inplaceMenuItem{{"복사하고 저장", "Enter", inplaceDone}, {"복사만 하고 버리기", "Shift+Enter", inplaceCopyOnly}}
	}
	return append(items,
		inplaceMenuItem{"앞으로 계속 복사만 하기", "", inplaceQuickMode},
		inplaceMenuItem{"편집창에서 열기", "Ctrl+E", inplaceOpenEditor},
		inplaceMenuItem{"이전 캡처 보기", "", inplaceBrowse},
		inplaceMenuItem{"저장하지 않고 닫기", "Esc", inplaceDiscard},
	)
}

func (u *windowUI) layoutInplaceMenu(gtx layout.Context) {
	in := &u.inplace
	if !in.menuOpen {
		return
	}
	window := gtx.Constraints.Max
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &in.menuTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Press {
			in.menuOpen = false
		}
	}
	dismiss := clip.Rect{Max: window}.Push(gtx.Ops)
	event.Op(gtx.Ops, &in.menuTag)
	pointer.CursorDefault.Add(gtx.Ops)
	dismiss.Pop()

	items := u.inplaceMenu()
	children := make([]layout.FlexChild, len(items))
	for i, item := range items {
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return in.menuItems[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(unit.Dp(34)), gtx.Sp(unit.Sp(26))))
				if in.menuItems[i].Hovered() {
					fillRounded(gtx.Ops, size, gtx.Dp(unit.Dp(8)), barHover)
				}
				gtx.Constraints = layout.Exact(size)
				return layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
						layout.Rigid(u.barLabel(item.label, 13, barText)),
						layout.Rigid(u.barLabel(item.shortcut, 11, barMuted)),
					)
				})
			})
		})
	}
	menuGTX := gtx
	width := min(gtx.Sp(unit.Sp(264)), window.X)
	menuGTX.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, window.Y)}
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(6)).Layout(menuGTX, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	call := macro.Stop()
	at := image.Pt(max(0, min(in.menuAt.X, window.X-dims.Size.X)), max(0, min(in.menuAt.Y, window.Y-dims.Size.Y)))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	drawPanel(gtx, dims.Size, 12)
	call.Add(gtx.Ops)
}

func (u *windowUI) barLabel(text string, size unit.Sp, c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		label := material.Label(u.theme, size, text)
		label.Color = c
		label.MaxLines = 1
		return label.Layout(gtx)
	}
}

func barIconButton(gtx layout.Context, button *widget.Clickable, label, glyph string, active bool) layout.Dimensions {
	side := gtx.Dp(unit.Dp(36))
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(active).Add(gtx.Ops)
		size := image.Pt(side, side)
		if active {
			fillRounded(gtx.Ops, size, gtx.Dp(unit.Dp(9)), barActive)
		} else if button.Hovered() {
			fillRounded(gtx.Ops, size, gtx.Dp(unit.Dp(9)), barHover)
		}
		icon := gtx.Dp(unit.Dp(20))
		defer op.Offset(image.Pt((side-icon)/2, (side-icon)/2)).Push(gtx.Ops).Pop()
		drawGlyph(gtx.Ops, glyph, float32(icon), barText)
		return layout.Dimensions{Size: size}
	})
}

func (u *windowUI) barTextButton(gtx layout.Context, button *widget.Clickable, text, shortcut string, background, hover, foreground color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		macro := op.Record(gtx.Ops)
		content := layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(7))}.Layout(gtx,
			layout.Rigid(u.barLabel(text, 13, foreground)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if shortcut == "" {
					return layout.Dimensions{}
				}
				muted := foreground
				muted.A = 170
				return u.barLabel(shortcut, 11, muted)(gtx)
			}),
		)
		call := macro.Stop()
		padding := gtx.Dp(unit.Dp(12))
		size := image.Pt(content.Size.X+2*padding, max(gtx.Dp(unit.Dp(36)), content.Size.Y+gtx.Dp(unit.Dp(8))))
		if button.Hovered() {
			background = hover
		}
		if background.A != 0 {
			fillRounded(gtx.Ops, size, gtx.Dp(unit.Dp(9)), background)
		}
		defer op.Offset(size.Sub(content.Size).Div(2)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	})
}

func (u *windowUI) barColorButton(gtx layout.Context) layout.Dimensions {
	side := gtx.Dp(unit.Dp(36))
	button := &u.inplace.colorButton
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(colorTargetTitle(u.inplaceColorTarget())).Add(gtx.Ops)
		if button.Hovered() {
			fillRounded(gtx.Ops, image.Pt(side, side), gtx.Dp(unit.Dp(9)), barHover)
		}
		outer := centeredSquare(image.Pt(side/2, side/2), gtx.Dp(unit.Dp(20)))
		inner := outer.Inset(gtx.Dp(unit.Dp(2)))
		rgba := u.targetColor(u.inplaceColorTarget())
		paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 210}, clip.Ellipse(outer).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, color.NRGBA{R: rgba[0], G: rgba[1], B: rgba[2], A: 255}, clip.Ellipse(inner).Op(gtx.Ops))
		return layout.Dimensions{Size: image.Pt(side, side)}
	})
}

func barSeparator(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Dp(unit.Dp(11)), gtx.Dp(unit.Dp(22)))
	line := image.Rect(size.X/2, 0, size.X/2+max(1, gtx.Dp(unit.Dp(1))), size.Y)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 36}, clip.Rect(line).Op())
	return layout.Dimensions{Size: size}
}

func drawPanel(gtx layout.Context, size image.Point, radius unit.Dp) {
	r := gtx.Dp(radius)
	for i := 3; i >= 1; i-- {
		spread := gtx.Dp(unit.Dp(float32(i * 3)))
		shadow := image.Rectangle{Max: size}.Inset(-spread).Add(image.Pt(0, gtx.Dp(unit.Dp(4))))
		paint.FillShape(gtx.Ops, color.NRGBA{A: 26}, clip.UniformRRect(shadow, r+spread).Op(gtx.Ops))
	}
	fillRounded(gtx.Ops, size, r, barBackground)
	drawRoundedOutline(gtx.Ops, image.Rectangle{Max: size}, r, barOutline)
}

func fillRounded(ops *op.Ops, size image.Point, radius int, c color.NRGBA) {
	paint.FillShape(ops, c, clip.UniformRRect(image.Rectangle{Max: size}, radius).Op(ops))
}

// barGlyphs are line icons on a 24x24 grid.
var barGlyphs = map[string][][]f32.Point{
	string(editor.ToolRectangle): {{{X: 4, Y: 6}, {X: 20, Y: 6}, {X: 20, Y: 18}, {X: 4, Y: 18}, {X: 4, Y: 6}, {X: 5, Y: 6}}},
	string(editor.ToolTriangle):  {{{X: 12, Y: 5}, {X: 20, Y: 19}, {X: 4, Y: 19}, {X: 12, Y: 5}, {X: 12.5, Y: 6}}},
	string(editor.ToolPen):       {{{X: 4, Y: 20}, {X: 8, Y: 19}, {X: 20, Y: 7}, {X: 17, Y: 4}, {X: 5, Y: 16}, {X: 4, Y: 20}}, {{X: 14, Y: 7}, {X: 17, Y: 10}}},
	string(editor.ToolArrow):     {{{X: 5, Y: 19}, {X: 19, Y: 5}}, {{X: 10, Y: 5}, {X: 19, Y: 5}, {X: 19, Y: 14}}},
	string(editor.ToolHighlight): {{{X: 4, Y: 21}, {X: 20, Y: 21}}, {{X: 8, Y: 17}, {X: 8, Y: 12}, {X: 15, Y: 4}, {X: 20, Y: 8}, {X: 13, Y: 16}, {X: 8, Y: 17}}},
	string(editor.ToolText):      {{{X: 5, Y: 8}, {X: 5, Y: 5}, {X: 19, Y: 5}, {X: 19, Y: 8}}, {{X: 12, Y: 5}, {X: 12, Y: 19}}, {{X: 9, Y: 19}, {X: 15, Y: 19}}},
	"undo":                       {{{X: 8, Y: 4}, {X: 4, Y: 8}, {X: 8, Y: 12}}, {{X: 4, Y: 8}, {X: 14, Y: 8}, {X: 18, Y: 10}, {X: 19.5, Y: 14}, {X: 18, Y: 18}, {X: 14, Y: 20}, {X: 10, Y: 20}}},
	"window":                     {{{X: 14, Y: 4}, {X: 20, Y: 4}, {X: 20, Y: 10}}, {{X: 20, Y: 4}, {X: 11, Y: 13}}, {{X: 18, Y: 14}, {X: 18, Y: 20}, {X: 4, Y: 20}, {X: 4, Y: 6}, {X: 10, Y: 6}}},
	"close":                      {{{X: 6, Y: 6}, {X: 18, Y: 18}}, {{X: 18, Y: 6}, {X: 6, Y: 18}}},
	"save":                       {{{X: 12, Y: 4}, {X: 12, Y: 15}}, {{X: 7, Y: 10.5}, {X: 12, Y: 15.5}, {X: 17, Y: 10.5}}, {{X: 5, Y: 20}, {X: 19, Y: 20}}},
}

func drawGlyph(ops *op.Ops, glyph string, size float32, c color.NRGBA) {
	k := size / 24
	switch glyph {
	case string(editor.ToolCircle):
		ring := image.Rect(int(4*k), int(4*k), int(20*k), int(20*k))
		paint.FillShape(ops, c, clip.Stroke{Path: clip.Ellipse(ring).Path(ops), Width: 1.8 * k}.Op())
		return
	case string(editor.ToolMosaic):
		for row := range 3 {
			for col := range 3 {
				shade := c
				if (row+col)%2 == 1 {
					shade.A = 90
				}
				cell := image.Rect(int((4+float32(col)*5.5)*k), int((4+float32(row)*5.5)*k), int((9+float32(col)*5.5)*k), int((9+float32(row)*5.5)*k))
				paint.FillShape(ops, shade, clip.Rect(cell).Op())
			}
		}
		return
	}
	for _, line := range barGlyphs[glyph] {
		points := make([]f32.Point, len(line))
		for i, p := range line {
			points[i] = p.Mul(k)
		}
		drawIconPolyline(ops, points, c, 1.8*k)
	}
}
