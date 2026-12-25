package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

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

func (u *windowUI) layoutToolbar(gtx layout.Context) layout.Dimensions {
	singleRow := gtx.Constraints.Max.X >= gtx.Dp(unit.Dp(toolbarSingleRowMinWidth))
	barHeight := toolbarHeight(gtx.Metric, singleRow)
	gtx.Constraints.Min.Y = barHeight
	gtx.Constraints.Max.Y = barHeight
	paint.FillShape(gtx.Ops, color.NRGBA{R: 24, G: 24, B: 28, A: 250}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 18}, clip.Rect{Min: image.Pt(0, barHeight-1), Max: image.Pt(gtx.Constraints.Max.X, barHeight)}.Op())
	return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if singleRow {
			return u.layoutSingleRowToolbar(gtx)
		}
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(4))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutPrimaryToolbar(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutMarkupToolbar(gtx)
			}),
		)
	})
}

func toolbarHeight(metric unit.Metric, singleRow bool) int {
	pxPerDp := metric.PxPerDp
	if pxPerDp <= 0 {
		pxPerDp = 1
	}
	pxPerSp := metric.PxPerSp
	if pxPerSp <= 0 {
		pxPerSp = pxPerDp
	}
	dp := func(value float32) int { return int(math.Ceil(float64(value * pxPerDp))) }
	textLine := int(math.Ceil(float64(13 * pxPerSp * 1.5)))
	rowHeight := max(dp(48), textLine+dp(20))
	if singleRow {
		return rowHeight + dp(8)
	}
	return rowHeight*2 + dp(12)
}

func (u *windowUI) layoutSingleRowToolbar(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(6))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toggleButton(u.theme, &u.captureModeButton, modeLabel(u.appConfig.CaptureMode)+"  ▾", u.showModeDropdown).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return accentButton(u.theme, &u.newCaptureButton, "새 캡처").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return neutralButton(u.theme, &u.loadImageButton, "이미지 열기").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconToolButton(gtx, &u.rectButton, u.shapeButtonTool())
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.iconToolButton(gtx, &u.penButton, editor.ToolPen) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool != editor.ToolPen {
				return layout.Dimensions{}
			}
			return toggleButton(u.theme, &u.penModeButton, penModeLabel(u.penMode), u.penMode != editor.PenModeStraight).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconToolButton(gtx, &u.arrowButton, editor.ToolArrow)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconToolButton(gtx, &u.mosaicButton, editor.ToolMosaic)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool != editor.ToolMosaic {
				return layout.Dimensions{}
			}
			return toggleButton(u.theme, &u.mosaicModeButton, mosaicModeLabel(u.mosaicMode), u.mosaicMode != editor.MosaicModeStraight).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconToolButton(gtx, &u.highlightButton, editor.ToolHighlight)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool != editor.ToolHighlight {
				return layout.Dimensions{}
			}
			return toggleButton(u.theme, &u.highlightModeButton, drawingModeLabel(u.highlightStraight), u.highlightStraight).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutTextToolButton(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toggleButton(u.theme, &u.outputBorderButton, "외곽선 "+onOff(u.appConfig.OutputBorderEnabled), u.appConfig.OutputBorderEnabled).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toggleButton(u.theme, &u.autoSaveButton, "자동 저장 "+onOff(u.appConfig.AutoSave), u.appConfig.AutoSave).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutCopyButton(gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutCopyFormatButton(gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutSaveButton(gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toggleButton(u.theme, &u.settingsButton, "설정", u.showSettings).Layout(gtx)
		}),
	)
}

func (u *windowUI) layoutPrimaryToolbar(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toggleButton(u.theme, &u.captureModeButton, modeLabel(u.appConfig.CaptureMode)+"  ▾", u.showModeDropdown).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return accentButton(u.theme, &u.newCaptureButton, "새 캡처").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return neutralButton(u.theme, &u.loadImageButton, "이미지 열기").Layout(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutCopyButton(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutCopyFormatButton(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutSaveButton(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toggleButton(u.theme, &u.settingsButton, "설정", u.showSettings).Layout(gtx)
		}),
	)
}

func (u *windowUI) layoutCopyButton(gtx layout.Context) layout.Dimensions {
	editing := u.controller != nil && u.controller.Mode == workflow.ModeEditing
	return enabledWidget(gtx, editing, func(gtx layout.Context) layout.Dimensions {
		style := neutralButton(u.theme, &u.copyButton, "복사")
		if !editing {
			style = disabledButton(u.theme, &u.copyButton, "복사")
		}
		return style.Layout(gtx)
	})
}

func (u *windowUI) layoutSaveButton(gtx layout.Context) layout.Dimensions {
	editing := u.controller != nil && u.controller.Mode == workflow.ModeEditing
	return enabledWidget(gtx, editing, func(gtx layout.Context) layout.Dimensions {
		style := neutralButton(u.theme, &u.saveButton, "저장")
		if !editing {
			style = disabledButton(u.theme, &u.saveButton, "저장")
		}
		return style.Layout(gtx)
	})
}

func (u *windowUI) layoutMarkupToolbar(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(7))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				label := material.Body2(u.theme, "마크업")
				label.TextSize = unit.Sp(12)
				label.Color = color.NRGBA{R: 160, G: 160, B: 170, A: 255}
				return label.Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconToolButton(gtx, &u.rectButton, u.shapeButtonTool())
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.iconToolButton(gtx, &u.penButton, editor.ToolPen) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool != editor.ToolPen {
				return layout.Dimensions{}
			}
			return toggleButton(u.theme, &u.penModeButton, penModeLabel(u.penMode), u.penMode != editor.PenModeStraight).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconToolButton(gtx, &u.arrowButton, editor.ToolArrow)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconToolButton(gtx, &u.mosaicButton, editor.ToolMosaic)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool != editor.ToolMosaic {
				return layout.Dimensions{}
			}
			return toggleButton(u.theme, &u.mosaicModeButton, mosaicModeLabel(u.mosaicMode), u.mosaicMode != editor.MosaicModeStraight).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconToolButton(gtx, &u.highlightButton, editor.ToolHighlight)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.activeTool != editor.ToolHighlight {
				return layout.Dimensions{}
			}
			return toggleButton(u.theme, &u.highlightModeButton, drawingModeLabel(u.highlightStraight), u.highlightStraight).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutTextToolButton(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layoutStatusPill(gtx, u.theme, u.activeToolLabel())
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toggleButton(u.theme, &u.outputBorderButton, "결과 외곽선 "+onOff(u.appConfig.OutputBorderEnabled), u.appConfig.OutputBorderEnabled).Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toggleButton(u.theme, &u.autoSaveButton, "자동 저장 "+onOff(u.appConfig.AutoSave), u.appConfig.AutoSave).Layout(gtx)
		}),
	)
}

func (u *windowUI) layoutStatusBar(gtx layout.Context) layout.Dimensions {
	height := statusBarHeight(gtx.Metric)
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	paint.FillShape(gtx.Ops, color.NRGBA{R: 20, G: 20, B: 24, A: 252}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 16}, clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, 1)}.Op())
	return layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(10))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dot := gtx.Dp(unit.Dp(7))
				paint.FillShape(gtx.Ops, statusIndicatorColor(u.status), clip.RRect{Rect: image.Rect(0, 0, dot, dot), SE: dot, SW: dot, NW: dot, NE: dot}.Op(gtx.Ops))
				return layout.Dimensions{Size: image.Pt(dot, dot)}
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				label := material.Body2(u.theme, u.status)
				label.TextSize = unit.Sp(12)
				label.MaxLines = 1
				label.Color = color.NRGBA{R: 205, G: 205, B: 214, A: 255}
				return label.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				text := u.appConfig.Hotkey + "  " + u.hotkeyActionValueLabel()
				if u.controller != nil && u.controller.Mode == workflow.ModeEditing {
					text = fmt.Sprintf("%s  ·  %.0f%%  ·  Ctrl+휠 확대  ·  가운데 드래그 이동  ·  Alt+우클릭 드래그 브러시 조절", u.activeToolLabel(), u.canvasZoom*100)
				}
				label := material.Body2(u.theme, text)
				label.TextSize = unit.Sp(11)
				label.Color = color.NRGBA{R: 126, G: 126, B: 138, A: 255}
				return label.Layout(gtx)
			}),
		)
	})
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
	return max(int(math.Ceil(float64(36*pxPerDp))), int(math.Ceil(float64(12*pxPerSp*1.5)))+int(math.Ceil(float64(14*pxPerDp))))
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

func (u *windowUI) iconToolButton(gtx layout.Context, button *widget.Clickable, tool editor.Tool) layout.Dimensions {
	active := u.activeTool == tool
	size := image.Pt(gtx.Dp(unit.Dp(44)), gtx.Dp(unit.Dp(44)))
	gtx.Constraints.Min = size
	gtx.Constraints.Max = size
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		shortcut := toolShortcutLabel(tool)
		semantic.LabelOp(toolLabel(tool) + " 단축키 " + shortcut).Add(gtx.Ops)
		semantic.SelectedOp(active).Add(gtx.Ops)
		bg := color.NRGBA{R: 48, G: 48, B: 54, A: 255}
		fg := color.NRGBA{R: 235, G: 235, B: 240, A: 255}
		if button.Hovered() {
			bg = color.NRGBA{R: 60, G: 60, B: 68, A: 255}
		}
		if button.Pressed() {
			bg = color.NRGBA{R: 72, G: 72, B: 82, A: 255}
		}
		if active {
			bg = color.NRGBA{R: 10, G: 132, B: 255, A: 255}
			fg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			if tool == editor.ToolHighlight {
				if u.highlightStraight {
					bg = color.NRGBA{R: 14, G: 165, B: 233, A: 255}
				} else {
					bg = color.NRGBA{R: 250, G: 204, B: 21, A: 255}
				}
			}
			if tool == editor.ToolMosaic {
				bg = color.NRGBA{R: 99, G: 102, B: 241, A: 255}
			}
		}
		inset := 0
		if button.Pressed() {
			inset = 2
		}
		paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: image.Rect(inset, inset, size.X-inset, size.Y-inset), SE: 11, SW: 11, NW: 11, NE: 11}.Op(gtx.Ops))
		iconOffset := op.Offset(image.Pt(0, -3)).Push(gtx.Ops)
		drawToolIcon(gtx.Ops, tool, size, fg)
		iconOffset.Pop()
		drawToolShortcutLabel(gtx, u.theme, shortcut, size, fg)
		return layout.Dimensions{Size: size}
	})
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
