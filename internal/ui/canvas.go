package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"instantcapture/internal/coords"
	"instantcapture/internal/editor"
	"instantcapture/internal/workflow"
)

func (u *windowUI) highlighterPoints() []editor.Point {
	return u.drawingPoints(u.highlightStraight)
}

func (u *windowUI) drawingPoints(straight bool) []editor.Point {
	if straight {
		return []editor.Point{u.dragStart, u.dragNow}
	}
	return u.penPoints
}

func (u *windowUI) isFreehandTool() bool {
	return (u.activeTool == editor.ToolPen && u.penMode == editor.PenModeFreehand) ||
		(u.activeTool == editor.ToolMosaic && u.mosaicMode == editor.MosaicModeFreehand) ||
		(u.activeTool == editor.ToolHighlight && !u.highlightStraight)
}

func (u *windowUI) penRenderCommand() editor.RenderCommand {
	command := editor.RenderCommand{
		Tool:    editor.ToolPen,
		Style:   u.controller.AnnotationStyle,
		PenMode: u.penMode,
	}
	if u.penMode == editor.PenModeRectangle {
		command.Rect = editor.NewRect(u.dragStart, u.dragNow)
	} else {
		command.Points = u.drawingPoints(u.penMode == editor.PenModeStraight)
	}
	return command
}

func (u *windowUI) mosaicRenderCommand() editor.RenderCommand {
	command := editor.RenderCommand{
		Tool:            editor.ToolMosaic,
		Style:           u.controller.MosaicStyle,
		MosaicMode:      u.mosaicMode,
		MosaicBlockSize: u.controller.MosaicBlockSize,
	}
	if u.mosaicMode == editor.MosaicModeRectangle {
		command.Rect = editor.NewRect(u.dragStart, u.dragNow)
	} else {
		command.Points = u.drawingPoints(u.mosaicMode == editor.MosaicModeStraight)
	}
	return command
}

func (u *windowUI) layoutCanvas(gtx layout.Context, w *app.Window) layout.Dimensions {
	size := gtx.Constraints.Max
	canvasBounds := image.Rectangle{Max: size}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	if u.inplace.active {
		u.drawInplaceBackdrop(gtx.Ops, size)
	} else {
		paint.FillShape(gtx.Ops, canvasBackground, clip.Rect{Max: size}.Op())
	}

	var source image.Image
	switch u.controller.Mode {
	case workflow.ModeSelecting:
		source = u.controller.FullScreenImage
	case workflow.ModeEditing:
		source = u.controller.CapturedImage
	}

	if source == nil {
		u.clearCanvasImageOp()
		return u.layoutEmptyCanvas(gtx, size)
	}

	sourceRect := image.Rectangle{Max: source.Bounds().Size()}
	viewport := u.canvasViewport(sourceRect, canvasBounds)
	if viewport.View.Empty() {
		return layout.Dimensions{Size: size}
	}
	u.syncCanvasPointer(viewport, sourceRect)

	u.addCanvasCursor(gtx.Ops)
	event.Op(gtx.Ops, &u.canvasTag)
	u.handleCanvasPointer(gtx, w, sourceRect, canvasBounds, viewport)
	if u.controller.Mode == workflow.ModeEditing {
		source = u.controller.CapturedImage
		sourceRect = image.Rectangle{Max: source.Bounds().Size()}
	}
	viewport = u.canvasViewport(sourceRect, canvasBounds)
	if viewport.View.Empty() {
		return layout.Dimensions{Size: size}
	}
	u.syncCanvasPointer(viewport, sourceRect)

	img := source
	var textView textLayerView
	textBaseVisible := false
	textLayerVisible := false
	if u.controller.Mode == workflow.ModeEditing {
		if u.activeTool != editor.ToolMosaic && u.mosaicHoverImage != nil {
			u.clearMosaicHoverCache()
		}
		var rendered *image.RGBA
		var err error
		if u.textEditing {
			u.fitTextEditingRect(sourceRect)
			command := u.textEditingCommand()
			command.TextStyle = textEditingPreviewStyle(u.textEditingStyle)
			textView = textLayerViewFor(command.Rect, command.TextStyle.FontSize, viewport, canvasBounds)
			var fast bool
			fast, err = u.prepareTextPreview(command, textView)
			if fast && err == nil {
				img = u.textPreview.base
				textBaseVisible = true
				textLayerVisible = u.textPreview.layer != nil
			}
			if !fast && err == nil {
				rendered, err = u.controller.PreviewImageReplacingAnnotation(u.textEditingID, command)
			}
		} else if u.rotation.Active {
			rendered, err = u.controller.PreviewImage()
		} else if u.dragging && u.activeTool == editor.ToolPen && u.penMode == editor.PenModeRectangle {
			rendered, err = u.controller.PreviewImageWithPending(u.penRenderCommand())
		} else if u.dragging && u.activeTool == editor.ToolHighlight {
			rendered, err = u.controller.PreviewImageWithPending(editor.RenderCommand{
				Tool:   editor.ToolHighlight,
				Points: u.highlighterPoints(),
				Style:  u.controller.HighlighterStyle,
			})
		} else if u.dragging && u.activeTool == editor.ToolMosaic {
			rendered, err = u.controller.PreviewImageWithPending(u.mosaicRenderCommand())
		} else if command, ok := u.mosaicHoverCommand(); ok {
			rendered, err = u.previewMosaicHover(command)
		} else {
			rendered, err = u.controller.PreviewImage()
		}
		if err != nil {
			u.status = "렌더링 실패: " + err.Error()
			img = u.controller.CapturedImage
		} else if !textBaseVisible {
			img = rendered
		}
	}

	if u.rotation.Active {
		u.drawRotationPreview(gtx, img, viewport)
		return layout.Dimensions{Size: size}
	}

	viewportOffset := op.Offset(viewport.View.Min).Push(gtx.Ops)
	scale := float32(viewport.Scale)
	viewportScale := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale))).Push(gtx.Ops)
	sourceClip := clip.Rect(sourceRect).Push(gtx.Ops)

	var imageOp paint.ImageOp
	if textBaseVisible {
		imageOp = u.textPreview.baseOp
	} else {
		imageOp = u.canvasImageOperation(img)
	}
	if mipOp, mipFactor, ok := u.canvasMipOperation(img, viewport.Scale); ok {
		mipScale := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(mipFactor, mipFactor))).Push(gtx.Ops)
		mipOp.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		mipScale.Pop()
	} else {
		drawOp := imageOp
		if viewport.Scale >= 1 {
			drawOp.Filter = paint.FilterNearest
		}
		drawOp.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}
	if textLayerVisible {
		// A screen layer is rasterized in canvas pixels; undoing the viewport
		// scale lands it on screen 1:1 instead of resampling it.
		unscale := 1 / scale
		layerMin := textView.Bounds.Min.Sub(viewport.View.Min)
		if textView.Source {
			unscale = 1
			layerMin = textView.Bounds.Min
		}
		layerUnscale := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(unscale, unscale))).Push(gtx.Ops)
		layerOffset := op.Offset(layerMin).Push(gtx.Ops)
		layerClip := clip.Rect{Max: textView.Bounds.Size()}.Push(gtx.Ops)
		layerOp := u.textPreview.layerOp
		layerOp.Filter = paint.FilterNearest
		layerOp.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		layerClip.Pop()
		layerOffset.Pop()
		layerUnscale.Pop()
	}
	u.drawCropFrame(gtx.Ops, sourceRect, viewport.Scale)
	u.drawGesturePreview(gtx.Ops, viewport.Scale)
	u.drawToolCursorPreview(gtx.Ops, viewport.Scale)
	sourceClip.Pop()
	viewportScale.Pop()
	viewportOffset.Pop()
	if !u.inplace.active {
		u.drawRotationHandle(gtx, viewport)
	}
	u.layoutTextEditor(gtx, viewport)
	u.layoutActiveTextTransformCursor(gtx, size)

	if u.cropDragging {
		u.cropMagnifierFrame = cropMagnifierFrame{
			Image:        imageOp,
			SourcePoint:  image.Pt(u.canvasPointer.X, u.canvasPointer.Y),
			SourceBounds: sourceRect,
			PointerView:  image.Pt(u.canvasPointerView.X, u.canvasPointerView.Y),
			Visible:      true,
		}
	}

	return layout.Dimensions{Size: size}
}

func (u *windowUI) layoutEmptyCanvas(gtx layout.Context, size image.Point) layout.Dimensions {
	if size.Y < gtx.Dp(unit.Dp(270)) {
		return u.layoutCompactEmptyCanvas(gtx, size)
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cardSize := image.Pt(
			min(size.X-gtx.Dp(unit.Dp(64)), gtx.Dp(unit.Dp(700))),
			min(size.Y-gtx.Dp(unit.Dp(48)), emptyCanvasCardHeight(gtx.Metric)),
		)
		if cardSize.X < gtx.Dp(unit.Dp(320)) {
			cardSize.X = max(0, size.X-gtx.Dp(unit.Dp(24)))
		}
		if cardSize.Y < gtx.Dp(unit.Dp(260)) {
			cardSize.Y = max(0, size.Y-gtx.Dp(unit.Dp(24)))
		}
		gtx.Constraints.Min = cardSize
		gtx.Constraints.Max = cardSize
		shadowRect := image.Rect(0, gtx.Dp(unit.Dp(8)), cardSize.X, cardSize.Y+gtx.Dp(unit.Dp(8)))
		paint.FillShape(gtx.Ops, color.NRGBA{R: 0, G: 0, B: 0, A: 80}, clip.RRect{Rect: shadowRect, SE: 28, SW: 28, NW: 28, NE: 28}.Op(gtx.Ops))
		cardRect := image.Rectangle{Max: cardSize}
		paint.FillShape(gtx.Ops, barBackground, clip.RRect{Rect: cardRect, SE: 24, SW: 24, NW: 24, NE: 24}.Op(gtx.Ops))
		drawRoundedOutline(gtx.Ops, cardRect, 24, barOutline)
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max = cardSize.Sub(image.Pt(2*gtx.Dp(unit.Dp(30)), 2*gtx.Dp(unit.Dp(20))))
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(9))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layoutCaptureGlyph(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := material.Body2(u.theme, "빠르고 정확한 화면 캡처")
					label.TextSize = unit.Sp(12)
					label.Color = color.NRGBA{R: 100, G: 180, B: 255, A: 255}
					return label.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := material.H5(u.theme, "캡처하고, 바로 다듬으세요")
					label.TextSize = unit.Sp(25)
					label.Color = color.NRGBA{R: 250, G: 250, B: 252, A: 255}
					return label.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := material.Body1(u.theme, "캡처하거나 이미지 파일을 드롭하세요. 클립보드 이미지는 Ctrl+V로 바로 열 수 있습니다.")
					label.TextSize = unit.Sp(14)
					label.Color = color.NRGBA{R: 174, G: 174, B: 184, A: 255}
					return label.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(9))}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return accentButton(u.theme, &u.emptyCaptureButton, "새 캡처").Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return neutralButton(u.theme, &u.emptyLoadImageButton, "이미지 열기").Layout(gtx)
							}),
						)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := material.Body2(u.theme, u.appConfig.Hotkey+" "+u.hotkeyActionValueLabel()+"  ·  파일 드롭  ·  Ctrl+V 붙여넣기")
					label.TextSize = unit.Sp(11)
					label.Color = color.NRGBA{R: 126, G: 126, B: 138, A: 255}
					return label.Layout(gtx)
				}),
			)
		})
	})
}

func emptyCanvasCardHeight(metric unit.Metric) int {
	pxPerDp := metric.PxPerDp
	if pxPerDp <= 0 {
		pxPerDp = 1
	}
	pxPerSp := metric.PxPerSp
	if pxPerSp <= 0 {
		pxPerSp = pxPerDp
	}
	textScale := max(1.0, float64(pxPerSp/pxPerDp))
	dpHeight := 330.0 + (textScale-1.0)*100.0
	return int(math.Ceil(dpHeight * float64(pxPerDp)))
}

func (u *windowUI) layoutCompactEmptyCanvas(gtx layout.Context, size image.Point) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cardSize := image.Pt(
			min(size.X-gtx.Dp(unit.Dp(32)), gtx.Dp(unit.Dp(620))),
			max(0, size.Y-gtx.Dp(unit.Dp(24))),
		)
		if cardSize.X <= 0 || cardSize.Y <= 0 {
			return layout.Dimensions{Size: size}
		}
		gtx.Constraints.Min = cardSize
		gtx.Constraints.Max = cardSize
		paint.FillShape(gtx.Ops, barBackground, clip.RRect{Rect: image.Rectangle{Max: cardSize}, SE: 18, SW: 18, NW: 18, NE: 18}.Op(gtx.Ops))
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(14))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layoutCaptureGlyph(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(4))}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							label := material.H6(u.theme, "캡처할 준비가 되었습니다")
							label.TextSize = unit.Sp(17)
							label.Color = color.NRGBA{R: 250, G: 250, B: 252, A: 255}
							return label.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							label := material.Body2(u.theme, u.appConfig.Hotkey+" "+u.hotkeyActionValueLabel()+", 파일 드롭 또는 Ctrl+V로 시작하세요.")
							label.TextSize = unit.Sp(12)
							label.Color = color.NRGBA{R: 160, G: 160, B: 170, A: 255}
							return label.Layout(gtx)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return accentButton(u.theme, &u.emptyCaptureButton, "새 캡처").Layout(gtx)
				}),
			)
		})
	})
}

func layoutCaptureGlyph(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Dp(unit.Dp(52)), gtx.Dp(unit.Dp(40)))
	body := image.Rect(2, 7, size.X-2, size.Y-2)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 10, G: 132, B: 255, A: 38}, clip.RRect{Rect: body, SE: 11, SW: 11, NW: 11, NE: 11}.Op(gtx.Ops))
	drawIconRect(gtx.Ops, body, color.NRGBA{R: 100, G: 180, B: 255, A: 255}, 2)
	lens := gtx.Dp(unit.Dp(14))
	lensRect := image.Rect((size.X-lens)/2, (size.Y-lens)/2+3, (size.X+lens)/2, (size.Y+lens)/2+3)
	drawIconRect(gtx.Ops, lensRect, color.NRGBA{R: 100, G: 180, B: 255, A: 255}, 2)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 100, G: 180, B: 255, A: 255}, clip.RRect{Rect: image.Rect(15, 2, size.X-15, 10), SE: 4, SW: 4, NW: 4, NE: 4}.Op(gtx.Ops))
	return layout.Dimensions{Size: size}
}

func (u *windowUI) undoEdit() {
	if u.undoLastEdit() {
		u.status = "실행 취소했습니다."
		u.showToast("실행 취소")
	} else {
		u.showToast("실행 취소할 항목이 없습니다")
	}
}

func (u *windowUI) redoEdit() {
	if u.redoLastEdit() {
		u.status = "다시 실행했습니다."
		u.showToast("다시 실행")
	} else {
		u.showToast("다시 실행할 항목이 없습니다")
	}
}

func (u *windowUI) undoLastEdit() bool {
	u.cancelRotation()
	if len(u.undoStack) == 0 {
		return false
	}
	entry := u.undoStack[len(u.undoStack)-1]
	u.undoStack = u.undoStack[:len(u.undoStack)-1]
	switch entry.Kind {
	case uiEditHistoryController:
		if !u.controller.UndoEdit() {
			return false
		}
		u.restoreCanvasView(entry.From)
	case uiEditHistoryCanvasView:
		u.restoreCanvasView(entry.From)
	default:
		return false
	}
	u.clearMosaicHoverCache()
	u.redoStack = appendBoundedUIHistory(u.redoStack, entry)
	return true
}

func (u *windowUI) redoLastEdit() bool {
	u.cancelRotation()
	if len(u.redoStack) == 0 {
		return false
	}
	entry := u.redoStack[len(u.redoStack)-1]
	u.redoStack = u.redoStack[:len(u.redoStack)-1]
	switch entry.Kind {
	case uiEditHistoryController:
		if !u.controller.RedoEdit() {
			return false
		}
		u.restoreCanvasView(entry.To)
	case uiEditHistoryCanvasView:
		u.restoreCanvasView(entry.To)
	default:
		return false
	}
	u.clearMosaicHoverCache()
	u.undoStack = appendBoundedUIHistory(u.undoStack, entry)
	return true
}

func (u *windowUI) recordControllerEdit(from, to canvasViewState) {
	u.undoStack = appendBoundedUIHistory(u.undoStack, uiEditHistoryEntry{Kind: uiEditHistoryController, From: from, To: to})
	u.redoStack = nil
}

func (u *windowUI) recordCanvasViewEdit(from, to canvasViewState) {
	if from == to {
		return
	}
	u.undoStack = appendBoundedUIHistory(u.undoStack, uiEditHistoryEntry{Kind: uiEditHistoryCanvasView, From: from, To: to})
	u.redoStack = nil
}

func (u *windowUI) clearEditHistory() {
	u.undoStack = nil
	u.redoStack = nil
}

func appendBoundedUIHistory(stack []uiEditHistoryEntry, entry uiEditHistoryEntry) []uiEditHistoryEntry {
	stack = append(stack, entry)
	if len(stack) > workflow.MaxEditHistoryEntries {
		copy(stack, stack[len(stack)-workflow.MaxEditHistoryEntries:])
		stack = stack[:workflow.MaxEditHistoryEntries]
	}
	return stack
}

func (u *windowUI) captureCanvasView() canvasViewState {
	zoom := u.canvasZoom
	if zoom <= 0 {
		zoom = 1
	}
	return canvasViewState{Zoom: zoom, Pan: u.canvasPan, SourceSize: u.canvasSourceSize}
}

func (u *windowUI) restoreCanvasView(state canvasViewState) {
	u.cancelRotation()
	if state.Zoom <= 0 {
		state.Zoom = 1
	}
	u.canvasZoom = state.Zoom
	u.canvasPan = state.Pan
	u.canvasSourceSize = state.SourceSize
	u.canvasFitBounds = image.Point{}
	u.canvasPanning = false
	u.cropDragging = false
	u.cropHoverHandle = cropHandleNone
	u.cropDragHandle = cropHandleNone
	u.cropStartRect = image.Rectangle{}
	u.cropPreviewRect = image.Rectangle{}
}

func (u *windowUI) canvasViewport(sourceRect, canvasBounds image.Rectangle) coords.Viewport {
	if u.inplace.active && !sourceRect.Empty() && !canvasBounds.Empty() {
		return u.inplaceViewport(sourceRect, canvasBounds)
	}
	base := coords.FitContain(sourceRect, canvasBounds)
	if sourceRect.Empty() || canvasBounds.Empty() || base.View.Empty() {
		return base
	}
	autoFitResized := u.canvasFitBounds != image.Point{} && u.canvasFitBounds != canvasBounds.Size()
	if u.canvasZoom <= 0 || u.canvasSourceSize != sourceRect.Size() || autoFitResized {
		u.canvasZoom = initialCanvasZoom(sourceRect, canvasBounds, base.Scale)
		u.canvasPan = image.Point{}
		u.canvasSourceSize = sourceRect.Size()
		u.canvasFitBounds = canvasBounds.Size()
	}

	scale := u.canvasZoom
	viewSize := image.Pt(
		max(1, int(math.Round(float64(sourceRect.Dx())*scale))),
		max(1, int(math.Round(float64(sourceRect.Dy())*scale))),
	)
	centeredMin := image.Pt(
		canvasBounds.Min.X+(canvasBounds.Dx()-viewSize.X)/2,
		canvasBounds.Min.Y+(canvasBounds.Dy()-viewSize.Y)/2,
	)
	u.canvasPan = clampCanvasPan(u.canvasPan, centeredMin, viewSize, canvasBounds)
	viewMin := centeredMin.Add(u.canvasPan)
	return coords.Viewport{Source: sourceRect, View: image.Rectangle{Min: viewMin, Max: viewMin.Add(viewSize)}, Scale: scale}
}

// Small captures are enlarged to fill the canvas, leaving room for the crop
// and rotation handles that sit just outside the image edge.
func initialCanvasZoom(sourceRect, canvasBounds image.Rectangle, fitScale float64) float64 {
	if fitScale <= 1 {
		return fitScale
	}
	inset := canvasBounds.Inset(canvasFitMargin)
	if inset.Empty() {
		return 1
	}
	return math.Max(1, math.Min(maxCanvasZoom, coords.FitContain(sourceRect, inset).Scale))
}

func clampCanvasPan(pan, centeredMin, viewSize image.Point, bounds image.Rectangle) image.Point {
	pan.X = clampPanAxis(pan.X, centeredMin.X, viewSize.X, bounds.Min.X, bounds.Max.X)
	pan.Y = clampPanAxis(pan.Y, centeredMin.Y, viewSize.Y, bounds.Min.Y, bounds.Max.Y)
	return pan
}

func clampPanAxis(pan, centeredMin, viewSize, minBound, maxBound int) int {
	if viewSize <= maxBound-minBound {
		return 0
	}
	minPan := maxBound - (centeredMin + viewSize)
	maxPan := minBound - centeredMin
	if pan < minPan {
		return minPan
	}
	if pan > maxPan {
		return maxPan
	}
	return pan
}

func (u *windowUI) zoomCanvas(scrollY float32, anchor editor.Point, canvasBounds image.Rectangle, viewport coords.Viewport) {
	if scrollY == 0 || viewport.Scale <= 0 || viewport.Source.Empty() || canvasBounds.Empty() {
		return
	}
	if u.canvasZoom <= 0 {
		u.canvasZoom = 1
	}
	before := u.captureCanvasView()
	oldZoom := u.canvasZoom
	factor := math.Pow(1.0015, -float64(scrollY))
	nextZoom := math.Max(minCanvasZoom, math.Min(maxCanvasZoom, u.canvasZoom*factor))
	if math.Abs(nextZoom-1) < 0.025 {
		nextZoom = 1
	}
	u.canvasZoom = nextZoom
	if u.canvasZoom == oldZoom {
		return
	}
	u.canvasFitBounds = image.Point{}

	newScale := u.canvasZoom
	viewSize := image.Pt(
		max(1, int(math.Round(float64(viewport.Source.Dx())*newScale))),
		max(1, int(math.Round(float64(viewport.Source.Dy())*newScale))),
	)
	centeredMin := image.Pt(
		canvasBounds.Min.X+(canvasBounds.Dx()-viewSize.X)/2,
		canvasBounds.Min.Y+(canvasBounds.Dy()-viewSize.Y)/2,
	)
	anchorSource := image.Pt(anchor.X, anchor.Y)
	anchorView := viewport.SourceToView(anchorSource)
	desiredMin := image.Pt(
		anchorView.X-int(math.Round(float64(anchorSource.X-viewport.Source.Min.X)*newScale)),
		anchorView.Y-int(math.Round(float64(anchorSource.Y-viewport.Source.Min.Y)*newScale)),
	)
	u.canvasPan = clampCanvasPan(desiredMin.Sub(centeredMin), centeredMin, viewSize, canvasBounds)
	u.recordCanvasViewEdit(before, u.captureCanvasView())
	u.status = fmt.Sprintf("확대: %.0f%%", u.canvasZoom*100)
}

func pixelAlignedImageScale(scale float64) bool {
	return scale >= 1 && math.Abs(scale-math.Round(scale)) < 0.000001
}

func (u *windowUI) addCanvasCursor(ops *op.Ops) {
	if u.rotation.Active || u.rotation.Hover {
		pointer.CursorGrab.Add(ops)
		return
	}
	if u.canvasPanning {
		pointer.CursorAllScroll.Add(ops)
		return
	}
	handle := u.cropHoverHandle
	if u.cropDragging {
		handle = u.cropDragHandle
	}
	switch handle {
	case cropHandleLeft | cropHandleTop, cropHandleRight | cropHandleBottom:
		pointer.CursorNorthWestSouthEastResize.Add(ops)
	case cropHandleRight | cropHandleTop, cropHandleLeft | cropHandleBottom:
		pointer.CursorNorthEastSouthWestResize.Add(ops)
	case cropHandleLeft, cropHandleRight:
		pointer.CursorEastWestResize.Add(ops)
	case cropHandleTop, cropHandleBottom:
		pointer.CursorNorthSouthResize.Add(ops)
	default:
		pointer.CursorCrosshair.Add(ops)
	}
}

type toolCursorSpec struct {
	Tool   editor.Tool
	Center editor.Point
	Color  color.NRGBA
	Width  float32
}

func (u *windowUI) currentToolCursor() (toolCursorSpec, bool) {
	if u.rotation.Active || u.rotation.Hover {
		return toolCursorSpec{}, false
	}
	if u.controller == nil || u.controller.Mode != workflow.ModeEditing || u.textEditing || !u.canvasPointerIn || u.canvasPanning || u.cropDragging || u.cropHoverHandle != cropHandleNone {
		return toolCursorSpec{}, false
	}

	style := u.controller.AnnotationStyle
	spec := toolCursorSpec{Tool: u.activeTool, Center: u.canvasPointer}
	switch u.activeTool {
	case editor.ToolPen:
		if u.penMode == editor.PenModeRectangle {
			return toolCursorSpec{}, false
		}
	case editor.ToolHighlight:
		style = u.controller.HighlighterStyle
	case editor.ToolMosaic:
		if u.mosaicMode == editor.MosaicModeRectangle {
			return toolCursorSpec{}, false
		}
		style = u.controller.MosaicStyle
		spec.Color = color.NRGBA{R: 129, G: 140, B: 248, A: 255}
	case editor.ToolText:
		style = editor.StrokeStyle{ColorRGBA: u.targetColor(colorTargetTextDefault), Width: 1}
	case editor.ToolLine, editor.ToolRectangle, editor.ToolTriangle, editor.ToolCircle, editor.ToolArrow:
	default:
		return toolCursorSpec{}, false
	}
	if spec.Color.A == 0 {
		spec.Color = color.NRGBA{R: style.ColorRGBA[0], G: style.ColorRGBA[1], B: style.ColorRGBA[2], A: style.ColorRGBA[3]}
	}
	spec.Width = float32(style.Width)
	return spec, spec.Width > 0
}

func (u *windowUI) mosaicHoverCommand() (editor.RenderCommand, bool) {
	if u.controller == nil || u.controller.Mode != workflow.ModeEditing || u.activeTool != editor.ToolMosaic || u.dragging || u.mosaicMode == editor.MosaicModeRectangle {
		return editor.RenderCommand{}, false
	}
	if _, ok := u.currentToolCursor(); !ok {
		return editor.RenderCommand{}, false
	}
	return editor.RenderCommand{
		Tool:            editor.ToolMosaic,
		Points:          []editor.Point{u.canvasPointer, u.canvasPointer},
		Style:           u.controller.MosaicStyle,
		MosaicMode:      u.mosaicMode,
		MosaicBlockSize: u.controller.MosaicBlockSize,
	}, true
}

func (u *windowUI) previewMosaicHover(command editor.RenderCommand) (*image.RGBA, error) {
	key := mosaicHoverCacheKey{
		controller:      u.controller,
		point:           command.Points[0],
		width:           command.Style.Width,
		blockSize:       command.MosaicBlockSize,
		previewRevision: u.controller.PreviewRevision(),
	}
	if u.mosaicHoverImage != nil && u.mosaicHoverKey == key {
		return u.mosaicHoverImage, nil
	}
	rendered, err := u.controller.PreviewImageWithPending(command)
	if err != nil {
		return nil, err
	}
	u.mosaicHoverKey = key
	u.mosaicHoverImage = rendered
	return rendered, nil
}

func (u *windowUI) clearMosaicHoverCache() {
	u.mosaicHoverKey = mosaicHoverCacheKey{}
	u.mosaicHoverImage = nil
}

func (u *windowUI) canvasImageOperation(img image.Image) paint.ImageOp {
	if rgba, ok := img.(*image.RGBA); ok {
		if u.canvasImage == rgba {
			return u.canvasImageOp
		}
		u.canvasImage = rgba
		u.canvasImageOp = paint.NewImageOp(rgba)
		return u.canvasImageOp
	}
	u.clearCanvasImageOp()
	return paint.NewImageOp(img)
}

func (u *windowUI) clearCanvasImageOp() {
	u.canvasImage = nil
	u.canvasImageOp = paint.ImageOp{}
	u.clearCanvasMip()
}

func (u *windowUI) syncCanvasPointer(viewport coords.Viewport, bounds image.Rectangle) {
	if !u.canvasPointerOver {
		u.canvasPointerIn = false
		return
	}
	point, inside := canvasViewToSourcePoint(u.canvasPointerView, viewport)
	u.canvasPointer = clampEditorPoint(point, bounds)
	u.canvasPointerIn = inside && u.controller.Mode == workflow.ModeEditing
}

// drawToolCursorPreview shows a disc exactly as wide as the stroke the tool will
// draw. Tools that draw a shape add a small badge instead of a miniature shape,
// whose size could be mistaken for the stroke width.
func (u *windowUI) drawToolCursorPreview(ops *op.Ops, scale float64) {
	spec, ok := u.currentToolCursor()
	if !ok {
		return
	}
	if scale <= 0 {
		scale = 1
	}
	screenUnit := float32(1 / scale)
	center := f32.Pt(float32(spec.Center.X), float32(spec.Center.Y))
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 210}
	if spec.Tool == editor.ToolText {
		// Text has no stroke, so this cursor has a fixed size and its own color.
		extent := 10 * screenUnit
		for _, line := range []struct {
			color color.NRGBA
			width float32
		}{{white, 4 * screenUnit}, {spec.Color, 2 * screenUnit}} {
			drawIconLine(ops, center.Add(f32.Pt(-extent, -extent)), center.Add(f32.Pt(extent, -extent)), line.color, line.width)
			drawIconLine(ops, center.Add(f32.Pt(0, -extent)), center.Add(f32.Pt(0, extent)), line.color, line.width)
		}
		return
	}

	radius := spec.Width / 2
	solid := spec.Color
	solid.A = 255
	fill := spec.Color
	switch {
	case spec.Tool == editor.ToolMosaic:
		fill.A = 0 // The hover preview already shows the mosaic itself.
	case spec.Tool == editor.ToolHighlight:
		// Show the real opacity while it is being tuned.
		if fill.A > 110 && !u.brushAdjust.Active {
			fill.A = 110
		}
	case u.brushAdjust.Active:
		fill.A = 150
	default:
		fill.A = 45
	}
	if radius < 4*screenUnit && spec.Tool != editor.ToolHighlight {
		paint.FillShape(ops, solid, clip.Outline{Path: circlePath(ops, center, radius)}.Op())
	} else {
		if fill.A > 0 {
			paint.FillShape(ops, fill, clip.Outline{Path: circlePath(ops, center, radius)}.Op())
		}
		// Both rings stay inside the disc so its edge is the edge of the stroke.
		paint.FillShape(ops, white, clip.Stroke{Path: circlePath(ops, center, radius-2*screenUnit), Width: screenUnit}.Op())
		paint.FillShape(ops, solid, clip.Stroke{Path: circlePath(ops, center, radius-0.75*screenUnit), Width: 1.5 * screenUnit}.Op())
	}

	switch spec.Tool {
	case editor.ToolRectangle, editor.ToolTriangle, editor.ToolCircle, editor.ToolArrow:
		offset := max(radius*math.Sqrt2/2, 5*screenUnit) + 4*screenUnit
		defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(screenUnit, screenUnit)).Offset(center.Add(f32.Pt(offset, offset)))).Push(ops).Pop()
		fillRounded(ops, image.Pt(20, 20), 6, barBackground)
		defer op.Offset(image.Pt(2, 2)).Push(ops).Pop()
		drawGlyph(ops, string(spec.Tool), 16, barText)
	}
}

// circlePath takes fractional sizes; clip.Ellipse rounds to whole pixels, which
// is visible once the canvas is zoomed in.
func circlePath(ops *op.Ops, center f32.Point, radius float32) clip.PathSpec {
	radius = max(radius, 0.1)
	var path clip.Path
	path.Begin(ops)
	// Four curves: a single full-circle Arc leaves a stray line at its seam.
	const kappa = 0.5522848
	at := func(x, y float32) f32.Point { return center.Add(f32.Pt(x*radius, y*radius)) }
	path.MoveTo(at(1, 0))
	path.CubeTo(at(1, kappa), at(kappa, 1), at(0, 1))
	path.CubeTo(at(-kappa, 1), at(-1, kappa), at(-1, 0))
	path.CubeTo(at(-1, -kappa), at(-kappa, -1), at(0, -1))
	path.CubeTo(at(kappa, -1), at(1, -kappa), at(1, 0))
	path.Close()
	return path.End()
}

func cursorEllipse(center editor.Point, radius float32) image.Rectangle {
	radius = float32(math.Max(float64(radius), 0.5))
	minX := int(math.Floor(float64(center.X) - float64(radius)))
	minY := int(math.Floor(float64(center.Y) - float64(radius)))
	maxX := int(math.Ceil(float64(center.X) + float64(radius)))
	maxY := int(math.Ceil(float64(center.Y) + float64(radius)))
	if maxX <= minX {
		maxX = minX + 1
	}
	if maxY <= minY {
		maxY = minY + 1
	}
	return image.Rect(minX, minY, maxX, maxY)
}

func isCanvasPanButton(buttons pointer.Buttons) bool {
	return buttons.Contain(pointer.ButtonTertiary)
}

func (u *windowUI) beginCanvasPan(pointer editor.Point, viewport coords.Viewport) {
	u.canvasPanning = true
	u.canvasPanStart = u.canvasPan
	u.canvasPanPointer = pointer
	u.canvasPanCenter = viewport.View.Min.Sub(u.canvasPan)
	u.canvasPanSize = viewport.View.Size()
}

func (u *windowUI) panCanvasToViewPoint(pointer editor.Point, canvasBounds image.Rectangle) bool {
	if u.canvasPanSize.X <= 0 || u.canvasPanSize.Y <= 0 || canvasBounds.Empty() {
		return false
	}
	delta := image.Pt(pointer.X-u.canvasPanPointer.X, pointer.Y-u.canvasPanPointer.Y)
	next := clampCanvasPan(u.canvasPanStart.Add(delta), u.canvasPanCenter, u.canvasPanSize, canvasBounds)
	if next == u.canvasPan {
		return false
	}
	u.canvasPan = next
	u.canvasFitBounds = image.Point{}
	return true
}

func canvasViewToSourcePoint(viewPoint editor.Point, viewport coords.Viewport) (editor.Point, bool) {
	view := image.Pt(viewPoint.X, viewPoint.Y)
	source, inside := viewport.ViewToSource(view)
	if inside {
		return editor.Point{X: source.X, Y: source.Y}, true
	}
	view.X = max(viewport.View.Min.X, min(view.X, viewport.View.Max.X))
	view.Y = max(viewport.View.Min.Y, min(view.Y, viewport.View.Max.Y))
	source, _ = viewport.ViewToSource(view)
	return editor.Point{X: source.X, Y: source.Y}, false
}

// hitCropHandle measures in screen pixels so the grab band keeps its width at
// every zoom instead of spanning whole source pixels.
func (u *windowUI) hitCropHandle(viewPoint editor.Point, bounds image.Rectangle, viewport coords.Viewport) cropHandle {
	if u.controller.Mode != workflow.ModeEditing || viewport.Scale <= 0 || bounds.Empty() {
		return cropHandleNone
	}
	edges := image.Rectangle{Min: viewport.SourceToView(bounds.Min), Max: viewport.SourceToView(bounds.Max)}
	tolerance := cropHandleScreenTolerance
	if u.inplace.active {
		tolerance = inplaceEdgeMargin - 2
	}
	x, y := viewPoint.X, viewPoint.Y
	withinVerticalSpan := y >= edges.Min.Y-tolerance && y <= edges.Max.Y+tolerance
	withinHorizontalSpan := x >= edges.Min.X-tolerance && x <= edges.Max.X+tolerance
	nearLeft := withinVerticalSpan && absInt(x-edges.Min.X) <= tolerance
	nearRight := withinVerticalSpan && absInt(x-edges.Max.X) <= tolerance
	nearTop := withinHorizontalSpan && absInt(y-edges.Min.Y) <= tolerance
	nearBottom := withinHorizontalSpan && absInt(y-edges.Max.Y) <= tolerance
	var handle cropHandle
	if nearLeft {
		handle |= cropHandleLeft
	} else if nearRight {
		handle |= cropHandleRight
	}
	if nearTop {
		handle |= cropHandleTop
	} else if nearBottom {
		handle |= cropHandleBottom
	}
	return handle
}

// canvasViewToSourceEdge returns the pixel boundary nearest to viewPoint. A crop
// edge lies between pixels, so rounding puts it where the pointer is even when
// one pixel spans many screen pixels; flooring would drop the pixel under a
// pointer resting just inside the right or bottom edge.
func canvasViewToSourceEdge(viewPoint editor.Point, viewport coords.Viewport) editor.Point {
	x := int(math.Round(float64(viewPoint.X-viewport.View.Min.X) / viewport.Scale))
	y := int(math.Round(float64(viewPoint.Y-viewport.View.Min.Y) / viewport.Scale))
	return editor.Point{
		X: viewport.Source.Min.X + max(0, min(x, viewport.Source.Dx())),
		Y: viewport.Source.Min.Y + max(0, min(y, viewport.Source.Dy())),
	}
}

func (u *windowUI) updateCropPreview(point editor.Point, bounds image.Rectangle) {
	r := u.cropStartRect
	minSize := minCropSize(bounds)
	if u.cropDragHandle&cropHandleLeft != 0 {
		r.Min.X = min(point.X, r.Max.X-minSize)
	}
	if u.cropDragHandle&cropHandleRight != 0 {
		r.Max.X = max(point.X, r.Min.X+minSize)
	}
	if u.cropDragHandle&cropHandleTop != 0 {
		r.Min.Y = min(point.Y, r.Max.Y-minSize)
	}
	if u.cropDragHandle&cropHandleBottom != 0 {
		r.Max.Y = max(point.Y, r.Min.Y+minSize)
	}
	u.cropPreviewRect = r.Canon().Intersect(bounds)
}

func minCropSize(bounds image.Rectangle) int {
	return max(1, min(8, min(bounds.Dx(), bounds.Dy())))
}

func cropMagnifierSourceRect(center image.Point, size int, bounds image.Rectangle) image.Rectangle {
	return cropMagnifierSourceRectSize(center, image.Pt(size, size), bounds)
}

func cropMagnifierSourceRectSize(center, size image.Point, bounds image.Rectangle) image.Rectangle {
	if bounds.Empty() || size.X <= 0 || size.Y <= 0 {
		return image.Rectangle{}
	}
	size.X = min(size.X, bounds.Dx())
	size.Y = min(size.Y, bounds.Dy())
	x := max(bounds.Min.X, min(center.X-size.X/2, bounds.Max.X-size.X))
	y := max(bounds.Min.Y, min(center.Y-size.Y/2, bounds.Max.Y-size.Y))
	return image.Rect(x, y, x+size.X, y+size.Y)
}

func cropMagnifierDestination(windowBounds image.Rectangle, workspaceTop int, pointer image.Point, size image.Point, gap int) (image.Rectangle, bool) {
	windowBounds = windowBounds.Canon()
	if windowBounds.Empty() || workspaceTop < 0 || size.X <= 0 || size.Y <= 0 {
		return image.Rectangle{}, false
	}
	edge := max(2, gap/4)
	height := min(size.Y, windowBounds.Max.Y-workspaceTop-edge*2)
	width := min(size.X, max(0, windowBounds.Dx()/2-edge*2))
	if width < 64 || height < 32 {
		return image.Rectangle{}, false
	}
	pointerAvoid := image.Rect(pointer.X-gap, pointer.Y-gap, pointer.X+gap+1, pointer.Y+gap+1)
	y := max(windowBounds.Min.Y+workspaceTop+edge, min(windowBounds.Min.Y+workspaceTop+edge, windowBounds.Max.Y-height-edge))
	candidates := []image.Rectangle{
		image.Rect(windowBounds.Max.X-edge-width, y, windowBounds.Max.X-edge, y+height),
		image.Rect(windowBounds.Min.X+edge, y, windowBounds.Min.X+edge+width, y+height),
	}
	for _, candidate := range candidates {
		if candidate.In(windowBounds) && !candidate.Overlaps(pointerAvoid) {
			return candidate, true
		}
	}
	return image.Rectangle{}, false
}

func cropMagnifierForDestination(point image.Point, sourceBounds, destination image.Rectangle) (cropMagnifier, bool) {
	if sourceBounds.Empty() || destination.Empty() {
		return cropMagnifier{}, false
	}
	sourceSize := image.Pt(max(1, destination.Dx()/4), max(1, destination.Dy()/4))
	source := cropMagnifierSourceRectSize(point, sourceSize, sourceBounds)
	if source.Empty() {
		return cropMagnifier{}, false
	}
	target := image.Pt(
		destination.Min.X+(point.X-source.Min.X)*destination.Dx()/max(1, source.Dx()),
		destination.Min.Y+(point.Y-source.Min.Y)*destination.Dy()/max(1, source.Dy()),
	)
	target.X = max(destination.Min.X+3, min(target.X, destination.Max.X-3))
	target.Y = max(destination.Min.Y+3, min(target.Y, destination.Max.Y-3))
	return cropMagnifier{Source: source, Destination: destination, Target: target}, true
}

func (u *windowUI) layoutCropMagnifierOverlay(gtx layout.Context, _ int, workspaceTop int) {
	frame := u.cropMagnifierFrame
	if !frame.Visible {
		return
	}
	pointer := image.Pt(frame.PointerView.X, workspaceTop+frame.PointerView.Y)
	destination, ok := cropMagnifierDestination(
		image.Rectangle{Max: gtx.Constraints.Max},
		workspaceTop,
		pointer,
		image.Pt(gtx.Dp(unit.Dp(160)), gtx.Dp(unit.Dp(160))),
		gtx.Dp(unit.Dp(16)),
	)
	if !ok {
		return
	}
	magnifier, ok := cropMagnifierForDestination(frame.SourcePoint, frame.SourceBounds, destination)
	if ok {
		drawCropMagnifier(gtx.Ops, frame.Image, magnifier)
	}
}

func drawCropMagnifier(ops *op.Ops, imageOp paint.ImageOp, magnifier cropMagnifier) {
	if magnifier.Source.Empty() || magnifier.Destination.Empty() {
		return
	}
	destination := magnifier.Destination
	shadow := destination.Add(image.Pt(0, 5)).Inset(-5)
	paint.FillShape(ops, color.NRGBA{A: 110}, clip.RRect{Rect: shadow, SE: 16, SW: 16, NW: 16, NE: 16}.Op(ops))

	destinationClip := clip.RRect{Rect: destination, SE: 11, SW: 11, NW: 11, NE: 11}.Push(ops)
	destinationOffset := op.Offset(destination.Min).Push(ops)
	scaleX := float32(destination.Dx()) / float32(magnifier.Source.Dx())
	scaleY := float32(destination.Dy()) / float32(magnifier.Source.Dy())
	imageScale := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scaleX, scaleY))).Push(ops)
	sourceOffset := op.Offset(image.Pt(-magnifier.Source.Min.X, -magnifier.Source.Min.Y)).Push(ops)
	imageOp.Filter = paint.FilterNearest
	imageOp.Add(ops)
	paint.PaintOp{}.Add(ops)
	sourceOffset.Pop()
	imageScale.Pop()
	destinationOffset.Pop()
	destinationClip.Pop()

	drawIconRect(ops, destination, color.NRGBA{R: 15, G: 23, B: 42, A: 245}, 5)
	drawIconRect(ops, destination.Inset(2), color.NRGBA{R: 125, G: 211, B: 252, A: 255}, 2)
	target := magnifier.Target
	crosshair := color.NRGBA{R: 255, G: 255, B: 255, A: 235}
	crosshairClip := clip.Rect(destination.Inset(3)).Push(ops)
	paint.FillShape(ops, crosshair, clip.Rect(image.Rect(target.X-11, target.Y-1, target.X+12, target.Y+1)).Op())
	paint.FillShape(ops, crosshair, clip.Rect(image.Rect(target.X-1, target.Y-11, target.X+1, target.Y+12)).Op())
	paint.FillShape(ops, color.NRGBA{R: 56, G: 189, B: 248, A: 255}, clip.Rect(image.Rect(target.X-2, target.Y-2, target.X+3, target.Y+3)).Op())
	crosshairClip.Pop()
}

func (u *windowUI) commitCropPreview() {
	if u.cropPreviewRect.Empty() || u.cropPreviewRect.Eq(u.cropStartRect) {
		u.status = "자르기를 취소했습니다."
		return
	}
	viewBefore := u.captureCanvasView()
	if err := u.controller.CropCapturedImage(u.cropPreviewRect); err != nil {
		u.status = "자르기 실패: " + err.Error()
		u.showToast(u.status)
		return
	}
	croppedSize := u.cropPreviewRect.Size()
	u.resetCanvasView()
	u.recordControllerEdit(viewBefore, u.captureCanvasView())
	status := fmt.Sprintf("%dx%d 크기로 잘랐습니다.", croppedSize.X, croppedSize.Y)
	if u.autoCopyPending {
		u.autoCopyPending = false
		u.status = status + " 클립보드에 복사하는 중입니다."
		u.copyImageAsync(func(err error) {
			if err != nil {
				u.status = status + " 자동 복사 실패: " + err.Error()
				u.showToast("자동 복사 실패")
				return
			}
			u.status = status + " 클립보드에 복사했습니다."
			u.showToast("첫 변경 후 복사 완료")
		})
		return
	}
	u.status = status
	u.showToast("이미지를 잘랐습니다")
}

func (u *windowUI) resetCanvasView() {
	u.cancelCanvasGestures()
	u.canvasZoom = 1
	u.canvasPan = image.Point{}
	u.canvasSourceSize = image.Point{}
	u.canvasFitBounds = image.Point{}
}

func (u *windowUI) cancelCanvasGestures() {
	u.cancelRotation()
	u.resetTextEditing()
	u.brushAdjust = brushAdjustState{}
	u.canvasPointerOver = false
	u.canvasPointerIn = false
	u.clearMosaicHoverCache()
	u.canvasPanning = false
	u.cropDragging = false
	u.cropHoverHandle = cropHandleNone
	u.cropDragHandle = cropHandleNone
	u.cropStartRect = image.Rectangle{}
	u.cropPreviewRect = image.Rectangle{}
}

func (u *windowUI) drawCropFrame(ops *op.Ops, sourceRect image.Rectangle, scale float64) {
	if u.controller.Mode != workflow.ModeEditing || sourceRect.Empty() {
		return
	}
	if scale <= 0 {
		scale = 1
	}
	rect := u.controller.VisibleCropRect()
	if rect.Empty() {
		rect = sourceRect
	}
	if u.cropDragging && !u.cropPreviewRect.Empty() {
		rect = u.cropPreviewRect
	}
	drawCropDim(ops, sourceRect, rect)
	u.drawOutputBorderPreview(ops, sourceRect, rect)

	// The frame and handles keep their on-screen size at every zoom. Sized in
	// source pixels they grow with zoom and cover a small capture entirely.
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(float32(1/scale), float32(1/scale)))).Push(ops).Pop()
	view := image.Rect(
		int(math.Round(float64(rect.Min.X)*scale)),
		int(math.Round(float64(rect.Min.Y)*scale)),
		int(math.Round(float64(rect.Max.X)*scale)),
		int(math.Round(float64(rect.Max.Y)*scale)),
	)
	drawStrokeRect(ops, rectToEditorRect(view), color.NRGBA{R: 56, G: 189, B: 248, A: 230}, 2)
	for _, center := range cropHandleCenters(view) {
		drawHandleSquare(ops, center, 8)
	}
}

func (u *windowUI) drawOutputBorderPreview(ops *op.Ops, sourceRect, cropRect image.Rectangle) {
	border := u.controller.RenderOptions.OutputBorder
	if !border.Enabled || border.Width <= 0 || border.Color.A == 0 {
		return
	}
	for _, rect := range outputBorderPreviewRects(sourceRect, cropRect, border.Width) {
		paint.FillShape(ops, border.Color, clip.Rect(rect).Op())
	}
}

func outputBorderPreviewRects(sourceRect, cropRect image.Rectangle, width int) []image.Rectangle {
	cropRect = cropRect.Canon().Intersect(sourceRect)
	if cropRect.Empty() || width <= 0 {
		return nil
	}

	topMin := cropRect.Min.Y - width
	if topMin < sourceRect.Min.Y {
		topMin = cropRect.Min.Y
	}
	topMax := topMin + min(width, cropRect.Dy())

	bottomMax := cropRect.Max.Y + width
	if bottomMax > sourceRect.Max.Y {
		bottomMax = cropRect.Max.Y
	}
	bottomMin := bottomMax - min(width, cropRect.Dy())

	leftMin := cropRect.Min.X - width
	if leftMin < sourceRect.Min.X {
		leftMin = cropRect.Min.X
	}
	leftMax := leftMin + min(width, cropRect.Dx())

	rightMax := cropRect.Max.X + width
	if rightMax > sourceRect.Max.X {
		rightMax = cropRect.Max.X
	}
	rightMin := rightMax - min(width, cropRect.Dx())

	return []image.Rectangle{
		image.Rect(cropRect.Min.X, topMin, cropRect.Max.X, topMax),
		image.Rect(cropRect.Min.X, bottomMin, cropRect.Max.X, bottomMax),
		image.Rect(leftMin, cropRect.Min.Y, leftMax, cropRect.Max.Y),
		image.Rect(rightMin, cropRect.Min.Y, rightMax, cropRect.Max.Y),
	}
}

func drawCropDim(ops *op.Ops, sourceRect, cropRect image.Rectangle) {
	cropRect = cropRect.Canon().Intersect(sourceRect)
	if cropRect.Empty() || cropRect.Eq(sourceRect) {
		return
	}
	c := color.NRGBA{R: 2, G: 6, B: 23, A: 120}
	fillRect := func(r image.Rectangle) {
		if !r.Empty() {
			paint.FillShape(ops, c, clip.Rect(r).Op())
		}
	}
	fillRect(image.Rect(sourceRect.Min.X, sourceRect.Min.Y, sourceRect.Max.X, cropRect.Min.Y))
	fillRect(image.Rect(sourceRect.Min.X, cropRect.Max.Y, sourceRect.Max.X, sourceRect.Max.Y))
	fillRect(image.Rect(sourceRect.Min.X, cropRect.Min.Y, cropRect.Min.X, cropRect.Max.Y))
	fillRect(image.Rect(cropRect.Max.X, cropRect.Min.Y, sourceRect.Max.X, cropRect.Max.Y))
}

func rectToEditorRect(r image.Rectangle) editor.Rect {
	return editor.Rect{Min: editor.Point{X: r.Min.X, Y: r.Min.Y}, Max: editor.Point{X: r.Max.X, Y: r.Max.Y}}
}

func cropHandleCenters(r image.Rectangle) []editor.Point {
	midX := (r.Min.X + r.Max.X) / 2
	midY := (r.Min.Y + r.Max.Y) / 2
	return []editor.Point{
		{X: r.Min.X, Y: r.Min.Y}, {X: midX, Y: r.Min.Y}, {X: r.Max.X, Y: r.Min.Y},
		{X: r.Max.X, Y: midY}, {X: r.Max.X, Y: r.Max.Y}, {X: midX, Y: r.Max.Y},
		{X: r.Min.X, Y: r.Max.Y}, {X: r.Min.X, Y: midY},
	}
}

func drawHandleSquare(ops *op.Ops, center editor.Point, size int) {
	half := max(1, size/2)
	r := image.Rect(center.X-half, center.Y-half, center.X+half, center.Y+half)
	paint.FillShape(ops, color.NRGBA{R: 15, G: 23, B: 42, A: 230}, clip.Rect(r).Op())
	drawStrokeRect(ops, rectToEditorRect(r), color.NRGBA{R: 125, G: 211, B: 252, A: 255}, 1)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (u *windowUI) handleCanvasPointer(gtx layout.Context, w *app.Window, bounds, canvasBounds image.Rectangle, viewport coords.Viewport) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &u.canvasTag,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -1000000, Max: 1000000},
			ScrollY: pointer.ScrollRange{Min: -1000000, Max: 1000000},
		})
		if !ok {
			break
		}

		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		viewPoint := editor.Point{X: int(math.Round(float64(pe.Position.X))), Y: int(math.Round(float64(pe.Position.Y)))}
		if !u.inplace.active && u.handleRotationPointer(gtx, pe, viewport) {
			if w != nil {
				w.Invalidate()
			}
			continue
		}
		point, insideImage := canvasViewToSourcePoint(viewPoint, viewport)
		point = clampEditorPoint(point, bounds)
		cropRect := bounds
		if u.controller.Mode == workflow.ModeEditing {
			cropRect = u.controller.VisibleCropRect()
			if cropRect.Empty() {
				cropRect = bounds
			}
		}
		if u.textEditing {
			if pe.Kind == pointer.Press && textTransformHandlesContain(
				pe.Position,
				textEditorViewRect(u.textEditingRect, viewport),
				gtx.Dp(unit.Dp(16)),
				gtx.Dp(unit.Dp(14)),
				gtx.Dp(unit.Dp(34)),
			) {
				continue
			}
			if pe.Kind == pointer.Press && !image.Pt(point.X, point.Y).In(u.textEditingRect.Normalize().ImageRect()) {
				if u.commitTextEditing() && u.activeTool == editor.ToolText {
					if annotation, ok := u.textAnnotationAt(point); ok {
						u.beginTextEditing(annotation)
					}
				}
				w.Invalidate()
			}
			continue
		}
		if u.handleBrushAdjustPointer(pe, float32(gtx.Dp(unit.Dp(brushAdjustRangeDp))), point, insideImage) {
			w.Invalidate()
			continue
		}
		if u.inplace.active && !u.handleInplacePointer(pe, viewPoint, viewport.View) {
			continue
		}
		switch pe.Kind {
		case pointer.Enter, pointer.Move, pointer.Press, pointer.Drag, pointer.Release:
			u.canvasPointerView = viewPoint
			u.canvasPointerOver = true
			u.canvasPointer = point
			u.canvasPointerIn = insideImage && u.controller.Mode == workflow.ModeEditing
		case pointer.Leave, pointer.Cancel:
			u.canvasPointerOver = false
			u.canvasPointerIn = false
			u.clearMosaicHoverCache()
		}

		switch pe.Kind {
		case pointer.Scroll:
			if pe.Modifiers.Contain(key.ModCtrl) && insideImage {
				u.zoomCanvas(pe.Scroll.Y, point, canvasBounds, viewport)
				w.Invalidate()
			}
		case pointer.Enter, pointer.Move:
			if insideImage || u.inplace.active {
				u.cropHoverHandle = u.hitCropHandle(viewPoint, cropRect, viewport)
			} else {
				u.cropHoverHandle = cropHandleNone
			}
			w.Invalidate()
		case pointer.Leave:
			u.cropHoverHandle = cropHandleNone
			w.Invalidate()
		case pointer.Press:
			if u.controller.Mode == workflow.ModeEditing && isCanvasPanButton(pe.Buttons) {
				u.beginCanvasPan(viewPoint, viewport)
				u.dragging = false
				u.cropDragging = false
				u.status = "캔버스를 이동합니다."
				w.Invalidate()
				continue
			}
			u.editBar.rotateOpen = false
			if u.controller.Mode == workflow.ModeEditing && (insideImage || u.inplace.active) {
				handle := u.hitCropHandle(viewPoint, cropRect, viewport)
				if handle != cropHandleNone {
					u.cropDragging = true
					u.cropDragHandle = handle
					u.cropStartRect = cropRect
					u.cropPreviewRect = cropRect
					u.dragging = false
					u.status = "이미지 테두리를 드래그해 자르세요."
					w.Invalidate()
					continue
				}
			}
			if u.controller.Mode == workflow.ModeEditing && insideImage && u.activeTool == editor.ToolText {
				if annotation, ok := u.textAnnotationAt(point); ok {
					u.beginTextEditing(annotation)
					w.Invalidate()
					continue
				}
			}
			if !insideImage {
				continue
			}
			u.dragging = true
			u.dragStart = point
			u.dragNow = point
			u.penPoints = []editor.Point{point}
		case pointer.Drag:
			if u.canvasPanning {
				u.panCanvasToViewPoint(viewPoint, canvasBounds)
				w.Invalidate()
				continue
			}
			if u.cropDragging {
				u.updateCropPreview(canvasViewToSourceEdge(viewPoint, viewport), bounds)
				w.Invalidate()
				continue
			}
			if !u.dragging {
				continue
			}
			u.dragNow = point
			if u.controller.Mode == workflow.ModeEditing && u.isFreehandTool() {
				u.penPoints = append(u.penPoints, point)
			}
			w.Invalidate()
		case pointer.Release:
			if u.canvasPanning {
				u.canvasPanning = false
				w.Invalidate()
				continue
			}
			if u.cropDragging {
				u.updateCropPreview(canvasViewToSourceEdge(viewPoint, viewport), bounds)
				u.commitCropPreview()
				u.cropDragging = false
				w.Invalidate()
				continue
			}
			if !u.dragging {
				continue
			}
			u.dragNow = point
			u.commitGesture()
			u.dragging = false
			w.Invalidate()
		case pointer.Cancel:
			u.dragging = false
			u.cropDragging = false
			u.canvasPanning = false
		}
	}
}

func (u *windowUI) commitGesture() {
	switch u.controller.Mode {
	case workflow.ModeSelecting:
		selection := editor.NewRect(u.dragStart, u.dragNow).ImageRect()
		if err := u.controller.CommitImageSelection(selection); err != nil {
			u.status = "선택 실패: " + err.Error()
			return
		}
		u.resetCanvasView()
		u.clearEditHistory()
		size := u.controller.OutputSize()
		u.finishCaptureReadyWithInitialCopy(fmt.Sprintf("%dx%d 캡처를 편집 중입니다.", size.X, size.Y))
		u.autoSaveCurrentImage()
		u.schedulePostCaptureMemoryCleanup()
	case workflow.ModeEditing:
		if u.activeTool == editor.ToolText {
			u.beginNewTextEditing(u.dragStart, u.dragNow, u.controller.CapturedImageBounds())
			return
		}
		var err error
		switch u.activeTool {
		case editor.ToolPen:
			command := u.penRenderCommand()
			err = u.controller.AddPenAnnotation(command.PenMode, command.Points, command.Rect)
		case editor.ToolRectangle:
			err = u.controller.AddAnnotation(editor.ToolRectangle, nil, editor.NewRect(u.dragStart, u.dragNow))
		case editor.ToolTriangle:
			err = u.controller.AddAnnotation(editor.ToolTriangle, nil, editor.NewRect(u.dragStart, u.dragNow))
		case editor.ToolCircle:
			err = u.controller.AddAnnotation(editor.ToolCircle, nil, editor.NewRect(u.dragStart, u.dragNow))
		case editor.ToolArrow:
			err = u.controller.AddAnnotation(editor.ToolArrow, nil, editor.Rect{Min: u.dragStart, Max: u.dragNow})
		case editor.ToolLine:
			err = u.controller.AddAnnotation(editor.ToolLine, nil, editor.Rect{Min: u.dragStart, Max: u.dragNow})
		case editor.ToolHighlight:
			err = u.controller.AddAnnotation(editor.ToolHighlight, u.highlighterPoints(), editor.Rect{})
		case editor.ToolMosaic:
			command := u.mosaicRenderCommand()
			err = u.controller.AddMosaicAnnotation(command.MosaicMode, command.Points, command.Rect)
		}
		if err != nil {
			u.status = "주석 추가 실패: " + err.Error()
			return
		}
		u.clearMosaicHoverCache()
		view := u.captureCanvasView()
		u.recordControllerEdit(view, view)
		if u.autoCopyPending {
			u.autoCopyPending = false
			label := u.activeToolLabel()
			u.status = label + " 주석을 추가하고 클립보드에 복사하는 중입니다."
			u.copyImageAsync(func(err error) {
				if err != nil {
					u.status = label + " 주석을 추가했습니다. 자동 복사 실패: " + err.Error()
					u.showToast("자동 복사 실패")
					return
				}
				u.status = label + " 주석을 추가하고 클립보드에 복사했습니다."
				u.showToast("첫 주석 후 복사 완료")
			})
		} else {
			u.status = fmt.Sprintf("%s 주석을 추가했습니다.", u.activeToolLabel())
		}
	}
}

func (u *windowUI) drawGesturePreview(ops *op.Ops, scale float64) {
	if !u.dragging {
		return
	}
	if u.controller.Mode == workflow.ModeEditing {
		if u.activeTool == editor.ToolPen && u.penMode == editor.PenModeRectangle {
			return
		}
		if u.activeTool == editor.ToolHighlight {
			return
		}
		if u.activeTool == editor.ToolMosaic {
			if u.mosaicMode == editor.MosaicModeRectangle {
				if scale <= 0 {
					scale = 1
				}
				drawStrokeRect(ops, editor.NewRect(u.dragStart, u.dragNow), color.NRGBA{R: 255, G: 64, B: 64, A: 255}, float32(2/scale))
			}
			return
		}
	}

	style := u.controller.AnnotationStyle
	c := color.NRGBA{R: style.ColorRGBA[0], G: style.ColorRGBA[1], B: style.ColorRGBA[2], A: style.ColorRGBA[3]}
	width := float32(style.Width)

	if u.controller.Mode == workflow.ModeSelecting {
		drawStrokeRect(ops, editor.NewRect(u.dragStart, u.dragNow), c, width)
		return
	}
	if u.activeTool == editor.ToolRectangle {
		drawStrokeRect(ops, editor.NewRect(u.dragStart, u.dragNow), c, width)
		return
	}
	if u.activeTool == editor.ToolTriangle {
		drawStrokeTriangle(ops, editor.NewRect(u.dragStart, u.dragNow), c, width)
		return
	}
	if u.activeTool == editor.ToolCircle {
		drawStrokeEllipse(ops, editor.NewRect(u.dragStart, u.dragNow).ImageRect(), c, width)
		return
	}
	if u.activeTool == editor.ToolText {
		// The outline of the text box being placed, not a stroke.
		drawStrokeRect(ops, editor.NewRect(u.dragStart, u.dragNow), barAccent, float32(1.5/max(scale, 0.01)))
		return
	}
	if u.activeTool == editor.ToolArrow {
		drawArrow(ops, u.dragStart, u.dragNow, c, width)
		return
	}
	if u.activeTool == editor.ToolLine {
		drawPolyline(ops, []editor.Point{u.dragStart, u.dragNow}, c, width)
		return
	}
	if u.activeTool == editor.ToolPen && u.penMode == editor.PenModeStraight {
		drawPolyline(ops, []editor.Point{u.dragStart, u.dragNow}, c, width)
		return
	}
	if u.activeTool == editor.ToolHighlight {
		highlight := u.controller.HighlighterStyle
		c = color.NRGBA{R: highlight.ColorRGBA[0], G: highlight.ColorRGBA[1], B: highlight.ColorRGBA[2], A: highlight.ColorRGBA[3]}
		width = float32(highlight.Width)
		if u.highlightStraight {
			drawPolyline(ops, []editor.Point{u.dragStart, u.dragNow}, c, width)
			return
		}
	}
	drawPolyline(ops, u.penPoints, c, width)
}

func clampEditorPoint(p editor.Point, bounds image.Rectangle) editor.Point {
	if p.X < bounds.Min.X {
		p.X = bounds.Min.X
	}
	if p.Y < bounds.Min.Y {
		p.Y = bounds.Min.Y
	}
	if p.X > bounds.Max.X {
		p.X = bounds.Max.X
	}
	if p.Y > bounds.Max.Y {
		p.Y = bounds.Max.Y
	}
	return p
}

func drawStrokeRect(ops *op.Ops, rect editor.Rect, c color.NRGBA, width float32) {
	r := rect.Normalize()
	points := []editor.Point{
		r.Min,
		{X: r.Max.X, Y: r.Min.Y},
		r.Max,
		{X: r.Min.X, Y: r.Max.Y},
		r.Min,
	}
	drawPolyline(ops, points, c, width)
}

func drawStrokeTriangle(ops *op.Ops, rect editor.Rect, c color.NRGBA, width float32) {
	r := rect.Normalize()
	drawPolyline(ops, []editor.Point{
		{X: r.Min.X + r.Width()/2, Y: r.Min.Y},
		{X: r.Max.X, Y: r.Max.Y},
		{X: r.Min.X, Y: r.Max.Y},
		{X: r.Min.X + r.Width()/2, Y: r.Min.Y},
	}, c, width)
}

func drawStrokeEllipse(ops *op.Ops, rect image.Rectangle, c color.NRGBA, width float32) {
	path := clip.Ellipse(rect.Canon()).Path(ops)
	paint.FillShape(ops, c, clip.Stroke{Path: path, Width: width}.Op())
}

func drawPolyline(ops *op.Ops, points []editor.Point, c color.NRGBA, width float32) {
	if len(points) < 2 {
		return
	}
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(f32.Pt(float32(points[0].X), float32(points[0].Y)))
	for _, point := range points[1:] {
		path.LineTo(f32.Pt(float32(point.X), float32(point.Y)))
	}
	paint.FillShape(ops, c, clip.Stroke{Path: path.End(), Width: width}.Op())
}

func drawArrow(ops *op.Ops, start, end editor.Point, c color.NRGBA, width float32) {
	stroke, head := editor.ArrowShape(start, end, float64(width))
	drawArrowWithHeadLength(ops, start, end, c, float32(stroke), head)
}

func drawArrowWithHeadLength(ops *op.Ops, start, end editor.Point, c color.NRGBA, width float32, headLen float64) {
	drawPolyline(ops, []editor.Point{start, end}, c, width)
	angle := math.Atan2(float64(end.Y-start.Y), float64(end.X-start.X))
	spread := math.Pi / 7
	for _, sign := range []float64{-1, 1} {
		x := float64(end.X) - headLen*math.Cos(angle+sign*spread)
		y := float64(end.Y) - headLen*math.Sin(angle+sign*spread)
		drawPolyline(ops, []editor.Point{end, {X: int(x), Y: int(y)}}, c, width)
	}
}
