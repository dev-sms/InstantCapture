package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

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
	"instantcapture/internal/workflow"
)

func penModeLabel(mode editor.PenMode) string {
	switch mode {
	case editor.PenModeFreehand:
		return "자유형"
	case editor.PenModeRectangle:
		return "네모"
	default:
		return "직선"
	}
}

func nextPenMode(mode editor.PenMode) editor.PenMode {
	switch mode {
	case editor.PenModeStraight:
		return editor.PenModeFreehand
	case editor.PenModeFreehand:
		return editor.PenModeRectangle
	default:
		return editor.PenModeStraight
	}
}

func mosaicModeLabel(mode editor.MosaicMode) string {
	switch mode {
	case editor.MosaicModeFreehand:
		return "자유형"
	case editor.MosaicModeRectangle:
		return "네모"
	default:
		return "직선"
	}
}

func nextMosaicMode(mode editor.MosaicMode) editor.MosaicMode {
	switch mode {
	case editor.MosaicModeStraight:
		return editor.MosaicModeFreehand
	case editor.MosaicModeFreehand:
		return editor.MosaicModeRectangle
	default:
		return editor.MosaicModeStraight
	}
}

// editBar holds the controls shared by the in-place bar and the editor bar.
type editBar struct {
	color      widget.Clickable
	undo       widget.Clickable
	redo       widget.Clickable
	rotate     widget.Clickable
	rotateOpen bool
	brushDirty bool
	tag        inputTag
	modeTag    inputTag
	// Bounds of the editor bar in the window, for placing the color picker.
	bounds image.Rectangle
	hint   string
}

func (u *windowUI) handleEditBarButtons(gtx layout.Context) {
	b := &u.editBar
	for b.color.Clicked(gtx) {
		u.openColorPicker(u.activeColorTarget())
	}
	for b.undo.Clicked(gtx) {
		if u.commitTextEditing() {
			u.undoEdit()
		}
	}
	for b.redo.Clicked(gtx) {
		if u.commitTextEditing() {
			u.redoEdit()
		}
	}
	for b.rotate.Clicked(gtx) {
		b.rotateOpen = !b.rotateOpen
	}
}

// activeColorTarget makes the color button follow the active tool.
func (u *windowUI) activeColorTarget() string {
	switch {
	case u.textEditing:
		return colorTargetText
	case u.activeTool == editor.ToolText:
		return colorTargetTextDefault
	case u.activeTool == editor.ToolHighlight:
		return colorTargetHighlight
	default:
		return colorTargetStroke
	}
}

// brushHint explains the Alt+right-drag gesture for the active tool.
func (u *windowUI) brushHint() string {
	const gesture = "Alt + 우클릭 드래그:  좌우로 굵기"
	switch u.activeTool {
	case editor.ToolText:
		return ""
	case editor.ToolHighlight:
		return gesture + ",  위아래로 불투명도"
	case editor.ToolMosaic:
		return gesture + ",  위아래로 블록 크기"
	default:
		return gesture
	}
}

func (u *windowUI) brushWidth() int {
	switch u.activeTool {
	case editor.ToolHighlight:
		return u.appConfig.HighlighterWidth
	case editor.ToolMosaic:
		return u.appConfig.MosaicWidth
	default:
		return u.appConfig.StrokeWidth
	}
}

func (u *windowUI) layoutBrushControl(gtx layout.Context) layout.Dimensions {
	slider, _ := u.brushAdjustSliders()
	if slider == nil {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(4))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				width := gtx.Dp(unit.Dp(92))
				gtx.Constraints = layout.Exact(image.Pt(width, gtx.Dp(unit.Dp(32))))
				if u.showSettings {
					// Settings shows the same slider; laying it out twice would
					// measure drags against the wrong one.
					return layout.Dimensions{Size: gtx.Constraints.Max}
				}
				before := slider.Value
				dims := material.Slider(u.theme, slider).Layout(gtx)
				if slider.Value != before {
					u.applyBrushSliders()
					u.clearMosaicHoverCache()
					u.editBar.brushDirty = true
				}
				if u.editBar.brushDirty && !slider.Dragging() {
					u.editBar.brushDirty = false
					u.persistConfig()
				}
				return dims
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := u.barLabel(fmt.Sprintf("%dpx", u.brushWidth()), 12, barText)(gtx)
				dims.Size.X = max(dims.Size.X, gtx.Sp(unit.Sp(38)))
				return dims
			}),
		)
	})
}

// editBarTools returns the tool, brush, color, and history controls. Both bars
// use it so they always look and work the same.
func (u *windowUI) editBarTools(popoverAbove, compact bool) []layout.FlexChild {
	b := &u.editBar
	b.hint = ""
	tool := func(button *widget.Clickable, kind editor.Tool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if button.Hovered() {
				b.hint = toolLabel(kind) + "  " + toolShortcutLabel(kind)
			}
			dims := barIconButton(gtx, button, toolLabel(kind)+" 단축키 "+toolShortcutLabel(kind), string(kind), u.activeTool == kind)
			if kind == editor.ToolText {
				u.layoutTextPopover(gtx, dims, popoverAbove)
			}
			return dims
		})
	}
	mode := func(kind editor.Tool, button *widget.Clickable, label string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool != kind {
				return layout.Dimensions{}
			}
			if button.Hovered() {
				b.hint = "그리기 방식 바꾸기  " + toolShortcutLabel(kind)
			}
			return u.barTextButton(gtx, button, label, "", color.NRGBA{}, barHover, barMuted)
		})
	}
	children := []layout.FlexChild{
		tool(&u.rectButton, u.shapeButtonTool()),
		tool(&u.penButton, editor.ToolPen),
		mode(editor.ToolPen, &u.penModeButton, penModeLabel(u.penMode)),
		tool(&u.arrowButton, editor.ToolArrow),
		tool(&u.mosaicButton, editor.ToolMosaic),
		mode(editor.ToolMosaic, &u.mosaicModeButton, mosaicModeLabel(u.mosaicMode)),
		tool(&u.highlightButton, editor.ToolHighlight),
		mode(editor.ToolHighlight, &u.highlightModeButton, drawingModeLabel(u.highlightStraight)),
		tool(&u.textButton, editor.ToolText),
		layout.Rigid(barSeparator),
	}
	if !compact {
		children = append(children, layout.Rigid(u.layoutBrushControl))
	}
	return append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool == editor.ToolMosaic {
				return layout.Dimensions{} // Mosaic takes its color from the image.
			}
			if b.color.Hovered() {
				b.hint = colorTargetTitle(u.activeColorTarget())
			}
			return u.barColorButton(gtx)
		}),
		u.barAction(&b.undo, "실행 취소", "Ctrl+Z", "undo"),
		u.barAction(&b.redo, "다시 실행", "Ctrl+Y", "redo"),
		layout.Rigid(barSeparator),
	)
}

func (u *windowUI) barAction(button *widget.Clickable, label, shortcut, glyph string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if button.Hovered() {
			u.editBar.hint = label + "  " + shortcut
		}
		return barIconButton(gtx, button, label, glyph, false)
	})
}

// layoutBarPanel draws children as one floating bar at the origin place returns
// for its size.
func (u *windowUI) layoutBarPanel(gtx layout.Context, children []layout.FlexChild, place func(image.Point) image.Point) image.Rectangle {
	barGTX := gtx
	barGTX.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(6)).Layout(barGTX, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(2))}.Layout(gtx, children...)
	})
	content := macro.Stop()
	origin := place(dims.Size)
	defer op.Offset(origin).Push(gtx.Ops).Pop()
	drawPanel(gtx, dims.Size, 14)
	// Swallow clicks between buttons so they do not start a drawing below.
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.editBar.tag)
	pointer.CursorDefault.Add(gtx.Ops)
	area.Pop()
	content.Add(gtx.Ops)
	return image.Rectangle{Min: origin, Max: origin.Add(dims.Size)}
}

// layoutEditorBar is the bar under the canvas in the editor window.
func (u *windowUI) layoutEditorBar(gtx layout.Context) layout.Dimensions {
	if u.controller == nil || u.controller.Mode != workflow.ModeEditing {
		u.editBar.bounds = image.Rectangle{}
		return layout.Dimensions{}
	}
	width := gtx.Constraints.Max.X
	compact := width < gtx.Dp(unit.Dp(610))+gtx.Sp(unit.Sp(285))
	children := append(u.editBarTools(true, compact),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.editBar.rotate.Hovered() {
				u.editBar.hint = "회전·반전"
			}
			dims := barIconButton(gtx, &u.editBar.rotate, "회전·반전", "rotate", u.editBar.rotateOpen)
			u.layoutTransformPopover(gtx, dims)
			return dims
		}),
		layout.Rigid(barSeparator),
		layout.Rigid(u.layoutCopyFormatButton),
		u.barAction(&u.saveButton, "다른 이름으로 저장", "Ctrl+S", "save"),
		layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.barTextButton(gtx, &u.copyButton, "복사", "Ctrl+C", barAccent, barAccentOver, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}),
	)
	margin := gtx.Dp(unit.Dp(8))
	paint.FillShape(gtx.Ops, canvasBackground, clip.Rect{Max: image.Pt(width, gtx.Dp(unit.Dp(64)))}.Op())
	bounds := u.layoutBarPanel(gtx, children, func(size image.Point) image.Point {
		return image.Pt(max(0, (width-size.X)/2), margin/2)
	})
	u.editBar.bounds = bounds
	return layout.Dimensions{Size: image.Pt(width, bounds.Max.Y+margin+margin/2)}
}

// layoutTransformPopover shows rotate and flip buttons above their bar button.
func (u *windowUI) layoutTransformPopover(gtx layout.Context, anchor layout.Dimensions) {
	if !u.editBar.rotateOpen {
		return
	}
	outer := op.Record(gtx.Ops)
	popoverGTX := gtx
	popoverGTX.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(unit.Dp(560)), gtx.Dp(unit.Dp(200)))}
	inner := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(8)).Layout(popoverGTX, u.layoutTransformControls)
	content := inner.Stop()
	offset := op.Offset(image.Pt((anchor.Size.X-dims.Size.X)/2, -dims.Size.Y-gtx.Dp(unit.Dp(14)))).Push(gtx.Ops)
	drawPanel(gtx, dims.Size, 12)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.transformButtons)
	area.Pop()
	content.Add(gtx.Ops)
	offset.Pop()
	op.Defer(gtx.Ops, outer.Stop())
}

func (u *windowUI) layoutToolbar(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, toolbarHeight(gtx.Metric))
	gtx.Constraints = layout.Exact(size)
	paint.FillShape(gtx.Ops, chromeBackground, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, barOutline, clip.Rect(image.Rect(0, size.Y-1, size.X, size.Y)).Op())
	modeBackground := barHover
	if u.showModeDropdown {
		modeBackground = barActive
	}
	layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.barTextButton(gtx, &u.newCaptureButton, "새 캡처", u.appConfig.Hotkey, barAccent, barAccentOver, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.barTextButton(gtx, &u.captureModeButton, modeLabel(u.appConfig.CaptureMode)+"  ▾", "", modeBackground, barActive, barText)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.barTextButton(gtx, &u.loadImageButton, "이미지 열기", "", color.NRGBA{}, barHover, barText)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutSwitch(gtx, &u.outputBorderButton, "외곽선", u.appConfig.OutputBorderEnabled)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutSwitch(gtx, &u.autoSaveButton, "자동 저장", u.appConfig.AutoSave)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.barTextButton(gtx, &u.settingsButton, "설정", "", color.NRGBA{}, barHover, barText)
			}),
		)
	})
	return layout.Dimensions{Size: size}
}

func toolbarHeight(metric unit.Metric) int {
	pxPerDp := metric.PxPerDp
	if pxPerDp <= 0 {
		pxPerDp = 1
	}
	pxPerSp := metric.PxPerSp
	if pxPerSp <= 0 {
		pxPerSp = pxPerDp
	}
	dp := func(value float32) int { return int(math.Ceil(float64(value * pxPerDp))) }
	return max(dp(52), int(math.Ceil(float64(13*pxPerSp*1.5)))+dp(24))
}

// layoutModeMenu lists the capture modes under their header button.
func (u *windowUI) layoutModeMenu(gtx layout.Context, top int) {
	if !u.showModeDropdown {
		return
	}
	modes := []string{"Region", "Window", "Scroll", "Freeform", "Fullscreen"}
	entries := make([]menuEntry, len(modes))
	for i, mode := range modes {
		entries[i] = menuEntry{button: &u.captureModeItems[i], label: modeLabel(mode), active: u.appConfig.CaptureMode == mode}
	}
	entries = append(entries, menuEntry{button: &u.delayedCaptureButton, label: fmt.Sprintf("%d초 뒤 캡처", oneShotDelay)})
	at := image.Pt(gtx.Dp(unit.Dp(12)), top+gtx.Dp(unit.Dp(6)))
	u.layoutMenu(gtx, at, 180, entries, &u.editBar.modeTag, func() { u.showModeDropdown = false })
}

type menuEntry struct {
	button          *widget.Clickable
	label, shortcut string
	active          bool
}

// layoutMenu draws a popup menu near at. A press anywhere else dismisses it.
func (u *windowUI) layoutMenu(gtx layout.Context, at image.Point, width unit.Sp, entries []menuEntry, dismissTag event.Tag, dismiss func()) {
	window := gtx.Constraints.Max
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: dismissTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Press {
			dismiss()
		}
	}
	outside := clip.Rect{Max: window}.Push(gtx.Ops)
	event.Op(gtx.Ops, dismissTag)
	pointer.CursorDefault.Add(gtx.Ops)
	outside.Pop()

	menuGTX := gtx
	menuWidth := min(gtx.Sp(width), window.X)
	menuGTX.Constraints = layout.Constraints{Min: image.Pt(menuWidth, 0), Max: image.Pt(menuWidth, window.Y)}
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(6)).Layout(menuGTX, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.menuItems(entries)...)
	})
	call := macro.Stop()
	at = image.Pt(max(0, min(at.X, window.X-dims.Size.X)), max(0, min(at.Y, window.Y-dims.Size.Y)))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	drawPanel(gtx, dims.Size, 12)
	call.Add(gtx.Ops)
}

func (u *windowUI) menuItems(entries []menuEntry) []layout.FlexChild {
	children := make([]layout.FlexChild, len(entries))
	for i, entry := range entries {
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return entry.button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.SelectedOp(entry.active).Add(gtx.Ops)
				size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(unit.Dp(34)), gtx.Sp(unit.Sp(26))))
				if entry.active {
					fillRounded(gtx.Ops, size, gtx.Dp(unit.Dp(8)), barActive)
				} else if entry.button.Hovered() {
					fillRounded(gtx.Ops, size, gtx.Dp(unit.Dp(8)), barHover)
				}
				gtx.Constraints = layout.Exact(size)
				return layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
						layout.Rigid(u.barLabel(entry.label, 13, barText)),
						layout.Rigid(u.barLabel(entry.shortcut, 11, barMuted)),
					)
				})
			})
		})
	}
	return children
}

// layoutSwitch is an on/off control with its label.
func (u *windowUI) layoutSwitch(gtx layout.Context, button *widget.Clickable, label string, on bool) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Switch.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(9), Right: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawSwitch(gtx, on) }),
				layout.Rigid(u.barLabel(label, 13, barText)),
			)
		})
		call := macro.Stop()
		if button.Hovered() {
			fillRounded(gtx.Ops, dims.Size, gtx.Dp(unit.Dp(9)), barHover)
		}
		call.Add(gtx.Ops)
		return dims
	})
}

func drawSwitch(gtx layout.Context, on bool) layout.Dimensions {
	size := image.Pt(gtx.Dp(unit.Dp(30)), gtx.Dp(unit.Dp(18)))
	track, knob := barActive, barMuted
	inset := gtx.Dp(unit.Dp(3))
	side := size.Y - 2*inset
	x := inset
	if on {
		track, knob = barAccent, color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		x = size.X - inset - side
	}
	fillRounded(gtx.Ops, size, size.Y/2, track)
	paint.FillShape(gtx.Ops, knob, clip.Ellipse(image.Rect(x, inset, x+side, inset+side)).Op(gtx.Ops))
	return layout.Dimensions{Size: size}
}

func (u *windowUI) layoutStatusBar(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, statusBarHeight(gtx.Metric))
	gtx.Constraints = layout.Exact(size)
	paint.FillShape(gtx.Ops, chromeBackground, clip.Rect{Max: size}.Op())
	right := ""
	if u.controller != nil && u.controller.Mode == workflow.ModeEditing {
		right = fmt.Sprintf("%.0f%%  ·  Ctrl+휠 확대  ·  가운데 버튼 이동", u.canvasZoom*100)
		if hint := u.brushHint(); hint != "" {
			right = hint + "  ·  " + right
		}
		if u.editBar.hint != "" {
			right = u.editBar.hint
		}
	}
	layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(9))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dot := gtx.Dp(unit.Dp(7))
				paint.FillShape(gtx.Ops, statusIndicatorColor(u.status), clip.Ellipse(image.Rect(0, 0, dot, dot)).Op(gtx.Ops))
				return layout.Dimensions{Size: image.Pt(dot, dot)}
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				dims := u.barLabel(u.status, 12, barText)(gtx)
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}),
			layout.Rigid(u.barLabel(right, 11, barMuted)),
		)
	})
	return layout.Dimensions{Size: size}
}

func statusBarHeight(metric unit.Metric) int {
	pxPerDp := metric.PxPerDp
	if pxPerDp <= 0 {
		pxPerDp = 1
	}
	pxPerSp := metric.PxPerSp
	if pxPerSp <= 0 {
		pxPerSp = pxPerDp
	}
	return max(int(math.Ceil(float64(32*pxPerDp))), int(math.Ceil(float64(12*pxPerSp*1.5)))+int(math.Ceil(float64(12*pxPerDp))))
}

func statusIndicatorColor(status string) color.NRGBA {
	if strings.Contains(status, "실패") || strings.Contains(status, "오류") {
		return color.NRGBA{R: 255, G: 69, B: 58, A: 255}
	}
	if strings.Contains(status, "중") || strings.Contains(status, "진행") {
		return color.NRGBA{R: 255, G: 214, B: 10, A: 255}
	}
	return color.NRGBA{R: 48, G: 209, B: 88, A: 255}
}

func onOff(enabled bool) string {
	if enabled {
		return "켬"
	}
	return "끔"
}

func drawingModeLabel(straight bool) string {
	if straight {
		return "직선"
	}
	return "자유형"
}

func textAlignmentLabel(alignment editor.TextAlignment) string {
	switch alignment {
	case editor.TextAlignCenter:
		return "가운데"
	case editor.TextAlignRight:
		return "오른쪽"
	default:
		return "왼쪽"
	}
}

func nextTextAlignment(alignment editor.TextAlignment) editor.TextAlignment {
	switch alignment {
	case editor.TextAlignLeft:
		return editor.TextAlignCenter
	case editor.TextAlignCenter:
		return editor.TextAlignRight
	default:
		return editor.TextAlignLeft
	}
}

func modeLabel(mode string) string {
	switch mode {
	case "Region":
		return "영역"
	case "Window":
		return "창"
	case "Scroll":
		return "스크롤"
	case "Freeform":
		return "자유형"
	case "Fullscreen":
		return "전체화면"
	default:
		return mode
	}
}

func toolLabel(tool editor.Tool) string {
	switch tool {
	case editor.ToolPen:
		return "펜"
	case editor.ToolRectangle:
		return "사각형"
	case editor.ToolTriangle:
		return "삼각형"
	case editor.ToolCircle:
		return "원"
	case editor.ToolArrow:
		return "화살표"
	case editor.ToolLine:
		return "선"
	case editor.ToolHighlight:
		return "형광펜"
	case editor.ToolMosaic:
		return "모자이크"
	case editor.ToolText:
		return "텍스트"
	default:
		return string(tool)
	}
}

func toolShortcutLabel(tool editor.Tool) string {
	switch tool {
	case editor.ToolRectangle, editor.ToolTriangle, editor.ToolCircle:
		return "1"
	case editor.ToolPen:
		return "2"
	case editor.ToolArrow:
		return "3"
	case editor.ToolMosaic:
		return "4"
	case editor.ToolHighlight:
		return "5"
	case editor.ToolText:
		return "6"
	default:
		return ""
	}
}

func (u *windowUI) activeToolLabel() string {
	if u.activeTool == editor.ToolPen {
		return "펜(" + penModeLabel(u.penMode) + ")"
	}
	if u.activeTool == editor.ToolMosaic {
		return "모자이크(" + mosaicModeLabel(u.mosaicMode) + ")"
	}
	if u.activeTool == editor.ToolHighlight {
		return "형광펜(" + drawingModeLabel(u.highlightStraight) + ")"
	}
	return toolLabel(u.activeTool)
}
