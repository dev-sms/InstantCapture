package ui

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Color targets: everything whose color the picker can change.
const (
	colorTargetStroke         = "stroke"
	colorTargetBorder         = "border"
	colorTargetText           = "text"
	colorTargetTextBackground = "text-background"
	colorTargetTextBorder     = "text-border"
	colorTargetTextDefault    = "text-default"
	colorTargetHighlight      = "highlight"
)

const (
	maxRecentColors  = 12
	colorPlaneWidth  = 64
	colorPlaneHeight = 40
)

var quickColors = [maxRecentColors][4]uint8{
	{255, 64, 64, 255}, {249, 115, 22, 255}, {250, 204, 21, 255}, {34, 197, 94, 255},
	{20, 184, 166, 255}, {34, 211, 238, 255}, {59, 130, 246, 255}, {139, 92, 246, 255},
	{236, 72, 153, 255}, {0, 0, 0, 255}, {148, 163, 184, 255}, {255, 255, 255, 255},
}

// colorPicker is the one place colors are chosen. Changes apply while it is
// open, and are saved when it closes.
type colorPicker struct {
	h, s, v    float64
	original   [4]uint8
	changed    bool
	needsFocus bool

	hex           widget.Editor
	closeButton   widget.Clickable
	revertButton  widget.Clickable
	quickButtons  [maxRecentColors]widget.Clickable
	recentButtons [maxRecentColors]widget.Clickable
	planeTag      inputTag
	hueTag        inputTag
	panelTag      inputTag

	planeHue float64
	planeOp  paint.ImageOp
	hueOp    paint.ImageOp
}

func (u *windowUI) openColorPicker(target string) {
	u.colorPickerTarget = target
	u.colorPickerOpen = true
	current := u.targetColor(target)
	u.picker = colorPicker{original: current, needsFocus: true, planeHue: -1}
	u.picker.hex.SingleLine = true
	u.picker.hex.Submit = true
	u.picker.hex.MaxLen = 16
	u.picker.show(current)
	u.picker.hex.SetText(rgbName(current))
}

func (u *windowUI) closeColorPicker() {
	if !u.colorPickerOpen {
		return
	}
	u.colorPickerOpen = false
	u.textEditorNeedsFocus = u.textEditing
	if !u.picker.changed {
		return
	}
	name := rgbName(u.targetColor(u.colorPickerTarget))
	u.appConfig.RecentColors = rememberColor(u.appConfig.RecentColors, name)
	u.status = colorTargetTitle(u.colorPickerTarget) + " 변경: " + name
	u.persistConfig()
}

func rememberColor(recent []string, name string) []string {
	kept := slices.DeleteFunc(slices.Clone(recent), func(other string) bool { return other == name })
	kept = slices.Insert(kept, 0, name)
	return kept[:min(len(kept), maxRecentColors)]
}

func colorTargetTitle(target string) string {
	switch target {
	case colorTargetBorder:
		return "결과 외곽선 색"
	case colorTargetText:
		return "텍스트 색"
	case colorTargetTextBackground:
		return "텍스트 배경색"
	case colorTargetTextBorder:
		return "텍스트 외곽선 색"
	case colorTargetTextDefault:
		return "기본 글자 색"
	case colorTargetHighlight:
		return "형광펜 색"
	default:
		return "선 색"
	}
}

func (u *windowUI) targetColor(target string) [4]uint8 {
	var rgba [4]uint8
	switch target {
	case colorTargetBorder:
		rgba = strokeColor(u.appConfig.OutputBorderColor)
	case colorTargetText:
		rgba = u.textEditingStyle.ColorRGBA
	case colorTargetTextBackground:
		rgba = u.textEditingStyle.BackgroundRGBA
	case colorTargetTextBorder:
		rgba = u.textEditingStyle.BorderRGBA
	case colorTargetTextDefault:
		rgba = u.defaultTextStyle().ColorRGBA
	case colorTargetHighlight:
		rgba = highlighterColor(u.appConfig.HighlighterColor)
	default:
		rgba = strokeColor(u.appConfig.StrokeColor)
	}
	rgba[3] = 255
	return rgba
}

// setTargetColor applies rgba at once. One visit to the picker is one text undo
// step no matter how many colors a drag passes through.
func (u *windowUI) setTargetColor(rgba [4]uint8) {
	rgba[3] = 255
	if rgba == u.targetColor(u.colorPickerTarget) {
		return
	}
	first := !u.picker.changed
	u.picker.changed = true
	style := &u.textEditingStyle
	switch u.colorPickerTarget {
	case colorTargetText, colorTargetTextBackground, colorTargetTextBorder:
		if first {
			u.pushTextEditUndo(u.captureTextEditSnapshot())
		}
	}
	switch u.colorPickerTarget {
	case colorTargetBorder:
		u.appConfig.OutputBorderColor = rgbName(rgba)
		u.applyStrokeStyle()
	case colorTargetText:
		style.ColorRGBA = rgba
	case colorTargetTextBackground:
		if alpha := style.BackgroundRGBA[3]; alpha != 0 {
			rgba[3] = alpha
		}
		style.BackgroundRGBA = rgba
		style.BackgroundEnabled = true
	case colorTargetTextBorder:
		style.BorderRGBA = rgba
		style.BorderEnabled = true
	case colorTargetTextDefault:
		u.appConfig.TextColor = rgbName(rgba)
	case colorTargetHighlight:
		u.appConfig.HighlighterColor = rgbName(rgba)
		u.applyStrokeStyle()
	default:
		u.appConfig.StrokeColor = rgbName(rgba)
		u.applyStrokeStyle()
	}
}

// show moves the markers to rgba. Grays have no hue, so the previous one stays.
func (p *colorPicker) show(rgba [4]uint8) {
	h, s, v := rgbToHSV(rgba)
	if s > 0 && v > 0 {
		p.h = h
	}
	p.s, p.v = s, v
}

func (u *windowUI) pickColor(rgba [4]uint8, updateHex bool) {
	u.picker.show(rgba)
	if updateHex {
		u.picker.hex.SetText(rgbName(rgba))
	}
	u.setTargetColor(rgba)
}

func (u *windowUI) pickHSV() {
	rgba := hsvColor(u.picker.h, u.picker.s, u.picker.v)
	u.picker.hex.SetText(rgbName(rgba))
	u.setTargetColor(rgba)
}

func rgbToHSV(rgba [4]uint8) (h, s, v float64) {
	r, g, b := float64(rgba[0])/255, float64(rgba[1])/255, float64(rgba[2])/255
	v = math.Max(r, math.Max(g, b))
	delta := v - math.Min(r, math.Min(g, b))
	if v == 0 || delta == 0 {
		return 0, 0, v
	}
	switch v {
	case r:
		h = math.Mod((g-b)/delta, 6)
	case g:
		h = (b-r)/delta + 2
	default:
		h = (r-g)/delta + 4
	}
	if h *= 60; h < 0 {
		h += 360
	}
	return h, delta / v, v
}

// parseColorText accepts #RRGGBB, RRGGBB, and R,G,B.
func parseColorText(text string) ([4]uint8, bool) {
	text = strings.TrimSpace(text)
	if hex := strings.TrimPrefix(text, "#"); len(hex) == 6 {
		if value, err := strconv.ParseUint(hex, 16, 32); err == nil {
			return [4]uint8{uint8(value >> 16), uint8(value >> 8), uint8(value), 255}, true
		}
	}
	parts := strings.Split(text, ",")
	if len(parts) != 3 {
		return [4]uint8{}, false
	}
	rgba := [4]uint8{3: 255}
	for i, part := range parts {
		value, err := strconv.ParseUint(strings.TrimSpace(part), 10, 8)
		if err != nil {
			return [4]uint8{}, false
		}
		rgba[i] = uint8(value)
	}
	return rgba, true
}

func (u *windowUI) handleColorPickerKeys(gtx layout.Context) {
	event.Op(gtx.Ops, &u.keyTag)
	if u.picker.needsFocus {
		gtx.Execute(key.FocusCmd{Tag: &u.keyTag})
		u.picker.needsFocus = false
	}
	for {
		// No focus tag: Esc must also work while typing a color code.
		e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := e.(key.Event); ok && ke.State == key.Press {
			u.closeColorPicker()
			u.hideForEscape()
		}
	}
}

func (u *windowUI) handleColorPickerButtons(gtx layout.Context) {
	p := &u.picker
	for {
		e, ok := p.hex.Update(gtx)
		if !ok {
			break
		}
		switch e.(type) {
		case widget.ChangeEvent:
			if rgba, ok := parseColorText(p.hex.Text()); ok {
				u.pickColor(rgba, false)
			}
		case widget.SubmitEvent:
			u.closeColorPicker()
			return
		}
	}
	for p.revertButton.Clicked(gtx) {
		u.pickColor(p.original, true)
	}
	for i, rgba := range quickColors {
		for p.quickButtons[i].Clicked(gtx) {
			u.pickColor(rgba, true)
			u.closeColorPicker()
		}
	}
	for i, name := range u.recentColors() {
		for p.recentButtons[i].Clicked(gtx) {
			u.pickColor(strokeColor(name), true)
			u.closeColorPicker()
			return
		}
	}
	for p.closeButton.Clicked(gtx) {
		u.closeColorPicker()
	}
}

func (u *windowUI) recentColors() []string {
	recent := u.appConfig.RecentColors
	return recent[:min(len(recent), maxRecentColors)]
}

func (u *windowUI) layoutColorPickerModal(gtx layout.Context) {
	if !u.colorPickerOpen {
		return
	}
	p := &u.picker
	window := gtx.Constraints.Max
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &u.colorPickerBlockTag, Kinds: pointer.Press | pointer.Scroll})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok && pe.Kind == pointer.Press {
			u.closeColorPicker()
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	outside := clip.Rect{Max: window}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.colorPickerBlockTag)
	pointer.CursorDefault.Add(gtx.Ops)
	outside.Pop()

	width := min(gtx.Dp(unit.Dp(300)), window.X)
	panelGTX := gtx
	panelGTX.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, window.Y)}
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(14)).Layout(panelGTX, func(gtx layout.Context) layout.Dimensions {
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Rigid(u.barLabel(colorTargetTitle(u.colorPickerTarget), 14, barText)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return barIconButton(gtx, &p.closeButton, "닫기", "close", false)
					}),
				)
			}),
			layout.Rigid(u.layoutColorPlane),
			layout.Rigid(u.layoutHueBar),
			layout.Rigid(u.layoutColorCode),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutColorRow(gtx, len(quickColors), func(i int) (*widget.Clickable, [4]uint8) {
					return &p.quickButtons[i], quickColors[i]
				})
			}),
		}
		if recent := u.recentColors(); len(recent) > 0 {
			rows = append(rows,
				layout.Rigid(u.barLabel("최근 사용", 11, barMuted)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutColorRow(gtx, len(recent), func(i int) (*widget.Clickable, [4]uint8) {
						return &p.recentButtons[i], strokeColor(recent[i])
					})
				}),
			)
		}
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(10))}.Layout(gtx, rows...)
	})
	content := macro.Stop()

	defer op.Offset(u.colorPickerOrigin(gtx, dims.Size)).Push(gtx.Ops).Pop()
	drawPanel(gtx, dims.Size, 14)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.panelTag)
	area.Pop()
	content.Add(gtx.Ops)
}

// colorPickerOrigin keeps the panel next to the toolbar so the image stays
// visible, and centers it over the settings.
func (u *windowUI) colorPickerOrigin(gtx layout.Context, size image.Point) image.Point {
	window := gtx.Constraints.Max
	at := window.Sub(size).Div(2)
	bar := u.editBar.bounds
	if u.inplace.active {
		bar = u.inplace.bar
	}
	if !bar.Empty() && !u.showSettings {
		gap := gtx.Dp(unit.Dp(8))
		at = image.Pt(bar.Min.X+(bar.Dx()-size.X)/2, bar.Max.Y+gap)
		if at.Y+size.Y > window.Y {
			at.Y = bar.Min.Y - gap - size.Y
		}
	}
	return image.Pt(max(0, min(at.X, window.X-size.X)), max(0, min(at.Y, window.Y-size.Y)))
}

// dragFraction returns where in size a press or drag on tag is, from 0 to 1.
func dragFraction(gtx layout.Context, tag event.Tag, size image.Point) (f32.Point, bool) {
	var at f32.Point
	moved := false
	for {
		e, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag})
		if !ok {
			return at, moved
		}
		if pe, ok := e.(pointer.Event); ok && pe.Buttons.Contain(pointer.ButtonPrimary) {
			at = f32.Pt(
				float32(math.Max(0, math.Min(1, float64(pe.Position.X)/float64(size.X)))),
				float32(math.Max(0, math.Min(1, float64(pe.Position.Y)/float64(size.Y)))),
			)
			moved = true
		}
	}
}

func (u *windowUI) layoutColorPlane(gtx layout.Context) layout.Dimensions {
	p := &u.picker
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(160)))
	if at, ok := dragFraction(gtx, &p.planeTag, size); ok {
		p.s, p.v = float64(at.X), 1-float64(at.Y)
		u.pickHSV()
	}
	if p.planeHue != p.h {
		// Gradients blend in linear light, which would not match the picked
		// value, so the plane is sampled from hsvColor instead.
		img := image.NewRGBA(image.Rect(0, 0, colorPlaneWidth, colorPlaneHeight))
		for y := range colorPlaneHeight {
			for x := range colorPlaneWidth {
				c := hsvColor(p.h, float64(x)/(colorPlaneWidth-1), 1-float64(y)/(colorPlaneHeight-1))
				img.SetRGBA(x, y, color.RGBA{R: c[0], G: c[1], B: c[2], A: 255})
			}
		}
		p.planeOp, p.planeHue = paint.NewImageOp(img), p.h
	}
	drawStretched(gtx, p.planeOp, size, gtx.Dp(unit.Dp(9)), &p.planeTag)
	drawColorMarker(gtx, f32.Pt(float32(p.s)*float32(size.X), float32(1-p.v)*float32(size.Y)), hsvColor(p.h, p.s, p.v))
	return layout.Dimensions{Size: size}
}

func (u *windowUI) layoutHueBar(gtx layout.Context) layout.Dimensions {
	p := &u.picker
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(16)))
	if at, ok := dragFraction(gtx, &p.hueTag, size); ok {
		p.h = math.Min(359.9, float64(at.X)*360)
		u.pickHSV()
	}
	if p.hueOp == (paint.ImageOp{}) {
		img := image.NewRGBA(image.Rect(0, 0, 181, 1))
		for x := range 181 {
			c := hsvColor(float64(x)*2, 1, 1)
			img.SetRGBA(x, 0, color.RGBA{R: c[0], G: c[1], B: c[2], A: 255})
		}
		p.hueOp = paint.NewImageOp(img)
	}
	drawStretched(gtx, p.hueOp, size, size.Y/2, &p.hueTag)
	drawColorMarker(gtx, f32.Pt(float32(p.h/360)*float32(size.X), float32(size.Y)/2), hsvColor(p.h, 1, 1))
	return layout.Dimensions{Size: size}
}

func drawStretched(gtx layout.Context, img paint.ImageOp, size image.Point, radius int, tag event.Tag) {
	defer clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
	pointer.CursorCrosshair.Add(gtx.Ops)
	source := img.Size()
	scale := f32.Pt(float32(size.X)/float32(source.X), float32(size.Y)/float32(source.Y))
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, scale)).Push(gtx.Ops).Pop()
	img.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func drawColorMarker(gtx layout.Context, at f32.Point, rgba [4]uint8) {
	ring := func(radius unit.Dp, c color.NRGBA) {
		square := centeredSquare(at.Round(), 2*gtx.Dp(radius))
		paint.FillShape(gtx.Ops, c, clip.Ellipse(square).Op(gtx.Ops))
	}
	ring(9, color.NRGBA{A: 90})
	ring(8, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	ring(6, color.NRGBA{R: rgba[0], G: rgba[1], B: rgba[2], A: 255})
}

// layoutColorCode shows the previous color, which restores it when clicked, the
// new color, and an editable color code.
func (u *windowUI) layoutColorCode(gtx layout.Context) layout.Dimensions {
	p := &u.picker
	height := max(gtx.Dp(unit.Dp(34)), gtx.Sp(unit.Sp(24)))
	half := func(rgba [4]uint8) layout.Dimensions {
		size := image.Pt(gtx.Dp(unit.Dp(34)), height)
		paint.FillShape(gtx.Ops, color.NRGBA{R: rgba[0], G: rgba[1], B: rgba[2], A: 255}, clip.Rect{Max: size}.Op())
		return layout.Dimensions{Size: size}
	}
	return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(10))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(2*gtx.Dp(unit.Dp(34)), height)
			radius := gtx.Dp(unit.Dp(9))
			shape := clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops)
			layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return p.revertButton.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						semantic.LabelOp("이전 색으로 되돌리기").Add(gtx.Ops)
						return half(p.original)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return half(u.targetColor(u.colorPickerTarget)) }),
			)
			shape.Pop()
			drawRoundedOutline(gtx.Ops, image.Rectangle{Max: size}, radius, barOutline)
			return layout.Dimensions{Size: size}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, height)
			fillRounded(gtx.Ops, size, gtx.Dp(unit.Dp(9)), color.NRGBA{R: 16, G: 17, B: 22, A: 255})
			outline := barOutline
			if _, ok := parseColorText(p.hex.Text()); !ok {
				outline = color.NRGBA{R: 239, G: 68, B: 68, A: 255}
			} else if gtx.Focused(&p.hex) {
				outline = barAccent
			}
			drawRoundedOutline(gtx.Ops, image.Rectangle{Max: size}, gtx.Dp(unit.Dp(9)), outline)
			gtx.Constraints = layout.Exact(size)
			return layout.Inset{Left: unit.Dp(11), Right: unit.Dp(11)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					// The editor fills the height it is given, which defeats centering.
					gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Sp(unit.Sp(19)))
					style := material.Editor(u.theme, &p.hex, "#RRGGBB")
					style.TextSize = unit.Sp(13)
					style.Color = barText
					style.HintColor = barMuted
					return style.Layout(gtx)
				})
			})
		}),
	)
}

func (u *windowUI) layoutColorRow(gtx layout.Context, count int, item func(int) (*widget.Clickable, [4]uint8)) layout.Dimensions {
	gap := gtx.Dp(unit.Dp(4))
	side := (gtx.Constraints.Max.X - (maxRecentColors-1)*gap) / maxRecentColors
	current := u.targetColor(u.colorPickerTarget)
	for i := range count {
		button, rgba := item(i)
		offset := op.Offset(image.Pt(i*(side+gap), 0)).Push(gtx.Ops)
		swatchGTX := gtx
		swatchGTX.Constraints = layout.Exact(image.Pt(side, side))
		button.Layout(swatchGTX, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp("색상 " + rgbName(rgba)).Add(gtx.Ops)
			semantic.SelectedOp(rgba == current).Add(gtx.Ops)
			size := image.Pt(side, side)
			radius := side / 3
			fillRounded(gtx.Ops, size, radius, color.NRGBA{R: rgba[0], G: rgba[1], B: rgba[2], A: 255})
			outline := barOutline
			if rgba == current || button.Hovered() {
				outline = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			drawRoundedOutline(gtx.Ops, image.Rectangle{Max: size}, radius, outline)
			return layout.Dimensions{Size: size}
		})
		offset.Pop()
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, side)}
}

// layoutColorChip is the button that opens the picker, everywhere it appears.
func (u *windowUI) layoutColorChip(gtx layout.Context, button *widget.Clickable, label string, rgba [4]uint8) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(10), Right: unit.Dp(11)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(7))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					side := gtx.Dp(unit.Dp(16))
					circle := image.Rect(0, 0, side, side)
					paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 160}, clip.Ellipse(circle).Op(gtx.Ops))
					paint.FillShape(gtx.Ops, color.NRGBA{R: rgba[0], G: rgba[1], B: rgba[2], A: 255}, clip.Ellipse(circle.Inset(max(1, gtx.Dp(unit.Dp(1))))).Op(gtx.Ops))
					return layout.Dimensions{Size: image.Pt(side, side)}
				}),
				layout.Rigid(u.barLabel(label, 12, barText)),
			)
		})
		call := macro.Stop()
		background := barHover
		if button.Hovered() {
			background = barActive
		}
		fillRounded(gtx.Ops, dims.Size, gtx.Dp(unit.Dp(10)), background)
		call.Add(gtx.Ops)
		return dims
	})
}
