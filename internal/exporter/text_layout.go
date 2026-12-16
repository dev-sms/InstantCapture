package exporter

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"unicode/utf8"

	"github.com/fogleman/gg"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"instantcapture/internal/editor"
)

// TextLayout places every grapheme of a text annotation in source pixels.
// Rendering at any scale and the editor's caret, selection and hit testing all
// derive from it, so what the user edits is exactly what gets saved.
type TextLayout struct {
	Content    image.Rectangle
	Padding    int
	Ascent     float64
	Descent    float64
	LineHeight float64
	Lines      []TextLine
	Runes      int
}

type TextLine struct {
	// Start and End are rune offsets; End excludes a terminating line break.
	Start    int
	End      int
	X        float64
	Baseline float64
	Width    float64
	Clusters []TextCluster
}

type TextCluster struct {
	Text  string
	Start int
	Runes int
	// X is the pen position relative to the line's X, after kerning.
	X       float64
	Advance float64
	Bold    bool
}

type TextRect struct {
	MinX, MinY, MaxX, MaxY float64
}

// TextTransform maps a source point p to p*Scale + Offset in the target image.
type TextTransform struct {
	Scale   float64
	OffsetX float64
	OffsetY float64
}

func (t TextTransform) x(v float64) float64 { return v*t.Scale + t.OffsetX }
func (t TextTransform) y(v float64) float64 { return v*t.Scale + t.OffsetY }

type textFaces struct {
	regular font.Face
	bold    font.Face
}

func (f textFaces) face(bold bool) font.Face {
	if bold {
		return f.bold
	}
	return f.regular
}

func (f textFaces) close() {
	f.regular.Close()
	if f.bold != f.regular {
		f.bold.Close()
	}
}

func openTextFaces(command editor.RenderCommand, size float64) (textFaces, error) {
	style := command.TextStyle
	style.FontFamily = editor.EffectiveRichTextFontFamily(command.TextStyle, command.TextRuns)
	style.FontSize = size
	regular, err := textFontFaceForWeight(style, command.Text, false)
	if err != nil {
		return textFaces{}, err
	}
	faces := textFaces{regular: regular, bold: regular}
	if editor.TextRunsUseBold(command.TextStyle.Bold, command.TextRuns) {
		bold, err := textFontFaceForWeight(style, command.Text, true)
		if err != nil {
			regular.Close()
			return textFaces{}, err
		}
		faces.bold = bold
	}
	for _, r := range command.Text {
		if isHangulRune(r) {
			if _, ok := regular.GlyphAdvance(r); !ok {
				faces.close()
				return textFaces{}, fmt.Errorf("text font does not support Korean glyph %q", r)
			}
		}
	}
	return faces, nil
}

func LayoutText(command editor.RenderCommand) (TextLayout, error) {
	faces, err := openTextFaces(command, command.TextStyle.FontSize)
	if err != nil {
		return TextLayout{}, err
	}
	defer faces.close()
	return layoutText(command, faces), nil
}

func layoutText(command editor.RenderCommand, faces textFaces) TextLayout {
	style := command.TextStyle
	r := command.Rect.Normalize()
	padding := int(math.Round(editor.EffectiveTextPadding(style)))
	content := image.Rect(r.Min.X+padding, r.Min.Y+padding, r.Max.X-padding, r.Max.Y-padding)
	regularMetrics := faces.regular.Metrics()
	boldMetrics := faces.bold.Metrics()
	ascent := float64(max(regularMetrics.Ascent.Ceil(), boldMetrics.Ascent.Ceil()))
	descent := float64(max(regularMetrics.Descent.Ceil(), boldMetrics.Descent.Ceil()))
	layout := TextLayout{
		Content:    content,
		Padding:    padding,
		Ascent:     ascent,
		Descent:    descent,
		LineHeight: math.Max(style.FontSize*editor.EffectiveTextLineHeight(style), ascent+descent),
	}
	maxWidth := fixed.I(max(1, content.Max.X-content.Min.X))

	line := TextLine{}
	var pen fixed.Int26_6
	prev := rune(-1)
	prevBold := false
	offset := 0
	finish := func(end int) {
		line.End = end
		line.Width = fixedToFloat(pen)
		layout.Lines = append(layout.Lines, line)
	}
	for _, grapheme := range textGraphemes(command.Text) {
		runes := utf8.RuneCountInString(grapheme)
		if isLineBreak(grapheme) {
			finish(offset)
			offset += runes
			line = TextLine{Start: offset}
			pen, prev = 0, -1
			continue
		}
		bold := textBoldAt(command.TextRuns, style.Bold, offset)
		face := faces.face(bold)
		if bold != prevBold {
			prev = -1
		}
		kern, advance := measureGrapheme(face, grapheme, prev)
		if len(line.Clusters) > 0 && pen+kern+advance > maxWidth {
			finish(offset)
			line = TextLine{Start: offset}
			pen = 0
			kern, advance = measureGrapheme(face, grapheme, -1)
		}
		x := pen + kern
		line.Clusters = append(line.Clusters, TextCluster{
			Text:    grapheme,
			Start:   offset,
			Runes:   runes,
			X:       fixedToFloat(x),
			Advance: fixedToFloat(advance),
			Bold:    bold,
		})
		pen = x + advance
		prev, _ = utf8.DecodeLastRuneInString(grapheme)
		prevBold = bold
		offset += runes
	}
	finish(offset)
	layout.Runes = offset

	contentWidth := float64(content.Dx())
	for i := range layout.Lines {
		l := &layout.Lines[i]
		l.Baseline = float64(content.Min.Y) + ascent + float64(i)*layout.LineHeight
		l.X = float64(content.Min.X)
		switch style.Alignment {
		case editor.TextAlignCenter:
			l.X += (contentWidth - l.Width) / 2
		case editor.TextAlignRight:
			l.X += contentWidth - l.Width
		}
	}
	return layout
}

// measureGrapheme returns the kerning against prev and the advance of the
// grapheme, matching how glyphs are placed when drawn.
func measureGrapheme(face font.Face, grapheme string, prev rune) (kern, advance fixed.Int26_6) {
	first := true
	for _, r := range grapheme {
		if prev >= 0 {
			if first {
				kern = face.Kern(prev, r)
			} else {
				advance += face.Kern(prev, r)
			}
		}
		a, _ := face.GlyphAdvance(r)
		advance += a
		prev = r
		first = false
	}
	return kern, advance
}

func isLineBreak(grapheme string) bool {
	return grapheme == "\n" || grapheme == "\r\n" || grapheme == "\r"
}

func textBoldAt(runs []editor.TextRun, base bool, runeOffset int) bool {
	for _, run := range runs {
		if runeOffset >= run.Start && runeOffset < run.End {
			return run.Bold
		}
	}
	return base
}

func fixedToFloat(v fixed.Int26_6) float64 {
	return float64(v) / 64
}

func floatToFixed(v float64) fixed.Int26_6 {
	return fixed.Int26_6(math.Round(v * 64))
}

// BoxHeight is the smallest text box height that shows every line.
func (l TextLayout) BoxHeight() int {
	lines := max(1, len(l.Lines))
	return 2*l.Padding + int(math.Ceil(l.Ascent+l.Descent+float64(lines-1)*l.LineHeight))
}

// SoftWrapped reports whether line i ends because the next grapheme did not
// fit, so its end offset is also where the next line starts.
func (l TextLayout) SoftWrapped(i int) bool {
	return i >= 0 && i+1 < len(l.Lines) && l.Lines[i+1].Start == l.Lines[i].End
}

// LineOf returns the line that shows the caret at offset. At a soft wrap the
// offset is both the end of one line and the start of the next; upstream
// selects the end of the earlier line.
func (l TextLayout) LineOf(offset int, upstream bool) int {
	for i, line := range l.Lines {
		if offset < line.Start {
			return max(0, i-1)
		}
		if offset < line.End || offset == line.End && (upstream || !l.SoftWrapped(i)) {
			return i
		}
	}
	return max(0, len(l.Lines)-1)
}

// CaretX returns the source x of the caret at offset on line i.
func (l TextLayout) CaretX(i, offset int) float64 {
	line := l.Lines[i]
	for _, c := range line.Clusters {
		if offset < c.Start+c.Runes {
			return line.X + c.X
		}
	}
	return line.X + line.Width
}

// OffsetAt returns the caret offset on line i nearest to source x, and whether
// it is the end of a soft-wrapped line, which must be drawn upstream.
func (l TextLayout) OffsetAt(i int, x float64) (int, bool) {
	line := l.Lines[i]
	for _, c := range line.Clusters {
		if x < line.X+c.X+c.Advance/2 {
			return c.Start, false
		}
	}
	return line.End, l.SoftWrapped(i)
}

// RuneAt returns the offset of the grapheme under source x on line i, or the
// line start when the line is empty.
func (l TextLayout) RuneAt(i int, x float64) int {
	line := l.Lines[i]
	if len(line.Clusters) == 0 {
		return line.Start
	}
	for _, c := range line.Clusters {
		if x < line.X+c.X+c.Advance {
			return c.Start
		}
	}
	return line.Clusters[len(line.Clusters)-1].Start
}

// LineAt returns the line whose box contains source y, clamped to the first
// and last lines.
func (l TextLayout) LineAt(y float64) int {
	if len(l.Lines) == 0 || l.LineHeight <= 0 {
		return 0
	}
	i := int(math.Floor((y - l.LineTop(0)) / l.LineHeight))
	return min(max(i, 0), len(l.Lines)-1)
}

func (l TextLayout) LineTop(i int) float64 {
	return l.Lines[i].Baseline - l.Ascent
}

// SelectionRects returns the highlight boxes covering runes in [start, end).
func (l TextLayout) SelectionRects(start, end int) []TextRect {
	if start > end {
		start, end = end, start
	}
	if start == end {
		return nil
	}
	var rects []TextRect
	for i, line := range l.Lines {
		lo := max(start, line.Start)
		hi := min(end, line.End)
		selectsBreak := i+1 < len(l.Lines) && !l.SoftWrapped(i) && start <= line.End && end > line.End
		if lo > hi || lo == hi && !selectsBreak {
			continue
		}
		x0 := l.CaretX(i, lo)
		x1 := l.CaretX(i, hi)
		if selectsBreak {
			x1 += (l.Ascent + l.Descent) / 4
		}
		top := l.LineTop(i)
		rects = append(rects, TextRect{MinX: x0, MinY: top, MaxX: x1, MaxY: top + l.LineHeight})
	}
	return rects
}

// RenderTextLayerTransformed draws a text annotation through tf into a new
// transparent layer of the given size. Glyphs are rasterized at the
// transformed size, so a scaled layer stays sharp instead of being resampled.
func RenderTextLayerTransformed(command editor.RenderCommand, tf TextTransform, size image.Point) (*image.RGBA, error) {
	if command.Tool != editor.ToolText {
		return nil, fmt.Errorf("render command is not text")
	}
	if tf.Scale <= 0 {
		return nil, fmt.Errorf("text scale must be positive")
	}
	layer := image.NewRGBA(image.Rectangle{Max: size})
	if err := drawTextCommand(gg.NewContextForRGBA(layer), layer, command, tf); err != nil {
		return nil, err
	}
	return layer, nil
}

func drawTextCommand(ctx *gg.Context, dst *image.RGBA, command editor.RenderCommand, tf TextTransform) error {
	faces, err := openTextFaces(command, command.TextStyle.FontSize*tf.Scale)
	if err != nil {
		return err
	}
	defer faces.close()
	var layout TextLayout
	if tf.Scale == 1 {
		layout = layoutText(command, faces)
	} else if layout, err = LayoutText(command); err != nil {
		return err
	}
	drawTextBox(ctx, command.Rect.Normalize(), command.TextStyle, tf)
	if layout.Content.Empty() {
		return nil
	}
	c := command.TextStyle.ColorRGBA
	src := image.NewUniform(color.NRGBA{R: c[0], G: c[1], B: c[2], A: c[3]})
	clip := image.Rect(
		int(math.Round(tf.x(float64(layout.Content.Min.X)))),
		int(math.Round(tf.y(float64(layout.Content.Min.Y)))),
		int(math.Round(tf.x(float64(layout.Content.Max.X)))),
		int(math.Round(tf.y(float64(layout.Content.Max.Y)))),
	).Intersect(dst.Bounds())
	if clip.Empty() {
		return nil
	}
	for i, line := range layout.Lines {
		// A line that only partly fits is drawn and clipped rather than
		// dropped, so a short box never hides its text entirely.
		if layout.LineTop(i) >= float64(layout.Content.Max.Y) {
			break
		}
		dotY := floatToFixed(tf.y(line.Baseline))
		for _, cluster := range line.Clusters {
			face := faces.face(cluster.Bold)
			dot := fixed.Point26_6{X: floatToFixed(tf.x(line.X + cluster.X)), Y: dotY}
			prev := rune(-1)
			for _, r := range cluster.Text {
				if prev >= 0 {
					dot.X += face.Kern(prev, r)
				}
				prev = r
				if bounds, advance, ok := face.GlyphBounds(r); ok {
					glyph := image.Rect(
						(dot.X + bounds.Min.X).Floor(),
						(dot.Y + bounds.Min.Y).Floor(),
						(dot.X + bounds.Max.X).Ceil(),
						(dot.Y + bounds.Max.Y).Ceil(),
					).Inset(-1)
					if !glyph.Overlaps(clip) {
						dot.X += advance
						continue
					}
				}
				dr, mask, maskp, advance, ok := face.Glyph(dot, r)
				if ok {
					if visible := dr.Intersect(clip); !visible.Empty() {
						draw.DrawMask(dst, visible, src, image.Point{}, mask, maskp.Add(visible.Min.Sub(dr.Min)), draw.Over)
					}
				}
				dot.X += advance
			}
		}
	}
	return nil
}

func drawTextBox(ctx *gg.Context, r editor.Rect, style editor.TextStyle, tf TextTransform) {
	if !style.BackgroundEnabled && !(style.BorderEnabled && style.BorderWidth > 0) {
		return
	}
	ctx.Push()
	defer ctx.Pop()
	ctx.Identity()
	s := tf.Scale
	x, y := tf.x(float64(r.Min.X)), tf.y(float64(r.Min.Y))
	w, h := float64(r.Width())*s, float64(r.Height())*s
	halfShort := float64(min(r.Width(), r.Height())) / 2
	if style.BackgroundEnabled {
		setContextRGBA(ctx, style.BackgroundRGBA)
		ctx.DrawRoundedRectangle(x, y, w, h, math.Min(style.CornerRadius, halfShort)*s)
		ctx.Fill()
	}
	if style.BorderEnabled && style.BorderWidth > 0 {
		setContextRGBA(ctx, style.BorderRGBA)
		inset := style.BorderWidth / 2
		ctx.SetLineWidth(style.BorderWidth * s)
		radius := math.Max(0, math.Min(style.CornerRadius-inset, halfShort)) * s
		ctx.DrawRoundedRectangle(x+inset*s, y+inset*s, math.Max(0, w-style.BorderWidth*s), math.Max(0, h-style.BorderWidth*s), radius)
		ctx.Stroke()
	}
}
