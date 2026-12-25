package ui

import (
	"testing"

	"instantcapture/internal/config"
	"instantcapture/internal/editor"
	"instantcapture/internal/workflow"
)

func TestHSVRoundTrip(t *testing.T) {
	for _, rgba := range quickColors {
		if got := hsvColor(rgbToHSV(rgba)); got != rgba {
			t.Errorf("round trip of %v = %v", rgba, got)
		}
	}
}

func TestParseColorText(t *testing.T) {
	want := [4]uint8{37, 99, 235, 255}
	for _, text := range []string{"#2563EB", "2563eb", " 37, 99,235 "} {
		if got, ok := parseColorText(text); !ok || got != want {
			t.Errorf("%q = %v, %v", text, got, ok)
		}
	}
	for _, text := range []string{"", "#2563E", "#GG63EB", "1,2", "1,2,256"} {
		if _, ok := parseColorText(text); ok {
			t.Errorf("%q should be rejected", text)
		}
	}
}

func TestColorPickerSavesOnceOnClose(t *testing.T) {
	saves := 0
	u := &windowUI{
		controller: workflow.NewController(nil),
		appConfig:  config.Config{StrokeColor: "Red", RecentColors: []string{"#111111", "#2563EB"}},
		saveConfig: func(config.Config) error { saves++; return nil },
	}
	u.openColorPicker(colorTargetStroke)
	u.closeColorPicker()
	if saves != 0 {
		t.Fatal("closing without a change saved the config")
	}
	u.openColorPicker(colorTargetStroke)
	u.pickColor([4]uint8{1, 2, 3, 255}, true)
	u.pickColor([4]uint8{37, 99, 235, 255}, true)
	if u.controller.AnnotationStyle.ColorRGBA != [4]uint8{37, 99, 235, 255} || saves != 0 {
		t.Fatalf("live color=%v saves=%d", u.controller.AnnotationStyle.ColorRGBA, saves)
	}
	u.closeColorPicker()
	if saves != 1 || len(u.appConfig.RecentColors) != 2 || u.appConfig.RecentColors[0] != "#2563EB" {
		t.Fatalf("saves=%d recent=%v", saves, u.appConfig.RecentColors)
	}
}

func TestColorPickerDragIsOneTextUndoStep(t *testing.T) {
	style := editor.DefaultTextStyle()
	style.BackgroundRGBA[3] = textBackgroundTranslucent
	u := &windowUI{textEditing: true, textEditingStyle: style, saveConfig: func(config.Config) error { return nil }}
	u.openColorPicker(colorTargetTextBackground)
	for i := range 20 {
		u.pickColor([4]uint8{uint8(i), 99, 235, 255}, true)
	}
	u.closeColorPicker()
	if len(u.textEditUndo) != 1 {
		t.Fatalf("undo steps = %d, want 1", len(u.textEditUndo))
	}
	if got := u.textEditingStyle.BackgroundRGBA; got != ([4]uint8{19, 99, 235, textBackgroundTranslucent}) {
		t.Fatalf("background = %v; its opacity must survive", got)
	}
	u.undoTextEdit()
	if u.textEditingStyle != style {
		t.Fatal("undo did not restore the style from before the picker opened")
	}
}

func TestNewTextUsesConfiguredDefaults(t *testing.T) {
	u := &windowUI{controller: workflow.NewController(nil), appConfig: config.Config{TextSize: 18, TextColor: "#2563EB"}}
	u.beginNewTextEditing(editor.Point{X: 1, Y: 1}, editor.Point{X: 100, Y: 50}, editingController(t).CapturedImageBounds())
	if u.textEditingStyle.FontSize != 18 || u.textEditingStyle.ColorRGBA != ([4]uint8{37, 99, 235, 255}) || u.textSizeEditor.Text() != "18" {
		t.Fatalf("style=%+v size field=%q", u.textEditingStyle, u.textSizeEditor.Text())
	}
	u.appConfig = config.Config{}
	if got := u.defaultTextStyle(); got != editor.DefaultTextStyle() {
		t.Fatalf("unset defaults = %+v", got)
	}
}

func TestBackdropDimMatchesSelectionOverlay(t *testing.T) {
	// A white pixel under the region overlay ends up at 205 of 255.
	if got := selectionBrightness(80); got < 0.79 || got > 0.82 {
		t.Fatalf("brightness = %v", got)
	}
	if selectionBrightness(130) >= selectionBrightness(80) {
		t.Fatal("window mode should be darker than region mode")
	}
}

func TestHighlighterColorKeepsOpacity(t *testing.T) {
	u := &windowUI{controller: workflow.NewController(nil), activeTool: editor.ToolHighlight, appConfig: config.Config{HighlighterAlpha: 120, HighlighterWidth: 10}, saveConfig: func(config.Config) error { return nil }}
	u.applyStrokeStyle()
	if got := u.controller.HighlighterStyle.ColorRGBA; got != ([4]uint8{250, 204, 21, 120}) {
		t.Fatalf("default highlighter = %v", got)
	}
	u.openColorPicker(u.activeColorTarget())
	u.pickColor([4]uint8{34, 211, 238, 255}, true)
	if got := u.controller.HighlighterStyle.ColorRGBA; got != ([4]uint8{34, 211, 238, 120}) {
		t.Fatalf("picked highlighter = %v", got)
	}
}
