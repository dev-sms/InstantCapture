package exporter

import (
	"image"
	"math"
	"testing"

	"instantcapture/internal/editor"
)

func textCommand(rect editor.Rect, value string, style editor.TextStyle, runs []editor.TextRun) editor.RenderCommand {
	return editor.RenderCommand{Tool: editor.ToolText, Rect: rect, Text: value, TextStyle: style, TextRuns: runs}
}

func inkBounds(img *image.RGBA) image.Rectangle {
	var ink image.Rectangle
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if img.RGBAAt(x, y).A != 0 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return ink
}

func TestShortTextBoxShowsClippedLineInsteadOfNothing(t *testing.T) {
	style := editor.DefaultTextStyle()
	style.FontSize = 40
	layer, err := RenderTextLayer(textCommand(editor.NewRect(editor.Point{}, editor.Point{X: 300, Y: 48}), "가나다 abc", style, nil))
	if err != nil {
		t.Fatal(err)
	}
	if inkBounds(layer).Empty() {
		t.Fatal("a line taller than its box was dropped instead of clipped")
	}
}

func TestTextLayoutBoxHeightShowsEveryLine(t *testing.T) {
	style := editor.DefaultTextStyle()
	command := textCommand(editor.NewRect(editor.Point{X: 5, Y: 7}, editor.Point{X: 305, Y: 30}), "첫째 줄\n둘째 줄\n셋째 줄", style, nil)
	layout, err := LayoutText(command)
	if err != nil {
		t.Fatal(err)
	}
	if len(layout.Lines) != 3 {
		t.Fatalf("lines = %d, want 3", len(layout.Lines))
	}
	command.Rect = editor.NewRect(editor.Point{X: 5, Y: 7}, editor.Point{X: 305, Y: 7 + layout.BoxHeight()})
	layer, err := RenderTextLayer(command)
	if err != nil {
		t.Fatal(err)
	}
	if got := alphaRowBands(layer); got != 3 {
		t.Fatalf("ink line bands = %d in a box of BoxHeight, want 3", got)
	}
}

func TestTextLayoutMeasuresBoldRunsWithBoldFace(t *testing.T) {
	style := editor.DefaultTextStyle()
	// Malgun Gothic's bold Hangul keeps the regular advance; Latin glyphs widen.
	value := "aWWmb"
	runs := []editor.TextRun{{Start: 0, End: 1}, {Start: 1, End: 3, Bold: true}, {Start: 3, End: 5}}
	command := textCommand(editor.NewRect(editor.Point{}, editor.Point{X: 600, Y: 80}), value, style, runs)
	faces, err := openTextFaces(command, style.FontSize)
	if err != nil {
		t.Fatal(err)
	}
	defer faces.close()
	boldAdvance, _ := faces.bold.GlyphAdvance('W')
	regularAdvance, _ := faces.regular.GlyphAdvance('W')
	if boldAdvance <= regularAdvance {
		t.Fatalf("bold W advance %v is not wider than regular %v", boldAdvance, regularAdvance)
	}
	layout := layoutText(command, faces)
	clusters := layout.Lines[0].Clusters
	if !clusters[1].Bold || clusters[1].Advance != fixedToFloat(boldAdvance) {
		t.Fatalf("bold cluster = %#v, want bold advance %.2f", clusters[1], fixedToFloat(boldAdvance))
	}
	if clusters[3].X < clusters[2].X+clusters[2].Advance {
		t.Fatalf("glyph after the bold run overlaps it: %#v", clusters)
	}
	regular := layoutText(textCommand(command.Rect, value, style, nil), faces)
	if layout.Lines[0].Width <= regular.Lines[0].Width {
		t.Fatalf("mixed-bold width %.2f is not wider than regular %.2f", layout.Lines[0].Width, regular.Lines[0].Width)
	}
}

func TestTextLayoutCaretGeometryAcrossSoftAndHardBreaks(t *testing.T) {
	style := editor.DefaultTextStyle()
	style.FontSize = 28
	style.Padding = 1
	probe, err := LayoutText(textCommand(editor.NewRect(editor.Point{}, editor.Point{X: 1000, Y: 60}), "가나다", style, nil))
	if err != nil {
		t.Fatal(err)
	}
	width := int(math.Ceil(probe.Lines[0].Width)) + 2*probe.Padding
	layout, err := LayoutText(textCommand(editor.NewRect(editor.Point{}, editor.Point{X: width, Y: 60}), "가나다라마바사", style, nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(layout.Lines) != 3 || layout.Lines[1].Start != 3 || layout.Lines[2].Start != 6 {
		t.Fatalf("soft wrap lines = %#v", layout.Lines)
	}
	if !layout.SoftWrapped(0) || layout.SoftWrapped(2) {
		t.Fatal("soft wrap detection is wrong")
	}
	if layout.LineOf(3, false) != 1 || layout.LineOf(3, true) != 0 {
		t.Fatal("wrap offset should start the next line unless drawn upstream")
	}
	if got := layout.CaretX(0, 3); got != layout.Lines[0].X+layout.Lines[0].Width {
		t.Fatalf("upstream caret x = %.2f, want line end", got)
	}
	if offset, upstream := layout.OffsetAt(1, 1e6); offset != 6 || !upstream {
		t.Fatalf("click past soft-wrapped line end = %d, %v", offset, upstream)
	}
	if offset, upstream := layout.OffsetAt(1, -1e6); offset != 3 || upstream {
		t.Fatalf("click before line start = %d, %v", offset, upstream)
	}
	if got := layout.LineAt(layout.LineTop(2) + 1); got != 2 {
		t.Fatalf("line at third line top = %d", got)
	}
	if got := layout.LineAt(-1e6); got != 0 {
		t.Fatalf("line above text = %d", got)
	}
	if rects := layout.SelectionRects(5, 1); len(rects) != 2 {
		t.Fatalf("selection across a soft wrap = %#v, want 2 rects", rects)
	}

	hard, err := LayoutText(textCommand(editor.NewRect(editor.Point{}, editor.Point{X: 400, Y: 60}), "가\n\n나", style, nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(hard.Lines) != 3 || hard.SoftWrapped(0) || hard.Lines[1].Start != 2 || hard.Lines[1].End != 2 {
		t.Fatalf("hard break lines = %#v", hard.Lines)
	}
	if hard.LineOf(1, false) != 0 || hard.LineOf(2, false) != 1 || hard.LineOf(3, false) != 2 {
		t.Fatal("offsets around hard breaks map to the wrong lines")
	}
	if rects := hard.SelectionRects(0, 3); len(rects) != 2 || rects[1].MaxX <= rects[1].MinX {
		t.Fatalf("selection over an empty line = %#v, want a visible mark for the break", rects)
	}
}

func TestRenderTextLayerTransformedRasterizesAtScale(t *testing.T) {
	style := editor.DefaultTextStyle()
	style.FontSize = 20
	style.BackgroundEnabled = true
	style.BackgroundRGBA = [4]uint8{255, 255, 255, 40}
	rect := editor.NewRect(editor.Point{X: 30, Y: 20}, editor.Point{X: 230, Y: 80})
	command := textCommand(rect, "Scale 확대", style, []editor.TextRun{{Start: 0, End: 5, Bold: true}})
	style.BackgroundEnabled = false
	inkOnly := textCommand(rect, command.Text, style, command.TextRuns)
	r := rect.Normalize().ImageRect()

	one, err := RenderTextLayer(inkOnly)
	if err != nil {
		t.Fatal(err)
	}
	two, err := RenderTextLayerTransformed(inkOnly, TextTransform{Scale: 2, OffsetX: float64(-2 * r.Min.X), OffsetY: float64(-2 * r.Min.Y)}, r.Size().Mul(2))
	if err != nil {
		t.Fatal(err)
	}
	a, b := inkBounds(one), inkBounds(two)
	for _, pair := range [][2]int{{a.Min.X * 2, b.Min.X}, {a.Min.Y * 2, b.Min.Y}, {a.Max.X * 2, b.Max.X}, {a.Max.Y * 2, b.Max.Y}} {
		if d := pair[0] - pair[1]; d < -3 || d > 3 {
			t.Fatalf("2x ink bounds %v do not match 1x bounds %v doubled", b, a)
		}
	}

	withBox, err := RenderTextLayerTransformed(command, TextTransform{Scale: 2, OffsetX: float64(-2 * r.Min.X), OffsetY: float64(-2 * r.Min.Y)}, r.Size().Mul(2))
	if err != nil {
		t.Fatal(err)
	}
	if got := withBox.RGBAAt(withBox.Rect.Max.X/2, withBox.Rect.Max.Y-3); got.A == 0 {
		t.Fatal("scaled background did not cover the scaled box")
	}

	// A deep zoom renders only the requested window; glyphs outside it are
	// skipped rather than rasterized at full size.
	zoomed, err := RenderTextLayerTransformed(inkOnly, TextTransform{Scale: 40, OffsetX: float64(-40 * (r.Min.X + 10)), OffsetY: float64(-40 * (r.Min.Y + 8))}, image.Pt(320, 200))
	if err != nil {
		t.Fatal(err)
	}
	if zoomed.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Fatalf("zoomed layer bounds = %v", zoomed.Bounds())
	}
}
