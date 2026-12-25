package ui

import (
	"image"
	"testing"

	"gioui.org/io/pointer"

	"instantcapture/internal/config"
	"instantcapture/internal/editor"
	"instantcapture/internal/workflow"
)

func TestBrushSlidersKeepEveryWidth(t *testing.T) {
	for _, tt := range []struct {
		name      string
		low, high int
		to        func(int) float32
		from      func(float32) int
	}{
		{"stroke", 1, config.MaxStrokeWidth, widthToSlider, sliderToWidth},
		{"highlighter", 4, config.MaxHighlighterWidth, highlighterWidthToSlider, highlighterSliderToWidth},
		{"mosaic", config.MinMosaicWidth, config.MaxMosaicWidth, mosaicWidthToSlider, mosaicSliderToWidth},
	} {
		for width := tt.low; width <= tt.high; width++ {
			if got := tt.from(tt.to(width)); got != width {
				t.Fatalf("%s width %d came back as %d", tt.name, width, got)
			}
		}
		if tt.from(0) != tt.low || tt.from(1) != tt.high {
			t.Fatalf("%s range = %d..%d", tt.name, tt.from(0), tt.from(1))
		}
	}
}

func TestClickOutsideCaptureFinishesLikeEnter(t *testing.T) {
	view := image.Rect(100, 100, 300, 200)
	press := pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary}
	release := pointer.Event{Kind: pointer.Release}
	for _, tt := range []struct {
		name     string
		from, to editor.Point
		want     inplaceAction
	}{
		{"outside", editor.Point{X: 20, Y: 20}, editor.Point{X: 22, Y: 21}, inplaceDone},
		{"dragged away", editor.Point{X: 20, Y: 20}, editor.Point{X: 90, Y: 20}, inplaceNone},
		{"just past the edge, to crop", editor.Point{X: 94, Y: 150}, editor.Point{X: 94, Y: 150}, inplaceNone},
		{"inside", editor.Point{X: 150, Y: 150}, editor.Point{X: 150, Y: 150}, inplaceNone},
	} {
		u := &windowUI{inplace: inplaceState{active: true}}
		handled := u.handleInplacePointer(press, tt.from, view)
		if handled != (tt.want == inplaceNone && tt.name != "dragged away") {
			t.Errorf("%s: canvas handles press = %v", tt.name, handled)
		}
		u.handleInplacePointer(release, tt.to, view)
		if u.inplace.pending != tt.want {
			t.Errorf("%s: action = %v, want %v", tt.name, u.inplace.pending, tt.want)
		}
	}
	u := &windowUI{inplace: inplaceState{active: true}}
	u.handleInplacePointer(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonSecondary}, editor.Point{X: 20, Y: 20}, view)
	u.handleInplacePointer(release, editor.Point{X: 20, Y: 20}, view)
	if !u.inplace.menuOpen || u.inplace.pending != inplaceNone {
		t.Error("right-click outside should open the menu, not finish")
	}
}

func TestNewTextUsesConfiguredFont(t *testing.T) {
	u := &windowUI{controller: workflow.NewController(nil), appConfig: config.Config{TextFont: string(editor.TextFontBatang)}}
	if got := u.defaultTextStyle().FontFamily; got != editor.TextFontBatang {
		t.Fatalf("font = %q", got)
	}
	u.appConfig.TextFont = "Not Installed"
	if got := u.defaultTextStyle().FontFamily; got != editor.TextFontMalgun {
		t.Fatalf("unknown font = %q, want the default", got)
	}
}

func TestBrushHintFollowsTool(t *testing.T) {
	u := &windowUI{activeTool: editor.ToolText}
	if u.brushHint() != "" {
		t.Fatal("text has no brush")
	}
	seen := map[string]bool{}
	for _, tool := range []editor.Tool{editor.ToolPen, editor.ToolHighlight, editor.ToolMosaic} {
		u.activeTool = tool
		seen[u.brushHint()] = true
	}
	if len(seen) != 3 || seen[""] {
		t.Fatalf("hints = %v", seen)
	}
}

func TestTextCursorIgnoresStroke(t *testing.T) {
	controller := editingController(t)
	u := &windowUI{controller: controller, activeTool: editor.ToolText, canvasPointerIn: true, appConfig: config.Config{StrokeColor: "Red", StrokeWidth: 3, TextColor: "#2563EB"}}
	u.applyStrokeStyle()
	thin, ok := u.currentToolCursor()
	u.appConfig.StrokeWidth, u.appConfig.StrokeColor = 100, "Green"
	u.applyStrokeStyle()
	thick, _ := u.currentToolCursor()
	if !ok || thin != thick {
		t.Fatalf("text cursor changed with the stroke: %+v and %+v", thin, thick)
	}
	if thin.Color.B != 235 {
		t.Fatalf("text cursor color = %v, want the default text color", thin.Color)
	}
}
