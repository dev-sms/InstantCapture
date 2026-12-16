package ui

import (
	"image"
	"image/color"
	"math"
	"slices"
	"time"
	"unicode"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"instantcapture/internal/coords"
	"instantcapture/internal/editor"
	"instantcapture/internal/exporter"
)

const (
	// Above this on-screen font size the editing layer falls back to the
	// source-resolution raster: rasterizing glyphs that large on every
	// keystroke costs more than the extra sharpness shows.
	maxScreenTextGlyphPx = 1024
	textMultiClickTime   = 500 * time.Millisecond
)

// The Gio editor holds the text and handles typing and IME, but its own
// layout differs from the saved rendering. Caret, selection, clicks and
// vertical movement therefore use exporter.TextLayout instead.
type textCaretState struct {
	// upstream draws a caret at a soft wrap at the end of the earlier line.
	upstream   bool
	upstreamAt int
	// goalX keeps the column across consecutive Up/Down moves.
	goalX     float64
	goalAt    int
	goalValid bool

	dragging  bool
	anchor    int
	clicks    int
	lastClick time.Duration
	clickAt   f32.Point
}

func (s *textCaretState) place(offset int, upstream bool) {
	s.upstream = upstream
	s.upstreamAt = offset
	s.goalValid = false
}

func (s textCaretState) upstreamFor(offset int) bool {
	return s.upstream && s.upstreamAt == offset
}

func (s *textCaretState) countClick(at time.Duration, pos f32.Point, slop float32) int {
	d := pos.Sub(s.clickAt)
	if s.clicks > 0 && at-s.lastClick <= textMultiClickTime && d.X*d.X+d.Y*d.Y <= slop*slop {
		s.clicks++
	} else {
		s.clicks = 1
	}
	s.lastClick, s.clickAt = at, pos
	return s.clicks
}

type textLayoutCache struct {
	key    editor.RenderCommand
	layout exporter.TextLayout
	err    error
	valid  bool
}

type textLayerView struct {
	// Bounds are the canvas pixels the layer covers, or the source rectangle
	// when Source is set.
	Bounds    image.Rectangle
	Transform exporter.TextTransform
	// Source marks a source-resolution layer drawn through the viewport scale.
	Source bool
}

func textLayerViewFor(rect editor.Rect, fontSize float64, viewport coords.Viewport, canvas image.Rectangle) textLayerView {
	r := rect.Normalize().ImageRect()
	s := viewport.Scale
	if fontSize*s > maxScreenTextGlyphPx {
		return textLayerView{
			Bounds:    r,
			Transform: exporter.TextTransform{Scale: 1, OffsetX: float64(-r.Min.X), OffsetY: float64(-r.Min.Y)},
			Source:    true,
		}
	}
	ox := float64(viewport.View.Min.X) - float64(viewport.Source.Min.X)*s
	oy := float64(viewport.View.Min.Y) - float64(viewport.Source.Min.Y)*s
	box := image.Rect(
		int(math.Floor(float64(r.Min.X)*s+ox)),
		int(math.Floor(float64(r.Min.Y)*s+oy)),
		int(math.Ceil(float64(r.Max.X)*s+ox)),
		int(math.Ceil(float64(r.Max.Y)*s+oy)),
	)
	bounds := box.Intersect(canvas).Intersect(viewport.View)
	return textLayerView{
		Bounds:    bounds,
		Transform: exporter.TextTransform{Scale: s, OffsetX: ox - float64(bounds.Min.X), OffsetY: oy - float64(bounds.Min.Y)},
	}
}

func (u *windowUI) textEditingCommand() editor.RenderCommand {
	return editor.RenderCommand{
		Tool:      editor.ToolText,
		Rect:      u.textEditingRect,
		Text:      u.textEditor.Text(),
		TextStyle: u.textEditingStyle,
		TextRuns:  u.textEditingRuns,
	}
}

func (u *windowUI) textEditingLayout() (exporter.TextLayout, error) {
	command := u.textEditingCommand()
	if !u.textLayout.valid || !sameTextPreviewCommand(u.textLayout.key, command) {
		textLayout, err := exporter.LayoutText(command)
		command.TextRuns = slices.Clone(command.TextRuns)
		u.textLayout = textLayoutCache{key: command, layout: textLayout, err: err, valid: true}
	}
	return u.textLayout.layout, u.textLayout.err
}

// fitTextEditingRect grows the box until every line shows, so typing past
// the bottom never hides text.
func (u *windowUI) fitTextEditingRect(bounds image.Rectangle) {
	textLayout, err := u.textEditingLayout()
	if err != nil {
		return
	}
	u.textEditingRect = growTextRect(u.textEditingRect, textLayout.BoxHeight(), bounds)
}

func fitTextRect(command editor.RenderCommand, bounds image.Rectangle) editor.Rect {
	textLayout, err := exporter.LayoutText(command)
	if err != nil {
		return command.Rect
	}
	return growTextRect(command.Rect, textLayout.BoxHeight(), bounds)
}

// growTextRect makes rect at least height tall. At the image bottom it moves
// up instead, so the newest line stays visible.
func growTextRect(rect editor.Rect, height int, bounds image.Rectangle) editor.Rect {
	r := rect.Normalize().ImageRect()
	if r.Dy() >= height {
		return rect
	}
	r.Max.Y = r.Min.Y + height
	if over := r.Max.Y - bounds.Max.Y; over > 0 {
		r = r.Sub(image.Pt(0, min(over, max(0, r.Min.Y-bounds.Min.Y))))
		r.Max.Y = min(r.Max.Y, bounds.Max.Y)
	}
	return rectToEditorRect(r)
}

func textSourceToView(x, y float64, viewport coords.Viewport) f32.Point {
	return f32.Pt(
		float32(float64(viewport.View.Min.X)+(x-float64(viewport.Source.Min.X))*viewport.Scale),
		float32(float64(viewport.View.Min.Y)+(y-float64(viewport.Source.Min.Y))*viewport.Scale),
	)
}

func textViewToSource(p f32.Point, viewport coords.Viewport) (float64, float64) {
	scale := viewport.Scale
	if scale <= 0 {
		scale = 1
	}
	return float64(viewport.Source.Min.X) + (float64(p.X)-float64(viewport.View.Min.X))/scale,
		float64(viewport.Source.Min.Y) + (float64(p.Y)-float64(viewport.View.Min.Y))/scale
}

// handleTextCaretKeys takes the layout-dependent movement keys before the Gio
// editor sees them; Gio would move by its own line breaks.
func (u *windowUI) handleTextCaretKeys(gtx layout.Context) {
	mods := key.ModShift | key.ModShortcut
	filters := []event.Filter{
		key.Filter{Focus: &u.textEditor, Name: key.NameUpArrow, Optional: mods},
		key.Filter{Focus: &u.textEditor, Name: key.NameDownArrow, Optional: mods},
		key.Filter{Focus: &u.textEditor, Name: key.NameHome, Optional: mods},
		key.Filter{Focus: &u.textEditor, Name: key.NameEnd, Optional: mods},
		key.Filter{Focus: &u.textEditor, Name: key.NamePageUp, Optional: key.ModShift},
		key.Filter{Focus: &u.textEditor, Name: key.NamePageDown, Optional: key.ModShift},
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
		textLayout, err := u.textEditingLayout()
		if err != nil || len(textLayout.Lines) == 0 {
			continue
		}
		u.moveTextCaret(textLayout, ke.Name, ke.Modifiers)
	}
}

func (u *windowUI) moveTextCaret(textLayout exporter.TextLayout, name key.Name, mods key.Modifiers) {
	caret, anchor := u.textEditor.Selection()
	line := textLayout.LineOf(caret, u.textCaret.upstreamFor(caret))
	last := len(textLayout.Lines) - 1
	target, upstream := caret, false
	vertical := false
	var goal float64
	switch name {
	case key.NameHome:
		target = textLayout.Lines[line].Start
		if mods.Contain(key.ModShortcut) {
			target = 0
		}
	case key.NameEnd:
		target, upstream = textLayout.Lines[line].End, textLayout.SoftWrapped(line)
		if mods.Contain(key.ModShortcut) {
			target, upstream = textLayout.Runes, false
		}
	case key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown:
		vertical = true
		goal = textLayout.CaretX(line, caret)
		if u.textCaret.goalValid && u.textCaret.goalAt == caret {
			goal = u.textCaret.goalX
		}
		next := line
		switch name {
		case key.NameUpArrow:
			next--
		case key.NameDownArrow:
			next++
		case key.NamePageUp:
			next = min(0, line-1)
		case key.NamePageDown:
			next = max(last, line+1)
		}
		switch {
		case next < 0:
			target = 0
		case next > last:
			target = textLayout.Runes
		default:
			target, upstream = textLayout.OffsetAt(next, goal)
		}
	default:
		return
	}
	if !mods.Contain(key.ModShift) {
		anchor = target
	}
	u.textEditor.SetCaret(target, anchor)
	u.textCaret.place(target, upstream)
	if vertical {
		u.textCaret.goalX, u.textCaret.goalAt, u.textCaret.goalValid = goal, target, true
	}
}

// handleTextCaretPointer places the caret and selection from clicks and drags
// inside the text box, using the same layout the text is drawn with.
func (u *windowUI) handleTextCaretPointer(gtx layout.Context, viewport coords.Viewport, viewRect image.Rectangle) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.textCaretTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if pe.Kind == pointer.Release || pe.Kind == pointer.Cancel {
			u.textCaret.dragging = false
			continue
		}
		if pe.Kind == pointer.Press && !pe.Buttons.Contain(pointer.ButtonPrimary) {
			continue
		}
		if pe.Kind == pointer.Drag && !u.textCaret.dragging {
			continue
		}
		textLayout, err := u.textEditingLayout()
		if err != nil || len(textLayout.Lines) == 0 {
			continue
		}
		x, y := textViewToSource(pe.Position.Add(layout.FPt(viewRect.Min)), viewport)
		line := textLayout.LineAt(y)
		offset, upstream := textLayout.OffsetAt(line, x)
		if pe.Kind == pointer.Drag {
			u.textEditor.SetCaret(offset, u.textCaret.anchor)
			u.textCaret.place(offset, upstream)
			continue
		}
		gtx.Execute(key.FocusCmd{Tag: &u.textEditor})
		gtx.Execute(pointer.GrabCmd{Tag: &u.textCaretTag, ID: pe.PointerID})
		u.textCaret.dragging = false
		value := u.textEditor.Text()
		switch u.textCaret.countClick(pe.Time, pe.Position, float32(gtx.Dp(unit.Dp(4)))) {
		case 1:
			_, anchor := u.textEditor.Selection()
			if !pe.Modifiers.Contain(key.ModShift) {
				anchor = offset
			}
			u.textEditor.SetCaret(offset, anchor)
			u.textCaret.anchor = anchor
			u.textCaret.dragging = true
		case 2:
			start, end := textWordRange(value, textLayout.RuneAt(line, x))
			u.textEditor.SetCaret(end, start)
			offset, upstream = end, false
		default:
			start, end := textParagraphRange(value, offset)
			u.textEditor.SetCaret(end, start)
			offset, upstream = end, false
		}
		u.textCaret.place(offset, upstream)
	}
}

func (u *windowUI) drawTextSelectionAndCaret(gtx layout.Context, textLayout exporter.TextLayout, viewport coords.Viewport, viewRect image.Rectangle) {
	if len(textLayout.Lines) == 0 {
		return
	}
	defer clip.Rect{Max: viewRect.Size()}.Push(gtx.Ops).Pop()
	origin := layout.FPt(viewRect.Min)
	local := func(x, y float64) f32.Point { return textSourceToView(x, y, viewport).Sub(origin) }
	start, end := u.textEditor.Selection()
	if start != end {
		for _, r := range textLayout.SelectionRects(start, end) {
			a, b := local(r.MinX, r.MinY), local(r.MaxX, r.MaxY)
			box := image.Rect(int(math.Floor(float64(a.X))), int(math.Floor(float64(a.Y))), int(math.Ceil(float64(b.X))), int(math.Ceil(float64(b.Y))))
			paint.FillShape(gtx.Ops, color.NRGBA{R: 10, G: 132, B: 255, A: 105}, clip.Rect(box).Op())
		}
		return
	}
	line := textLayout.LineOf(start, u.textCaret.upstreamFor(start))
	x := textLayout.CaretX(line, start)
	top := local(x, textLayout.Lines[line].Baseline-textLayout.Ascent)
	bottom := local(x, textLayout.Lines[line].Baseline+textLayout.Descent)
	width := max(1, gtx.Dp(unit.Dp(1.5)))
	left := min(int(math.Round(float64(top.X)))-width/2, viewRect.Dx()-width)
	caret := image.Rect(left, int(math.Floor(float64(top.Y))), left+width, int(math.Ceil(float64(bottom.Y))))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 14, G: 165, B: 233, A: 255}, clip.Rect(caret).Op())
}

const (
	textRuneBreak = iota
	textRuneSpace
	textRuneWord
	textRuneOther
)

func textRuneClass(r rune) int {
	switch {
	case r == '\n' || r == '\r':
		return textRuneBreak
	case unicode.IsSpace(r):
		return textRuneSpace
	case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_':
		return textRuneWord
	default:
		return textRuneOther
	}
}

// textWordRange returns the run of same-class runes around offset, for
// double-click selection.
func textWordRange(value string, offset int) (int, int) {
	runes := []rune(value)
	if offset < 0 || offset >= len(runes) {
		offset = min(max(offset, 0), len(runes))
		return offset, offset
	}
	class := textRuneClass(runes[offset])
	if class == textRuneBreak {
		return offset, offset
	}
	start, end := offset, offset+1
	for start > 0 && textRuneClass(runes[start-1]) == class {
		start--
	}
	for end < len(runes) && textRuneClass(runes[end]) == class {
		end++
	}
	return start, end
}

// textParagraphRange returns the line-break-delimited paragraph around
// offset, for triple-click selection.
func textParagraphRange(value string, offset int) (int, int) {
	runes := []rune(value)
	offset = min(max(offset, 0), len(runes))
	start, end := offset, offset
	for start > 0 && textRuneClass(runes[start-1]) != textRuneBreak {
		start--
	}
	for end < len(runes) && textRuneClass(runes[end]) != textRuneBreak {
		end++
	}
	return start, end
}
