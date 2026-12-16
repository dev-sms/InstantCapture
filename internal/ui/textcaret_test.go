package ui

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"instantcapture/internal/coords"
	"instantcapture/internal/editor"
	"instantcapture/internal/exporter"
)

// wrappedTextUI starts editing "가나다라마바사" in a box that fits three
// glyphs per line, giving lines [0,3), [3,6) and [6,7).
func wrappedTextUI(t *testing.T) *windowUI {
	t.Helper()
	style := editor.DefaultTextStyle()
	style.FontSize = 28
	style.Padding = 1
	probe, err := exporter.LayoutText(editor.RenderCommand{Tool: editor.ToolText, Rect: editor.NewRect(editor.Point{}, editor.Point{X: 1000, Y: 60}), Text: "가나다", TextStyle: style})
	if err != nil {
		t.Fatal(err)
	}
	width := int(math.Ceil(probe.Lines[0].Width)) + 2*probe.Padding
	u := &windowUI{}
	u.beginTextEditing(editor.Annotation{
		Tool:      editor.ToolText,
		Rect:      editor.NewRect(editor.Point{X: 20, Y: 10}, editor.Point{X: 20 + width, Y: 200}),
		Text:      "가나다라마바사",
		TextStyle: style,
	})
	textLayout, err := u.textEditingLayout()
	if err != nil {
		t.Fatal(err)
	}
	if len(textLayout.Lines) != 3 || textLayout.Lines[1].Start != 3 || textLayout.Lines[2].Start != 6 {
		t.Fatalf("fixture lines = %#v", textLayout.Lines)
	}
	return u
}

type textCaretHarness struct {
	router   *input.Router
	gtx      layout.Context
	viewport coords.Viewport
}

func newTextCaretHarness(u *windowUI, viewport coords.Viewport) *textCaretHarness {
	router := new(input.Router)
	h := &textCaretHarness{
		router: router,
		gtx: layout.Context{
			Ops:         new(op.Ops),
			Source:      router.Source(),
			Constraints: layout.Exact(image.Pt(800, 600)),
			Locale:      system.Locale{Language: "ko", Direction: system.LTR},
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Now:         time.Now(),
		},
		viewport: viewport,
	}
	h.frame(u)
	h.gtx.Execute(key.FocusCmd{Tag: &u.textEditor})
	h.router.Frame(h.gtx.Ops)
	h.gtx.Ops.Reset()
	return h
}

// frame runs the input handlers in the order the window does: caret keys
// before the Gio editor, and the caret pointer area above the editor.
func (h *textCaretHarness) frame(u *windowUI) {
	gtx := h.gtx
	u.handleTextCaretKeys(gtx)
	u.syncTextEditorEvents(gtx)
	viewRect := textEditorViewRect(u.textEditingRect, h.viewport)
	u.handleTextCaretPointer(gtx, h.viewport, viewRect)
	event.Op(gtx.Ops, &u.textEditor)
	offset := op.Offset(viewRect.Min).Push(gtx.Ops)
	area := clip.Rect{Max: viewRect.Size()}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.textCaretTag)
	area.Pop()
	offset.Pop()
}

func (h *textCaretHarness) process(u *windowUI, events ...event.Event) {
	h.router.Queue(events...)
	h.frame(u)
	h.router.Frame(h.gtx.Ops)
	h.gtx.Ops.Reset()
}

func assertSelection(t *testing.T, u *windowUI, caret, anchor int) {
	t.Helper()
	if gotCaret, gotAnchor := u.textEditor.Selection(); gotCaret != caret || gotAnchor != anchor {
		t.Fatalf("selection = caret %d anchor %d, want caret %d anchor %d", gotCaret, gotAnchor, caret, anchor)
	}
}

func TestTextCaretKeysMoveByRenderedLinesBeforeGio(t *testing.T) {
	u := wrappedTextUI(t)
	u.textEditor.SetCaret(1, 1)
	h := newTextCaretHarness(u, coords.Viewport{Source: image.Rect(0, 0, 400, 300), View: image.Rect(0, 0, 400, 300), Scale: 1})
	press := func(name key.Name, mods key.Modifiers) {
		h.process(u, key.Event{Name: name, Modifiers: mods, State: key.Press})
	}

	press(key.NameDownArrow, 0)
	assertSelection(t, u, 4, 4)
	press(key.NameDownArrow, 0)
	assertSelection(t, u, 7, 7)
	press(key.NameUpArrow, 0)
	assertSelection(t, u, 4, 4)

	press(key.NameEnd, 0)
	assertSelection(t, u, 6, 6)
	if !u.textCaret.upstreamFor(6) {
		t.Fatal("End on a soft-wrapped line must keep the caret on that line")
	}
	press(key.NameHome, 0)
	assertSelection(t, u, 3, 3)

	press(key.NameDownArrow, key.ModShift)
	assertSelection(t, u, 6, 3)
	press(key.NameEnd, key.ModShortcut)
	assertSelection(t, u, 7, 7)
	press(key.NameHome, key.ModShortcut|key.ModShift)
	assertSelection(t, u, 0, 7)
	press(key.NamePageDown, 0)
	assertSelection(t, u, 6, 6)
}

func TestTextCaretPointerUsesRenderedLayoutAtZoom(t *testing.T) {
	u := wrappedTextUI(t)
	viewport := coords.Viewport{Source: image.Rect(0, 0, 400, 300), View: image.Rect(30, 15, 830, 615), Scale: 2}
	h := newTextCaretHarness(u, viewport)
	textLayout, err := u.textEditingLayout()
	if err != nil {
		t.Fatal(err)
	}
	at := func(line int, x float64) f32.Point {
		return textSourceToView(x, textLayout.Lines[line].Baseline-4, viewport)
	}
	click := func(pos f32.Point, when time.Duration, mods key.Modifiers) []event.Event {
		return []event.Event{
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, PointerID: 1, Buttons: pointer.ButtonPrimary, Position: pos, Time: when, Modifiers: mods},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 1, Position: pos, Time: when},
		}
	}

	// Just left of the boundary before '바' falls in the right half of '마'.
	h.process(u, click(at(1, textLayout.CaretX(1, 5)-1), time.Second, 0)...)
	assertSelection(t, u, 5, 5)

	start := at(1, textLayout.CaretX(1, 4)+1)
	h.process(u,
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, PointerID: 1, Buttons: pointer.ButtonPrimary, Position: start, Time: 3 * time.Second},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, PointerID: 1, Buttons: pointer.ButtonPrimary, Position: at(0, textLayout.Lines[0].X-20), Time: 3*time.Second + time.Millisecond},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 1, Position: at(0, textLayout.Lines[0].X-20), Time: 3*time.Second + 2*time.Millisecond},
	)
	assertSelection(t, u, 0, 4)

	lastLine := textLayout.Lines[2]
	h.process(u, click(at(2, lastLine.X+lastLine.Width+2), 5*time.Second, key.ModShift)...)
	assertSelection(t, u, 7, 4)

	word := at(0, textLayout.CaretX(0, 1)+2)
	h.process(u, append(click(word, 7*time.Second, 0), click(word, 7*time.Second+100*time.Millisecond, 0)...)...)
	assertSelection(t, u, 7, 0)
}

func TestTextEditingBoxGrowsToShowEveryLine(t *testing.T) {
	bounds := image.Rect(0, 0, 400, 300)
	u := &windowUI{}
	u.beginTextEditing(editor.Annotation{Tool: editor.ToolText, Rect: editor.NewRect(editor.Point{X: 10, Y: 10}, editor.Point{X: 210, Y: 74}), TextStyle: editor.DefaultTextStyle()})
	u.textEditor.SetText("하나\n둘\n셋")
	u.fitTextEditingRect(bounds)
	textLayout, err := u.textEditingLayout()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := u.textEditingRect.Normalize().Height(), textLayout.BoxHeight(); got != want || want <= 64 {
		t.Fatalf("fitted height = %d, want %d (taller than the 64px start)", got, want)
	}

	u.textEditingRect = editor.NewRect(editor.Point{X: 10, Y: 250}, editor.Point{X: 210, Y: 290})
	u.fitTextEditingRect(bounds)
	if r := u.textEditingRect.Normalize(); r.Max.Y != bounds.Max.Y || r.Height() != textLayout.BoxHeight() {
		t.Fatalf("box at the image bottom = %#v, want it moved up to fit", r)
	}

	tall := editor.NewRect(editor.Point{X: 10, Y: 10}, editor.Point{X: 210, Y: 290})
	u.textEditingRect = tall
	u.fitTextEditingRect(bounds)
	if u.textEditingRect != tall {
		t.Fatal("fitting shrank a box the user made taller than its text")
	}
}

func TestTextLayerViewFallsBackToSourceRasterForHugeGlyphs(t *testing.T) {
	rect := editor.NewRect(editor.Point{X: 10, Y: 20}, editor.Point{X: 110, Y: 80})
	viewport := coords.Viewport{Source: image.Rect(0, 0, 200, 100), View: image.Rect(0, 0, 8000, 4000), Scale: 40}
	if view := textLayerViewFor(rect, 32, viewport, image.Rect(0, 0, 800, 600)); !view.Source || view.Bounds != rect.ImageRect() {
		t.Fatalf("huge glyph view = %#v, want the source-resolution layer", view)
	}
	view := textLayerViewFor(rect, 32, coords.Viewport{Source: viewport.Source, View: image.Rect(0, 0, 400, 200), Scale: 2}, image.Rect(0, 0, 800, 600))
	if view.Source || view.Bounds != image.Rect(20, 40, 220, 160) {
		t.Fatalf("2x view = %#v, want the box in canvas pixels", view)
	}
}

func TestTextWordAndParagraphRanges(t *testing.T) {
	value := "hello, 세계  ok\n둘째 줄"
	for _, tc := range []struct {
		offset     int
		start, end int
	}{
		{offset: 1, start: 0, end: 5},
		{offset: 5, start: 5, end: 6},
		{offset: 7, start: 7, end: 9},
		{offset: 10, start: 9, end: 11},
		{offset: 13, start: 13, end: 13},
		{offset: 99, start: 18, end: 18},
	} {
		if start, end := textWordRange(value, tc.offset); start != tc.start || end != tc.end {
			t.Fatalf("word at %d = %d..%d, want %d..%d", tc.offset, start, end, tc.start, tc.end)
		}
	}
	if start, end := textParagraphRange(value, 16); start != 14 || end != 18 {
		t.Fatalf("paragraph = %d..%d, want 14..18", start, end)
	}
}
