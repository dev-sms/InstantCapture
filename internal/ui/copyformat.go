package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"instantcapture/internal/config"
	"instantcapture/internal/exporter"
	"instantcapture/internal/workflow"
)

type copyPreset struct {
	label   string
	format  string
	quality int
	scale   int
}

var copyPresets = [...]copyPreset{
	{label: "PNG 원본 (무손실)", format: config.CopyFormatPNG, scale: 100},
	{label: "PNG · 50% 크기", format: config.CopyFormatPNG, scale: 50},
	{label: "JPEG 고화질 (품질 92)", format: config.CopyFormatJPEG, quality: 92, scale: 100},
	{label: "JPEG 보통 (품질 80)", format: config.CopyFormatJPEG, quality: 80, scale: 100},
	{label: "JPEG 보통 · 50% 크기", format: config.CopyFormatJPEG, quality: 80, scale: 50},
}

const copyScaleStep = 5

type copyFormatState struct {
	button          widget.Clickable
	presetItems     [len(copyPresets)]widget.Clickable
	detailsItem     widget.Clickable
	menuOpen        bool
	menuDismissTag  inputTag
	menuBlockTag    inputTag
	detailsOpen     bool
	detailsBlockTag inputTag
	closeButton     widget.Clickable
	pngButton       widget.Clickable
	jpegButton      widget.Clickable
	qualitySlider   widget.Float
	scaleSlider     widget.Float
	dirty           bool
}

func clipboardOptions(cfg config.Config) exporter.ClipboardOptions {
	format := exporter.ClipboardPNG
	if cfg.CopyFormat == config.CopyFormatJPEG {
		format = exporter.ClipboardJPEG
	}
	return exporter.ClipboardOptions{Format: format, JPEGQuality: cfg.CopyJPEGQuality, ScalePercent: cfg.CopyScalePercent}
}

func copyScaled(cfg config.Config) bool {
	return cfg.CopyScalePercent > 0 && cfg.CopyScalePercent < 100
}

func copyFormatSummary(cfg config.Config) string {
	if cfg.CopyFormat == config.CopyFormatJPEG {
		summary := fmt.Sprintf("JPEG 품질 %d", cfg.CopyJPEGQuality)
		if copyScaled(cfg) {
			summary += fmt.Sprintf(" · %d%%", cfg.CopyScalePercent)
		}
		return summary
	}
	if copyScaled(cfg) {
		return fmt.Sprintf("PNG · %d%%", cfg.CopyScalePercent)
	}
	return "PNG 원본"
}

func copyFormatButtonLabel(cfg config.Config) string {
	label := "PNG"
	if cfg.CopyFormat == config.CopyFormatJPEG {
		label = fmt.Sprintf("JPEG %d", cfg.CopyJPEGQuality)
	}
	if copyScaled(cfg) {
		label += fmt.Sprintf(" %d%%", cfg.CopyScalePercent)
	}
	return label + "  ▾"
}

// PNG presets ignore the stored JPEG quality so switching back to JPEG keeps it.
func copyPresetMatches(preset copyPreset, cfg config.Config) bool {
	if preset.format != cfg.CopyFormat || preset.scale != cfg.CopyScalePercent {
		return false
	}
	return preset.format == config.CopyFormatPNG || preset.quality == cfg.CopyJPEGQuality
}

func applyCopyPreset(cfg *config.Config, preset copyPreset) {
	cfg.CopyFormat = preset.format
	cfg.CopyScalePercent = preset.scale
	if preset.format == config.CopyFormatJPEG {
		cfg.CopyJPEGQuality = preset.quality
	}
}

func copyQualityToSlider(quality int) float32 {
	return float32(quality-config.MinCopyJPEGQuality) / float32(config.MaxCopyJPEGQuality-config.MinCopyJPEGQuality)
}

func copySliderToQuality(value float32) int {
	span := config.MaxCopyJPEGQuality - config.MinCopyJPEGQuality
	return config.MinCopyJPEGQuality + int(math.Round(float64(value)*float64(span)))
}

func copyScaleToSlider(percent int) float32 {
	return float32(percent-config.MinCopyScalePercent) / float32(config.MaxCopyScalePercent-config.MinCopyScalePercent)
}

func copySliderToScale(value float32) int {
	steps := (config.MaxCopyScalePercent - config.MinCopyScalePercent) / copyScaleStep
	return config.MinCopyScalePercent + copyScaleStep*int(math.Round(float64(value)*float64(steps)))
}

func (u *windowUI) handleCopyFormatButtons(gtx layout.Context) {
	s := &u.copyFormat
	for s.button.Clicked(gtx) {
		s.menuOpen = !s.menuOpen
		if s.menuOpen {
			u.showModeDropdown = false
		}
	}
	for i := range copyPresets {
		for s.presetItems[i].Clicked(gtx) {
			applyCopyPreset(&u.appConfig, copyPresets[i])
			u.closeCopyFormatMenu()
			u.saveConfigStatus("복사 형식: " + copyFormatSummary(u.appConfig))
		}
	}
	for s.detailsItem.Clicked(gtx) {
		u.closeCopyFormatMenu()
		u.openCopyFormatDetails()
	}
	for s.closeButton.Clicked(gtx) {
		u.closeCopyFormatDetails()
	}
	for s.pngButton.Clicked(gtx) {
		u.appConfig.CopyFormat = config.CopyFormatPNG
		u.saveConfigStatus("복사 형식: " + copyFormatSummary(u.appConfig))
	}
	for s.jpegButton.Clicked(gtx) {
		u.appConfig.CopyFormat = config.CopyFormatJPEG
		u.saveConfigStatus("복사 형식: " + copyFormatSummary(u.appConfig))
	}
}

func (u *windowUI) handleCopyFormatKeys(gtx layout.Context) {
	event.Op(gtx.Ops, &u.keyTag)
	gtx.Execute(key.FocusCmd{Tag: &u.keyTag})
	for {
		e, ok := gtx.Event(key.Filter{Focus: &u.keyTag, Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := e.(key.Event); ok && ke.State == key.Press {
			if u.copyFormat.detailsOpen {
				u.closeCopyFormatDetails()
			} else {
				u.closeCopyFormatMenu()
			}
		}
	}
}

func (u *windowUI) closeCopyFormatMenu() {
	u.copyFormat.menuOpen = false
	u.textEditorNeedsFocus = u.textEditing
}

func (u *windowUI) openCopyFormatDetails() {
	s := &u.copyFormat
	s.qualitySlider.Value = copyQualityToSlider(u.appConfig.CopyJPEGQuality)
	s.scaleSlider.Value = copyScaleToSlider(u.appConfig.CopyScalePercent)
	s.detailsOpen = true
	u.showModeDropdown = false
}

func (u *windowUI) closeCopyFormatDetails() {
	s := &u.copyFormat
	s.detailsOpen = false
	if s.dirty {
		s.dirty = false
		u.saveConfigStatus("복사 형식: " + copyFormatSummary(u.appConfig))
	}
	u.textEditorNeedsFocus = u.textEditing
}

func (u *windowUI) layoutCopyFormatButton(gtx layout.Context) layout.Dimensions {
	s := &u.copyFormat
	style := toggleButton(u.theme, &s.button, copyFormatButtonLabel(u.appConfig), s.menuOpen)
	dims := style.Layout(gtx)
	if !s.menuOpen {
		return dims
	}
	recording := op.Record(gtx.Ops)
	menuGTX := gtx
	menuGTX.Constraints = layout.Constraints{
		Min: image.Pt(gtx.Dp(unit.Dp(260)), 0),
		Max: image.Pt(gtx.Dp(unit.Dp(260)), gtx.Dp(unit.Dp(640))),
	}
	menuRecording := op.Record(gtx.Ops)
	menuDims := u.layoutCopyFormatMenu(menuGTX)
	menuCall := menuRecording.Stop()
	offset := op.Offset(image.Pt(dims.Size.X-menuDims.Size.X, dims.Size.Y+gtx.Dp(unit.Dp(8)))).Push(gtx.Ops)
	u.paintCopyFormatMenuBackground(gtx, menuDims.Size)
	menuCall.Add(gtx.Ops)
	offset.Pop()
	op.Defer(gtx.Ops, recording.Stop())
	return dims
}

func (u *windowUI) paintCopyFormatMenuBackground(gtx layout.Context, size image.Point) {
	background := color.NRGBA{R: 30, G: 30, B: 36, A: 252}
	notchX := float32(size.X - gtx.Dp(unit.Dp(28)))
	var notch clip.Path
	notch.Begin(gtx.Ops)
	notch.MoveTo(f32.Pt(notchX-7, 0))
	notch.LineTo(f32.Pt(notchX, -7))
	notch.LineTo(f32.Pt(notchX+7, 0))
	notch.Close()
	paint.FillShape(gtx.Ops, background, clip.Outline{Path: notch.End()}.Op())
	paint.FillShape(gtx.Ops, background, clip.RRect{Rect: image.Rectangle{Max: size}, SE: 12, SW: 12, NW: 12, NE: 12}.Op(gtx.Ops))
	drawIconRect(gtx.Ops, image.Rectangle{Max: size}.Inset(1), color.NRGBA{R: 255, G: 255, B: 255, A: 32}, 1)

	block := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.copyFormat.menuBlockTag)
	block.Pop()
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &u.copyFormat.menuBlockTag, Kinds: pointer.Press | pointer.Release}); !ok {
			break
		}
	}
}

func (u *windowUI) layoutCopyFormatMenu(gtx layout.Context) layout.Dimensions {
	s := &u.copyFormat
	item := func(clickable *widget.Clickable, label string, active bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			style := toggleButton(u.theme, clickable, label, active)
			style.TextSize = unit.Sp(12)
			style.Inset = layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(12)}
			return style.Layout(gtx)
		})
	}
	caption := func(text string, c color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				label := material.Body2(u.theme, text)
				label.TextSize = unit.Sp(11)
				label.Color = c
				return label.Layout(gtx)
			})
		})
	}
	return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{caption("붙여넣기용 복사 형식", color.NRGBA{R: 148, G: 163, B: 184, A: 255})}
		custom := true
		for i := range copyPresets {
			active := copyPresetMatches(copyPresets[i], u.appConfig)
			custom = custom && !active
			children = append(children, item(&s.presetItems[i], copyPresets[i].label, active))
		}
		if custom {
			children = append(children, caption("현재 사용자 지정: "+copyFormatSummary(u.appConfig), color.NRGBA{R: 125, G: 211, B: 252, A: 255}))
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				height := gtx.Dp(unit.Dp(1))
				paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 24}, clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, height)}.Op())
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
			}),
			item(&s.detailsItem, "세부 설정…", false),
		)
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(4))}.Layout(gtx, children...)
	})
}

// The dismiss layer sits above the window but below the deferred menu, so a
// press anywhere outside the menu (including the toggle button) only closes it.
func (u *windowUI) layoutCopyFormatDismissLayer(gtx layout.Context) {
	if !u.copyFormat.menuOpen {
		return
	}
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.copyFormat.menuDismissTag)
	area.Pop()
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &u.copyFormat.menuDismissTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok && pe.Kind == pointer.Press {
			u.closeCopyFormatMenu()
		}
	}
}

func (u *windowUI) layoutCopyFormatDetailsModal(gtx layout.Context) {
	s := &u.copyFormat
	if !s.detailsOpen {
		return
	}
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0, G: 0, B: 0, A: 180}, clip.Rect{Max: size}.Op())
	block := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.detailsBlockTag)
	block.Pop()
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &s.detailsBlockTag, Kinds: pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Scroll}); !ok {
			break
		}
	}

	margin := gtx.Dp(unit.Dp(24))
	width := max(0, min(size.X-2*margin, gtx.Dp(unit.Dp(580))))
	cardGTX := gtx
	cardGTX.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(0, size.Y-2*margin))}
	recording := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(18)).Layout(cardGTX, u.layoutCopyFormatDetails)
	call := recording.Stop()

	defer op.Offset(image.Pt((size.X-dims.Size.X)/2, (size.Y-dims.Size.Y)/2)).Push(gtx.Ops).Pop()
	card := image.Rectangle{Max: dims.Size}
	paint.FillShape(gtx.Ops, color.NRGBA{R: 30, G: 30, B: 36, A: 255}, clip.RRect{Rect: card, SE: 20, SW: 20, NW: 20, NE: 20}.Op(gtx.Ops))
	drawIconRect(gtx.Ops, card.Inset(1), color.NRGBA{R: 255, G: 255, B: 255, A: 30}, 1)
	call.Add(gtx.Ops)

	if s.dirty && !s.qualitySlider.Dragging() && !s.scaleSlider.Dragging() {
		s.dirty = false
		u.persistConfig()
	}
}

func (u *windowUI) layoutCopyFormatDetails(gtx layout.Context) layout.Dimensions {
	s := &u.copyFormat
	jpegSelected := u.appConfig.CopyFormat == config.CopyFormatJPEG
	muted := color.NRGBA{R: 148, G: 163, B: 184, A: 255}
	text := func(value string, c color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := material.Body2(u.theme, value)
			label.TextSize = unit.Sp(12)
			label.Color = c
			return label.Layout(gtx)
		})
	}
	row := func(children ...layout.FlexChild) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx, children...)
		})
	}
	slider := func(float *widget.Float, enabled bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(unit.Dp(220))
			gtx.Constraints.Max.X = gtx.Dp(unit.Dp(220))
			return enabledWidget(gtx, enabled, material.Slider(u.theme, float).Layout)
		})
	}

	dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(12))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					label := material.H6(u.theme, "복사 형식 세부 설정")
					label.Color = color.NRGBA{R: 226, G: 232, B: 240, A: 255}
					return label.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return neutralButton(u.theme, &s.closeButton, "닫기").Layout(gtx)
				}),
			)
		}),
		text("클립보드로 복사할 때만 적용됩니다. 파일 저장 형식에는 영향을 주지 않습니다.", muted),
		row(
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutSettingsControlLabel(gtx, "형식") }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return toggleButton(u.theme, &s.pngButton, "PNG · 무손실", !jpegSelected).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return toggleButton(u.theme, &s.jpegButton, "JPEG · 작은 용량", jpegSelected).Layout(gtx)
			}),
		),
		row(
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutSettingsControlLabel(gtx, "JPEG 품질") }),
			slider(&s.qualitySlider, jpegSelected),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%d", u.appConfig.CopyJPEGQuality))
			}),
		),
		row(
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutSettingsControlLabel(gtx, "해상도") }),
			slider(&s.scaleSlider, true),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%d%%", u.appConfig.CopyScalePercent))
			}),
		),
		row(
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutSettingsControlLabel(gtx, "결과 크기") }),
			text(u.copyResultSizeLabel(), color.NRGBA{R: 226, G: 232, B: 240, A: 255}),
		),
		text("PowerPoint·Word 등은 JPEG로 복사하면 이미지를 JPEG 그대로 넣어 문서 용량이 줄어듭니다. 글자가 많은 캡처는 PNG가 더 선명합니다.", muted),
	)

	if quality := copySliderToQuality(s.qualitySlider.Value); quality != u.appConfig.CopyJPEGQuality {
		u.appConfig.CopyJPEGQuality = quality
		s.dirty = true
	}
	if scale := copySliderToScale(s.scaleSlider.Value); scale != u.appConfig.CopyScalePercent {
		u.appConfig.CopyScalePercent = scale
		s.dirty = true
	}
	return dims
}

func (u *windowUI) copyResultSizeLabel() string {
	if u.controller == nil || u.controller.Mode != workflow.ModeEditing {
		return fmt.Sprintf("원본의 %d%%", u.appConfig.CopyScalePercent)
	}
	src := u.controller.OutputSize()
	if border := u.controller.RenderOptions.OutputBorder; border.Enabled && border.Width > 0 && border.Color.A > 0 {
		src = src.Add(image.Pt(2*border.Width, 2*border.Width))
	}
	dst := exporter.ScaledSize(src, u.appConfig.CopyScalePercent)
	if dst == src {
		return fmt.Sprintf("%d × %d px (원본 그대로)", src.X, src.Y)
	}
	return fmt.Sprintf("%d × %d px → %d × %d px", src.X, src.Y, dst.X, dst.Y)
}
