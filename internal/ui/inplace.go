package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"instantcapture/internal/coords"
	"instantcapture/internal/editor"
	"instantcapture/internal/workflow"
)

// inplaceState is the editor shown over the frozen screen right where the user
// selected, using the main window temporarily stretched over the monitor.
type inplaceState struct {
	active bool
	// closing: the window is gone and only the final copy or save is pending.
	closing bool
	// copied is owned by the export worker once the first copy is queued.
	copied       *bool
	discardArmed bool
	focused      bool
	focusMisses  int
	view         image.Rectangle
	bar          image.Rectangle
	backdropOp   paint.ImageOp
	brightness   float64
	pending      inplaceAction

	// A press outside the capture finishes on release, like Enter.
	outsidePress *editor.Point

	menuOpen bool
	menuAt   image.Point

	doneButton     widget.Clickable
	copyOnlyButton widget.Clickable
	saveButton     widget.Clickable
	windowButton   widget.Clickable
	closeButton    widget.Clickable
	menuItems      [7]widget.Clickable
	menuTag        inputTag
}

type inplaceAction uint8

const (
	inplaceNone inplaceAction = iota
	inplaceDone
	inplaceCopyOnly
	inplaceSave
	inplaceOpenEditor
	inplaceBrowse
	inplaceQuickMode
	inplaceDiscard
)

// capturedScreen keeps the frozen screen a selection was made on.
type capturedScreen struct {
	img      *image.RGBA
	virtual  image.Rectangle
	displays []image.Rectangle
	dimAlpha uint8
}

// editView is the UI half of an edit session that a capture interrupted.
type editView struct {
	view            canvasViewState
	fitBounds       image.Point
	undo, redo      []uiEditHistoryEntry
	sourceImagePath string
	selected        string
	autoCopyPending bool
}

func (u *windowUI) suspendEditView() {
	if !u.controller.HasSuspendedSession() {
		u.suspendedView = nil
		return
	}
	view := &editView{
		view:            u.captureCanvasView(),
		fitBounds:       u.canvasFitBounds,
		undo:            u.undoStack,
		redo:            u.redoStack,
		sourceImagePath: u.sourceImagePath,
		autoCopyPending: u.autoCopyPending,
	}
	if u.filmstrip != nil {
		view.selected = u.filmstrip.selected
	}
	u.suspendedView = view
}

// keepCapture makes the capture the current edit for good.
func (u *windowUI) keepCapture() {
	u.controller.KeepCapture()
	u.suspendedView = nil
}

// endCapture drops a finished capture and returns to the edit it interrupted.
func (u *windowUI) endCapture() {
	u.controller.EndCapture()
	u.resetCanvasView()
	u.clearEditHistory()
	u.autoCopyPending = false
	u.forgetImageSource()
	if view := u.suspendedView; view != nil {
		u.suspendedView = nil
		u.restoreCanvasView(view.view)
		u.canvasFitBounds = view.fitBounds
		u.undoStack, u.redoStack = view.undo, view.redo
		u.sourceImagePath = view.sourceImagePath
		u.autoCopyPending = view.autoCopyPending
		if u.filmstrip != nil {
			u.filmstrip.selected = view.selected
		}
	}
	u.releaseTransientImageCaches()
}

// inplaceWindowRect returns the display holding selection, or the union of the
// displays it spans.
func inplaceWindowRect(selection image.Rectangle, displays []image.Rectangle) image.Rectangle {
	var area image.Rectangle
	for _, display := range displays {
		if selection.In(display) {
			return display
		}
		if selection.Overlaps(display) {
			area = area.Union(display)
		}
	}
	return area
}

// selectionBrightness is how bright the selection overlay leaves the screen
// outside a selection: it darkens the frozen screen by 65% of dimAlpha and is
// itself 245/255 opaque over the live one.
func selectionBrightness(dimAlpha uint8) float64 {
	const opacity = 245.0 / 255
	return (1-float64(dimAlpha)/255*0.65)*opacity + 1 - opacity
}

// beginInplace reports false when the capture cannot be edited in place, such
// as a scroll capture taller than the screen.
func (u *windowUI) beginInplace(screen capturedScreen, label string) bool {
	selection := u.controller.CapturedImageRect.Add(u.controller.VirtualScreen.Min)
	window := inplaceWindowRect(selection, screen.displays)
	if screen.img == nil || window.Empty() {
		return false
	}
	area := window.Sub(screen.virtual.Min).Intersect(screen.img.Bounds())
	if area.Empty() {
		return false
	}
	copied := new(bool)
	u.inplace = inplaceState{
		active:     true,
		copied:     copied,
		view:       selection.Sub(window.Min),
		backdropOp: paint.NewImageOp(screen.img.SubImage(area)),
		brightness: selectionBrightness(screen.dimAlpha),
	}
	u.trayHidden = false
	u.hasFocused = false
	u.showSettings = false
	u.showModeDropdown = false
	u.colorPickerOpen = false
	u.copyFormat.menuOpen = false
	u.copyFormat.detailsOpen = false
	u.status = label
	if work, err := u.prepareCopy(); err != nil {
		u.showToastDetail("최초 복사 실패", err.Error())
	} else {
		u.export(func() error {
			err := work()
			*copied = err == nil
			return err
		}, func(err error) {
			if err != nil {
				u.showToastDetail("최초 복사 실패", err.Error())
				return
			}
			if u.inplace.active {
				u.showToast("복사했습니다")
			}
		})
	}
	if u.coverScreen != nil {
		u.windowOp(func() error { return u.coverScreen(window) }, func(err error) {
			if err != nil && u.inplace.active {
				u.openInplaceInEditor(false)
				u.status = "선택 화면 편집을 열지 못해 편집창을 열었습니다: " + err.Error()
			}
		})
	}
	return true
}

func (u *windowUI) windowOp(work func() error, done func(error)) {
	if u.windowOps == nil {
		done(work())
		return
	}
	u.windowOps.submit(task{work: work, done: done})
}

func (u *windowUI) uncover(show bool) {
	u.trayHidden = !show
	u.leftScreenAt = time.Now()
	u.hasFocused = false
	u.wasForeground = false
	if show {
		u.suppressFocusLossUntil = time.Now().Add(focusLossGrace)
	}
	if u.uncoverScreen == nil {
		return
	}
	u.windowOp(func() error { return u.uncoverScreen(show) }, func(err error) {
		// Until now the covering window may still have been in front.
		u.wasForeground = false
		if err != nil {
			u.status = "창 복원 실패: " + err.Error()
		}
	})
}

// finishInplace closes the in-place editor. The capture itself is kept until
// its copy or save succeeds, and opens in the editor window if that fails.
func (u *windowUI) finishInplace(action inplaceAction) {
	if !u.inplace.active || u.inplace.closing {
		return
	}
	if action == inplaceDiscard {
		if (len(u.undoStack) > 0 || u.textEditing) && !u.inplace.discardArmed {
			u.inplace.discardArmed = true
			u.showToast("편집한 내용이 있습니다. 한 번 더 누르면 버립니다")
			return
		}
		u.cancelCanvasGestures()
		u.inplace = inplaceState{}
		u.uncover(false)
		u.endCapture()
		u.scheduleOSMemoryRelease(memoryReleaseDelay)
		return
	}
	if !u.commitTextEditing() {
		return
	}
	u.dragging = false
	u.cancelCanvasGestures()

	edited := len(u.undoStack) > 0
	save := action == inplaceSave || action == inplaceDone && u.appConfig.AutoSave
	copied := u.inplace.copied
	dir := u.configuredSaveDir()
	copyWork, err := u.prepareCopy()
	if err != nil {
		u.showToastDetail("캡처 처리 실패", err.Error())
		return
	}
	img, err := u.controller.RenderedImage()
	if err != nil {
		u.showToastDetail("캡처 처리 실패", err.Error())
		return
	}
	u.inplace.closing = true
	u.uncover(false)
	var path string
	u.export(func() error {
		var copyErr, saveErr error
		if edited || !*copied {
			if err := copyWork(); err != nil {
				copyErr = fmt.Errorf("복사: %w", err)
			}
		}
		if save {
			if path, err = workflow.SaveCapturePNG(dir, img); err != nil {
				saveErr = fmt.Errorf("저장: %w", err)
			}
		}
		return errors.Join(copyErr, saveErr)
	}, func(err error) {
		if err != nil {
			if u.inplace.closing {
				u.openInplaceInEditor(false)
			}
			u.status = "캡처 처리 실패: " + err.Error()
			u.showToastDetail("캡처 처리 실패", err.Error())
			return
		}
		if save {
			u.requestFilmstripRefresh()
		}
		if !u.inplace.closing {
			return // The user already reopened it in the editor window.
		}
		u.inplace = inplaceState{}
		u.endCapture()
		u.status = "캡처를 복사했습니다."
		if save {
			u.status = "캡처를 복사하고 저장했습니다: " + filepath.Base(path)
		}
	})
}

// openInplaceInEditor moves the capture, with its annotations and undo history,
// into the normal editor window.
func (u *windowUI) openInplaceInEditor(browse bool) {
	if !u.inplace.active || !u.commitTextEditing() {
		return
	}
	edited := len(u.undoStack) > 0
	closing := u.inplace.closing
	u.inplace = inplaceState{}
	u.keepCapture()
	u.dragging = false
	u.resetCanvasView()
	u.clearCanvasImageOp()
	u.status = "캡처를 편집창에서 편집 중입니다."
	u.uncover(true)
	u.autoCopyPending = !edited
	if !closing {
		if edited {
			u.copyCurrentImage()
		}
		u.autoSaveCurrentImage()
	}
	if browse && u.filmstrip != nil {
		u.filmstrip.expanded = true
		u.requestFilmstripRefresh()
	}
}

func (u *windowUI) runInplaceAction(action inplaceAction) {
	switch action {
	case inplaceNone:
	case inplaceOpenEditor:
		u.openInplaceInEditor(false)
	case inplaceBrowse:
		u.openInplaceInEditor(true)
	case inplaceQuickMode:
		u.setQuickCopy(true)
		u.finishInplace(inplaceCopyOnly)
	default:
		u.finishInplace(action)
	}
}

// inplaceLostFocus reports that the user switched to another window. Two misses
// in a row are required because no window has focus for a moment while switching.
func (u *windowUI) inplaceLostFocus(foreground bool) bool {
	in := &u.inplace
	if !in.active || in.closing {
		return false
	}
	if foreground {
		in.focused = true
		in.focusMisses = 0
		return false
	}
	if !in.focused {
		return false
	}
	in.focusMisses++
	return in.focusMisses >= 2
}

func (u *windowUI) handleInplaceKey(ke key.Event) bool {
	ctrl := ke.Modifiers.Contain(key.ModShortcut)
	switch ke.Name {
	case key.NameEscape:
		if u.inplace.menuOpen {
			u.inplace.menuOpen = false
			return true
		}
		if u.dragging || u.cropDragging {
			u.dragging = false
			u.cropDragging = false
			return true
		}
		u.inplace.pending = inplaceDiscard
		return true
	case key.NameReturn, key.NameEnter:
		u.inplace.pending = inplaceDone
		if ke.Modifiers.Contain(key.ModShift) {
			u.inplace.pending = inplaceCopyOnly
		}
		return true
	case "C", "c":
		if ctrl {
			u.inplace.pending = inplaceDone
			return true
		}
	case "S", "s":
		if ctrl {
			u.inplace.pending = inplaceSave
			return true
		}
	case "E", "e":
		if ctrl {
			u.inplace.pending = inplaceOpenEditor
			return true
		}
	case "V", "v":
		// Pasting would replace the capture being edited.
		return ctrl
	}
	return false
}

const inplaceEdgeMargin = 10

// outsideInplace leaves a margin around the capture so that reaching for a crop
// edge does not finish the capture.
func (u *windowUI) outsideInplace(at editor.Point, view image.Rectangle) bool {
	return !image.Pt(at.X, at.Y).In(view.Inset(-inplaceEdgeMargin))
}

// handleInplacePointer reports whether the canvas should handle pe. Zooming and
// panning are off because the capture stays where it was on screen.
func (u *windowUI) handleInplacePointer(pe pointer.Event, at editor.Point, view image.Rectangle) bool {
	in := &u.inplace
	switch pe.Kind {
	case pointer.Scroll:
		return false
	case pointer.Cancel:
		in.outsidePress = nil
	case pointer.Press:
		in.discardArmed = false
		in.outsidePress = nil
		if pe.Buttons.Contain(pointer.ButtonSecondary) {
			u.dragging = false
			u.cropDragging = false
			in.menuOpen = true
			in.menuAt = image.Pt(at.X, at.Y)
			return false
		}
		if pe.Buttons != pointer.ButtonPrimary {
			return false
		}
		if u.outsideInplace(at, view) {
			in.outsidePress = &at
			return false
		}
	case pointer.Release:
		if in.outsidePress != nil {
			from := *in.outsidePress
			in.outsidePress = nil
			if absInt(at.X-from.X) <= inplaceEdgeMargin && absInt(at.Y-from.Y) <= inplaceEdgeMargin {
				in.pending = inplaceDone
			}
			return false
		}
	}
	return true
}

// inplaceViewport keeps the capture where it was on screen, at its real size
// unless it is larger than the window.
func (u *windowUI) inplaceViewport(source, canvas image.Rectangle) coords.Viewport {
	scale := 1.0
	if source.Dx() > canvas.Dx() || source.Dy() > canvas.Dy() {
		scale = math.Min(float64(canvas.Dx())/float64(source.Dx()), float64(canvas.Dy())/float64(source.Dy()))
	}
	size := image.Pt(
		max(1, int(math.Round(float64(source.Dx())*scale))),
		max(1, int(math.Round(float64(source.Dy())*scale))),
	)
	origin := image.Pt(
		max(canvas.Min.X, min(u.inplace.view.Min.X, canvas.Max.X-size.X)),
		max(canvas.Min.Y, min(u.inplace.view.Min.Y, canvas.Max.Y-size.Y)),
	)
	return coords.Viewport{Source: source, View: image.Rectangle{Min: origin, Max: origin.Add(size)}, Scale: scale}
}

// drawInplaceBackdrop repeats the look of the selection overlay, so nothing
// changes around the capture when the overlay hands over to the editor.
func (u *windowUI) drawInplaceBackdrop(ops *op.Ops, size image.Point) {
	u.inplace.backdropOp.Filter = paint.FilterNearest
	u.inplace.backdropOp.Add(ops)
	paint.PaintOp{}.Add(ops)
	// Gio blends in linear light; the overlay scales sRGB values.
	alpha := 1 - math.Pow(u.inplace.brightness, 2.2)
	paint.FillShape(ops, color.NRGBA{A: uint8(math.Round(alpha * 255))}, clip.Rect{Max: size}.Op())
}

func (u *windowUI) setQuickCopy(enabled bool) {
	u.appConfig.QuickCopy = enabled
	u.saveConfigStatus("빠른 복사 모드: " + onOff(enabled))
	if u.setTrayQuickCopy != nil {
		u.setTrayQuickCopy(enabled)
	}
}

// toggleQuickCopyFromTray confirms with a notification because the window may
// be hidden.
func (u *windowUI) toggleQuickCopyFromTray() {
	u.setQuickCopy(!u.appConfig.QuickCopy)
	if u.notify == nil {
		return
	}
	if u.appConfig.QuickCopy {
		_ = u.notify("빠른 복사 모드 켬", "캡처를 복사만 하고 파일로 남기지 않습니다.")
	} else {
		_ = u.notify("빠른 복사 모드 끔", "캡처 후 동작이 원래 설정으로 돌아왔습니다.")
	}
}

func (u *windowUI) invalidate(w *app.Window) {
	if w != nil {
		w.Invalidate()
	}
}
