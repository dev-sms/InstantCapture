package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"instantcapture/internal/config"
	"instantcapture/internal/editor"
	platformwindows "instantcapture/internal/platform/windows"
	"instantcapture/internal/workflow"
)

func editingController(t *testing.T) *workflow.Controller {
	t.Helper()
	controller := workflow.NewController(nil)
	if err := controller.CommitImportedImage(image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	return controller
}

func TestExportsRunInOrderAndReportOnlyWhenApplied(t *testing.T) {
	u := &windowUI{exports: newTaskQueue()}
	release := make(chan struct{})
	var worked, reported []int
	for i := range 3 {
		u.export(func() error {
			<-release
			worked = append(worked, i)
			return nil
		}, func(error) { reported = append(reported, i) })
	}
	close(release)
	u.exports.wait()
	if want := []int{0, 1, 2}; !slices.Equal(worked, want) {
		t.Fatalf("work order = %v, want %v", worked, want)
	}
	if len(reported) != 0 {
		t.Fatal("completion ran outside the UI goroutine")
	}
	u.applyFinishedExports()
	if want := []int{0, 1, 2}; !slices.Equal(reported, want) {
		t.Fatalf("completion order = %v, want %v", reported, want)
	}
}

func TestSaveAsPathIsNotInheritedByNewerImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "first.png")
	u := &windowUI{
		controller:        editingController(t),
		exports:           newTaskQueue(),
		pickImageSavePath: func(string) (string, bool, error) { return path, true, nil },
	}
	u.saveCurrentImageAs()
	if err := u.controller.CommitImportedImage(image.NewRGBA(image.Rect(0, 0, 5, 5))); err != nil {
		t.Fatal(err)
	}
	u.exports.wait()
	u.applyFinishedExports()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if u.sourceImagePath != "" {
		t.Fatalf("newer image inherited %q", u.sourceImagePath)
	}
}

func TestHiddenCaptureForgetsPreviousFileWhenEditorReopens(t *testing.T) {
	u := &windowUI{
		controller:      editingController(t),
		sourceImagePath: "previous.png",
		appConfig:       config.Config{AfterCapture: config.AfterCaptureHidden},
		copyImage:       func() error { return errors.New("clipboard busy") },
		restoreWindow:   func(string) error { return nil },
	}
	u.completeCapturedImage(nil, "40x30 캡처")
	if u.sourceImagePath != "" {
		t.Fatalf("new capture would overwrite %q", u.sourceImagePath)
	}
}

func TestCanceledCaptureKeepsEditViewAndHistory(t *testing.T) {
	for _, tt := range []struct {
		name   string
		cancel func(*windowUI)
	}{
		{"overlay", func(u *windowUI) { u.handleOverlayResult(overlayResult{mode: "Region"}, nil) }},
		{"scroll", func(u *windowUI) {
			u.handleScrollCaptureResult(scrollCaptureResult{err: platformwindows.ErrScrollCanceled}, nil)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			controller := editingController(t)
			u := &windowUI{
				ctx:             t.Context(),
				controller:      controller,
				captureResults:  make(chan captureStartResult, 1),
				restoreWindow:   func(string) error { return nil },
				hideWindow:      func(string) error { return errors.New("not hidden in tests") },
				sourceImagePath: "opened.png",
				autoCopyPending: true,
				canvasZoom:      3,
				canvasPan:       image.Pt(7, 9),
			}
			rect := editor.Rect{Min: editor.Point{X: 1, Y: 1}, Max: editor.Point{X: 20, Y: 20}}
			if err := controller.AddAnnotation(editor.ToolRectangle, nil, rect); err != nil {
				t.Fatal(err)
			}
			view := u.captureCanvasView()
			u.recordControllerEdit(view, view)

			u.beginCaptureRequest(nil, "Region", false, false)
			<-u.captureResults
			u.captureActive = false
			if err := controller.BeginCaptureFromSnapshot(workflow.CaptureSnapshot{
				VirtualScreen: image.Rect(0, 0, 10, 10),
				Image:         image.NewRGBA(image.Rect(0, 0, 10, 10)),
			}); err != nil {
				t.Fatal(err)
			}
			tt.cancel(u)

			if controller.Mode != workflow.ModeEditing || len(controller.Editor.Annotations) != 1 {
				t.Fatalf("mode=%v annotations=%d", controller.Mode, len(controller.Editor.Annotations))
			}
			if u.canvasZoom != 3 || u.canvasPan != image.Pt(7, 9) || u.sourceImagePath != "opened.png" || !u.autoCopyPending {
				t.Fatalf("zoom=%v pan=%v source=%q autoCopy=%v", u.canvasZoom, u.canvasPan, u.sourceImagePath, u.autoCopyPending)
			}
			if !u.undoLastEdit() || len(controller.Editor.Annotations) != 0 {
				t.Fatal("undo after cancel did not work")
			}
		})
	}
}
