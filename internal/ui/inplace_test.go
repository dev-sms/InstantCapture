package ui

import (
	"errors"
	"image"
	"os"
	"testing"
	"time"

	"gioui.org/io/key"

	"instantcapture/internal/config"
	"instantcapture/internal/editor"
	"instantcapture/internal/nativeoverlay"
	"instantcapture/internal/workflow"
)

type inplaceHarness struct {
	*windowUI
	dir       string
	copies    int
	copyErr   error
	covered   []image.Rectangle
	uncovered []bool
}

func newInplaceHarness(t *testing.T, cfg config.Config) *inplaceHarness {
	t.Helper()
	h := &inplaceHarness{dir: t.TempDir()}
	cfg.SaveDir = h.dir
	h.windowUI = &windowUI{
		ctx:           t.Context(),
		controller:    workflow.NewController(nil),
		appConfig:     cfg,
		trayHidden:    true,
		saveConfig:    func(config.Config) error { return nil },
		copyImage:     func() error { h.copies++; return h.copyErr },
		notify:        func(string, string) error { return nil },
		restoreWindow: func(string) error { return nil },
		coverScreen:   func(r image.Rectangle) error { h.covered = append(h.covered, r); return nil },
		uncoverScreen: func(show bool) error { h.uncovered = append(h.uncovered, show); return nil },
	}
	return h
}

func (h *inplaceHarness) capture(t *testing.T, selection image.Rectangle) {
	t.Helper()
	virtual := image.Rect(-200, 0, 400, 200)
	h.handleCaptureStartResultForTest(t, virtual)
	h.handleOverlayResult(overlayResult{mode: "Region", selection: nativeoverlay.Selection{Rect: selection}, ok: true}, nil)
}

func (h *inplaceHarness) handleCaptureStartResultForTest(t *testing.T, virtual image.Rectangle) {
	t.Helper()
	screen := image.NewRGBA(image.Rectangle{Max: virtual.Size()})
	if err := h.controller.BeginCaptureFromSnapshot(workflow.CaptureSnapshot{VirtualScreen: virtual, Image: screen}); err != nil {
		t.Fatal(err)
	}
	h.capturedScreen = capturedScreen{img: screen, virtual: virtual, displays: []image.Rectangle{image.Rect(-200, 0, 0, 200), image.Rect(0, 0, 400, 200)}}
}

func (h *inplaceHarness) savedFiles(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func (h *inplaceHarness) annotate(t *testing.T) {
	t.Helper()
	rect := editor.Rect{Min: editor.Point{X: 1, Y: 1}, Max: editor.Point{X: 20, Y: 20}}
	if err := h.controller.AddAnnotation(editor.ToolRectangle, nil, rect); err != nil {
		t.Fatal(err)
	}
	view := h.captureCanvasView()
	h.recordControllerEdit(view, view)
}

func inplaceConfig() config.Config {
	return config.Config{AfterCapture: config.AfterCaptureInplace, AutoSave: true}
}

func TestInplaceOpensOverSelectedDisplayAndCopies(t *testing.T) {
	h := newInplaceHarness(t, inplaceConfig())
	h.capture(t, image.Rect(250, 20, 350, 80))
	if !h.inplace.active || len(h.covered) != 1 || h.covered[0] != image.Rect(0, 0, 400, 200) {
		t.Fatalf("active=%v covered=%v", h.inplace.active, h.covered)
	}
	if want := image.Rect(50, 20, 150, 80); h.inplace.view != want {
		t.Fatalf("capture placed at %v, want %v", h.inplace.view, want)
	}
	if h.copies != 1 || h.savedFiles(t) != 0 {
		t.Fatalf("copies=%d files=%d; want an immediate copy and no file yet", h.copies, h.savedFiles(t))
	}
}

func TestInplaceActions(t *testing.T) {
	for _, tt := range []struct {
		name     string
		autoSave bool
		edit     bool
		action   inplaceAction
		copies   int
		files    int
	}{
		{"done saves", true, false, inplaceDone, 1, 1},
		{"done copies the edit again", true, true, inplaceDone, 2, 1},
		{"done without auto save", false, false, inplaceDone, 1, 0},
		{"copy only leaves no file", true, true, inplaceCopyOnly, 2, 0},
		{"save without auto save", false, false, inplaceSave, 1, 1},
		{"discard leaves no file", true, false, inplaceDiscard, 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := inplaceConfig()
			cfg.AutoSave = tt.autoSave
			h := newInplaceHarness(t, cfg)
			h.capture(t, image.Rect(250, 20, 350, 80))
			if tt.edit {
				h.annotate(t)
			}
			h.finishInplace(tt.action)
			if h.inplace.active || h.controller.Mode != workflow.ModeIdle || !h.trayHidden {
				t.Fatalf("active=%v mode=%v hidden=%v", h.inplace.active, h.controller.Mode, h.trayHidden)
			}
			if h.copies != tt.copies || h.savedFiles(t) != tt.files {
				t.Fatalf("copies=%d files=%d, want %d and %d", h.copies, h.savedFiles(t), tt.copies, tt.files)
			}
			if len(h.uncovered) != 1 || h.uncovered[0] {
				t.Fatalf("uncovered=%v, want one hidden restore", h.uncovered)
			}
		})
	}
}

func TestInplaceEscapeAsksBeforeDroppingEdits(t *testing.T) {
	h := newInplaceHarness(t, inplaceConfig())
	h.capture(t, image.Rect(250, 20, 350, 80))
	h.annotate(t)
	h.finishInplace(inplaceDiscard)
	if !h.inplace.active {
		t.Fatal("first Esc dropped the edit")
	}
	h.finishInplace(inplaceDiscard)
	if h.inplace.active || h.savedFiles(t) != 0 {
		t.Fatal("second Esc should close without saving")
	}
}

func TestInplaceFailureKeepsCaptureInEditor(t *testing.T) {
	h := newInplaceHarness(t, inplaceConfig())
	h.copyErr = errors.New("clipboard busy")
	h.capture(t, image.Rect(250, 20, 350, 80))
	h.finishInplace(inplaceCopyOnly)
	if h.inplace.active || h.controller.Mode != workflow.ModeEditing || h.controller.CapturedImage == nil || h.trayHidden {
		t.Fatalf("active=%v mode=%v hidden=%v", h.inplace.active, h.controller.Mode, h.trayHidden)
	}
}

func TestInplaceOpensInEditorWithAnnotations(t *testing.T) {
	h := newInplaceHarness(t, inplaceConfig())
	h.capture(t, image.Rect(250, 20, 350, 80))
	h.annotate(t)
	h.restoreFromTray(nil)
	if h.inplace.active || h.trayHidden || len(h.controller.Editor.Annotations) != 1 || !h.uncovered[0] {
		t.Fatalf("active=%v hidden=%v annotations=%d uncovered=%v", h.inplace.active, h.trayHidden, len(h.controller.Editor.Annotations), h.uncovered)
	}
	if !h.undoLastEdit() {
		t.Fatal("undo history was lost")
	}
}

func TestQuickAndInplaceCapturesReturnToInterruptedEdit(t *testing.T) {
	for _, quick := range []bool{true, false} {
		cfg := inplaceConfig()
		cfg.QuickCopy = quick
		h := newInplaceHarness(t, cfg)
		if err := h.controller.CommitImportedImage(image.NewRGBA(image.Rect(0, 0, 30, 30))); err != nil {
			t.Fatal(err)
		}
		h.annotate(t)
		img := h.controller.CapturedImage
		h.canvasZoom, h.sourceImagePath = 3, "work.png"

		h.capture(t, image.Rect(250, 20, 350, 80))
		if quick {
			if h.inplace.active || h.savedFiles(t) != 0 || h.copies != 1 {
				t.Fatalf("quick copy: active=%v files=%d copies=%d", h.inplace.active, h.savedFiles(t), h.copies)
			}
		} else {
			h.finishInplace(inplaceDone)
		}
		if h.controller.CapturedImage != img || len(h.controller.Editor.Annotations) != 1 || h.canvasZoom != 3 || h.sourceImagePath != "work.png" {
			t.Fatalf("quick=%v: interrupted edit was not restored (zoom=%v source=%q)", quick, h.canvasZoom, h.sourceImagePath)
		}
		if !h.undoLastEdit() {
			t.Fatalf("quick=%v: undo history was not restored", quick)
		}
	}
}

func TestCanceledCaptureFromTrayStaysHidden(t *testing.T) {
	h := newInplaceHarness(t, inplaceConfig())
	h.restoreWindow = func(string) error { t.Fatal("window was shown"); return nil }
	h.captureFromTray = true
	h.handleCaptureStartResultForTest(t, image.Rect(-200, 0, 400, 200))
	h.handleOverlayResult(overlayResult{mode: "Region"}, nil)
	if !h.trayHidden {
		t.Fatal("canceled capture left the tray")
	}
}

func TestRightClickWhileSelectingOpensEditorWindow(t *testing.T) {
	h := newInplaceHarness(t, inplaceConfig())
	restores := 0
	h.restoreWindow = func(string) error { restores++; return nil }
	h.captureFromTray = true
	h.filmstrip = newFilmstripState(t.Context())
	h.handleCaptureStartResultForTest(t, image.Rect(-200, 0, 400, 200))
	h.handleOverlayResult(overlayResult{mode: "Region", selection: nativeoverlay.Selection{OpenEditor: true}}, nil)
	if restores != 1 || h.trayHidden || !h.filmstrip.expanded {
		t.Fatalf("restores=%d hidden=%v expanded=%v", restores, h.trayHidden, h.filmstrip.expanded)
	}
}

func TestInplaceBarStaysOnScreen(t *testing.T) {
	window, bar := image.Pt(1920, 1080), image.Pt(600, 48)
	for name, view := range map[string]image.Rectangle{
		"middle":       image.Rect(400, 300, 900, 600),
		"bottom right": image.Rect(1700, 800, 1920, 1080),
		"tiny corner":  image.Rect(0, 0, 10, 10),
		"full screen":  image.Rect(0, 0, 1920, 1080),
	} {
		at := inplaceBarOrigin(view, bar, window, 12)
		placed := image.Rectangle{Min: at, Max: at.Add(bar)}
		if !placed.In(image.Rectangle{Max: window}) {
			t.Errorf("%s: bar at %v leaves the screen", name, placed)
		}
		if name != "full screen" && placed.Overlaps(view) {
			t.Errorf("%s: bar %v covers the capture %v", name, placed, view)
		}
	}
}

func TestInplaceKeys(t *testing.T) {
	for _, tt := range []struct {
		key  key.Event
		want inplaceAction
	}{
		{key.Event{Name: key.NameReturn}, inplaceDone},
		{key.Event{Name: key.NameReturn, Modifiers: key.ModShift}, inplaceCopyOnly},
		{key.Event{Name: "C", Modifiers: key.ModShortcut}, inplaceDone},
		{key.Event{Name: "S", Modifiers: key.ModShortcut}, inplaceSave},
		{key.Event{Name: "E", Modifiers: key.ModShortcut}, inplaceOpenEditor},
		{key.Event{Name: key.NameEscape}, inplaceDiscard},
	} {
		u := &windowUI{inplace: inplaceState{active: true}}
		if !u.handleShortcutKey(tt.key) || u.inplace.pending != tt.want {
			t.Errorf("%v: action = %v, want %v", tt.key, u.inplace.pending, tt.want)
		}
	}
}

func TestInplaceIgnoresBriefFocusGap(t *testing.T) {
	u := &windowUI{inplace: inplaceState{active: true}}
	for range 5 {
		if u.inplaceLostFocus(false) {
			t.Fatal("a window that was never in front cannot lose focus")
		}
	}
	u.inplaceLostFocus(true)
	if u.inplaceLostFocus(false) || u.inplaceLostFocus(true) || u.inplaceLostFocus(false) {
		t.Fatal("a single miss should not end editing")
	}
	if !u.inplaceLostFocus(false) {
		t.Fatal("two misses in a row mean another window has focus")
	}
}

func TestAutoHideNeedsWindowToHaveBeenInFront(t *testing.T) {
	u := &windowUI{}
	if u.lostForeground(false) {
		t.Fatal("a window Windows never brought forward should stay visible")
	}
	if u.lostForeground(true) || !u.lostForeground(false) {
		t.Fatal("leaving the foreground should hide the window")
	}
	u.suppressFocusLossUntil = time.Now().Add(time.Minute)
	if u.lostForeground(false) {
		t.Fatal("focus changes during the grace period should be ignored")
	}
}
