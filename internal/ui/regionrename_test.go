package ui

import (
	"errors"
	"image"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"instantcapture/internal/config"
	"instantcapture/internal/workflow"
)

type settingsHarness struct {
	u      *windowUI
	router input.Router
	ops    op.Ops
	saved  []config.Config
}

func newSettingsHarness(t *testing.T) *settingsHarness {
	t.Helper()
	theme := newTheme()
	h := &settingsHarness{}
	h.u = &windowUI{
		ctx: t.Context(), controller: workflow.NewController(nil), theme: theme, defaultShaper: theme.Shaper,
		appConfig: config.Default(), showSettings: true,
		saveConfig: func(cfg config.Config) error { h.saved = append(h.saved, cfg); return nil },
	}
	h.u.settingsList.Axis = layout.Vertical
	h.u.appConfig.SavedRegions = []config.SavedRegionPreset{
		{ID: "a", Name: "영역 1", Region: config.ScreenRegionFromRect(image.Rect(0, 0, 10, 10))},
		{ID: "b", Name: "영역 2", Region: config.ScreenRegionFromRect(image.Rect(20, 20, 40, 40))},
	}
	h.frames()
	h.saved = nil // Sliders left at zero save once in this fixture.
	return h
}

// frames lays the whole window out a few times, as focus must survive frames
// that the blinking caret causes.
func (h *settingsHarness) frames(events ...event.Event) {
	h.router.Queue(events...)
	for range 3 {
		h.ops.Reset()
		h.u.layout(layout.Context{
			Ops: &h.ops, Source: h.router.Source(), Now: time.Now(),
			Constraints: layout.Exact(image.Pt(1200, 1600)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		}, nil)
		h.router.Frame(&h.ops)
	}
}

func (h *settingsHarness) names() [2]string {
	return [2]string{h.u.appConfig.SavedRegions[0].Name, h.u.appConfig.SavedRegions[1].Name}
}

// typeOver types text the way Windows delivers it, over the selected name.
func (h *settingsHarness) typeOver(text string) {
	start, end := h.u.regionRename.name.Selection()
	h.frames(key.EditEvent{Range: key.Range{Start: min(start, end), End: max(start, end)}, Text: text})
}

func TestSavedRegionCanBeRenamed(t *testing.T) {
	h := newSettingsHarness(t)
	before := h.u.appConfig.SavedRegions
	h.u.savedRegionRenameButtons[1].Click()
	h.frames()
	h.typeOver(" 채팅창 ")
	h.frames(key.Event{Name: key.NameReturn, State: key.Press})
	if got := h.names(); got != [2]string{"영역 1", "채팅창"} || len(h.saved) != 1 || h.u.regionRename.id != "" {
		t.Fatalf("names=%q saves=%d renaming=%q", got, len(h.saved), h.u.regionRename.id)
	}
	if before[1].Name != "영역 2" {
		t.Fatal("rename changed the previous config in place")
	}
}

func TestEscapeCancelsRenameBeforeClosingSettings(t *testing.T) {
	h := newSettingsHarness(t)
	h.u.savedRegionRenameButtons[0].Click()
	h.frames()
	h.typeOver("버릴 이름")
	h.frames(key.Event{Name: key.NameEscape, State: key.Press})
	if h.names()[0] != "영역 1" || len(h.saved) != 0 || h.u.regionRename.id != "" || !h.u.showSettings {
		t.Fatalf("names=%q saves=%d settings=%v", h.names(), len(h.saved), h.u.showSettings)
	}
	h.frames(key.Event{Name: key.NameEscape, State: key.Press})
	if h.u.showSettings {
		t.Fatal("second Esc did not close settings")
	}
}

func TestRenameIsKeptWhenLeavingTheField(t *testing.T) {
	h := newSettingsHarness(t)
	h.u.savedRegionRenameButtons[0].Click()
	h.frames()
	h.typeOver("게임")
	h.u.savedRegionRenameButtons[1].Click()
	h.frames()
	h.typeOver("회의")
	h.u.settingsCloseButton.Click()
	h.frames()
	if got := h.names(); got != [2]string{"게임", "회의"} || len(h.saved) != 2 {
		t.Fatalf("names=%q saves=%d", got, len(h.saved))
	}
}

func TestRenameKeepsOldNameWhenEmptyOrUnsaved(t *testing.T) {
	h := newSettingsHarness(t)
	h.u.startRegionRename(h.u.appConfig.SavedRegions[0])
	h.u.regionRename.name.SetText("  ")
	h.u.finishRegionRename()
	if h.names()[0] != "영역 1" || len(h.saved) != 0 {
		t.Fatalf("empty name: names=%q saves=%d", h.names(), len(h.saved))
	}
	h.u.saveConfig = func(config.Config) error { return errors.New("disk full") }
	h.u.startRegionRename(h.u.appConfig.SavedRegions[0])
	h.u.regionRename.name.SetText("새 이름")
	h.u.finishRegionRename()
	if h.names()[0] != "영역 1" {
		t.Fatal("a name that was not saved is shown")
	}
}

func TestSaveFolderCanBeTyped(t *testing.T) {
	h := newSettingsHarness(t)
	h.u.settingsList.Position = layout.Position{First: 3, BeforeEnd: true}
	h.frames()
	h.router.Source().Execute(key.FocusCmd{Tag: &h.u.saveDirEditor})
	h.frames()
	length := h.u.saveDirEditor.Len()
	h.frames(key.EditEvent{Range: key.Range{Start: 0, End: length}, Text: `D:\Captures`})
	if got := h.u.saveDirEditor.Text(); got != `D:\Captures` {
		t.Fatalf("save folder field = %q", got)
	}
}
